package parity_test

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/parity"
)

// updateLedger switches TestParityLedger from the drift gate into the
// generator: it re-derives the item set and rewrites parity/ledger.json,
// preserving the status and evidence of existing ids.
var updateLedger = flag.Bool("update", false, "regenerate the parity ledger from the tree")

// TestParityLedger is the parity-ledger drift gate. Without -update it
// re-derives the item set from the tree and fails when ledger.json differs
// (missing or extra ids, or a changed kind or source), naming the regeneration
// command. With -update it regenerates ledger.json from the tree.
func TestParityLedger(t *testing.T) {
	packageDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("cannot determine the parity package directory: %v; regenerate the parity ledger with: %s", err, parity.RegenerateCommand)
	}
	packageDir = strings.TrimRight(packageDir, "/")
	// An uncleaned path to the repository root: it resolves to the same
	// directory but stays lexically inside the module root, so Go's test cache
	// re-hashes every file the derivation opens instead of serving a stale pass
	// after a source file changes.
	repoRoot := packageDir + "/../../.."
	ledgerPath := packageDir + "/" + parity.LedgerFile

	if *updateLedger {
		if err := parity.Regenerate(repoRoot, ledgerPath); err != nil {
			t.Fatalf("cannot regenerate the parity ledger: %v", err)
		}
		return
	}

	actual, err := parity.Load(ledgerPath)
	if err != nil {
		t.Fatalf("cannot read the parity ledger %s: %v; regenerate it with: %s", parity.LedgerFile, err, parity.RegenerateCommand)
	}
	derived, err := parity.Derive(repoRoot)
	if err != nil {
		t.Fatalf("cannot derive the parity ledger from the tree: %v; regenerate it with: %s", err, parity.RegenerateCommand)
	}

	mismatches := parity.Diff(actual, derived)
	if len(mismatches) == 0 {
		return
	}

	var b strings.Builder
	fmt.Fprintf(&b, "parity ledger drift: %s does not match the tree (%d difference(s)):\n", parity.LedgerFile, len(mismatches))
	const maxListed = 25
	for i, mismatch := range mismatches {
		if i == maxListed {
			fmt.Fprintf(&b, "  ... and %d more\n", len(mismatches)-maxListed)
			break
		}
		switch mismatch.Issue {
		case "missing":
			fmt.Fprintf(&b, "  missing item %s (source %s)\n", mismatch.ID, mismatch.Want)
		case "extra":
			fmt.Fprintf(&b, "  extra item %s (source %s no longer derives it)\n", mismatch.ID, mismatch.Got)
		default:
			fmt.Fprintf(&b, "  %s changed for %s: want %q, got %q\n", mismatch.Issue, mismatch.ID, mismatch.Want, mismatch.Got)
		}
	}
	fmt.Fprintf(&b, "Regenerate the parity ledger with: %s", parity.RegenerateCommand)
	t.Fatal(b.String())
}

// TestCommittedLedgerIsPopulated keeps the committed ledger sane: every kind
// is represented and every item carries the required fields.
func TestCommittedLedgerIsPopulated(t *testing.T) {
	ledger, err := parity.Load(parity.LedgerFile)
	if err != nil {
		t.Fatalf("cannot read %s: %v; regenerate it with: %s", parity.LedgerFile, err, parity.RegenerateCommand)
	}
	if ledger.Version != parity.LedgerVersion {
		t.Fatalf("%s has version %d, want %d; regenerate it with: %s", parity.LedgerFile, ledger.Version, parity.LedgerVersion, parity.RegenerateCommand)
	}
	seen := make(map[parity.Kind]int)
	ids := make(map[string]struct{}, len(ledger.Items))
	for _, item := range ledger.Items {
		if item.ID == "" || item.Kind == "" || item.Source == "" || item.Status == "" {
			t.Fatalf("%s contains an item with an empty required field: %+v; regenerate it with: %s", parity.LedgerFile, item, parity.RegenerateCommand)
		}
		if _, dup := ids[item.ID]; dup {
			t.Fatalf("%s contains duplicate id %q; regenerate it with: %s", parity.LedgerFile, item.ID, parity.RegenerateCommand)
		}
		ids[item.ID] = struct{}{}
		seen[item.Kind]++
	}
	for _, kind := range []parity.Kind{
		parity.KindRoute,
		parity.KindSettingsSection,
		parity.KindIPCEndpoint,
		parity.KindBuiltinTool,
	} {
		if seen[kind] == 0 {
			t.Fatalf("%s has no %q items; regenerate it with: %s", parity.LedgerFile, kind, parity.RegenerateCommand)
		}
	}
}
