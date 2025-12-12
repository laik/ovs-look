// Package flowviz provides flow visualization capabilities.
package flowviz

import (
	"fmt"
	"io"
	"strings"

	"github.com/laik/ovs-look/pkg/flow"
)

// HTMLStyle represents styling options for HTML output.
type HTMLStyle struct {
	InfoClass   string
	MatchClass  string
	ActionClass string
	KeyClass    string
	ValueClass  string
	DelimClass  string
}

// DefaultHTMLStyle returns the default HTML style.
func DefaultHTMLStyle() *HTMLStyle {
	return &HTMLStyle{
		InfoClass:   "flow-info",
		MatchClass:  "flow-match",
		ActionClass: "flow-action",
		KeyClass:    "flow-key",
		ValueClass:  "flow-value",
		DelimClass:  "flow-delim",
	}
}

// HTMLFormatter formats flows as HTML.
type HTMLFormatter struct {
	style      *HTMLStyle
	writer     io.Writer
	highlights map[string]bool
	omitted    map[string]bool
	anchorGen  func(key string, value interface{}) string
}

// NewHTMLFormatter creates a new HTMLFormatter.
func NewHTMLFormatter(w io.Writer, style *HTMLStyle) *HTMLFormatter {
	if style == nil {
		style = DefaultHTMLStyle()
	}
	return &HTMLFormatter{
		style:      style,
		writer:     w,
		highlights: make(map[string]bool),
		omitted:    make(map[string]bool),
	}
}

// SetHighlight sets keys to highlight.
func (f *HTMLFormatter) SetHighlight(keys ...string) {
	for _, k := range keys {
		f.highlights[k] = true
	}
}

// SetOmit sets keys to omit from output.
func (f *HTMLFormatter) SetOmit(keys ...string) {
	for _, k := range keys {
		f.omitted[k] = true
	}
}

// SetAnchorGen sets the anchor generator function.
func (f *HTMLFormatter) SetAnchorGen(fn func(key string, value interface{}) string) {
	f.anchorGen = fn
}

// FormatHeader writes HTML header with styles.
func (f *HTMLFormatter) FormatHeader(title string) {
	fmt.Fprintf(f.writer, `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>%s</title>
<style>
body { font-family: monospace; background: #1e1e1e; color: #d4d4d4; padding: 20px; }
.flow { margin: 5px 0; padding: 5px; background: #252526; border-radius: 3px; }
.flow-info { color: #4ec9b0; }
.flow-match { color: #6a9955; }
.flow-action { color: #dcdcaa; }
.flow-key { font-weight: bold; }
.flow-value { color: #ce9178; }
.flow-delim { color: #808080; }
.highlight { background: #264f78; padding: 1px 3px; border-radius: 2px; }
a { color: #569cd6; text-decoration: none; }
a:hover { text-decoration: underline; }
.table-anchor { color: #4ec9b0; font-weight: bold; }
</style>
</head>
<body>
<h1>%s</h1>
`, title, title)
}

// FormatFooter writes HTML footer.
func (f *HTMLFormatter) FormatFooter() {
	fmt.Fprint(f.writer, "</body>\n</html>\n")
}

// Format formats a flow to HTML.
func (f *HTMLFormatter) Format(fl *flow.Flow) error {
	fmt.Fprint(f.writer, `<div class="flow">`)
	for _, section := range fl.Sections() {
		if err := f.formatSection(section); err != nil {
			return err
		}
	}
	fmt.Fprintln(f.writer, "</div>")
	return nil
}

// formatSection formats a single section as HTML.
func (f *HTMLFormatter) formatSection(section *flow.Section) error {
	if section == nil || len(section.Data) == 0 {
		return nil
	}

	var sectionClass string
	switch section.Name {
	case "info":
		sectionClass = f.style.InfoClass
	case "match":
		sectionClass = f.style.MatchClass
	case "actions":
		sectionClass = f.style.ActionClass
		fmt.Fprintf(f.writer, `<span class="%s">actions=</span>`, f.style.DelimClass)
	}

	first := true
	for _, kv := range section.Data {
		if f.omitted[kv.Key] {
			continue
		}

		if !first {
			if section.IsList {
				fmt.Fprintf(f.writer, `<span class="%s">,</span>`, f.style.DelimClass)
			} else {
				fmt.Fprint(f.writer, " ")
			}
		}
		first = false

		f.formatKeyValue(kv, sectionClass)
	}

	if section.Name != "actions" {
		fmt.Fprint(f.writer, " ")
	}

	return nil
}

// formatKeyValue formats a key-value pair as HTML.
func (f *HTMLFormatter) formatKeyValue(kv *flow.KeyValue, sectionClass string) {
	highlightClass := ""
	if f.highlights[kv.Key] {
		highlightClass = " highlight"
	}

	// Format key
	fmt.Fprintf(f.writer, `<span class="%s %s%s">%s</span>`,
		sectionClass, f.style.KeyClass, highlightClass, escapeHTML(kv.Key))

	// Format value
	if kv.Value != nil && kv.Value != true {
		fmt.Fprintf(f.writer, `<span class="%s">=</span>`, f.style.DelimClass)

		valueStr := fmt.Sprintf("%v", kv.Value)
		href := ""
		if f.anchorGen != nil {
			href = f.anchorGen(kv.Key, kv.Value)
		}

		if href != "" {
			fmt.Fprintf(f.writer, `<a href="%s" class="%s%s">%s</a>`,
				href, f.style.ValueClass, highlightClass, escapeHTML(valueStr))
		} else {
			fmt.Fprintf(f.writer, `<span class="%s%s">%s</span>`,
				f.style.ValueClass, highlightClass, escapeHTML(valueStr))
		}
	}
}

// FormatFlows formats multiple flows as HTML.
func (f *HTMLFormatter) FormatFlows(flows []*flow.Flow) error {
	for _, fl := range flows {
		if err := f.Format(fl); err != nil {
			return err
		}
	}
	return nil
}

// FormatFlowsByTable formats flows grouped by table with anchors.
func (f *HTMLFormatter) FormatFlowsByTable(flows []*flow.Flow) error {
	// Group flows by table
	byTable := make(map[int64][]*flow.Flow)
	var tables []int64

	for _, fl := range flows {
		table := int64(0)
		if info := fl.Info(); info != nil {
			if t, ok := info["table"].(int64); ok {
				table = t
			}
		}
		if _, ok := byTable[table]; !ok {
			tables = append(tables, table)
		}
		byTable[table] = append(byTable[table], fl)
	}

	// Output by table
	for _, table := range tables {
		fmt.Fprintf(f.writer, `<h2 id="table_%d" class="table-anchor">Table %d</h2>`, table, table)
		for _, fl := range byTable[table] {
			if err := f.Format(fl); err != nil {
				return err
			}
		}
	}
	return nil
}

// escapeHTML escapes special HTML characters.
func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}
