package shell

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// titleBarBounds returns the title bar row's box: the banner element the
// window shows across its top.
func titleBarBounds(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleBanner {
			return a.Bounds
		}
	}
	t.Fatalf("no title bar row in the window; access %+v", tt.AccessAll())
	return ui.Rect{}
}

// inBox reports whether inner's center lies inside outer.
func inBox(outer, inner ui.Rect) bool {
	c := inner.Center()
	return c.X >= outer.X && c.X <= outer.X+outer.W && c.Y >= outer.Y && c.Y <= outer.Y+outer.H
}

// chromeButton returns the title bar's button named name — the window's
// control of that name, not the working panel browser's own Back, Forward
// or Reload in the conversation.
func chromeButton(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	bar := titleBarBounds(t, tt)
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == name && inBox(bar, a.Bounds) {
			return a
		}
	}
	t.Fatalf("no title bar button named %q; access %+v", name, tt.AccessAll())
	return ui.AccessInfo{}
}

// clickChromeButton clicks the title bar's button named name, failing when
// it is disabled.
func clickChromeButton(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	b := chromeButton(t, tt, name)
	if b.Disabled {
		t.Fatalf("title bar button %q is disabled", name)
	}
	tt.ClickAt(b.Bounds.Center())
	tt.Frame()
}

// pressReload presses the key LobeHub's application menu gives Reload
// (CmdOrCtrl+R): the title bar carries no Reload button.
func pressReload(t *testing.T, tt *ui.Tester) {
	t.Helper()
	tt.Key(ui.Cmd, ui.KeyR)
	tt.Frame()
}

// titleBarAccess returns the accessible elements inside the title bar row
// (the banner), in tree order.
func titleBarAccess(tt *ui.Tester) []ui.AccessInfo {
	all := tt.AccessAll()
	var bar ui.Rect
	found := false
	for _, a := range all {
		if a.Role == ui.RoleBanner {
			bar, found = a.Bounds, true
			break
		}
	}
	if !found {
		return nil
	}
	var out []ui.AccessInfo
	for _, a := range all {
		if inBox(bar, a.Bounds) && a.Bounds.W > 0 && a.Bounds.H > 0 {
			out = append(out, a)
		}
	}
	return out
}

// headingBoundsOf returns the box of the window's heading named name.
func headingBoundsOf(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleHeading && a.Name == name {
			return a.Bounds
		}
	}
	t.Fatalf("no heading %q; texts %q", name, tt.Texts())
	return ui.Rect{}
}

// headingName returns the window's heading text, "" when it shows none or
// more than one heading.
func headingName(tt *ui.Tester) string {
	hs := headings(tt)
	if len(hs) != 1 {
		return ""
	}
	return hs[0]
}

// TestShellTitleBarRow checks the title bar as LobeHub's Electron TitleBar
// lays it out on Linux: a 38 DIP row across the top of the window, above the
// sidebar and the content, with NavigationBar at its left — Back, Forward
// and the RecentlyViewed Clock, grouped at the right end of the room above
// the sidebar — the tab strip after them, and at the right the connection
// status icon, a divider and the WinControl window buttons (minimize,
// maximize, close). There is no brand, Reload or zoom control in the row.
func TestShellTitleBarRow(t *testing.T) {
	tt := newTester(t)

	bar := titleBarBounds(t, tt)
	if bar.H != TitleBarHeight {
		t.Errorf("title bar height = %v, want %d DIPs", bar.H, TitleBarHeight)
	}
	if bar.Y != 0 || bar.X != 0 {
		t.Errorf("title bar at (%v, %v), want at the top-left of the window", bar.X, bar.Y)
	}
	if bar.W != 1280 {
		t.Errorf("title bar width = %v, want the window's 1280", bar.W)
	}

	// NavigationBar: Back, Forward and the Clock, 2 DIPs apart, 24 DIP
	// squares inside the room above the sidebar and held to its right end
	// (8 DIPs in from titleBarNavWidth).
	back := chromeButton(t, tt, titleBarBackLabel)
	forward := chromeButton(t, tt, titleBarForwardLabel)
	clock := chromeButton(t, tt, titleBarClockLabel)
	last := float32(-1)
	for _, b := range []ui.AccessInfo{back, forward, clock} {
		if b.Bounds.X+b.Bounds.W > titleBarNavWidth {
			t.Errorf("%s at x=%v..%v lies outside the navigation area's %d DIPs", b.Name, b.Bounds.X, b.Bounds.X+b.Bounds.W, titleBarNavWidth)
		}
		if b.Bounds.X <= last {
			t.Errorf("%s at x=%v is not after the control before it (x=%v)", b.Name, b.Bounds.X, last)
		}
		if b.Bounds.W != titleBarButtonSize || b.Bounds.H != titleBarButtonSize {
			t.Errorf("%s is %vx%v, want the %d DIP title bar control", b.Name, b.Bounds.W, b.Bounds.H, titleBarButtonSize)
		}
		last = b.Bounds.X
	}
	if want := float32(titleBarNavWidth - titleBarNavGap); clock.Bounds.X+clock.Bounds.W != want {
		t.Errorf("the Clock control ends at x=%v, want the navigation area's right end %v", clock.Bounds.X+clock.Bounds.W, want)
	}
	if d := forward.Bounds.X - (back.Bounds.X + back.Bounds.W); d != titleBarNavIconGap {
		t.Errorf("Back and Forward %v DIPs apart, want %d", d, titleBarNavIconGap)
	}

	// The right cluster, after the tab strip: the connection status icon,
	// the divider and the three window buttons, at the bar's right end.
	status := chromeButton(t, tt, statusLocalLabel)
	minimize := chromeButton(t, tt, windowMinimizeLabel)
	maximize := chromeButton(t, tt, windowMaximizeLabel)
	closeBtn := chromeButton(t, tt, windowCloseLabel)
	if status.Bounds.X <= clock.Bounds.X+clock.Bounds.W {
		t.Errorf("status icon at x=%v is not after the navigation controls", status.Bounds.X)
	}
	if status.Bounds.W != titleBarButtonSize || status.Bounds.H != titleBarButtonSize {
		t.Errorf("status icon is %vx%v, want the %d DIP title bar control", status.Bounds.W, status.Bounds.H, titleBarButtonSize)
	}
	last = status.Bounds.X
	for _, b := range []ui.AccessInfo{minimize, maximize, closeBtn} {
		if b.Bounds.X <= last {
			t.Errorf("%s at x=%v is not after the control before it (x=%v)", b.Name, b.Bounds.X, last)
		}
		if b.Bounds.W != windowButtonSize || b.Bounds.H != windowButtonSize {
			t.Errorf("%s is %vx%v, want the %d DIP window button", b.Name, b.Bounds.W, b.Bounds.H, windowButtonSize)
		}
		last = b.Bounds.X
	}
	if want := bar.W - titleBarPaddingRight; closeBtn.Bounds.X+closeBtn.Bounds.W != want {
		t.Errorf("the Close window button ends at x=%v, want the bar's inner right edge %v", closeBtn.Bounds.X+closeBtn.Bounds.W, want)
	}
	for _, pair := range [][2]ui.AccessInfo{{minimize, maximize}, {maximize, closeBtn}} {
		if gap := pair[1].Bounds.X - (pair[0].Bounds.X + pair[0].Bounds.W); gap != windowButtonGap {
			t.Errorf("%s is %v DIPs after %s, want %d", pair[1].Name, gap, pair[0].Name, windowButtonGap)
		}
	}

	// Back and Forward are disabled: nothing to go back or forward to yet.
	// Every other control is enabled.
	if !back.Disabled {
		t.Errorf("Back enabled with no view behind the initial one")
	}
	if !forward.Disabled {
		t.Errorf("Forward enabled with no view ahead of the initial one")
	}
	for _, b := range []ui.AccessInfo{clock, status, minimize, maximize, closeBtn} {
		if b.Disabled {
			t.Errorf("%s disabled", b.Name)
		}
	}

	// The row carries no brand text, no Reload and no zoom controls —
	// LobeHub's title bar has none of them.
	var texts []string
	for _, a := range titleBarAccess(tt) {
		if a.Role == ui.RoleText || a.Role == ui.RoleButton {
			texts = append(texts, a.Name)
		}
	}
	for _, unwanted := range []string{Brand, "Reload", "Zoom in", "Zoom out", "100%"} {
		if slices.Contains(texts, unwanted) {
			t.Errorf("title bar shows %q; texts %q", unwanted, texts)
		}
	}

	// The row stands above the sidebar and the content.
	if tree, ok := tt.AccessByRole(ui.RoleTree, "Sections"); !ok {
		t.Errorf("sidebar missing; access %+v", tt.AccessAll())
	} else if tree.Bounds.Y != bar.H {
		t.Errorf("sidebar at y=%v, want it under the title bar at y=%v", tree.Bounds.Y, bar.H)
	}
	if h := headingBoundsOf(t, tt, guestHomeHeading()); h.Y < bar.H {
		t.Errorf("content heading at y=%v is not under the title bar at y=%v", h.Y, bar.H)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTitleBarCarriesChatTabs checks the window's tab strip sits in
// the window's title bar on every screen, as LobeHub's TabBar sits in its
// TitleBar: the strip and its New tab button lie inside the title bar on
// Home, on the Agents directory and over a conversation, the strip stands
// above the conversation header (the heading and its topic menu and working
// panel controls, which lie below the title bar), a tab clicked in the
// title bar switches the window to that tab's route, and the strip stays
// there when the chat view is left.
func TestShellTitleBarCarriesChatTabs(t *testing.T) {
	f := tabsFixture(t, nil)
	// At boot the Home tab shows in the title bar.
	bar := titleBarBounds(t, f.tt)
	if strip, ok := tabStrip(f.tt); !ok {
		t.Fatalf("tab strip missing on Home; texts %q", f.tt.Texts())
	} else if !inBox(bar, strip.Bounds) {
		t.Errorf("tab strip %+v on Home is not inside the title bar %+v", strip.Bounds, bar)
	}
	waitTabs(t, f, "the Home tab at start", "Home")

	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	bar = titleBarBounds(t, f.tt)
	strip, ok := tabStrip(f.tt)
	if !ok {
		t.Fatalf("tab strip missing in the open chat; texts %q", f.tt.Texts())
	}
	if strip.Bounds.X < bar.X || strip.Bounds.Y < bar.Y ||
		strip.Bounds.X+strip.Bounds.W > bar.X+bar.W || strip.Bounds.Y+strip.Bounds.H > bar.Y+bar.H {
		t.Errorf("tab strip %+v is not inside the title bar %+v", strip.Bounds, bar)
	}
	// The strip fills the room LobeHub's TitleBar leaves it: after
	// NavigationBar at the left and before the right cluster.
	if strip.Bounds.X != titleBarNavWidth {
		t.Errorf("tab strip starts at x=%.1f, want %d DIPs in (after NavigationBar)", strip.Bounds.X, titleBarNavWidth)
	}
	status := chromeButton(t, f.tt, statusCloudLabel).Bounds
	if strip.Bounds.X+strip.Bounds.W > status.X {
		t.Errorf("tab strip ends at %.1f, past the right cluster's status icon at %.1f", strip.Bounds.X+strip.Bounds.W, status.X)
	}
	add, ok := f.tt.AccessByRole(ui.RoleButton, "New tab")
	if !ok {
		t.Fatalf("New tab button missing; texts %q", f.tt.Texts())
	}
	if !inBox(bar, add.Bounds) {
		t.Errorf("New tab button %+v is not inside the title bar %+v", add.Bounds, bar)
	}

	// Opening a conversation puts its route in the active tab, titled by the
	// conversation and the agent, in the title-bar strip above the
	// conversation header: the heading, the topic menu button and the
	// working panel controls all lie below the title bar.
	clickConversationRow(t, f.tt, "Alpha chat")
	const alpha = "Alpha chat · Researcher"
	eventually(t, f.tt, "Alpha chat's messages in its tab", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	tab, ok := tabBounds(f.tt)[alpha]
	if !ok {
		t.Fatalf("no tab titled Alpha chat; tabs %q", chatTabNames(f.tt))
	}
	if !inBox(bar, tab) {
		t.Errorf("chat tab %+v is not inside the title bar %+v", tab, bar)
	}
	heading, ok := f.tt.AccessByRole(ui.RoleHeading, "Alpha chat")
	if !ok {
		t.Fatalf("conversation header heading missing; texts %q", f.tt.Texts())
	}
	if heading.Bounds.Y < bar.Y+bar.H {
		t.Errorf("conversation header heading at y=%.1f is not below the title bar's bottom %.1f",
			heading.Bounds.Y, bar.Y+bar.H)
	}
	if tab.Y+tab.H > heading.Bounds.Y {
		t.Errorf("tab at y=%.1f is not above the conversation header at y=%.1f", tab.Y, heading.Bounds.Y)
	}
	for _, name := range []string{"More actions", "Overview", "Working panel"} {
		a, ok := f.tt.AccessByRole(ui.RoleButton, name)
		if !ok {
			t.Fatalf("%s control missing; texts %q", name, f.tt.Texts())
		}
		if a.Bounds.Y < bar.Y+bar.H {
			t.Errorf("%s control at y=%.1f is not below the title bar's bottom %.1f",
				name, a.Bounds.Y, bar.Y+bar.H)
		}
	}

	// A second tab on Beta chat; a tab clicked in the title bar switches the
	// window to its route.
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	const beta = "Beta chat · Researcher"
	waitTabs(t, f, "Alpha and Beta chat tabs in the title bar", alpha, beta)
	waitSelectedTab(t, f, "Beta chat active", beta)
	if err := f.tt.Click(alpha); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Alpha chat active from its title bar tab", alpha)
	eventually(t, f.tt, "Alpha chat's messages after the switch", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})

	// Leaving the chat view for the Agents directory keeps the strip in the
	// title bar: the active tab takes the directory's route and title.
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the Agents directory after Back", func() bool {
		return f.sh.chatOpen != nil && !f.sh.chatOpen.Peek() && f.tt.HasExactText("Researcher")
	})
	waitTabs(t, f, "the active tab on the Agents directory", "Agents", beta)
	waitSelectedTab(t, f, "the Agents tab active", "Agents")
	if strip, ok := tabStrip(f.tt); !ok || !inBox(titleBarBounds(t, f.tt), strip.Bounds) {
		t.Errorf("tab strip missing from the title bar on the Agents directory; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New tab"); !ok {
		t.Errorf("New tab button missing on the Agents directory; texts %q", f.tt.Texts())
	}

	// The Beta chat tab still shows its conversation, and closing the chat
	// ("Back to agents") keeps the strip with the directory's route in it.
	if err := f.tt.Click(beta); err != nil {
		t.Fatalf("click Beta chat tab: %v", err)
	}
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	f.tt.Frame()
	waitTabs(t, f, "the Beta tab turned over to the Agents directory", "Agents", "Agents")
	if _, ok := tabStrip(f.tt); !ok {
		t.Errorf("tab strip missing from the title bar after closing the chat")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChromeHistory checks the title bar's Back and Forward over the
// app's view history: switching sections records views, Back returns to
// the previous one and Forward to the next, each is disabled when there is
// no entry in its direction, and a new navigation after going back
// discards the views ahead.
func TestShellChromeHistory(t *testing.T) {
	tt := newTester(t)
	assertSection(t, tt, "Home")

	if err := tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	tt.Frame()
	assertSection(t, tt, "Agents")
	if chromeButton(t, tt, "Back").Disabled {
		t.Errorf("Back disabled after switching to Agents, want it enabled")
	}
	if !chromeButton(t, tt, "Forward").Disabled {
		t.Errorf("Forward enabled at the newest view, want it disabled")
	}

	if err := tt.Click("Library"); err != nil {
		t.Fatalf("click Library: %v", err)
	}
	tt.Frame()
	assertSection(t, tt, "Library")

	clickChromeButton(t, tt, "Back")
	assertSection(t, tt, "Agents")
	if chromeButton(t, tt, "Back").Disabled {
		t.Errorf("Back disabled on the middle view, want it enabled")
	}
	if chromeButton(t, tt, "Forward").Disabled {
		t.Errorf("Forward disabled after going back, want it enabled")
	}

	clickChromeButton(t, tt, "Forward")
	assertSection(t, tt, "Library")
	if !chromeButton(t, tt, "Forward").Disabled {
		t.Errorf("Forward enabled at the newest view, want it disabled")
	}

	// Going back and then making a new navigation discards what was ahead:
	// Library is gone and Forward stays disabled.
	clickChromeButton(t, tt, "Back")
	assertSection(t, tt, "Agents")
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	tt.Frame()
	assertSection(t, tt, "Settings")
	if !chromeButton(t, tt, "Forward").Disabled {
		t.Errorf("Forward enabled after a new navigation replaced the views ahead")
	}
	clickChromeButton(t, tt, "Back")
	assertSection(t, tt, "Agents")
	clickChromeButton(t, tt, "Back")
	assertSection(t, tt, "Home")
	if !chromeButton(t, tt, "Back").Disabled {
		t.Errorf("Back enabled at the first view, want it disabled")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChromeChatHistory checks the view history across a chat: each
// tab keeps its own history of the views it has shown — entering an agent,
// opening a conversation and opening a new tab are views of the tab they
// happen in — and Back and Forward walk the active tab's history again.
func TestShellChromeChatHistory(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	// Entering an agent is a view: the chat open on that agent's new chat.
	if f.sh.chatAgentId != "agt-1" {
		t.Fatalf("open agent = %q, want agt-1", f.sh.chatAgentId)
	}
	// Selecting a conversation navigates the active tab to its route.
	clickConversationRow(t, f.tt, "Alpha chat")
	const alpha = "Alpha chat · Researcher"
	eventually(t, f.tt, "Alpha chat's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	waitTabs(t, f, "Alpha chat's route in the tab", alpha)

	// A fresh Home tab from + has its own history; switching back to the
	// conversation's tab shows its route again.
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	waitTabs(t, f, "a Home tab beside the conversation", alpha, "Home")
	waitSelectedTab(t, f, "the Home tab active", "Home")
	if err := f.tt.Click(alpha); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Alpha chat active again", alpha)
	eventually(t, f.tt, "Alpha chat's messages back", func() bool { return f.tt.HasText("Alpha answer") })

	// Back walks the active tab's views: the agent's new chat, then the
	// Agents list, then Home.
	clickChromeButton(t, f.tt, "Back")
	waitTabs(t, f, "the agent's new chat after Back", "Researcher", "Home")
	waitSelectedTab(t, f, "the new-chat tab active after Back", "Researcher")
	eventually(t, f.tt, "the agent's new chat after Back", func() bool {
		return f.sh.chatOpen.Peek() && f.sh.chatAgentId == "agt-1" && activeTabTopic(f.sh) == ""
	})
	clickChromeButton(t, f.tt, "Back")
	eventually(t, f.tt, "the Agents list after Back", func() bool {
		return !f.sh.chatOpen.Peek() && f.tt.HasExactText("Researcher")
	})
	waitTabs(t, f, "the Agents directory in the tab", "Agents", "Home")
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Agents" {
		t.Errorf("headings after Back to the Agents list = %q, want [Agents]", hs)
	}
	clickChromeButton(t, f.tt, "Back")
	waitTabs(t, f, "Home in the tab after the last Back", "Home", "Home")
	waitSelectedTab(t, f, "the first Home tab active", "Home")
	if !chromeButton(t, f.tt, "Back").Disabled {
		t.Errorf("Back enabled at the first view, want it disabled")
	}

	// Forward walks the same views again.
	clickChromeButton(t, f.tt, "Forward")
	eventually(t, f.tt, "the Agents list after Forward", func() bool {
		return f.tt.HasExactText("Researcher")
	})
	clickChromeButton(t, f.tt, "Forward")
	eventually(t, f.tt, "the agent's chat after Forward", func() bool {
		return f.sh.chatOpen.Peek() && f.sh.chatAgentId == "agt-1"
	})
	clickChromeButton(t, f.tt, "Forward")
	eventually(t, f.tt, "the Alpha chat view after Forward", func() bool {
		return activeTabTopic(f.sh) == "t-1" && f.tt.HasText("Alpha answer")
	})
	if !chromeButton(t, f.tt, "Forward").Disabled {
		t.Errorf("Forward enabled at the newest view, want it disabled")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// trpcCount returns// trpcCount returns how many lambda tRPC requests the stub recorded for
// procedure.
func trpcCount(stub *sessiontest.Server, procedure string) int {
	return len(trpcRequestsFor(stub, procedure))
}

// TestShellChromeReloadChat checks that Reload in a chat conversation
// re-reads the agent's conversations and the selected conversation's
// messages from the server, and that with no conversation selected it
// re-reads the conversations alone.
func TestShellChromeReloadChat(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)
	if got := trpcCount(f.stub, "topic.getTopics"); got != 1 {
		t.Fatalf("topic.getTopics requests after opening = %d, want 1", got)
	}
	if got := trpcCount(f.stub, "message.getMessages"); got != 1 {
		t.Fatalf("message.getMessages requests after selecting the conversation = %d, want 1", got)
	}

	// The server has new data: Reload reads both lists again and shows them.
	f.stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Fresh answer")})
	pressReload(t, f.tt)
	eventually(t, f.tt, "the reloaded conversation", func() bool {
		return f.tt.HasText("Fresh answer")
	})
	if got := trpcCount(f.stub, "topic.getTopics"); got != 2 {
		t.Errorf("topic.getTopics requests after Reload = %d, want 2", got)
	}
	if got := trpcCount(f.stub, "message.getMessages"); got != 2 {
		t.Errorf("message.getMessages requests after Reload = %d, want 2", got)
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings after Reload = %q, want [First chat] (the conversation stays selected)", hs)
	}

	// With no conversation selected, Reload re-reads the conversations only.
	nf := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
	})
	openChat(t, nf, "Researcher")
	waitConversations(t, nf, "First chat")
	if got := trpcCount(nf.stub, "topic.getTopics"); got != 1 {
		t.Fatalf("topic.getTopics requests after opening a new chat = %d, want 1", got)
	}
	pressReload(t, nf.tt)
	eventually(t, nf.tt, "the reloaded conversations", func() bool {
		return trpcCount(nf.stub, "topic.getTopics") == 2 && nf.tt.HasExactText("First chat")
	})
	if got := trpcCount(nf.stub, "message.getMessages"); got != 0 {
		t.Errorf("message.getMessages requests after Reload of a new chat = %d, want 0", got)
	}
	if nf.tt.HasExactText("Loading conversations…") {
		t.Errorf("conversations still loading after Reload; texts %q", nf.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChromeReloadAgents checks that Reload in the Agents view re-reads
// the agent list, and that in views with no server data it requests nothing.
func TestShellChromeReloadAgents(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents to load", func() bool {
		return f.tt.HasExactText("Researcher")
	})
	if got := requestCount(f.stub, "/api/v1/agents"); got != 1 {
		t.Fatalf("/api/v1/agents requests after sign-in = %d, want 1", got)
	}

	f.stub.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""),
		chatAgent("agt-2", "Writer", "openai", "gpt-4o", ""))
	pressReload(t, f.tt)
	eventually(t, f.tt, "the reloaded agent list", func() bool {
		return f.tt.HasExactText("Writer") && f.tt.HasExactText("Researcher")
	})
	if got := requestCount(f.stub, "/api/v1/agents"); got != 2 {
		t.Errorf("/api/v1/agents requests after Reload = %d, want 2", got)
	}

	// A view with no server data requests nothing: Home and Settings keep
	// the requests they had. (The Docs surface of the Library view reloads
	// its lists; see docs_test.go.)
	before := len(f.stub.Requests())
	for _, label := range []string{"Home", "Settings"} {
		if err := f.tt.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
		f.tt.Frame()
		pressReload(t, f.tt)
		time.Sleep(20 * time.Millisecond)
	}
	if got := len(f.stub.Requests()); got != before {
		t.Errorf("requests in views with no server data = %d, want the %d before", got, before)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChromeReloadWithBrowserPanel checks that the title bar's Reload
// in a conversation reloads the conversation's data, not the Browser tab's
// page: the page reloads only with the Browser tab's own Reload control.
func TestShellChromeReloadWithBrowserPanel(t *testing.T) {
	f := newBrowserFixture(t, nil)
	f.openPanel(t)
	clickPanelTab(t, f.tt, "Browser")
	f.enterAddress(t, "example.com/page")
	f.page.finishLoad()
	f.tt.Frame()
	if len(f.page.loads) != 1 {
		t.Fatalf("LoadURL calls = %q, want the typed address", f.page.loads)
	}

	before := trpcCount(f.stub, "message.getMessages")
	pressReload(t, f.tt)
	eventually(t, f.tt, "the reloaded conversation", func() bool {
		return trpcCount(f.stub, "message.getMessages") > before
	})
	if f.page.reloads != 0 {
		t.Errorf("title bar Reload reloaded the browser page %d times, want 0", f.page.reloads)
	}

	clickPanelButton(t, f.tt, "Reload")
	if f.page.reloads != 1 {
		t.Errorf("browser Reload calls on the page = %d, want 1", f.page.reloads)
	}
	if !slices.Equal(f.page.reloaded, []string{"https://example.com/page"}) {
		t.Errorf("the page reloaded %q, want its current URL https://example.com/page", f.page.reloaded)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChromeZoom checks the zoom, as LobeHub offers it from its View
// menu: CmdOrCtrl+= (and CmdOrCtrl+Plus) zooms in, CmdOrCtrl+- zooms out and
// CmdOrCtrl+0 resets the zoom to 100%, stepping through LobeHub's zoom steps;
// the zoom scales the window's content and stays across view changes. The
// title bar carries no zoom controls.
func TestShellChromeZoom(t *testing.T) {
	sh := New()
	tt := ui.NewTester(sh.View, 1280, 800)
	t.Cleanup(tt.Close)

	if got := sh.zoomValue(); got != 100 {
		t.Fatalf("zoom at start = %d, want 100", got)
	}
	base := headingBoundsOf(t, tt, guestHomeHeading())

	steps := []int{110, 125, 150, 175, 200, 200}
	for _, want := range steps {
		tt.Key(ui.Cmd, ui.KeyEqual)
		tt.Frame()
		if got := sh.zoomValue(); got != want {
			t.Fatalf("zoom after Cmd/Ctrl+= = %d, want %d", got, want)
		}
	}
	// The zoom scaled the window's content: the heading grew with it.
	if h := headingBoundsOf(t, tt, guestHomeHeading()); h.H <= base.H {
		t.Errorf("heading height %v at 200%% is not larger than %v at 100%%", h.H, base.H)
	}

	// Cmd/Ctrl+0 resets the zoom to 100%: the View menu's Reset zoom.
	tt.Key(ui.Cmd, ui.Key0)
	tt.Frame()
	if got := sh.zoomValue(); got != 100 {
		t.Fatalf("zoom after Cmd/Ctrl+0 = %d, want 100", got)
	}
	if h := headingBoundsOf(t, tt, guestHomeHeading()); h.H != base.H || h.W != base.W || h.X != base.X || h.Y != base.Y {
		t.Errorf("heading box %+v after the reset, want %+v at 100%%", h, base)
	}

	// Zoom out steps down through the other half of the steps.
	down := []int{90, 80, 75, 67, 50, 50}
	for _, want := range down {
		tt.Key(ui.Cmd, ui.KeyMinus)
		tt.Frame()
		if got := sh.zoomValue(); got != want {
			t.Fatalf("zoom after Cmd/Ctrl+- = %d, want %d", got, want)
		}
	}
	if h := headingBoundsOf(t, tt, guestHomeHeading()); h.H >= base.H {
		t.Errorf("heading height %v at 50%% is not smaller than %v at 100%%", h.H, base.H)
	}
	// Cmd/Ctrl+0 resets from 50% too.
	tt.Key(ui.Cmd, ui.Key0)
	tt.Frame()
	if got := sh.zoomValue(); got != 100 {
		t.Fatalf("zoom after resetting from 50%% = %d, want 100", got)
	}

	// Cmd/Ctrl+Plus (Cmd/Ctrl+Shift+= on the US layout) zooms in as
	// Cmd/Ctrl+= does.
	tt.Key(ui.Cmd|ui.Shift, ui.KeyEqual)
	tt.Frame()
	if got := sh.zoomValue(); got != 110 {
		t.Fatalf("zoom after Cmd/Ctrl+Plus = %d, want 110", got)
	}

	// The zoom stays across view changes.
	zoomed := headingBoundsOf(t, tt, guestHomeHeading())
	if zoomed.H <= base.H {
		t.Errorf("heading height %v at 110%% is not larger than %v at 100%%", zoomed.H, base.H)
	}
	if err := tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	tt.Frame()
	if got := sh.zoomValue(); got != 110 {
		t.Errorf("zoom after switching to Agents = %d, want 110", got)
	}
	// The Agents heading is zoomed too: larger at 110% than the same heading
	// at 100%.
	agentsZoomed := headingBoundsOf(t, tt, "Agents")
	clickChromeButton(t, tt, "Back")
	assertSection(t, tt, "Home")
	if got := sh.zoomValue(); got != 110 {
		t.Errorf("zoom after Back = %d, want 110", got)
	}
	if h := headingBoundsOf(t, tt, guestHomeHeading()); h != zoomed {
		t.Errorf("heading box after Back = %+v, want the zoomed %+v", h, zoomed)
	}
	tt.Key(ui.Cmd, ui.Key0)
	tt.Frame()
	if err := tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	tt.Frame()
	agentsBase := headingBoundsOf(t, tt, "Agents")
	if agentsZoomed.H <= agentsBase.H {
		t.Errorf("Agents heading height %v at 110%% is not larger than %v at 100%%", agentsZoomed.H, agentsBase.H)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChromeWindowTitle checks the window's title, as LobeHub's
// useDesktopDocumentTitle writes it: "<active tab title> · LobeHub" for the
// active tab's route on every screen — Home, the Agents directory, an
// agent's new chat (the agent's name), a conversation ("<topic> · <agent>")
// — and the bare brand LobeHub only when the title is empty or is the brand.
// It follows the active tab, a rename and the route changes.
func TestShellChromeWindowTitle(t *testing.T) {
	f := tabsFixture(t, nil)
	if got := f.sh.WindowTitle(); got != "Home · "+Brand {
		t.Errorf("window title at start = %q, want %q", got, "Home · "+Brand)
	}

	clickShellRow(t, f.tt, "Agents")
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Researcher") })
	if got := f.sh.WindowTitle(); got != "Agents · "+Brand {
		t.Errorf("window title in the Agents list = %q, want %q", got, "Agents · "+Brand)
	}

	// Entering an agent's chat: its new-chat route's title is the agent's name.
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	f.tt.Frame()
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")
	eventually(t, f.tt, "the window title for the agent's new chat", func() bool {
		return f.sh.WindowTitle() == "Researcher · "+Brand
	})

	// Selecting a conversation shows its title and the agent's name.
	clickConversationRow(t, f.tt, "Alpha chat")
	eventually(t, f.tt, "the window title for Alpha chat", func() bool {
		return f.sh.WindowTitle() == "Alpha chat · Researcher · "+Brand
	})

	// A second tab on Beta chat: the window title follows the active tab.
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	eventually(t, f.tt, "the window title for Beta chat", func() bool {
		return f.sh.WindowTitle() == "Beta chat · Researcher · "+Brand
	})

	// A new Home tab shows Home's title.
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the window title for Home", func() bool {
		return f.sh.WindowTitle() == "Home · "+Brand
	})

	// Back on a conversation: renaming it changes the window title.
	if err := f.tt.Click("Alpha chat · Researcher"); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the window title for Alpha chat again", func() bool {
		return f.sh.WindowTitle() == "Alpha chat · Researcher · "+Brand
	})
	startRename(t, f.tt, "Alpha chat")
	replaceFieldText(f.tt, "Renamed chat")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the window title after the rename", func() bool {
		return f.sh.WindowTitle() == "Renamed chat · Researcher · "+Brand
	})

	// Leaving the chat view: the agent sidebar's Back button returns to the
	// page this tab's chat was entered from — the Agents directory, as the
	// tab's own origin trail kept it (the other tabs visited in between do
	// not change this tab's origin) — and the title follows; Home's row
	// shows Home's title.
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the window title on the Agents directory after Back", func() bool {
		return f.sh.WindowTitle() == "Agents · "+Brand
	})
	clickShellRow(t, f.tt, "Home")
	eventually(t, f.tt, "the window title on Home", func() bool {
		return f.sh.WindowTitle() == "Home · "+Brand
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChromeHistoryClosedTab checks that closing a tab leaves no
// entry naming its conversation in any tab's history, so an enabled Back
// moves to the previous view in one press instead of stopping on a view
// that is gone, and Forward walks the views that remain.
func TestShellChromeHistoryClosedTab(t *testing.T) {
	f := tabsFixture(t, nil)
	const (
		alpha = "Alpha chat · Researcher"
		beta  = "Beta chat · Researcher"
	)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")
	clickConversationRow(t, f.tt, "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages", func() bool { return f.tt.HasText("Alpha answer") })
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })
	waitTabs(t, f, "Alpha and Beta chat tabs", alpha, beta)
	waitSelectedTab(t, f, "Beta chat active", beta)
	if got := headingName(f.tt); got != "Beta chat" {
		t.Fatalf("heading with Beta chat open = %q, want Beta chat", got)
	}

	// Close the active tab: its neighbour Alpha chat becomes active.
	closeBtn, ok := f.tt.AccessByRole(ui.RoleButton, "Close "+beta)
	if !ok {
		t.Fatalf("Close Beta chat button missing; texts %q", f.tt.Texts())
	}
	f.tt.ClickAt(closeBtn.Bounds.Center())
	f.tt.Frame()
	eventually(t, f.tt, "Alpha chat shown after the close", func() bool {
		return headingName(f.tt) == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	waitTabs(t, f, "Alpha chat's tab left", alpha)
	waitSelectedTab(t, f, "Alpha chat active after the close", alpha)

	// No history entry keeps the closed conversation, and Back still has
	// somewhere to go.
	for _, h := range f.sh.tabHistories {
		for _, v := range h.entries {
			if v.topic == "t-2" {
				t.Errorf("view history keeps the closed conversation's entry: %+v", h.entries)
			}
		}
	}
	if chromeButton(t, f.tt, "Back").Disabled {
		t.Fatalf("Back disabled right after the close")
	}

	// One Back press leaves the conversation for the agent's new-chat
	// view: the press is not spent on the closed tab.
	clickChromeButton(t, f.tt, "Back")
	if got := headingName(f.tt); got != "Researcher" {
		t.Errorf("heading after Back = %q, want Researcher (new chat view)", got)
	}
	waitTabs(t, f, "the tab on the new-chat route after Back", "Researcher")

	// Back walks on to the Agents list, then to the Home section.
	clickChromeButton(t, f.tt, "Back")
	eventually(t, f.tt, "the Agents list after Back", func() bool {
		return headingName(f.tt) == "Agents" && f.tt.HasExactText("Writer")
	})
	clickChromeButton(t, f.tt, "Back")
	if got := headingName(f.tt); got != f.sh.homeGreetingPeek() {
		t.Errorf("heading after the last Back = %q, want the Home greeting %q", got, f.sh.homeGreetingPeek())
	}
	if !chromeButton(t, f.tt, "Back").Disabled {
		t.Errorf("Back enabled at the start of the history")
	}

	// Forward walks the views that remain: Agents, the new chat, then Alpha.
	clickChromeButton(t, f.tt, "Forward")
	eventually(t, f.tt, "the Agents list after Forward", func() bool { return headingName(f.tt) == "Agents" })
	clickChromeButton(t, f.tt, "Forward")
	if got := headingName(f.tt); got != "Researcher" {
		t.Errorf("heading after Forward = %q, want Researcher (new chat view)", got)
	}
	clickChromeButton(t, f.tt, "Forward")
	eventually(t, f.tt, "Alpha chat after Forward", func() bool {
		return headingName(f.tt) == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	waitSelectedTab(t, f, "Alpha chat active after Forward", alpha)
	if !chromeButton(t, f.tt, "Forward").Disabled {
		t.Errorf("Forward enabled at the newest view")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChromeHistoryClaimedNewTab checks that the first send from a
// new-chat route, which creates the conversation, replaces the new-chat
// route with the created conversation's route in the tab's history (as
// LobeHub's route sync replaces the new-chat url with the topic url): no
// entry keeps the empty new chat, and Back and Forward each move the view
// in one press.
func TestShellChromeHistoryClaimedNewTab(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Answer received.")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the empty conversations", func() bool {
		return hasEmptyTopicsRow(f.tt)
	})

	// Send the new chat's first message: its route becomes the created
	// conversation's route and title.
	sendChatMessage(t, f, "Clean question")
	eventually(t, f.tt, "the created conversation's tab", func() bool {
		return !f.sh.chatStreaming.Peek() && activeTabTopic(f.sh) == "t-new-1" &&
			f.tt.HasText("Answer received.") && len(trpcRequestsFor(f.stub, "topic.createTopic")) == 1
	})
	waitTabs(t, f, "the tab titled from the first send", "Clean question · Researcher")
	waitSelectedTab(t, f, "the claimed tab active", "Clean question · Researcher")
	f.stub.SetMessages("t-new-1", sessiontest.Message{
		Id: "m-new-1", Role: "assistant", Content: strptr("Answer received."),
	})

	// The claim turned the tab's new-chat entry into the created
	// conversation's entry: no entry names an empty new chat.
	for _, h := range f.sh.tabHistories {
		for _, v := range h.entries {
			if v.section == "agents" && v.agent != "" && v.topic == "" {
				t.Errorf("view history keeps a new-chat entry: %+v", h.entries)
			}
		}
	}

	// One Back press leaves the conversation for the Agents list; it is
	// not spent on the claimed new chat.
	clickChromeButton(t, f.tt, "Back")
	if got := headingName(f.tt); got != "Agents" {
		t.Errorf("heading after Back = %q, want Agents (the Agents list)", got)
	}
	// Back walks on to the Home section.
	clickChromeButton(t, f.tt, "Back")
	if got := headingName(f.tt); got != f.sh.homeGreetingPeek() {
		t.Errorf("heading after the last Back = %q, want the Home greeting %q", got, f.sh.homeGreetingPeek())
	}
	if !chromeButton(t, f.tt, "Back").Disabled {
		t.Errorf("Back enabled at the start of the history")
	}

	// Forward walks forward in one press each: the Agents list, then the
	// conversation the first send created.
	clickChromeButton(t, f.tt, "Forward")
	eventually(t, f.tt, "the Agents list after Forward", func() bool { return headingName(f.tt) == "Agents" })
	clickChromeButton(t, f.tt, "Forward")
	eventually(t, f.tt, "the claimed conversation after Forward", func() bool {
		return headingName(f.tt) == "Clean question" && f.tt.HasText("Answer received.")
	})
	waitSelectedTab(t, f, "the claimed conversation's tab active after Forward", "Clean question · Researcher")
	if !chromeButton(t, f.tt, "Forward").Disabled {
		t.Errorf("Forward enabled at the newest view")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
