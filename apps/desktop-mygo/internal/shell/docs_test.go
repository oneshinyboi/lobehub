package shell

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// docsTreeItem returns the Docs sidebar tree item named name: the tree item
// right of the shell's sidebar. The shell sidebar has a Home row of its own,
// so a lookup by name alone would find that one first.
func docsTreeItem(tt *ui.Tester, name string) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTreeItem && a.Name == name && a.UnclippedBounds.X >= SidebarWidth {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// docsRow returns the Docs sidebar row named name: the tree item right of
// the shell's sidebar.
func docsRow(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	if info, ok := docsTreeItem(tt, name); ok {
		return info
	}
	t.Fatalf("no Docs sidebar row %q; texts %q", name, tt.Texts())
	return ui.AccessInfo{}
}

// clickDocsRow clicks the Docs sidebar row named name: the row right of the
// shell's sidebar. A plain Click("Home") would click the shell sidebar's Home
// row instead.
func clickDocsRow(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	tt.ClickAt(docsRow(t, tt, name).Bounds.Center())
}

// docsSidebarNames returns the names of the Docs sidebar's tree items — its
// section menu and list rows, right of the shell's sidebar — in order.
func docsSidebarNames(tt *ui.Tester) []string {
	var out []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTreeItem && a.UnclippedBounds.X >= SidebarWidth {
			out = append(out, a.Name)
		}
	}
	return out
}

// docsCardNames returns the names of the Knowledge bases gallery's cards:
// the buttons in the content pane — right of the Docs sidebar, under the
// title bar — in order.
func docsCardNames(tt *ui.Tester) []string {
	var out []string
	for _, a := range tt.AccessAll() {
		b := a.UnclippedBounds
		if a.Role == ui.RoleButton && b.X >= 2*SidebarWidth && b.Y >= TitleBarHeight {
			out = append(out, a.Name)
		}
	}
	return out
}

// sessionRequests returns the API requests the stub received for path.
func sessionRequests(stub *sessiontest.Server, path string) []sessiontest.Request {
	var out []sessiontest.Request
	for _, r := range stub.Requests() {
		if r.Path == path {
			out = append(out, r)
		}
	}
	return out
}

// openDocsLibrary opens the Library section and waits for the Docs lists to
// load — the knowledge bases and the user's documents — returning the
// fixture.
func openDocsLibrary(t *testing.T, configure func(*sessiontest.Server)) *sessionFixture {
	t.Helper()
	f := newSessionFixture(t, configure)
	if err := f.tt.Click("Library"); err != nil {
		t.Fatalf("click Library: %v", err)
	}
	f.tt.Frame()
	return f
}

// TestShellDocsLibraryOpenDocsSurface checks that the Library row opens
// LobeHub's Docs surface: the two-pane Docs with the Library breadcrumb, the
// Home, Drive, Knowledge bases and Works sections and the Recent knowledge
// bases, My docs and All knowledge bases rows — Library landing on the
// Knowledge bases gallery — that the Docs home is the sidebar's Home
// section, and that the old placeholder texts are gone.
func TestShellDocsLibraryOpenDocsSurface(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetKnowledgeBases(sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver", Description: "Services running here"})
		s.SetDocuments(sessiontest.Document{Id: "doc-1", Title: "Story Game Field Guide"})
	})
	eventually(t, f.tt, "the Docs lists", func() bool {
		return f.tt.HasExactText("Homeserver") && f.tt.HasExactText("Story Game Field Guide")
	})

	// Library opens the Docs surface on the Knowledge bases gallery: the
	// Docs sidebar and the cards.
	assertDocsSurface(t, f.tt, "Library")
	if info := docsRow(t, f.tt, "Knowledge bases"); !info.Selected {
		t.Errorf("Knowledge bases section not highlighted on Library: %+v", info)
	}
	if got := docsCardNames(f.tt); !slices.Equal(got, []string{"Homeserver"}) {
		t.Errorf("Library cards %q, want [Homeserver]", got)
	}

	// The Docs home is still the Docs sidebar's Home section: the sidebar
	// stays and the content pane shows the Home heading with the gallery's
	// cards gone.
	clickDocsRow(t, f.tt, "Home")
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsHomeTitle {
		t.Errorf("Docs home: headings %q, want [Home]", hs)
	}
	if info := docsRow(t, f.tt, "Home"); !info.Selected {
		t.Errorf("Home section not highlighted: %+v", info)
	}
	if got := docsCardNames(f.tt); len(got) != 0 {
		t.Errorf("cards %q shown on the Docs home, want none", got)
	}
	// The lists stay under the menu on the Docs home.
	if _, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Homeserver"); !ok {
		t.Errorf("Recent knowledge bases list missing on the Docs home; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTreeItem, "All knowledge bases"); !ok {
		t.Errorf("All knowledge bases row missing on the Docs home; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTreeItem, "My docs"); ok {
		t.Errorf("My docs is a heading, not a row; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("My docs") || !f.tt.HasExactText("Recent knowledge bases") {
		t.Errorf("Docs sidebar list headings missing; texts %q", f.tt.Texts())
	}

	for _, unwanted := range []string{"Pages placeholder", "Library placeholder"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q still shown; texts %q", unwanted, f.tt.Texts())
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsSectionMenu checks the Docs category menu: Home, Drive,
// Knowledge bases and Works with LobeHub's icons, right of the shell's
// sidebar, the active section highlighted, each section switching the
// content pane to its heading.
func TestShellDocsSectionMenu(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	})
	if err := f.tt.Click("Library"); err != nil {
		t.Fatalf("click Library: %v", err)
	}
	f.tt.Frame()

	for _, name := range []string{"Home", "Drive", "Knowledge bases", "Works"} {
		info := docsRow(t, f.tt, name)
		if info.UnclippedBounds.X < SidebarWidth {
			t.Errorf("Docs section %q at x=%v is not right of the shell sidebar", name, info.UnclippedBounds.X)
		}
	}
	// The category menu leads the docs sidebar, in LobeHub's order.
	if got := docsSidebarNames(f.tt); len(got) < 4 || !slices.Equal(got[:4], []string{"Home", "Drive", "Knowledge bases", "Works"}) {
		t.Errorf("Docs sections %q, want [Home Drive Knowledge bases Works] first", got)
	}
	if info := docsRow(t, f.tt, "Knowledge bases"); !info.Selected {
		t.Errorf("Knowledge bases section not highlighted: %+v", info)
	}

	cases := []struct {
		click string
		title string
	}{
		{"Home", docsHomeTitle},
		{"Drive", docsDriveTitle},
		{"Works", docsWorksTitle},
		{"Knowledge bases", docsLibraryTitle},
	}
	for _, tc := range cases {
		clickDocsRow(t, f.tt, tc.click)
		f.tt.Frame()
		if hs := headings(f.tt); len(hs) != 1 || hs[0] != tc.title {
			t.Errorf("after %s: headings %q, want [%q]", tc.click, hs, tc.title)
		}
		if info := docsRow(t, f.tt, tc.click); !info.Selected {
			t.Errorf("after %s: section not highlighted: %+v", tc.click, info)
		}
		for _, other := range []string{"Home", "Drive", "Knowledge bases", "Works"} {
			if other == tc.click {
				continue
			}
			if info := docsRow(t, f.tt, other); info.Selected {
				t.Errorf("after %s: section %s still highlighted", tc.click, other)
			}
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsSidebarListsFromServer checks the sidebar's lists: Recent
// knowledge bases lists the server's knowledge bases from KnowledgeBasesList
// and My docs the user's documents from DocumentsList, each a row opening
// its place in Docs.
func TestShellDocsSidebarListsFromServer(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetKnowledgeBases(
			sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver", Description: "Services running here"},
			sessiontest.KnowledgeBase{Id: "kb-2", Name: "Field notes", Visibility: "private"},
		)
		s.SetDocuments(
			sessiontest.Document{Id: "doc-1", Title: "Story Game Field Guide"},
			sessiontest.Document{Id: "doc-2", Title: "Stage 1 lifecycle report"},
		)
	})
	eventually(t, f.tt, "the Docs lists", func() bool {
		return f.tt.HasExactText("Homeserver") && f.tt.HasExactText("Story Game Field Guide")
	})

	// The lists asked the server: KnowledgeBasesList and DocumentsList (the
	// caller's own pages, standalone pages, newest updated first).
	kbReqs := sessionRequests(f.stub, "/api/v1/knowledge-bases")
	if len(kbReqs) == 0 {
		t.Errorf("no /api/v1/knowledge-bases request; requests %+v", f.stub.Requests())
	}
	docReqs := sessionRequests(f.stub, "/api/v1/documents")
	if len(docReqs) == 0 {
		t.Fatalf("no /api/v1/documents request; requests %+v", f.stub.Requests())
	}
	for _, want := range []string{"creator=self", "standaloneOnly=true", "sourceTypes=api", "sortBy=updatedAt"} {
		if !strings.Contains(docReqs[0].Query, want) {
			t.Errorf("documents query %q missing %q", docReqs[0].Query, want)
		}
	}
	if docReqs[0].Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("documents request authorization %q, want the access token", docReqs[0].Authorization)
	}
	if kbReqs[0].Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("knowledge bases request authorization %q, want the access token", kbReqs[0].Authorization)
	}

	// The rows are in the Docs sidebar, right of the shell's sidebar, in
	// server order.
	want := []string{"Home", "Drive", "Knowledge bases", "Works",
		"Homeserver", "Field notes", "All knowledge bases", "Story Game Field Guide", "Stage 1 lifecycle report"}
	if got := docsSidebarNames(f.tt); !slices.Equal(got, want) {
		t.Errorf("Docs sidebar rows %q, want %q", got, want)
	}
	for _, name := range []string{"Homeserver", "Field notes", "Story Game Field Guide", "Stage 1 lifecycle report"} {
		if info := docsRow(t, f.tt, name); info.UnclippedBounds.X < SidebarWidth {
			t.Errorf("row %q at x=%v is not in the Docs sidebar", name, info.UnclippedBounds.X)
		}
	}
	if f.tt.HasExactText("Pages placeholder") || f.tt.HasExactText("Library placeholder") {
		t.Errorf("placeholders still shown; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsMyDocsEmptyAndSharedHiddenWithoutWorkspace checks a signed-in
// account with no workspace: no Shared docs section shows and no shared
// documents are asked for; an empty gallery shows its empty state.
func TestShellDocsMyDocsEmptyAndSharedHiddenWithoutWorkspace(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetDocuments()
	})
	eventually(t, f.tt, "the empty knowledge bases state", func() bool {
		return f.tt.HasExactText(docsLibraryEmptyTitle)
	})
	if !f.tt.HasExactText(docsLibraryEmptyDesc) {
		t.Errorf("empty gallery description missing; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Shared docs") {
		t.Errorf("Shared docs shown without a workspace; texts %q", f.tt.Texts())
	}
	for _, r := range sessionRequests(f.stub, "/api/v1/documents") {
		if strings.Contains(r.Query, "creator=others") {
			t.Errorf("shared documents requested without a workspace: %q", r.Query)
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsSharedDocsInWorkspace checks that a workspace adds the Shared
// docs section: the documents teammates shared, from DocumentsList with
// creator=others.
func TestShellDocsSharedDocsInWorkspace(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetDocuments(
			sessiontest.Document{Id: "doc-1", Title: "My guide"},
			sessiontest.Document{Id: "doc-2", Title: "Team handbook", Creator: "others"},
		)
	})
	eventually(t, f.tt, "the Shared docs list", func() bool {
		return f.tt.HasExactText("Shared docs") && f.tt.HasExactText("Team handbook")
	})
	if !f.tt.HasExactText("My docs") || !f.tt.HasExactText("My guide") {
		t.Errorf("My docs missing; texts %q", f.tt.Texts())
	}
	var sawShared bool
	for _, r := range sessionRequests(f.stub, "/api/v1/documents") {
		if strings.Contains(r.Query, "creator=others") {
			sawShared = true
		}
	}
	if !sawShared {
		t.Errorf("no DocumentsList request with creator=others; requests %+v", sessionRequests(f.stub, "/api/v1/documents"))
	}
	if info := docsRow(t, f.tt, "Team handbook"); info.UnclippedBounds.X < SidebarWidth {
		t.Errorf("shared doc row at x=%v is not in the Docs sidebar", info.UnclippedBounds.X)
	}
	// "Team handbook" is under Shared docs, not My docs: the list order has
	// My docs' rows before the Shared docs heading.
	names := docsSidebarNames(f.tt)
	myAt := slices.Index(names, "My guide")
	sharedAt := slices.Index(names, "Team handbook")
	if myAt < 0 || sharedAt < 0 || !(myAt < sharedAt) {
		t.Errorf("Docs sidebar rows %q, want My guide before Team handbook", names)
	}
	// Reload re-reads the shared list too: a newly shared page shows.
	f.stub.SetDocuments(
		sessiontest.Document{Id: "doc-1", Title: "My guide"},
		sessiontest.Document{Id: "doc-2", Title: "Team handbook", Creator: "others"},
		sessiontest.Document{Id: "doc-3", Title: "Release checklist", Creator: "others"},
	)
	clickChromeButton(t, f.tt, "Reload")
	eventually(t, f.tt, "the reloaded Shared docs", func() bool {
		return f.tt.HasExactText("Release checklist")
	})
	sharedReqs := 0
	for _, r := range sessionRequests(f.stub, "/api/v1/documents") {
		if strings.Contains(r.Query, "creator=others") {
			sharedReqs++
		}
	}
	if sharedReqs != 2 {
		t.Errorf("shared DocumentsList requests after Reload = %d, want 2", sharedReqs)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsSharedDocsEmptyInWorkspace checks the Shared docs empty note
// in a workspace that shares none.
func TestShellDocsSharedDocsEmptyInWorkspace(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	})
	eventually(t, f.tt, "the Shared docs empty note", func() bool {
		return f.tt.HasExactText("Shared docs") && f.tt.HasExactText(docsSharedEmpty)
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsKnowledgeBasesCards checks the Knowledge bases section: the
// server's knowledge bases as LobeHub's cover cards — name, description (or
// "No description") and the updated line — in server order.
func TestShellDocsKnowledgeBasesCards(t *testing.T) {
	threeDaysAgo := time.Now().Add(-3 * 24 * time.Hour).UTC().Format(time.RFC3339)
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetKnowledgeBases(
			sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver", Description: "Information about services running on veryshiny.net", UpdatedAt: threeDaysAgo},
			sessiontest.KnowledgeBase{Id: "kb-2", Name: "Private notes", Visibility: "private", UpdatedAt: threeDaysAgo},
		)
	})
	eventually(t, f.tt, "the knowledge base cards", func() bool {
		return slices.Equal(docsCardNames(f.tt), []string{"Homeserver", "Private notes"})
	})
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsLibraryTitle {
		t.Errorf("headings %q, want [Knowledge bases]", hs)
	}
	if !f.tt.HasExactText("Information about services running on veryshiny.net") {
		t.Errorf("card description missing; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText(docsLibraryNoDescription) {
		t.Errorf("empty description line missing; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Updated 3 days ago") {
		t.Errorf("updated line missing; texts %q", f.tt.Texts())
	}
	// The cards are the content pane's buttons, right of the Docs sidebar.
	for _, name := range []string{"Homeserver", "Private notes"} {
		card, ok := f.tt.AccessByRole(ui.RoleButton, name)
		if !ok {
			t.Errorf("card button %q missing; access %+v", name, f.tt.AccessAll())
			continue
		}
		if card.UnclippedBounds.X < SidebarWidth {
			t.Errorf("card %q at x=%v is not right of the Docs sidebar", name, card.UnclippedBounds.X)
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsOpenKnowledgeBase checks that selecting a knowledge base — in
// the sidebar's Recent knowledge bases list or as a card — switches the
// content pane to it, its name heading the page.
func TestShellDocsOpenKnowledgeBase(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetKnowledgeBases(sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver", Description: "Services"})
	})
	eventually(t, f.tt, "the knowledge base", func() bool {
		return f.tt.HasExactText("Homeserver") && len(docsCardNames(f.tt)) == 1
	})
	// The sidebar row opens it.
	if err := f.tt.Click("Homeserver"); err != nil {
		t.Fatalf("click the knowledge base: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Homeserver" {
		t.Errorf("headings %q, want [Homeserver]", hs)
	}
	if info := docsRow(t, f.tt, "Homeserver"); !info.Selected {
		t.Errorf("knowledge base row not highlighted while open: %+v", info)
	}
	if got := docsCardNames(f.tt); len(got) != 0 {
		t.Errorf("cards %q shown on a knowledge base view, want none", got)
	}
	// Back returns to the Knowledge bases gallery.
	clickChromeButton(t, f.tt, "Back")
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsLibraryTitle {
		t.Errorf("after Back: headings %q, want [Knowledge bases]", hs)
	}
	// Clicking the Library row again while a knowledge base is open lands
	// on the Knowledge bases gallery again.
	if err := f.tt.Click("Homeserver"); err != nil {
		t.Fatalf("click the knowledge base: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Homeserver" {
		t.Fatalf("headings %q, want [Homeserver]", hs)
	}
	if err := f.tt.Click("Library"); err != nil {
		t.Fatalf("click Library: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsLibraryTitle {
		t.Errorf("after clicking Library: headings %q, want [Knowledge bases]", hs)
	}
	if info := docsRow(t, f.tt, "Knowledge bases"); !info.Selected {
		t.Errorf("Knowledge bases not highlighted after clicking Library: %+v", info)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsOpenPageFromMyDocs checks that a document row of My docs
// opens the document's Docs page: its title heading the content pane (or
// "Untitled" for a document without one), the Docs sidebar staying, and the
// view history walking back through the visited places.
func TestShellDocsOpenPageFromMyDocs(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetDocuments(
			sessiontest.Document{Id: "doc-1", Title: "Story Game Field Guide"},
			sessiontest.Document{Id: "doc-2", Title: ""},
		)
	})
	eventually(t, f.tt, "My docs rows", func() bool {
		return f.tt.HasExactText("Story Game Field Guide") && f.tt.HasExactText(docsUntitledPage)
	})

	if err := f.tt.Click("Story Game Field Guide"); err != nil {
		t.Fatalf("click the document: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Story Game Field Guide" {
		t.Errorf("headings %q, want [Story Game Field Guide]", hs)
	}
	if info := docsRow(t, f.tt, "Story Game Field Guide"); !info.Selected {
		t.Errorf("document row not highlighted while open: %+v", info)
	}
	// The document opened its Docs path (/resource/page/:id) in the view.
	if v := f.sh.currentViewPeek(); v.section != "library" || v.docs != docsSectionPage || docsPagePath(v.docsItem) != "/resource/page/doc-1" {
		t.Errorf("view = %+v, want the Docs page /resource/page/doc-1", v)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTree, "Library"); !ok {
		t.Errorf("the Docs sidebar left when a document opened; access %+v", f.tt.AccessAll())
	}

	// Once on a document, the menu has no section highlighted: the page is
	// not one of the category sections.
	for _, section := range []string{"Home", "Drive", "Knowledge bases", "Works"} {
		if info := docsRow(t, f.tt, section); info.Selected {
			t.Errorf("section %s highlighted while a document is open", section)
		}
	}

	// Back returns to the Knowledge bases gallery; Forward returns to the
	// document.
	clickChromeButton(t, f.tt, "Back")
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsLibraryTitle {
		t.Errorf("after Back: headings %q, want [Knowledge bases]", hs)
	}
	clickChromeButton(t, f.tt, "Forward")
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Story Game Field Guide" {
		t.Errorf("after Forward: headings %q, want [Story Game Field Guide]", hs)
	}

	// A document without a title opens as "Untitled".
	if err := f.tt.Click("Untitled"); err != nil {
		t.Fatalf("click the untitled document: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsUntitledPage {
		t.Errorf("headings %q, want [Untitled]", hs)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsSectionHistory checks the view history across the Docs
// sections: switching sections and opened items records views, and Back and
// Forward walk them; choosing the Library row while the Docs surface is on
// the Docs home returns to the Knowledge bases gallery.
func TestShellDocsSectionHistory(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetKnowledgeBases(sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver"})
	})
	eventually(t, f.tt, "the Docs lists", func() bool { return f.tt.HasExactText("Homeserver") })

	clickDocsRow(t, f.tt, "Home")
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsHomeTitle {
		t.Fatalf("headings %q, want [Home]", hs)
	}
	if err := f.tt.Click("Works"); err != nil {
		t.Fatalf("click Works: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsWorksTitle {
		t.Fatalf("headings %q, want [Works]", hs)
	}
	clickChromeButton(t, f.tt, "Back")
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsHomeTitle {
		t.Errorf("after Back: headings %q, want [Home]", hs)
	}
	if info := docsRow(t, f.tt, "Home"); !info.Selected {
		t.Errorf("Home not highlighted after Back: %+v", info)
	}
	clickChromeButton(t, f.tt, "Back")
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsLibraryTitle {
		t.Errorf("after Back: headings %q, want [Knowledge bases]", hs)
	}
	clickChromeButton(t, f.tt, "Forward")
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsHomeTitle {
		t.Errorf("after Forward: headings %q, want [Home]", hs)
	}

	// Choosing the shell sidebar's Library row while the Docs surface is on
	// the Docs home lands on the Knowledge bases gallery; Back returns to
	// the Docs home.
	if err := f.tt.Click("Library"); err != nil {
		t.Fatalf("click Library: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsLibraryTitle {
		t.Fatalf("Library: headings %q, want [Knowledge bases]", hs)
	}
	clickChromeButton(t, f.tt, "Back")
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsHomeTitle {
		t.Errorf("after Back: headings %q, want [Home]", hs)
	}
	if sel := selectedItems(f.tt); !slices.Equal(sel, []string{"Library", "Home"}) {
		t.Errorf("selected items %q, want [Library Home]", sel)
	}

	// A Docs place other than the landing survives Back and Forward across
	// another section: Library > Works > Home > Back returns to Works.
	if err := f.tt.Click("Library"); err != nil {
		t.Fatalf("click Library: %v", err)
	}
	f.tt.Frame()
	if err := f.tt.Click("Works"); err != nil {
		t.Fatalf("click Works: %v", err)
	}
	f.tt.Frame()
	clickShellRow(t, f.tt, "Home")
	f.tt.Frame()
	assertSection(t, f.tt, "Home")
	clickChromeButton(t, f.tt, "Back")
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsWorksTitle {
		t.Errorf("after Back: headings %q, want [Works]", hs)
	}
	if sel := selectedItems(f.tt); !slices.Equal(sel, []string{"Library", "Works"}) {
		t.Errorf("selected items %q, want [Library Works]", sel)
	}
	clickChromeButton(t, f.tt, "Forward")
	assertSection(t, f.tt, "Home")
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsAllLibrariesLink checks the sidebar's "All knowledge bases"
// row: from the Docs home it switches to the Knowledge bases gallery.
func TestShellDocsAllLibrariesLink(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetKnowledgeBases(sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver"})
	})
	eventually(t, f.tt, "the Docs lists", func() bool { return f.tt.HasExactText("Homeserver") })
	clickDocsRow(t, f.tt, "Home")
	f.tt.Frame()
	if err := f.tt.Click("All knowledge bases"); err != nil {
		t.Fatalf("click All knowledge bases: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != docsLibraryTitle {
		t.Errorf("headings %q, want [Knowledge bases]", hs)
	}
	if info := docsRow(t, f.tt, "Knowledge bases"); !info.Selected {
		t.Errorf("Knowledge bases not highlighted after All knowledge bases: %+v", info)
	}
	if got := docsCardNames(f.tt); !slices.Equal(got, []string{"Homeserver"}) {
		t.Errorf("cards %q, want [Homeserver]", got)
	}
}

// TestShellDocsReload checks that Reload in the Docs surface re-reads the
// knowledge bases and documents from the server.
func TestShellDocsReload(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetKnowledgeBases(sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver"})
		s.SetDocuments(sessiontest.Document{Id: "doc-1", Title: "Story Game Field Guide"})
	})
	eventually(t, f.tt, "the Docs lists", func() bool {
		return f.tt.HasExactText("Homeserver") && f.tt.HasExactText("Story Game Field Guide")
	})
	if got := requestCount(f.stub, "/api/v1/knowledge-bases"); got != 1 {
		t.Errorf("/api/v1/knowledge-bases requests = %d, want 1", got)
	}
	if got := requestCount(f.stub, "/api/v1/documents"); got != 1 {
		t.Errorf("/api/v1/documents requests = %d, want 1 (My docs only)", got)
	}

	f.stub.SetKnowledgeBases(
		sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver"},
		sessiontest.KnowledgeBase{Id: "kb-2", Name: "Field notes"},
	)
	clickChromeButton(t, f.tt, "Reload")
	eventually(t, f.tt, "the reloaded knowledge bases", func() bool {
		return f.tt.HasExactText("Field notes") &&
			slices.Equal(docsCardNames(f.tt), []string{"Homeserver", "Field notes"})
	})
	if got := requestCount(f.stub, "/api/v1/knowledge-bases"); got != 2 {
		t.Errorf("/api/v1/knowledge-bases requests after Reload = %d, want 2", got)
	}
	if got := requestCount(f.stub, "/api/v1/documents"); got != 2 {
		t.Errorf("/api/v1/documents requests after Reload = %d, want 2", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsLoadErrorRetry checks the failed Docs load: the error with the
// server's message and Retry, which reads the lists again once the server
// recovers.
func TestShellDocsLoadErrorRetry(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetKnowledgeBases(sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver"})
		s.FailKnowledgeBases(500, "the library store is down")
	})
	eventually(t, f.tt, "the Docs load error", func() bool {
		return f.tt.HasText("Could not load knowledge bases")
	})
	for _, want := range []string{"Could not load knowledge bases", "HTTP 500", "the library store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error missing %q; texts %q", want, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("Retry"); !ok {
		t.Fatalf("Retry button missing on the error state; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText(docsLibraryEmptyTitle) {
		t.Errorf("empty state shown while loading failed; texts %q", f.tt.Texts())
	}

	f.stub.FailKnowledgeBases(0, "")
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the knowledge bases after Retry", func() bool {
		return f.tt.HasExactText("Homeserver") && slices.Equal(docsCardNames(f.tt), []string{"Homeserver"})
	})
	if f.tt.HasText("Could not load knowledge bases") {
		t.Errorf("error still shown after Retry; texts %q", f.tt.Texts())
	}
}

// TestShellDocsLoading checks the Docs surface while the lists load: no
// empty state and no cards yet, then the lists show.
func TestShellDocsLoading(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetKnowledgeBases(sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver"})
		s.HoldDocs()
	})
	if err := f.tt.Click("Library"); err != nil {
		t.Fatalf("click Library: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the Docs requests", func() bool {
		return requestCount(f.stub, "/api/v1/knowledge-bases") == 1
	})
	if f.tt.HasExactText(docsLibraryEmptyTitle) {
		t.Errorf("empty state shown while loading; texts %q", f.tt.Texts())
	}
	if got := docsCardNames(f.tt); len(got) != 0 {
		t.Errorf("cards %q shown while loading, want none", got)
	}
	// The Docs sidebar and its section menu show while the lists load.
	assertDocsSurface(t, f.tt, "Library")

	f.stub.ReleaseDocs()
	eventually(t, f.tt, "the knowledge bases", func() bool {
		return slices.Equal(docsCardNames(f.tt), []string{"Homeserver"})
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDocsSignOutClearsLists checks that signing out drops the loaded
// Docs lists: back on the Docs surface, the rows are gone.
func TestShellDocsSignOutClearsLists(t *testing.T) {
	f := openDocsLibrary(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetKnowledgeBases(sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver"})
		s.SetDocuments(sessiontest.Document{Id: "doc-1", Title: "Story Game Field Guide"})
	})
	eventually(t, f.tt, "the Docs lists", func() bool {
		return f.tt.HasExactText("Homeserver") && f.tt.HasExactText("Story Game Field Guide")
	})
	f.sh.signOut()
	f.tt.Frame()
	for _, gone := range []string{"Homeserver", "Story Game Field Guide"} {
		if f.tt.HasExactText(gone) {
			t.Errorf("%q still listed after sign-out; texts %q", gone, f.tt.Texts())
		}
	}
	assertDocsSurface(t, f.tt, "Library")
}

// TestDocsRelativeTime checks the card's updated line against dayjs's
// fromNow() bands.
func TestDocsRelativeTime(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		at   time.Time
		want string
	}{
		{now.Add(-10 * time.Second), "a few seconds ago"},
		{now.Add(-60 * time.Second), "a minute ago"},
		{now.Add(-5 * time.Minute), "5 minutes ago"},
		{now.Add(-50 * time.Minute), "an hour ago"},
		{now.Add(-3 * time.Hour), "3 hours ago"},
		{now.Add(-30 * time.Hour), "a day ago"},
		{now.Add(-5 * 24 * time.Hour), "5 days ago"},
		{now.Add(-30 * 24 * time.Hour), "a month ago"},
		{now.Add(-90 * 24 * time.Hour), "3 months ago"},
		{now.Add(-400 * 24 * time.Hour), "a year ago"},
		{now.Add(-800 * 24 * time.Hour), "2 years ago"},
		{now.Add(5 * time.Minute), "in 5 minutes"},
	}
	for _, tc := range cases {
		if got := relativeTimeDefault(tc.at, now); got != tc.want {
			t.Errorf("relativeTimeDefault(%v) = %q, want %q", tc.at, got, tc.want)
		}
	}
	if got := docsUpdatedText(now.Add(-30*24*time.Hour), now); got != "Updated a month ago" {
		t.Errorf("docsUpdatedText = %q, want \"Updated a month ago\"", got)
	}
}
