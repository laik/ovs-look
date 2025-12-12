// Example program demonstrating the usage of the OVS Go library.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/laik/ovs-look/pkg/db/data"
	"github.com/laik/ovs-look/pkg/db/idl"
	"github.com/laik/ovs-look/pkg/vlog"
)

func main() {
	// Initialize logging
	log := vlog.New("example")
	log.Init()
	vlog.SetLevel(vlog.DestConsole, vlog.LevelDebug)

	// Default to the OVS database socket
	target := os.Getenv("OVS_DB")
	if target == "" {
		target = "unix:/var/run/openvswitch/db.sock"
	}

	database := os.Getenv("OVS_DATABASE")
	if database == "" {
		database = "Open_vSwitch"
	}

	fmt.Printf("Connecting to %s, database %s\n", target, database)

	// Create IDL client
	client := idl.New(target, database)

	// Connect
	if err := client.Connect(); err != nil {
		fmt.Printf("Failed to connect: %v\n", err)
		os.Exit(1)
	}
	defer client.Close()

	// Fetch schema
	if err := client.FetchSchema(); err != nil {
		fmt.Printf("Failed to fetch schema: %v\n", err)
		os.Exit(1)
	}

	// Print schema info
	schema := client.GetSchema()
	fmt.Printf("Database: %s, Version: %s\n", schema.Name, schema.Version)
	fmt.Printf("Tables: %v\n", schema.TableNames())

	// Start monitoring
	if err := client.Monitor(); err != nil {
		fmt.Printf("Failed to start monitor: %v\n", err)
		os.Exit(1)
	}

	// Wait a bit for initial data
	time.Sleep(100 * time.Millisecond)

	// List bridges
	fmt.Println("\n--- Bridges ---")
	bridgeTable, err := client.GetTable("Bridge")
	if err != nil {
		fmt.Printf("Bridge table not found: %v\n", err)
	} else {
		for _, row := range bridgeTable.GetAllRows() {
			name, _ := row.GetString("name")
			fmt.Printf("Bridge: %s (UUID: %s)\n", name, row.UUID.String())
		}
	}

	// List ports
	fmt.Println("\n--- Ports ---")
	portTable, err := client.GetTable("Port")
	if err != nil {
		fmt.Printf("Port table not found: %v\n", err)
	} else {
		for _, row := range portTable.GetAllRows() {
			name, _ := row.GetString("name")
			fmt.Printf("Port: %s (UUID: %s)\n", name, row.UUID.String())
		}
	}

	// List interfaces
	fmt.Println("\n--- Interfaces ---")
	ifaceTable, err := client.GetTable("Interface")
	if err != nil {
		fmt.Printf("Interface table not found: %v\n", err)
	} else {
		for _, row := range ifaceTable.GetAllRows() {
			name, _ := row.GetString("name")
			ifaceType, _ := row.GetString("type")
			fmt.Printf("Interface: %s (type: %s, UUID: %s)\n", name, ifaceType, row.UUID.String())
		}
	}

	// Example transaction (commented out to avoid modifying the database)
	fmt.Println("\n--- Example Transaction (dry run) ---")
	txn, err := client.NewTransaction()
	if err != nil {
		fmt.Printf("Failed to create transaction: %v\n", err)
		os.Exit(1)
	}

	// This would add an external-id to the Open_vSwitch table
	txn.Comment("Example transaction from Go OVS library")

	// To actually run:
	// results, err := txn.Commit()
	fmt.Println("Transaction created but not committed (dry run)")

	// Keep the connection alive for a bit to receive updates
	fmt.Println("\nWaiting for updates (press Ctrl+C to exit)...")
	seqno := client.GetSeqno()
	for i := 0; i < 10; i++ {
		if client.WaitForChange(1 * time.Second) {
			newSeqno := client.GetSeqno()
			fmt.Printf("Database changed: seqno %d -> %d\n", seqno, newSeqno)
			seqno = newSeqno
		}
	}

	fmt.Println("Done!")
	_ = txn
	_ = data.NewRow() // Just to show usage
}
