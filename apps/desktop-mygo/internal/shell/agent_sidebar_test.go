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
	if _, ok := tt.AccessByRole(ui.RoleButton, agentSidebarBackLabel); !ok {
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

// clickAgentSidebarBack clicks the agent sidebar header's Back button, which
// shows the Home section — LobeHub's AgentSidebar back link.
func clickAgentSidebarBack(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click(agentSidebarBackLabel); err != nil {
		t.Fatalf("click %s: %v", agentSidebarBackLabel, err)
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
// closes (Back to agents) or the section changes (Back to Home, the other
// sections), as the reference swaps its nav panel per route.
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
	if _, ok := f.tt.AccessByRole(ui.RoleButton, agentSidebarBackLabel); ok {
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

	// The header's Back button shows Home: the global sidebar, Home selected.
	clickAgentSidebarBack(t, f.tt)
	assertSection(t, f.tt, "Home")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, topicsSectionLabel); ok {
		t.Errorf("agent sidebar Topics section still shown on Home; texts %q", f.tt.Texts())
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
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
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
