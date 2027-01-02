package shell

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// recentsRow returns the sidebar's recent row button named title.
func recentsRowButton(t *testing.T, tt *ui.Tester, title string) ui.AccessInfo {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == title && a.Bounds.X < SidebarWidth && a.Bounds.W > 0 {
			return a
		}
	}
	t.Fatalf("no sidebar recent row %q; texts %q", title, tt.Texts())
	return ui.AccessInfo{}
}

// recentsHasRow reports whether the sidebar shows a recent row named title.
func recentsHasRow(tt *ui.Tester, title string) bool {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == title && a.Bounds.X < SidebarWidth && a.Bounds.W > 0 {
			return true
		}
	}
	return false
}

// recentsRowAction returns the ⋯ menu button of the sidebar recent row.
func recentsRowActionButton(t *testing.T, tt *ui.Tester, row ui.AccessInfo) ui.AccessInfo {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleMenuButton && a.Name == "More" && a.Bounds.X < SidebarWidth && inRow(row.Bounds, a.Bounds) {
			return a
		}
	}
	t.Fatalf("no action button in the recent row %q; access %+v", row.Name, tt.AccessAll())
	return ui.AccessInfo{}
}

// recentsHeaderAction returns the Recents section header's ⋯ menu button.
func recentsHeaderActionButton(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	heading := sidebarRecentsHeading(t, tt)
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleMenuButton && a.Name == "More" && a.Bounds.X < SidebarWidth {
			c := a.Bounds.Center()
			if c.Y >= heading.Y && c.Y <= heading.Y+heading.H {
				return a
			}
		}
	}
	t.Fatalf("no Recents section menu button; access %+v", tt.AccessAll())
	return ui.AccessInfo{}
}

// openRecentsRowMenu opens a sidebar recent row's ⋯ menu after hovering the
// row (as a pointer does) and returns its labels.
func openRecentsRowMenu(t *testing.T, f *sessionFixture, title string) []string {
	t.Helper()
	if err := f.tt.Hover(title); err != nil {
		t.Fatalf("hover %q: %v", title, err)
	}
	row := recentsRowButton(t, f.tt, title)
	action := recentsRowActionButton(t, f.tt, row)
	f.tt.ClickAt(action.Bounds.Center())
	labels := f.tt.Menu()
	if labels == nil {
		t.Fatalf("no row menu for %q; texts %q", title, f.tt.Texts())
	}
	return labels
}

// chooseRecentsRowMenu opens a sidebar recent row's menu and chooses item.
func chooseRecentsRowMenu(t *testing.T, f *sessionFixture, title, item string) {
	t.Helper()
	openRecentsRowMenu(t, f, title)
	if err := f.tt.ChooseMenuItem(item); err != nil {
		t.Fatalf("choose %q on %q: %v", item, title, err)
	}
	f.tt.Frame()
}

// recentsDrawer returns the All recents drawer's dialog element.
func recentsDrawer(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	d, ok := tt.AccessByRole(ui.RoleDialog, "Recents")
	if !ok || d.Bounds.W == 0 {
		t.Fatalf("no Recents drawer; access %+v", tt.AccessAll())
	}
	return d
}

// recentsDrawerRow returns the drawer's recent row button named title.
func recentsDrawerRow(t *testing.T, tt *ui.Tester, title string) ui.AccessInfo {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == title && a.Bounds.X >= SidebarWidth && a.Bounds.W > 0 {
			return a
		}
	}
	t.Fatalf("no drawer recent row %q; texts %q", title, tt.Texts())
	return ui.AccessInfo{}
}

// recentsTopics returns n topics Chat 01 … Chat NN of agent agt-a.
func recentsTopics(n int) []sessiontest.RecentItem {
	items := make([]sessiontest.RecentItem, 0, n)
	for i := 1; i <= n; i++ {
		title := "Chat " + twoDigits(i)
		items = append(items, sessiontest.RecentItem{
			Id:      "tpc-" + twoDigits(i),
			Type:    "topic",
			Title:   title,
			AgentId: "agt-a",
		})
	}
	return items
}

// twoDigits formats 1..99 as two digits.
func twoDigits(n int) string {
	if n < 10 {
		return "0" + string(rune('0'+n))
	}
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// TestShellSidebarRecentsShowsChatsAndPages checks the sidebar's Recents group
// lists the account's recent chats and pages from recent.getAll (limit
// pageSize+1, types "sidebar") in server order, and opens a chat's
// conversation and a page's Docs page from its row.
func TestShellSidebarRecentsShowsChatsAndPages(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		title := "Researcher"
		s.RequireRecentsToken(sessiontest.AccessToken)
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(sessiontest.Agent{Id: "agt-a", Title: &title})
		s.SetTopics("agt-a", sessiontest.Topic{Id: "tpc-1", Title: strptr("Quarterly planning")})
		s.SetMessages("tpc-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Hello")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Hi there")},
		)
		s.SetDocuments(sessiontest.Document{Id: "doc-1", Title: "Design notes"})
		s.SetRecents(
			sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "Quarterly planning", AgentId: "agt-a"},
			sessiontest.RecentItem{Id: "doc-1", Type: "document", Title: "Design notes"},
			sessiontest.RecentItem{Id: "tpc-2", Type: "topic", Title: "Budget review", AgentId: "agt-b"},
		)
	})
	eventually(t, f.tt, "the recents rows", func() bool {
		return recentsHasRow(f.tt, "Quarterly planning") && recentsHasRow(f.tt, "Design notes") &&
			recentsHasRow(f.tt, "Budget review")
	})
	f.tt.Frame()

	in, calls := f.stub.LastRecentGetAll()
	if calls != 1 {
		t.Errorf("recent.getAll calls = %d, want 1", calls)
	}
	if in.Limit != recentSidebarLimit() {
		t.Errorf("recent.getAll limit = %d, want %d (pageSize+1)", in.Limit, recentSidebarLimit())
	}
	if types := strings.TrimSpace(string(in.Types)); types != `"sidebar"` {
		t.Errorf("recent.getAll types = %s, want \"sidebar\"", types)
	}
	// Every lambda tRPC call carries the access token in Oidc-Auth, the
	// header the server's lambda context reads the OIDC token from.
	for _, req := range f.stub.TRPCRequests() {
		if req.OidcAuth != sessiontest.AccessToken {
			t.Errorf("%s Oidc-Auth = %q, want %s", req.Procedure, req.OidcAuth, sessiontest.AccessToken)
		}
	}

	// The rows sit below the Recents heading in server order, each 36 DIP
	// high, with the leading icon box left of the title.
	heading := sidebarRecentsHeading(t, f.tt)
	first := recentsRowButton(t, f.tt, "Quarterly planning")
	second := recentsRowButton(t, f.tt, "Design notes")
	third := recentsRowButton(t, f.tt, "Budget review")
	if first.Bounds.Y <= heading.Y || second.Bounds.Y <= first.Bounds.Y || third.Bounds.Y <= second.Bounds.Y {
		t.Errorf("rows not in server order below the heading: heading %.1f, first %.1f, second %.1f, third %.1f",
			heading.Y, first.Bounds.Y, second.Bounds.Y, third.Bounds.Y)
	}
	for _, row := range []ui.AccessInfo{first, second, third} {
		if row.Bounds.H < 35 || row.Bounds.H > 37 {
			t.Errorf("row %q height = %.1f, want 36 DIP", row.Name, row.Bounds.H)
		}
	}
	// Hovering a topic row's icon shows its agent's title as a tooltip.
	f.tt.MoveTo(ui.Point{X: first.Bounds.X + 14, Y: first.Bounds.Y + 18})
	f.tt.Advance(1100 * time.Millisecond)
	if _, ok := f.tt.AccessByRole(ui.RoleTooltip, "Researcher"); !ok {
		t.Errorf("no topic icon tooltip naming the agent Researcher; access %+v", f.tt.AccessAll())
	}
	f.tt.MoveTo(ui.Point{X: 1, Y: 1})
	f.tt.Frame()

	// Clicking a chat row opens its conversation in the Agents section.
	f.tt.ClickAt(first.Bounds.Center())
	eventually(t, f.tt, "the chat opened from its recent row", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Quarterly planning" && f.tt.HasText("Hi there")
	})
	// The chat's sidebar is the agent's own sidebar; Back returns to Home,
	// where the global sidebar (and its Recents) is back.
	assertAgentSidebar(t, f.tt)
	loadedTopic := ""
	for _, req := range f.stub.TRPCRequests() {
		if req.Procedure == "message.getMessages" {
			var input map[string]any
			_ = json.Unmarshal(req.Input, &input)
			loadedTopic, _ = input["topicId"].(string)
		}
	}
	if loadedTopic != "tpc-1" {
		t.Errorf("message.getMessages topicId = %q, want tpc-1", loadedTopic)
	}
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the Recents group back on Home", func() bool { return sidebarShowsRecents(f.tt) })
	second = recentsRowButton(t, f.tt, "Design notes")

	// Clicking a page row opens its Docs page in the Library section.
	f.tt.ClickAt(second.Bounds.Center())
	eventually(t, f.tt, "the page opened from its recent row", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Design notes"
	})
	if got := selectedItems(f.tt); len(got) == 0 || got[0] != "Library" {
		t.Errorf("selected section after a recent page row = %q, want the Library section selected", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// recentSidebarLimit is the sidebar's default request limit: the page size
// plus the one extra row that tells it to show More.
func recentSidebarLimit() int { return 11 }

// TestShellSidebarRecentsLoadingSkeleton checks the section's loading state:
// while the first list is in flight the heading shows over a busy three-row
// skeleton, and an empty list hides the whole section.
func TestShellSidebarRecentsLoadingSkeleton(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""))
		s.HoldRecents()
	})
	eventually(t, f.tt, "the recents heading while loading", func() bool {
		return sidebarShowsRecents(f.tt)
	})
	f.tt.Frame()
	var busy ui.AccessInfo
	found := false
	for _, a := range f.tt.AccessAll() {
		if a.Busy && a.Bounds.X < SidebarWidth && a.Bounds.W > 0 {
			busy, found = a, true
		}
	}
	if !found {
		t.Fatalf("no busy recents skeleton in the sidebar; access %+v", f.tt.AccessAll())
	}
	if busy.Bounds.H < 90 || busy.Bounds.H > 150 {
		t.Errorf("loading skeleton height = %.1f, want three 36 DIP rows", busy.Bounds.H)
	}
	if sidebarHasText(f.tt, "Failed to load") {
		t.Errorf("error shown while loading; texts %q", f.tt.Texts())
	}

	// The server answers an empty list: the section hides.
	f.stub.ReleaseRecents()
	eventually(t, f.tt, "the empty recents hidden", func() bool {
		return !sidebarShowsRecents(f.tt)
	})
	if busy := func() bool {
		for _, a := range f.tt.AccessAll() {
			if a.Busy && a.Bounds.X < SidebarWidth {
				return true
			}
		}
		return false
	}(); busy {
		t.Errorf("skeleton still shown after the empty answer")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarRecentsErrorRetry checks the failed first load: the warning
// row with "Failed to load" and Retry, and Retry reloads the list.
func TestShellSidebarRecentsErrorRetry(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""))
		s.SetRecents(sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "Recovered chat", AgentId: "agt-a"})
		s.FailRecents(500, "recents broke")
	})
	eventually(t, f.tt, "the recents error row", func() bool {
		return sidebarHasText(f.tt, "Failed to load")
	})
	retries := findSidebarButtons(f.tt, "Retry")
	if len(retries) != 1 {
		t.Fatalf("sidebar Retry buttons = %d, want 1; texts %q", len(retries), f.tt.Texts())
	}
	if recentsHasRow(f.tt, "Recovered chat") {
		t.Errorf("row shown while the load failed")
	}

	f.stub.FailRecents(0, "")
	f.tt.ClickAt(retries[0].Bounds.Center())
	eventually(t, f.tt, "the list after Retry", func() bool {
		return recentsHasRow(f.tt, "Recovered chat") && !sidebarHasText(f.tt, "Failed to load")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarRecentsMoreDrawerAndSearch checks the More row after the
// first page size rows and the All Recents drawer: its position and size, its
// 50-row load, the search filter with its empty state, closing (button,
// Escape, outside press) and navigating from a drawer row.
func TestShellSidebarRecentsMoreDrawerAndSearch(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""))
		items := append([]sessiontest.RecentItem(nil), recentsTopics(9)...)
		items = append(items,
			sessiontest.RecentItem{Id: "doc-1", Type: "document", Title: "Design notes"},
			sessiontest.RecentItem{Id: "doc-2", Type: "document", Title: "Budget memo"},
			sessiontest.RecentItem{Id: "tpc-12", Type: "topic", Title: "Chat 12", AgentId: "agt-a"},
		)
		s.SetRecents(items...)
	})
	eventually(t, f.tt, "the first page of recents", func() bool {
		return recentsHasRow(f.tt, "Chat 09") && recentsHasRow(f.tt, "Design notes")
	})
	f.tt.Frame()

	// The 11th and 12th rows are past the page size: not in the sidebar,
	// which lists 10 rows then the More row.
	for _, hidden := range []string{"Budget memo", "Chat 12"} {
		if recentsHasRow(f.tt, hidden) {
			t.Errorf("row %q shown past the 10-row page", hidden)
		}
	}
	moreButtons := buttonsNamed(f.tt, "More")
	if len(moreButtons) != 1 {
		t.Fatalf("More row buttons = %d, want 1; texts %q", len(moreButtons), f.tt.Texts())
	}
	sidebarRows := 0
	for _, a := range f.tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Bounds.X < SidebarWidth && strings.HasPrefix(a.Name, "Chat 0") {
			sidebarRows++
		}
	}
	if sidebarRows != 9 {
		t.Errorf("sidebar chat rows = %d, want 9 (plus the Design notes row = 10)", sidebarRows)
	}

	f.tt.ClickAt(moreButtons[0].Bounds.Center())
	eventually(t, f.tt, "the All Recents drawer", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Recents")
		return ok
	})
	drawer := recentsDrawer(t, f.tt)
	if drawer.Bounds.X != SidebarWidth || drawer.Bounds.Y != TitleBarHeight || drawer.Bounds.W != 280 {
		t.Errorf("drawer bounds = %+v, want x=%d y=%d w=280", drawer.Bounds, SidebarWidth, TitleBarHeight)
	}
	if drawer.Bounds.H < 700 {
		t.Errorf("drawer height = %.1f, want the window's height below the title bar", drawer.Bounds.H)
	}
	in, _ := f.stub.LastRecentGetAll()
	if in.Limit != 50 {
		t.Errorf("drawer recent.getAll limit = %d, want 50", in.Limit)
	}
	// The drawer lists all 12 rows, including the ones past the sidebar's
	// page size.
	eventually(t, f.tt, "the drawer's rows", func() bool {
		for _, a := range f.tt.AccessAll() {
			if a.Role == ui.RoleButton && a.Name == "Chat 12" && a.Bounds.X >= SidebarWidth {
				return true
			}
		}
		return false
	})
	if got := strings.TrimSpace(func() string {
		for _, a := range f.tt.AccessAll() {
			if a.Role == ui.RoleTextField && strings.HasPrefix(a.Name, "Search recent") {
				return a.Name
			}
		}
		return ""
	}()); got == "" {
		t.Errorf("no Search recent field in the drawer; texts %q", f.tt.Texts())
	}

	// Search filters the drawer rows by title, case-insensitively; the
	// sidebar list stays as it was.
	if err := f.tt.Click("Search recent..."); err != nil {
		t.Fatalf("focus drawer search: %v", err)
	}
	f.tt.Type("design")
	eventually(t, f.tt, "the filtered drawer", func() bool {
		return func() bool {
			for _, a := range f.tt.AccessAll() {
				if a.Role == ui.RoleButton && a.Name == "Design notes" && a.Bounds.X >= SidebarWidth {
					return true
				}
			}
			return false
		}() && !func() bool {
			for _, a := range f.tt.AccessAll() {
				if a.Role == ui.RoleButton && a.Name == "Chat 01" && a.Bounds.X >= SidebarWidth {
					return true
				}
			}
			return false
		}()
	})
	if !recentsHasRow(f.tt, "Chat 01") {
		t.Errorf("sidebar row Chat 01 disappeared while searching the drawer")
	}

	// A query matching nothing shows the empty state.
	replaceFieldText(f.tt, "zzz-no-match")
	eventually(t, f.tt, "the empty search state", func() bool {
		for _, a := range f.tt.AccessAll() {
			if a.Role == ui.RoleText && a.Name == "No search results found" && a.Bounds.X >= SidebarWidth {
				return true
			}
		}
		return false
	})
	// Clearing the search brings every row back.
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Key(0, ui.KeyBackspace)
	eventually(t, f.tt, "the drawer rows after clearing the search", func() bool {
		return func() bool {
			for _, a := range f.tt.AccessAll() {
				if a.Role == ui.RoleButton && a.Name == "Chat 12" && a.Bounds.X >= SidebarWidth {
					return true
				}
			}
			return false
		}()
	})

	// The close button closes the drawer.
	if err := f.tt.Click("Close"); err != nil {
		t.Fatalf("click drawer Close: %v", err)
	}
	eventually(t, f.tt, "the drawer closed", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Recents")
		return !ok
	})

	// Escape closes it too.
	f.tt.ClickAt(moreButtons[0].Bounds.Center())
	eventually(t, f.tt, "the drawer reopened", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Recents")
		return ok
	})
	f.tt.Key(0, ui.KeyEscape)
	eventually(t, f.tt, "the drawer closed by Escape", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Recents")
		return !ok
	})

	// An outside press closes it.
	f.tt.ClickAt(moreButtons[0].Bounds.Center())
	eventually(t, f.tt, "the drawer reopened again", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Recents")
		return ok
	})
	f.tt.ClickAt(ui.Point{X: 900, Y: 300})
	eventually(t, f.tt, "the drawer closed by an outside press", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Recents")
		return !ok
	})

	// Clicking a drawer row opens its conversation and closes the drawer.
	f.tt.ClickAt(moreButtons[0].Bounds.Center())
	eventually(t, f.tt, "the drawer for navigation", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Recents")
		return ok
	})
	row := recentsDrawerRow(t, f.tt, "Chat 12")
	f.tt.ClickAt(row.Bounds.Center())
	eventually(t, f.tt, "Chat 12 opened from the drawer", func() bool {
		hs := headings(f.tt)
		_, drawerOpen := f.tt.AccessByRole(ui.RoleDialog, "Recents")
		return len(hs) == 1 && hs[0] == "Chat 12" && !drawerOpen
	})
	assertAgentSidebar(t, f.tt)
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarRecentsRowMenuRename checks the row's ⋯ menu (revealed on
// hover) and right-click menu offer Rename and Delete, and the Rename
// dialog saves a topic's or page's new title through the owning mutation,
// keeps the dialog open with the error on failure, and closes without a
// write when unchanged or cancelled.
func TestShellSidebarRecentsRowMenuRename(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		title := "Researcher"
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(sessiontest.Agent{Id: "agt-a", Title: &title})
		s.SetTopics("agt-a", sessiontest.Topic{Id: "tpc-1", Title: strptr("Planning chat")})
		s.SetRecents(
			sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "Planning chat", AgentId: "agt-a"},
			sessiontest.RecentItem{Id: "doc-1", Type: "document", Title: "Design notes"},
		)
	})
	eventually(t, f.tt, "the recents rows", func() bool {
		return recentsHasRow(f.tt, "Planning chat") && recentsHasRow(f.tt, "Design notes")
	})
	f.tt.Frame()

	// The row's action button shows on hover; its menu is Rename then Delete.
	if got := f.sh.recentsHoverRow.Peek(); got != "" {
		t.Errorf("hovered row before pointing = %q, want none", got)
	}
	if labels := openRecentsRowMenu(t, f, "Planning chat"); len(labels) != 2 || labels[0] != "Rename" || labels[1] != "Delete" {
		t.Errorf("row menu = %q, want [Rename Delete]", labels)
	}
	if got := f.sh.recentsHoverRow.Peek(); got != "sidebar-recent-topic:tpc-1" {
		t.Errorf("hovered row after pointing = %q, want the topic row", got)
	}
	if err := f.tt.ChooseMenuItem("Rename"); err != nil {
		t.Fatalf("choose Rename: %v", err)
	}
	f.tt.Frame()

	// The Rename dialog: the current title prefilled, focused, Cancel and Save.
	eventually(t, f.tt, "the Rename dialog", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Rename")
		return ok
	})
	if !f.tt.HasExactText("Rename") {
		t.Errorf("Rename title missing; texts %q", f.tt.Texts())
	}
	field, ok := f.tt.AccessByRole(ui.RoleTextField, "Title")
	if !ok || field.Value != "Planning chat" {
		t.Fatalf("rename field = %+v (present %v), want the current title", field, ok)
	}
	if !f.tt.Focused("Title") {
		t.Errorf("rename field is not focused when the dialog opens")
	}
	for _, name := range []string{"Cancel", "Save"} {
		if _, ok := f.tt.AccessByRole(ui.RoleButton, name); !ok {
			t.Errorf("Rename dialog has no %q button; texts %q", name, f.tt.Texts())
		}
	}

	// Enter saves: topic.updateTopic {id, value: {title}}; the dialog closes
	// and the row shows the new title.
	replaceFieldText(f.tt, "New title")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the renamed topic row", func() bool {
		_, dialogOpen := f.tt.AccessByRole(ui.RoleDialog, "Rename")
		return !dialogOpen && recentsHasRow(f.tt, "New title") && !recentsHasRow(f.tt, "Planning chat")
	})
	var updateReq struct {
		Id    string `json:"id"`
		Value struct {
			Title string `json:"title"`
		} `json:"value"`
	}
	foundUpdate := false
	for _, req := range f.stub.TRPCRequests() {
		if req.Procedure == "topic.updateTopic" {
			_ = json.Unmarshal(req.Input, &updateReq)
			foundUpdate = true
		}
	}
	if !foundUpdate || updateReq.Id != "tpc-1" || updateReq.Value.Title != "New title" {
		t.Errorf("topic.updateTopic input = %+v (found %v), want id tpc-1 title New title", updateReq, foundUpdate)
	}
	if got := f.stub.RecentItems()[0].Title; got != "New title" {
		t.Errorf("server recent title after rename = %q, want New title", got)
	}

	// A page renames through document.updateDocument, saved with the Save
	// button.
	chooseRecentsRowMenu(t, f, "Design notes", "Rename")
	eventually(t, f.tt, "the page Rename dialog", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Rename")
		return ok
	})
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Title"); !ok || field.Value != "Design notes" {
		t.Fatalf("page rename field = %+v (present %v), want Design notes", field, ok)
	}
	replaceFieldText(f.tt, "Notes v2")
	clickButtonNamed(t, f.tt, "Save", 0)
	eventually(t, f.tt, "the renamed page row", func() bool {
		_, dialogOpen := f.tt.AccessByRole(ui.RoleDialog, "Rename")
		return !dialogOpen && recentsHasRow(f.tt, "Notes v2") && !recentsHasRow(f.tt, "Design notes")
	})
	var docReq struct {
		Id    string `json:"id"`
		Title string `json:"title"`
	}
	foundDoc := false
	for _, req := range f.stub.TRPCRequests() {
		if req.Procedure == "document.updateDocument" {
			_ = json.Unmarshal(req.Input, &docReq)
			foundDoc = true
		}
	}
	if !foundDoc || docReq.Id != "doc-1" || docReq.Title != "Notes v2" {
		t.Errorf("document.updateDocument input = %+v (found %v), want id doc-1 title Notes v2", docReq, foundDoc)
	}

	// A failed rename keeps the dialog open with the error and the old title.
	f.stub.FailDocumentUpdate(500, "rename failed")
	chooseRecentsRowMenu(t, f, "Notes v2", "Rename")
	eventually(t, f.tt, "the failing Rename dialog", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Rename")
		return ok
	})
	replaceFieldText(f.tt, "Broken")
	clickButtonNamed(t, f.tt, "Save", 0)
	eventually(t, f.tt, "the rename error line", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Rename")
		return ok && f.tt.HasText("rename failed")
	})
	clickButtonNamed(t, f.tt, "Cancel", 0)
	eventually(t, f.tt, "the Rename dialog cancelled", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Rename")
		return !ok
	})
	if !recentsHasRow(f.tt, "Notes v2") {
		t.Errorf("row changed after a failed rename")
	}
	f.stub.FailDocumentUpdate(0, "")

	// Saving an unchanged title closes the dialog without a write.
	before := len(f.stub.TRPCRequests())
	chooseRecentsRowMenu(t, f, "Notes v2", "Rename")
	eventually(t, f.tt, "the unchanged Rename dialog", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Rename")
		return ok
	})
	clickButtonNamed(t, f.tt, "Save", 0)
	eventually(t, f.tt, "the unchanged Rename dialog closed", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Rename")
		return !ok
	})
	if got := len(f.stub.TRPCRequests()); got != before {
		t.Errorf("tRPC requests after saving an unchanged title = %d, want %d", got, before)
	}

	// Right-clicking the row shows the same Rename/Delete menu.
	if err := f.tt.RightClick("Notes v2"); err != nil {
		t.Fatalf("right-click the row: %v", err)
	}
	if labels := f.tt.Menu(); len(labels) != 2 || labels[0] != "Rename" || labels[1] != "Delete" {
		t.Errorf("row context menu = %q, want [Rename Delete]", labels)
	}
	f.tt.CloseMenu()
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarRecentsDeleteDialogs checks the Delete confirmation flows:
// a topic's files check and its "also delete files" checkbox, deleting with
// removeFiles, the page delete confirmation, failures keeping the dialog
// open, and Cancel deleting nothing.
func TestShellSidebarRecentsDeleteDialogs(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""))
		s.SetDocuments(sessiontest.Document{Id: "doc-1", Title: "Design notes"})
		s.SetRecents(
			sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "Chat with files", AgentId: "agt-a", HasFiles: true},
			sessiontest.RecentItem{Id: "tpc-2", Type: "topic", Title: "Quick chat", AgentId: "agt-a"},
			sessiontest.RecentItem{Id: "doc-1", Type: "document", Title: "Design notes"},
		)
	})
	eventually(t, f.tt, "the recents rows", func() bool {
		return recentsHasRow(f.tt, "Chat with files") && recentsHasRow(f.tt, "Quick chat") &&
			recentsHasRow(f.tt, "Design notes")
	})
	f.tt.Frame()

	// A topic with files: the confirm dialog names it, explains deletion and
	// shows the files checkbox, checked.
	chooseRecentsRowMenu(t, f, "Chat with files", "Delete")
	eventually(t, f.tt, "the topic delete dialog", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Delete this topic?")
		return ok
	})
	for _, want := range []string{
		"Delete this topic?",
		"You are about to delete this topic. It will be moved to the trash and can be restored within 30 days.",
		"Also delete images and files uploaded in this topic",
		"Delete topic",
		"Cancel",
	} {
		if !f.tt.HasText(want) {
			t.Errorf("delete dialog missing %q; texts %q", want, f.tt.Texts())
		}
	}
	checkbox, ok := f.tt.AccessByRole(ui.RoleCheckBox, "Also delete images and files uploaded in this topic")
	if !ok || !checkbox.Checked {
		t.Fatalf("files checkbox = %+v (present %v), want present and checked", checkbox, ok)
	}
	// Unchecking it sends removeFiles false.
	f.tt.ClickAt(checkbox.Bounds.Center())
	eventually(t, f.tt, "the files checkbox unchecked", func() bool {
		cb, ok := f.tt.AccessByRole(ui.RoleCheckBox, "Also delete images and files uploaded in this topic")
		return ok && !cb.Checked
	})
	clickButtonNamed(t, f.tt, "Delete topic", 0)
	eventually(t, f.tt, "the deleted topic row", func() bool {
		_, dialogOpen := f.tt.AccessByRole(ui.RoleDialog, "Delete this topic?")
		return !dialogOpen && !recentsHasRow(f.tt, "Chat with files")
	})
	var removeReq struct {
		Id          string `json:"id"`
		RemoveFiles bool   `json:"removeFiles"`
	}
	foundRemove := false
	for _, req := range f.stub.TRPCRequests() {
		if req.Procedure == "topic.removeTopic" {
			_ = json.Unmarshal(req.Input, &removeReq)
			foundRemove = true
		}
	}
	if !foundRemove || removeReq.Id != "tpc-1" || removeReq.RemoveFiles {
		t.Errorf("topic.removeTopic input = %+v (found %v), want id tpc-1 with removeFiles false", removeReq, foundRemove)
	}
	hasFilesChecked := false
	for _, req := range f.stub.TRPCRequests() {
		if req.Procedure == "topic.hasTopicFiles" {
			hasFilesChecked = true
		}
	}
	if !hasFilesChecked {
		t.Errorf("topic.hasTopicFiles was not asked before the topic delete dialog")
	}

	// A topic without files: no checkbox in its dialog, and the default
	// removeFiles true is sent.
	chooseRecentsRowMenu(t, f, "Quick chat", "Delete")
	eventually(t, f.tt, "the second topic delete dialog", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Delete this topic?")
		return ok
	})
	if _, ok := f.tt.AccessByRole(ui.RoleCheckBox, "Also delete images and files uploaded in this topic"); ok {
		t.Errorf("files checkbox shown for a topic without files")
	}
	clickButtonNamed(t, f.tt, "Delete topic", 0)
	eventually(t, f.tt, "the second topic deleted", func() bool {
		_, dialogOpen := f.tt.AccessByRole(ui.RoleDialog, "Delete this topic?")
		return !dialogOpen && !recentsHasRow(f.tt, "Quick chat")
	})

	// A page's Delete dialog: title "Delete", the FileManager warning, and
	// Cancel / Delete; a failure keeps the dialog open with the error.
	f.stub.FailDocumentDelete(500, "cannot delete page")
	chooseRecentsRowMenu(t, f, "Design notes", "Delete")
	eventually(t, f.tt, "the page delete dialog", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Delete")
		return ok
	})
	for _, want := range []string{
		"Delete",
		"You are about to delete this file. Once deleted, it cannot be recovered. Please confirm your action.",
	} {
		if !f.tt.HasText(want) {
			t.Errorf("page delete dialog missing %q; texts %q", want, f.tt.Texts())
		}
	}
	if _, ok := f.tt.AccessByRole(ui.RoleCheckBox, "Also delete images and files uploaded in this topic"); ok {
		t.Errorf("topic files checkbox shown in the page delete dialog")
	}
	clickButtonNamed(t, f.tt, "Delete", 0)
	eventually(t, f.tt, "the page delete error", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Delete")
		return ok && f.tt.HasText("cannot delete page")
	})
	// Cancel closes it and deletes nothing.
	clickButtonNamed(t, f.tt, "Cancel", 0)
	eventually(t, f.tt, "the page delete cancelled", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Delete")
		return !ok
	})
	if !recentsHasRow(f.tt, "Design notes") {
		t.Errorf("page row gone after a failed or cancelled delete")
	}

	// With the failure cleared, Delete removes the page.
	f.stub.FailDocumentDelete(0, "")
	chooseRecentsRowMenu(t, f, "Design notes", "Delete")
	eventually(t, f.tt, "the page delete dialog again", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleDialog, "Delete")
		return ok
	})
	clickButtonNamed(t, f.tt, "Delete", 0)
	eventually(t, f.tt, "the page deleted", func() bool {
		_, dialogOpen := f.tt.AccessByRole(ui.RoleDialog, "Delete")
		return !dialogOpen && !recentsHasRow(f.tt, "Design notes")
	})
	if items := f.stub.RecentItems(); len(items) != 0 {
		t.Errorf("server recents after the deletes = %+v, want none", items)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarRecentsHeaderMenuAndCollapse checks the section header:
// its ⋯ menu offers the Show page-size submenu (5/10/15/20 items, the
// current size checked) and picking one refetches at the new size; clicking
// the heading collapses and expands the rows.
func TestShellSidebarRecentsHeaderMenuAndCollapse(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""))
		s.SetRecents(recentsTopics(12)...)
	})
	eventually(t, f.tt, "the recents rows", func() bool { return recentsHasRow(f.tt, "Chat 09") })
	f.tt.Frame()

	// The header action is revealed by hovering the header.
	if f.sh.recentsHeaderHovered() {
		t.Errorf("header reported hovered before pointing at it")
	}
	if err := f.tt.Hover("Recents"); err != nil {
		t.Fatalf("hover Recents: %v", err)
	}
	eventually(t, f.tt, "the header hovered", func() bool { return f.sh.recentsHeaderHovered() })

	headerAction := recentsHeaderActionButton(t, f.tt)
	f.tt.ClickAt(headerAction.Bounds.Center())
	labels := f.tt.Menu()
	if len(labels) != 1 || labels[0] != "Show 10" {
		t.Fatalf("header menu = %q, want [Show 10] (the current page size beside Show)", labels)
	}
	menu := f.tt.SystemMenu()
	if menu == nil || len(menu.Items) != 1 || menu.Items[0].Submenu == nil {
		t.Fatalf("header menu has no Show submenu: %+v", menu)
	}
	wantPages := map[string]bool{"5 items": false, "10 items": true, "15 items": false, "20 items": false}
	for _, item := range menu.Items[0].Submenu.Items {
		want, known := wantPages[item.Label]
		if !known {
			t.Errorf("unexpected page size item %q", item.Label)
			continue
		}
		if item.Checked != want {
			t.Errorf("page size item %q checked = %v, want %v", item.Label, item.Checked, want)
		}
		delete(wantPages, item.Label)
	}
	if len(wantPages) != 0 {
		t.Errorf("Show submenu missing items %v", wantPages)
	}
	if err := f.tt.ChooseMenuItem("Show 10", "5 items"); err != nil {
		t.Fatalf("choose Show 10 > 5 items: %v", err)
	}
	eventually(t, f.tt, "the 5-row page", func() bool {
		return recentsHasRow(f.tt, "Chat 05") && !recentsHasRow(f.tt, "Chat 06")
	})
	if in, _ := f.stub.LastRecentGetAll(); in.Limit != 6 {
		t.Errorf("recent.getAll limit after Show > 5 items = %d, want 6", in.Limit)
	}
	if got := f.sh.recentsPageSize.Peek(); got != 5 {
		t.Errorf("page size = %d, want 5", got)
	}

	// The new size is checked in the submenu, and named beside Show.
	f.tt.ClickAt(headerAction.Bounds.Center())
	if menu := f.tt.SystemMenu(); menu != nil && len(menu.Items) == 1 && menu.Items[0].Label != "Show 5" {
		t.Errorf("Show item label = %q, want \"Show 5\" (the chosen page size)", menu.Items[0].Label)
	}
	if menu := f.tt.SystemMenu(); menu != nil && len(menu.Items) == 1 && menu.Items[0].Submenu != nil {
		for _, item := range menu.Items[0].Submenu.Items {
			if item.Label == "5 items" && !item.Checked {
				t.Errorf("5 items not checked after choosing it")
			}
			if item.Label == "10 items" && item.Checked {
				t.Errorf("10 items still checked after choosing 5 items")
			}
		}
	} else {
		t.Errorf("no header menu on the second open: %+v", menu)
	}
	f.tt.CloseMenu()

	// Clicking the heading collapses the list and clicking again expands it.
	heading := sidebarRecentsHeading(t, f.tt)
	f.tt.ClickAt(heading.Center())
	eventually(t, f.tt, "the collapsed Recents section", func() bool {
		return sidebarShowsRecents(f.tt) && !recentsHasRow(f.tt, "Chat 01")
	})
	heading = sidebarRecentsHeading(t, f.tt)
	f.tt.ClickAt(heading.Center())
	eventually(t, f.tt, "the expanded Recents section", func() bool {
		return recentsHasRow(f.tt, "Chat 01")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarRecentsHeadingLeftAligned checks the Recents heading's
// label and collapse indicator start at the sidebar's left inset, aligned
// with the sidebar's Agents heading, instead of being centred in the trigger
// button.
func TestShellSidebarRecentsHeadingLeftAligned(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""))
		s.SetRecents(sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "Planning chat", AgentId: "agt-a"})
	})
	eventually(t, f.tt, "the recents row", func() bool { return recentsHasRow(f.tt, "Planning chat") })
	f.tt.Frame()

	img := f.tt.Image()
	// drawnExtent returns the leftmost and rightmost columns holding content
	// in the sidebar band r, measured against the sidebar's background.
	drawnExtent := func(r ui.Rect) (int, int) {
		bg := img.RGBAAt(2, int(r.Y+r.H/2))
		minX, maxX := -1, -1
		for y := int(r.Y); y < int(r.Y+r.H) && y < img.Bounds().Dy(); y++ {
			for x := int(r.X); x < int(r.X+r.W) && x < img.Bounds().Dx(); x++ {
				if samePixel(img.RGBAAt(x, y), bg) {
					continue
				}
				if minX < 0 || x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
			}
		}
		return minX, maxX
	}

	heading := sidebarRecentsHeading(t, f.tt)
	minX, maxX := drawnExtent(heading)
	if minX < 0 {
		t.Fatalf("nothing drawn in the Recents heading band %+v", heading)
	}
	agentsMin, _ := drawnExtent(sidebarText(t, f.tt, "Agents"))
	if agentsMin < 0 {
		t.Fatalf("nothing drawn in the Agents heading band")
	}
	if diff := minX - agentsMin; diff < -2 || diff > 2 {
		t.Errorf("Recents heading content starts at x=%d, want the Agents heading's left inset x=%d", minX, agentsMin)
	}
	if center := int(heading.X + heading.W/2); maxX >= center-10 {
		t.Errorf("Recents heading content extends to x=%d, reaching the button centre x=%d (centred instead of left-aligned)", maxX, center)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
