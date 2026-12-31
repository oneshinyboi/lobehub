// Package parity derives and checks the parity ledger of the Electron
// desktop's surfaces for the native desktop app.
//
// ledger.json in this directory is generated from the repository tree by
// Derive and Regenerate. It lists four kinds of item — route,
// settings-section, ipc-endpoint and builtin-tool — each with a stable id, its
// source path, a status (initially "todo") and free-form evidence. The drift
// test in this package re-derives the item set and fails when the committed
// ledger differs, naming the regeneration command.
package parity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
)

const (
	// LedgerFile is the ledger's file name inside the parity package directory.
	LedgerFile = "ledger.json"

	// LedgerVersion is the schema version written to ledger.json.
	LedgerVersion = 1

	// RegenerateCommand rebuilds ledger.json from the tree.
	RegenerateCommand = "cd apps/desktop-mygo && go test ./parity -run TestParityLedger -update"
)

// Kind identifies which surface family a ledger item belongs to.
type Kind string

const (
	// KindRoute is a unique `path: '...'` literal under src/spa/router
	// (non-test .ts/.tsx files).
	KindRoute Kind = "route"
	// KindSettingsSection is an immediate subdirectory of src/features/Settings.
	KindSettingsSection Kind = "settings-section"
	// KindIPCEndpoint is an @IpcMethod()-decorated method under the Electron
	// main controllers, named by controller (the controller file's base name)
	// and method.
	KindIPCEndpoint Kind = "ipc-endpoint"
	// KindBuiltinTool is a packages/builtin-tool-* directory.
	KindBuiltinTool Kind = "builtin-tool"
)

// StatusTodo is the status every newly derived item starts with.
const StatusTodo = "todo"

// kindOrder fixes the order kinds appear in the ledger.
var kindOrder = map[Kind]int{
	KindRoute:           0,
	KindSettingsSection: 1,
	KindIPCEndpoint:     2,
	KindBuiltinTool:     3,
}

// Item is one entry of the parity ledger. ID, Kind and Source are derived from
// the tree; Status and Evidence are maintainer state that regeneration
// preserves by id.
type Item struct {
	ID       string          `json:"id"`
	Kind     Kind            `json:"kind"`
	Source   string          `json:"source"`
	Status   string          `json:"status"`
	Evidence json.RawMessage `json:"evidence"`
}

// Ledger is the committed parity ledger.
type Ledger struct {
	Items   []Item `json:"items"`
	Version int    `json:"version"`
}

func emptyEvidence() json.RawMessage {
	return json.RawMessage(`""`)
}

func newItem(id string, kind Kind, source string) Item {
	return Item{
		ID:       id,
		Kind:     kind,
		Source:   source,
		Status:   StatusTodo,
		Evidence: emptyEvidence(),
	}
}

func normalizeItem(item *Item) {
	if item.Status == "" {
		item.Status = StatusTodo
	}
	if len(item.Evidence) == 0 || string(bytes.TrimSpace(item.Evidence)) == "null" {
		item.Evidence = emptyEvidence()
		return
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, item.Evidence); err == nil {
		item.Evidence = json.RawMessage(compact.Bytes())
	}
}

// Load reads a ledger file.
func Load(path string) (Ledger, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Ledger{}, err
	}
	var ledger Ledger
	if err := json.Unmarshal(data, &ledger); err != nil {
		return Ledger{}, fmt.Errorf("parse parity ledger %s: %w", path, err)
	}
	if ledger.Version == 0 {
		ledger.Version = LedgerVersion
	}
	for i := range ledger.Items {
		normalizeItem(&ledger.Items[i])
	}
	return ledger, nil
}

// Merge applies a freshly derived item set to an existing ledger. Matching ids
// keep their status and evidence; new ids start as todo with empty evidence;
// ids no longer derived are dropped; kind and source follow the tree.
func Merge(existing, derived Ledger) (Ledger, error) {
	previous := make(map[string]Item, len(existing.Items))
	for _, item := range existing.Items {
		if item.ID == "" {
			return Ledger{}, errors.New("existing parity ledger contains an item with an empty id")
		}
		if _, dup := previous[item.ID]; dup {
			return Ledger{}, fmt.Errorf("existing parity ledger contains duplicate id %q", item.ID)
		}
		normalizeItem(&item)
		previous[item.ID] = item
	}

	items := make([]Item, 0, len(derived.Items))
	seen := make(map[string]struct{}, len(derived.Items))
	for _, item := range derived.Items {
		if item.ID == "" {
			return Ledger{}, errors.New("derived item has an empty id")
		}
		if _, dup := seen[item.ID]; dup {
			return Ledger{}, fmt.Errorf("derived item set contains duplicate id %q", item.ID)
		}
		seen[item.ID] = struct{}{}

		next := newItem(item.ID, item.Kind, item.Source)
		if prev, ok := previous[item.ID]; ok {
			next.Status = prev.Status
			next.Evidence = prev.Evidence
		}
		items = append(items, next)
	}
	sortItems(items)
	return Ledger{Items: items, Version: LedgerVersion}, nil
}

// Derive builds the item set for the repository rooted at root. Every item it
// returns starts as todo with empty evidence.
func Derive(root string) (Ledger, error) {
	routes, err := deriveRoutes(root)
	if err != nil {
		return Ledger{}, err
	}
	settings, err := deriveSettingsSections(root)
	if err != nil {
		return Ledger{}, err
	}
	ipcEndpoints, err := deriveIPCEndpoints(root)
	if err != nil {
		return Ledger{}, err
	}
	tools, err := deriveBuiltinTools(root)
	if err != nil {
		return Ledger{}, err
	}

	items := make([]Item, 0, len(routes)+len(settings)+len(ipcEndpoints)+len(tools))
	items = append(items, routes...)
	items = append(items, settings...)
	items = append(items, ipcEndpoints...)
	items = append(items, tools...)
	sortItems(items)

	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		if _, dup := seen[item.ID]; dup {
			return Ledger{}, fmt.Errorf("derived duplicate parity item id %q", item.ID)
		}
		seen[item.ID] = struct{}{}
	}
	return Ledger{Items: items, Version: LedgerVersion}, nil
}

func sortItems(items []Item) {
	sort.SliceStable(items, func(i, j int) bool {
		ki, kj := kindOrder[items[i].Kind], kindOrder[items[j].Kind]
		if ki != kj {
			return ki < kj
		}
		if items[i].ID != items[j].ID {
			return items[i].ID < items[j].ID
		}
		return items[i].Source < items[j].Source
	})
}

// Format encodes a ledger the way ledger.json is committed. The output is
// deterministic and matches the repository's prettier JSON style: every item
// is wider than the 100-column print width, so each object stays expanded and
// regenerating on an unchanged tree is byte-identical.
func Format(ledger Ledger) ([]byte, error) {
	if ledger.Version == 0 {
		ledger.Version = LedgerVersion
	}
	items := make([]Item, len(ledger.Items))
	copy(items, ledger.Items)
	for i := range items {
		normalizeItem(&items[i])
	}
	ledger.Items = items

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(ledger); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Write formats a ledger and writes it to path.
func Write(path string, ledger Ledger) error {
	data, err := Format(ledger)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Regenerate derives the ledger from the tree rooted at root, merges it with
// the ledger currently at ledgerPath (if any), preserving status and evidence
// by id, and writes the result to ledgerPath.
func Regenerate(root, ledgerPath string) error {
	existing := Ledger{Version: LedgerVersion}
	if _, err := os.Stat(ledgerPath); err == nil {
		loaded, loadErr := Load(ledgerPath)
		if loadErr != nil {
			return loadErr
		}
		existing = loaded
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat parity ledger %s: %w", ledgerPath, err)
	}

	derived, err := Derive(root)
	if err != nil {
		return err
	}
	merged, err := Merge(existing, derived)
	if err != nil {
		return err
	}
	if err := Write(ledgerPath, merged); err != nil {
		return fmt.Errorf("write parity ledger %s: %w", ledgerPath, err)
	}
	return nil
}

// Mismatch is one difference between the committed ledger and the item set
// re-derived from the tree.
type Mismatch struct {
	ID    string
	Issue string // missing, extra, duplicate, kind, source
	Want  string
	Got   string
}

// Diff compares the committed ledger (actual) with the item set re-derived
// from the tree (derived). Status and evidence are maintainer state and are
// not compared.
func Diff(actual, derived Ledger) []Mismatch {
	var out []Mismatch

	actualByID := make(map[string]Item, len(actual.Items))
	for _, item := range actual.Items {
		if _, dup := actualByID[item.ID]; dup {
			out = append(out, Mismatch{ID: item.ID, Issue: "duplicate", Got: item.Source})
			continue
		}
		actualByID[item.ID] = item
	}

	derivedByID := make(map[string]Item, len(derived.Items))
	for _, item := range derived.Items {
		derivedByID[item.ID] = item
	}

	for _, want := range derived.Items {
		got, ok := actualByID[want.ID]
		if !ok {
			out = append(out, Mismatch{ID: want.ID, Issue: "missing", Want: want.Source})
			continue
		}
		if got.Kind != want.Kind {
			out = append(out, Mismatch{ID: want.ID, Issue: "kind", Want: string(want.Kind), Got: string(got.Kind)})
		}
		if got.Source != want.Source {
			out = append(out, Mismatch{ID: want.ID, Issue: "source", Want: want.Source, Got: got.Source})
		}
	}

	for _, got := range actual.Items {
		if _, ok := derivedByID[got.ID]; !ok {
			out = append(out, Mismatch{ID: got.ID, Issue: "extra", Got: got.Source})
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].ID != out[j].ID {
			return out[i].ID < out[j].ID
		}
		return out[i].Issue < out[j].Issue
	})
	return out
}
