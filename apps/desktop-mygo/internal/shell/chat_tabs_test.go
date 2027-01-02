package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// tabsFixture returns a signed-in shell whose agent Researcher (agt-1) has
// three saved conversations — Alpha chat (t-1), Beta chat (t-2) and Gamma
// chat (t-3), each with an answer — and whose agent Writer (agt-2) has
// Delta chat (t-4) with its answer.
func tabsFixture(t *testing.T, configure func(*sessiontest.Server)) *sessionFixture {
	t.Helper()
	return newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."),
			chatAgent("agt-2", "Writer", "openai", "gpt-4o", ""),
		)
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("Alpha chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Beta chat")},
			sessiontest.Topic{Id: "t-3", Title: strptr("Gamma chat")},
		)
		s.SetTopics("agt-2", sessiontest.Topic{Id: "t-4", Title: strptr("Delta chat")})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Alpha answer")})
		s.SetMessages("t-2", sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Beta answer")})
		s.SetMessages("t-3", sessiontest.Message{Id: "m-3", Role: "assistant", Content: strptr("Gamma answer")})
		s.SetMessages("t-4", sessiontest.Message{Id: "m-4", Role: "assistant", Content: strptr("Delta answer")})
		if configure != nil {
			configure(s)
		}
	})
}

// activeTabTopic returns the conversation id the active tab's route shows:
// "" when the active tab is not an agent conversation.
func activeTabTopic(sh *Shell) string {
	if tab := sh.activeTab(); tab != nil && tab.route.section == "agents" {
		return tab.route.topic
	}
	return ""
}

// chatTabs returns the tab strip's tabs, the RoleTab elements the window
// shows, in strip order (tree order).
func chatTabs(tt *ui.Tester) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTab {
			out = append(out, a)
		}
	}
	return out
}

// chatTabNames returns the titles of the tab strip's tabs, in order.
func chatTabNames(tt *ui.Tester) []string {
	out := make([]string, 0, len(chatTabs(tt)))
	for _, a := range chatTabs(tt) {
		out = append(out, a.Name)
	}
	return out
}

// selectedChatTabNames returns the titles of the tab strip's selected
// (active) tabs.
func selectedChatTabNames(tt *ui.Tester) []string {
	var out []string
	for _, a := range chatTabs(tt) {
		if a.Selected {
			out = append(out, a.Name)
		}
	}
	return out
}

// tabStrip returns the tab strip's accessible element.
func tabStrip(tt *ui.Tester) (ui.AccessInfo, bool) {
	return tt.AccessByRole(ui.RoleTabList, "Chat tabs")
}

// clickConversationRow clicks the conversation row titled title in the
// agent sidebar's Topics list — the row's own text, not the tab of the same
// name the strip shows nor a message of that text.
func clickConversationRow(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	list, hasList := tt.AccessByRole(ui.RoleList, "Messages")
	for _, a := range tt.AccessAll() {
		if a.Role != ui.RoleText || a.Name != title {
			continue
		}
		if hasList && a.Bounds.X >= list.Bounds.X {
			continue
		}
		tt.ClickAt(a.Bounds.Center())
		return
	}
	t.Fatalf("no conversation row titled %q; texts %q", title, tt.Texts())
}

// waitTabs waits until the tab strip shows exactly the tabs named names, in
// order.
func waitTabs(t *testing.T, f *sessionFixture, what string, names ...string) {
	t.Helper()
	eventually(t, f.tt, what, func() bool { return slices.Equal(chatTabNames(f.tt), names) })
}

// waitSelectedTab waits until the named tab is the active one.
func waitSelectedTab(t *testing.T, f *sessionFixture, what, name string) {
	t.Helper()
	eventually(t, f.tt, what, func() bool { return slices.Equal(selectedChatTabNames(f.tt), []string{name}) })
}

// newHomeTab clicks the strip's New tab (+) button: a fresh Home tab is
// appended at the end of the strip and made active.
func newHomeTab(t *testing.T, f *sessionFixture) {
	t.Helper()
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	f.tt.Frame()
}

// clickAgentCard clicks the agent card titled title in the Agents directory.
func clickAgentCard(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	card, ok := tt.AccessByRole(ui.RoleButton, title)
	if !ok {
		t.Fatalf("no agent card titled %q; texts %q", title, tt.Texts())
	}
	tt.ClickAt(card.Bounds.Center())
	tt.Frame()
}

// openAgentInNewTab opens a fresh Home tab (the strip's +) and navigates it
// to the agent titled agent's new chat through the Agents directory.
func openAgentInNewTab(t *testing.T, f *sessionFixture, agent string) {
	t.Helper()
	newHomeTab(t, f)
	clickShellRow(t, f.tt, "Agents")
	f.tt.Frame()
	eventually(t, f.tt, "the agents directory", func() bool { return f.tt.HasExactText(agent) })
	clickAgentCard(t, f.tt, agent)
}

// openFirstTopic opens the agent's chat from the Agents directory and then
// the conversation titled title in that tab.
func openFirstTopic(t *testing.T, f *sessionFixture, agent, title string) {
	t.Helper()
	openChat(t, f, agent)
	waitConversations(t, f, title)
	clickConversationRow(t, f.tt, title)
	f.tt.Frame()
}

// openTopicInNewTab opens a fresh Home tab (the strip's +) and navigates it
// to the conversation titled title of the agent titled agent.
func openTopicInNewTab(t *testing.T, f *sessionFixture, agent, title string) {
	t.Helper()
	openAgentInNewTab(t, f, agent)
	waitConversations(t, f, title)
	clickConversationRow(t, f.tt, title)
	f.tt.Frame()
}

// TestShellChatTabsStripAfterOpeningAgent checks that the window's tab strip
// sits in the title bar on every screen: a window opens on one Home tab; a
// screen the user opens — an agent's new chat here — is the active tab's
// route, titled by the route's meta (the agent's name), with the New tab
// button after the tabs, all in the title bar above the message list.
func TestShellChatTabsStripAfterOpeningAgent(t *testing.T) {
	f := tabsFixture(t, nil)
	// At boot the window holds one Home tab, shown in the title bar.
	waitTabs(t, f, "the Home tab at start", "Home")
	waitSelectedTab(t, f, "the Home tab active at start", "Home")

	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	strip, ok := tabStrip(f.tt)
	if !ok {
		t.Fatalf("tab strip missing after opening an agent; texts %q", f.tt.Texts())
	}
	if strip.Bounds.W <= 0 || strip.Bounds.H <= 0 {
		t.Errorf("tab strip has no box: %+v", strip.Bounds)
	}
	// Opening the agent navigated the active tab to the agent's new-chat
	// route, titled by the agent's name.
	waitTabs(t, f, "the agent's new-chat tab", "Researcher")
	waitSelectedTab(t, f, "the agent's new-chat tab active", "Researcher")
	add, ok := f.tt.AccessByRole(ui.RoleButton, "New tab")
	if !ok {
		t.Fatalf("New tab button missing; texts %q", f.tt.Texts())
	}
	messages, ok := f.tt.AccessByRole(ui.RoleList, "Messages")
	if !ok {
		t.Fatalf("Messages list missing; texts %q", f.tt.Texts())
	}
	if strip.Bounds.Y >= messages.Bounds.Y {
		t.Errorf("tab strip at y=%.1f is not above the message list at y=%.1f", strip.Bounds.Y, messages.Bounds.Y)
	}
	if add.Bounds.Y >= messages.Bounds.Y {
		t.Errorf("New tab button at y=%.1f is not above the message list at y=%.1f", add.Bounds.Y, messages.Bounds.Y)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsOpenConversationsAndSwitch checks that opening a
// conversation from the list navigates the active tab to its route — the
// tab's title becomes "<conversation> · <agent>" — rather than adding a tab,
// and that a new tab from + opens Home while the strip keeps the previous
// tab, whose conversation comes back when its tab is clicked.
func TestShellChatTabsOpenConversationsAndSwitch(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's route in the active tab", "Alpha chat · Researcher")
	waitSelectedTab(t, f, "Alpha chat active", "Alpha chat · Researcher")
	eventually(t, f.tt, "Alpha chat's messages in its tab", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	if got := activeTabTopic(f.sh); got != "t-1" {
		t.Errorf("active tab conversation = %q, want t-1", got)
	}

	// Another conversation from the list replaces the active tab's route
	// (one tab, as LobeHub navigates the active tab's router).
	clickConversationRow(t, f.tt, "Beta chat")
	waitTabs(t, f, "Beta chat in the same tab", "Beta chat · Researcher")
	waitSelectedTab(t, f, "Beta chat active", "Beta chat · Researcher")
	eventually(t, f.tt, "Beta chat's messages", func() bool {
		return f.tt.HasText("Beta answer") && !f.tt.HasText("Alpha answer")
	})
	if got := activeTabTopic(f.sh); got != "t-2" {
		t.Errorf("active tab conversation = %q, want t-2", got)
	}

	// New tab (+) opens a fresh Home tab after it and activates it: the
	// window shows Home and the conversation's tab stays in the strip.
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	waitTabs(t, f, "a Home tab after the conversation", "Beta chat · Researcher", "Home")
	waitSelectedTab(t, f, "the new Home tab active", "Home")
	eventually(t, f.tt, "the Home surface", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt")
		return ok && len(headings(f.tt)) == 1
	})

	// Clicking the conversation's tab brings its route back.
	if err := f.tt.Click("Beta chat · Researcher"); err != nil {
		t.Fatalf("click Beta chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Beta chat active again", "Beta chat · Researcher")
	eventually(t, f.tt, "Beta chat's messages after the switch", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Beta chat" && f.tt.HasText("Beta answer")
	})
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Beta chat · Researcher", "Home"}) {
		t.Errorf("tabs after switching = %q, want the conversation then Home", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsKeepDraftAndModel checks that each tab keeps its own
// route — a conversation with its own composer draft and model when its tab
// is activated again.
func TestShellChatTabsKeepDraftAndModel(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{
				Id:       "t-1",
				Title:    strptr("Pinned chat"),
				Model:    strptr("claude-fable-5"),
				Provider: strptr("anthropic"),
			},
			sessiontest.Topic{Id: "t-2", Title: strptr("Plain chat")},
		)
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Pinned answer")})
		s.SetMessages("t-2", sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Plain answer")})
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Pinned chat", "Plain chat")

	clickConversationRow(t, f.tt, "Pinned chat")
	eventually(t, f.tt, "the pinned conversation's messages", func() bool {
		return f.tt.HasText("Pinned answer")
	})
	typeComposer(t, f, "pinned draft")
	if got := modelButtonLabel(t, f.tt); got != "Claude Fable 5 High" {
		t.Fatalf("model label in Pinned chat = %q, want Claude Fable 5 High", got)
	}

	// A second tab on Plain chat.
	openTopicInNewTab(t, f, "Researcher", "Plain chat")
	waitTabs(t, f, "Pinned chat and Plain chat tabs", "Pinned chat · Researcher", "Plain chat · Researcher")
	waitSelectedTab(t, f, "Plain chat tab active", "Plain chat · Researcher")
	eventually(t, f.tt, "the plain conversation's messages", func() bool {
		return f.tt.HasText("Plain answer")
	})
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer in Plain chat = %q, want empty", got)
	}
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Errorf("model label in Plain chat = %q, want the agent's GPT-4o", got)
	}
	typeComposer(t, f, "plain draft")

	// Back to the first tab: its messages, draft and pinned model show again.
	if err := f.tt.Click("Pinned chat · Researcher"); err != nil {
		t.Fatalf("click Pinned chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Pinned chat active", "Pinned chat · Researcher")
	eventually(t, f.tt, "Pinned chat's own draft and model", func() bool {
		return f.tt.HasText("Pinned answer") && composerValue(t, f) == "pinned draft" &&
			modelButtonLabel(t, f.tt) == "Claude Fable 5 High"
	})
	if err := f.tt.Click("Plain chat · Researcher"); err != nil {
		t.Fatalf("click Plain chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Plain chat active", "Plain chat · Researcher")
	eventually(t, f.tt, "Plain chat's own draft and model", func() bool {
		return f.tt.HasText("Plain answer") && composerValue(t, f) == "plain draft" &&
			modelButtonLabel(t, f.tt) == "GPT-4o"
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsNewChatButton checks the strip's + button (New tab): it
// opens a fresh Home tab at the end of the strip and activates it — even
// when the window already has a Home tab — the window shows Home, and the
// chat's New chat control / Start new topic navigates the active tab to the
// open agent's new-chat route with its draft.
func TestShellChatTabsNewChatButton(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	waitTabs(t, f, "the Home tab after Researcher's new chat", "Researcher", "Home")
	waitSelectedTab(t, f, "the Home tab active", "Home")
	eventually(t, f.tt, "the Home surface", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt")
		return ok
	})
	if f.sh.chatOpen.Peek() {
		t.Errorf("chat still open on the Home tab")
	}

	// Pressing + again adds another fresh Home tab (LobeHub's addNewTab
	// always creates a new tab, even for the same route).
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab again: %v", err)
	}
	waitTabs(t, f, "a second Home tab", "Researcher", "Home", "Home")
	waitSelectedTab(t, f, "the newest Home tab active", "Home")

	// Back on the agent's new-chat tab: the New chat control is the same
	// route — the tab stays and no extra tab appears.
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher tab: %v", err)
	}
	waitSelectedTab(t, f, "Researcher's new-chat tab active", "Researcher")
	eventually(t, f.tt, "the agent's new-chat view", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Researcher"
	})
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Researcher", "Home", "Home"}) {
		t.Errorf("tabs = %q, want Researcher and two Home tabs", got)
	}

	// The new chat holds its own draft; starting a new topic from a saved
	// conversation navigates the active tab back to the agent's new-chat
	// route with that draft.
	typeComposer(t, f, "new chat draft")
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's route in the tab", "Alpha chat · Researcher", "Home", "Home")
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer in Alpha chat = %q, want empty", got)
	}
	clickConversationRow(t, f.tt, "Beta chat")
	waitTabs(t, f, "Beta chat's route in the tab", "Beta chat · Researcher", "Home", "Home")
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	waitTabs(t, f, "the tab back on the agent's new chat", "Researcher", "Home", "Home")
	waitSelectedTab(t, f, "the new-chat tab active", "Researcher")
	eventually(t, f.tt, "the agent's new-chat view with its draft", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Researcher" && composerValue(t, f) == "new chat draft"
	})
	if got := f.sh.chatTopicId.Peek(); got != "" {
		t.Errorf("conversation after New chat = topic %q, want a new chat", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsCloseButtons checks closing tabs: a tab's close button
// (Close <title>) closes an inactive tab leaving the active tab as it is,
// closes the active tab onto its neighbour — the tab to the right, or the
// one to the left when it was the last — while a lone tab is not closable
// (LobeHub's isTabClosable) and offers no close control at all.
func TestShellChatTabsCloseButtons(t *testing.T) {
	f := tabsFixture(t, nil)
	// Three tabs: Alpha chat, Beta chat and a Home tab, the Home tab active.
	openFirstTopic(t, f, "Researcher", "Alpha chat")
	waitTabs(t, f, "Alpha chat in the only tab", "Alpha chat · Researcher")
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	waitTabs(t, f, "Alpha and Beta chat tabs", "Alpha chat · Researcher", "Beta chat · Researcher")
	waitSelectedTab(t, f, "Beta chat active", "Beta chat · Researcher")
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })
	newHomeTab(t, f)
	waitTabs(t, f, "Home after the conversations", "Alpha chat · Researcher", "Beta chat · Researcher", "Home")
	waitSelectedTab(t, f, "the Home tab active", "Home")

	// Closing an inactive tab leaves the active tab and its view as they are.
	if err := f.tt.Click("Close Alpha chat · Researcher"); err != nil {
		t.Fatalf("click Close Alpha chat: %v", err)
	}
	waitTabs(t, f, "Alpha chat closed", "Beta chat · Researcher", "Home")
	waitSelectedTab(t, f, "the Home tab stays active", "Home")

	// Closing the active tab makes the next tab to its right active.
	if err := f.tt.Click("Close Home"); err != nil {
		t.Fatalf("click Close Home: %v", err)
	}
	waitTabs(t, f, "Home closed", "Beta chat · Researcher")
	waitSelectedTab(t, f, "Beta chat active after its right neighbour closed", "Beta chat · Researcher")
	eventually(t, f.tt, "Beta chat's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Beta chat" && f.tt.HasText("Beta answer")
	})

	// Closing the last active tab falls to the tab to the left.
	openTopicInNewTab(t, f, "Researcher", "Gamma chat")
	waitTabs(t, f, "Gamma chat after Beta chat", "Beta chat · Researcher", "Gamma chat · Researcher")
	waitSelectedTab(t, f, "Gamma chat active", "Gamma chat · Researcher")
	if err := f.tt.Click("Close Gamma chat · Researcher"); err != nil {
		t.Fatalf("click Close Gamma chat: %v", err)
	}
	waitTabs(t, f, "Gamma chat closed from the end", "Beta chat · Researcher")
	waitSelectedTab(t, f, "the tab to the left (Beta chat) active", "Beta chat · Researcher")
	eventually(t, f.tt, "Beta chat's messages after the last tab closed", func() bool {
		return f.tt.HasText("Beta answer")
	})

	// A lone tab is not closable (LobeHub's isTabClosable): the strip
	// offers no close control for Beta chat and keeps it, the + button
	// still there for another tab.
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Close Beta chat · Researcher"); ok {
		t.Errorf("Close control offered for the lone tab Beta chat · Researcher; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Close Beta chat · Researcher"); err == nil {
		t.Errorf("clicked a close control for the lone tab Beta chat · Researcher")
	}
	f.tt.Frame()
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Beta chat · Researcher"}) {
		t.Errorf("tabs with Beta chat alone = %q, want [Beta chat · Researcher] (a lone tab cannot be closed)", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New tab"); !ok {
		t.Errorf("New tab button missing with a lone tab; texts %q", f.tt.Texts())
	}

	// A new tab then closing it returns to the lone Beta chat tab.
	newHomeTab(t, f)
	waitTabs(t, f, "Home beside Beta chat", "Beta chat · Researcher", "Home")
	if err := f.tt.Click("Close Home"); err != nil {
		t.Fatalf("click Close Home: %v", err)
	}
	waitTabs(t, f, "Home closed, Beta chat left alone", "Beta chat · Researcher")
	waitSelectedTab(t, f, "Beta chat active again", "Beta chat · Researcher")
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsPerAgent checks that the window's tabs are global across
// agents and routes: a tab holds an agent's conversation in one and another
// agent's in the next, switching between them shows each agent's chat, and
// signing out resets the window to one tab on the screen shown.
func TestShellChatTabsPerAgent(t *testing.T) {
	f := newSignInFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""),
			chatAgent("agt-2", "Writer", "openai", "gpt-4o", ""),
		)
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("Alpha chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Beta chat")},
		)
		s.SetTopics("agt-2", sessiontest.Topic{Id: "t-4", Title: strptr("Delta chat")})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Alpha answer")})
		s.SetMessages("t-2", sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Beta answer")})
		s.SetMessages("t-4", sessiontest.Message{Id: "m-4", Role: "assistant", Content: strptr("Delta answer")})
	})
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	eventually(t, f.tt, "signed in", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	clickShellRow(t, f.tt, "Agents")
	eventually(t, f.tt, "the agents", func() bool { return f.tt.HasExactText("Researcher") })
	clickAgentCard(t, f.tt, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat")

	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", "Alpha chat · Researcher")
	waitSelectedTab(t, f, "Alpha chat active", "Alpha chat · Researcher")

	// A second tab opens Writer's conversation beside it: the strip holds
	// both agents' conversations at once.
	openTopicInNewTab(t, f, "Writer", "Delta chat")
	waitTabs(t, f, "Alpha chat and Delta chat tabs", "Alpha chat · Researcher", "Delta chat · Writer")
	waitSelectedTab(t, f, "Delta chat active", "Delta chat · Writer")
	eventually(t, f.tt, "Delta chat's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Delta chat" && f.tt.HasText("Delta answer")
	})

	// Switching back to the first tab shows Researcher's conversation.
	if err := f.tt.Click("Alpha chat · Researcher"); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Alpha chat active again", "Alpha chat · Researcher")
	eventually(t, f.tt, "Alpha chat's messages after the switch", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})

	// Signing out resets the window to one tab on the Settings screen.
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click the agent sidebar footer Settings: %v", err)
	}
	eventually(t, f.tt, "the settings surface", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Sign out")
		return ok
	})
	if err := f.tt.Click("Sign out"); err != nil {
		t.Fatalf("click Sign out: %v", err)
	}
	eventually(t, f.tt, "signed out", func() bool {
		_, ok := f.tt.Find("Sign in")
		return ok && !f.tt.HasText("Signed in to ")
	})
	if got := f.sh.chatTabs.Peek(); len(got) != 1 || got[0].route.section != "settings" {
		t.Errorf("tabs after Sign out = %+v, want the one Settings tab", got)
	}
	if got := chatTabNames(f.tt); len(got) != 1 {
		t.Errorf("tabs shown after Sign out = %q, want one tab", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsFirstSendBecomesTopicTab checks that a conversation
// started in the new chat takes the active tab's route and title when the
// first send creates its topic, and that the new-chat route in another tab
// does the same.
func TestShellChatTabsFirstSendBecomesTopicTab(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the empty conversations", func() bool {
		return hasEmptyTopicsRow(f.tt)
	})
	waitTabs(t, f, "the agent's new-chat tab", "Researcher")

	// A send from the new-chat route turns it into the created
	// conversation's route and title.
	sendChatMessage(t, f, "Fresh question")
	eventually(t, f.tt, "the fresh conversation's reply and save", func() bool {
		return !f.sh.chatStreaming.Peek() && f.sh.chatSaveTopicId == "t-new-1" &&
			len(f.sh.chatMessages.Peek()) == 2 && len(trpcRequestsFor(f.stub, "topic.createTopic")) == 1
	})
	waitTabs(t, f, "the created conversation's tab", "Fresh question · Researcher")
	waitSelectedTab(t, f, "the created conversation's tab active", "Fresh question · Researcher")
	if got := activeTabTopic(f.sh); got != "t-new-1" {
		t.Errorf("active tab conversation after the first send = %q, want t-new-1", got)
	}

	// A second conversation from a fresh Home tab: + opens Home, the agent
	// is opened again and the first send creates the second conversation.
	f.stub.SetChatChunks("Second reply")
	newHomeTab(t, f)
	waitTabs(t, f, "the Home tab beside the first conversation", "Fresh question · Researcher", "Home")
	waitSelectedTab(t, f, "the Home tab active", "Home")
	clickShellRow(t, f.tt, "Agents")
	eventually(t, f.tt, "the agents directory", func() bool { return f.tt.HasExactText("Researcher") })
	clickAgentCard(t, f.tt, "Researcher")
	eventually(t, f.tt, "the agent's conversations", func() bool { return f.tt.HasExactText("Fresh question") })
	waitTabs(t, f, "the new chat in the second tab", "Fresh question · Researcher", "Researcher")
	waitSelectedTab(t, f, "the second tab on the agent's new chat", "Researcher")
	sendChatMessage(t, f, "Second question")
	eventually(t, f.tt, "the second conversation's reply and save", func() bool {
		return !f.sh.chatStreaming.Peek() && f.sh.chatSaveTopicId == "t-new-2" &&
			len(f.sh.chatMessages.Peek()) == 2 && len(trpcRequestsFor(f.stub, "topic.createTopic")) == 2
	})
	waitTabs(t, f, "the second tab renamed to the created conversation", "Fresh question · Researcher", "Second question · Researcher")
	waitSelectedTab(t, f, "the created conversation's tab active", "Second question · Researcher")
	if got := activeTabTopic(f.sh); got != "t-new-2" {
		t.Errorf("active tab conversation after the second send = %q, want t-new-2", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// middleClickTab middle-clicks the tab strip's tab titled name: a press
// and release of the middle pointer button at the tab's centre, as a
// mouse's middle click.
func middleClickTab(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	tab, ok := tt.AccessByRole(ui.RoleTab, name)
	if !ok {
		t.Fatalf("no tab titled %q to middle-click; texts %q", name, tt.Texts())
	}
	at := tab.Bounds.Center()
	tt.PressButton(at, 2, 1)
	tt.ReleaseButton(at, 2)
	tt.Frame()
}

// tabBounds returns the boxes of the strip's RoleTab elements by name.
func tabBounds(tt *ui.Tester) map[string]ui.Rect {
	out := map[string]ui.Rect{}
	for _, a := range chatTabs(tt) {
		out[a.Name] = a.Bounds
	}
	return out
}

// overflowControl returns the strip's overflow control — the button named
// "N more tabs" — when it shows one.
func overflowControl(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && strings.HasSuffix(a.Name, " more tabs") {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// TestShellChatTabsLoneTabIsNotClosable checks LobeHub's isTabClosable
// rule in the strip: with one tab open it offers no close control for that
// tab — the tab stays as it is — and once a second tab opens every tab
// offers its close control, the second tab's close leaving a lone tab with
// none again.
func TestShellChatTabsLoneTabIsNotClosable(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's lone tab", "Alpha chat · Researcher")
	waitSelectedTab(t, f, "Alpha chat active", "Alpha chat · Researcher")
	eventually(t, f.tt, "Alpha chat's messages", func() bool { return f.tt.HasText("Alpha answer") })

	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Close Alpha chat · Researcher"); ok {
		t.Errorf("Close control offered for the lone tab Alpha chat · Researcher; texts %q", f.tt.Texts())
	}

	newHomeTab(t, f)
	waitTabs(t, f, "a Home tab beside Alpha chat", "Alpha chat · Researcher", "Home")
	eventually(t, f.tt, "both tabs' close controls", func() bool {
		_, alpha := f.tt.AccessByRole(ui.RoleButton, "Close Alpha chat · Researcher")
		_, home := f.tt.AccessByRole(ui.RoleButton, "Close Home")
		return alpha && home
	})
	if err := f.tt.Click("Close Home"); err != nil {
		t.Fatalf("click Close Home: %v", err)
	}
	waitTabs(t, f, "Home closed", "Alpha chat · Researcher")
	waitSelectedTab(t, f, "Alpha chat active after the close", "Alpha chat · Researcher")
	eventually(t, f.tt, "the lone tab's close control gone again", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Close Alpha chat · Researcher")
		return !ok
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsMiddleClickCloses checks that middle-clicking a tab
// closes it as its close control does (LobeHub's TabItem handleAuxClick):
// an inactive tab closes leaving the active tab and its screen as they are,
// the active tab closes onto its neighbour, and the lone-tab rule holds for
// a middle-click as it does for the close control.
func TestShellChatTabsMiddleClickCloses(t *testing.T) {
	f := tabsFixture(t, nil)
	openFirstTopic(t, f, "Researcher", "Alpha chat")
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	waitTabs(t, f, "Alpha and Beta chat tabs", "Alpha chat · Researcher", "Beta chat · Researcher")
	newHomeTab(t, f)
	waitTabs(t, f, "Home after the conversations", "Alpha chat · Researcher", "Beta chat · Researcher", "Home")
	waitSelectedTab(t, f, "Home tab active", "Home")

	// An inactive tab: it closes, the active tab and its screen stay.
	middleClickTab(t, f.tt, "Beta chat · Researcher")
	waitTabs(t, f, "Beta chat closed by the middle click", "Alpha chat · Researcher", "Home")
	waitSelectedTab(t, f, "Home stays active", "Home")

	// The active tab: it closes and the tab to its left takes over.
	middleClickTab(t, f.tt, "Home")
	waitTabs(t, f, "Home closed by the middle click", "Alpha chat · Researcher")
	waitSelectedTab(t, f, "the tab to the left (Alpha chat) active", "Alpha chat · Researcher")
	eventually(t, f.tt, "Alpha chat's messages after the middle-click close", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})

	// The lone tab: a middle click closes nothing.
	middleClickTab(t, f.tt, "Alpha chat · Researcher")
	f.tt.Frame()
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Alpha chat · Researcher"}) {
		t.Errorf("tabs after middle-clicking the lone tab = %q, want [Alpha chat · Researcher]", got)
	}
	waitSelectedTab(t, f, "Alpha chat still active", "Alpha chat · Researcher")
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsKeyboardShortcuts checks LobeHub's desktopTabScope
// shortcuts in the tab strip: Cmd/Ctrl+1–8 switch to that tab of the
// window's tabs when it has one, Cmd/Ctrl+9 to its last tab as in browsers
// (a digit past the tabs changes nothing), Ctrl+Tab cycles to the next tab
// and Ctrl+Shift+Tab to the previous, both wrapping around at the ends —
// each switching the window to that tab's route.
func TestShellChatTabsKeyboardShortcuts(t *testing.T) {
	f := tabsFixture(t, nil)
	openFirstTopic(t, f, "Researcher", "Alpha chat")
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	openTopicInNewTab(t, f, "Researcher", "Gamma chat")
	waitTabs(t, f, "Alpha, Beta and Gamma chat tabs",
		"Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher")
	waitSelectedTab(t, f, "Gamma chat active", "Gamma chat · Researcher")
	eventually(t, f.tt, "Gamma chat's messages", func() bool { return f.tt.HasText("Gamma answer") })

	// Cmd/Ctrl+1 switches to the first tab and shows its conversation.
	f.tt.Key(ui.Cmd, ui.Key1)
	waitSelectedTab(t, f, "Alpha chat active on Cmd/Ctrl+1", "Alpha chat · Researcher")
	eventually(t, f.tt, "Alpha chat's messages on Cmd/Ctrl+1", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})

	// Cmd/Ctrl+2 to the second, Cmd/Ctrl+3 to the third.
	f.tt.Key(ui.Cmd, ui.Key2)
	waitSelectedTab(t, f, "Beta chat active on Cmd/Ctrl+2", "Beta chat · Researcher")
	f.tt.Key(ui.Cmd, ui.Key3)
	waitSelectedTab(t, f, "Gamma chat active on Cmd/Ctrl+3", "Gamma chat · Researcher")

	// A digit past the window's tabs changes nothing.
	f.tt.Key(ui.Cmd, ui.Key4)
	f.tt.Frame()
	waitSelectedTab(t, f, "Gamma chat still active on Cmd/Ctrl+4", "Gamma chat · Researcher")

	// Cmd/Ctrl+9 switches to the last tab, as in browsers.
	f.tt.Key(ui.Cmd, ui.Key1)
	waitSelectedTab(t, f, "Alpha chat active on Cmd/Ctrl+1 again", "Alpha chat · Researcher")
	f.tt.Key(ui.Cmd, ui.Key9)
	waitSelectedTab(t, f, "the last tab (Gamma chat) active on Cmd/Ctrl+9", "Gamma chat · Researcher")

	// Ctrl+Tab cycles to the next tab, wrapping from the last to the first.
	f.tt.Key(ui.Ctrl, ui.KeyTab)
	waitSelectedTab(t, f, "Alpha chat active on Ctrl+Tab from the last tab", "Alpha chat · Researcher")
	eventually(t, f.tt, "Alpha chat's messages after Ctrl+Tab wrapped", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	f.tt.Key(ui.Ctrl, ui.KeyTab)
	waitSelectedTab(t, f, "Beta chat active on Ctrl+Tab", "Beta chat · Researcher")

	// Ctrl+Shift+Tab cycles back, wrapping from the first to the last.
	f.tt.Key(ui.Ctrl|ui.Shift, ui.KeyTab)
	waitSelectedTab(t, f, "Alpha chat active on Ctrl+Shift+Tab", "Alpha chat · Researcher")
	f.tt.Key(ui.Ctrl|ui.Shift, ui.KeyTab)
	waitSelectedTab(t, f, "the last tab (Gamma chat) active on Ctrl+Shift+Tab from the first", "Gamma chat · Researcher")
	eventually(t, f.tt, "Gamma chat's messages after Ctrl+Shift+Tab wrapped", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Gamma chat" && f.tt.HasText("Gamma answer")
	})

	// The shortcuts work while the composer has the focus too, as
	// desktopTabScope enables them on form tags.
	typeComposer(t, f, "typing")
	f.tt.Key(ui.Ctrl|ui.Shift, ui.KeyTab)
	waitSelectedTab(t, f, "Beta chat active on Ctrl+Shift+Tab from the composer", "Beta chat · Researcher")
	f.tt.Key(ui.Cmd, ui.Key3)
	waitSelectedTab(t, f, "Gamma chat active on Cmd/Ctrl+3 from the composer", "Gamma chat · Researcher")
	if got := composerValue(t, f); got != "typing" {
		t.Errorf("composer after the shortcut switches = %q, want %q", got, "typing")
	}

	// The hotspots are the window's: back at the Agents directory they
	// still switch tabs.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	f.tt.Frame()
	f.tt.Key(ui.Cmd, ui.Key1)
	waitSelectedTab(t, f, "Alpha chat active on Cmd/Ctrl+1 from the Agents list", "Alpha chat · Researcher")
	eventually(t, f.tt, "Alpha chat's messages from the shortcut", func() bool { return f.tt.HasText("Alpha answer") })
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// resizeForStrip gives the window's tab strip width DIPs: the title bar
// holds NavigationBar (titleBarNavWidth) at the left and the status icon, the
// divider and the window controls at the right, with 12 DIPs of padding, so
// the window is the strip width plus what those take.
func resizeForStrip(t *testing.T, tt *ui.Tester, width float32) {
	t.Helper()
	tt.Resize(1280, 800)
	tt.Frame()
	strip, ok := tabStrip(tt)
	if !ok {
		t.Fatalf("tab strip missing; texts %q", tt.Texts())
	}
	tt.Resize(1280+width-strip.Bounds.W, 800)
	tt.Frame()
}

// TestShellChatTabsSqueezeAndOverflow checks LobeHub's tab strip layout
// under pressure: the tabs share the strip's width, shrinking from 200
// DIPs toward a 40 DIP floor as more open — the active tab held at 150 —
// and when they cannot all fit at the floor the tabs past the fit go
// behind the overflow control ("N more tabs"), the active tab always
// shown; the overflow control's menu reaches the hidden tabs, and widening
// the strip brings them all back out.
func TestShellChatTabsSqueezeAndOverflow(t *testing.T) {
	const count = 16
	f := avatarTabsFixture(t, count)
	openTopicTabs(t, f, count)
	all := make([]string, 0, count)
	for i := 1; i <= count; i++ {
		all = append(all, topicTabName(i))
	}

	// In the default 1280 DIP window all 16 tabs fit, squeezed far below
	// LobeHub's 200 DIP maximum and no narrower than the 40 DIP minimum,
	// with the active tab held at 150.
	eventually(t, f.tt, "all 16 tabs in the strip", func() bool { return slices.Equal(chatTabNames(f.tt), all) })
	if ov, ok := overflowControl(f.tt); ok {
		t.Errorf("overflow control %q shown with every tab visible at %+v", ov.Name, ov.Bounds)
	}
	bounds := tabBounds(f.tt)
	for _, name := range all {
		w := bounds[name].W
		if w < chatTabMinWidth-0.5 || w > chatTabMaxWidth+0.5 {
			t.Errorf("tab %q width = %v, want between %d and %d DIPs", name, w, chatTabMinWidth, chatTabMaxWidth)
		}
		if name == all[len(all)-1] {
			if w < chatTabActiveMinWidth-0.5 || w > chatTabActiveMinWidth+1 {
				t.Errorf("active tab %q width = %v, want the active tab held at %d DIPs", name, w, chatTabActiveMinWidth)
			}
			continue
		}
		if w >= chatTabMaxWidth {
			t.Errorf("tab %q width = %v with 16 tabs open, want it squeezed below the %d DIP maximum", name, w, chatTabMaxWidth)
		}
	}

	// At the window's 960 DIP minimum the strip cannot show all 16 at the
	// 40 DIP floor: the tabs past the fit go behind the overflow control —
	// the active tab still shown — and the strip's content ends at its
	// edge instead of running past it.
	f.tt.Resize(960, 600)
	eventually(t, f.tt, "the 7 more tabs overflow control", func() bool {
		ov, ok := overflowControl(f.tt)
		return ok && ov.Name == "7 more tabs"
	})
	strip, ok := tabStrip(f.tt)
	if !ok {
		t.Fatalf("tab strip missing; texts %q", f.tt.Texts())
	}
	visible := chatTabNames(f.tt)
	if len(visible) != 9 {
		t.Errorf("visible tabs at 960 DIPs = %q, want 9 of the 16", visible)
	}
	if len(visible) == 0 || visible[len(visible)-1] != topicTabName(count) {
		t.Errorf("visible tabs at 960 DIPs = %q, want the active last tab shown", visible)
	}
	shown := map[string]bool{}
	for _, name := range visible {
		shown[name] = true
	}
	bounds = tabBounds(f.tt)
	for _, name := range visible {
		r := bounds[name]
		if r.W < chatTabMinWidth-0.5 || r.W > chatTabMaxWidth+0.5 {
			t.Errorf("visible tab %q width = %v, want between %d and %d DIPs", name, r.W, chatTabMinWidth, chatTabMaxWidth)
		}
		if r.X+r.W > strip.Bounds.X+strip.Bounds.W+0.5 {
			t.Errorf("tab %q ends at %.1f, past the strip's end %.1f", name, r.X+r.W, strip.Bounds.X+strip.Bounds.W)
		}
	}
	var hidden []string
	for _, name := range all {
		if !shown[name] {
			hidden = append(hidden, name)
		}
	}
	wantHidden := []string{
		topicTabName(9), topicTabName(10), topicTabName(11), topicTabName(12),
		topicTabName(13), topicTabName(14), topicTabName(15),
	}
	if !slices.Equal(hidden, wantHidden) {
		t.Errorf("tabs hidden behind the overflow control = %q, want %q", hidden, wantHidden)
	}
	ov, _ := overflowControl(f.tt)
	if ov.Bounds.X < strip.Bounds.X || ov.Bounds.X+ov.Bounds.W > strip.Bounds.X+strip.Bounds.W+0.5 {
		t.Errorf("overflow control at %.1f..%.1f lies outside the strip %.1f..%.1f",
			ov.Bounds.X, ov.Bounds.X+ov.Bounds.W, strip.Bounds.X, strip.Bounds.X+strip.Bounds.W)
	}

	// The overflow control reaches the hidden tabs: its menu lists them in
	// strip order, and picking one activates that tab, which the strip
	// then shows as its active tab.
	if err := f.tt.Click("7 more tabs"); err != nil {
		t.Fatalf("click the overflow control: %v", err)
	}
	var menu []string
	for _, a := range f.tt.AccessAll() {
		if a.Role == ui.RoleMenuItem {
			menu = append(menu, a.Name)
		}
	}
	if !slices.Equal(menu, wantHidden) {
		t.Errorf("overflow menu items = %q, want the hidden tabs %q", menu, wantHidden)
	}
	item, ok := f.tt.AccessByRole(ui.RoleMenuItem, topicTabName(13))
	if !ok {
		t.Fatalf("overflow menu lacks the hidden Topic 13; texts %q", f.tt.Texts())
	}
	f.tt.ClickAt(item.Bounds.Center())
	eventually(t, f.tt, "Topic 13 active from the overflow menu", func() bool {
		return activeTabTopic(f.sh) == "t-13"
	})
	waitSelectedTab(t, f, "Topic 13's tab selected and shown", topicTabName(13))
	if visible := chatTabNames(f.tt); !slices.Contains(visible, topicTabName(13)) {
		t.Errorf("tabs after picking hidden Topic 13 = %q, want Topic 13 shown", visible)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleMenuItem, topicTabName(13)); ok {
		t.Errorf("overflow menu still open after picking Topic 13")
	}

	// Back at 1280 DIPs every tab fits again and the overflow control goes.
	f.tt.Resize(1280, 800)
	eventually(t, f.tt, "every tab back in the strip", func() bool { return slices.Equal(chatTabNames(f.tt), all) })
	if ov, ok := overflowControl(f.tt); ok {
		t.Errorf("overflow control %q still shown after widening; texts %q", ov.Name, f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
