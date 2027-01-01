package shell

import (
	"slices"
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
// Conversations column — the column's own text left of the Messages list,
// not the tab of the same name the strip shows nor a message of that text.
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

// TestShellChatTabsStripAfterOpeningAgent checks that opening an agent's
// chat shows the browser-style tab strip above the chat view — a tab list
// with its New tab button and no tabs yet — above the conversations and
// message columns.
func TestShellChatTabsStripAfterOpeningAgent(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	strip, ok := tabStrip(f.tt)
	if !ok {
		t.Fatalf("tab strip missing after opening an agent; texts %q", f.tt.Texts())
	}
	if strip.Bounds.W <= 0 || strip.Bounds.H <= 0 {
		t.Errorf("tab strip has no box: %+v", strip.Bounds)
	}
	if got := chatTabNames(f.tt); len(got) != 0 {
		t.Errorf("tabs before any conversation opens = %q, want none", got)
	}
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
// conversation from the Conversations column opens its tab at the end of
// the strip and activates it, that opening an already open conversation
// activates its existing tab without adding another, and that clicking a
// tab switches the chat view to its conversation and makes it active.
func TestShellChatTabsOpenConversationsAndSwitch(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", "Alpha chat")
	waitSelectedTab(t, f, "Alpha chat active", "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages in its tab", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	if got := f.sh.chatTabActive.Peek(); got != "t-1" {
		t.Errorf("active tab id = %q, want t-1", got)
	}

	// A second conversation appends its tab after the first and activates it.
	clickConversationRow(t, f.tt, "Beta chat")
	waitTabs(t, f, "tabs in the order opened", "Alpha chat", "Beta chat")
	waitSelectedTab(t, f, "Beta chat active", "Beta chat")
	eventually(t, f.tt, "Beta chat's messages", func() bool {
		return f.tt.HasText("Beta answer") && !f.tt.HasText("Alpha answer")
	})
	if got := f.sh.chatTabActive.Peek(); got != "t-2" {
		t.Errorf("active tab id = %q, want t-2", got)
	}

	// Clicking the first tab switches the chat view to its conversation and
	// makes it the active tab.
	if err := f.tt.Click("Alpha chat"); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Alpha chat active again", "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages after the switch", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Alpha chat", "Beta chat"}) {
		t.Errorf("tabs after switching = %q, want [Alpha chat Beta chat] (no duplicate, same order)", got)
	}

	// Opening a conversation that is already open from the Conversations
	// column activates its existing tab instead of adding another.
	clickConversationRow(t, f.tt, "Beta chat")
	waitSelectedTab(t, f, "Beta chat's existing tab activated", "Beta chat")
	eventually(t, f.tt, "Beta chat's messages after re-opening", func() bool {
		return f.tt.HasText("Beta answer")
	})
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Alpha chat", "Beta chat"}) {
		t.Errorf("tabs after re-opening Beta chat = %q, want [Alpha chat Beta chat]", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsKeepDraftAndModel checks that each tab's conversation
// comes back with its own composer draft and model when its tab is
// activated again.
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

	clickConversationRow(t, f.tt, "Plain chat")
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
	if err := f.tt.Click("Pinned chat"); err != nil {
		t.Fatalf("click Pinned chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Pinned chat active", "Pinned chat")
	eventually(t, f.tt, "Pinned chat's own draft and model", func() bool {
		return f.tt.HasText("Pinned answer") && composerValue(t, f) == "pinned draft" &&
			modelButtonLabel(t, f.tt) == "Claude Fable 5 High"
	})
	if err := f.tt.Click("Plain chat"); err != nil {
		t.Fatalf("click Plain chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Plain chat active", "Plain chat")
	eventually(t, f.tt, "Plain chat's own draft and model", func() bool {
		return f.tt.HasText("Plain answer") && composerValue(t, f) == "plain draft" &&
			modelButtonLabel(t, f.tt) == "GPT-4o"
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsNewChatButton checks the tab strip's + button (New tab):
// it opens the unsaved new chat in a New chat tab and activates it with the
// agent's new-chat draft in the composer, pressing it again keeps the one
// New chat tab, the existing New chat control returns to that tab, and the
// new chat keeps its draft across switches.
func TestShellChatTabsNewChatButton(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	waitTabs(t, f, "the New chat tab", "New chat")
	waitSelectedTab(t, f, "the New chat tab active", "New chat")
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Researcher" {
		t.Errorf("headings after New tab = %q, want [Researcher] (the agent's new chat)", hs)
	}
	if f.sh.chatTopicId.Peek() != "" || f.sh.chatSaveTopicId != "" {
		t.Errorf("conversation after New tab = topic %q save %q, want a new chat",
			f.sh.chatTopicId.Peek(), f.sh.chatSaveTopicId)
	}
	typeComposer(t, f, "new chat draft")
	if got := composerValue(t, f); got != "new chat draft" {
		t.Errorf("composer in the new chat = %q, want %q", got, "new chat draft")
	}

	// Pressing the + button again keeps the one New chat tab.
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab again: %v", err)
	}
	f.tt.Frame()
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"New chat"}) {
		t.Errorf("tabs after a second New tab = %q, want [New chat] (no duplicate)", got)
	}
	if got := composerValue(t, f); got != "new chat draft" {
		t.Errorf("composer after a second New tab = %q, want %q kept", got, "new chat draft")
	}

	// Opening a saved conversation adds its tab after the New chat tab; the
	// New chat control returns to the New chat tab with its draft.
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab after New chat", "New chat", "Alpha chat")
	waitSelectedTab(t, f, "Alpha chat active", "Alpha chat")
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	waitSelectedTab(t, f, "New chat tab active from the New chat control", "New chat")
	f.tt.Frame()
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"New chat", "Alpha chat"}) {
		t.Errorf("tabs after New chat = %q, want [New chat Alpha chat] (no duplicate)", got)
	}
	if got := composerValue(t, f); got != "new chat draft" {
		t.Errorf("composer back in the new chat = %q, want %q", got, "new chat draft")
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Researcher" {
		t.Errorf("headings back in the new chat = %q, want [Researcher]", hs)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsCloseButtons checks closing tabs: a tab's close button
// (Close <title>) closes an inactive tab leaving the active tab as it is,
// closes the active tab onto its neighbour — the tab to the right, or the
// one to the left when it was the last — and closing the last tab returns
// the agent to its new-chat view with no tabs, the strip keeping the + button
// only.
func TestShellChatTabsCloseButtons(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")

	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", "Alpha chat")
	clickConversationRow(t, f.tt, "Beta chat")
	waitTabs(t, f, "Beta chat's tab", "Alpha chat", "Beta chat")
	clickConversationRow(t, f.tt, "Gamma chat")
	waitTabs(t, f, "Gamma chat's tab", "Alpha chat", "Beta chat", "Gamma chat")
	waitSelectedTab(t, f, "Gamma chat active", "Gamma chat")
	eventually(t, f.tt, "Gamma chat's messages", func() bool { return f.tt.HasText("Gamma answer") })

	// Closing an inactive tab leaves the active tab and its view as they are.
	if err := f.tt.Click("Close Alpha chat"); err != nil {
		t.Fatalf("click Close Alpha chat: %v", err)
	}
	waitTabs(t, f, "Alpha chat closed", "Beta chat", "Gamma chat")
	waitSelectedTab(t, f, "Gamma chat stays active", "Gamma chat")
	if !f.tt.HasText("Gamma answer") {
		t.Errorf("Gamma chat's messages lost when closing the inactive Alpha chat; texts %q", f.tt.Texts())
	}

	// Closing the active tab makes the next tab to its right active.
	if err := f.tt.Click("Beta chat"); err != nil {
		t.Fatalf("click Beta chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Beta chat active", "Beta chat")
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })
	if err := f.tt.Click("Close Beta chat"); err != nil {
		t.Fatalf("click Close Beta chat: %v", err)
	}
	waitTabs(t, f, "Beta chat closed", "Gamma chat")
	waitSelectedTab(t, f, "the tab to the right (Gamma chat) active", "Gamma chat")
	eventually(t, f.tt, "Gamma chat's messages after its neighbour closed", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Gamma chat" && f.tt.HasText("Gamma answer")
	})

	// Closing the last active tab falls to the tab to the left.
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat tab after closing the others", "Gamma chat", "Alpha chat")
	waitSelectedTab(t, f, "Alpha chat active", "Alpha chat")
	if err := f.tt.Click("Close Alpha chat"); err != nil {
		t.Fatalf("click Close Alpha chat (last): %v", err)
	}
	waitTabs(t, f, "Alpha chat closed from the end", "Gamma chat")
	waitSelectedTab(t, f, "the tab to the left (Gamma chat) active", "Gamma chat")
	eventually(t, f.tt, "Gamma chat's messages after the last tab closed", func() bool {
		return f.tt.HasText("Gamma answer")
	})

	// Closing the only tab leaves the new-chat view with no tabs, the strip
	// showing the + button only.
	if err := f.tt.Click("Close Gamma chat"); err != nil {
		t.Fatalf("click Close Gamma chat (only tab): %v", err)
	}
	waitTabs(t, f, "the last tab closed")
	eventually(t, f.tt, "the agent's new-chat view with no tabs", func() bool {
		hs := headings(f.tt)
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled && len(hs) == 1 && hs[0] == "Researcher" &&
			f.sh.chatTopicId.Peek() == "" && f.sh.chatSaveTopicId == "" &&
			len(f.sh.chatMessages.Peek()) == 0 && msg.Value == ""
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New tab"); !ok {
		t.Errorf("New tab button missing with no tabs; texts %q", f.tt.Texts())
	}
	if got := chatTabNames(f.tt); len(got) != 0 {
		t.Errorf("tabs after closing the last tab = %q, want none", got)
	}

	// Closing the New chat tab falls to its neighbour and its draft goes.
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	waitTabs(t, f, "the New chat tab", "New chat")
	typeComposer(t, f, "new chat draft")
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat beside the New chat tab", "New chat", "Alpha chat")
	waitSelectedTab(t, f, "Alpha chat active", "Alpha chat")
	if err := f.tt.Click("Close New chat"); err != nil {
		t.Fatalf("click Close New chat: %v", err)
	}
	waitTabs(t, f, "New chat closed", "Alpha chat")
	waitSelectedTab(t, f, "Alpha chat stays active", "Alpha chat")
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsPerAgent checks that tabs belong to their agent: another
// agent starts with no tabs, switching back restores the previous agent's
// tabs with its active tab, and signing out clears all tabs.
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
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	waitConversations(t, f, "Alpha chat", "Beta chat")

	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", "Alpha chat")
	clickConversationRow(t, f.tt, "Beta chat")
	waitTabs(t, f, "Beta chat's tab", "Alpha chat", "Beta chat")
	waitSelectedTab(t, f, "Beta chat active", "Beta chat")

	// Another agent's chat shows its own tabs — none to start.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents list", func() bool { return f.tt.HasExactText("Writer") })
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("click Writer: %v", err)
	}
	eventually(t, f.tt, "Writer's conversations", func() bool { return f.tt.HasExactText("Delta chat") })
	if got := chatTabNames(f.tt); len(got) != 0 {
		t.Errorf("Writer's tabs at start = %q, want none", got)
	}
	clickConversationRow(t, f.tt, "Delta chat")
	waitTabs(t, f, "Delta chat's tab", "Delta chat")
	waitSelectedTab(t, f, "Delta chat active", "Delta chat")

	// Switching back restores Researcher's tabs with its active tab.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents again: %v", err)
	}
	eventually(t, f.tt, "the agents list again", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher again: %v", err)
	}
	waitTabs(t, f, "Researcher's tabs restored", "Alpha chat", "Beta chat")
	waitSelectedTab(t, f, "Researcher's active tab restored", "Beta chat")
	eventually(t, f.tt, "Beta chat's messages after the restore", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Beta chat" && f.tt.HasText("Beta answer")
	})

	// Signing out clears all tabs.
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
	if len(f.sh.chatTabsByAgent) != 0 {
		t.Errorf("agents with tabs after Sign out = %d, want 0", len(f.sh.chatTabsByAgent))
	}
	if got := f.sh.chatTabs.Peek(); len(got) != 0 {
		t.Errorf("tabs after Sign out = %q, want none", got)
	}
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents after Sign out: %v", err)
	}
	f.tt.Frame()
	if got := chatTabNames(f.tt); len(got) != 0 {
		t.Errorf("tabs shown after Sign out = %q, want none", got)
	}
	if f.tt.HasText("Alpha chat") || f.tt.HasText("Beta chat") || f.tt.HasText("Delta chat") {
		t.Errorf("a conversation's title shown after Sign out; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabsFirstSendBecomesTopicTab checks that a conversation
// started in the new chat gets its tab when the first send creates its
// topic — the New chat tab taking the new topic's id and title — and that a
// conversation started from the tab-less new-chat view opens its tab.
func TestShellChatTabsFirstSendBecomesTopicTab(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the empty conversations", func() bool {
		return f.tt.HasExactText("No conversations yet")
	})

	// A send from the tab-less new-chat view opens the created
	// conversation's tab.
	sendChatMessage(t, f, "Fresh question")
	eventually(t, f.tt, "the fresh conversation's reply and save", func() bool {
		return !f.sh.chatStreaming.Peek() && f.sh.chatSaveTopicId == "t-new-1" &&
			len(f.sh.chatMessages.Peek()) == 2 && len(trpcRequestsFor(f.stub, "topic.createTopic")) == 1
	})
	waitTabs(t, f, "the created conversation's tab", "Fresh question")
	waitSelectedTab(t, f, "the created conversation's tab active", "Fresh question")
	if got := f.sh.chatTabActive.Peek(); got != "t-new-1" {
		t.Errorf("active tab id after the first send = %q, want t-new-1", got)
	}

	// A send from the New chat tab turns that tab into the created
	// conversation's tab: its id and title follow the created topic.
	f.stub.SetChatChunks("Second reply")
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	waitTabs(t, f, "the New chat tab beside the first conversation", "Fresh question", "New chat")
	waitSelectedTab(t, f, "the New chat tab active", "New chat")
	sendChatMessage(t, f, "Second question")
	eventually(t, f.tt, "the second conversation's reply and save", func() bool {
		return !f.sh.chatStreaming.Peek() && f.sh.chatSaveTopicId == "t-new-2" &&
			len(f.sh.chatMessages.Peek()) == 2 && len(trpcRequestsFor(f.stub, "topic.createTopic")) == 2
	})
	waitTabs(t, f, "the New chat tab renamed to the created conversation", "Fresh question", "Second question")
	waitSelectedTab(t, f, "the created conversation's tab active", "Second question")
	if got := f.sh.chatTabActive.Peek(); got != "t-new-2" {
		t.Errorf("active tab id after the second send = %q, want t-new-2", got)
	}
	if got := f.sh.chatTabs.Peek(); len(got) != 2 || got[0].id != "t-new-1" || got[1].id != "t-new-2" {
		t.Errorf("tabs after the sends = %+v, want t-new-1 then t-new-2", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
