# OVS-Look

A Go implementation of OVS (Open vSwitch) flow visualization and OVSDB client library, inspired by the [OVS Python library](https://github.com/openvswitch/ovs/tree/main/python/ovs).

## Features

### Flow Parsing & Visualization (`ovs-flowviz`)

A powerful CLI tool for parsing and visualizing OVS flows with multiple output formats:

- **Console Output** - Colored terminal output with syntax highlighting
- **HTML Output** - Interactive HTML pages with hyperlinks for resubmit actions
- **Tree View** - Visualize flow resubmit chains as a tree structure
- **Graph Output** - DOT format for Graphviz visualization
- **Heat Map** - Color flows based on packet/byte counts
- **JSON Export** - Structured JSON output for further processing

### OVSDB Client Library

A complete Go library for interacting with OVSDB:

- JSON-RPC protocol implementation
- Stream-based connections (Unix socket, TCP, SSL)
- Automatic reconnection with exponential backoff
- Schema parsing and validation
- IDL (Interface Definition Language) support
- Transaction support

## Installation

```bash
go install github.com/laik/ovs-look/cmd/ovs-flowviz@latest
```

Or build from source:

```bash
git clone https://github.com/laik/ovs-look.git
cd ovs-look
go build ./cmd/ovs-flowviz
```

## Usage

### Basic Flow Visualization

```bash
# From file
ovs-flowviz -f flows.txt

# From stdin (pipe from ovs-ofctl)
ovs-ofctl dump-flows br0 | ovs-flowviz

# Datapath flows
ovs-dpctl dump-flows | ovs-flowviz -t odp
```

### Output Formats

```bash
# Console output (default, with colors)
ovs-flowviz -f flows.txt -format console

# HTML output
ovs-flowviz -f flows.txt -format html > flows.html

# JSON output
ovs-flowviz -f flows.txt -format json

# Tree view (resubmit chains)
ovs-flowviz -f flows.txt -format tree

# DOT graph (for Graphviz)
ovs-flowviz -f flows.txt -format graph | dot -Tpng -o flows.png
```

### Filtering

```bash
# Filter by table
ovs-flowviz -f flows.txt -table 0

# Filter by input port
ovs-flowviz -f flows.txt -in_port 1

# Combine filters
ovs-flowviz -f flows.txt -table 0 -in_port 1
```

### Heat Map Visualization

```bash
# Color by packet count
ovs-flowviz -f flows.txt -heat n_packets

# Color by byte count
ovs-flowviz -f flows.txt -heat n_bytes

# Show top 10 flows by packets
ovs-flowviz -f flows.txt -heat n_packets -top 10
```

### Highlighting and Omitting

```bash
# Highlight specific keys
ovs-flowviz -f flows.txt -highlight in_port,dl_type

# Omit specific keys
ovs-flowviz -f flows.txt -omit duration,idle_age

# Show statistics
ovs-flowviz -f flows.txt -stats
```

### All Options

```
Usage of ovs-flowviz:
  -f string
        Input file (default: stdin)
  -t string
        Flow type: ofp (OpenFlow) or odp (Datapath) (default "ofp")
  -format string
        Output format: console, json, html, tree, graph (default "console")
  -table int
        Filter by table number (default -1)
  -in_port int
        Filter by in_port (default -1)
  -highlight string
        Comma-separated list of keys to highlight
  -omit string
        Comma-separated list of keys to omit
  -heat string
        Heat map field: n_packets, n_bytes, duration
  -top int
        Show top N flows by heat map field
  -stats
        Show flow statistics
  -no-color
        Disable colored output
  -title string
        Title for HTML output (default "OVS Flow Visualization")
  -depth int
        Max tree depth to display (-1 for unlimited) (default -1)
```

## Library Usage

### OVSDB Client

```go
package main

import (
    "fmt"
    "github.com/laik/ovs-look/pkg/db/idl"
    "github.com/laik/ovs-look/pkg/db/schema"
)

func main() {
    // Load schema
    s, _ := schema.FromFile("vswitch.ovsschema")
    
    // Create IDL client
    client := idl.NewIDL("unix:/var/run/openvswitch/db.sock", s)
    
    // Run and monitor
    client.Run()
}
```

### Flow Parsing

```go
package main

import (
    "fmt"
    "github.com/laik/ovs-look/pkg/flow"
)

func main() {
    lines := []string{
        "cookie=0x0, duration=100.5s, table=0, n_packets=1000, n_bytes=100000, priority=100,in_port=1 actions=output:2",
    }
    
    flows, _ := flow.ParseOFPFlows(lines)
    for _, f := range flows {
        fmt.Printf("Table: %v, Packets: %v\n", 
            f.Flow.Info()["table"], 
            f.Flow.Info()["n_packets"])
    }
}
```

### Flow Visualization

```go
package main

import (
    "os"
    "github.com/laik/ovs-look/pkg/flow"
    "github.com/laik/ovs-look/pkg/flowviz"
)

func main() {
    lines := []string{
        "cookie=0x0, table=0, priority=100 actions=resubmit(,1)",
        "cookie=0x0, table=1, priority=100 actions=output:2",
    }
    
    flows, _ := flow.ParseOFPFlows(lines)
    var flowList []*flow.Flow
    for _, f := range flows {
        flowList = append(flowList, f.Flow)
    }
    
    // Console output
    formatter := flowviz.NewFlowFormatter(os.Stdout, flowviz.DefaultStyle())
    formatter.FormatFlows(flowList)
    
    // HTML output
    htmlFormatter := flowviz.NewHTMLFormatter(os.Stdout, nil)
    htmlFormatter.FormatHeader("My Flows")
    htmlFormatter.FormatFlowsByTable(flowList)
    htmlFormatter.FormatFooter()
    
    // Tree visualization
    tree := flowviz.NewFlowTree(flowList)
    treeFormatter := flowviz.NewTreeFormatter(os.Stdout, flowviz.DefaultStyle())
    treeFormatter.Format(tree)
}
```

## Project Structure

```
ovs-look/
├── cmd/
│   └── ovs-flowviz/      # CLI tool
│       └── main.go
├── pkg/
│   ├── db/               # OVSDB components
│   │   ├── data/         # Data handling
│   │   ├── idl/          # IDL client
│   │   ├── schema/       # Schema parsing
│   │   └── types/        # OVSDB types
│   ├── flow/             # Flow parsing
│   │   ├── flow.go       # Core flow types
│   │   ├── kv.go         # Key-value parsing
│   │   ├── decoders.go   # Value decoders
│   │   ├── ofp.go        # OpenFlow parsing
│   │   └── odp.go        # Datapath parsing
│   ├── flowviz/          # Flow visualization
│   │   ├── flowviz.go    # Console formatter
│   │   ├── html.go       # HTML formatter
│   │   ├── heatmap.go    # Heat map
│   │   ├── tree.go       # Tree visualization
│   │   └── processor.go  # JSON encoding
│   ├── jsonrpc/          # JSON-RPC protocol
│   ├── poller/           # Event polling
│   ├── reconnect/        # Reconnection FSM
│   ├── socketutil/       # Socket utilities
│   ├── stream/           # Bidirectional streams
│   ├── util/             # Common utilities
│   └── vlog/             # Logging
└── go.mod
```

## Reference

This project is inspired by and references the [Open vSwitch Python library](https://github.com/openvswitch/ovs/tree/main/python/ovs), implementing equivalent functionality in Go for better performance and easier integration with Go-based infrastructure tools.

## License

Apache License 2.0
