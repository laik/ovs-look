// Package jsonrpc provides JSON-RPC protocol implementation for OVS.
package jsonrpc

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/laik/ovs-look/pkg/vlog"
)

var log = vlog.New("jsonrpc")

// MessageType represents the type of JSON-RPC message.
type MessageType int

const (
	// TypeRequest is a request message.
	TypeRequest MessageType = iota
	// TypeNotify is a notification message.
	TypeNotify
	// TypeReply is a successful reply message.
	TypeReply
	// TypeError is an error reply message.
	TypeError
)

// String returns the string representation of a message type.
func (t MessageType) String() string {
	switch t {
	case TypeRequest:
		return "request"
	case TypeNotify:
		return "notification"
	case TypeReply:
		return "reply"
	case TypeError:
		return "error"
	default:
		return "unknown"
	}
}

// Message represents a JSON-RPC message.
type Message struct {
	Type   MessageType     `json:"-"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
	ID     *uint64         `json:"id,omitempty"`
}

// nextID is the global message ID counter.
var nextID uint64

func getNextID() uint64 {
	return atomic.AddUint64(&nextID, 1) - 1
}

// NewRequest creates a new request message.
func NewRequest(method string, params interface{}) (*Message, error) {
	paramsJSON, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	id := getNextID()
	return &Message{
		Type:   TypeRequest,
		Method: method,
		Params: paramsJSON,
		ID:     &id,
	}, nil
}

// NewNotify creates a new notification message.
func NewNotify(method string, params interface{}) (*Message, error) {
	paramsJSON, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	return &Message{
		Type:   TypeNotify,
		Method: method,
		Params: paramsJSON,
	}, nil
}

// NewReply creates a new reply message.
func NewReply(result interface{}, id uint64) (*Message, error) {
	resultJSON, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	return &Message{
		Type:   TypeReply,
		Result: resultJSON,
		ID:     &id,
	}, nil
}

// NewError creates a new error reply message.
func NewError(errData interface{}, id uint64) (*Message, error) {
	errJSON, err := json.Marshal(errData)
	if err != nil {
		return nil, err
	}
	return &Message{
		Type:  TypeError,
		Error: errJSON,
		ID:    &id,
	}, nil
}

// Validate checks if the message is valid.
func (m *Message) Validate() error {
	switch m.Type {
	case TypeRequest:
		if m.Method == "" {
			return errors.New("request must have method")
		}
		if m.ID == nil {
			return errors.New("request must have id")
		}
	case TypeNotify:
		if m.Method == "" {
			return errors.New("notification must have method")
		}
		if m.ID != nil {
			return errors.New("notification must not have id")
		}
	case TypeReply:
		if m.ID == nil {
			return errors.New("reply must have id")
		}
		if m.Method != "" {
			return errors.New("reply must not have method")
		}
	case TypeError:
		if m.ID == nil {
			return errors.New("error must have id")
		}
		if m.Method != "" {
			return errors.New("error must not have method")
		}
	default:
		return fmt.Errorf("invalid message type: %d", m.Type)
	}
	return nil
}

// MarshalJSON implements json.Marshaler.
func (m *Message) MarshalJSON() ([]byte, error) {
	type rawMessage struct {
		Method string          `json:"method,omitempty"`
		Params json.RawMessage `json:"params,omitempty"`
		Result json.RawMessage `json:"result,omitempty"`
		Error  json.RawMessage `json:"error,omitempty"`
		ID     *uint64         `json:"id,omitempty"`
	}

	raw := rawMessage{
		Method: m.Method,
		Params: m.Params,
		ID:     m.ID,
	}

	// Include result/error based on message type
	if m.Type == TypeReply || m.Type == TypeError {
		raw.Result = m.Result
		raw.Error = m.Error
	}

	return json.Marshal(raw)
}

// UnmarshalJSON implements json.Unmarshaler.
func (m *Message) UnmarshalJSON(data []byte) error {
	type rawMessage struct {
		Method string          `json:"method,omitempty"`
		Params json.RawMessage `json:"params,omitempty"`
		Result json.RawMessage `json:"result,omitempty"`
		Error  json.RawMessage `json:"error,omitempty"`
		ID     *uint64         `json:"id,omitempty"`
	}

	var raw rawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	m.Method = raw.Method
	m.Params = raw.Params
	m.Result = raw.Result
	m.Error = raw.Error
	m.ID = raw.ID

	// Determine message type
	if raw.Result != nil && string(raw.Result) != "null" {
		m.Type = TypeReply
	} else if raw.Error != nil && string(raw.Error) != "null" {
		m.Type = TypeError
	} else if raw.ID != nil {
		m.Type = TypeRequest
	} else {
		m.Type = TypeNotify
	}

	return nil
}

// String returns a string representation of the message.
func (m *Message) String() string {
	parts := []string{m.Type.String()}
	if m.Method != "" {
		parts = append(parts, fmt.Sprintf("method=%q", m.Method))
	}
	if m.Params != nil {
		parts = append(parts, fmt.Sprintf("params=%s", string(m.Params)))
	}
	if m.Result != nil {
		parts = append(parts, fmt.Sprintf("result=%s", string(m.Result)))
	}
	if m.Error != nil {
		parts = append(parts, fmt.Sprintf("error=%s", string(m.Error)))
	}
	if m.ID != nil {
		parts = append(parts, fmt.Sprintf("id=%d", *m.ID))
	}
	return fmt.Sprintf("{%s}", parts)
}

// GetParams unmarshals the params into the given value.
func (m *Message) GetParams(v interface{}) error {
	return json.Unmarshal(m.Params, v)
}

// GetResult unmarshals the result into the given value.
func (m *Message) GetResult(v interface{}) error {
	return json.Unmarshal(m.Result, v)
}

// GetError unmarshals the error into the given value.
func (m *Message) GetError(v interface{}) error {
	return json.Unmarshal(m.Error, v)
}
