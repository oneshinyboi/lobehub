package shell

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/recent"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// sidebarButtons returns the sidebar's buttons named name — the buttons whose
// box lies in the sidebar, left of the content — in tree order.
func findSidebarButtons(tt *ui.Tester, name string) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if (a.Role == ui.RoleButton || a.Role == ui.RoleToggleButton) && a.Name == name && a.Bounds.X < SidebarWidth {
			out = append(out, a)
		}
	}
	return out
}

// sidebarButton returns the sidebar's first button named name.
func findSidebarButton(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	btns := findSidebarButtons(tt, name)
	if len(btns) == 0 {
		t.Fatalf("no sidebar button %q; access %+v", name, tt.AccessAll())
	}
	return btns[0]
}

// sidebarText returns the box of the sidebar's text named name.
func sidebarText(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleText && a.Name == name && a.Bounds.X < SidebarWidth {
			return a.Bounds
		}
	}
	t.Fatalf("no sidebar text %q; texts %q", name, tt.Texts())
	return ui.Rect{}
}

// sidebarHasText reports whether the sidebar shows a text named name.
func sidebarHasText(tt *ui.Tester, name string) bool {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleText && a.Name == name && a.Bounds.X < SidebarWidth {
			return true
		}
	}
	return false
}

// sidebarRecentsHeading returns the sidebar's Recents section heading: the
// Recents section's collapse trigger button, named "Recents".
func sidebarRecentsHeading(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == "Recents" && a.Bounds.X < SidebarWidth && a.Bounds.W > 0 {
			return a.Bounds
		}
	}
	t.Fatalf("no Recents section heading in the sidebar; access %+v", tt.AccessAll())
	return ui.Rect{}
}

// sidebarShowsRecents reports whether the sidebar's Recents group is shown:
// its heading (button or text) is in the sidebar.
func sidebarShowsRecents(tt *ui.Tester) bool {
	for _, a := range tt.AccessAll() {
		if a.Name == "Recents" && a.Bounds.X < SidebarWidth && a.Bounds.W > 0 {
			return true
		}
	}
	return false
}

// sidebarHasButton reports whether the sidebar holds a button (or menu
// button) named name.
func sidebarHasButton(tt *ui.Tester, name string) bool {
	for _, a := range tt.AccessAll() {
		if (a.Role == ui.RoleButton || a.Role == ui.RoleMenuButton) && a.Name == name && a.Bounds.X < SidebarWidth && a.Bounds.W > 0 {
			return true
		}
	}
	return false
}

// inRow reports whether the box sits on the row's line: the favorite toggle
// lies beside its agent's open button, at the same height.
func inRow(row, box ui.Rect) bool {
	c := box.Center()
	return c.Y >= row.Y && c.Y <= row.Y+row.H && box.X >= row.X && box.X < SidebarWidth
}

// sidebarAgentRow returns the Agents group's open button for the agent:
// the sidebar button titled title that carries a favorite toggle.
func sidebarAgentRow(t *testing.T, tt *ui.Tester, title string) ui.AccessInfo {
	t.Helper()
	for _, a := range findSidebarButtons(tt, title) {
		for _, x := range tt.AccessAll() {
			if x.Role == ui.RoleToggleButton && inRow(a.Bounds, x.Bounds) {
				return a
			}
		}
	}
	t.Fatalf("no sidebar agent row %q with a favorite toggle; access %+v", title, tt.AccessAll())
	return ui.AccessInfo{}
}

// sidebarRowToggle returns the favorite toggle in the sidebar agent row of
// the agent titled title.
func sidebarRowToggle(t *testing.T, tt *ui.Tester, title string) ui.AccessInfo {
	t.Helper()
	row := sidebarAgentRow(t, tt, title)
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleToggleButton && inRow(row.Bounds, a.Bounds) {
			return a
		}
	}
	t.Fatalf("no favorite toggle in the sidebar row of %q", title)
	return ui.AccessInfo{}
}

// sidebarGroupRows returns the sidebar buttons titled title that lie below
// the heading named heading (and before the heading named until, when not
// empty): the rows a group lists.
func sidebarGroupRows(tt *ui.Tester, title string, heading ui.Rect, until *ui.Rect) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, a := range findSidebarButtons(tt, title) {
		if a.Bounds.Y < heading.Y {
			continue
		}
		if until != nil && a.Bounds.Y >= until.Y {
			continue
		}
		out = append(out, a)
	}
	return out
}

// contentTexts returns the texts of the window's content area — right of the
// sidebar — in tree order.
func contentTexts(tt *ui.Tester) []string {
	var out []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleText && a.Bounds.X >= SidebarWidth {
			out = append(out, a.Name)
		}
	}
	return out
}

// TestShellSidebarHeader checks the sidebar header above the sections: the
// workspace's avatar and name with its menu button, above the section list,
// the menu opens Settings and Sign out, Settings shows the Settings section
// and Sign out signs out.
func TestShellSidebarHeader(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	eventually(t, f.tt, "the workspace header", func() bool {
		return f.tt.HasExactText("Acme") && f.tt.HasExactText("Researcher")
	})
	f.tt.Frame()

	// The workspace name is in the sidebar, above the section rows, with the
	// avatar tile to its left and the menu button to its right.
	nameBox := sidebarText(t, f.tt, "Acme")
	firstSection, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Home")
	if !ok {
		t.Fatalf("no Home section row; access %+v", f.tt.AccessAll())
	}
	if nameBox.Y >= firstSection.Bounds.Y {
		t.Errorf("workspace name at y=%.1f is not above the Home row at y=%.1f", nameBox.Y, firstSection.Bounds.Y)
	}
	menu := findSidebarButton(t, f.tt, "Workspace menu")
	if menu.Bounds.Y >= firstSection.Bounds.Y {
		t.Errorf("workspace menu at y=%.1f is not above the Home row at y=%.1f", menu.Bounds.Y, firstSection.Bounds.Y)
	}
	if menu.Bounds.X <= nameBox.X {
		t.Errorf("workspace menu at x=%.1f is not after the workspace name at x=%.1f", menu.Bounds.X, nameBox.X)
	}
	// The avatar tile is drawn left of the name: a colored pixel between the
	// sidebar's edge and the name stands out from the sidebar surface.
	bg := f.tt.Image().RGBAAt(2, 2)
	avatarX, avatarY := int(nameBox.X)-14, int(nameBox.Y+nameBox.H/2)
	if got := f.tt.Image().RGBAAt(avatarX, avatarY); got == bg {
		t.Errorf("no avatar tile left of the workspace name at (%d, %d): %v is the sidebar background", avatarX, avatarY, got)
	}

	// The workspace menu offers Settings and Sign out.
	if err := f.tt.Click("Workspace menu"); err != nil {
		t.Fatalf("click Workspace menu: %v", err)
	}
	f.tt.Frame()
	menuSettings, ok := f.tt.AccessByRole(ui.RoleMenuItem, "Settings")
	if !ok {
		t.Fatalf("workspace menu has no Settings item; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleMenuItem, "Sign out"); !ok {
		t.Errorf("workspace menu has no Sign out item; texts %q", f.tt.Texts())
	}

	// Choosing Settings shows the Settings section — the settings surface
	// signed in, its Profile tab first — and closes the menu.
	f.tt.ClickAt(menuSettings.Bounds.Center())
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Profile" {
		t.Errorf("headings after choosing Settings = %q, want [Profile]", hs)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleMenuItem, "Sign out"); ok {
		t.Errorf("workspace menu still open after choosing Settings")
	}

	// Signing out from the workspace menu signs out: the workspace header is
	// gone, back to the brand, and the Settings section shows the sign-in
	// form.
	if err := f.tt.Click("Workspace menu"); err != nil {
		t.Fatalf("click Workspace menu again: %v", err)
	}
	f.tt.Frame()
	signOut, ok := f.tt.AccessByRole(ui.RoleMenuItem, "Sign out")
	if !ok {
		t.Fatalf("workspace menu has no Sign out item; texts %q", f.tt.Texts())
	}
	f.tt.ClickAt(signOut.Bounds.Center())
	eventually(t, f.tt, "signed out from the workspace menu", func() bool {
		_, ok := f.tt.Find("Sign in")
		return ok && f.svc.State().Phase == auth.SignedOut
	})
	if f.tt.HasExactText("Acme") {
		t.Errorf("workspace name kept after signing out; texts %q", f.tt.Texts())
	}
	if got := findSidebarButtons(f.tt, "Workspace menu"); len(got) != 0 {
		t.Errorf("workspace menu button kept after signing out: %+v", got)
	}
	if st := f.sess.State(); st.Status != session.Idle || st.WorkspaceName != "" || len(st.Agents) != 0 {
		t.Errorf("session state after signing out = %+v, want idle and empty", st)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarSectionIcons checks every sidebar section row shows an
// icon before its label: drawn pixels in the icon slot at the row's start, a
// gap, then the label, and a different glyph for every section.
func TestShellSidebarSectionIcons(t *testing.T) {
	tt := newTester(t)
	tt.Frame()
	img := tt.Image()
	seen := map[string]string{}
	for _, label := range labels {
		info, ok := tt.AccessByRole(ui.RoleTreeItem, label)
		if !ok {
			t.Errorf("sidebar item %q missing; texts %q", label, tt.Texts())
			continue
		}
		b := info.Bounds
		// The row's own background, sampled at its clear right end.
		bg := img.RGBAAt(int(b.X+b.W-6), int(b.Y+b.H/2))
		painted := func(x int) bool {
			for y := int(b.Y); y < int(b.Y+b.H); y++ {
				if img.RGBAAt(x, y) != bg {
					return true
				}
			}
			return false
		}
		iconSlot, gap, textStart := int(b.X)+8, int(b.X)+24, int(b.X)+32
		iconPixels := 0
		var sig []byte
		for x := iconSlot; x < iconSlot+16; x++ {
			for y := int(b.Y); y < int(b.Y+b.H); y++ {
				if img.RGBAAt(x, y) != bg {
					iconPixels++
					sig = append(sig, byte(x-iconSlot), byte(y-int(b.Y)))
				}
			}
		}
		if iconPixels == 0 {
			t.Errorf("section row %q has no icon in its icon slot x=%d..%d", label, iconSlot, iconSlot+16)
			continue
		}
		if painted(gap) && painted(gap+7) {
			t.Errorf("section row %q paints the gap between the icon and the label", label)
		}
		if !painted(textStart + 2) {
			t.Errorf("section row %q has no label text after its icon at x=%d", label, textStart)
		}
		key := string(sig)
		if other, dup := seen[key]; dup {
			t.Errorf("section rows %q and %q show the same icon", other, label)
		}
		seen[key] = label
	}
	if len(seen) != len(labels) {
		t.Errorf("section rows with distinct icons = %d, want %d", len(seen), len(labels))
	}
}

// TestShellSidebarSectionIconsSignedIn checks the section icons stay on the
// signed-in sidebar, with the workspace header and the agent groups around
// them, and the rows still switch sections.
func TestShellSidebarSectionIconsSignedIn(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Researcher") })

	for _, label := range labels {
		info, ok := f.tt.AccessByRole(ui.RoleTreeItem, label)
		if !ok {
			t.Fatalf("sidebar item %q missing; texts %q", label, f.tt.Texts())
		}
		b := info.Bounds
		bg := f.tt.Image().RGBAAt(int(b.X+b.W-6), int(b.Y+b.H/2))
		found := false
		for x := int(b.X) + 8; x < int(b.X)+24 && !found; x++ {
			for y := int(b.Y); y < int(b.Y+b.H); y++ {
				if f.tt.Image().RGBAAt(x, y) != bg {
					found = true
					break
				}
			}
		}
		if !found {
			t.Errorf("sidebar row %q shows no icon when signed in", label)
		}
	}
	if err := f.tt.Click("Library"); err != nil {
		t.Fatalf("click Library: %v", err)
	}
	f.tt.Frame()
	assertSection(t, f.tt, "Library")
	if err := f.tt.Click("Home"); err != nil {
		t.Fatalf("click Home: %v", err)
	}
	f.tt.Frame()
	assertSection(t, f.tt, "Home")
}

// TestShellSidebarGroups checks the Favorites / Agents / Recents area: the
// Agents group lists the loaded agents in server order with each one's
// favorite toggle, Favorites and Recents stay hidden while empty as LobeHub
// hides them, the empty agents state shows, and the sidebar reloads the list
// with the workspace and agents load.
func TestShellSidebarGroups(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-b", "Writer", "openai", "gpt-4o", ""),
			chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""),
		)
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents to load", func() bool {
		return f.tt.HasExactText("Writer") && f.tt.HasExactText("Researcher") &&
			f.sh.recentsStatus.Peek() == recent.Ready
	})
	f.tt.Frame()

	// The Agents group heading in the sidebar, then the agents in server
	// order, each with its favorite toggle.
	heading := sidebarText(t, f.tt, "Agents")
	writer := sidebarAgentRow(t, f.tt, "Writer")
	researcher := sidebarAgentRow(t, f.tt, "Researcher")
	if writer.Bounds.Y >= researcher.Bounds.Y {
		t.Errorf("sidebar agents not in server order: Writer at y=%.1f, Researcher at y=%.1f", writer.Bounds.Y, researcher.Bounds.Y)
	}
	if heading.Y >= writer.Bounds.Y {
		t.Errorf("Agents heading at y=%.1f is not above the first agent row at y=%.1f", heading.Y, writer.Bounds.Y)
	}
	if got := sidebarRowToggle(t, f.tt, "Writer").Name; got != "Add to favorites" {
		t.Errorf("favorite toggle of Writer = %q, want Add to favorites", got)
	}

	// Favorites and Recents hold nothing yet, so — as LobeHub hides its
	// empty Favorites and Recents sections — they are not shown.
	if sidebarShowsRecents(f.tt) {
		t.Errorf("Recents heading shown while the group is empty; texts %q", f.tt.Texts())
	}
	if sidebarHasText(f.tt, "Favorites") {
		t.Errorf("Favorites heading shown while the group is empty; texts %q", f.tt.Texts())
	}

	// The sidebar reloads with the workspace and agents load: Reload reads
	// the agent list again and the sidebar lists what the server answers.
	f.stub.SetAgents(
		chatAgent("agt-c", "Coder", "openai", "gpt-4o", ""),
		chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""),
	)
	clickChromeButton(t, f.tt, "Reload")
	eventually(t, f.tt, "the reloaded sidebar agents", func() bool {
		return len(findSidebarButtons(f.tt, "Coder")) == 1 && len(findSidebarButtons(f.tt, "Writer")) == 0
	})
	if len(findSidebarButtons(f.tt, "Researcher")) != 1 {
		t.Errorf("Researcher rows in the sidebar after Reload = %d, want 1", len(findSidebarButtons(f.tt, "Researcher")))
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarGroupsEmpty checks the agents group's empty state: signed
// in with no agents, the Agents heading shows "No agents yet", with no
// Favorites or Recents heading and no agent rows.
func TestShellSidebarGroupsEmpty(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	})
	eventually(t, f.tt, "the empty state", func() bool {
		return f.tt.HasExactText("No agents yet") && f.tt.HasExactText("Acme") &&
			f.sh.recentsStatus.Peek() == recent.Ready
	})
	f.tt.Frame()
	if !sidebarHasText(f.tt, "Agents") {
		t.Errorf("Agents heading missing in the sidebar; texts %q", f.tt.Texts())
	}
	if !sidebarHasText(f.tt, "No agents yet") {
		t.Errorf("empty state No agents yet missing in the sidebar; texts %q", f.tt.Texts())
	}
	if sidebarShowsRecents(f.tt) {
		t.Errorf("Recents heading shown with no agents; texts %q", f.tt.Texts())
	}
	if sidebarHasText(f.tt, "Favorites") {
		t.Errorf("Favorites heading shown with no agents; texts %q", f.tt.Texts())
	}
}

// TestShellSidebarAgentOpensChat checks choosing an agent in the sidebar
// opens its chat — from any section — and switches to the Agents section.
func TestShellSidebarAgentOpensChat(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-a", "Researcher", "openai", "gpt-4o", "You are helpful."),
			chatAgent("agt-b", "Writer", "openai", "gpt-4o", ""),
		)
	})
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	f.tt.Frame()

	// Choosing Researcher in the sidebar opens its chat, from Settings.
	row := sidebarAgentRow(t, f.tt, "Researcher")
	f.tt.ClickAt(row.Bounds.Center())
	eventually(t, f.tt, "Researcher's chat opened from the sidebar", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Researcher" && f.tt.HasExactText("Send")
	})
	// The chat's sidebar is the agent's own sidebar.
	assertAgentSidebar(t, f.tt)
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok {
		t.Errorf("chat composer missing after choosing an agent in the sidebar; texts %q", f.tt.Texts())
	}

	// The agent header's switch lists the workspace's agents: choosing
	// Writer opens its chat too.
	trigger := findSidebarButton(t, f.tt, "Researcher")
	f.tt.ClickAt(trigger.Bounds.Center())
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleList, agentSwitchListLabel); !ok {
		t.Fatalf("agent switch popover missing; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("pick Writer in the agent switch: %v", err)
	}
	eventually(t, f.tt, "Writer's chat opened from the agent switch", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Writer"
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarRecentsFollowServerList checks the Recents group lists the
// account's recent chats and pages from recent.getAll — not the agents that
// were opened — and follows the server list on Reload: rows the server adds
// appear, rows it drops leave, and an empty list hides the whole group.
func TestShellSidebarRecentsFollowServerList(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""),
			chatAgent("agt-b", "Writer", "openai", "gpt-4o", ""),
		)
		s.SetRecents(
			sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "Planning chat", AgentId: "agt-a"},
		)
	})
	eventually(t, f.tt, "the first recent row", func() bool { return sidebarHasButton(f.tt, "Planning chat") })
	f.tt.Frame()

	// Opening an agent's chat does not add the agent to Recents: the group
	// lists the server's topics and pages. The chat's sidebar is the agent's
	// own; its Back button shows Home, where the global sidebar is back.
	f.tt.ClickAt(sidebarAgentRow(t, f.tt, "Writer").Bounds.Center())
	eventually(t, f.tt, "Writer's chat", func() bool { return headingName(f.tt) == "Writer" })
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the Recents group after returning Home", func() bool { return sidebarShowsRecents(f.tt) })
	recents := sidebarRecentsHeading(t, f.tt)
	for _, name := range []string{"Writer", "Researcher"} {
		if rows := sidebarGroupRows(f.tt, name, recents, nil); len(rows) != 0 {
			t.Errorf("agent %q listed under Recents: %+v", name, rows)
		}
	}
	if rows := sidebarGroupRows(f.tt, "Planning chat", recents, nil); len(rows) != 1 {
		t.Errorf("Planning chat rows under Recents = %d, want 1", len(rows))
	}

	// The server answers a new list: Reload shows the new row and drops the
	// old one.
	f.stub.SetRecents(
		sessiontest.RecentItem{Id: "tpc-2", Type: "topic", Title: "Second chat", AgentId: "agt-b"},
		sessiontest.RecentItem{Id: "doc-1", Type: "document", Title: "Design notes"},
	)
	clickChromeButton(t, f.tt, "Reload")
	eventually(t, f.tt, "the reloaded recents", func() bool {
		return sidebarHasButton(f.tt, "Second chat") && sidebarHasButton(f.tt, "Design notes") &&
			!sidebarHasButton(f.tt, "Planning chat")
	})

	// An empty list hides the whole group, heading included.
	f.stub.SetRecents()
	clickChromeButton(t, f.tt, "Reload")
	eventually(t, f.tt, "the empty Recents group hidden", func() bool {
		return !sidebarShowsRecents(f.tt) && !sidebarHasButton(f.tt, "Second chat")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarFavorites checks the Favorites group: starring an agent
// from its Agents row adds it to Favorites above the Agents group, the
// Favorites row opens the agent's chat, and unstarring it hides the empty
// Favorites group again.
func TestShellSidebarFavorites(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""),
			chatAgent("agt-b", "Writer", "openai", "gpt-4o", ""),
		)
	})
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Researcher") })

	// Starring Researcher adds the Favorites group above the Agents group.
	toggle := sidebarRowToggle(t, f.tt, "Researcher")
	if toggle.Checked {
		t.Errorf("favorite toggle of Researcher checked before starring")
	}
	f.tt.ClickAt(toggle.Bounds.Center())
	eventually(t, f.tt, "the Favorites group", func() bool { return sidebarHasText(f.tt, "Favorites") })
	f.tt.Frame()
	favorites := sidebarText(t, f.tt, "Favorites")
	agentsHeading := sidebarText(t, f.tt, "Agents")
	if favorites.Y >= agentsHeading.Y {
		t.Errorf("Favorites heading at y=%.1f is not above the Agents heading at y=%.1f", favorites.Y, agentsHeading.Y)
	}
	if rows := sidebarGroupRows(f.tt, "Researcher", favorites, &agentsHeading); len(rows) != 1 {
		t.Errorf("Researcher rows under Favorites = %d, want 1; access %+v", len(rows), f.tt.AccessAll())
	}
	if rows := sidebarGroupRows(f.tt, "Writer", favorites, &agentsHeading); len(rows) != 0 {
		t.Errorf("unstarred Writer listed under Favorites: %+v", rows)
	}
	toggle = sidebarRowToggle(t, f.tt, "Researcher")
	if toggle.Name != "Remove from favorites" || !toggle.Checked {
		t.Errorf("favorite toggle of the starred agent = %+v, want Remove from favorites and checked", toggle)
	}

	// The Favorites row opens the agent's chat; the chat's sidebar is the
	// agent's own, and its Back button brings the global sidebar back.
	starred := sidebarGroupRows(f.tt, "Researcher", favorites, &agentsHeading)[0]
	f.tt.ClickAt(starred.Bounds.Center())
	eventually(t, f.tt, "Researcher's chat opened from Favorites", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Researcher"
	})
	assertAgentSidebar(t, f.tt)
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the Favorites group back after Home", func() bool { return sidebarHasText(f.tt, "Favorites") })

	// Unstarring it empties the group, so — as LobeHub shows empty
	// favorites — the Favorites heading is gone.
	toggle = sidebarRowToggle(t, f.tt, "Researcher")
	f.tt.ClickAt(toggle.Bounds.Center())
	eventually(t, f.tt, "the Favorites group gone", func() bool {
		return !sidebarHasText(f.tt, "Favorites")
	})
	if rows := sidebarGroupRows(f.tt, "Researcher", favorites, &agentsHeading); len(rows) != 0 && sidebarHasText(f.tt, "Favorites") {
		t.Errorf("Favorites rows left after unstarring: %+v", rows)
	}
	if toggle = sidebarRowToggle(t, f.tt, "Researcher"); toggle.Name != "Add to favorites" || toggle.Checked {
		t.Errorf("favorite toggle after unstarring = %+v, want Add to favorites and unchecked", toggle)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarSignOutClearsGroups checks signing out through the
// Settings section (as before) clears the sidebar's Favorites group, its
// Recents rows and its agent rows, and signing in again loads the Agents
// group and the account's Recents afresh with no starred agents.
func TestShellSidebarSignOutClearsGroups(t *testing.T) {
	f := newSignInFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""))
		s.SetRecents(
			sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "Planning chat", AgentId: "agt-a"},
		)
	})
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	eventually(t, f.tt, "signed in", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents and recents after sign-in", func() bool {
		return f.tt.HasExactText("Researcher") && sidebarHasButton(f.tt, "Planning chat")
	})
	f.tt.Frame()

	// Star Researcher: Favorites lists it while Recents lists the server's
	// recent rows.
	toggle := sidebarRowToggle(t, f.tt, "Researcher")
	f.tt.ClickAt(toggle.Bounds.Center())
	eventually(t, f.tt, "Favorites and Recents", func() bool {
		return sidebarHasText(f.tt, "Favorites") && sidebarShowsRecents(f.tt)
	})

	// Sign out through the Settings section, as before.
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if err := f.tt.Click("Sign out"); err != nil {
		t.Fatalf("click Sign out: %v", err)
	}
	eventually(t, f.tt, "signed out", func() bool {
		_, ok := f.tt.Find("Sign in")
		return ok && !f.tt.HasText("Signed in to ")
	})
	for _, gone := range []string{"Favorites", "Agents"} {
		if sidebarHasText(f.tt, gone) {
			t.Errorf("%s group still shown in the sidebar after signing out; texts %q", gone, f.tt.Texts())
		}
	}
	if sidebarShowsRecents(f.tt) {
		t.Errorf("Recents group still shown in the sidebar after signing out; texts %q", f.tt.Texts())
	}
	if len(findSidebarButtons(f.tt, "Researcher")) != 0 {
		t.Errorf("agent row kept in the sidebar after signing out")
	}
	if len(f.sh.sidebarFavorites.Peek()) != 0 || len(f.sh.recentsItems.Peek()) != 0 || f.sh.recentsStatus.Peek() != recent.Idle {
		t.Errorf("sidebar state after signing out: favorites %q, recents %q (%q), want empty",
			f.sh.sidebarFavorites.Peek(), f.sh.recentsItems.Peek(), f.sh.recentsStatus.Peek())
	}

	// Signing in again loads the Agents group and the account's Recents with
	// no starred agents.
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in again: %v", err)
	}
	eventually(t, f.tt, "signed in again", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents again: %v", err)
	}
	eventually(t, f.tt, "the agents and recents again", func() bool {
		return f.tt.HasExactText("Researcher") && sidebarHasButton(f.tt, "Planning chat")
	})
	f.tt.Frame()
	if sidebarAgentRow(t, f.tt, "Researcher").Bounds.W == 0 {
		t.Errorf("Researcher row missing from the Agents group after signing in again")
	}
	if sidebarHasText(f.tt, "Favorites") {
		t.Errorf("Favorites heading shown after signing in again; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarFooter checks the sidebar footer: the Help and Settings
// entries at the bottom of the sidebar, below the section list, reachable
// without scrolling the sections — even with more agents than fit — the
// Settings entry shows the Settings section, and the Help entry's menu holds
// Settings and Sign out, which signs out.
func TestShellSidebarFooter(t *testing.T) {
	agents := make([]sessiontest.Agent, 0, 30)
	for i := 0; i < 30; i++ {
		agents = append(agents, chatAgent(fmt.Sprintf("agt-%02d", i+1), fmt.Sprintf("Agent %02d", i+1), "openai", "gpt-4o", ""))
	}
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(agents...)
	})
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Agent 01") })
	f.tt.Frame()

	help := findSidebarButton(t, f.tt, "Help")
	settings := findSidebarButton(t, f.tt, "Settings")
	lastSection, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Settings")
	if !ok {
		t.Fatalf("no Settings section row; access %+v", f.tt.AccessAll())
	}
	if help.Bounds.Y <= lastSection.Bounds.Y || settings.Bounds.Y <= lastSection.Bounds.Y {
		t.Errorf("footer (Help at y=%.1f, Settings at y=%.1f) not below the Settings section row at y=%.1f",
			help.Bounds.Y, settings.Bounds.Y, lastSection.Bounds.Y)
	}
	for _, b := range []ui.AccessInfo{help, settings} {
		if b.Bounds.W <= 0 || b.Bounds.H <= 0 {
			t.Errorf("footer button %q is not shown: %+v", b.Name, b.Bounds)
		}
		if b.Bounds.Y+b.Bounds.H > 800 {
			t.Errorf("footer button %q at y=%.1f+%.1f hangs below the 800 DIP window", b.Name, b.Bounds.Y, b.Bounds.H)
		}
		if b.Bounds.Y < 700 {
			t.Errorf("footer button %q at y=%.1f is not at the bottom of the 800 DIP window", b.Name, b.Bounds.Y)
		}
	}
	// The 30 agents overflow the scrolling middle: the last agent row is
	// scrolled out of sight while the section rows stay at the top and the
	// footer, outside the scroll, stays reachable without scrolling.
	home, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Home")
	if !ok {
		t.Fatalf("no Home section row; access %+v", f.tt.AccessAll())
	}
	if home.Bounds.Y > 120 {
		t.Errorf("Home row at y=%.1f is not at the top of the sidebar below the header", home.Bounds.Y)
	}
	firstAgent := findSidebarButton(t, f.tt, "Agent 01")
	if firstAgent.Bounds.Y <= home.Bounds.Y || firstAgent.Bounds.Y >= help.Bounds.Y {
		t.Errorf("Agent 01 row at y=%.1f is not between the sections (y=%.1f) and the footer (y=%.1f)", firstAgent.Bounds.Y, home.Bounds.Y, help.Bounds.Y)
	}
	var lastAgent ui.AccessInfo
	for _, a := range findSidebarButtons(f.tt, "Agent 30") {
		lastAgent = a
	}
	if lastAgent.Bounds.H > 0 && lastAgent.Bounds.W > 0 {
		t.Errorf("Agent 30 row still shows at %+v with 30 agents in the middle scroll", lastAgent.Bounds)
	}

	// The Settings entry shows the Settings section without scrolling: the
	// settings surface opens on its Profile tab.
	f.tt.ClickAt(settings.Bounds.Center())
	eventually(t, f.tt, "the Settings section from the footer", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Profile"
	})

	// The Help entry opens the account menu: Settings and Sign out.
	if err := f.tt.Click("Help"); err != nil {
		t.Fatalf("click Help: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleMenuItem, "Settings"); !ok {
		t.Errorf("Help menu has no Settings item; texts %q", f.tt.Texts())
	}
	signOut, ok := f.tt.AccessByRole(ui.RoleMenuItem, "Sign out")
	if !ok {
		t.Fatalf("Help menu has no Sign out item; texts %q", f.tt.Texts())
	}
	f.tt.ClickAt(signOut.Bounds.Center())
	eventually(t, f.tt, "signed out from the Help menu", func() bool {
		_, ok := f.tt.Find("Sign in")
		return ok && !f.tt.HasText("Signed in to ")
	})
	if sidebarShowsRecents(f.tt) || sidebarHasText(f.tt, "Favorites") {
		t.Errorf("sidebar groups kept after signing out; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSidebarFooterSignedOut checks the footer's Help entry while signed
// out offers Sign in and Settings, and the Settings entry still shows the
// sign-in form.
func TestShellSidebarFooterSignedOut(t *testing.T) {
	f := newSignInFixture(t, nil)
	f.tt.Frame()

	if help := findSidebarButton(t, f.tt, "Help"); help.Bounds.Y < 700 {
		t.Errorf("Help entry at y=%.1f is not at the bottom of the sidebar", help.Bounds.Y)
	}
	// No sidebar groups while signed out.
	for _, hidden := range []string{"Favorites", "Agents"} {
		if sidebarHasText(f.tt, hidden) {
			t.Errorf("%s group heading shown while signed out; texts %q", hidden, f.tt.Texts())
		}
	}
	if sidebarShowsRecents(f.tt) {
		t.Errorf("Recents group heading shown while signed out; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Help"); err != nil {
		t.Fatalf("click Help: %v", err)
	}
	f.tt.Frame()
	signIn, ok := f.tt.AccessByRole(ui.RoleMenuItem, "Sign in")
	if !ok {
		t.Fatalf("Help menu has no Sign in item while signed out; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleMenuItem, "Sign out"); ok {
		t.Errorf("Help menu offers Sign out while signed out; texts %q", f.tt.Texts())
	}
	f.tt.ClickAt(signIn.Bounds.Center())
	eventually(t, f.tt, "the Settings section from the Help menu", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Settings"
	})
	if _, ok := f.tt.Find("Sign in"); !ok {
		t.Errorf("Sign in button missing in the Settings section; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
