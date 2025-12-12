// Package data provides OVSDB data representation and manipulation.
package data

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/laik/ovs-look/pkg/db/types"
)

// Common errors.
var (
	ErrInvalidData     = errors.New("invalid data")
	ErrTypeMismatch    = errors.New("type mismatch")
	ErrConstraintError = errors.New("constraint error")
)

// Datum represents an OVSDB datum value.
type Datum interface {
	// Type returns the datum type.
	Type() types.AtomicType
	// ToJSON returns the JSON representation.
	ToJSON() (interface{}, error)
	// Equals returns true if the datums are equal.
	Equals(other Datum) bool
}

// Atom represents a single atomic value.
type Atom struct {
	typ   types.AtomicType
	value interface{}
}

// NewAtom creates a new Atom.
func NewAtom(typ types.AtomicType, value interface{}) *Atom {
	return &Atom{typ: typ, value: value}
}

// NewIntegerAtom creates a new integer atom.
func NewIntegerAtom(v int64) *Atom {
	return &Atom{typ: types.TypeInteger, value: v}
}

// NewRealAtom creates a new real atom.
func NewRealAtom(v float64) *Atom {
	return &Atom{typ: types.TypeReal, value: v}
}

// NewBooleanAtom creates a new boolean atom.
func NewBooleanAtom(v bool) *Atom {
	return &Atom{typ: types.TypeBoolean, value: v}
}

// NewStringAtom creates a new string atom.
func NewStringAtom(v string) *Atom {
	return &Atom{typ: types.TypeString, value: v}
}

// NewUUIDAtom creates a new UUID atom.
func NewUUIDAtom(v types.UUID) *Atom {
	return &Atom{typ: types.TypeUUID, value: v}
}

// Type returns the atom type.
func (a *Atom) Type() types.AtomicType {
	return a.typ
}

// Value returns the atom value.
func (a *Atom) Value() interface{} {
	return a.value
}

// ToJSON returns the JSON representation.
func (a *Atom) ToJSON() (interface{}, error) {
	if a.typ == types.TypeUUID {
		uuid, ok := a.value.(types.UUID)
		if ok {
			return uuid, nil
		}
	}
	return a.value, nil
}

// Equals returns true if the atoms are equal.
func (a *Atom) Equals(other Datum) bool {
	otherAtom, ok := other.(*Atom)
	if !ok {
		return false
	}
	if a.typ != otherAtom.typ {
		return false
	}
	return a.value == otherAtom.value
}

// AsInteger returns the value as an integer.
func (a *Atom) AsInteger() (int64, error) {
	switch v := a.value.(type) {
	case int64:
		return v, nil
	case int:
		return int64(v), nil
	case float64:
		return int64(v), nil
	default:
		return 0, ErrTypeMismatch
	}
}

// AsReal returns the value as a real.
func (a *Atom) AsReal() (float64, error) {
	switch v := a.value.(type) {
	case float64:
		return v, nil
	case int64:
		return float64(v), nil
	case int:
		return float64(v), nil
	default:
		return 0, ErrTypeMismatch
	}
}

// AsBoolean returns the value as a boolean.
func (a *Atom) AsBoolean() (bool, error) {
	v, ok := a.value.(bool)
	if !ok {
		return false, ErrTypeMismatch
	}
	return v, nil
}

// AsString returns the value as a string.
func (a *Atom) AsString() (string, error) {
	v, ok := a.value.(string)
	if !ok {
		return "", ErrTypeMismatch
	}
	return v, nil
}

// AsUUID returns the value as a UUID.
func (a *Atom) AsUUID() (types.UUID, error) {
	v, ok := a.value.(types.UUID)
	if !ok {
		// Try string
		s, ok := a.value.(string)
		if ok {
			return types.NewUUID(s), nil
		}
		return types.UUID{}, ErrTypeMismatch
	}
	return v, nil
}

// Row represents an OVSDB row.
type Row map[string]interface{}

// NewRow creates a new Row.
func NewRow() Row {
	return make(Row)
}

// Set sets a column value.
func (r Row) Set(column string, value interface{}) {
	r[column] = value
}

// Get gets a column value.
func (r Row) Get(column string) (interface{}, bool) {
	v, ok := r[column]
	return v, ok
}

// GetString gets a string column value.
func (r Row) GetString(column string) (string, bool) {
	v, ok := r[column]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// GetInteger gets an integer column value.
func (r Row) GetInteger(column string) (int64, bool) {
	v, ok := r[column]
	if !ok {
		return 0, false
	}
	switch val := v.(type) {
	case int64:
		return val, true
	case int:
		return int64(val), true
	case float64:
		return int64(val), true
	default:
		return 0, false
	}
}

// GetBoolean gets a boolean column value.
func (r Row) GetBoolean(column string) (bool, bool) {
	v, ok := r[column]
	if !ok {
		return false, false
	}
	b, ok := v.(bool)
	return b, ok
}

// GetUUID gets a UUID column value.
func (r Row) GetUUID(column string) (types.UUID, bool) {
	v, ok := r[column]
	if !ok {
		return types.UUID{}, false
	}
	switch val := v.(type) {
	case types.UUID:
		return val, true
	case string:
		return types.NewUUID(val), true
	default:
		return types.UUID{}, false
	}
}

// GetSet gets a set column value.
func (r Row) GetSet(column string) (types.OvsSet, bool) {
	v, ok := r[column]
	if !ok {
		return types.OvsSet{}, false
	}
	set, ok := v.(types.OvsSet)
	return set, ok
}

// GetMap gets a map column value.
func (r Row) GetMap(column string) (types.OvsMap, bool) {
	v, ok := r[column]
	if !ok {
		return types.OvsMap{}, false
	}
	m, ok := v.(types.OvsMap)
	return m, ok
}

// RowUpdate represents a row update operation.
type RowUpdate struct {
	Old     Row `json:"old,omitempty"`
	New     Row `json:"new,omitempty"`
	Initial Row `json:"initial,omitempty"`
	Insert  Row `json:"insert,omitempty"`
	Delete  Row `json:"delete,omitempty"`
	Modify  Row `json:"modify,omitempty"`
}

// IsInsert returns true if this is an insert operation.
func (ru *RowUpdate) IsInsert() bool {
	return ru.New != nil && ru.Old == nil
}

// IsDelete returns true if this is a delete operation.
func (ru *RowUpdate) IsDelete() bool {
	return ru.Old != nil && ru.New == nil
}

// IsModify returns true if this is a modify operation.
func (ru *RowUpdate) IsModify() bool {
	return ru.Old != nil && ru.New != nil
}

// TableUpdates represents updates to a table.
type TableUpdates map[string]*RowUpdate

// TableUpdates2 represents updates to a table (version 2).
type TableUpdates2 map[string]*RowUpdate

// DatabaseUpdates represents updates to a database.
type DatabaseUpdates map[string]TableUpdates

// Condition represents a condition for a query.
type Condition struct {
	Column   string      `json:"-"`
	Function string      `json:"-"`
	Value    interface{} `json:"-"`
}

// MarshalJSON implements json.Marshaler.
func (c *Condition) MarshalJSON() ([]byte, error) {
	return json.Marshal([]interface{}{c.Column, c.Function, c.Value})
}

// UnmarshalJSON implements json.Unmarshaler.
func (c *Condition) UnmarshalJSON(data []byte) error {
	var arr []json.RawMessage
	if err := json.Unmarshal(data, &arr); err != nil {
		return err
	}
	if len(arr) != 3 {
		return ErrInvalidData
	}

	if err := json.Unmarshal(arr[0], &c.Column); err != nil {
		return err
	}
	if err := json.Unmarshal(arr[1], &c.Function); err != nil {
		return err
	}
	if err := json.Unmarshal(arr[2], &c.Value); err != nil {
		return err
	}
	return nil
}

// Mutation represents a mutation operation.
type Mutation struct {
	Column   string      `json:"-"`
	Mutator  string      `json:"-"`
	Value    interface{} `json:"-"`
}

// MarshalJSON implements json.Marshaler.
func (m *Mutation) MarshalJSON() ([]byte, error) {
	return json.Marshal([]interface{}{m.Column, m.Mutator, m.Value})
}

// UnmarshalJSON implements json.Unmarshaler.
func (m *Mutation) UnmarshalJSON(data []byte) error {
	var arr []json.RawMessage
	if err := json.Unmarshal(data, &arr); err != nil {
		return err
	}
	if len(arr) != 3 {
		return ErrInvalidData
	}

	if err := json.Unmarshal(arr[0], &m.Column); err != nil {
		return err
	}
	if err := json.Unmarshal(arr[1], &m.Mutator); err != nil {
		return err
	}
	if err := json.Unmarshal(arr[2], &m.Value); err != nil {
		return err
	}
	return nil
}

// Equals compares two conditions.
func NewCondition(column, function string, value interface{}) *Condition {
	return &Condition{
		Column:   column,
		Function: function,
		Value:    value,
	}
}

// Common condition functions.
const (
	FuncLT       = "<"
	FuncLE       = "<="
	FuncEQ       = "=="
	FuncNE       = "!="
	FuncGE       = ">="
	FuncGT       = ">"
	FuncIncludes = "includes"
	FuncExcludes = "excludes"
)

// NewMutation creates a new Mutation.
func NewMutation(column, mutator string, value interface{}) *Mutation {
	return &Mutation{
		Column:  column,
		Mutator: mutator,
		Value:   value,
	}
}

// Common mutators.
const (
	MutatorSum    = "+="
	MutatorDiff   = "-="
	MutatorProd   = "*="
	MutatorQuot   = "/="
	MutatorMod    = "%="
	MutatorInsert = "insert"
	MutatorDelete = "delete"
)

// Result represents an operation result.
type Result struct {
	Count   *int           `json:"count,omitempty"`
	UUID    *types.UUID    `json:"uuid,omitempty"`
	Rows    []Row          `json:"rows,omitempty"`
	Error   string         `json:"error,omitempty"`
	Details string         `json:"details,omitempty"`
}

// IsError returns true if the result is an error.
func (r *Result) IsError() bool {
	return r.Error != ""
}

// GetError returns the error if present.
func (r *Result) GetError() error {
	if r.Error != "" {
		return fmt.Errorf("%s: %s", r.Error, r.Details)
	}
	return nil
}
