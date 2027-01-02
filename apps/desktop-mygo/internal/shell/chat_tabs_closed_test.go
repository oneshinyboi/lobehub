package shell

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// tabStateOf returns the window tab state of the fixture's shell.
func tabStateOf(f *sessionFixture) *Shell {
	return f.sh
}

// TestShellChatTabBulkCloseSparesPinned checks the bulk closes: Close other
// tabs, Close tabs to the left and Close tabs to the right close unpinned
// tabs only — pinned tabs always survive — and when the active tab was
// among the closed the target tab becomes the active tab and the shown
// screen, otherwise the active tab stays as it is. Each bulk close is
// recorded as one group so a single Reopen closed tab brings the whole
// group back.
func TestShellChatTabBulkCloseSparesPinned(t *testing.T) {
	f := tabsFixture(t, nil)
	const (
		alpha = "Alpha chat · Researcher"
		beta  = "Beta chat · Researcher"
		gamma = "Gamma chat · Researcher"
	)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", alpha)
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	waitTabs(t, f, "Beta chat's tab", alpha, beta)
	openTopicInNewTab(t, f, "Researcher", "Gamma chat")
	waitTabs(t, f, "Gamma chat's tab", alpha, beta, gamma)
	waitSelectedTab(t, f, "Gamma chat active", gamma)
	eventually(t, f.tt, "Gamma chat's messages", func() bool { return f.tt.HasText("Gamma answer") })

	// A fourth tab: the Home tab from +. Pin Alpha, so the strip is Alpha
	// (pinned), Beta, Gamma, Home, with Home active.
	newHomeTab(t, f)
	waitTabs(t, f, "Home after Gamma chat", alpha, beta, gamma, "Home")
	waitSelectedTab(t, f, "Home tab active", "Home")
	chooseTabMenu(t, f, alpha, "Pin tab")
	waitTabs(t, f, "Alpha chat pinned to the head", alpha, beta, gamma, "Home")

	// Close other tabs on Beta: the unpinned Gamma and Home close as one
	// group, the pinned Alpha survives, and — the active Home being among
	// the closed — Beta becomes the active tab and its chat shows.
	chooseTabMenu(t, f, beta, "Close other tabs")
	waitTabs(t, f, "the pinned Alpha and Beta survive", alpha, beta)
	waitSelectedTab(t, f, "the target Beta chat active", beta)
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })
	st := tabStateOf(f)
	if len(st.winClosed) != 1 || len(st.winClosed[0]) != 2 {
		t.Fatalf("closed stack after the bulk close = %+v, want one group of two tabs", st.winClosed)
	}
	if got := []string{st.winClosed[0][0].title, st.winClosed[0][1].title}; !slices.Equal(got, []string{gamma, "Home"}) {
		t.Errorf("closed group = %q, want Gamma chat then Home (strip order)", got)
	}

	// One Ctrl+Shift+T brings the whole group back at their old places:
	// Gamma chat after Beta, Home last, the Home tab active (it was the
	// group's active tab).
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "the bulk close restored in one reopen", alpha, beta, gamma, "Home")
	waitSelectedTab(t, f, "the closed group's active tab, Home, active", "Home")

	// With the pinned Alpha active, Close tabs to the right on Beta closes
	// the unpinned Gamma and Home; the active Alpha was not among them so
	// it stays active and its chat stays shown.
	f.tt.Key(ui.Cmd, ui.Key1)
	waitSelectedTab(t, f, "the pinned Alpha chat active on Cmd/Ctrl+1", alpha)
	eventually(t, f.tt, "Alpha chat's messages", func() bool { return f.tt.HasText("Alpha answer") })
	chooseTabMenu(t, f, beta, "Close tabs to the right")
	waitTabs(t, f, "Gamma chat and Home closed to the right", alpha, beta)
	waitSelectedTab(t, f, "the active Alpha chat stays active", alpha)
	if !f.tt.HasText("Alpha answer") {
		t.Errorf("Alpha chat's messages lost when the bulk close spared it; texts %q", f.tt.Texts())
	}

	// Reopen both, then close tabs to the left on Gamma: Beta closes, the
	// pinned Alpha to its left survives, and the active Home (to the
	// right) stays active.
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "Gamma chat and Home restored", alpha, beta, gamma, "Home")
	chooseTabMenu(t, f, gamma, "Close tabs to the left")
	waitTabs(t, f, "Beta chat closed to the left, pinned Alpha spared", alpha, gamma, "Home")

	// Close other tabs on the pinned Alpha: Gamma and Home close — the
	// active Home among them — and the pinned target Alpha becomes active,
	// its chat shown and its pill still pinned.
	chooseTabMenu(t, f, alpha, "Close other tabs")
	waitTabs(t, f, "the pinned Alpha survives alone", alpha)
	waitSelectedTab(t, f, "the pinned target Alpha chat active", alpha)
	eventually(t, f.tt, "Alpha chat's messages after the pinned bulk close", func() bool {
		return f.tt.HasText("Alpha answer")
	})
	if r := tabBounds(f.tt)[alpha]; r.W != chatTabPinnedWidth {
		t.Errorf("pinned Alpha chat width after the bulk close = %v, want %d DIP", r.W, chatTabPinnedWidth)
	}
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "the last bulk close restored", alpha, gamma, "Home")
	waitSelectedTab(t, f, "the group's active Home tab active again", "Home")
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabReopenRestores checks Reopen closed tab and Ctrl+Shift+T
// against the close control, Close tab, middle-click and a reopen of an
// already open tab: a closed tab comes back at its old place with its
// pinned state kept, the group's active tab becomes the active tab and the
// shown screen (or the last restored when none was active), and a tab
// already open again is reused instead of duplicated.
func TestShellChatTabReopenRestores(t *testing.T) {
	f := tabsFixture(t, nil)
	const (
		alpha = "Alpha chat · Researcher"
		beta  = "Beta chat · Researcher"
		gamma = "Gamma chat · Researcher"
	)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", alpha)
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	waitTabs(t, f, "Beta chat's tab", alpha, beta)
	openTopicInNewTab(t, f, "Researcher", "Gamma chat")
	waitTabs(t, f, "Gamma chat's tab", alpha, beta, gamma)
	waitSelectedTab(t, f, "Gamma chat active", gamma)
	eventually(t, f.tt, "Gamma chat's messages", func() bool { return f.tt.HasText("Gamma answer") })

	// Pin Beta, so the strip is Beta (pinned), Alpha, Gamma.
	chooseTabMenu(t, f, beta, "Pin tab")
	waitTabs(t, f, "Beta chat pinned to the head", beta, alpha, gamma)

	// Close the active Gamma chat with its close control: the neighbour to
	// its left (Alpha) becomes active, and Ctrl+Shift+T brings Gamma back
	// at its old place — the last — as the active tab and shown chat.
	if err := f.tt.Click("Close " + gamma); err != nil {
		t.Fatalf("click Close Gamma chat: %v", err)
	}
	waitTabs(t, f, "Gamma chat closed by its close control", beta, alpha)
	waitSelectedTab(t, f, "the tab to the left (Alpha chat) active", alpha)
	eventually(t, f.tt, "Alpha chat's messages", func() bool { return f.tt.HasText("Alpha answer") })
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "Gamma chat restored by Ctrl+Shift+T", beta, alpha, gamma)
	waitSelectedTab(t, f, "Gamma chat active and shown again", gamma)
	eventually(t, f.tt, "Gamma chat's messages after the reopen", func() bool {
		return f.tt.HasText("Gamma answer")
	})

	// Close the pinned Beta via the context menu's Close tab: it comes
	// back pinned at the head of the strip when reopened from the menu,
	// and — no tab of its group was active — it is the active tab itself.
	chooseTabMenu(t, f, beta, "Close tab")
	waitTabs(t, f, "the pinned Beta chat closed", alpha, gamma)
	if r := tabBounds(f.tt)[beta]; r.W != 0 {
		t.Errorf("closed Beta chat still in the strip")
	}
	chooseTabMenu(t, f, alpha, "Reopen closed tab")
	waitTabs(t, f, "Beta chat restored pinned at the head", beta, alpha, gamma)
	waitSelectedTab(t, f, "the restored Beta chat active and shown", beta)
	eventually(t, f.tt, "Beta chat's messages after its reopen", func() bool {
		return f.tt.HasText("Beta answer")
	})
	if r := tabBounds(f.tt)[beta]; r.W != chatTabPinnedWidth {
		t.Errorf("reopened Beta chat width = %v, want its %d DIP pinned pill", r.W, chatTabPinnedWidth)
	}

	// A closed tab already open again is reused rather than duplicated:
	// closing Alpha (inactive), opening Alpha chat in a fresh tab (it
	// appends at the end), then reopening the closed tab leaves three tabs
	// and switches to the one already open.
	if err := f.tt.Click("Close " + alpha); err != nil {
		t.Fatalf("click Close Alpha chat: %v", err)
	}
	waitTabs(t, f, "Alpha chat closed from its close control", beta, gamma)
	openTopicInNewTab(t, f, "Researcher", "Alpha chat")
	waitTabs(t, f, "Alpha chat opened in a fresh tab at the end", beta, gamma, alpha)
	waitSelectedTab(t, f, "the reopened Alpha chat active", alpha)
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{beta, gamma, alpha}) {
		t.Errorf("tabs after reopening an already open tab = %q, want no duplicate", got)
	}
	waitSelectedTab(t, f, "the already open Alpha chat remains active", alpha)

	// A middle-click on the pinned Beta closes it too and is recorded: the
	// reopen restores the pinned pill at the head.
	f.tt.Key(ui.Cmd, ui.Key2)
	waitSelectedTab(t, f, "Gamma chat active on Cmd/Ctrl+2", gamma)
	middleClickTab(t, f.tt, beta)
	waitTabs(t, f, "Beta chat closed by the middle click", gamma, alpha)
	waitSelectedTab(t, f, "Gamma chat stays active", gamma)
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "Beta chat restored after the middle-click close", beta, gamma, alpha)
	waitSelectedTab(t, f, "the middle-click closed Beta chat active again", beta)
	if r := tabBounds(f.tt)[beta]; r.W != chatTabPinnedWidth {
		t.Errorf("reopened Beta chat width after the middle-click close = %v, want %d DIP", r.W, chatTabPinnedWidth)
	}
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabReopenNewChatFresh checks that a closed tab on an agent's
// new-chat route comes back at its old place with fresh state: the messages
// and error line the new chat held before it closed do not return.
func TestShellChatTabReopenNewChatFresh(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("Alpha chat")})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Alpha answer")})
		s.FailCreateTopic(500, "the topic store is down")
		s.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	})
	const alpha = "Alpha chat · Researcher"
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", alpha)
	openAgentInNewTab(t, f, "Researcher")
	waitTabs(t, f, "the agent's new-chat tab beside Alpha chat", alpha, "Researcher")
	waitSelectedTab(t, f, "the new-chat tab active", "Researcher")
	sendChatMessage(t, f, "Fresh question")
	eventually(t, f.tt, "the failed new chat's kept message and error line", func() bool {
		return !f.sh.chatStreaming.Peek() && f.sh.chatError.Peek() != "" &&
			f.tt.HasText("Fresh question") && f.tt.HasText("Could not send the message")
	})

	// Leave the new chat for Alpha chat: the new chat's view is kept for
	// its agent. Close the new-chat tab: its state goes with it.
	if err := f.tt.Click(alpha); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Alpha chat active", alpha)
	st := tabStateOf(f)
	if st.winNewChat["agt-1"].messages == nil || len(st.winNewChat["agt-1"].messages) == 0 || st.winNewChat["agt-1"].err == "" {
		t.Fatalf("new chat state not kept when leaving the route: %+v", st.winNewChat["agt-1"])
	}
	if err := f.tt.Click("Close Researcher"); err != nil {
		t.Fatalf("click Close Researcher: %v", err)
	}
	waitTabs(t, f, "the new-chat tab closed", alpha)
	if got := st.winNewChat["agt-1"]; len(got.messages) != 0 || got.err != "" {
		t.Errorf("closed new-chat tab kept its state: %+v", got)
	}

	// Reopen: the new-chat tab returns at its old place with fresh state —
	// no kept message and no error line.
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	waitTabs(t, f, "the new-chat tab restored", alpha, "Researcher")
	waitSelectedTab(t, f, "the restored new-chat tab active", "Researcher")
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
	if got := st.winNewChat["agt-1"]; got.err != "" || len(got.messages) != 0 || got.failed != nil {
		t.Errorf("reopened new-chat tab kept state: %+v", got)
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
	eventually(t, f.tt, "the 23 tabs", func() bool { return len(chatTabs(f.tt)) >= 1 && len(tabStateOf(f).winTabs) == count })
	st := tabStateOf(f)
	// Close the first 21 tabs (t-01 .. t-21), leaving t-22 and t-23.
	for n := 1; n <= 21; n++ {
		topic := fmt.Sprintf("t-%02d", n)
		for _, tab := range st.winTabs {
			if tab.route.topic == topic {
				st.closeTab(tab.id)
				break
			}
		}
		f.tt.Frame()
	}
	if got := len(st.winTabs); got != 2 {
		t.Fatalf("tabs after 21 closes = %d, want 2", got)
	}
	if got := len(st.winClosed); got != chatTabClosedGroupLimit {
		t.Fatalf("closed stack groups after 21 closes = %d, want the %d limit", got, chatTabClosedGroupLimit)
	}
	if first := st.winClosed[0][0].route.topic; first != "t-02" {
		t.Errorf("oldest kept closed group = %s, want t-02 (the t-01 group dropped)", first)
	}
	if newest := st.winClosed[len(st.winClosed)-1][0].route.topic; newest != "t-21" {
		t.Errorf("newest closed group = %s, want t-21", newest)
	}

	for i := 0; i < chatTabClosedGroupLimit; i++ {
		f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
		f.tt.Frame()
	}
	if got := len(st.winTabs); got != 2+chatTabClosedGroupLimit {
		t.Errorf("tabs after %d reopens = %d, want %d", chatTabClosedGroupLimit, got, 2+chatTabClosedGroupLimit)
	}
	if len(st.winClosed) != 0 {
		t.Errorf("closed stack groups after the reopens = %d, want 0", len(st.winClosed))
	}
	for i := range st.winTabs {
		if st.winTabs[i].route.topic == "t-01" {
			t.Errorf("the dropped oldest group (t-01) came back on a reopen")
		}
	}
	// The stack is empty now: a further Ctrl+Shift+T changes nothing.
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	if got := len(st.winTabs); got != 2+chatTabClosedGroupLimit {
		t.Errorf("tabs after an extra reopen = %d, want %d unchanged", got, 2+chatTabClosedGroupLimit)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabDeleteAndClearNotRecorded checks that the route changes
// caused by clearing a conversation and by deleting one are not recorded on
// the closed stack: the tab showing the conversation turns over to the
// agent's new-chat route, and neither can be reopened.
func TestShellChatTabDeleteAndClearNotRecorded(t *testing.T) {
	f := tabsFixture(t, nil)
	const (
		alpha = "Alpha chat · Researcher"
		beta  = "Beta chat · Researcher"
	)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", alpha)
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	waitTabs(t, f, "Beta chat's tab", alpha, beta)
	waitSelectedTab(t, f, "Beta chat active", beta)
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })

	// Clear the selected Beta chat: its tab turns over to the agent's
	// new-chat route, and the closed stack stays empty.
	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	eventually(t, f.tt, "the cleared chat's tab on the new-chat route", func() bool {
		return slices.Equal(chatTabNames(f.tt), []string{alpha, "Researcher"}) &&
			f.sh.chatTopicId.Peek() == ""
	})
	waitSelectedTab(t, f, "the new-chat route active after the clear", "Researcher")
	st := tabStateOf(f)
	if len(st.winClosed) != 0 {
		t.Errorf("closed stack after clearing a topic = %+v, want empty (clear is not recorded)", st.winClosed)
	}

	// Delete the Alpha chat from the Topics list: the tab showing it turns
	// over to the new-chat route too, and the closed stack stays empty.
	if err := f.tt.Click(alpha); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Alpha chat active again", alpha)
	chooseTopicRowAction(t, f.tt, "Alpha chat", "Delete")
	eventually(t, f.tt, "the delete confirmation", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Confirm")
		return ok
	})
	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	eventually(t, f.tt, "the deleted chat's tab on the new-chat route", func() bool {
		return slices.Equal(chatTabNames(f.tt), []string{"Researcher", "Researcher"}) &&
			f.sh.hist.State().TopicsStatus == history.Ready
	})
	if len(st.winClosed) != 0 {
		t.Errorf("closed stack after deleting a topic = %+v, want empty (delete is not recorded)", st.winClosed)
	}
	// With no closed group, Ctrl+Shift+T brings nothing back.
	before := len(st.winTabs)
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	f.tt.Frame()
	if got := len(st.winTabs); got != before {
		t.Errorf("tabs after a reopen with only deleted/cleared changes = %d, want %d", got, before)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
