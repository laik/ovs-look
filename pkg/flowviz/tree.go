// Package flowviz provides flow visualization capabilities.
package flowviz

import (
	"fmt"
	"io"
	"strings"

	"github.com/laik/ovs-look/pkg/flow"
)

// FlowTree represents a tree of flows based on resubmit actions.
type FlowTree struct {
	flows   []*flow.Flow
	byTable map[int64][]*flow.Flow
	roots   []*FlowNode
}

// FlowNode represents a node in the flow tree.
type FlowNode struct {
	Flow     *flow.Flow
	Table    int64
	Children []*FlowNode
	Depth    int
}

// NewFlowTree creates a new FlowTree from flows.
func NewFlowTree(flows []*flow.Flow) *FlowTree {
	ft := &FlowTree{
		flows:   flows,
		byTable: make(map[int64][]*flow.Flow),
	}

	// Group flows by table
	for _, f := range flows {
		table := int64(0)
		if info := f.Info(); info != nil {
			if t, ok := info["table"].(int64); ok {
				table = t
			}
		}
		ft.byTable[table] = append(ft.byTable[table], f)
	}

	// Find root flows (table 0 or flows not referenced by resubmit)
	if tableFlows, ok := ft.byTable[0]; ok {
		for _, f := range tableFlows {
			node := &FlowNode{
				Flow:  f,
				Table: 0,
				Depth: 0,
			}
			ft.buildTree(node, make(map[int64]bool))
			ft.roots = append(ft.roots, node)
		}
	}

	return ft
}

// buildTree recursively builds the tree from resubmit actions.
func (ft *FlowTree) buildTree(node *FlowNode, visited map[int64]bool) {
	actions := node.Flow.Actions()
	if actions == nil {
		return
	}

	for _, action := range actions {
		if resubmit, ok := action["resubmit"]; ok {
			var targetTable int64
			switch v := resubmit.(type) {
			case map[string]interface{}:
				if t, ok := v["table"].(int64); ok {
					targetTable = t
				}
			case int64:
				targetTable = v
			}

			// Avoid infinite loops
			if visited[targetTable] {
				continue
			}
			visited[targetTable] = true

			// Find matching flows in target table
			if tableFlows, ok := ft.byTable[targetTable]; ok {
				for _, f := range tableFlows {
					child := &FlowNode{
						Flow:  f,
						Table: targetTable,
						Depth: node.Depth + 1,
					}
					ft.buildTree(child, visited)
					node.Children = append(node.Children, child)
				}
			}

			delete(visited, targetTable)
		}
	}
}

// Roots returns the root nodes of the tree.
func (ft *FlowTree) Roots() []*FlowNode {
	return ft.roots
}

// FlowsByTable returns flows grouped by table.
func (ft *FlowTree) FlowsByTable() map[int64][]*flow.Flow {
	return ft.byTable
}

// TreeFormatter formats a flow tree for display.
type TreeFormatter struct {
	writer     io.Writer
	style      *Style
	showValues bool
	maxDepth   int
}

// NewTreeFormatter creates a new TreeFormatter.
func NewTreeFormatter(w io.Writer, style *Style) *TreeFormatter {
	if style == nil {
		style = DefaultStyle()
	}
	return &TreeFormatter{
		writer:     w,
		style:      style,
		showValues: true,
		maxDepth:   -1, // unlimited
	}
}

// SetMaxDepth sets the maximum depth to display.
func (t *TreeFormatter) SetMaxDepth(depth int) {
	t.maxDepth = depth
}

// SetShowValues sets whether to show flow values.
func (t *TreeFormatter) SetShowValues(show bool) {
	t.showValues = show
}

// Format formats the entire flow tree.
func (t *TreeFormatter) Format(tree *FlowTree) error {
	for i, root := range tree.Roots() {
		if i > 0 {
			fmt.Fprintln(t.writer)
		}
		if err := t.formatNode(root, "", true); err != nil {
			return err
		}
	}
	return nil
}

// formatNode formats a single node and its children.
func (t *TreeFormatter) formatNode(node *FlowNode, prefix string, isLast bool) error {
	if t.maxDepth >= 0 && node.Depth > t.maxDepth {
		return nil
	}

	// Draw the tree branch
	var branch string
	if node.Depth == 0 {
		branch = ""
	} else if isLast {
		branch = prefix + "└── "
	} else {
		branch = prefix + "├── "
	}

	// Format the node
	if t.style.UseColors {
		fmt.Fprintf(t.writer, "%s%s[Table %d]%s ", branch, ColorCyan, node.Table, ColorReset)
	} else {
		fmt.Fprintf(t.writer, "%s[Table %d] ", branch, node.Table)
	}

	if t.showValues {
		t.formatFlowSummary(node.Flow)
	}
	fmt.Fprintln(t.writer)

	// Format children
	childPrefix := prefix
	if node.Depth > 0 {
		if isLast {
			childPrefix += "    "
		} else {
			childPrefix += "│   "
		}
	}

	for i, child := range node.Children {
		isChildLast := i == len(node.Children)-1
		if err := t.formatNode(child, childPrefix, isChildLast); err != nil {
			return err
		}
	}

	return nil
}

// formatFlowSummary formats a brief summary of a flow.
func (t *TreeFormatter) formatFlowSummary(f *flow.Flow) {
	info := f.Info()
	match := f.Match()

	var parts []string

	// Priority
	if info != nil {
		if priority, ok := info["priority"].(int64); ok {
			parts = append(parts, fmt.Sprintf("priority=%d", priority))
		}
	}

	// Key match fields
	if match != nil {
		keyFields := []string{"in_port", "dl_type", "nw_src", "nw_dst", "tp_dst"}
		for _, key := range keyFields {
			if v, ok := match[key]; ok {
				parts = append(parts, fmt.Sprintf("%s=%v", key, v))
			}
		}
	}

	// Packet count
	if info != nil {
		if packets, ok := info["n_packets"].(int64); ok {
			parts = append(parts, fmt.Sprintf("pkts=%d", packets))
		}
	}

	if t.style.UseColors {
		fmt.Fprintf(t.writer, "%s%s%s", ColorGreen, strings.Join(parts, ", "), ColorReset)
	} else {
		fmt.Fprint(t.writer, strings.Join(parts, ", "))
	}
}

// FormatFlat formats the tree as a flat list with indentation.
func (t *TreeFormatter) FormatFlat(tree *FlowTree) error {
	for _, root := range tree.Roots() {
		if err := t.formatFlat(root); err != nil {
			return err
		}
	}
	return nil
}

// formatFlat formats a node as flat with indentation.
func (t *TreeFormatter) formatFlat(node *FlowNode) error {
	indent := strings.Repeat("  ", node.Depth)

	if t.style.UseColors {
		fmt.Fprintf(t.writer, "%s%s[%d]%s ", indent, ColorCyan, node.Table, ColorReset)
	} else {
		fmt.Fprintf(t.writer, "%s[%d] ", indent, node.Table)
	}

	if t.showValues {
		t.formatFlowSummary(node.Flow)
	}
	fmt.Fprintln(t.writer)

	for _, child := range node.Children {
		if err := t.formatFlat(child); err != nil {
			return err
		}
	}
	return nil
}

// FormatGraph outputs the tree in DOT graph format for Graphviz.
func (t *TreeFormatter) FormatGraph(tree *FlowTree, w io.Writer) error {
	fmt.Fprintln(w, "digraph FlowTree {")
	fmt.Fprintln(w, "  rankdir=TB;")
	fmt.Fprintln(w, "  node [shape=box];")

	nodeID := 0
	nodeMap := make(map[*FlowNode]int)

	// Assign IDs and output nodes
	var assignIDs func(node *FlowNode)
	assignIDs = func(node *FlowNode) {
		nodeMap[node] = nodeID
		label := fmt.Sprintf("Table %d", node.Table)
		if info := node.Flow.Info(); info != nil {
			if priority, ok := info["priority"].(int64); ok {
				label += fmt.Sprintf("\\npri=%d", priority)
			}
			if packets, ok := info["n_packets"].(int64); ok {
				label += fmt.Sprintf("\\npkts=%d", packets)
			}
		}
		fmt.Fprintf(w, "  n%d [label=\"%s\"];\n", nodeID, label)
		nodeID++
		for _, child := range node.Children {
			assignIDs(child)
		}
	}

	for _, root := range tree.Roots() {
		assignIDs(root)
	}

	// Output edges
	var outputEdges func(node *FlowNode)
	outputEdges = func(node *FlowNode) {
		for _, child := range node.Children {
			fmt.Fprintf(w, "  n%d -> n%d;\n", nodeMap[node], nodeMap[child])
			outputEdges(child)
		}
	}

	for _, root := range tree.Roots() {
		outputEdges(root)
	}

	fmt.Fprintln(w, "}")
	return nil
}
