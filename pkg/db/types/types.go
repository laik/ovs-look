// Package types provides OVSDB type definitions.
package types

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Common errors.
var (
	ErrInvalidType  = errors.New("invalid type")
	ErrInvalidValue = errors.New("invalid value")
	ErrTypeMismatch = errors.New("type mismatch")
)

// AtomicType represents an OVSDB atomic type.
type AtomicType int

const (
	// TypeVoid represents the void type.
	TypeVoid AtomicType = iota
	// TypeInteger represents an integer type.
	TypeInteger
	// TypeReal represents a real (floating-point) type.
	TypeReal
	// TypeBoolean represents a boolean type.
	TypeBoolean
	// TypeString represents a string type.
	TypeString
	// TypeUUID represents a UUID type.
	TypeUUID
)

// String returns the string representation of an atomic type.
func (t AtomicType) String() string {
	switch t {
	case TypeVoid:
		return "void"
	case TypeInteger:
		return "integer"
	case TypeReal:
		return "real"
	case TypeBoolean:
		return "boolean"
	case TypeString:
		return "string"
	case TypeUUID:
		return "uuid"
	default:
		return "unknown"
	}
}

// AtomicTypeFromString converts a string to an AtomicType.
func AtomicTypeFromString(s string) (AtomicType, error) {
	switch s {
	case "void":
		return TypeVoid, nil
	case "integer":
		return TypeInteger, nil
	case "real":
		return TypeReal, nil
	case "boolean":
		return TypeBoolean, nil
	case "string":
		return TypeString, nil
	case "uuid":
		return TypeUUID, nil
	default:
		return TypeVoid, fmt.Errorf("%w: %s", ErrInvalidType, s)
	}
}

// MarshalJSON implements json.Marshaler.
func (t AtomicType) MarshalJSON() ([]byte, error) {
	return json.Marshal(t.String())
}

// UnmarshalJSON implements json.Unmarshaler.
func (t *AtomicType) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	at, err := AtomicTypeFromString(s)
	if err != nil {
		return err
	}
	*t = at
	return nil
}

// BaseType represents an OVSDB base type with optional constraints.
type BaseType struct {
	Type       AtomicType `json:"type"`
	Enum       []string   `json:"enum,omitempty"`
	MinInteger *int64     `json:"minInteger,omitempty"`
	MaxInteger *int64     `json:"maxInteger,omitempty"`
	MinReal    *float64   `json:"minReal,omitempty"`
	MaxReal    *float64   `json:"maxReal,omitempty"`
	MinLength  *int       `json:"minLength,omitempty"`
	MaxLength  *int       `json:"maxLength,omitempty"`
	RefTable   string     `json:"refTable,omitempty"`
	RefType    string     `json:"refType,omitempty"`
}

// NewBaseType creates a new base type.
func NewBaseType(t AtomicType) *BaseType {
	return &BaseType{Type: t}
}

// Type represents an OVSDB column type.
type Type struct {
	Key   *BaseType   `json:"key,omitempty"`
	Value *BaseType   `json:"value,omitempty"`
	Min   int         `json:"min"`
	Max   interface{} `json:"max,omitempty"` // int or "unlimited"
}

// NewType creates a new type with a single key.
func NewType(key AtomicType) *Type {
	return &Type{
		Key: NewBaseType(key),
		Min: 1,
		Max: 1,
	}
}

// NewMapType creates a new map type.
func NewMapType(key, value AtomicType) *Type {
	return &Type{
		Key:   NewBaseType(key),
		Value: NewBaseType(value),
		Min:   0,
		Max:   "unlimited",
	}
}

// NewSetType creates a new set type.
func NewSetType(key AtomicType) *Type {
	return &Type{
		Key: NewBaseType(key),
		Min: 0,
		Max: "unlimited",
	}
}

// IsScalar returns true if the type is a scalar (not a set or map).
func (t *Type) IsScalar() bool {
	return t.Min == 1 && t.Max == 1
}

// IsSet returns true if the type is a set.
func (t *Type) IsSet() bool {
	return t.Value == nil && (t.Max == "unlimited" || (t.Max != nil && t.Max != 1))
}

// IsMap returns true if the type is a map.
func (t *Type) IsMap() bool {
	return t.Value != nil
}

// IsOptional returns true if the type is optional (min=0).
func (t *Type) IsOptional() bool {
	return t.Min == 0
}

// MaxCount returns the maximum count, or -1 for unlimited.
func (t *Type) MaxCount() int {
	switch v := t.Max.(type) {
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

// UUID represents an OVSDB UUID.
type UUID struct {
	GoUUID string
}

// NewUUID creates a new UUID.
func NewUUID(uuid string) UUID {
	return UUID{GoUUID: uuid}
}

// NewNamedUUID creates a named UUID reference.
func NewNamedUUID(name string) UUID {
	return UUID{GoUUID: name}
}

// String returns the UUID string.
func (u UUID) String() string {
	return u.GoUUID
}

// IsNamed returns true if this is a named UUID.
func (u UUID) IsNamed() bool {
	// Named UUIDs don't have the standard UUID format
	return len(u.GoUUID) > 0 && u.GoUUID[0] != '@' && len(u.GoUUID) != 36
}

// MarshalJSON implements json.Marshaler.
func (u UUID) MarshalJSON() ([]byte, error) {
	if u.IsNamed() {
		return json.Marshal([]interface{}{"named-uuid", u.GoUUID})
	}
	return json.Marshal([]interface{}{"uuid", u.GoUUID})
}

// UnmarshalJSON implements json.Unmarshaler.
func (u *UUID) UnmarshalJSON(data []byte) error {
	// Try to parse as array first
	var arr []interface{}
	if err := json.Unmarshal(data, &arr); err == nil {
		if len(arr) == 2 {
			typ, ok1 := arr[0].(string)
			val, ok2 := arr[1].(string)
			if ok1 && ok2 && (typ == "uuid" || typ == "named-uuid") {
				u.GoUUID = val
				return nil
			}
		}
	}

	// Try to parse as string
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		u.GoUUID = s
		return nil
	}

	return ErrInvalidValue
}

// OvsSet represents an OVSDB set.
type OvsSet struct {
	GoSet []interface{}
}

// NewOvsSet creates a new OvsSet.
func NewOvsSet(values []interface{}) OvsSet {
	return OvsSet{GoSet: values}
}

// MarshalJSON implements json.Marshaler.
func (s OvsSet) MarshalJSON() ([]byte, error) {
	if len(s.GoSet) == 0 {
		return json.Marshal([]interface{}{"set", []interface{}{}})
	}
	if len(s.GoSet) == 1 {
		// Single element sets can be represented as just the element
		return json.Marshal(s.GoSet[0])
	}
	return json.Marshal([]interface{}{"set", s.GoSet})
}

// UnmarshalJSON implements json.Unmarshaler.
func (s *OvsSet) UnmarshalJSON(data []byte) error {
	// Try to parse as array with "set" prefix
	var arr []json.RawMessage
	if err := json.Unmarshal(data, &arr); err == nil {
		if len(arr) == 2 {
			var prefix string
			if err := json.Unmarshal(arr[0], &prefix); err == nil && prefix == "set" {
				var values []interface{}
				if err := json.Unmarshal(arr[1], &values); err != nil {
					return err
				}
				s.GoSet = values
				return nil
			}
		}
	}

	// Try as single value
	var single interface{}
	if err := json.Unmarshal(data, &single); err != nil {
		return err
	}
	s.GoSet = []interface{}{single}
	return nil
}

// OvsMap represents an OVSDB map.
type OvsMap struct {
	GoMap map[interface{}]interface{}
}

// NewOvsMap creates a new OvsMap.
func NewOvsMap(m map[interface{}]interface{}) OvsMap {
	return OvsMap{GoMap: m}
}

// MarshalJSON implements json.Marshaler.
func (m OvsMap) MarshalJSON() ([]byte, error) {
	pairs := make([][]interface{}, 0, len(m.GoMap))
	for k, v := range m.GoMap {
		pairs = append(pairs, []interface{}{k, v})
	}
	return json.Marshal([]interface{}{"map", pairs})
}

// UnmarshalJSON implements json.Unmarshaler.
func (m *OvsMap) UnmarshalJSON(data []byte) error {
	var arr []json.RawMessage
	if err := json.Unmarshal(data, &arr); err != nil {
		return err
	}

	if len(arr) != 2 {
		return ErrInvalidValue
	}

	var prefix string
	if err := json.Unmarshal(arr[0], &prefix); err != nil {
		return err
	}
	if prefix != "map" {
		return ErrInvalidValue
	}

	var pairs [][]interface{}
	if err := json.Unmarshal(arr[1], &pairs); err != nil {
		return err
	}

	m.GoMap = make(map[interface{}]interface{})
	for _, pair := range pairs {
		if len(pair) != 2 {
			return ErrInvalidValue
		}
		m.GoMap[pair[0]] = pair[1]
	}
	return nil
}
