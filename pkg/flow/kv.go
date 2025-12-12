// kv.go provides key-value parsing for OVS flows.
package flow

import (
	"errors"
	"regexp"
	"strings"
)

// Common errors.
var (
	ErrParse = errors.New("parse error")
)

// KeyMetadata contains metadata about a key-value pair.
type KeyMetadata struct {
	KPos     int    // Position of the keyword in the parent string
	VPos     int    // Position of the value in the parent string
	KString  string // The keyword string as found in the flow string
	VString  string // The value as found in the flow string
	Delim    string // The delimiter between key and value
	EndDelim string // The end delimiter
}

// NewKeyMetadata creates a new KeyMetadata.
func NewKeyMetadata(kpos, vpos int, kstring, vstring, delim, endDelim string) *KeyMetadata {
	return &KeyMetadata{
		KPos:     kpos,
		VPos:     vpos,
		KString:  kstring,
		VString:  vstring,
		Delim:    delim,
		EndDelim: endDelim,
	}
}

// KeyValue represents a key-value pair from a flow.
type KeyValue struct {
	Key   string       // The key string
	Value interface{}  // The value data
	Meta  *KeyMetadata // The key metadata
}

// NewKeyValue creates a new KeyValue.
func NewKeyValue(key string, value interface{}, meta *KeyMetadata) *KeyValue {
	return &KeyValue{
		Key:   key,
		Value: value,
		Meta:  meta,
	}
}

// Decoder is a function that decodes a value string.
type Decoder func(string) (interface{}, error)

// KVDecoders holds decoders for key-value parsing.
type KVDecoders struct {
	decoders    map[string]Decoder
	defaultDec  func(string, string) (string, interface{}, error)
	defaultFree func(string) (string, interface{}, error)
	ignoreCase  bool
	strict      bool
}

// NewKVDecoders creates a new KVDecoders.
func NewKVDecoders() *KVDecoders {
	return &KVDecoders{
		decoders:   make(map[string]Decoder),
		ignoreCase: false,
		strict:     true,
	}
}

// SetDecoder sets a decoder for a specific key.
func (d *KVDecoders) SetDecoder(key string, decoder Decoder) {
	if d.ignoreCase {
		key = strings.ToLower(key)
	}
	d.decoders[key] = decoder
}

// SetDefault sets the default decoder.
func (d *KVDecoders) SetDefault(dec func(string, string) (string, interface{}, error)) {
	d.defaultDec = dec
}

// SetDefaultFree sets the default decoder for free keywords.
func (d *KVDecoders) SetDefaultFree(dec func(string) (string, interface{}, error)) {
	d.defaultFree = dec
}

// SetIgnoreCase sets whether to ignore case when matching keys.
func (d *KVDecoders) SetIgnoreCase(ignore bool) {
	d.ignoreCase = ignore
}

// SetStrict sets strict mode.
func (d *KVDecoders) SetStrict(strict bool) {
	d.strict = strict
}

// Decode decodes a key-value pair.
func (d *KVDecoders) Decode(key, valueStr string) (string, interface{}, error) {
	lookupKey := key
	if d.ignoreCase {
		lookupKey = strings.ToLower(key)
	}

	if decoder, ok := d.decoders[lookupKey]; ok {
		val, err := decoder(valueStr)
		return key, val, err
	}

	if valueStr != "" {
		if d.defaultDec != nil {
			return d.defaultDec(key, valueStr)
		}
		if d.strict {
			return "", nil, errors.New("no decoder found for key: " + key)
		}
		return key, DecodeDefault(valueStr), nil
	}

	// Free keyword (no value)
	if d.defaultFree != nil {
		return d.defaultFree(key)
	}
	return key, true, nil
}

// Patterns for parsing.
var (
	delimPattern = regexp.MustCompile(`(\(|=|:|,|\n|\r|\t)`)
	parenthesis  = regexp.MustCompile(`(\(|\))`)
	endPattern   = regexp.MustCompile(`( |,|\n|\r|\t)`)
)

// Separators for key-value pairs.
var separators = map[byte]bool{' ': true, ',': true}

// KVParser parses key-value pairs from a string.
type KVParser struct {
	decoders *KVDecoders
	keyval   []*KeyValue
	str      string
}

// NewKVParser creates a new KVParser.
func NewKVParser(str string, decoders *KVDecoders) *KVParser {
	if decoders == nil {
		decoders = NewKVDecoders()
	}
	return &KVParser{
		decoders: decoders,
		keyval:   make([]*KeyValue, 0),
		str:      str,
	}
}

// Keys returns all parsed keys.
func (p *KVParser) Keys() []string {
	keys := make([]string, len(p.keyval))
	for i, kv := range p.keyval {
		keys[i] = kv.Key
	}
	return keys
}

// KV returns all parsed key-value pairs.
func (p *KVParser) KV() []*KeyValue {
	return p.keyval
}

// Parse parses the key-value pairs in the string.
func (p *KVParser) Parse() error {
	kpos := 0
	for kpos < len(p.str) && p.str[kpos] != '\n' {
		// Skip separator characters
		if separators[p.str[kpos]] {
			kpos++
			continue
		}

		// Find the next delimiter
		keyword, delimiter, rest := p.splitAtDelim(p.str[kpos:])
		if keyword == "" && delimiter == "" {
			break
		}

		valueStr := ""
		vpos := kpos + len(keyword) + 1
		endDelim := ""

		switch delimiter {
		case "=", ":":
			// Find end of value
			parts := endPattern.Split(rest, 2)
			valueStr = parts[0]
			kpos = vpos + len(valueStr)

		case "(":
			// Find matching ")"
			level := 1
			index := 0
			for i := 0; i < len(rest); i++ {
				if rest[i] == '(' {
					level++
				} else if rest[i] == ')' {
					level--
				}
				index++
				if level == 0 {
					break
				}
			}
			if level != 0 {
				return errors.New("failed to find matching ')'")
			}
			valueStr = rest[:index-1]
			endDelim = ")"
			kpos = vpos + len(valueStr) + 1

		case ",", "\n", "\r", "\t", "":
			// Free keyword
			kpos = kpos + len(keyword)
			if delimiter != "" {
				kpos++
			}
			vpos = kpos

		default:
			kpos++
			continue
		}

		// Decode the key-value
		key, value, err := p.decoders.Decode(keyword, valueStr)
		if err != nil {
			return err
		}

		meta := NewKeyMetadata(kpos-len(keyword)-len(valueStr)-1, vpos-1, keyword, valueStr, delimiter, endDelim)
		p.keyval = append(p.keyval, NewKeyValue(key, value, meta))
	}

	return nil
}

func (p *KVParser) splitAtDelim(s string) (keyword, delim, rest string) {
	parts := delimPattern.Split(s, 2)
	if len(parts) == 1 {
		return parts[0], "", ""
	}

	// Find the delimiter
	loc := delimPattern.FindStringIndex(s)
	if loc == nil {
		return s, "", ""
	}

	keyword = s[:loc[0]]
	delim = s[loc[0]:loc[1]]
	rest = s[loc[1]:]
	return
}
