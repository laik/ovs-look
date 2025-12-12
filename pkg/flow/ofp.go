// ofp.go provides OpenFlow flow parsing.
package flow

import (
	"regexp"
	"strings"
)

// OFPFlow represents an OpenFlow flow.
type OFPFlow struct {
	*Flow
}

// OFPFlowParser parses OpenFlow flows.
type OFPFlowParser struct {
	decoders *KVDecoders
}

// NewOFPFlowParser creates a new OpenFlow flow parser.
func NewOFPFlowParser() *OFPFlowParser {
	return &OFPFlowParser{
		decoders: newOFPDecoders(),
	}
}

// Parse parses an OpenFlow flow string.
func (p *OFPFlowParser) Parse(flowStr string) (*OFPFlow, error) {
	flowStr = strings.TrimSpace(flowStr)
	if flowStr == "" {
		return nil, ErrParse
	}

	sections := make([]*Section, 0)

	// Find actions section
	actionsIdx := strings.Index(flowStr, "actions=")
	if actionsIdx == -1 {
		// No actions, parse entire string as match
		matchSection, err := p.parseMatch(flowStr, 0)
		if err != nil {
			return nil, err
		}
		sections = append(sections, matchSection)
	} else {
		// Parse info and match before actions
		preActions := flowStr[:actionsIdx]

		// Try to find where info ends and match begins
		// Info typically ends with comma before match fields
		infoSection, matchSection, err := p.parseInfoAndMatch(preActions)
		if err != nil {
			return nil, err
		}

		if infoSection != nil {
			sections = append(sections, infoSection)
		}
		if matchSection != nil {
			sections = append(sections, matchSection)
		}

		// Parse actions
		actionsStr := flowStr[actionsIdx+8:] // len("actions=") = 8
		actionsSection, err := p.parseActions(actionsStr, actionsIdx+8)
		if err != nil {
			return nil, err
		}
		sections = append(sections, actionsSection)
	}

	flow := NewFlow(sections, flowStr, nil)
	return &OFPFlow{Flow: flow}, nil
}

// parseInfoAndMatch parses the info and match sections.
func (p *OFPFlowParser) parseInfoAndMatch(str string) (*Section, *Section, error) {
	str = strings.TrimSpace(str)
	str = strings.TrimSuffix(str, ",")
	str = strings.TrimSuffix(str, " ")

	// Parse as key-value pairs
	parser := NewKVParser(str, p.decoders)
	if err := parser.Parse(); err != nil {
		return nil, nil, err
	}

	kvs := parser.KV()
	if len(kvs) == 0 {
		return nil, nil, nil
	}

	// Separate info and match fields
	infoKVs := make([]*KeyValue, 0)
	matchKVs := make([]*KeyValue, 0)

	for _, kv := range kvs {
		if isInfoField(kv.Key) {
			infoKVs = append(infoKVs, kv)
		} else {
			matchKVs = append(matchKVs, kv)
		}
	}

	var infoSection *Section
	var matchSection *Section

	if len(infoKVs) > 0 {
		infoSection = NewSection("info", 0, "", infoKVs, false)
	}
	if len(matchKVs) > 0 {
		matchSection = NewSection("match", 0, "", matchKVs, false)
	}

	return infoSection, matchSection, nil
}

// parseMatch parses the match section.
func (p *OFPFlowParser) parseMatch(str string, pos int) (*Section, error) {
	parser := NewKVParser(str, p.decoders)
	if err := parser.Parse(); err != nil {
		return nil, err
	}
	return NewSection("match", pos, str, parser.KV(), false), nil
}

// parseActions parses the actions section.
func (p *OFPFlowParser) parseActions(str string, pos int) (*Section, error) {
	actions := make([]*KeyValue, 0)

	// Split actions by comma, but respect parentheses
	actStrs := splitActions(str)

	for _, actStr := range actStrs {
		actStr = strings.TrimSpace(actStr)
		if actStr == "" {
			continue
		}

		// Parse individual action
		action, err := p.parseAction(actStr)
		if err != nil {
			// Just use the raw string as value
			actions = append(actions, NewKeyValue(actStr, true, nil))
			continue
		}
		actions = append(actions, action)
	}

	return NewSection("actions", pos, str, actions, true), nil
}

// parseAction parses a single action.
func (p *OFPFlowParser) parseAction(str string) (*KeyValue, error) {
	// Check for action with arguments: action(args) or action:value
	if idx := strings.Index(str, "("); idx != -1 {
		key := str[:idx]
		value := str[idx+1 : len(str)-1] // Remove parentheses
		return NewKeyValue(key, value, nil), nil
	}

	if idx := strings.Index(str, ":"); idx != -1 {
		key := str[:idx]
		value := str[idx+1:]
		return NewKeyValue(key, value, nil), nil
	}

	if idx := strings.Index(str, "="); idx != -1 {
		key := str[:idx]
		value := str[idx+1:]
		return NewKeyValue(key, value, nil), nil
	}

	// Simple action without arguments
	return NewKeyValue(str, true, nil), nil
}

// splitActions splits an actions string respecting parentheses.
func splitActions(str string) []string {
	var result []string
	var current strings.Builder
	level := 0

	for _, ch := range str {
		switch ch {
		case '(':
			level++
			current.WriteRune(ch)
		case ')':
			level--
			current.WriteRune(ch)
		case ',':
			if level == 0 {
				result = append(result, current.String())
				current.Reset()
			} else {
				current.WriteRune(ch)
			}
		default:
			current.WriteRune(ch)
		}
	}

	if current.Len() > 0 {
		result = append(result, current.String())
	}

	return result
}

// isInfoField returns true if the field is an info field (not a match field).
func isInfoField(key string) bool {
	infoFields := map[string]bool{
		"cookie":           true,
		"duration":         true,
		"table":            true,
		"n_packets":        true,
		"n_bytes":          true,
		"hard_timeout":     true,
		"idle_timeout":     true,
		"priority":         true,
		"importance":       true,
		"send_flow_rem":    true,
		"reset_counts":     true,
		"no_packet_counts": true,
		"no_byte_counts":   true,
		"idle_age":         true,
		"hard_age":         true,
	}
	return infoFields[key]
}

// newOFPDecoders creates decoders for OpenFlow flows.
func newOFPDecoders() *KVDecoders {
	d := NewKVDecoders()
	d.SetStrict(false)

	// Info field decoders
	d.SetDecoder("cookie", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 64)
	})
	d.SetDecoder("duration", DecodeTime)
	d.SetDecoder("table", DecodeInt)
	d.SetDecoder("n_packets", DecodeInt)
	d.SetDecoder("n_bytes", DecodeInt)
	d.SetDecoder("priority", DecodeInt)
	d.SetDecoder("idle_timeout", DecodeInt)
	d.SetDecoder("hard_timeout", DecodeInt)

	// Match field decoders
	d.SetDecoder("in_port", DecodeInt)
	d.SetDecoder("dl_src", DecodeEthMask)
	d.SetDecoder("dl_dst", DecodeEthMask)
	d.SetDecoder("eth_src", DecodeEthMask)
	d.SetDecoder("eth_dst", DecodeEthMask)
	d.SetDecoder("dl_type", DecodeInt)
	d.SetDecoder("dl_vlan", DecodeInt)
	d.SetDecoder("vlan_vid", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 16)
	})
	d.SetDecoder("nw_src", DecodeIPMask)
	d.SetDecoder("nw_dst", DecodeIPMask)
	d.SetDecoder("ip_src", DecodeIPMask)
	d.SetDecoder("ip_dst", DecodeIPMask)
	d.SetDecoder("ipv6_src", DecodeIPMask)
	d.SetDecoder("ipv6_dst", DecodeIPMask)
	d.SetDecoder("nw_proto", DecodeInt)
	d.SetDecoder("ip_proto", DecodeInt)
	d.SetDecoder("tp_src", DecodeInt)
	d.SetDecoder("tp_dst", DecodeInt)
	d.SetDecoder("tcp_src", DecodeInt)
	d.SetDecoder("tcp_dst", DecodeInt)
	d.SetDecoder("udp_src", DecodeInt)
	d.SetDecoder("udp_dst", DecodeInt)
	d.SetDecoder("tcp_flags", DecodeTCPFlags)
	d.SetDecoder("ct_state", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 32)
	})
	d.SetDecoder("ct_zone", DecodeInt)
	d.SetDecoder("ct_mark", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 32)
	})

	// Tunnel fields
	d.SetDecoder("tun_id", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 64)
	})
	d.SetDecoder("tunnel_id", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 64)
	})
	d.SetDecoder("tun_src", DecodeIPMask)
	d.SetDecoder("tun_dst", DecodeIPMask)

	// Metadata
	d.SetDecoder("metadata", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 64)
	})

	// Registers
	for i := 0; i < 16; i++ {
		d.SetDecoder("reg"+string(rune('0'+i)), func(s string) (interface{}, error) {
			return DecodeIntMask(s, 32)
		})
	}

	return d
}

// ParseOFPFlow is a convenience function to parse an OpenFlow flow.
func ParseOFPFlow(flowStr string) (*OFPFlow, error) {
	parser := NewOFPFlowParser()
	return parser.Parse(flowStr)
}

// ParseOFPFlows parses multiple OpenFlow flows from lines.
func ParseOFPFlows(lines []string) ([]*OFPFlow, error) {
	parser := NewOFPFlowParser()
	flows := make([]*OFPFlow, 0, len(lines))

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		flow, err := parser.Parse(line)
		if err != nil {
			continue // Skip invalid flows
		}
		flows = append(flows, flow)
	}

	return flows, nil
}

// Common patterns for parsing.
var (
	cookiePattern = regexp.MustCompile(`cookie=([0-9a-fA-Fx/]+)`)
	tablePattern  = regexp.MustCompile(`table=(\d+)`)
)
