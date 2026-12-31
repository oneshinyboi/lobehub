package trpc

import (
	"encoding/json"
	"fmt"
)

// ProcedureKind is the kind of a tRPC procedure.
type ProcedureKind string

const (
	// KindQuery marks a tRPC query procedure.
	KindQuery ProcedureKind = "query"
	// KindMutation marks a tRPC mutation procedure.
	KindMutation ProcedureKind = "mutation"
	// KindSubscription marks a tRPC subscription procedure.
	KindSubscription ProcedureKind = "subscription"
)

// Procedure is one lambda tRPC procedure from the generated inventory.
type Procedure struct {
	Name        string          `json:"name"`
	Kind        ProcedureKind   `json:"kind"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// HasInput reports whether the procedure declares an input parser.
func (p Procedure) HasInput() bool {
	return len(p.InputSchema) > 0 && string(p.InputSchema) != "null"
}

// InventoryCounts summarizes the procedures in the generated inventory.
type InventoryCounts struct {
	Total        int `json:"total"`
	Query        int `json:"query"`
	Mutation     int `json:"mutation"`
	Subscription int `json:"subscription"`
	WithInput    int `json:"withInput"`
}

// ProcedureInventory is the generated lambda tRPC procedure catalog.
type ProcedureInventory struct {
	SourceFingerprint string          `json:"sourceFingerprint"`
	Counts            InventoryCounts `json:"counts"`
	Procedures        []Procedure     `json:"procedures"`
}

// Inventory holds the embedded generated procedure catalog.
var Inventory = mustLoadInventory(generatedInventoryJSON)

// Procedures is the name-sorted list of lambda procedures.
var Procedures = Inventory.Procedures

var procedureIndex = buildProcedureIndex(Inventory.Procedures)

func mustLoadInventory(data []byte) *ProcedureInventory {
	var inventory ProcedureInventory
	if err := json.Unmarshal(data, &inventory); err != nil {
		panic(fmt.Sprintf("trpc: invalid embedded procedure inventory: %v", err))
	}
	if len(inventory.Procedures) == 0 {
		panic("trpc: embedded procedure inventory is empty")
	}
	return &inventory
}

func buildProcedureIndex(procedures []Procedure) map[string]Procedure {
	index := make(map[string]Procedure, len(procedures))
	for _, procedure := range procedures {
		index[procedure.Name] = procedure
	}
	return index
}

// LookupProcedure returns the procedure with the given name.
func LookupProcedure(name string) (Procedure, bool) {
	procedure, ok := procedureIndex[name]
	return procedure, ok
}
