package shell

import (
	"fmt"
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

// titleBarBrand returns the brand text shown in the title bar row.
func titleBarBrand(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	bar := titleBarBounds(t, tt)
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleText && a.Name == Brand && inBox(bar, a.Bounds) {
			return a
		}
	}
	t.Fatalf("brand %q not shown in the title bar; texts %q", Brand, tt.Texts())
	return ui.AccessInfo{}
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

// TestShellTitleBarRow checks the title bar: a 38 DIP row across the top of
// the window, above the sidebar and the content, with the brand LobeHub at
// the left and at the right Back, Forward, Reload and the zoom controls.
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

	// The brand at the left of the bar, the controls at the right.
	brandBox := titleBarBrand(t, tt).Bounds
	if brandBox.X > bar.W/2 {
		t.Errorf("brand at x=%v is not on the left of the title bar", brandBox.X)
	}
	names := []string{"Back", "Forward", "Reload", "Zoom out", "100%", "Zoom in"}
	last := float32(-1)
	for _, name := range names {
		b := chromeButton(t, tt, name)
		if b.Bounds.X <= bar.W/2 {
			t.Errorf("%s at x=%v is not on the right of the title bar", name, b.Bounds.X)
		}
		if b.Bounds.X <= last {
			t.Errorf("%s at x=%v is not after the control before it (x=%v)", name, b.Bounds.X, last)
		}
		last = b.Bounds.X
	}

	// Back and Forward are disabled: nothing to go back or forward to yet.
	if !chromeButton(t, tt, "Back").Disabled {
		t.Errorf("Back enabled with no view behind the initial one")
	}
	if !chromeButton(t, tt, "Forward").Disabled {
		t.Errorf("Forward enabled with no view ahead of the initial one")
	}
	if chromeButton(t, tt, "Reload").Disabled {
		t.Errorf("Reload disabled")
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

// TestShellTitleBarCarriesChatTabs checks the chat tab strip sits in the
// window's title bar, above the conversation header, as LobeHub's TabBar sits
// in its TitleBar with the conversation header below it in the conversation
// route: the strip and its New tab button lie inside the title bar while an
// agent's chat is open, the strip stands above the conversation header (the
// heading and its topic menu and working panel controls, which lie below the
// title bar), a tab clicked in the title bar still switches the conversation,
// and leaving the chat view takes the strip out of the title bar.
func TestShellTitleBarCarriesChatTabs(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	bar := titleBarBounds(t, f.tt)
	strip, ok := tabStrip(f.tt)
	if !ok {
		t.Fatalf("tab strip missing in the open chat; texts %q", f.tt.Texts())
	}
	if strip.Bounds.X < bar.X || strip.Bounds.Y < bar.Y ||
		strip.Bounds.X+strip.Bounds.W > bar.X+bar.W || strip.Bounds.Y+strip.Bounds.H > bar.Y+bar.H {
		t.Errorf("tab strip %+v is not inside the title bar %+v", strip.Bounds, bar)
	}
	brand := titleBarBrand(t, f.tt).Bounds
	if strip.Bounds.X < brand.X+brand.W {
		t.Errorf("tab strip at x=%.1f starts before the brand ends at %.1f", strip.Bounds.X, brand.X+brand.W)
	}
	back := chromeButton(t, f.tt, "Back").Bounds
	if strip.Bounds.X+strip.Bounds.W > back.X {
		t.Errorf("tab strip ends at %.1f, past the Back control at %.1f", strip.Bounds.X+strip.Bounds.W, back.X)
	}
	add, ok := f.tt.AccessByRole(ui.RoleButton, "New tab")
	if !ok {
		t.Fatalf("New tab button missing; texts %q", f.tt.Texts())
	}
	if !inBox(bar, add.Bounds) {
		t.Errorf("New tab button %+v is not inside the title bar %+v", add.Bounds, bar)
	}

	// Opening a conversation adds its tab to the title-bar strip above the
	// conversation header: the heading, the topic menu button and the
	// working panel controls all lie below the title bar.
	clickConversationRow(t, f.tt, "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages in its tab", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	tab, ok := tabBounds(f.tt)["Alpha chat"]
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

	// A tab clicked in the title bar switches the conversation as before.
	clickConversationRow(t, f.tt, "Beta chat")
	waitSelectedTab(t, f, "Beta chat active", "Beta chat")
	if err := f.tt.Click("Alpha chat"); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Alpha chat active from its title bar tab", "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages after the switch", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})

	// Leaving the chat view hides the strip from the title bar, as it did
	// before; the agent route's sidebar is the agent's own sidebar, whose
	// Back button returns to where the agent was opened from — here the
	// Agents directory, closing the chat. Opening the agent again restores
	// the strip with its tabs.
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the Agents directory after Back", func() bool {
		return f.sh.chatOpen != nil && !f.sh.chatOpen.Peek() && f.tt.HasExactText("Researcher")
	})
	if _, ok := tabStrip(f.tt); ok {
		t.Errorf("tab strip shown in the title bar on the Agents directory")
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New tab"); ok {
		t.Errorf("New tab button shown in the title bar on the Agents directory")
	}
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the title-bar strip back on the chat view", func() bool {
		_, ok := tabStrip(f.tt)
		return ok && slices.Equal(chatTabNames(f.tt), []string{"Alpha chat", "Beta chat"})
	})

	// Closing the chat takes the strip out of the title bar again.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the agents list", func() bool { return f.tt.HasExactText("Researcher") })
	if _, ok := tabStrip(f.tt); ok {
		t.Errorf("tab strip shown in the title bar after closing the chat")
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New tab"); ok {
		t.Errorf("New tab button shown in the title bar after closing the chat")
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

// TestShellChromeChatHistory checks the view history across a chat:
// entering an agent, opening conversations and selecting tabs are recorded
// as views, and Back and Forward walk through them again.
func TestShellChromeChatHistory(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	// Entering an agent is a view: the chat open on that agent.
	if f.sh.chatAgentId != "agt-1" {
		t.Fatalf("open agent = %q, want agt-1", f.sh.chatAgentId)
	}
	// Selecting a conversation opens its tab and shows its messages.
	clickConversationRow(t, f.tt, "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	// Opening the New chat tab is a view of its own.
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	f.tt.Frame()
	waitSelectedTab(t, f, "New chat active", "New chat")
	// Selecting a saved tab is a view change again.
	if err := f.tt.Click("Alpha chat"); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	f.tt.Frame()
	waitSelectedTab(t, f, "Alpha chat active again", "Alpha chat")

	// Back walks the views: the New chat tab, then the Alpha chat tab, then
	// the agent's chat with no active tab, then the Agents list, then Home.
	clickChromeButton(t, f.tt, "Back")
	waitSelectedTab(t, f, "New chat after Back", "New chat")
	clickChromeButton(t, f.tt, "Back")
	waitSelectedTab(t, f, "Alpha chat after Back", "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages after Back", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	clickChromeButton(t, f.tt, "Back")
	eventually(t, f.tt, "the agent's chat with no active tab after Back", func() bool {
		return f.sh.chatTabActive.Peek() == "" && len(selectedChatTabNames(f.tt)) == 0
	})
	if !f.tt.HasExactText("New tab") {
		t.Errorf("the chat strip is gone after Back to the agent's chat; texts %q", f.tt.Texts())
	}
	clickChromeButton(t, f.tt, "Back")
	eventually(t, f.tt, "the Agents list after Back", func() bool {
		return !f.sh.chatOpen.Peek() && f.tt.HasExactText("Researcher")
	})
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Agents" {
		t.Errorf("headings after Back to the Agents list = %q, want [Agents]", hs)
	}
	clickChromeButton(t, f.tt, "Back")
	assertSection(t, f.tt, "Home")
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
		return f.sh.chatTabActive.Peek() == "t-1" && f.tt.HasText("Alpha answer")
	})
	clickChromeButton(t, f.tt, "Forward")
	waitSelectedTab(t, f, "New chat after Forward", "New chat")
	clickChromeButton(t, f.tt, "Forward")
	waitSelectedTab(t, f, "Alpha chat after Forward", "Alpha chat")
	if !chromeButton(t, f.tt, "Forward").Disabled {
		t.Errorf("Forward enabled at the newest view, want it disabled")
	}

	// A new navigation after going back discards the views ahead: the
	// agent sidebar's footer Settings entry (the agent route's sidebar is
	// the agent sidebar) leaves the chat for the Settings section.
	clickChromeButton(t, f.tt, "Back")
	waitSelectedTab(t, f, "New chat after Back again", "New chat")
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click the footer's Settings: %v", err)
	}
	f.tt.Frame()
	if got := f.sh.selected.Peek(); got != "settings" {
		t.Errorf("selected section after the footer's Settings = %q, want settings", got)
	}
	if !chromeButton(t, f.tt, "Forward").Disabled {
		t.Errorf("Forward enabled after navigating to Settings from a view behind")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// trpcCount returns how many lambda tRPC requests the stub recorded for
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
	clickChromeButton(t, f.tt, "Reload")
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
	clickChromeButton(t, nf.tt, "Reload")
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
	clickChromeButton(t, f.tt, "Reload")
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
		clickChromeButton(t, f.tt, "Reload")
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
	clickChromeButton(t, f.tt, "Reload")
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

// TestShellChromeZoom checks the zoom controls: Zoom in and Zoom out step
// through LobeHub's zoom steps, the level shows the current percentage and
// clicking it resets the zoom to 100%, the zoom scales the window's content
// and it stays across view changes.
func TestShellChromeZoom(t *testing.T) {
	tt := newTester(t)

	if got := chromeButton(t, tt, "100%").Name; got != "100%" {
		t.Fatalf("zoom level = %q at start, want 100%%", got)
	}
	base := headingBoundsOf(t, tt, guestHomeHeading())

	steps := []int{110, 125, 150, 175, 200, 200}
	for _, want := range steps {
		clickChromeButton(t, tt, "Zoom in")
		if got := chromeButton(t, tt, fmt.Sprintf("%d%%", want)).Name; got != fmt.Sprintf("%d%%", want) {
			t.Fatalf("zoom level after Zoom in = %q, want %d%%", got, want)
		}
	}
	// The zoom scaled the window's content: the heading grew with it.
	if h := headingBoundsOf(t, tt, guestHomeHeading()); h.H <= base.H {
		t.Errorf("heading height %v at 200%% is not larger than %v at 100%%", h.H, base.H)
	}

	// Clicking the zoom level resets the zoom to 100%.
	clickChromeButton(t, tt, "200%")
	if got := chromeButton(t, tt, "100%").Name; got != "100%" {
		t.Fatalf("zoom level after clicking the level = %q, want 100%%", got)
	}
	if h := headingBoundsOf(t, tt, guestHomeHeading()); h.H != base.H || h.W != base.W || h.X != base.X || h.Y != base.Y {
		t.Errorf("heading box %+v after the reset, want %+v at 100%%", h, base)
	}

	// Zoom out steps down through the other half of the steps.
	down := []int{90, 80, 75, 67, 50, 50}
	for _, want := range down {
		clickChromeButton(t, tt, "Zoom out")
		if got := chromeButton(t, tt, fmt.Sprintf("%d%%", want)).Name; got != fmt.Sprintf("%d%%", want) {
			t.Fatalf("zoom level after Zoom out = %q, want %d%%", got, want)
		}
	}
	if h := headingBoundsOf(t, tt, guestHomeHeading()); h.H >= base.H {
		t.Errorf("heading height %v at 50%% is not smaller than %v at 100%%", h.H, base.H)
	}
	// A click on the level resets from 50% too.
	clickChromeButton(t, tt, "50%")
	if got := chromeButton(t, tt, "100%").Name; got != "100%" {
		t.Fatalf("zoom level after resetting from 50%% = %q, want 100%%", got)
	}

	// The zoom stays across view changes.
	clickChromeButton(t, tt, "Zoom in")
	if got := chromeButton(t, tt, "110%").Name; got != "110%" {
		t.Fatalf("zoom level after Zoom in = %q, want 110%%", got)
	}
	zoomed := headingBoundsOf(t, tt, guestHomeHeading())
	if zoomed.H <= base.H {
		t.Errorf("heading height %v at 110%% is not larger than %v at 100%%", zoomed.H, base.H)
	}
	if err := tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	tt.Frame()
	if got := chromeButton(t, tt, "110%").Name; got != "110%" {
		t.Errorf("zoom level after switching to Agents = %q, want 110%%", got)
	}
	// The Agents heading is zoomed too: larger at 110% than the same heading
	// at 100%.
	agentsZoomed := headingBoundsOf(t, tt, "Agents")
	clickChromeButton(t, tt, "110%")
	agentsBase := headingBoundsOf(t, tt, "Agents")
	if agentsZoomed.H <= agentsBase.H {
		t.Errorf("Agents heading height %v at 110%% is not larger than %v at 100%%", agentsZoomed.H, agentsBase.H)
	}
	clickChromeButton(t, tt, "Zoom in")
	if got := chromeButton(t, tt, "110%").Name; got != "110%" {
		t.Fatalf("zoom level after Zoom in again = %q, want 110%%", got)
	}
	clickChromeButton(t, tt, "Back")
	assertSection(t, tt, "Home")
	if got := chromeButton(t, tt, "110%").Name; got != "110%" {
		t.Errorf("zoom level after Back = %q, want 110%%", got)
	}
	if h := headingBoundsOf(t, tt, guestHomeHeading()); h != zoomed {
		t.Errorf("heading box after Back = %+v, want the zoomed %+v", h, zoomed)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChromeWindowTitle checks the window's title: bare LobeHub when
// no chat tab is active — at start, in a section other than the chat, in a
// chat with no active tab — and "<tab title> · LobeHub" while a chat tab is
// active: a conversation's title or New chat. It follows the active tab, a
// rename and leaving the chat view.
func TestShellChromeWindowTitle(t *testing.T) {
	f := tabsFixture(t, nil)
	if got := f.sh.WindowTitle(); got != Brand {
		t.Errorf("window title at start = %q, want %q", got, Brand)
	}

	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Researcher") })
	if got := f.sh.WindowTitle(); got != Brand {
		t.Errorf("window title in the Agents list = %q, want %q", got, Brand)
	}

	// Entering an agent's chat with no active tab keeps the bare brand.
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	f.tt.Frame()
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")
	if got := f.sh.WindowTitle(); got != Brand {
		t.Errorf("window title in a chat with no active tab = %q, want %q", got, Brand)
	}

	// Selecting a conversation shows its title in the window title.
	clickConversationRow(t, f.tt, "Alpha chat")
	eventually(t, f.tt, "the window title for Alpha chat", func() bool {
		return f.sh.WindowTitle() == "Alpha chat · LobeHub"
	})

	// Selecting another tab changes it.
	if err := f.tt.Click("Beta chat"); err != nil {
		t.Fatalf("click Beta chat: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the window title for Beta chat", func() bool {
		return f.sh.WindowTitle() == "Beta chat · LobeHub"
	})

	// The New chat tab is titled "New chat".
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the window title for New chat", func() bool {
		return f.sh.WindowTitle() == "New chat · LobeHub"
	})

	// Back to a conversation: renaming it changes the window title.
	if err := f.tt.Click("Alpha chat"); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the window title for Alpha chat again", func() bool {
		return f.sh.WindowTitle() == "Alpha chat · LobeHub"
	})
	startRename(t, f.tt, "Alpha chat")
	replaceFieldText(f.tt, "Renamed chat")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the window title after the rename", func() bool {
		return f.sh.WindowTitle() == "Renamed chat · LobeHub"
	})

	// Leaving the chat view (the agent sidebar's Back button takes the agent
	// route back to the Agents directory it was opened from) shows the bare
	// brand again; opening the agent again shows the title again; closing
	// the chat shows the brand.
	clickAgentSidebarBack(t, f.tt)
	if got := f.sh.WindowTitle(); got != Brand {
		t.Errorf("window title after leaving the chat view = %q, want %q", got, Brand)
	}
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the window title back on the chat view", func() bool {
		return f.sh.WindowTitle() == "Renamed chat · LobeHub"
	})
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the window title after closing the chat", func() bool {
		return f.sh.WindowTitle() == Brand
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChromeHistoryClosedTab checks that closing a conversation's tab
// takes its views out of the app's history: no entry names the closed tab,
// so an enabled Back moves to the previous view in one press instead of
// stopping on a view that cannot be shown, and Forward walks the views
// that remain.
func TestShellChromeHistoryClosedTab(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")
	clickConversationRow(t, f.tt, "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages", func() bool { return f.tt.HasText("Alpha answer") })
	clickConversationRow(t, f.tt, "Beta chat")
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })
	waitSelectedTab(t, f, "Beta chat active", "Beta chat")
	if got := headingName(f.tt); got != "Beta chat" {
		t.Fatalf("heading with Beta chat open = %q, want Beta chat", got)
	}

	// Close the active tab: the chat returns to its neighbour Alpha chat.
	closeBtn, ok := f.tt.AccessByRole(ui.RoleButton, "Close Beta chat")
	if !ok {
		t.Fatalf("Close Beta chat button missing; texts %q", f.tt.Texts())
	}
	f.tt.ClickAt(closeBtn.Bounds.Center())
	f.tt.Frame()
	eventually(t, f.tt, "Alpha chat shown after the close", func() bool {
		return headingName(f.tt) == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	waitSelectedTab(t, f, "Alpha chat active after the close", "Alpha chat")

	// No history entry keeps the closed tab, and Back still has somewhere
	// to go.
	for _, v := range f.sh.nav {
		if v.tab == "t-2" {
			t.Errorf("view history keeps the closed tab's entry: %+v", f.sh.nav)
		}
	}
	if chromeButton(t, f.tt, "Back").Disabled {
		t.Fatalf("Back disabled right after the close; history %+v at %d", f.sh.nav, f.sh.navAt)
	}

	// One Back press leaves the conversation for the agent's new-chat view
	// with no active tab: the press is not spent on the closed tab.
	clickChromeButton(t, f.tt, "Back")
	if got := headingName(f.tt); got != "Researcher" {
		t.Errorf("heading after Back = %q, want Researcher (new chat view)", got)
	}
	if names := selectedChatTabNames(f.tt); len(names) != 0 {
		t.Errorf("selected tabs after Back = %q, want none", names)
	}
	if got := f.sh.WindowTitle(); got != Brand {
		t.Errorf("window title after Back = %q, want %q", got, Brand)
	}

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

	// Forward walks the views that remain: Agents, the chat, then Alpha.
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
	waitSelectedTab(t, f, "Alpha chat active after Forward", "Alpha chat")
	if !chromeButton(t, f.tt, "Forward").Disabled {
		t.Errorf("Forward enabled at the newest view")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChromeHistoryClaimedNewTab checks that the first send from the
// New chat tab — which claims the tab, giving it the created conversation's
// id — retargets the history's entries for it: no entry keeps the claimed
// New chat id, and Back and Forward each move the view in one press,
// without a dead press on the claimed tab.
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

	// Open the New chat tab and send its first message.
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	f.tt.Frame()
	waitTabs(t, f, "the New chat tab", "New chat")
	waitSelectedTab(t, f, "the New chat tab active", "New chat")
	sendChatMessage(t, f, "Clean question")
	eventually(t, f.tt, "the created conversation's tab", func() bool {
		return !f.sh.chatStreaming.Peek() && f.sh.chatTabActive.Peek() == "t-new-1" &&
			f.tt.HasText("Answer received.") && len(trpcRequestsFor(f.stub, "topic.createTopic")) == 1
	})
	waitTabs(t, f, "the tab titled from the first send", "Clean question")
	waitSelectedTab(t, f, "the claimed tab active", "Clean question")
	f.stub.SetMessages("t-new-1", sessiontest.Message{
		Id: "m-new-1", Role: "assistant", Content: strptr("Answer received."),
	})

	// The claim turned the history's `new` entry into the created
	// conversation's entry.
	for _, v := range f.sh.nav {
		if v.tab == chatTabNewID {
			t.Errorf("view history keeps the claimed New chat tab's entry: %+v", f.sh.nav)
		}
	}

	// One Back press leaves the conversation for the new-chat view with no
	// active tab; it is not spent on the claimed New chat tab.
	clickChromeButton(t, f.tt, "Back")
	if got := headingName(f.tt); got != "Researcher" {
		t.Errorf("heading after Back = %q, want Researcher (new chat view)", got)
	}
	if names := selectedChatTabNames(f.tt); len(names) != 0 {
		t.Errorf("selected tabs after Back = %q, want none", names)
	}
	if got := f.sh.WindowTitle(); got != Brand {
		t.Errorf("window title after Back = %q, want %q", got, Brand)
	}

	// Back walks on to the Agents list and the Home section.
	clickChromeButton(t, f.tt, "Back")
	eventually(t, f.tt, "the Agents list after Back", func() bool { return headingName(f.tt) == "Agents" })
	clickChromeButton(t, f.tt, "Back")
	if got := headingName(f.tt); got != f.sh.homeGreetingPeek() {
		t.Errorf("heading after the last Back = %q, want the Home greeting %q", got, f.sh.homeGreetingPeek())
	}
	if !chromeButton(t, f.tt, "Back").Disabled {
		t.Errorf("Back enabled at the start of the history")
	}

	// Forward walks forward in one press each: the Agents list, the chat
	// with no active tab, then the conversation the first send created.
	clickChromeButton(t, f.tt, "Forward")
	eventually(t, f.tt, "the Agents list after Forward", func() bool { return headingName(f.tt) == "Agents" })
	clickChromeButton(t, f.tt, "Forward")
	if got := headingName(f.tt); got != "Researcher" {
		t.Errorf("heading after Forward = %q, want Researcher (new chat view)", got)
	}
	clickChromeButton(t, f.tt, "Forward")
	eventually(t, f.tt, "the claimed conversation after Forward", func() bool {
		return headingName(f.tt) == "Clean question" && f.tt.HasText("Answer received.")
	})
	waitSelectedTab(t, f, "the claimed conversation's tab active after Forward", "Clean question")
	if !chromeButton(t, f.tt, "Forward").Disabled {
		t.Errorf("Forward enabled at the newest view")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
