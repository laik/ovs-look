// ovs-flowviz is a CLI tool for visualizing OVS flows.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/laik/ovs-look/pkg/flow"
	"github.com/laik/ovs-look/pkg/flowviz"
)

var (
	inputFile   = flag.String("f", "", "Input file (default: stdin)")
	flowType    = flag.String("t", "ofp", "Flow type: ofp (OpenFlow) or odp (Datapath)")
	noColor     = flag.Bool("no-color", false, "Disable colored output")
	showStats   = flag.Bool("stats", false, "Show flow statistics")
	filterTable = flag.Int("table", -1, "Filter by table number")
	filterPort  = flag.Int("in_port", -1, "Filter by in_port")
	highlight   = flag.String("highlight", "", "Comma-separated list of keys to highlight")
	omit        = flag.String("omit", "", "Comma-separated list of keys to omit")
	format      = flag.String("format", "console", "Output format: console, json, html, tree, graph")
	heatMap     = flag.String("heat", "", "Heat map field: n_packets, n_bytes, duration")
	topN        = flag.Int("top", 0, "Show top N flows by heat map field")
	htmlTitle   = flag.String("title", "OVS Flow Visualization", "Title for HTML output")
	treeDepth   = flag.Int("depth", -1, "Max tree depth to display (-1 for unlimited)")
)

func main() {
	flag.Parse()

	// Get input reader
	var reader *bufio.Reader
	if *inputFile != "" {
		f, err := os.Open(*inputFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error opening file: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
		reader = bufio.NewReader(f)
	} else {
		reader = bufio.NewReader(os.Stdin)
	}

	// Read lines
	var lines []string
	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "Error reading input: %v\n", err)
		os.Exit(1)
	}

	// Parse flows
	var flows []*flow.Flow
	switch *flowType {
	case "ofp":
		ofpFlows, err := flow.ParseOFPFlows(lines)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error parsing flows: %v\n", err)
			os.Exit(1)
		}
		for _, f := range ofpFlows {
			flows = append(flows, f.Flow)
		}
	case "odp":
		odpFlows, err := flow.ParseODPFlows(lines)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error parsing flows: %v\n", err)
			os.Exit(1)
		}
		for _, f := range odpFlows {
			flows = append(flows, f.Flow)
		}
	default:
		fmt.Fprintf(os.Stderr, "Unknown flow type: %s\n", *flowType)
		os.Exit(1)
	}

	if len(flows) == 0 {
		fmt.Println("No flows parsed")
		return
	}

	// Apply filters
	filter := flowviz.NewFlowFilter()
	if *filterTable >= 0 {
		filter.SetTable(*filterTable)
	}
	if *filterPort >= 0 {
		filter.SetInPort(*filterPort)
	}
	flows = filter.FilterFlows(flows)

	if len(flows) == 0 {
		fmt.Println("No flows match the filter criteria")
		return
	}

	// Show statistics
	if *showStats {
		stats := flowviz.NewFlowStats()
		for _, f := range flows {
			stats.Add(f)
		}
		fmt.Println(stats.String())
		fmt.Println("---")
	}

	// Format and output
	var style *flowviz.Style
	if *noColor {
		style = flowviz.NoColorStyle()
	} else {
		style = flowviz.DefaultStyle()
	}

	formatter := flowviz.NewFlowFormatter(os.Stdout, style)

	// Set highlights
	if *highlight != "" {
		keys := strings.Split(*highlight, ",")
		formatter.SetHighlight(keys...)
	}

	// Set omissions
	if *omit != "" {
		keys := strings.Split(*omit, ",")
		formatter.SetOmit(keys...)
	}

	// Apply heat map if specified
	if *heatMap != "" {
		hm := flowviz.NewHeatMap(*heatMap)
		for _, f := range flows {
			hm.Add(f)
		}
		fmt.Println(hm.Summary())
		fmt.Println("---")

		if *topN > 0 {
			flows = hm.TopN(*topN)
			fmt.Printf("Showing top %d flows:\n\n", len(flows))
		}
	}

	// Output flows
	switch *format {
	case "console":
		if *heatMap != "" {
			// Use heat map colors
			hm := flowviz.NewHeatMap(*heatMap)
			for _, f := range flows {
				hm.Add(f)
			}
			for _, f := range flows {
				if !*noColor {
					fmt.Print(hm.GetANSIColor(f))
				}
				if err := formatter.Format(f); err != nil {
					fmt.Fprintf(os.Stderr, "Error formatting flow: %v\n", err)
				}
				if !*noColor {
					fmt.Print("\033[0m")
				}
			}
		} else {
			for _, f := range flows {
				if err := formatter.Format(f); err != nil {
					fmt.Fprintf(os.Stderr, "Error formatting flow: %v\n", err)
				}
			}
		}

	case "json":
		fmt.Println("[")
		for i, f := range flows {
			dict := f.Dict()
			fmt.Print("  {")
			first := true
			for k, v := range dict {
				if !first {
					fmt.Print(", ")
				}
				first = false
				fmt.Printf("\"%s\": %q", k, fmt.Sprintf("%v", v))
			}
			fmt.Print("}")
			if i < len(flows)-1 {
				fmt.Println(",")
			} else {
				fmt.Println()
			}
		}
		fmt.Println("]")

	case "html":
		htmlFormatter := flowviz.NewHTMLFormatter(os.Stdout, nil)
		if *highlight != "" {
			keys := strings.Split(*highlight, ",")
			htmlFormatter.SetHighlight(keys...)
		}
		if *omit != "" {
			keys := strings.Split(*omit, ",")
			htmlFormatter.SetOmit(keys...)
		}
		// Add anchor generator for resubmit links
		htmlFormatter.SetAnchorGen(func(key string, value interface{}) string {
			if key == "resubmit" {
				if m, ok := value.(map[string]interface{}); ok {
					if table, ok := m["table"].(int64); ok {
						return fmt.Sprintf("#table_%d", table)
					}
				}
			}
			return ""
		})
		htmlFormatter.FormatHeader(*htmlTitle)
		htmlFormatter.FormatFlowsByTable(flows)
		htmlFormatter.FormatFooter()

	case "tree":
		tree := flowviz.NewFlowTree(flows)
		treeFormatter := flowviz.NewTreeFormatter(os.Stdout, style)
		if *treeDepth >= 0 {
			treeFormatter.SetMaxDepth(*treeDepth)
		}
		if err := treeFormatter.Format(tree); err != nil {
			fmt.Fprintf(os.Stderr, "Error formatting tree: %v\n", err)
			os.Exit(1)
		}

	case "graph":
		tree := flowviz.NewFlowTree(flows)
		treeFormatter := flowviz.NewTreeFormatter(os.Stdout, style)
		if err := treeFormatter.FormatGraph(tree, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "Error formatting graph: %v\n", err)
			os.Exit(1)
		}

	default:
		fmt.Fprintf(os.Stderr, "Unknown format: %s\n", *format)
		os.Exit(1)
	}
}
