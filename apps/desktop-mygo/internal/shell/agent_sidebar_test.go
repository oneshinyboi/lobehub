package shell

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// assertAgentSidebar checks that the sidebar is the agent's sidebar — the
// nav panel's content while an agent's chat is open: no section rows (Home,
// Agents, Library, Settings) and no sidebar groups, but the agent header's
// Back link and agent switch, the Start new topic and Search rows, the
// Topics section, and the shared footer.
func assertAgentSidebar(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for _, label := range labels {
		if _, ok := tt.AccessByRole(ui.RoleTreeItem, label); ok {
			t.Errorf("section row %q still in the sidebar on the agent route; texts %q", label, tt.Texts())
		}
	}
	if _, ok := agentSidebarBackButton(tt); !ok {
		t.Errorf("agent sidebar Back button missing; texts %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, agentSidebarSearchLabel); !ok {
		t.Errorf("agent sidebar Search row missing; texts %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Start new topic"); !ok {
		t.Errorf("agent sidebar Start new topic row missing; texts %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, topicsSectionLabel); !ok {
		t.Errorf("agent sidebar Topics section missing; texts %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Help"); !ok {
		t.Errorf("sidebar footer's Help button missing on the agent route; texts %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Settings"); !ok {
		t.Errorf("sidebar footer's Settings button missing on the agent route; texts %q", tt.Texts())
	}
}

// agentSidebarBackButton returns the agent sidebar header's Back button: the
// 28 DIP chevron button named "Back" in the sidebar (the title bar has a Back
// button of the same name).
func agentSidebarBackButton(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == agentSidebarBackLabel && a.Bounds.X < SidebarWidth &&
			a.Bounds.Y >= TitleBarHeight && !a.Bounds.Empty() {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// clickAgentSidebarBack clicks the agent sidebar header's Back button, which
// leaves the agent's chat for where it was opened from — LobeHub's
// AgentSidebar back link.
func clickAgentSidebarBack(t *testing.T, tt *ui.Tester) {
	t.Helper()
	btn, ok := agentSidebarBackButton(tt)
	if !ok {
		t.Fatalf("agent sidebar Back button missing; texts %q", tt.Texts())
	}
	tt.ClickAt(btn.Bounds.Center())
	tt.Frame()
}

// emptyTopicsRow returns the Topics list's empty-state row: the "Start new
// topic" row under the Topics header (a second button of that name beside the
// navigation row above the section), and whether the list is showing it.
func emptyTopicsRow(tt *ui.Tester) (ui.AccessInfo, bool) {
	btns := buttonsNamed(tt, "Start new topic")
	if len(btns) < 2 {
		return ui.AccessInfo{}, false
	}
	slices.SortFunc(btns, byPosition)
	return btns[len(btns)-1], true
}

// hasEmptyTopicsRow reports whether the Topics list shows its empty-state
// Start new topic row rather than conversation rows.
func hasEmptyTopicsRow(tt *ui.Tester) bool {
	_, ok := emptyTopicsRow(tt)
	return ok
}

// rowButtonsNamed returns the sidebar's (the agent topic rows') buttons
// named name, leaving out the title bar's and the message action bars' own.
func rowButtonsNamed(tt *ui.Tester, name string) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, a := range buttonsNamed(tt, name) {
		if a.Bounds.X < SidebarWidth && !a.Bounds.Empty() {
			out = append(out, a)
		}
	}
	return out
}

// assertNoRowActionsAtRest checks that no conversation row shows Pin, Unpin,
// Rename or Delete buttons at rest: as in LobeHub, a row's actions live in
// its ⋯ menu, revealed while the row is hovered.
func assertNoRowActionsAtRest(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for _, name := range []string{"Pin", "Unpin", "Rename", "Delete"} {
		if got := len(rowButtonsNamed(tt, name)); got != 0 {
			t.Errorf("%d %s buttons shown at rest, want none (a row's actions are in its hovered ⋯ menu)", got, name)
		}
	}
}

// topicRowTitlePoint returns the centre of the conversation row titled title
// in the sidebar: its title text there (a tab or the conversation heading of
// the same name is not the row).
func topicRowTitlePoint(t *testing.T, tt *ui.Tester, title string) ui.Point {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleText && a.Name == title && a.Bounds.X < SidebarWidth && !a.Bounds.Empty() {
			return a.Bounds.Center()
		}
	}
	t.Fatalf("no conversation row titled %q in the sidebar; texts %q", title, tt.Texts())
	return ui.Point{}
}

// hoverTopicRowMenuButton moves the pointer onto the conversation row titled
// title in the sidebar, as a pointer hovering the row does — revealing the
// row's ⋯ action — and returns that menu button.
func hoverTopicRowMenuButton(t *testing.T, tt *ui.Tester, title string) ui.AccessInfo {
	t.Helper()
	tt.MoveTo(topicRowTitlePoint(t, tt, title))
	tt.Frame()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleMenuButton && a.Name == topicRowMoreLabel && a.Bounds.X < SidebarWidth && !a.Bounds.Empty() {
			return a
		}
	}
	t.Fatalf("no ⋯ action button on the hovered row %q; texts %q", title, tt.Texts())
	return ui.AccessInfo{}
}

// openTopicRowMenu hovers the conversation row titled title, clicks its ⋯
// action and returns the menu's labels.
func openTopicRowMenu(t *testing.T, tt *ui.Tester, title string) []string {
	t.Helper()
	btn := hoverTopicRowMenuButton(t, tt, title)
	tt.ClickAt(btn.Bounds.Center())
	labels := tt.Menu()
	if labels == nil {
		t.Fatalf("no row menu for %q; texts %q", title, tt.Texts())
	}
	return labels
}

// topicRowMenuLabels returns the labels of the conversation row titled
// title's ⋯ menu, closing it again without choosing an item.
func topicRowMenuLabels(t *testing.T, tt *ui.Tester, title string) []string {
	t.Helper()
	labels := openTopicRowMenu(t, tt, title)
	tt.CloseMenu()
	return labels
}

// chooseTopicRowAction hovers the conversation row titled title, opens its ⋯
// menu and chooses item.
func chooseTopicRowAction(t *testing.T, tt *ui.Tester, title, item string) {
	t.Helper()
	openTopicRowMenu(t, tt, title)
	if err := tt.ChooseMenuItem(item); err != nil {
		t.Fatalf("choose %q on the row %q: %v", item, title, err)
	}
	tt.Frame()
}

// TestShellAgentSidebarOnAgentRoute checks that on the agent route — the
// Agents section with a chat open — the one sidebar is the agent's sidebar,
// as LobeHub's nav panel shows AgentSidebar on /agent/:id: the agent header
// (Back, agent switch), the Start new topic and Search rows, the Topics
// section, and the shared footer; and there is no conversations column: the
// message list starts right at the content column's left padding, with the
// topics in the sidebar.
func TestShellAgentSidebarOnAgentRoute(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat")

	assertAgentSidebar(t, f.tt)
	if _, ok := f.tt.AccessByRole(ui.RoleTree, "Sections"); !ok {
		t.Errorf("the nav panel is missing; texts %q", f.tt.Texts())
	}

	// The agent header's switch is named with the open agent's title.
	if btn := findSidebarButton(t, f.tt, "Researcher"); btn.Bounds.X >= SidebarWidth {
		t.Errorf("agent switch at x=%v is not in the sidebar", btn.Bounds.X)
	}
	// The Topics section is the only place the conversations are listed:
	// in the sidebar, left of the content column.
	row, ok := f.tt.Find("First chat")
	if !ok {
		t.Fatalf("no conversation row First chat; texts %q", f.tt.Texts())
	}
	if row.X >= SidebarWidth {
		t.Errorf("conversation row at x=%v is not in the sidebar %.0f DIP wide", row.X, float32(SidebarWidth))
	}
	// There is no conversations column: the message list begins at the
	// content column's left padding, right of the 240 DIP sidebar.
	list, ok := f.tt.AccessByRole(ui.RoleList, "Messages")
	if !ok {
		t.Fatalf("Messages list missing; access %+v", f.tt.AccessAll())
	}
	if want := float32(SidebarWidth) + contentPadding; list.Bounds.X != want {
		t.Errorf("Messages list starts at x=%v, want %v (the content column's left padding; no conversations column)",
			list.Bounds.X, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellAgentSidebarSwapsBackOnLeavingChat checks the panel swaps by
// route: the agent sidebar shows while the chat is open and the global
// sidebar — sections, groups, Recents, footer — comes back when the chat
// closes (Back to agents) or the agent route is left for its origin page, as
// the reference swaps its nav panel per route.
func TestShellAgentSidebarSwapsBackOnLeavingChat(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat")
	assertAgentSidebar(t, f.tt)

	// Back to agents closes the chat: the global sidebar returns with the
	// Agents section selected.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the Agents section's global sidebar", func() bool {
		info, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Agents")
		return ok && info.Selected
	})
	if _, ok := agentSidebarBackButton(f.tt); ok {
		t.Errorf("agent sidebar Back button still shown after closing the chat; texts %q", f.tt.Texts())
	}

	// Opening the agent again brings the agent sidebar back.
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	eventually(t, f.tt, "the agent sidebar again", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, topicsSectionLabel)
		return ok
	})

	// The header's Back button returns to the page the agent was opened from
	// — the Agents directory here — closing the chat and bringing the global
	// sidebar back with the Agents section selected.
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the Agents directory after Back", func() bool {
		info, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Agents")
		return ok && info.Selected && f.sh.chatOpen != nil && !f.sh.chatOpen.Peek()
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, topicsSectionLabel); ok {
		t.Errorf("agent sidebar Topics section still shown on the Agents directory; texts %q", f.tt.Texts())
	}

	// Choosing another section keeps the global sidebar.
	if err := f.tt.Click("Library"); err != nil {
		t.Fatalf("click Library: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Library"); !ok {
		t.Errorf("global sidebar missing on Library; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellAgentSidebarBackGoesToOrigin checks the agent sidebar's Back
// button against LobeHub's backOrigin: it goes to the page the agent was
// opened from — the Agents directory when opened from the agent list (the
// chat closes), Home when opened from Home's sidebar or a prompt, Settings
// when opened from Settings' sidebar — the current agent when opened by the
// agent switch from another agent, and back to the origin page once the
// trail returns to that agent; opened with nothing before it, Home.
func TestShellAgentSidebarBackGoesToOrigin(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""),
			chatAgent("agt-2", "Writer", "openai", "gpt-4o", ""),
		)
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetTopics("agt-2", sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")})
	})
	// From the Agents directory: Back closes the chat, back to the list.
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat")
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the Agents directory after Back", func() bool {
		return f.sh.chatOpen != nil && !f.sh.chatOpen.Peek() && f.tt.HasExactText("Researcher")
	})

	// From Home's Agents group: Back goes Home, the chat still open behind it.
	if err := f.tt.Click("Home"); err != nil {
		t.Fatalf("click Home: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the Home sidebar's Agents group", func() bool {
		_, ok := sidebarAgentRowOK(f.tt, "Researcher")
		return ok
	})
	row, _ := sidebarAgentRowOK(f.tt, "Researcher")
	f.tt.ClickAt(row.Bounds.Center())
	eventually(t, f.tt, "Researcher's chat from the Home sidebar", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Researcher" && f.sh.chatOpen.Peek()
	})
	assertAgentSidebar(t, f.tt)
	clickAgentSidebarBack(t, f.tt)
	assertSection(t, f.tt, "Home")

	// From the Settings section's sidebar: Back goes to Settings.
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the Settings section's sidebar group", func() bool {
		_, ok := sidebarAgentRowOK(f.tt, "Writer")
		return ok
	})
	wrow, _ := sidebarAgentRowOK(f.tt, "Writer")
	f.tt.ClickAt(wrow.Bounds.Center())
	eventually(t, f.tt, "Writer's chat from the Settings sidebar", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Writer" && f.sh.chatOpen.Peek()
	})
	assertAgentSidebar(t, f.tt)
	clickAgentSidebarBack(t, f.tt)
	if got := f.sh.selected.Peek(); got != "settings" {
		t.Errorf("selected section after Back from a chat opened in Settings = %q, want settings", got)
	}

	// The Agents section row goes to the Agents directory (the chat route
	// was left for Settings); opening Writer there, then switching to
	// Researcher from the agent switch: Back goes to Writer (the agent
	// entered before this one), and from there to the Agents directory.
	clickShellRow(t, f.tt, "Agents")
	f.tt.Frame()
	eventually(t, f.tt, "the Agents directory from the sidebar", func() bool {
		return f.sh.chatOpen != nil && !f.sh.chatOpen.Peek() && f.tt.HasExactText("Writer")
	})
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("click Writer: %v", err)
	}
	eventually(t, f.tt, "Writer's chat from the Agents directory", func() bool {
		return f.sh.chatOpen.Peek() && f.sh.chatAgentId == "agt-2"
	})
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the Agents directory", func() bool {
		return !f.sh.chatOpen.Peek() && f.tt.HasExactText("Researcher")
	})
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	eventually(t, f.tt, "Researcher's chat", func() bool { return f.sh.chatAgentId == "agt-1" && f.sh.chatOpen.Peek() })
	trigger := findSidebarButton(t, f.tt, "Researcher")
	f.tt.ClickAt(trigger.Bounds.Center())
	f.tt.Frame()
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("switch to Writer: %v", err)
	}
	eventually(t, f.tt, "Writer's chat from the switch", func() bool { return f.sh.chatAgentId == "agt-2" })
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "Researcher's chat after Back from Writer", func() bool {
		return f.sh.chatAgentId == "agt-1" && f.sh.chatOpen.Peek()
	})
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the Agents directory after Back from Researcher", func() bool {
		return f.sh.chatOpen != nil && !f.sh.chatOpen.Peek()
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// sidebarAgentRowOK returns the sidebar's agent row button titled title (the
// global sidebar's Agents group row), whether one shows.
func sidebarAgentRowOK(tt *ui.Tester, title string) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == title && a.Bounds.X < SidebarWidth && !a.Bounds.Empty() {
			// The rows of the Agents group carry the favorite toggle beside
			// the open button; the open button is the one in the sidebar.
			if a.Bounds.W > 0 {
				return a, true
			}
		}
	}
	return ui.AccessInfo{}, false
}

// TestShellAgentSidebarSwitch checks the agent header's switch: the trigger
// is named with the open agent, clicking it opens a popover listing the
// loaded agents with a search field (placeholder "Search agent..."), picking
// another agent opens its chat — the sidebar staying the agent sidebar for
// it — and a search matching no agent shows "No search results found".
func TestShellAgentSidebarSwitch(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."),
			chatAgent("agt-2", "Writer", "openai", "gpt-4o", ""),
		)
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetTopics("agt-2", sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")})
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat")

	trigger := findSidebarButton(t, f.tt, "Researcher")
	f.tt.ClickAt(trigger.Bounds.Center())
	f.tt.Frame()
	panel, ok := f.tt.AccessByRole(ui.RoleList, agentSwitchListLabel)
	if !ok {
		t.Fatalf("agent switch popover missing; texts %q", f.tt.Texts())
	}
	if panel.Bounds.Empty() {
		t.Errorf("agent switch popover has no box: %+v", panel.Bounds)
	}
	field, ok := f.tt.AccessByRole(ui.RoleTextField, agentSwitchSearchLabel)
	if !ok {
		t.Fatalf("agent switch search field missing; texts %q", f.tt.Texts())
	}
	if field.Placeholder != agentSwitchSearchHint {
		t.Errorf("agent switch search placeholder = %q, want %q", field.Placeholder, agentSwitchSearchHint)
	}
	if !f.tt.Focused(agentSwitchSearchLabel) {
		t.Errorf("agent switch search field does not have the focus on open")
	}

	// Searching narrows the list to the matching agent: Header's trigger and
	// Writer's row are the only buttons of those names left (before the
	// search the list held a row per agent, so Researcher had two).
	if got := len(buttonsNamed(f.tt, "Writer")); got != 1 {
		t.Fatalf("Writer buttons before searching = %d, want 1 (its row); texts %q", got, f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Researcher")); got != 2 {
		t.Fatalf("Researcher buttons before searching = %d, want 2 (the header trigger and its row)", got)
	}
	f.tt.Type("wri")
	f.tt.Frame()
	if got := len(buttonsNamed(f.tt, "Researcher")); got != 1 {
		t.Errorf("Researcher buttons after searching wri = %d, want 1 (the header trigger only)", got)
	}
	if got := len(buttonsNamed(f.tt, "Writer")); got != 1 {
		t.Errorf("Writer buttons after searching wri = %d, want 1 (its row)", got)
	}

	// A search matching nothing shows the empty state.
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Type("zzz")
	f.tt.Frame()
	eventually(t, f.tt, "the switch's empty search state", func() bool {
		return f.tt.HasExactText(agentSwitchEmptyLabel)
	})

	// Picking the matching agent opens its chat.
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Type("Writer")
	f.tt.Frame()
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("pick Writer in the agent switch: %v", err)
	}
	eventually(t, f.tt, "Writer's chat and topics", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Writer" && f.tt.HasExactText("Second chat")
	})
	assertAgentSidebar(t, f.tt)
	if got := f.sh.chatAgentId; got != "agt-2" {
		t.Errorf("open agent after the switch = %q, want agt-2", got)
	}
	if btn := findSidebarButton(t, f.tt, "Writer"); btn.Bounds.X >= SidebarWidth {
		t.Errorf("agent switch trigger after the switch at x=%v, want the sidebar's Writer trigger", btn.Bounds.X)
	}

	// Reopened, the popover lists the recently used agents under Recent and
	// every agent under All, as LobeHub's switcher does: the open agent
	// (Writer) is not repeated under Recent, and Researcher — the agent
	// opened before — is.
	trigger = findSidebarButton(t, f.tt, "Writer")
	f.tt.ClickAt(trigger.Bounds.Center())
	f.tt.Frame()
	eventually(t, f.tt, "the switch popover's Recent and All sections", func() bool {
		return f.tt.HasExactText(agentSwitchRecentLabel) && f.tt.HasExactText(agentSwitchAllLabel)
	})
	recentX, _ := f.tt.Find(agentSwitchRecentLabel)
	allBox, _ := f.tt.Find(agentSwitchAllLabel)
	recentRows := switchSectionRows(f.tt, recentX, allBox)
	if !slices.Equal(recentRows, []string{"Researcher"}) {
		t.Errorf("Recent rows = %q, want [Researcher] (the open Writer excluded)", recentRows)
	}
	writerY, _ := f.tt.Find("Writer")
	if writerY.Y <= allBox.Y {
		t.Errorf("Writer's All row at y=%v is not below the All label at y=%v", writerY.Y, allBox.Y)
	}

	// A search shows the All list narrowed, without the Recent section.
	f.tt.Type("wri")
	f.tt.Frame()
	if f.tt.HasExactText(agentSwitchRecentLabel) || f.tt.HasExactText(agentSwitchAllLabel) {
		t.Errorf("Recent/All labels shown while searching; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Writer")); got != 2 {
		t.Errorf("Writer buttons while searching wri = %d, want 2 (the header trigger and its row)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// switchSectionRows returns the rows of a switch popover section: the agent
// row buttons between the section label at labelY and the next label at
// nextY (or the popover's end when nextY is zero).
func switchSectionRows(tt *ui.Tester, labelBox, nextBox ui.Rect) []string {
	var nodes []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role != ui.RoleButton || a.Bounds.Empty() || a.Bounds.X >= SidebarWidth {
			continue
		}
		if a.Bounds.Y < labelBox.Y+labelBox.H {
			continue
		}
		if nextBox.H > 0 && a.Bounds.Y >= nextBox.Y {
			continue
		}
		nodes = append(nodes, a)
	}
	slices.SortFunc(nodes, byPosition)
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.Name)
	}
	return out
}

// TestShellAgentSidebarTopicsCollapse checks the Topics section's collapse
// trigger: expanded at start with the rows showing; a click collapses it —
// the button reads not expanded and the rows leave — and a second click
// expands it again.
func TestShellAgentSidebarTopicsCollapse(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat")

	trigger := topicsHeaderButton(t, f.tt)
	if !trigger.Expanded {
		t.Errorf("Topics trigger = %+v, want expanded at start", trigger)
	}
	f.tt.ClickAt(trigger.Bounds.Center())
	f.tt.Frame()
	eventually(t, f.tt, "the Topics section collapsed", func() bool {
		btn := topicsHeaderButton(t, f.tt)
		return !btn.Expanded && !f.tt.HasExactText("First chat")
	})
	if _, ok := searchField(f.tt); ok {
		t.Errorf("the search field still shows with the Topics section collapsed; texts %q", f.tt.Texts())
	}

	trigger = topicsHeaderButton(t, f.tt)
	f.tt.ClickAt(trigger.Bounds.Center())
	f.tt.Frame()
	eventually(t, f.tt, "the Topics section expanded again", func() bool {
		return topicsHeaderButton(t, f.tt).Expanded && f.tt.HasExactText("First chat")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellAgentSidebarTopicsGrouped checks the topic list's groups, as
// LobeHub groups an agent's topics: the favourite conversations under
// "Pinned" first, then the updated-time buckets — the fixture's topics fall
// in Today, Yesterday and an earlier year's bucket (named with the year) —
// newest bucket first, and each group's header collapses and expands its
// rows.
func TestShellAgentSidebarTopicsGrouped(t *testing.T) {
	now := time.Now()
	noon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	stampToday := noon.Format(time.RFC3339)
	stampYesterday := noon.AddDate(0, 0, -1).Format(time.RFC3339)
	oldYear := now.Year() - 1
	stampOld := time.Date(oldYear, 6, 1, 12, 0, 0, 0, now.Location()).Format(time.RFC3339)
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-pin", Title: strptr("Pinned chat"), Favorite: true, UpdatedAt: stampOld},
			sessiontest.Topic{Id: "t-today", Title: strptr("Today chat"), UpdatedAt: stampToday},
			sessiontest.Topic{Id: "t-yest", Title: strptr("Yesterday chat"), UpdatedAt: stampYesterday},
			sessiontest.Topic{Id: "t-old", Title: strptr("Old chat"), UpdatedAt: stampOld},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the grouped conversations", func() bool {
		return f.tt.HasExactText("Pinned chat") && f.tt.HasExactText("Old chat")
	})

	// The groups and their rows, top to bottom.
	pinned := groupHeader(t, f.tt, topicsPinnedTitle)
	today := groupHeader(t, f.tt, topicsTodayTitle)
	yesterday := groupHeader(t, f.tt, topicsYesterdayTitle)
	old := groupHeader(t, f.tt, strconv.Itoa(oldYear))
	if !(pinned.Bounds.Y < today.Bounds.Y && today.Bounds.Y < yesterday.Bounds.Y && yesterday.Bounds.Y < old.Bounds.Y) {
		t.Errorf("group headers not in Pinned, Today, Yesterday, %d order: %.1f, %.1f, %.1f, %.1f",
			oldYear, pinned.Bounds.Y, today.Bounds.Y, yesterday.Bounds.Y, old.Bounds.Y)
	}
	for _, g := range []struct {
		title string
		row   string
	}{{topicsPinnedTitle, "Pinned chat"}, {topicsTodayTitle, "Today chat"}, {topicsYesterdayTitle, "Yesterday chat"}, {strconv.Itoa(oldYear), "Old chat"}} {
		hdr := groupHeader(t, f.tt, g.title)
		row, ok := f.tt.Find(g.row)
		if !ok {
			t.Fatalf("row %q missing; texts %q", g.row, f.tt.Texts())
		}
		if row.Y <= hdr.Bounds.Y || row.Y >= hdr.Bounds.Y+hdr.Bounds.H+40 {
			t.Errorf("row %q at y=%v is not under its group header %q at y=%v",
				g.row, row.Y, g.title, hdr.Bounds.Y)
		}
		if !hdr.Expanded {
			t.Errorf("group %q = %+v, want expanded at start", g.title, hdr)
		}
	}

	// Collapsing a group hides its rows only.
	f.tt.ClickAt(today.Bounds.Center())
	f.tt.Frame()
	eventually(t, f.tt, "the Today group collapsed", func() bool {
		return !groupHeader(t, f.tt, topicsTodayTitle).Expanded && !f.tt.HasExactText("Today chat")
	})
	if !f.tt.HasExactText("Yesterday chat") {
		t.Errorf("Yesterday chat left with the Today group collapsed; texts %q", f.tt.Texts())
	}
	// Clicking again expands it.
	again := groupHeader(t, f.tt, topicsTodayTitle)
	f.tt.ClickAt(again.Bounds.Center())
	f.tt.Frame()
	eventually(t, f.tt, "the Today group expanded again", func() bool {
		return groupHeader(t, f.tt, topicsTodayTitle).Expanded && f.tt.HasExactText("Today chat")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// groupHeader returns the topic list's group header button named title.
func groupHeader(t *testing.T, tt *ui.Tester, title string) ui.AccessInfo {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == title && a.Bounds.X < SidebarWidth && !a.Bounds.Empty() {
			return a
		}
	}
	t.Fatalf("no topic group header %q in the sidebar; texts %q", title, tt.Texts())
	return ui.AccessInfo{}
}

// TestTopicTimeGroupIdAndTitle checks the updated-time buckets against
// LobeHub's getTimeGroupId: today, yesterday, the last seven days, this
// month, then the month's name for an earlier month of the current year and
// the year for an earlier year.
func TestTopicTimeGroupIdAndTitle(t *testing.T) {
	now := time.Date(2027, 6, 15, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		at    time.Time
		id    string
		title string
	}{
		{time.Date(2027, 6, 15, 8, 0, 0, 0, time.UTC), "today", "Today"},
		{time.Date(2027, 6, 14, 23, 0, 0, 0, time.UTC), "yesterday", "Yesterday"},
		{time.Date(2027, 6, 10, 9, 0, 0, 0, time.UTC), "week", "This week"},
		{time.Date(2027, 6, 2, 9, 0, 0, 0, time.UTC), "month", "This month"},
		{time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC), "2027-03", "March"},
		{time.Date(2025, 11, 1, 9, 0, 0, 0, time.UTC), "2025", "2025"},
	}
	for _, c := range cases {
		id := topicTimeGroupId(c.at, now)
		if id != c.id {
			t.Errorf("topicTimeGroupId(%s) = %q, want %q", c.at, id, c.id)
		}
		if title := topicTimeGroupTitle(id); title != c.title {
			t.Errorf("topicTimeGroupTitle(%q) = %q, want %q", id, title, c.title)
		}
	}
	// A topic with no updated time is shown with today's.
	if id := topicTimeGroupId(time.Time{}, now); id != "today" {
		t.Errorf("topicTimeGroupId(zero) = %q, want today", id)
	}

	ids := []string{"2025", "2027-03", "month", "today", "2027-01", "yesterday", "week"}
	sortTimeGroupIds(ids)
	want := []string{"today", "yesterday", "week", "month", "2027-03", "2027-01", "2025"}
	if !slices.Equal(ids, want) {
		t.Errorf("sorted group ids = %q, want %q", ids, want)
	}
}

// TestShellAgentSidebarSearchRowFocusesField checks the Search navigation
// row: clicking it gives the Topics search field the focus, so the search
// flow LobeHub's Search row opens is reachable from the row.
func TestShellAgentSidebarSearchRowFocusesField(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat")

	if _, ok := searchField(f.tt); !ok {
		t.Fatalf("search field missing; texts %q", f.tt.Texts())
	}
	if f.tt.Focused("Search topics") {
		t.Fatalf("the search field already has the focus before clicking Search")
	}
	if err := f.tt.Click(agentSidebarSearchLabel); err != nil {
		t.Fatalf("click Search: %v", err)
	}
	f.tt.Frame()
	if !f.tt.Focused("Search topics") {
		t.Errorf("the search field does not have the focus after clicking the Search row")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// topicRowNode returns the conversation row's access node for the row titled
// title: the box in the sidebar that holds the row's title text.
func topicRowNode(t *testing.T, tt *ui.Tester, title string) ui.AccessInfo {
	t.Helper()
	text, ok := sidebarTopicTitle(tt, title)
	if !ok {
		t.Fatalf("no conversation row titled %q in the sidebar; texts %q", title, tt.Texts())
	}
	for _, a := range tt.AccessAll() {
		if a.Bounds.X >= SidebarWidth || a.Bounds.Empty() || a.Role != 0 {
			continue
		}
		if insideBox(text.Bounds, a.Bounds) && a.Bounds.H >= topicRowHeight-1 {
			return a
		}
	}
	t.Fatalf("no row box around the conversation title %q (%v); texts %q", title, text.Bounds, tt.Texts())
	return ui.AccessInfo{}
}

// sidebarTopicTitle returns the conversation row's title text in the sidebar
// (a tab or the conversation heading of the same name is not the row).
func sidebarTopicTitle(tt *ui.Tester, title string) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleText && a.Name == title && a.Bounds.X < SidebarWidth && !a.Bounds.Empty() {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// TestShellAgentSidebarTopicRow checks a conversation row's structure and
// states, as LobeHub's NavItem draws them: the 28 DIP leading icon slot (an
// ordinary topic draws no glyph there, so its title starts 28 + 8 DIP in from
// the row's inset), the title, no action buttons at rest, a 24 DIP ⋯ action
// revealed while the row is hovered, and the open conversation's row filled.
func TestShellAgentSidebarTopicRow(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")

	// At rest: no row action buttons; the row starts at the sidebar's inset
	// and the title after the 28 DIP icon slot and its 8 DIP gap.
	assertNoRowActionsAtRest(t, f.tt)
	row := topicRowNode(t, f.tt, "First chat")
	title, _ := sidebarTopicTitle(f.tt, "First chat")
	if got := title.Bounds.X - row.Bounds.X; got < 39 || got > 41 {
		t.Errorf("title starts %v DIP into its row, want 40 (4 DIP inset + 28 DIP icon slot + 8 DIP gap)", got)
	}
	if row.Bounds.H != topicRowHeight {
		t.Errorf("row height = %v, want %d DIP", row.Bounds.H, topicRowHeight)
	}

	// The hovered row reveals its 24 DIP ⋯ action at the row's end, whose
	// menu holds the conversation's actions.
	btn := hoverTopicRowMenuButton(t, f.tt, "First chat")
	if btn.Bounds.W != 24 || btn.Bounds.H != 24 {
		t.Errorf("hovered ⋯ action = %v, want 24×24 DIP", btn.Bounds)
	}
	if btn.Bounds.X+btn.Bounds.W > row.Bounds.X+row.Bounds.W {
		t.Errorf("⋯ action ends at %v, past its row's end %v", btn.Bounds.X+btn.Bounds.W, row.Bounds.X+row.Bounds.W)
	}
	if got := f.tt.Menu(); got != nil {
		t.Errorf("a menu opened without a click: %q", got)
	}
	// Moving the pointer off the row hides the action again.
	f.tt.MoveTo(ui.Point{X: 1, Y: 1})
	f.tt.Frame()
	if _, ok := hoveredTopicRowMenuButton(f.tt); ok {
		t.Errorf("the row's ⋯ action still shows with the pointer off every row; texts %q", f.tt.Texts())
	}

	// Selecting the conversation fills its row (checked); the other row
	// stays unfilled.
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "First chat's messages", func() bool { return f.tt.HasText("Saved answer") })
	if !topicRowNode(t, f.tt, "First chat").Checked {
		t.Errorf("the open conversation's row is not filled (checked); texts %q", f.tt.Texts())
	}
	if topicRowNode(t, f.tt, "Second chat").Checked {
		t.Errorf("a closed conversation's row is filled (checked) while First chat is open; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// hoveredTopicRowMenuButton returns the sidebar's visible ⋯ row action, the
// one a hovered conversation row shows, if any.
func hoveredTopicRowMenuButton(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleMenuButton && a.Name == topicRowMoreLabel && a.Bounds.X < SidebarWidth && !a.Bounds.Empty() {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// TestShellAgentSidebarEmptyState checks the Topics list's empty state, as
// LobeHub's EmptyNavItem draws it: a Start new topic row — the Plus glyph in
// the 28 DIP icon box and the title — in place of the list, below the search
// field; clicking it opens the agent's new chat. The navigation row of the
// same name stays above the section.
func TestShellAgentSidebarEmptyState(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the empty Topics list", func() bool {
		return hasEmptyTopicsRow(f.tt) && !f.tt.HasText("Loading conversations…")
	})
	row, _ := emptyTopicsRow(f.tt)
	if row.Disabled {
		t.Errorf("empty Topics row disabled while nothing loads: %+v", row)
	}
	if row.Bounds.H != 36 {
		t.Errorf("empty Topics row height = %v, want 36 DIP", row.Bounds.H)
	}
	if row.Bounds.X >= SidebarWidth {
		t.Errorf("empty Topics row at x=%v is not in the sidebar", row.Bounds.X)
	}
	// The navigation row of the same name sits above the section; the
	// empty-state row is below the search field.
	navRow := buttonsNamed(f.tt, "Start new topic")[0]
	field, _ := searchField(f.tt)
	if navRow.Bounds.Y >= row.Bounds.Y {
		t.Errorf("the navigation Start new topic row at y=%v is not above the empty-state row at y=%v",
			navRow.Bounds.Y, row.Bounds.Y)
	}
	if row.Bounds.Y <= field.Bounds.Y {
		t.Errorf("the empty-state row at y=%v is not below the search field at y=%v", row.Bounds.Y, field.Bounds.Y)
	}
	if f.tt.HasExactText("No conversations yet") {
		t.Errorf("the old No conversations yet text is still shown; texts %q", f.tt.Texts())
	}

	if err := f.tt.Click("Start new topic"); err != nil {
		t.Fatalf("click the empty-state Start new topic row: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the agent's new chat tab", func() bool {
		return slices.Equal(selectedChatTabNames(f.tt), []string{"Researcher"})
	})
	if got := f.sh.chatTopicId.Peek(); got != "" {
		t.Errorf("chatTopicId after the empty-state row = %q, want empty (new chat)", got)
	}
}

// TestSwitcherRecentsCap checks the agent switch popover's recent agents:
// touching an agent moves it to the front, the list keeps at most
// switcherRecentCap ids (LobeHub's SWITCHER_RECENT_CAP, 8), and the popover
// shows at most switcherRecentLimit of them (5), never the open agent.
func TestSwitcherRecentsCap(t *testing.T) {
	sh := New()
	for _, id := range []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "a10"} {
		sh.touchSwitcherRecent(id)
	}
	got := sh.agentSwitchRecents.Peek()
	want := []string{"a10", "a9", "a8", "a7", "a6", "a5", "a4", "a3"}
	if !slices.Equal(got, want) {
		t.Errorf("switcher recents after ten touches = %q, want %q", got, want)
	}
	sh.touchSwitcherRecent("a5")
	got = sh.agentSwitchRecents.Peek()
	want = []string{"a5", "a10", "a9", "a8", "a7", "a6", "a4", "a3"}
	if !slices.Equal(got, want) {
		t.Errorf("switcher recents after touching a5 again = %q, want %q", got, want)
	}
	if len(got) > switcherRecentCap {
		t.Errorf("switcher recents kept %d ids, want at most %d", len(got), switcherRecentCap)
	}
}

// TestShellAgentSidebarBackOriginPerTab checks that the agent sidebar's
// Back origin belongs to the tab, as LobeHub's backOrigin stacks are keyed
// by the Electron tab: a tab entered from the Agents directory keeps that
// origin after switching to another tab and back — Back still goes to the
// Agents directory, not to the other tab's route — and the other tab keeps
// its own origin (Home), so each tab's Back returns to where that tab's
// agent was opened from.
func TestShellAgentSidebarBackOriginPerTab(t *testing.T) {
	f := tabsFixture(t, nil)
	const alpha = "Alpha chat · Researcher"

	// Tab A: the Agents directory -> Researcher -> Alpha chat.
	openFirstTopic(t, f, "Researcher", "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", alpha)
	waitSelectedTab(t, f, "Alpha chat active", alpha)

	// Tab B from Home: the Home sidebar's agent row opens Writer, whose
	// origin is the Home page.
	newHomeTab(t, f)
	waitTabs(t, f, "the Home tab beside Alpha chat", alpha, "Home")
	waitSelectedTab(t, f, "the Home tab active", "Home")
	eventually(t, f.tt, "the Home sidebar's agent rows", func() bool {
		_, ok := sidebarAgentRowOK(f.tt, "Writer")
		return ok
	})
	wrow, _ := sidebarAgentRowOK(f.tt, "Writer")
	f.tt.ClickAt(wrow.Bounds.Center())
	eventually(t, f.tt, "Writer's chat from the Home sidebar", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Writer" && f.sh.chatAgentId == "agt-2" && f.sh.chatOpen.Peek()
	})
	waitTabs(t, f, "Writer's chat in the second tab", alpha, "Writer")
	waitSelectedTab(t, f, "Writer's tab active", "Writer")

	// Switch back to tab A (Alpha chat): its origin is still the Agents
	// directory, not the other tab's Home.
	if err := f.tt.Click(alpha); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Alpha chat active again", alpha)
	eventually(t, f.tt, "Alpha chat's messages", func() bool { return f.tt.HasText("Alpha answer") })
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the Agents directory after Back on tab A", func() bool {
		return f.sh.chatOpen != nil && !f.sh.chatOpen.Peek() && f.tt.HasExactText("Researcher")
	})
	waitTabs(t, f, "tab A turned over to the Agents directory", "Agents", "Writer")
	waitSelectedTab(t, f, "the Agents tab active", "Agents")

	// Tab B keeps its own origin: Back from Writer's chat goes Home.
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("click Writer tab: %v", err)
	}
	waitSelectedTab(t, f, "Writer's tab active again", "Writer")
	eventually(t, f.tt, "Writer's chat", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Writer"
	})
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the Home surface after Back on tab B", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt")
		return ok && !f.sh.chatOpen.Peek()
	})
	waitTabs(t, f, "tab B turned over to Home", "Agents", "Home")
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
