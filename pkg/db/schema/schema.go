// Package schema provides OVSDB schema parsing and representation.
package schema

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/laik/ovs-look/pkg/db/types"
)

// Common errors.
var (
	ErrInvalidSchema  = errors.New("invalid schema")
	ErrTableNotFound  = errors.New("table not found")
	ErrColumnNotFound = errors.New("column not found")
)

// DatabaseSchema represents an OVSDB database schema.
type DatabaseSchema struct {
	Name     string                  `json:"name"`
	Version  string                  `json:"version,omitempty"`
	Checksum string                  `json:"cksum,omitempty"`
	Tables   map[string]*TableSchema `json:"tables"`
}

// TableSchema represents an OVSDB table schema.
type TableSchema struct {
	Name    string                   `json:"-"`
	Columns map[string]*ColumnSchema `json:"columns"`
	MaxRows *int                     `json:"maxRows,omitempty"`
	IsRoot  bool                     `json:"isRoot,omitempty"`
	Indexes [][]string               `json:"indexes,omitempty"`
}

// ColumnSchema represents an OVSDB column schema.
type ColumnSchema struct {
	Name      string      `json:"-"`
	Type      *ColumnType `json:"type"`
	Ephemeral bool        `json:"ephemeral,omitempty"`
	Mutable   bool        `json:"mutable"`
}

// ColumnType represents an OVSDB column type.
type ColumnType struct {
	Key   *BaseType   `json:"key,omitempty"`
	Value *BaseType   `json:"value,omitempty"`
	Min   int         `json:"min,omitempty"`
	Max   interface{} `json:"max,omitempty"` // int or "unlimited"
}

// BaseType represents an OVSDB base type.
type BaseType struct {
	Type       string   `json:"type,omitempty"`
	Enum       []string `json:"enum,omitempty"`
	MinInteger *int64   `json:"minInteger,omitempty"`
	MaxInteger *int64   `json:"maxInteger,omitempty"`
	MinReal    *float64 `json:"minReal,omitempty"`
	MaxReal    *float64 `json:"maxReal,omitempty"`
	MinLength  *int     `json:"minLength,omitempty"`
	MaxLength  *int     `json:"maxLength,omitempty"`
	RefTable   string   `json:"refTable,omitempty"`
	RefType    string   `json:"refType,omitempty"`
}

// LoadSchemaFromFile loads a schema from a JSON file.
func LoadSchemaFromFile(path string) (*DatabaseSchema, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadSchema(data)
}

// LoadSchema loads a schema from JSON data.
func LoadSchema(data []byte) (*DatabaseSchema, error) {
	var schema DatabaseSchema
	if err := json.Unmarshal(data, &schema); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSchema, err)
	}

	// Set names on tables and columns
	for name, table := range schema.Tables {
		table.Name = name
		for colName, col := range table.Columns {
			col.Name = colName
			if col.Type == nil {
				// Default column type
				col.Type = &ColumnType{
					Key: &BaseType{Type: "string"},
					Min: 1,
					Max: 1,
				}
			}
		}
	}

	return &schema, nil
}

// GetTable returns the schema for a table.
func (s *DatabaseSchema) GetTable(name string) (*TableSchema, error) {
	table, ok := s.Tables[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrTableNotFound, name)
	}
	return table, nil
}

// GetColumn returns the schema for a column.
func (t *TableSchema) GetColumn(name string) (*ColumnSchema, error) {
	col, ok := t.Columns[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrColumnNotFound, name)
	}
	return col, nil
}

// IsScalar returns true if the column is a scalar (not a set or map).
func (c *ColumnSchema) IsScalar() bool {
	if c.Type == nil {
		return true
	}
	return c.Type.Min == 1 && c.Type.MaxCount() == 1
}

// IsSet returns true if the column is a set.
func (c *ColumnSchema) IsSet() bool {
	if c.Type == nil {
		return false
	}
	return c.Type.Value == nil && (c.Type.Max == "unlimited" || c.Type.MaxCount() > 1)
}

// IsMap returns true if the column is a map.
func (c *ColumnSchema) IsMap() bool {
	if c.Type == nil {
		return false
	}
	return c.Type.Value != nil
}

// IsOptional returns true if the column is optional.
func (c *ColumnSchema) IsOptional() bool {
	if c.Type == nil {
		return false
	}
	return c.Type.Min == 0
}

// MaxCount returns the maximum count for this column type.
func (c *ColumnType) MaxCount() int {
	switch v := c.Max.(type) {
	case int:
		return v
	case float64:
		return int(v)
	case string:
		if v == "unlimited" {
			return -1
		}
	}
	return 1
}

// GetAtomicType returns the atomic type for the base type.
func (b *BaseType) GetAtomicType() types.AtomicType {
	t, _ := types.AtomicTypeFromString(b.Type)
	return t
}

// UnmarshalJSON implements custom unmarshaling for ColumnType.
func (c *ColumnType) UnmarshalJSON(data []byte) error {
	// Try to parse as a simple string (atomic type)
	var simpleType string
	if err := json.Unmarshal(data, &simpleType); err == nil {
		c.Key = &BaseType{Type: simpleType}
		c.Min = 1
		c.Max = 1
		return nil
	}

	// Try to parse as object
	type rawColumnType struct {
		Key   json.RawMessage `json:"key"`
		Value json.RawMessage `json:"value,omitempty"`
		Min   int             `json:"min,omitempty"`
		Max   interface{}     `json:"max,omitempty"`
	}

	var raw rawColumnType
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	// Parse key
	if raw.Key != nil {
		c.Key = &BaseType{}
		// Try as string first
		var keyStr string
		if err := json.Unmarshal(raw.Key, &keyStr); err == nil {
			c.Key.Type = keyStr
		} else {
			// Parse as object
			if err := json.Unmarshal(raw.Key, c.Key); err != nil {
				return err
			}
		}
	}

	// Parse value
	if raw.Value != nil {
		c.Value = &BaseType{}
		var valueStr string
		if err := json.Unmarshal(raw.Value, &valueStr); err == nil {
			c.Value.Type = valueStr
		} else {
			if err := json.Unmarshal(raw.Value, c.Value); err != nil {
				return err
			}
		}
	}

	c.Min = raw.Min
	c.Max = raw.Max

	// Default values
	if c.Min == 0 && c.Max == nil {
		c.Min = 1
		c.Max = 1
	}

	return nil
}

// UnmarshalJSON implements custom unmarshaling for ColumnSchema.
func (c *ColumnSchema) UnmarshalJSON(data []byte) error {
	type rawColumn struct {
		Type      json.RawMessage `json:"type"`
		Ephemeral bool            `json:"ephemeral,omitempty"`
		Mutable   *bool           `json:"mutable,omitempty"`
	}

	var raw rawColumn
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	c.Ephemeral = raw.Ephemeral
	if raw.Mutable != nil {
		c.Mutable = *raw.Mutable
	} else {
		c.Mutable = true // default
	}

	if raw.Type != nil {
		c.Type = &ColumnType{}
		if err := json.Unmarshal(raw.Type, c.Type); err != nil {
			return err
		}
	}

	return nil
}

// TableNames returns a list of table names.
func (s *DatabaseSchema) TableNames() []string {
	names := make([]string, 0, len(s.Tables))
	for name := range s.Tables {
		names = append(names, name)
	}
	return names
}

// ColumnNames returns a list of column names for a table.
func (t *TableSchema) ColumnNames() []string {
	names := make([]string, 0, len(t.Columns))
	for name := range t.Columns {
		names = append(names, name)
	}
	return names
}
