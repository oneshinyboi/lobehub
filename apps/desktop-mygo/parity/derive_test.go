package parity_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/parity"
)

func writeFixtureFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func makeFixtureDirs(t *testing.T, root string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
	}
}

// newFixture creates a minimal repository tree with the four source roots the
// derivation reads; individual tests add the files or directories they need.
func newFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	makeFixtureDirs(t, root,
		"src/spa/router",
		"src/features/Settings",
		"apps/desktop/src/main/controllers",
		"packages",
	)
	return root
}

type itemView struct {
	ID       string
	Kind     string
	Source   string
	Status   string
	Evidence string
}

func viewItems(t *testing.T, items []parity.Item) []itemView {
	t.Helper()
	out := make([]itemView, len(items))
	for i, item := range items {
		if !json.Valid(item.Evidence) {
			t.Fatalf("item %s has invalid evidence JSON %q", item.ID, string(item.Evidence))
		}
		out[i] = itemView{
			ID:       item.ID,
			Kind:     string(item.Kind),
			Source:   item.Source,
			Status:   item.Status,
			Evidence: string(item.Evidence),
		}
	}
	return out
}

func itemsOfKind(t *testing.T, items []parity.Item, kind parity.Kind) []itemView {
	t.Helper()
	var out []itemView
	for _, item := range items {
		if item.Kind == kind {
			out = append(out, viewItems(t, []parity.Item{item})[0])
		}
	}
	return out
}

func requireItems(t *testing.T, label string, got, want []itemView) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s items mismatch:\n got: %+v\nwant: %+v", label, got, want)
	}
}

func todo(kind string, id, source string) itemView {
	return itemView{ID: id, Kind: kind, Source: source, Status: "todo", Evidence: `""`}
}

func TestDeriveRoutes(t *testing.T) {
	root := newFixture(t)

	writeFixtureFile(t, root, "src/spa/router/a.ts",
		"export const a = [{ path: '/chat' }, { path: '/settings' }];\n")
	writeFixtureFile(t, root, "src/spa/router/b.tsx", strings.Join([]string{
		"const routes = [",
		"  { path: '/chat' },",
		"  { path: '/agent/:aid' },",
		"  { path: '/chat' }, // duplicate route",
		"  { path: `/template/${id}` }, // template literal: not a string literal",
		"  { path: \"/double\" }, // double quotes: not derived",
		"];",
	}, "\n")+"\n")
	writeFixtureFile(t, root, "src/spa/router/nested/deep.tsx", "export const d = [{ path: '/nested' }];\n")
	writeFixtureFile(t, root, "src/spa/router/a.test.ts", "export const t = [{ path: '/test-only' }];\n")
	writeFixtureFile(t, root, "src/spa/router/b.test.tsx", "export const t = [{ path: '/test-only-tsx' }];\n")
	writeFixtureFile(t, root, "src/spa/router/notes.md", "path: '/markdown-ignored'\n")

	ledger, err := parity.Derive(root)
	if err != nil {
		t.Fatalf("Derive: %v", err)
	}
	got := itemsOfKind(t, ledger.Items, parity.KindRoute)
	want := []itemView{
		todo("route", "route:/agent/:aid", "src/spa/router/b.tsx"),
		todo("route", "route:/chat", "src/spa/router/a.ts"),
		todo("route", "route:/nested", "src/spa/router/nested/deep.tsx"),
		todo("route", "route:/settings", "src/spa/router/a.ts"),
	}
	requireItems(t, "route", got, want)
}

func TestDeriveSettingsSections(t *testing.T) {
	root := newFixture(t)
	makeFixtureDirs(t, root,
		"src/features/Settings/about",
		"src/features/Settings/advanced/sub",
		"src/features/Settings/common",
		"src/features/Settings/Layout",
	)
	writeFixtureFile(t, root, "src/features/Settings/not-a-section.ts", "export {};\n")
	writeFixtureFile(t, root, "src/features/Settings/about/index.ts", "export {};\n")

	ledger, err := parity.Derive(root)
	if err != nil {
		t.Fatalf("Derive: %v", err)
	}
	got := itemsOfKind(t, ledger.Items, parity.KindSettingsSection)
	want := []itemView{
		todo("settings-section", "settings-section:Layout", "src/features/Settings/Layout"),
		todo("settings-section", "settings-section:about", "src/features/Settings/about"),
		todo("settings-section", "settings-section:advanced", "src/features/Settings/advanced"),
		todo("settings-section", "settings-section:common", "src/features/Settings/common"),
	}
	requireItems(t, "settings section", got, want)
}

func TestDeriveIPCEndpoints(t *testing.T) {
	root := newFixture(t)
	writeFixtureFile(t, root, "apps/desktop/src/main/controllers/AuthCtr.ts", `import { ControllerModule, IpcMethod } from './index';

export default class AuthCtr extends ControllerModule {
  // Its @IpcMethod() decorator is mentioned only in prose here.
  @IpcMethod()
  async requestAuthorization(config: DataSyncConfig) {
    return config;
  }

  @IpcMethod()
  public async clientReady(): Promise<boolean> {
    return true;
  }
}
`)
	writeFixtureFile(t, root, "apps/desktop/src/main/controllers/NotificationCtr.ts",
		"export default class NotificationCtr {\n  @IpcMethod()\n  setBadgeCount(count: number): void {}\n}\n")
	writeFixtureFile(t, root, "apps/desktop/src/main/controllers/NotificationCtr.mac.ts",
		"export default class NotificationCtr {\n  @IpcMethod()\n  setBadgeCount(count: number): void {}\n}\n")
	writeFixtureFile(t, root, "apps/desktop/src/main/controllers/nested/DeepCtr.ts",
		"class DeepCtr {\n  @IpcMethod()\n  static async getStatus() {}\n}\n")
	writeFixtureFile(t, root, "apps/desktop/src/main/controllers/__tests__/AuthCtr.test.ts",
		"// Its @IpcMethod decorator will execute.\nconst label = '@IpcMethod()';\n")

	ledger, err := parity.Derive(root)
	if err != nil {
		t.Fatalf("Derive: %v", err)
	}
	got := itemsOfKind(t, ledger.Items, parity.KindIPCEndpoint)
	want := []itemView{
		todo("ipc-endpoint", "ipc-endpoint:AuthCtr.clientReady", "apps/desktop/src/main/controllers/AuthCtr.ts"),
		todo("ipc-endpoint", "ipc-endpoint:AuthCtr.requestAuthorization", "apps/desktop/src/main/controllers/AuthCtr.ts"),
		todo("ipc-endpoint", "ipc-endpoint:DeepCtr.getStatus", "apps/desktop/src/main/controllers/nested/DeepCtr.ts"),
		todo("ipc-endpoint", "ipc-endpoint:NotificationCtr.mac.setBadgeCount", "apps/desktop/src/main/controllers/NotificationCtr.mac.ts"),
		todo("ipc-endpoint", "ipc-endpoint:NotificationCtr.setBadgeCount", "apps/desktop/src/main/controllers/NotificationCtr.ts"),
	}
	requireItems(t, "ipc endpoint", got, want)
}

func TestDeriveBuiltinTools(t *testing.T) {
	root := newFixture(t)
	makeFixtureDirs(t, root,
		"packages/builtin-tool-alpha",
		"packages/builtin-tool-beta",
		"packages/builtin-tools",          // registry package: no trailing hyphen
		"packages/business/builtin-tools", // business wrappers: no trailing hyphen
		"packages/other-package",
	)
	writeFixtureFile(t, root, "packages/builtin-tool-file.ts", "export {};\n")

	ledger, err := parity.Derive(root)
	if err != nil {
		t.Fatalf("Derive: %v", err)
	}
	got := itemsOfKind(t, ledger.Items, parity.KindBuiltinTool)
	want := []itemView{
		todo("builtin-tool", "builtin-tool:alpha", "packages/builtin-tool-alpha"),
		todo("builtin-tool", "builtin-tool:beta", "packages/builtin-tool-beta"),
	}
	requireItems(t, "builtin tool", got, want)
}

func fixtureItem(id string, kind parity.Kind, source, status, evidence string) parity.Item {
	return parity.Item{
		ID:       id,
		Kind:     kind,
		Source:   source,
		Status:   status,
		Evidence: json.RawMessage(evidence),
	}
}

func TestMergePreservesStatusAndEvidence(t *testing.T) {
	derived := parity.Ledger{Version: parity.LedgerVersion, Items: []parity.Item{
		fixtureItem("route:/chat", parity.KindRoute, "src/spa/router/new.tsx", "todo", `""`),
		fixtureItem("route:/new", parity.KindRoute, "src/spa/router/new.tsx", "todo", `""`),
		fixtureItem("settings-section:about", parity.KindSettingsSection, "src/features/Settings/about", "todo", `""`),
	}}
	existing := parity.Ledger{Version: parity.LedgerVersion, Items: []parity.Item{
		fixtureItem("route:/chat", parity.KindRoute, "src/spa/router/old.tsx", "verified", `"test:TestChat"`),
		fixtureItem("route:/removed", parity.KindRoute, "src/spa/router/removed.tsx", "verified", `["screenshot.png"]`),
		fixtureItem("settings-section:about", parity.KindSettingsSection, "src/features/Settings/about", "in-progress", `["shot-a.png", "shot-b.png"]`),
	}}

	merged, err := parity.Merge(existing, derived)
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	got := viewItems(t, merged.Items)
	want := []itemView{
		{ID: "route:/chat", Kind: "route", Source: "src/spa/router/new.tsx", Status: "verified", Evidence: `"test:TestChat"`},
		{ID: "route:/new", Kind: "route", Source: "src/spa/router/new.tsx", Status: "todo", Evidence: `""`},
		{ID: "settings-section:about", Kind: "settings-section", Source: "src/features/Settings/about", Status: "in-progress", Evidence: `["shot-a.png","shot-b.png"]`},
	}
	requireItems(t, "merged", got, want)
}

func TestRegeneratePreservesAddsAndIsByteIdentical(t *testing.T) {
	root := newFixture(t)
	writeFixtureFile(t, root, "src/spa/router/routes.tsx",
		"export const r = [{ path: '/chat' }, { path: '/drop-me' }];\n")
	makeFixtureDirs(t, root, "src/features/Settings/about", "src/features/Settings/obsolete")
	writeFixtureFile(t, root, "apps/desktop/src/main/controllers/AuthCtr.ts",
		"export default class AuthCtr {\n  @IpcMethod()\n  async login() {}\n}\n")
	makeFixtureDirs(t, root, "packages/builtin-tool-alpha", "packages/builtin-tool-old")
	ledgerPath := filepath.Join(t.TempDir(), "ledger.json")

	if err := parity.Regenerate(root, ledgerPath); err != nil {
		t.Fatalf("first Regenerate: %v", err)
	}
	first, err := parity.Load(ledgerPath)
	if err != nil {
		t.Fatalf("Load after first Regenerate: %v", err)
	}
	for _, item := range first.Items {
		if item.Status != parity.StatusTodo || string(item.Evidence) != `""` {
			t.Fatalf("freshly derived item %s is %+v, want todo with empty evidence", item.ID, item)
		}
	}

	// Mark one item as verified with evidence, the way a feature records parity.
	for i := range first.Items {
		if first.Items[i].ID == "route:/chat" {
			first.Items[i].Status = "verified"
			first.Items[i].Evidence = json.RawMessage(`"test:TestChat"`)
		}
	}
	if err := parity.Write(ledgerPath, first); err != nil {
		t.Fatalf("Write edited ledger: %v", err)
	}

	// The tree moves on: /chat stays, /drop-me is gone and /extra appears; the
	// obsolete settings section and old tool disappear while advanced and beta
	// are added; the IPC endpoint is unchanged.
	writeFixtureFile(t, root, "src/spa/router/routes.tsx",
		"export const r = [{ path: '/chat' }];\n")
	writeFixtureFile(t, root, "src/spa/router/extra.tsx", "export const e = [{ path: '/extra' }];\n")
	if err := os.RemoveAll(filepath.Join(root, "src/features/Settings/obsolete")); err != nil {
		t.Fatalf("remove obsolete settings section: %v", err)
	}
	makeFixtureDirs(t, root, "src/features/Settings/advanced")
	if err := os.RemoveAll(filepath.Join(root, "packages/builtin-tool-old")); err != nil {
		t.Fatalf("remove old tool: %v", err)
	}
	makeFixtureDirs(t, root, "packages/builtin-tool-beta")

	if err := parity.Regenerate(root, ledgerPath); err != nil {
		t.Fatalf("second Regenerate: %v", err)
	}
	second, err := parity.Load(ledgerPath)
	if err != nil {
		t.Fatalf("Load after second Regenerate: %v", err)
	}
	got := viewItems(t, second.Items)
	want := []itemView{
		{ID: "route:/chat", Kind: "route", Source: "src/spa/router/routes.tsx", Status: "verified", Evidence: `"test:TestChat"`},
		todo("route", "route:/extra", "src/spa/router/extra.tsx"),
		todo("settings-section", "settings-section:about", "src/features/Settings/about"),
		todo("settings-section", "settings-section:advanced", "src/features/Settings/advanced"),
		todo("ipc-endpoint", "ipc-endpoint:AuthCtr.login", "apps/desktop/src/main/controllers/AuthCtr.ts"),
		todo("builtin-tool", "builtin-tool:alpha", "packages/builtin-tool-alpha"),
		todo("builtin-tool", "builtin-tool:beta", "packages/builtin-tool-beta"),
	}
	requireItems(t, "regenerated", got, want)

	// A second pass over the unchanged tree must leave the bytes identical.
	before, err := os.ReadFile(ledgerPath)
	if err != nil {
		t.Fatalf("read ledger bytes: %v", err)
	}
	if err := parity.Regenerate(root, ledgerPath); err != nil {
		t.Fatalf("third Regenerate: %v", err)
	}
	after, err := os.ReadFile(ledgerPath)
	if err != nil {
		t.Fatalf("read ledger bytes after third Regenerate: %v", err)
	}
	if string(before) != string(after) {
		t.Fatalf("Regenerate on an unchanged tree changed the bytes:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if !strings.HasSuffix(string(after), "\n") {
		t.Fatalf("ledger.json does not end with a newline")
	}
}

func TestRegeneratePreservesStatusWhenTreeDoesNotChange(t *testing.T) {
	root := newFixture(t)
	writeFixtureFile(t, root, "src/spa/router/routes.tsx", "export const r = [{ path: '/chat' }];\n")
	ledgerPath := filepath.Join(t.TempDir(), "ledger.json")

	if err := parity.Regenerate(root, ledgerPath); err != nil {
		t.Fatalf("first Regenerate: %v", err)
	}
	ledger, err := parity.Load(ledgerPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	ledger.Items[0].Status = "verified"
	ledger.Items[0].Evidence = json.RawMessage(`"test:TestChat"`)
	if err := parity.Write(ledgerPath, ledger); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if err := parity.Regenerate(root, ledgerPath); err != nil {
		t.Fatalf("second Regenerate: %v", err)
	}
	again, err := parity.Load(ledgerPath)
	if err != nil {
		t.Fatalf("Load again: %v", err)
	}
	if len(again.Items) != 1 {
		t.Fatalf("got %d items, want 1", len(again.Items))
	}
	if again.Items[0].Status != "verified" || string(again.Items[0].Evidence) != `"test:TestChat"` {
		t.Fatalf("status/evidence was not preserved: %+v", again.Items[0])
	}
}

func TestDiffReportsMissingExtraKindAndSource(t *testing.T) {
	derived := parity.Ledger{Version: parity.LedgerVersion, Items: []parity.Item{
		fixtureItem("route:/chat", parity.KindRoute, "src/spa/router/a.tsx", "todo", `""`),
		fixtureItem("route:/settings", parity.KindRoute, "src/spa/router/a.tsx", "todo", `""`),
		fixtureItem("settings-section:about", parity.KindSettingsSection, "src/features/Settings/about", "todo", `""`),
	}}
	actual := parity.Ledger{Version: parity.LedgerVersion, Items: []parity.Item{
		// kind changed
		fixtureItem("route:/chat", parity.KindSettingsSection, "src/spa/router/a.tsx", "verified", `"x"`),
		// source changed
		fixtureItem("route:/settings", parity.KindRoute, "src/spa/router/old.tsx", "todo", `""`),
		// extra id not derived
		fixtureItem("route:/gone", parity.KindRoute, "src/spa/router/gone.tsx", "todo", `""`),
		// settings-section:about is missing
	}}

	got := parity.Diff(actual, derived)
	want := []parity.Mismatch{
		{ID: "route:/chat", Issue: "kind", Want: "route", Got: "settings-section"},
		{ID: "route:/gone", Issue: "extra", Got: "src/spa/router/gone.tsx"},
		{ID: "route:/settings", Issue: "source", Want: "src/spa/router/a.tsx", Got: "src/spa/router/old.tsx"},
		{ID: "settings-section:about", Issue: "missing", Want: "src/features/Settings/about"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Diff mismatch:\n got: %+v\nwant: %+v", got, want)
	}
	if len(parity.Diff(derived, derived)) != 0 {
		t.Fatalf("Diff of a ledger against itself must be empty")
	}
}
