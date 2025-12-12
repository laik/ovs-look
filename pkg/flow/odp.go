// odp.go provides Datapath (ODP) flow parsing.
package flow

import (
	"strings"
)

// ODPFlow represents a Datapath flow.
type ODPFlow struct {
	*Flow
}

// ODPFlowParser parses Datapath flows.
type ODPFlowParser struct {
	decoders *KVDecoders
}

// NewODPFlowParser creates a new Datapath flow parser.
func NewODPFlowParser() *ODPFlowParser {
	return &ODPFlowParser{
		decoders: newODPDecoders(),
	}
}

// Parse parses a Datapath flow string.
func (p *ODPFlowParser) Parse(flowStr string) (*ODPFlow, error) {
	flowStr = strings.TrimSpace(flowStr)
	if flowStr == "" {
		return nil, ErrParse
	}

	sections := make([]*Section, 0)

	// Find actions section
	actionsIdx := strings.Index(flowStr, ", actions:")
	if actionsIdx == -1 {
		actionsIdx = strings.Index(flowStr, ",actions:")
	}

	if actionsIdx == -1 {
		// No actions, parse entire string as match
		matchSection, err := p.parseMatch(flowStr, 0)
		if err != nil {
			return nil, err
		}
		sections = append(sections, matchSection)
	} else {
		// Parse match before actions
		matchStr := flowStr[:actionsIdx]
		matchSection, err := p.parseMatch(matchStr, 0)
		if err != nil {
			return nil, err
		}
		sections = append(sections, matchSection)

		// Parse actions
		actionsStr := flowStr[actionsIdx+len(", actions:"):]
		if strings.HasPrefix(flowStr[actionsIdx:], ",actions:") {
			actionsStr = flowStr[actionsIdx+len(",actions:"):]
		}
		actionsSection, err := p.parseActions(actionsStr, actionsIdx)
		if err != nil {
			return nil, err
		}
		sections = append(sections, actionsSection)
	}

	flow := NewFlow(sections, flowStr, nil)
	return &ODPFlow{Flow: flow}, nil
}

// parseMatch parses the match section of a Datapath flow.
func (p *ODPFlowParser) parseMatch(str string, pos int) (*Section, error) {
	parser := NewKVParser(str, p.decoders)
	if err := parser.Parse(); err != nil {
		return nil, err
	}
	return NewSection("match", pos, str, parser.KV(), false), nil
}

// parseActions parses the actions section.
func (p *ODPFlowParser) parseActions(str string, pos int) (*Section, error) {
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
			actions = append(actions, NewKeyValue(actStr, true, nil))
			continue
		}
		actions = append(actions, action)
	}

	return NewSection("actions", pos, str, actions, true), nil
}

// parseAction parses a single ODP action.
func (p *ODPFlowParser) parseAction(str string) (*KeyValue, error) {
	// Check for action with arguments: action(args)
	if idx := strings.Index(str, "("); idx != -1 {
		key := str[:idx]
		value := str[idx+1 : len(str)-1] // Remove parentheses
		return NewKeyValue(key, value, nil), nil
	}

	// Simple action without arguments
	return NewKeyValue(str, true, nil), nil
}

// newODPDecoders creates decoders for Datapath flows.
func newODPDecoders() *KVDecoders {
	d := NewKVDecoders()
	d.SetStrict(false)

	// Basic match field decoders
	d.SetDecoder("in_port", DecodeInt)
	d.SetDecoder("eth_type", DecodeInt)
	d.SetDecoder("eth_src", DecodeEthMask)
	d.SetDecoder("eth_dst", DecodeEthMask)
	d.SetDecoder("eth", func(s string) (interface{}, error) {
		// eth(src=xx:xx:xx:xx:xx:xx,dst=yy:yy:yy:yy:yy:yy)
		return s, nil
	})

	// VLAN
	d.SetDecoder("vlan", func(s string) (interface{}, error) {
		return s, nil
	})
	d.SetDecoder("vlan_tci", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 16)
	})

	// IP
	d.SetDecoder("ipv4", func(s string) (interface{}, error) {
		return s, nil
	})
	d.SetDecoder("ipv6", func(s string) (interface{}, error) {
		return s, nil
	})
	d.SetDecoder("nw_src", DecodeIPMask)
	d.SetDecoder("nw_dst", DecodeIPMask)
	d.SetDecoder("nw_proto", DecodeInt)
	d.SetDecoder("nw_tos", DecodeInt)
	d.SetDecoder("nw_ttl", DecodeInt)

	// Transport
	d.SetDecoder("tcp", func(s string) (interface{}, error) {
		return s, nil
	})
	d.SetDecoder("udp", func(s string) (interface{}, error) {
		return s, nil
	})
	d.SetDecoder("sctp", func(s string) (interface{}, error) {
		return s, nil
	})
	d.SetDecoder("icmp", func(s string) (interface{}, error) {
		return s, nil
	})
	d.SetDecoder("icmpv6", func(s string) (interface{}, error) {
		return s, nil
	})
	d.SetDecoder("tcp_flags", DecodeTCPFlags)

	// Tunnel
	d.SetDecoder("tunnel", func(s string) (interface{}, error) {
		return s, nil
	})
	d.SetDecoder("tun_id", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 64)
	})
	d.SetDecoder("tun_src", DecodeIPMask)
	d.SetDecoder("tun_dst", DecodeIPMask)

	// Connection tracking
	d.SetDecoder("ct_state", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 32)
	})
	d.SetDecoder("ct_zone", DecodeInt)
	d.SetDecoder("ct_mark", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 32)
	})
	d.SetDecoder("ct_label", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 128)
	})

	// Recirculation
	d.SetDecoder("recirc_id", DecodeInt)
	d.SetDecoder("dp_hash", func(s string) (interface{}, error) {
		return DecodeIntMask(s, 32)
	})

	// Packet info
	d.SetDecoder("skb_priority", DecodeInt)
	d.SetDecoder("pkt_mark", DecodeInt)
	d.SetDecoder("skb_mark", DecodeInt)

	return d
}

// ParseODPFlow is a convenience function to parse a Datapath flow.
func ParseODPFlow(flowStr string) (*ODPFlow, error) {
	parser := NewODPFlowParser()
	return parser.Parse(flowStr)
}

// ParseODPFlows parses multiple Datapath flows from lines.
func ParseODPFlows(lines []string) ([]*ODPFlow, error) {
	parser := NewODPFlowParser()
	flows := make([]*ODPFlow, 0, len(lines))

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
