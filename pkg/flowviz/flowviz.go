// Package flowviz provides flow visualization capabilities.
package flowviz

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/laik/ovs-look/pkg/flow"
)

// Color codes for terminal output.
const (
	ColorReset   = "\033[0m"
	ColorRed     = "\033[31m"
	ColorGreen   = "\033[32m"
	ColorYellow  = "\033[33m"
	ColorBlue    = "\033[34m"
	ColorMagenta = "\033[35m"
	ColorCyan    = "\033[36m"
	ColorWhite   = "\033[37m"
	ColorBold    = "\033[1m"
	ColorDim     = "\033[2m"
)

// Style represents styling options for flow formatting.
type Style struct {
	InfoColor    string
	MatchColor   string
	ActionColor  string
	KeyColor     string
	ValueColor   string
	DelimColor   string
	HighlightFmt string
	UseColors    bool
}

// DefaultStyle returns the default style.
func DefaultStyle() *Style {
	return &Style{
		InfoColor:    ColorCyan,
		MatchColor:   ColorGreen,
		ActionColor:  ColorYellow,
		KeyColor:     ColorBlue,
		ValueColor:   ColorWhite,
		DelimColor:   ColorDim,
		HighlightFmt: ColorBold + ColorMagenta,
		UseColors:    true,
	}
}

// NoColorStyle returns a style without colors.
func NoColorStyle() *Style {
	return &Style{
		UseColors: false,
	}
}

// FlowFormatter formats flows for display.
type FlowFormatter struct {
	style      *Style
	writer     io.Writer
	highlights map[string]bool
	omitted    map[string]bool
}

// NewFlowFormatter creates a new FlowFormatter.
func NewFlowFormatter(w io.Writer, style *Style) *FlowFormatter {
	if style == nil {
		style = DefaultStyle()
	}
	return &FlowFormatter{
		style:      style,
		writer:     w,
		highlights: make(map[string]bool),
		omitted:    make(map[string]bool),
	}
}

// SetHighlight sets keys to highlight.
func (f *FlowFormatter) SetHighlight(keys ...string) {
	for _, k := range keys {
		f.highlights[k] = true
	}
}

// SetOmit sets keys to omit from output.
func (f *FlowFormatter) SetOmit(keys ...string) {
	for _, k := range keys {
		f.omitted[k] = true
	}
}

// Format formats a flow to the writer.
func (f *FlowFormatter) Format(fl *flow.Flow) error {
	for _, section := range fl.Sections() {
		if err := f.formatSection(section); err != nil {
			return err
		}
	}
	fmt.Fprintln(f.writer)
	return nil
}

// formatSection formats a single section.
func (f *FlowFormatter) formatSection(section *flow.Section) error {
	if section == nil || len(section.Data) == 0 {
		return nil
	}

	var sectionColor string
	switch section.Name {
	case "info":
		sectionColor = f.style.InfoColor
	case "match":
		sectionColor = f.style.MatchColor
	case "actions":
		sectionColor = f.style.ActionColor
		if f.style.UseColors {
			fmt.Fprintf(f.writer, "%sactions=%s", f.style.DelimColor, ColorReset)
		} else {
			fmt.Fprint(f.writer, "actions=")
		}
	}

	first := true
	for _, kv := range section.Data {
		if f.omitted[kv.Key] {
			continue
		}

		if !first {
			if section.IsList {
				fmt.Fprint(f.writer, ",")
			} else {
				fmt.Fprint(f.writer, " ")
			}
		}
		first = false

		f.formatKeyValue(kv, sectionColor)
	}

	if section.Name != "actions" {
		fmt.Fprint(f.writer, " ")
	}

	return nil
}

// formatKeyValue formats a key-value pair.
func (f *FlowFormatter) formatKeyValue(kv *flow.KeyValue, sectionColor string) {
	keyColor := sectionColor
	valueColor := f.style.ValueColor

	if f.highlights[kv.Key] {
		keyColor = f.style.HighlightFmt
		valueColor = f.style.HighlightFmt
	}

	if f.style.UseColors {
		fmt.Fprintf(f.writer, "%s%s%s", keyColor, kv.Key, ColorReset)
	} else {
		fmt.Fprint(f.writer, kv.Key)
	}

	// Format value
	if kv.Value != nil && kv.Value != true {
		if f.style.UseColors {
			fmt.Fprintf(f.writer, "%s=%s%s%v%s", f.style.DelimColor, ColorReset, valueColor, kv.Value, ColorReset)
		} else {
			fmt.Fprintf(f.writer, "=%v", kv.Value)
		}
	}
}

// FormatFlows formats multiple flows.
func (f *FlowFormatter) FormatFlows(flows []*flow.Flow) error {
	for _, fl := range flows {
		if err := f.Format(fl); err != nil {
			return err
		}
	}
	return nil
}

// FlowStats represents statistics about flows.
type FlowStats struct {
	TotalFlows    int
	TotalPackets  int64
	TotalBytes    int64
	FlowsByTable  map[int]int
	FlowsByAction map[string]int
}

// NewFlowStats creates new FlowStats.
func NewFlowStats() *FlowStats {
	return &FlowStats{
		FlowsByTable:  make(map[int]int),
		FlowsByAction: make(map[string]int),
	}
}

// Add adds a flow to the statistics.
func (s *FlowStats) Add(f *flow.Flow) {
	s.TotalFlows++

	// Get packet/byte counts
	if info := f.Info(); info != nil {
		if packets, ok := info["n_packets"].(int64); ok {
			s.TotalPackets += packets
		}
		if bytes, ok := info["n_bytes"].(int64); ok {
			s.TotalBytes += bytes
		}
		if table, ok := info["table"].(int64); ok {
			s.FlowsByTable[int(table)]++
		}
	}

	// Count actions
	if actions := f.Actions(); actions != nil {
		for _, action := range actions {
			for key := range action {
				s.FlowsByAction[key]++
			}
		}
	}
}

// String returns a string representation of the stats.
func (s *FlowStats) String() string {
	var sb strings.Builder

	fmt.Fprintf(&sb, "Total Flows: %d\n", s.TotalFlows)
	fmt.Fprintf(&sb, "Total Packets: %d\n", s.TotalPackets)
	fmt.Fprintf(&sb, "Total Bytes: %d\n", s.TotalBytes)

	if len(s.FlowsByTable) > 0 {
		fmt.Fprintln(&sb, "\nFlows by Table:")
		tables := make([]int, 0, len(s.FlowsByTable))
		for t := range s.FlowsByTable {
			tables = append(tables, t)
		}
		sort.Ints(tables)
		for _, t := range tables {
			fmt.Fprintf(&sb, "  Table %d: %d flows\n", t, s.FlowsByTable[t])
		}
	}

	if len(s.FlowsByAction) > 0 {
		fmt.Fprintln(&sb, "\nFlows by Action:")
		actions := make([]string, 0, len(s.FlowsByAction))
		for a := range s.FlowsByAction {
			actions = append(actions, a)
		}
		sort.Strings(actions)
		for _, a := range actions {
			fmt.Fprintf(&sb, "  %s: %d\n", a, s.FlowsByAction[a])
		}
	}

	return sb.String()
}

// FlowFilter filters flows based on criteria.
type FlowFilter struct {
	Table      *int
	Cookie     *int64
	InPort     *int
	MatchKeys  []string
	ActionKeys []string
}

// NewFlowFilter creates a new FlowFilter.
func NewFlowFilter() *FlowFilter {
	return &FlowFilter{}
}

// SetTable sets the table filter.
func (f *FlowFilter) SetTable(table int) *FlowFilter {
	f.Table = &table
	return f
}

// SetCookie sets the cookie filter.
func (f *FlowFilter) SetCookie(cookie int64) *FlowFilter {
	f.Cookie = &cookie
	return f
}

// SetInPort sets the in_port filter.
func (f *FlowFilter) SetInPort(port int) *FlowFilter {
	f.InPort = &port
	return f
}

// SetMatchKeys sets the required match keys.
func (f *FlowFilter) SetMatchKeys(keys ...string) *FlowFilter {
	f.MatchKeys = keys
	return f
}

// SetActionKeys sets the required action keys.
func (f *FlowFilter) SetActionKeys(keys ...string) *FlowFilter {
	f.ActionKeys = keys
	return f
}

// Match returns true if the flow matches the filter.
func (f *FlowFilter) Match(fl *flow.Flow) bool {
	info := fl.Info()
	match := fl.Match()
	actions := fl.Actions()

	// Check table
	if f.Table != nil && info != nil {
		if table, ok := info["table"].(int64); ok {
			if int(table) != *f.Table {
				return false
			}
		}
	}

	// Check cookie
	if f.Cookie != nil && info != nil {
		if cookie, ok := info["cookie"].(*flow.IntMask); ok {
			if cookie.Value != *f.Cookie {
				return false
			}
		}
	}

	// Check in_port
	if f.InPort != nil && match != nil {
		if port, ok := match["in_port"].(int64); ok {
			if int(port) != *f.InPort {
				return false
			}
		}
	}

	// Check match keys
	for _, key := range f.MatchKeys {
		if match == nil {
			return false
		}
		if _, ok := match[key]; !ok {
			return false
		}
	}

	// Check action keys
	for _, key := range f.ActionKeys {
		found := false
		if actions != nil {
			for _, action := range actions {
				if _, ok := action[key]; ok {
					found = true
					break
				}
			}
		}
		if !found {
			return false
		}
	}

	return true
}

// FilterFlows filters flows based on the criteria.
func (f *FlowFilter) FilterFlows(flows []*flow.Flow) []*flow.Flow {
	result := make([]*flow.Flow, 0)
	for _, fl := range flows {
		if f.Match(fl) {
			result = append(result, fl)
		}
	}
	return result
}
