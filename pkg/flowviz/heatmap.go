// Package flowviz provides flow visualization capabilities.
package flowviz

import (
	"fmt"
	"math"
	"sort"

	"github.com/laik/ovs-look/pkg/flow"
)

// HeatMap provides color-based visualization based on flow statistics.
type HeatMap struct {
	field    string
	minValue float64
	maxValue float64
	flows    []*flow.Flow
	values   []float64
}

// NewHeatMap creates a new HeatMap for the given field.
func NewHeatMap(field string) *HeatMap {
	return &HeatMap{
		field:    field,
		minValue: math.MaxFloat64,
		maxValue: 0,
	}
}

// Add adds a flow to the heat map.
func (h *HeatMap) Add(f *flow.Flow) {
	h.flows = append(h.flows, f)

	value := h.getValue(f)
	h.values = append(h.values, value)

	if value < h.minValue {
		h.minValue = value
	}
	if value > h.maxValue {
		h.maxValue = value
	}
}

// getValue extracts the value for the field from the flow.
func (h *HeatMap) getValue(f *flow.Flow) float64 {
	info := f.Info()
	if info == nil {
		return 0
	}

	switch h.field {
	case "n_packets":
		if v, ok := info["n_packets"].(int64); ok {
			return float64(v)
		}
	case "n_bytes":
		if v, ok := info["n_bytes"].(int64); ok {
			return float64(v)
		}
	case "duration":
		if v, ok := info["duration_sec"].(int64); ok {
			return float64(v)
		}
	case "idle_age":
		if v, ok := info["idle_age"].(int64); ok {
			return float64(v)
		}
	case "hard_age":
		if v, ok := info["hard_age"].(int64); ok {
			return float64(v)
		}
	}
	return 0
}

// GetColor returns the heat color for a flow value.
// Returns RGB values (0-255) based on a blue-to-red gradient.
func (h *HeatMap) GetColor(f *flow.Flow) (int, int, int) {
	value := h.getValue(f)
	return h.colorForValue(value)
}

// colorForValue returns RGB for a given value.
func (h *HeatMap) colorForValue(value float64) (int, int, int) {
	if h.maxValue == h.minValue {
		// No range, return mid-color
		return 128, 128, 128
	}

	// Normalize value to 0-1
	normalized := (value - h.minValue) / (h.maxValue - h.minValue)

	// Blue (cold) to Red (hot) gradient
	// At 0: Blue (0, 0, 255)
	// At 0.25: Cyan (0, 255, 255)
	// At 0.5: Green (0, 255, 0)
	// At 0.75: Yellow (255, 255, 0)
	// At 1: Red (255, 0, 0)

	var r, g, b float64
	if normalized < 0.25 {
		t := normalized / 0.25
		r, g, b = 0, t*255, 255
	} else if normalized < 0.5 {
		t := (normalized - 0.25) / 0.25
		r, g, b = 0, 255, (1-t)*255
	} else if normalized < 0.75 {
		t := (normalized - 0.5) / 0.25
		r, g, b = t*255, 255, 0
	} else {
		t := (normalized - 0.75) / 0.25
		r, g, b = 255, (1-t)*255, 0
	}

	return int(r), int(g), int(b)
}

// GetANSIColor returns an ANSI color code for a flow.
func (h *HeatMap) GetANSIColor(f *flow.Flow) string {
	r, g, b := h.GetColor(f)
	return fmt.Sprintf("\033[38;2;%d;%d;%dm", r, g, b)
}

// Flows returns the flows in the heat map.
func (h *HeatMap) Flows() []*flow.Flow {
	return h.flows
}

// SortedFlows returns flows sorted by the heat map field (descending).
func (h *HeatMap) SortedFlows() []*flow.Flow {
	type flowValue struct {
		flow  *flow.Flow
		value float64
	}

	fvs := make([]flowValue, len(h.flows))
	for i, f := range h.flows {
		fvs[i] = flowValue{flow: f, value: h.values[i]}
	}

	sort.Slice(fvs, func(i, j int) bool {
		return fvs[i].value > fvs[j].value
	})

	result := make([]*flow.Flow, len(fvs))
	for i, fv := range fvs {
		result[i] = fv.flow
	}
	return result
}

// TopN returns the top N flows by the heat map field.
func (h *HeatMap) TopN(n int) []*flow.Flow {
	sorted := h.SortedFlows()
	if n > len(sorted) {
		n = len(sorted)
	}
	return sorted[:n]
}

// Summary returns a summary of the heat map.
func (h *HeatMap) Summary() string {
	if len(h.flows) == 0 {
		return "No flows"
	}

	var total float64
	for _, v := range h.values {
		total += v
	}
	avg := total / float64(len(h.values))

	return fmt.Sprintf("Heat Map (%s): min=%.0f, max=%.0f, avg=%.2f, count=%d",
		h.field, h.minValue, h.maxValue, avg, len(h.flows))
}

// Distribution returns a histogram of values.
func (h *HeatMap) Distribution(buckets int) []int {
	if len(h.values) == 0 || h.maxValue == h.minValue {
		return make([]int, buckets)
	}

	dist := make([]int, buckets)
	bucketSize := (h.maxValue - h.minValue) / float64(buckets)

	for _, v := range h.values {
		bucket := int((v - h.minValue) / bucketSize)
		if bucket >= buckets {
			bucket = buckets - 1
		}
		dist[bucket]++
	}

	return dist
}
