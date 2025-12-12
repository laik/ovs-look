// transaction.go provides OVSDB transaction support.
package idl

import (
	"encoding/json"
	"fmt"

	"github.com/laik/ovs-look/pkg/db/data"
	"github.com/laik/ovs-look/pkg/db/types"
	"github.com/laik/ovs-look/pkg/jsonrpc"
)

// Transaction represents an OVSDB transaction.
type Transaction struct {
	idl        *IDL
	operations []map[string]interface{}
	committed  bool
}

// NewTransaction creates a new transaction.
func (i *IDL) NewTransaction() (*Transaction, error) {
	i.mu.RLock()
	defer i.mu.RUnlock()

	if !i.isConnected {
		return nil, ErrNotConnected
	}
	if i.schema == nil {
		return nil, ErrSchemaNotLoaded
	}

	return &Transaction{
		idl:        i,
		operations: make([]map[string]interface{}, 0),
	}, nil
}

// Insert inserts a new row.
func (t *Transaction) Insert(table string, row data.Row) *Transaction {
	uuid := t.generateUUID()
	op := map[string]interface{}{
		"op":        "insert",
		"table":     table,
		"row":       row,
		"uuid-name": uuid,
	}
	t.operations = append(t.operations, op)
	return t
}

// InsertWithUUID inserts a new row with a named UUID.
func (t *Transaction) InsertWithUUID(table string, row data.Row, uuidName string) *Transaction {
	op := map[string]interface{}{
		"op":        "insert",
		"table":     table,
		"row":       row,
		"uuid-name": uuidName,
	}
	t.operations = append(t.operations, op)
	return t
}

// Update updates rows matching a condition.
func (t *Transaction) Update(table string, where []*data.Condition, row data.Row) *Transaction {
	op := map[string]interface{}{
		"op":    "update",
		"table": table,
		"where": where,
		"row":   row,
	}
	t.operations = append(t.operations, op)
	return t
}

// Delete deletes rows matching a condition.
func (t *Transaction) Delete(table string, where []*data.Condition) *Transaction {
	op := map[string]interface{}{
		"op":    "delete",
		"table": table,
		"where": where,
	}
	t.operations = append(t.operations, op)
	return t
}

// Mutate mutates rows matching a condition.
func (t *Transaction) Mutate(table string, where []*data.Condition, mutations []*data.Mutation) *Transaction {
	op := map[string]interface{}{
		"op":        "mutate",
		"table":     table,
		"where":     where,
		"mutations": mutations,
	}
	t.operations = append(t.operations, op)
	return t
}

// Select selects rows matching a condition.
func (t *Transaction) Select(table string, where []*data.Condition, columns []string) *Transaction {
	op := map[string]interface{}{
		"op":      "select",
		"table":   table,
		"where":   where,
		"columns": columns,
	}
	t.operations = append(t.operations, op)
	return t
}

// Wait waits for a condition.
func (t *Transaction) Wait(table string, where []*data.Condition, columns []string, until string, rows []data.Row, timeout *int) *Transaction {
	op := map[string]interface{}{
		"op":      "wait",
		"table":   table,
		"where":   where,
		"columns": columns,
		"until":   until,
		"rows":    rows,
	}
	if timeout != nil {
		op["timeout"] = *timeout
	}
	t.operations = append(t.operations, op)
	return t
}

// Comment adds a comment operation.
func (t *Transaction) Comment(comment string) *Transaction {
	op := map[string]interface{}{
		"op":      "comment",
		"comment": comment,
	}
	t.operations = append(t.operations, op)
	return t
}

// Abort adds an abort operation.
func (t *Transaction) Abort() *Transaction {
	op := map[string]interface{}{
		"op": "abort",
	}
	t.operations = append(t.operations, op)
	return t
}

// Assert adds an assert operation.
func (t *Transaction) Assert(lock string) *Transaction {
	op := map[string]interface{}{
		"op":   "assert",
		"lock": lock,
	}
	t.operations = append(t.operations, op)
	return t
}

// Commit commits the transaction.
func (t *Transaction) Commit() ([]*data.Result, error) {
	if t.committed {
		return nil, fmt.Errorf("transaction already committed")
	}
	t.committed = true

	t.idl.mu.RLock()
	session := t.idl.session
	database := t.idl.database
	t.idl.mu.RUnlock()

	if session == nil {
		return nil, ErrNotConnected
	}

	// Build the transaction request
	params := []interface{}{database}
	for _, op := range t.operations {
		params = append(params, op)
	}

	reply, err := session.Call("transact", params)
	if err != nil {
		return nil, fmt.Errorf("transact failed: %w", err)
	}

	if reply.Type == jsonrpc.TypeError {
		var errData map[string]string
		reply.GetError(&errData)
		return nil, fmt.Errorf("transact error: %v", errData)
	}

	var rawResults []json.RawMessage
	if err := reply.GetResult(&rawResults); err != nil {
		return nil, err
	}

	results := make([]*data.Result, len(rawResults))
	for i, raw := range rawResults {
		var result data.Result
		if err := json.Unmarshal(raw, &result); err != nil {
			return nil, err
		}
		results[i] = &result
	}

	// Check for errors in results
	for _, result := range results {
		if result.IsError() {
			return results, result.GetError()
		}
	}

	t.idl.mu.Lock()
	t.idl.txnSeqno++
	t.idl.mu.Unlock()

	return results, nil
}

func (t *Transaction) generateUUID() string {
	t.idl.mu.Lock()
	defer t.idl.mu.Unlock()
	t.idl.txnSeqno++
	return fmt.Sprintf("row%d", t.idl.txnSeqno)
}

// DeleteByUUID deletes a row by UUID.
func (t *Transaction) DeleteByUUID(table string, uuid types.UUID) *Transaction {
	return t.Delete(table, []*data.Condition{
		data.NewCondition("_uuid", data.FuncEQ, uuid),
	})
}

// UpdateByUUID updates a row by UUID.
func (t *Transaction) UpdateByUUID(table string, uuid types.UUID, row data.Row) *Transaction {
	return t.Update(table, []*data.Condition{
		data.NewCondition("_uuid", data.FuncEQ, uuid),
	}, row)
}

// MutateByUUID mutates a row by UUID.
func (t *Transaction) MutateByUUID(table string, uuid types.UUID, mutations []*data.Mutation) *Transaction {
	return t.Mutate(table, []*data.Condition{
		data.NewCondition("_uuid", data.FuncEQ, uuid),
	}, mutations)
}
