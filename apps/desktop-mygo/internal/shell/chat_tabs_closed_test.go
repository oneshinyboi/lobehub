package shell

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// tabStateOf returns the open agent's tab state for the fixture's single
// Researcher agent.
func tabStateOf(f *sessionFixture) *agentTabState {
	return f.sh.tabState("agt-1")
}

// TestShellChatTabBulkCloseSparesPinned checks the bulk closes: Close other
// tabs, Close tabs to the left and Close tabs to the right close unpinned
// tabs only — pinned tabs always survive — and when the active tab was
// among the closed the target tab becomes the active tab and the shown
// chat, otherwise the active tab stays as it is. Each bulk close is
// recorded as one group so a single Reopen closed tab brings the whole
// group back.
func TestShellChatTabBulkCloseSparesPinned(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", "Alpha chat")
	clickConversationRow(t, f.tt, "Beta chat")
	waitTabs(t, f, "Beta chat's tab", "Alpha chat", "Beta chat")
	clickConversationRow(t, f.tt, "Gamma chat")
	waitTabs(t, f, "Gamma chat's tab", "Alpha chat", "Beta chat", "Gamma chat")
	waitSelectedTab(t, f, "Gamma chat active", "Gamma chat")
	eventually(t, f.tt, "Gamma chat's messages", func() bool { return f.tt.HasText("Gamma answer") })

	// Pin Alpha to the head and open the New chat at the end: the strip is
	// Alpha (pinned), Beta, Gamma, New chat, with the New chat active.
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	waitTabs(t, f, "New chat after Gamma chat", "Alpha chat", "Beta chat", "Gamma chat", "New chat")
	waitSelectedTab(t, f, "New chat active", "New chat")
	chooseTabMenu(t, f, "Alpha chat", "Pin tab")
	waitTabs(t, f, "Alpha chat pinned to the head", "Alpha chat", "Beta chat", "Gamma chat", "New chat")

	// Close other tabs on Beta: the unpinned Gamma and New chat close as
	// one group, the pinned Alpha survives, and — the active New chat
	// being among the closed — Beta becomes the active tab and its chat
	// shows.
	chooseTabMenu(t, f, "Beta chat", "Close other tabs")
	waitTabs(t, f, "the pinned Alpha and Beta survive", "Alpha chat", "Beta chat")
	waitSelectedTab(t, f, "the target Beta chat active", "Beta chat")
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })
	st := tabStateOf(f)
	if len(st.closed) != 1 || len(st.closed[0]) != 2 {
		t.Fatalf("closed stack after the bulk close = %+v, want one group of two tabs", st.closed)
	}
	if got := []string{st.closed[0][0].title, st.closed[0][1].title}; !slices.Equal(got, []string{"Gamma chat", "New chat"}) {
		t.Errorf("closed group = %q, want Gamma chat then New chat (strip order)", got)
	}

	// One Ctrl+Shift+T brings the whole group back at their old places:
	// Gamma chat after Beta, New chat last, the New chat active (it was
	// the group's active tab).
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "the bulk close restored in one reopen", "Alpha chat", "Beta chat", "Gamma chat", "New chat")
	waitSelectedTab(t, f, "the closed group's active tab, New chat, active", "New chat")
	if f.sh.chatTopicId.Peek() != "" {
		t.Errorf("New chat tab restored with topic %q, want a new chat", f.sh.chatTopicId.Peek())
	}

	// With the pinned Alpha active, Close tabs to the right on Beta closes
	// the unpinned Gamma and New chat; the active Alpha was not among them
	// so it stays active and its chat stays shown.
	f.tt.Key(ui.Cmd, ui.Key1)
	waitSelectedTab(t, f, "the pinned Alpha chat active on Cmd/Ctrl+1", "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages", func() bool { return f.tt.HasText("Alpha answer") })
	chooseTabMenu(t, f, "Beta chat", "Close tabs to the right")
	waitTabs(t, f, "Gamma chat and New chat closed to the right", "Alpha chat", "Beta chat")
	waitSelectedTab(t, f, "the active Alpha chat stays active", "Alpha chat")
	if !f.tt.HasText("Alpha answer") {
		t.Errorf("Alpha chat's messages lost when the bulk close spared it; texts %q", f.tt.Texts())
	}

	// Reopen both, then close tabs to the left on Gamma: Beta closes, the
	// pinned Alpha to its left survives, and the active New chat (to the
	// right) stays active.
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "Gamma chat and New chat restored", "Alpha chat", "Beta chat", "Gamma chat", "New chat")
	chooseTabMenu(t, f, "Gamma chat", "Close tabs to the left")
	waitTabs(t, f, "Beta chat closed to the left, pinned Alpha spared", "Alpha chat", "Gamma chat", "New chat")

	// Close other tabs on the pinned Alpha: Gamma and New chat close — the
	// active New chat among them — and the pinned target Alpha becomes
	// active, its chat shown and its pill still pinned.
	chooseTabMenu(t, f, "Alpha chat", "Close other tabs")
	waitTabs(t, f, "the pinned Alpha survives alone", "Alpha chat")
	waitSelectedTab(t, f, "the pinned target Alpha chat active", "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages after the pinned bulk close", func() bool {
		return f.tt.HasText("Alpha answer")
	})
	if r := tabBounds(f.tt)["Alpha chat"]; r.W != chatTabPinnedWidth {
		t.Errorf("pinned Alpha chat width after the bulk close = %v, want %d DIP", r.W, chatTabPinnedWidth)
	}
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "the last bulk close restored", "Alpha chat", "Gamma chat", "New chat")
	waitSelectedTab(t, f, "the group's active New chat active again", "New chat")
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabReopenRestores checks Reopen closed tab and Ctrl+Shift+T
// against the close control, Close tab, middle-click and a reopen of an
// already open tab: a closed tab comes back at its old place with its
// pinned state kept, the group's active tab becomes the active tab and the
// shown chat (or the last restored when none was active), and a tab
// already open again is reused instead of duplicated.
func TestShellChatTabReopenRestores(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", "Alpha chat")
	clickConversationRow(t, f.tt, "Beta chat")
	waitTabs(t, f, "Beta chat's tab", "Alpha chat", "Beta chat")
	clickConversationRow(t, f.tt, "Gamma chat")
	waitTabs(t, f, "Gamma chat's tab", "Alpha chat", "Beta chat", "Gamma chat")
	waitSelectedTab(t, f, "Gamma chat active", "Gamma chat")
	eventually(t, f.tt, "Gamma chat's messages", func() bool { return f.tt.HasText("Gamma answer") })

	// Pin Beta, so the strip is Beta (pinned), Alpha, Gamma.
	chooseTabMenu(t, f, "Beta chat", "Pin tab")
	waitTabs(t, f, "Beta chat pinned to the head", "Beta chat", "Alpha chat", "Gamma chat")

	// Close the active Gamma chat with its close control: the neighbour to
	// its left (Alpha) becomes active, and Ctrl+Shift+T brings Gamma back
	// at its old place — the last — as the active tab and shown chat.
	if err := f.tt.Click("Close Gamma chat"); err != nil {
		t.Fatalf("click Close Gamma chat: %v", err)
	}
	waitTabs(t, f, "Gamma chat closed by its close control", "Beta chat", "Alpha chat")
	waitSelectedTab(t, f, "the tab to the left (Alpha chat) active", "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages", func() bool { return f.tt.HasText("Alpha answer") })
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "Gamma chat restored by Ctrl+Shift+T", "Beta chat", "Alpha chat", "Gamma chat")
	waitSelectedTab(t, f, "Gamma chat active and shown again", "Gamma chat")
	eventually(t, f.tt, "Gamma chat's messages after the reopen", func() bool {
		return f.tt.HasText("Gamma answer")
	})

	// Close the pinned Beta via the context menu's Close tab: it comes
	// back pinned at the head of the strip when reopened from the menu,
	// and — no tab of its group was active — it is the active tab itself.
	chooseTabMenu(t, f, "Beta chat", "Close tab")
	waitTabs(t, f, "the pinned Beta chat closed", "Alpha chat", "Gamma chat")
	if r := tabBounds(f.tt)["Beta chat"]; r.W != 0 {
		t.Errorf("closed Beta chat still in the strip")
	}
	chooseTabMenu(t, f, "Alpha chat", "Reopen closed tab")
	waitTabs(t, f, "Beta chat restored pinned at the head", "Beta chat", "Alpha chat", "Gamma chat")
	waitSelectedTab(t, f, "the restored Beta chat active and shown", "Beta chat")
	eventually(t, f.tt, "Beta chat's messages after its reopen", func() bool {
		return f.tt.HasText("Beta answer")
	})
	if r := tabBounds(f.tt)["Beta chat"]; r.W != chatTabPinnedWidth {
		t.Errorf("reopened Beta chat width = %v, want its %d DIP pinned pill", r.W, chatTabPinnedWidth)
	}

	// A closed tab already open again is reused rather than duplicated:
	// closing Alpha (inactive), reopening it from the Conversations
	// column (it appends at the end), then reopening the closed tab
	// leaves three tabs and switches to the one already open.
	if err := f.tt.Click("Close Alpha chat"); err != nil {
		t.Fatalf("click Close Alpha chat: %v", err)
	}
	waitTabs(t, f, "Alpha chat closed from its close control", "Beta chat", "Gamma chat")
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat opened again at the end", "Beta chat", "Gamma chat", "Alpha chat")
	waitSelectedTab(t, f, "the reopened Alpha chat active", "Alpha chat")
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Beta chat", "Gamma chat", "Alpha chat"}) {
		t.Errorf("tabs after reopening an already open tab = %q, want no duplicate", got)
	}
	waitSelectedTab(t, f, "the already open Alpha chat remains active", "Alpha chat")

	// A middle-click on the pinned Beta closes it too and is recorded: the
	// reopen restores the pinned pill at the head.
	f.tt.Key(ui.Cmd, ui.Key2)
	waitSelectedTab(t, f, "Gamma chat active on Cmd/Ctrl+2", "Gamma chat")
	middleClickTab(t, f.tt, "Beta chat")
	waitTabs(t, f, "Beta chat closed by the middle click", "Gamma chat", "Alpha chat")
	waitSelectedTab(t, f, "Gamma chat stays active", "Gamma chat")
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "Beta chat restored after the middle-click close", "Beta chat", "Gamma chat", "Alpha chat")
	waitSelectedTab(t, f, "the middle-click closed Beta chat active again", "Beta chat")
	if r := tabBounds(f.tt)["Beta chat"]; r.W != chatTabPinnedWidth {
		t.Errorf("reopened Beta chat width after the middle-click close = %v, want %d DIP", r.W, chatTabPinnedWidth)
	}
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabReopenNewChatFresh checks that a closed New chat tab
// comes back as the New chat tab — at its old place — with fresh state:
// the messages and error line the new chat held before it closed do not
// return.
func TestShellChatTabReopenNewChatFresh(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("Alpha chat")})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Alpha answer")})
		s.FailCreateTopic(500, "the topic store is down")
		s.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", "Alpha chat")
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	waitTabs(t, f, "the New chat tab", "Alpha chat", "New chat")
	waitSelectedTab(t, f, "the New chat tab active", "New chat")
	sendChatMessage(t, f, "Fresh question")
	eventually(t, f.tt, "the failed new chat's kept message and error line", func() bool {
		return !f.sh.chatStreaming.Peek() && f.sh.chatError.Peek() != "" &&
			f.tt.HasText("Fresh question") && f.tt.HasText("Could not send the message")
	})

	// Leave the New chat for Alpha chat: the new chat's view is kept on
	// its tab. Close it: its state goes with it.
	if err := f.tt.Click("Alpha chat"); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Alpha chat active", "Alpha chat")
	st := tabStateOf(f)
	if len(st.newChat.messages) == 0 || st.newChat.err == "" {
		t.Fatalf("new chat state not kept when leaving the tab: %+v", st.newChat)
	}
	if err := f.tt.Click("Close New chat"); err != nil {
		t.Fatalf("click Close New chat: %v", err)
	}
	waitTabs(t, f, "the New chat tab closed", "Alpha chat")
	if len(st.newChat.messages) != 0 || st.newChat.err != "" {
		t.Errorf("closed New chat tab kept its state: %+v", st.newChat)
	}

	// Reopen: the New chat tab returns at its old place with fresh state —
	// no kept message and no error line.
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "the New chat tab restored", "Alpha chat", "New chat")
	waitSelectedTab(t, f, "the restored New chat tab active", "New chat")
	eventually(t, f.tt, "the fresh new chat", func() bool {
		hs := headings(f.tt)
		_, field := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return len(hs) == 1 && hs[0] == "Researcher" && field &&
			len(f.sh.chatMessages.Peek()) == 0 && f.sh.chatError.Peek() == ""
	})
	if f.tt.HasText("Fresh question") {
		t.Errorf("the closed new chat's message came back; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Could not send the message") {
		t.Errorf("the closed new chat's error line came back; texts %q", f.tt.Texts())
	}
	if st.newChat.err != "" || len(st.newChat.messages) != 0 || st.newChat.failed != nil {
		t.Errorf("reopened New chat tab kept state: %+v", st.newChat)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabClosedStackLimit checks the closed stack keeps at most
// 20 groups: after 21 separate closes the oldest group (the first tab
// closed) has been dropped, and 20 reopens bring back the 20 newest tabs
// but never the dropped one; a further reopen does nothing.
func TestShellChatTabClosedStackLimit(t *testing.T) {
	const count = 23
	f := avatarTabsFixture(t, count)
	openTopicTabs(t, f, count)
	eventually(t, f.tt, "the 23 tabs", func() bool { return len(chatTabs(f.tt)) >= 1 && len(tabStateOf(f).tabs) == count })
	st := tabStateOf(f)
	for n := 1; n <= 21; n++ {
		f.sh.closeTab(fmt.Sprintf("t-%02d", n))
		f.tt.Frame()
	}
	if got := len(st.tabs); got != 2 {
		t.Fatalf("tabs after 21 closes = %d, want 2", got)
	}
	if got := len(st.closed); got != chatTabClosedGroupLimit {
		t.Fatalf("closed stack groups after 21 closes = %d, want the %d limit", got, chatTabClosedGroupLimit)
	}
	if first := st.closed[0][0].id; first != "t-02" {
		t.Errorf("oldest kept closed group = %s, want t-02 (the t-01 group dropped)", first)
	}
	if newest := st.closed[len(st.closed)-1][0].id; newest != "t-21" {
		t.Errorf("newest closed group = %s, want t-21", newest)
	}

	for i := 0; i < chatTabClosedGroupLimit; i++ {
		f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
		f.tt.Frame()
	}
	if got := len(st.tabs); got != 2+chatTabClosedGroupLimit {
		t.Errorf("tabs after %d reopens = %d, want %d", chatTabClosedGroupLimit, got, 2+chatTabClosedGroupLimit)
	}
	if len(st.closed) != 0 {
		t.Errorf("closed stack groups after the reopens = %d, want 0", len(st.closed))
	}
	for i := range st.tabs {
		if st.tabs[i].id == "t-01" {
			t.Errorf("the dropped oldest group (t-01) came back on a reopen")
		}
	}
	// The stack is empty now: a further Ctrl+Shift+T changes nothing.
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	if got := len(st.tabs); got != 2+chatTabClosedGroupLimit {
		t.Errorf("tabs after an extra reopen = %d, want %d unchanged", got, 2+chatTabClosedGroupLimit)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabDeleteAndClearNotRecorded checks that closes caused by
// clearing a conversation and by deleting one are not recorded on the
// closed stack: neither can be reopened.
func TestShellChatTabDeleteAndClearNotRecorded(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", "Alpha chat")
	clickConversationRow(t, f.tt, "Beta chat")
	waitTabs(t, f, "Beta chat's tab", "Alpha chat", "Beta chat")
	waitSelectedTab(t, f, "Beta chat active", "Beta chat")
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })

	// Clear the selected Beta chat: its tab goes with the cleared topic,
	// and the closed stack stays empty.
	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	eventually(t, f.tt, "the cleared chat's tab dropped", func() bool {
		return !slices.Contains(chatTabNames(f.tt), "Beta chat") && f.sh.chatTopicId.Peek() == ""
	})
	waitConversationColumn(t, f)
	st := tabStateOf(f)
	if len(st.closed) != 0 {
		t.Errorf("closed stack after clearing a topic = %+v, want empty (clear is not recorded)", st.closed)
	}
	// The remaining lone Alpha tab's Reopen closed tab is disabled.
	wantTabMenu(t, f, "Alpha chat", tabMenuLoneLabels, map[string]bool{
		"Reopen closed tab": false,
	})

	// Delete the Alpha chat from the Conversations column: its tab drops
	// and is not recorded either.
	clickConversationRow(t, f.tt, "Alpha chat")
	waitSelectedTab(t, f, "Alpha chat active again", "Alpha chat")
	chooseTopicRowAction(t, f.tt, "Alpha chat", "Delete")
	eventually(t, f.tt, "the delete confirmation", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Confirm")
		return ok
	})
	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	eventually(t, f.tt, "the deleted chat's tab dropped", func() bool {
		return len(st.tabs) == 0 && !slices.Contains(chatTabNames(f.tt), "Alpha chat") &&
			f.sh.hist.State().TopicsStatus == history.Ready
	})
	if len(st.closed) != 0 {
		t.Errorf("closed stack after deleting a topic = %+v, want empty (delete is not recorded)", st.closed)
	}
	// With no closed group, Ctrl+Shift+T brings nothing back.
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	if got := len(st.tabs); got != 0 {
		t.Errorf("tabs after a reopen with only deleted/cleared closes = %d, want 0", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
