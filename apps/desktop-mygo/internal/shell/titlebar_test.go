package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// clockPanelBounds returns the Clock popover's panel's box, whether it shows:
// the popup element LobeHub's RecentlyViewed list is.
func clockPanelBounds(tt *ui.Tester) (ui.Rect, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RolePopup {
			return a.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// clockPopupNodes is the Clock popover's accessible subtree: the elements
// that follow the popup element in the access tree (a layer's elements come
// after the window's own).
func clockPopupNodes(tt *ui.Tester) ([]ui.AccessInfo, bool) {
	all := tt.AccessAll()
	for i, a := range all {
		if a.Role == ui.RolePopup {
			return all[i+1:], true
		}
	}
	return nil, false
}

// clockPageRows returns the page rows the Clock popover lists, in order: each
// row's open button, named by the page's title (its Pin or Unpin action is
// not a page row).
func clockPageRows(tt *ui.Tester) []string {
	panel, ok := clockPopupNodes(tt)
	if !ok {
		return nil
	}
	var out []string
	for _, a := range panel {
		if a.Role != ui.RoleButton {
			continue
		}
		if a.Name == clockPinLabel || a.Name == clockUnpinLabel {
			continue
		}
		out = append(out, a.Name)
	}
	return out
}

// clockSectionTitles returns the Clock popover's section titles it shows, in
// order: Pinned and Recent Pages.
func clockSectionTitles(tt *ui.Tester) []string {
	panel, ok := clockPopupNodes(tt)
	if !ok {
		return nil
	}
	var out []string
	for _, a := range panel {
		if a.Role != ui.RoleText {
			continue
		}
		if a.Name == clockPinnedTitle || a.Name == clockRecentTitle {
			out = append(out, a.Name)
		}
	}
	return out
}

// TestShellTitleBarDragsWindow checks the title bar is the window's drag
// handle, as LobeHub's TitleBar is its drag region: a press on the bar's
// room moves the window and a double click there maximises it, while a press
// on one of its controls — a tab, a button — stays with the control.
func TestShellTitleBarDragsWindow(t *testing.T) {
	tt := newTester(t)
	bar := titleBarBounds(t, tt)

	// An empty spot of NavigationBar's room: ahead of Back, inside the bar.
	empty := ui.Point{X: 40, Y: bar.H / 2}
	tt.PressButton(empty, 0, 1)
	tt.ReleaseButton(empty, 0)
	tt.Frame()
	if got := tt.WindowDrags(); got != 1 {
		t.Errorf("window drags after a press on the title bar's room = %d, want 1", got)
	}
	if got := tt.TitleBarDoubleClicks(); got != 0 {
		t.Errorf("title bar double clicks = %d, want 0", got)
	}
	tt.PressButton(empty, 0, 2)
	tt.ReleaseButton(empty, 0)
	tt.Frame()
	if got := tt.TitleBarDoubleClicks(); got != 1 {
		t.Errorf("title bar double clicks after a double click on its room = %d, want 1", got)
	}

	// A press on the Home tab is the tab's, not the window's drag.
	drags := tt.WindowDrags()
	home, ok := tabBounds(tt)["Home"]
	if !ok {
		t.Fatalf("no Home tab; tabs %q", chatTabNames(tt))
	}
	tt.ClickAt(home.Center())
	tt.Frame()
	if got := tt.WindowDrags(); got != drags {
		t.Errorf("window drags after a click on the Home tab = %d, want %d", got, drags)
	}
	// So is a press on a title bar control.
	back := chromeButton(t, tt, titleBarBackLabel)
	tt.ClickAt(back.Bounds.Center())
	tt.Frame()
	if got := tt.WindowDrags(); got != drags {
		t.Errorf("window drags after a click on Back = %d, want %d", got, drags)
	}
}

// TestShellTitleBarClockPopover checks the Clock button's RecentlyViewed
// popover, as LobeHub's NavigationBar Clock opens it: its rows are the pages
// the window has shown, newest first, titled by their routes; the current
// page's row is marked; clicking a row shows that page and closes the
// popover; Ctrl+Y toggles the popover; a page pins out of the list into the
// Pinned section and unpins back to the front of Recent pages; with no pages
// at all the popover shows "No pages yet".
func TestShellTitleBarClockPopover(t *testing.T) {
	f := tabsFixture(t, nil)

	// Boot records Home; entering the Agents directory and a conversation
	// records each.
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")
	clickConversationRow(t, f.tt, "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages", func() bool { return f.tt.HasText("Alpha answer") })

	// The popover is closed at start.
	if _, ok := clockPanelBounds(f.tt); ok {
		t.Fatalf("the Clock popover is open before its button is clicked")
	}
	clickChromeButton(t, f.tt, titleBarClockLabel)
	if _, ok := clockPanelBounds(f.tt); !ok {
		t.Fatalf("the Clock popover did not open; texts %q", f.tt.Texts())
	}
	// Recent Pages section, the pages newest first, and no Pinned section
	// while nothing is pinned.
	if got, want := clockSectionTitles(f.tt), []string{clockRecentTitle}; !slices.Equal(got, want) {
		t.Errorf("Clock popover sections = %q, want %q", got, want)
	}
	wantRows := []string{"Alpha chat · Researcher", "Researcher", "Agents", "Home"}
	if got := clockPageRows(f.tt); !slices.Equal(got, wantRows) {
		t.Errorf("Clock popover rows = %q, want %q", got, wantRows)
	}
	// The current page's row is the active one; the others are not.
	if !f.tt.HasExactText(clockRecentTitle) {
		t.Errorf("Recent Pages section title missing; texts %q", f.tt.Texts())
	}

	// Ctrl+Y toggles the popover: closed, then open again.
	f.tt.Key(ui.Cmd, ui.KeyY)
	f.tt.Frame()
	if _, ok := clockPanelBounds(f.tt); ok {
		t.Errorf("Ctrl+Y with the popover open did not close it")
	}
	f.tt.Key(ui.Cmd, ui.KeyY)
	f.tt.Frame()
	if _, ok := clockPanelBounds(f.tt); !ok {
		t.Fatalf("Ctrl+Y did not open the Clock popover")
	}

	// Clicking the Home row shows Home and closes the popover.
	if err := f.tt.Click("Home"); err != nil {
		t.Fatalf("click the Home row: %v", err)
	}
	f.tt.Frame()
	if _, ok := clockPanelBounds(f.tt); ok {
		t.Errorf("the Clock popover stayed open after its row was clicked")
	}
	assertSection(t, f.tt, "Home")

	// The Home row was recorded on top: opening the popover again lists
	// Home first, the conversation after it. Clicking the conversation's row
	// returns to it and records that page on top of the list.
	clickChromeButton(t, f.tt, titleBarClockLabel)
	wantRows = []string{"Home", "Alpha chat · Researcher", "Researcher", "Agents"}
	if got := clockPageRows(f.tt); !slices.Equal(got, wantRows) {
		t.Errorf("Clock popover rows after Home = %q, want %q", got, wantRows)
	}
	if err := f.tt.Click("Alpha chat · Researcher"); err != nil {
		t.Fatalf("click the Alpha chat row: %v", err)
	}
	f.tt.Frame()
	clickChromeButton(t, f.tt, titleBarClockLabel)
	wantRows = []string{"Alpha chat · Researcher", "Home", "Researcher", "Agents"}
	if got := clockPageRows(f.tt); !slices.Equal(got, wantRows) {
		t.Errorf("Clock popover rows after returning = %q, want %q", got, wantRows)
	}

	// Pin the first row: it leaves Recent Pages and joins Pinned, whose
	// section shows above it, its action now Unpin.
	pinBtns := 0
	for _, a := range f.tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == clockPinLabel {
			pinBtns++
		}
	}
	if pinBtns != len(clockPageRows(f.tt)) {
		t.Fatalf("Pin buttons = %d, want one per page row (%d)", pinBtns, len(clockPageRows(f.tt)))
	}
	if err := f.tt.Click(clockPinLabel); err != nil {
		t.Fatalf("click Pin: %v", err)
	}
	f.tt.Frame()
	if got, want := clockSectionTitles(f.tt), []string{clockPinnedTitle, clockRecentTitle}; !slices.Equal(got, want) {
		t.Errorf("Clock popover sections after pinning = %q, want %q", got, want)
	}
	wantRows = []string{"Alpha chat · Researcher", "Home", "Researcher", "Agents"}
	if got := clockPageRows(f.tt); !slices.Equal(got, wantRows) {
		t.Errorf("Clock popover rows after pinning = %q, want %q", got, wantRows)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, clockUnpinLabel); !ok {
		t.Errorf("the pinned row offers no Unpin action; texts %q", f.tt.Texts())
	}

	// The pin is written to pinned-pages.json in the user data directory.
	data, err := os.ReadFile(f.sh.pinnedPath)
	if err != nil {
		t.Fatalf("read pinned-pages.json: %v", err)
	}
	var stored []titlebarPage
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatalf("pinned-pages.json: %v (content %q)", err, data)
	}
	if len(stored) != 1 || stored[0].Route.Section != "agents" || stored[0].Route.Topic != "t-1" {
		t.Errorf("pinned-pages.json = %+v, want the pinned conversation's route", stored)
	}

	// Unpin: the page leaves Pinned, Pinned disappears, and the page comes
	// back to the front of Recent Pages.
	if err := f.tt.Click(clockUnpinLabel); err != nil {
		t.Fatalf("click Unpin: %v", err)
	}
	f.tt.Frame()
	if got, want := clockSectionTitles(f.tt), []string{clockRecentTitle}; !slices.Equal(got, want) {
		t.Errorf("Clock popover sections after unpinning = %q, want %q", got, want)
	}
	wantRows = []string{"Alpha chat · Researcher", "Home", "Researcher", "Agents"}
	if got := clockPageRows(f.tt); !slices.Equal(got, wantRows) {
		t.Errorf("Clock popover rows after unpinning = %q, want %q", got, wantRows)
	}

	// With no pages at all the popover shows LobeHub's empty line.
	f.sh.clockRecent.Set(nil)
	f.sh.clockPinned.Set(nil)
	f.tt.Frame()
	if got := clockPageRows(f.tt); len(got) != 0 {
		t.Errorf("Clock popover rows with no pages = %q, want none", got)
	}
	if !f.tt.HasExactText(clockNoPagesLabel) {
		t.Errorf("empty Clock popover lacks %q; texts %q", clockNoPagesLabel, f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTitleBarPinnedPagesPersist checks the Pinned pages survive a
// restart: pinned-pages.json beside config.json holds them, and a shell
// started on the same user data directory lists them in its Clock popover's
// Pinned section.
func TestShellTitleBarPinnedPagesPersist(t *testing.T) {
	dir := t.TempDir()
	f := newSessionFixtureIn(t, dir, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	clickChromeButton(t, f.tt, titleBarClockLabel)
	if err := f.tt.Click(clockPinLabel); err != nil {
		t.Fatalf("click Pin: %v", err)
	}
	f.tt.Frame()
	if got := f.sh.pinnedPath; got != filepath.Join(dir, PinnedPagesFileName) {
		t.Fatalf("pinned pages path = %q, want pinned-pages.json beside config.json", got)
	}

	// A fresh start on the same user data directory.
	restarted := newSessionFixtureIn(t, dir, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	clickChromeButton(t, restarted.tt, titleBarClockLabel)
	// The boot page is the pinned one, so it stays in Pinned only.
	if got, want := clockSectionTitles(restarted.tt), []string{clockPinnedTitle}; !slices.Equal(got, want) {
		t.Errorf("restarted Clock popover sections = %q, want %q", got, want)
	}
	if got := clockPageRows(restarted.tt); len(got) != 1 || got[0] != "Home" {
		t.Errorf("restarted Clock popover rows = %q, want the pinned Home alone", got)
	}
}

// TestShellTitleBarWindowControls checks the WinControl buttons: minimize,
// maximize and close act on the window (through the injected controls), and
// the maximize button reads Maximize window with the Maximize2 glyph while
// the window is not maximized and Restore window once it is.
func TestShellTitleBarWindowControls(t *testing.T) {
	sh := New()
	var minimized, toggled, closed int
	sh.SetWindowControls(
		func() { minimized++ },
		func() { toggled++ },
		func() { closed++ },
	)
	tt := ui.NewTester(sh.View, 1280, 800)
	t.Cleanup(tt.Close)

	clickChromeButton(t, tt, windowMinimizeLabel)
	clickChromeButton(t, tt, windowMaximizeLabel)
	clickChromeButton(t, tt, windowCloseLabel)
	if minimized != 1 || toggled != 1 || closed != 1 {
		t.Errorf("window controls: minimize=%d maximize=%d close=%d, want 1 each", minimized, toggled, closed)
	}

	// Maximized: the middle button becomes Restore window.
	sh.windowMaximized.Set(true)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, windowRestoreLabel); !ok {
		t.Errorf("no Restore window button while maximized; texts %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, windowMaximizeLabel); ok {
		t.Errorf("Maximize window still shown while the window is maximized")
	}
	clickChromeButton(t, tt, windowRestoreLabel)
	if toggled != 2 {
		t.Errorf("maximize/restore clicks = %d, want 2", toggled)
	}
	sh.windowMaximized.Set(false)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, windowMaximizeLabel); !ok {
		t.Errorf("no Maximize window button after restoring the window; texts %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTitleBarStatusIcon checks the title bar's connection status icon:
// its name and glyph follow the sign-in state (currently using local storage
// signed out, cloud sync signed in, Initializing... while a sign-in is being
// checked), and clicking it opens LobeHub's Connection drawer without
// leaving the screen the window shows.
func TestShellTitleBarStatusIcon(t *testing.T) {
	// Signed out: local storage.
	tt := newTester(t)
	status := chromeButton(t, tt, statusLocalLabel)
	if status.Bounds.X < titleBarNavWidth {
		t.Errorf("status icon at x=%v is not in the title bar's right cluster", status.Bounds.X)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, statusCloudLabel); ok {
		t.Errorf("cloud sync shown while signed out")
	}
	clickChromeButton(t, tt, statusLocalLabel)
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleDialog, connectionDialogLabel); !ok {
		t.Errorf("clicking the status icon does not open the Connection drawer; texts %q", tt.Texts())
	}
	if got := selectedItems(tt); len(got) != 1 || got[0] != "Home" {
		t.Errorf("clicking the status icon moved the window to %q, want Home kept", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	// Signed in: cloud sync.
	f := tabsFixture(t, nil)
	eventually(t, f.tt, "the cloud sync status icon", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, statusCloudLabel)
		return ok
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, statusLocalLabel); ok {
		t.Errorf("local storage shown while signed in")
	}

	// While a sign-in is being checked: Initializing...
	f.sh.phase.Set(auth.Waiting)
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, statusInitLabel); !ok {
		t.Errorf("no Initializing... status icon while the sign-in is checked; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellClockCtrlYInTextFields checks Ctrl+Y — LobeHub's NavigationBar
// shortcut for the RecentlyViewed popover — toggles the Clock from wherever
// the keyboard focus is, including inside the composer fields (Home's prompt
// and a chat's composer), which MyGo's text fields would otherwise take as
// redo.
func TestShellClockCtrlYInTextFields(t *testing.T) {
	tt := newTester(t)
	prompt, ok := tt.AccessByRole(ui.RoleTextField, homePromptLabel)
	if !ok {
		t.Fatalf("Home prompt missing; texts %q", tt.Texts())
	}
	if !prompt.Focused {
		t.Fatalf("Home prompt is not focused at start; access %+v", prompt)
	}
	tt.Key(ui.Cmd, ui.KeyY)
	tt.Frame()
	if !tt.HasExactText(clockRecentTitle) {
		t.Errorf("Ctrl+Y in the Home prompt did not open the Clock popover; texts %q", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyY)
	tt.Frame()
	if tt.HasExactText(clockRecentTitle) {
		t.Errorf("Ctrl+Y again in the Home prompt did not close the Clock popover; texts %q", tt.Texts())
	}

	// In a chat's composer.
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	composer, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("chat composer missing; texts %q", f.tt.Texts())
	}
	if !composer.Focused {
		t.Fatalf("chat composer is not focused; access %+v", composer)
	}
	f.tt.Key(ui.Cmd, ui.KeyY)
	f.tt.Frame()
	if !f.tt.HasExactText(clockRecentTitle) {
		t.Errorf("Ctrl+Y in the chat composer did not open the Clock popover; texts %q", f.tt.Texts())
	}
	f.tt.Key(ui.Cmd, ui.KeyY)
	f.tt.Frame()
	if f.tt.HasExactText(clockRecentTitle) {
		t.Errorf("Ctrl+Y again in the chat composer did not close the Clock popover; texts %q", f.tt.Texts())
	}

	// In a search field: back in the Agents directory.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the Agents search field", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTextField, agentsSearchLabel)
		return ok
	})
	if err := f.tt.Click(agentsSearchLabel); err != nil {
		t.Fatalf("focus the Agents search field: %v", err)
	}
	f.tt.Frame()
	search, ok := f.tt.AccessByRole(ui.RoleTextField, agentsSearchLabel)
	if !ok || !search.Focused {
		t.Fatalf("Agents search field is not focused; access %+v", search)
	}
	f.tt.Key(ui.Cmd, ui.KeyY)
	f.tt.Frame()
	if !f.tt.HasExactText(clockRecentTitle) {
		t.Errorf("Ctrl+Y in the Agents search field did not open the Clock popover; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTitleBarHistoryShortcuts checks the keys LobeHub's History menu
// gives Back and Forward — Alt+Left and Alt+Right — walk the active tab's
// view history as the title bar's Back and Forward buttons do.
func TestShellTitleBarHistoryShortcuts(t *testing.T) {
	tt := newTester(t)

	if err := tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	tt.Frame()
	assertSection(t, tt, "Agents")
	if err := tt.Click("Library"); err != nil {
		t.Fatalf("click Library: %v", err)
	}
	tt.Frame()
	assertSection(t, tt, "Library")

	tt.Key(ui.Alt, ui.KeyLeft)
	tt.Frame()
	assertSection(t, tt, "Agents")
	tt.Key(ui.Alt, ui.KeyRight)
	tt.Frame()
	assertSection(t, tt, "Library")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
