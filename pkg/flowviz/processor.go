// Package flowviz provides flow visualization capabilities.
package flowviz

import (
	"encoding/json"
	"io"

	"github.com/laik/ovs-look/pkg/flow"
)

// FlowEncoder is a JSON encoder that handles special flow types.
type FlowEncoder struct {
	writer io.Writer
	indent bool
}

// NewFlowEncoder creates a new FlowEncoder.
func NewFlowEncoder(w io.Writer, indent bool) *FlowEncoder {
	return &FlowEncoder{
		writer: w,
		indent: indent,
	}
}

// EncodeFlows encodes flows to JSON.
func (e *FlowEncoder) EncodeFlows(flows []*flow.Flow) error {
	data := make([]map[string]interface{}, len(flows))
	for i, f := range flows {
		data[i] = e.flowToMap(f)
	}

	enc := json.NewEncoder(e.writer)
	if e.indent {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(data)
}

// EncodeFlowsByFile encodes flows grouped by file/name.
func (e *FlowEncoder) EncodeFlowsByFile(flowsByFile map[string][]*flow.Flow) error {
	data := make(map[string][]map[string]interface{})
	for name, flows := range flowsByFile {
		data[name] = make([]map[string]interface{}, len(flows))
		for i, f := range flows {
			data[name][i] = e.flowToMap(f)
		}
	}

	enc := json.NewEncoder(e.writer)
	if e.indent {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(data)
}

// EncodeFlowsByThread encodes flows grouped by thread (for ODP).
func (e *FlowEncoder) EncodeFlowsByThread(flowsByThread map[string][]*flow.Flow) error {
	return e.EncodeFlowsByFile(flowsByThread)
}

// flowToMap converts a flow to a map for JSON encoding.
func (e *FlowEncoder) flowToMap(f *flow.Flow) map[string]interface{} {
	result := make(map[string]interface{})

	// Add info section
	if info := f.Info(); info != nil {
		for k, v := range info {
			result[k] = e.convertValue(v)
		}
	}

	// Add match section
	if match := f.Match(); match != nil {
		matchData := make(map[string]interface{})
		for k, v := range match {
			matchData[k] = e.convertValue(v)
		}
		result["match"] = matchData
	}

	// Add actions section
	if actions := f.Actions(); actions != nil {
		actionsData := make([]map[string]interface{}, len(actions))
		for i, action := range actions {
			actionsData[i] = make(map[string]interface{})
			for k, v := range action {
				actionsData[i][k] = e.convertValue(v)
			}
		}
		result["actions"] = actionsData
	}

	// Add original string
	result["orig"] = f.Orig()

	return result
}

// convertValue converts special types to JSON-serializable values.
func (e *FlowEncoder) convertValue(v interface{}) interface{} {
	switch val := v.(type) {
	case *flow.IntMask:
		if val.Mask != val.MaxMask() {
			return map[string]interface{}{
				"value": val.Value,
				"mask":  val.Mask,
			}
		}
		return val.Value
	case *flow.EthMask:
		if val.Mask != nil {
			return map[string]interface{}{
				"value": val.Addr.String(),
				"mask":  val.Mask.String(),
			}
		}
		return val.Addr.String()
	case *flow.IPMask:
		if val.CIDR != nil {
			return val.CIDR.String()
		}
		if val.Mask != nil {
			return map[string]interface{}{
				"value": val.IP.String(),
				"mask":  val.Mask.String(),
			}
		}
		return val.IP.String()
	case *flow.TCPFlags:
		return val.String()
	default:
		return v
	}
}

// FlowProcessor processes flows from input and produces output.
type FlowProcessor struct {
	flowType string
	opts     ProcessorOpts
}

// ProcessorOpts contains options for flow processing.
type ProcessorOpts struct {
	Filter    *FlowFilter
	Highlight []string
	Omit      []string
}

// NewFlowProcessor creates a new FlowProcessor.
func NewFlowProcessor(flowType string, opts ProcessorOpts) *FlowProcessor {
	return &FlowProcessor{
		flowType: flowType,
		opts:     opts,
	}
}

// ProcessLines processes lines and returns flows.
func (p *FlowProcessor) ProcessLines(lines []string) ([]*flow.Flow, error) {
	var flows []*flow.Flow

	switch p.flowType {
	case "ofp":
		ofpFlows, err := flow.ParseOFPFlows(lines)
		if err != nil {
			return nil, err
		}
		for _, f := range ofpFlows {
			flows = append(flows, f.Flow)
		}
	case "odp":
		odpFlows, err := flow.ParseODPFlows(lines)
		if err != nil {
			return nil, err
		}
		for _, f := range odpFlows {
			flows = append(flows, f.Flow)
		}
	}

	// Apply filter
	if p.opts.Filter != nil {
		flows = p.opts.Filter.FilterFlows(flows)
	}

	return flows, nil
}

// ProcessLinesWithThreads processes ODP lines and groups by thread.
func (p *FlowProcessor) ProcessLinesWithThreads(lines []string) (map[string][]*flow.Flow, error) {
	result := make(map[string][]*flow.Flow)
	currentThread := "main"

	for _, line := range lines {
		// Detect thread changes
		if len(line) > 0 && line[0] == 'f' {
			if contains(line, "flow-dump from the main thread") {
				currentThread = "main"
				continue
			} else if contains(line, "flow-dump from pmd on cpu core") {
				currentThread = line[len("flow-dump from "):]
				continue
			}
		}

		// Parse flow
		odpFlow, err := flow.ParseODPFlow(line)
		if err != nil {
			continue
		}

		// Apply filter
		if p.opts.Filter != nil && !p.opts.Filter.Match(odpFlow.Flow) {
			continue
		}

		result[currentThread] = append(result[currentThread], odpFlow.Flow)
	}

	return result, nil
}

// contains checks if a string contains a substring.
func contains(s, substr string) bool {
	return len(s) >= len(substr) && s[:len(substr)] == substr
}
