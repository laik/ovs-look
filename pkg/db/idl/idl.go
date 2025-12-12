// Package idl provides the Interface Definition Language for OVSDB.
package idl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/laik/ovs-look/pkg/db/data"
	"github.com/laik/ovs-look/pkg/db/schema"
	"github.com/laik/ovs-look/pkg/db/types"
	"github.com/laik/ovs-look/pkg/jsonrpc"
	"github.com/laik/ovs-look/pkg/vlog"
)

var log = vlog.New("idl")

// Common errors.
var (
	ErrNotConnected    = errors.New("not connected")
	ErrSchemaNotLoaded = errors.New("schema not loaded")
	ErrTableNotFound   = errors.New("table not found")
	ErrRowNotFound     = errors.New("row not found")
)

// IDL represents an OVSDB Interface Definition Language client.
type IDL struct {
	mu sync.RWMutex

	target   string
	database string
	schema   *schema.DatabaseSchema

	conn    *jsonrpc.Connection
	session *jsonrpc.Session

	tables   map[string]*Table
	seqno    uint64
	txnSeqno uint64

	// Monitors
	monitorID   interface{}
	monitorCond map[string][]interface{}

	// State
	isConnected bool
	hasLock     bool
	lockName    string

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// Table represents an OVSDB table.
type Table struct {
	Name   string
	Schema *schema.TableSchema
	Rows   map[string]*Row
	mu     sync.RWMutex
}

// Row represents an OVSDB row.
type Row struct {
	UUID types.UUID
	Data data.Row
	mu   sync.RWMutex
}

// New creates a new IDL client.
func New(target, database string) *IDL {
	ctx, cancel := context.WithCancel(context.Background())
	return &IDL{
		target:   target,
		database: database,
		tables:   make(map[string]*Table),
		ctx:      ctx,
		cancel:   cancel,
	}
}

// Connect connects to the OVSDB server.
func (i *IDL) Connect() error {
	i.mu.Lock()
	defer i.mu.Unlock()

	if i.isConnected {
		return nil
	}

	conn, err := jsonrpc.OpenBlock(i.target)
	if err != nil {
		return fmt.Errorf("failed to connect: %w", err)
	}

	i.conn = conn
	i.session = jsonrpc.NewSession(conn)
	i.isConnected = true

	log.Info("Connected to %s", i.target)
	return nil
}

// Close closes the IDL connection.
func (i *IDL) Close() error {
	i.mu.Lock()
	defer i.mu.Unlock()

	i.cancel()
	i.wg.Wait()

	if i.session != nil {
		err := i.session.Close()
		i.session = nil
		i.conn = nil
		i.isConnected = false
		return err
	}
	return nil
}

// IsConnected returns true if connected.
func (i *IDL) IsConnected() bool {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.isConnected
}

// GetSchema returns the database schema.
func (i *IDL) GetSchema() *schema.DatabaseSchema {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.schema
}

// FetchSchema fetches the database schema from the server.
func (i *IDL) FetchSchema() error {
	i.mu.Lock()
	defer i.mu.Unlock()

	if !i.isConnected {
		return ErrNotConnected
	}

	reply, err := i.session.Call("get_schema", []interface{}{i.database})
	if err != nil {
		return fmt.Errorf("get_schema failed: %w", err)
	}

	if reply.Type == jsonrpc.TypeError {
		var errData map[string]string
		reply.GetError(&errData)
		return fmt.Errorf("get_schema error: %v", errData)
	}

	var schemaData json.RawMessage
	if err := reply.GetResult(&schemaData); err != nil {
		return err
	}

	dbSchema, err := schema.LoadSchema(schemaData)
	if err != nil {
		return err
	}

	i.schema = dbSchema
	i.initTables()

	log.Info("Loaded schema for %s version %s", dbSchema.Name, dbSchema.Version)
	return nil
}

// initTables initializes the table structures.
func (i *IDL) initTables() {
	i.tables = make(map[string]*Table)
	for name, tableSchema := range i.schema.Tables {
		i.tables[name] = &Table{
			Name:   name,
			Schema: tableSchema,
			Rows:   make(map[string]*Row),
		}
	}
}

// Monitor starts monitoring the database for changes.
func (i *IDL) Monitor() error {
	i.mu.Lock()
	defer i.mu.Unlock()

	if !i.isConnected {
		return ErrNotConnected
	}
	if i.schema == nil {
		return ErrSchemaNotLoaded
	}

	// Build monitor request
	monitorRequests := make(map[string]interface{})
	for tableName, table := range i.schema.Tables {
		columns := make([]string, 0, len(table.Columns))
		for colName := range table.Columns {
			columns = append(columns, colName)
		}
		monitorRequests[tableName] = map[string]interface{}{
			"columns": columns,
		}
	}

	i.monitorID = "monitor"
	reply, err := i.session.Call("monitor", []interface{}{
		i.database,
		i.monitorID,
		monitorRequests,
	})
	if err != nil {
		return fmt.Errorf("monitor failed: %w", err)
	}

	if reply.Type == jsonrpc.TypeError {
		var errData map[string]string
		reply.GetError(&errData)
		return fmt.Errorf("monitor error: %v", errData)
	}

	// Process initial data
	var updates map[string]map[string]*data.RowUpdate
	if err := reply.GetResult(&updates); err != nil {
		return err
	}

	i.processUpdates(updates)
	i.seqno++

	// Start background receiver
	i.wg.Add(1)
	go i.recvLoop()

	log.Info("Started monitoring %s", i.database)
	return nil
}

// recvLoop receives updates in the background.
func (i *IDL) recvLoop() {
	defer i.wg.Done()

	for {
		select {
		case <-i.ctx.Done():
			return
		default:
		}

		msg, err := i.session.Receive()
		if err != nil {
			log.Error("receive error: %v", err)
			return
		}

		if msg.Method == "update" || msg.Method == "update2" {
			var params []json.RawMessage
			if err := msg.GetParams(&params); err != nil {
				log.Error("failed to parse update params: %v", err)
				continue
			}

			if len(params) >= 2 {
				var updates map[string]map[string]*data.RowUpdate
				if err := json.Unmarshal(params[1], &updates); err != nil {
					log.Error("failed to parse updates: %v", err)
					continue
				}

				i.mu.Lock()
				i.processUpdates(updates)
				i.seqno++
				i.mu.Unlock()
			}
		}
	}
}

// processUpdates processes row updates.
func (i *IDL) processUpdates(updates map[string]map[string]*data.RowUpdate) {
	for tableName, tableUpdates := range updates {
		table, ok := i.tables[tableName]
		if !ok {
			continue
		}

		table.mu.Lock()
		for uuid, update := range tableUpdates {
			if update.New != nil {
				// Insert or modify
				if _, exists := table.Rows[uuid]; !exists {
					table.Rows[uuid] = &Row{
						UUID: types.NewUUID(uuid),
						Data: make(data.Row),
					}
				}
				row := table.Rows[uuid]
				row.mu.Lock()
				for col, val := range update.New {
					row.Data[col] = val
				}
				row.mu.Unlock()
			} else if update.Old != nil {
				// Delete
				delete(table.Rows, uuid)
			}
		}
		table.mu.Unlock()
	}
}

// GetSeqno returns the current sequence number.
func (i *IDL) GetSeqno() uint64 {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.seqno
}

// WaitForChange waits for a change with timeout.
func (i *IDL) WaitForChange(timeout time.Duration) bool {
	startSeqno := i.GetSeqno()
	deadline := time.Now().Add(timeout)

	for time.Now().Before(deadline) {
		if i.GetSeqno() != startSeqno {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// GetTable returns a table by name.
func (i *IDL) GetTable(name string) (*Table, error) {
	i.mu.RLock()
	defer i.mu.RUnlock()

	table, ok := i.tables[name]
	if !ok {
		return nil, ErrTableNotFound
	}
	return table, nil
}

// GetRow returns a row by UUID.
func (t *Table) GetRow(uuid string) (*Row, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	row, ok := t.Rows[uuid]
	if !ok {
		return nil, ErrRowNotFound
	}
	return row, nil
}

// GetAllRows returns all rows in a table.
func (t *Table) GetAllRows() []*Row {
	t.mu.RLock()
	defer t.mu.RUnlock()

	rows := make([]*Row, 0, len(t.Rows))
	for _, row := range t.Rows {
		rows = append(rows, row)
	}
	return rows
}

// Count returns the number of rows in the table.
func (t *Table) Count() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.Rows)
}

// GetColumn gets a column value from the row.
func (r *Row) GetColumn(name string) (interface{}, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Data.Get(name)
}

// GetString gets a string column value.
func (r *Row) GetString(name string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Data.GetString(name)
}

// GetInteger gets an integer column value.
func (r *Row) GetInteger(name string) (int64, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Data.GetInteger(name)
}

// GetBoolean gets a boolean column value.
func (r *Row) GetBoolean(name string) (bool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Data.GetBoolean(name)
}

// GetUUID gets a UUID column value.
func (r *Row) GetUUID(name string) (types.UUID, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Data.GetUUID(name)
}
