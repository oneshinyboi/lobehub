package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// clearButton returns the composer action row's Clear button: the button
// named "Clear current conversation messages".
func clearButton(tt *ui.Tester) (ui.AccessInfo, bool) {
	return tt.AccessByRole(ui.RoleButton, clearActionLabel)
}

// tRPCProcedures returns the procedures of the stub's recorded tRPC
// requests, in order.
func tRPCProcedures(stub *sessiontest.Server) []string {
	reqs := stub.TRPCRequests()
	out := make([]string, 0, len(reqs))
	for _, req := range reqs {
		out = append(out, req.Procedure)
	}
	return out
}

// openClearDialog clicks the composer action row's Clear button and waits for
// the confirmation dialog: its title, warning text, OK and Cancel.
func openClearDialog(t *testing.T, tt *ui.Tester) {
	t.Helper()
	btn, ok := clearButton(tt)
	if !ok {
		t.Fatalf("Clear button missing; texts %q", tt.Texts())
	}
	if btn.Disabled {
		t.Fatalf("Clear button is disabled: %+v", btn)
	}
	if err := tt.Click(clearActionLabel); err != nil {
		t.Fatalf("click Clear: %v", err)
	}
	eventually(t, tt, "the clear confirmation dialog", func() bool {
		okBtn, ok := tt.AccessByRole(ui.RoleButton, "OK")
		cancel, cancelOk := tt.AccessByRole(ui.RoleButton, "Cancel")
		return ok && okBtn.Name == "OK" && cancelOk && cancel.Name == "Cancel" &&
			tt.HasExactText(clearActionLabel) && tt.HasExactText(clearConfirmBody)
	})
}

// confirmClear clicks the clear confirmation's OK button.
func confirmClear(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("OK"); err != nil {
		t.Fatalf("click OK: %v", err)
	}
	tt.Frame()
}

// waitCleared waits until the open chat is back to a new chat for the agent
// titled agentTitle after a clear: the header names the agent, no topic is
// selected, the message view is empty, no clear is in flight and the
// conversations finished reloading — the Conversations column showing the
// loaded list again.
func waitCleared(t *testing.T, f *sessionFixture, agentTitle string) {
	t.Helper()
	eventually(t, f.tt, "the cleared chat back to a new chat", func() bool {
		hs := headings(f.tt)
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled && len(hs) == 1 && hs[0] == agentTitle &&
			f.sh.chatTopicId.Peek() == "" && f.sh.chatSaveTopicId == "" &&
			len(f.sh.chatMessages.Peek()) == 0 && !f.sh.chatClearing.Peek() &&
			f.sh.hist.State().TopicsStatus == history.Ready
	})
	waitConversationColumn(t, f)
}

// TestShellChatClearButtonInComposerActionRow checks the composer action
// row's Clear action in the ready state: a button named "Clear current
// conversation messages", enabled, in the composer's action row under the
// Message field and on Send's row, in a new chat and in a loaded conversation,
// with no confirmation dialog shown before it is clicked.
func TestShellChatClearButtonInComposerActionRow(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat")
	})
	btn, ok := clearButton(f.tt)
	if !ok {
		t.Fatalf("Clear button missing; texts %q", f.tt.Texts())
	}
	if btn.Disabled {
		t.Errorf("Clear button in the ready state = %+v, want enabled", btn)
	}
	if got := len(buttonsNamed(f.tt, clearActionLabel)); got != 1 {
		t.Errorf("Clear buttons = %d, want 1", got)
	}
	// It sits in the composer action row: under the Message field and on
	// Send's row, to its left.
	send, ok := f.tt.AccessByRole(ui.RoleButton, "Send")
	if !ok {
		t.Fatalf("Send button missing; texts %q", f.tt.Texts())
	}
	if dy := btn.Bounds.Center().Y - send.Bounds.Center().Y; dy < -4 || dy > 4 {
		t.Errorf("Clear button center y=%.1f is not on Send's row center y=%.1f",
			btn.Bounds.Center().Y, send.Bounds.Center().Y)
	}
	if btn.Bounds.X >= send.Bounds.X {
		t.Errorf("Clear button at x=%.1f sits right of Send at x=%.1f; want it in the action row before Send",
			btn.Bounds.X, send.Bounds.X)
	}
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok || btn.Bounds.Y < msg.Bounds.Y+msg.Bounds.H {
		t.Errorf("Clear button at y=%.1f is not under the Message field ending at y=%.1f (present %v)",
			btn.Bounds.Y, msg.Bounds.Y+msg.Bounds.H, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "OK"); ok {
		t.Errorf("confirmation dialog shown before Clear was clicked")
	}
	if f.tt.HasExactText(clearConfirmBody) {
		t.Errorf("confirmation text shown before Clear was clicked; texts %q", f.tt.Texts())
	}

	// A loaded conversation's composer action row carries it too, enabled.
	openConversation(t, f, "First chat")
	btn, ok = clearButton(f.tt)
	if !ok {
		t.Fatalf("Clear button missing in a loaded conversation; texts %q", f.tt.Texts())
	}
	if btn.Disabled {
		t.Errorf("Clear button in a loaded conversation = %+v, want enabled", btn)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatClearDialogCancelChangesNothing checks the Clear confirmation
// dialog: its title and warning text (LobeHub's confirmClearCurrentMessages),
// its OK and Cancel buttons, and that Cancel closes it and changes nothing —
// no request, the messages, the selected conversation and the draft stay as
// they were.
func TestShellChatClearDialogCancelChangesNothing(t *testing.T) {
	f := draftFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	openConversation(t, f, "First chat")
	typeComposer(t, f, "first draft")
	openClearDialog(t, f.tt)

	if !f.tt.HasExactText(clearActionLabel) {
		t.Errorf("dialog title %q missing; texts %q", clearActionLabel, f.tt.Texts())
	}
	if !f.tt.HasExactText(clearConfirmBody) {
		t.Errorf("dialog text %q missing; texts %q", clearConfirmBody, f.tt.Texts())
	}
	dialog, ok := f.tt.AccessByRole(ui.RoleDialog, clearActionLabel)
	if !ok {
		t.Fatalf("no dialog named %q; access %+v", clearActionLabel, f.tt.AccessAll())
	}
	if dialog.Description != clearConfirmBody {
		t.Errorf("dialog description = %q, want %q", dialog.Description, clearConfirmBody)
	}
	for _, name := range []string{"OK", "Cancel"} {
		if _, ok := f.tt.AccessByRole(ui.RoleButton, name); !ok {
			t.Errorf("dialog %s button missing; texts %q", name, f.tt.Texts())
		}
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")); got != 0 {
		t.Errorf("message.removeMessagesByAssistant requests with the dialog open = %d, want 0", got)
	}

	if err := f.tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "OK"); ok {
		t.Errorf("dialog still open after Cancel; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Cancel"); ok {
		t.Errorf("dialog Cancel still shown after Cancel; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText(clearConfirmBody) {
		t.Errorf("dialog text still shown after Cancel; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleDialog, ""); ok {
		t.Errorf("a dialog is still open after Cancel; access %+v", f.tt.AccessAll())
	}

	// Nothing changed: the selected conversation, its messages, the
	// composer's draft, the conversation list and the server.
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings after Cancel = %q, want [First chat] kept", hs)
	}
	if !f.tt.HasExactText("Old question") {
		t.Errorf("messages lost after Cancel; texts %q", f.tt.Texts())
	}
	if got := composerValue(t, f); got != "first draft" {
		t.Errorf("composer after Cancel = %q, want %q kept", got, "first draft")
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-1")); got != "first draft" {
		t.Errorf("First chat's draft after Cancel = %q, want %q kept", got, "first draft")
	}
	if !f.tt.HasExactText("First chat") || !f.tt.HasExactText("Second chat") {
		t.Errorf("conversations missing after Cancel; texts %q", f.tt.Texts())
	}
	if st := f.sh.hist.State(); st.SelectedTopicId != "t-1" {
		t.Errorf("selected topic after Cancel = %q, want t-1 kept", st.SelectedTopicId)
	}
	for _, proc := range []string{"message.removeMessagesByAssistant", "topic.removeTopic"} {
		if got := len(trpcRequestsFor(f.stub, proc)); got != 0 {
			t.Errorf("%s requests after Cancel = %d, want 0", proc, got)
		}
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests after Cancel = %d, want 1 (the open load only)", got)
	}
	if topics := f.stub.Topics("agt-1"); len(topics) != 2 {
		t.Errorf("server topics after Cancel = %+v, want both kept", topics)
	}
	if stored := f.stub.Messages("t-1"); len(stored) != 1 {
		t.Errorf("server messages after Cancel = %+v, want the seeded message kept", stored)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatClearZeroChangeWithoutClick checks that with nothing clicked
// nothing changes: no clear request goes out, no confirmation dialog shows,
// the loaded conversation keeps its messages and the conversations stay.
func TestShellChatClearZeroChangeWithoutClick(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	if _, ok := clearButton(f.tt); !ok {
		t.Fatalf("Clear button missing; texts %q", f.tt.Texts())
	}
	for _, proc := range []string{"message.removeMessagesByAssistant", "topic.removeTopic"} {
		if got := len(trpcRequestsFor(f.stub, proc)); got != 0 {
			t.Errorf("%s requests without a click = %d, want 0", proc, got)
		}
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests without a click = %d, want 1", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "OK"); ok {
		t.Errorf("confirmation dialog shown without a click")
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings without a click = %q, want [First chat]", hs)
	}
	if !f.tt.HasExactText("Old question") || !f.tt.HasText("Old answer") {
		t.Errorf("messages without a click changed; texts %q", f.tt.Texts())
	}
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer without a click = %q, want empty", got)
	}
	if st := f.sh.hist.State(); st.SelectedTopicId != "t-1" || len(st.Topics) != 1 {
		t.Errorf("history without a click = %+v, want t-1 selected", st)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatClearSavedConversationRemovesItAndReturnsToNewChat checks the
// clear of a saved conversation: the confirmation's OK calls
// message.removeMessagesByAssistant {agentId, topicId} and topic.removeTopic
// {id} through the tRPC client with the Bearer token, reloads the agent's
// conversations with topic.getTopics, empties the message view and returns
// the chat to a new chat for the agent — no topic selected, the header naming
// the agent, the new chat's own draft in the composer — while the cleared
// conversation's draft goes, another conversation and its draft stay.
func TestShellChatClearSavedConversationRemovesItAndReturnsToNewChat(t *testing.T) {
	f := draftFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	typeComposer(t, f, "new chat draft")
	openConversation(t, f, "First chat")
	typeComposer(t, f, "first draft")
	openConversation(t, f, "Second chat")
	typeComposer(t, f, "second draft")
	openConversation(t, f, "First chat")
	if got := composerValue(t, f); got != "first draft" {
		t.Fatalf("composer back in First chat = %q, want %q", got, "first draft")
	}

	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	waitCleared(t, f, "Researcher")

	// The message view emptied and the chat is a new chat for the agent:
	// the header names the agent and the new chat's draft is in the
	// composer.
	if f.tt.HasText("Old question") {
		t.Errorf("the cleared conversation's messages still shown; texts %q", f.tt.Texts())
	}
	if got := composerValue(t, f); got != "new chat draft" {
		t.Errorf("composer after the clear = %q, want the new chat's draft %q", got, "new chat draft")
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New chat"); ok {
		t.Errorf("New chat button shown in the new chat after the clear; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Could not clear conversation") {
		t.Errorf("an error line shown after a successful clear; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "OK"); ok {
		t.Errorf("confirmation dialog still open after OK")
	}

	// The cleared conversation left the list and the server; the other
	// conversation and its messages stay.
	if got := columnTitles(f.tt, []string{"First chat"}); len(got) != 0 {
		t.Errorf("the cleared conversation still listed = %q; texts %q", got, f.tt.Texts())
	}
	if got := columnTitles(f.tt, []string{"Second chat"}); len(got) != 1 {
		t.Errorf("the other conversation listed = %q, want [Second chat]", got)
	}
	if topics := f.stub.Topics("agt-1"); len(topics) != 1 || topics[0].Id != "t-2" {
		t.Errorf("server topics after the clear = %+v, want only t-2", topics)
	}
	if stored := f.stub.Messages("t-1"); len(stored) != 0 {
		t.Errorf("server messages of the cleared conversation = %+v, want none", stored)
	}
	if stored := f.stub.Messages("t-2"); len(stored) != 1 || stored[0].Id != "m-2" {
		t.Errorf("server messages of the other conversation = %+v, want m-2 kept", stored)
	}
	if st := f.sh.hist.State(); st.SelectedTopicId != "" || len(st.Topics) != 1 || st.Topics[0].Id != "t-2" {
		t.Errorf("history after the clear = %+v, want no selection and only t-2", st)
	}
	if f.sh.chatTopicId.Peek() != "" || f.sh.chatSaveTopicId != "" {
		t.Errorf("open conversation after the clear = topic %q save %q, want a new chat",
			f.sh.chatTopicId.Peek(), f.sh.chatSaveTopicId)
	}

	// The cleared conversation's draft went; the other conversations' and
	// the new chat's drafts stay, with their [Draft] hint.
	if got := f.sh.draftText(draftKey("agt-1", "t-1")); got != "" {
		t.Errorf("cleared conversation's draft = %q, want empty", got)
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-2")); got != "second draft" {
		t.Errorf("other conversation's draft = %q, want %q kept", got, "second draft")
	}
	if got := f.sh.draftText(draftKey("agt-1", "")); got != "new chat draft" {
		t.Errorf("new chat's draft = %q, want %q kept", got, "new chat draft")
	}
	if n := draftHintCount(f.tt); n != 1 {
		t.Errorf("[Draft] hints after the clear = %d, want 1 (Second chat's); texts %q", n, f.tt.Texts())
	}

	// message.removeMessagesByAssistant got {agentId, topicId} as a
	// superjson POST with the Bearer token.
	removeReqs := trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")
	if len(removeReqs) != 1 {
		t.Fatalf("message.removeMessagesByAssistant requests = %d, want 1", len(removeReqs))
	}
	req := removeReqs[0]
	if req.Method != "POST" {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/message.removeMessagesByAssistant" {
		t.Errorf("path = %q, want /trpc/lambda/message.removeMessagesByAssistant", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	input := trpcInput(t, req.Input)
	if input["agentId"] != "agt-1" || input["topicId"] != "t-1" || len(input) != 2 {
		t.Errorf("message.removeMessagesByAssistant input = %v, want {agentId: agt-1, topicId: t-1}", input)
	}

	// Then topic.removeTopic {id} removed the conversation.
	topicReqs := trpcRequestsFor(f.stub, "topic.removeTopic")
	if len(topicReqs) != 1 {
		t.Fatalf("topic.removeTopic requests = %d, want 1", len(topicReqs))
	}
	topicReq := topicReqs[0]
	if topicReq.Method != "POST" || topicReq.Path != "/trpc/lambda/topic.removeTopic" {
		t.Errorf("topic.removeTopic = %s %s, want POST /trpc/lambda/topic.removeTopic", topicReq.Method, topicReq.Path)
	}
	if topicReq.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("topic.removeTopic Authorization = %q, want Bearer %s", topicReq.Authorization, sessiontest.AccessToken)
	}
	topicInput := trpcInput(t, topicReq.Input)
	if topicInput["id"] != "t-1" || len(topicInput) != 1 {
		t.Errorf("topic.removeTopic input = %v, want only {id: t-1}", topicInput)
	}

	// And then the agent's conversations reloaded with topic.getTopics.
	topicsReqs := trpcRequestsFor(f.stub, "topic.getTopics")
	if len(topicsReqs) != 2 {
		t.Fatalf("topic.getTopics requests = %d, want 2 (the open load and the clear's reload)", len(topicsReqs))
	}
	if topicsReqs[1].Method != "GET" || topicsReqs[1].Path != "/trpc/lambda/topic.getTopics" {
		t.Errorf("reload = %s %s, want GET /trpc/lambda/topic.getTopics", topicsReqs[1].Method, topicsReqs[1].Path)
	}
	reloadInput := trpcInput(t, topicsReqs[1].Input)
	if reloadInput["agentId"] != "agt-1" {
		t.Errorf("reload input = %v, want agentId agt-1", reloadInput)
	}
	// The order: messages first, then the conversation, then the reload.
	procs := tRPCProcedures(f.stub)
	removeAt := slices.Index(procs, "message.removeMessagesByAssistant")
	topicAt := slices.Index(procs, "topic.removeTopic")
	reloadAt := -1
	for i, proc := range procs {
		if proc == "topic.getTopics" {
			reloadAt = i
		}
	}
	if removeAt < 0 || topicAt < 0 || reloadAt < 0 || !(removeAt < topicAt && topicAt < reloadAt) {
		t.Errorf("procedures = %v, want message.removeMessagesByAssistant, then topic.removeTopic, then topic.getTopics", procs)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatClearNewChatWithCreatedTopicRemovesMessagesAndTopic checks the
// clear of a new chat whose first send already created its conversation: the
// open conversation's topic id is sent as topicId, the conversation itself is
// removed with topic.removeTopic, the conversations reload, and the chat
// returns to a new chat with its messages and its draft gone.
func TestShellChatClearNewChatWithCreatedTopicRemovesMessagesAndTopic(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Hello back.")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the empty conversations", func() bool {
		return hasEmptyTopicsRow(f.tt) && !f.tt.HasExactText("Loading conversations…")
	})
	sendChatMessage(t, f, "hello")
	eventually(t, f.tt, "the reply and the saved conversation", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			f.tt.HasText("Hello back.") && f.sh.chatSaveTopicId == "t-new-1" &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 2 &&
			f.sh.hist.State().TopicsStatus == history.Ready
	})
	// A draft typed in the new chat belongs to the conversation its first
	// send created.
	typeComposer(t, f, "next question")
	if got := f.sh.draftText(draftKey("agt-1", "t-new-1")); got != "next question" {
		t.Fatalf("draft of the created conversation = %q, want %q", got, "next question")
	}

	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	waitCleared(t, f, "Researcher")

	if f.tt.HasText("Hello back.") {
		t.Errorf("the cleared replies still shown; texts %q", f.tt.Texts())
	}
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer after clearing the new chat = %q, want empty", got)
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-new-1")); got != "" {
		t.Errorf("draft of the cleared conversation = %q, want empty", got)
	}
	eventually(t, f.tt, "the empty conversations after the clear", func() bool {
		return hasEmptyTopicsRow(f.tt) &&
			!f.tt.HasExactText("hello") && f.sh.hist.State().TopicsStatus == history.Ready
	})
	if f.tt.HasText("Could not clear conversation") {
		t.Errorf("an error line shown after a successful clear; texts %q", f.tt.Texts())
	}

	removeReqs := trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")
	if len(removeReqs) != 1 {
		t.Fatalf("message.removeMessagesByAssistant requests = %d, want 1", len(removeReqs))
	}
	input := trpcInput(t, removeReqs[0].Input)
	if input["agentId"] != "agt-1" || input["topicId"] != "t-new-1" || len(input) != 2 {
		t.Errorf("message.removeMessagesByAssistant input = %v, want {agentId: agt-1, topicId: t-new-1}", input)
	}
	topicReqs := trpcRequestsFor(f.stub, "topic.removeTopic")
	if len(topicReqs) != 1 {
		t.Fatalf("topic.removeTopic requests = %d, want 1", len(topicReqs))
	}
	topicInput := trpcInput(t, topicReqs[0].Input)
	if topicInput["id"] != "t-new-1" || len(topicInput) != 1 {
		t.Errorf("topic.removeTopic input = %v, want only {id: t-new-1}", topicInput)
	}
	if topics := f.stub.Topics("agt-1"); len(topics) != 0 {
		t.Errorf("server topics after the clear = %+v, want none", topics)
	}
	if stored := f.stub.Messages("t-new-1"); len(stored) != 0 {
		t.Errorf("server messages after the clear = %+v, want none", stored)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatClearEmptyNewChatReportsNoError checks a new chat with nothing
// to clear: acknowledging the dialog sends message.removeMessagesByAssistant
// with {agentId} alone — no topicId field — and no topic.removeTopic, reloads
// the conversations, leaves the chat a new chat with no error line.
func TestShellChatClearEmptyNewChatReportsNoError(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the empty conversations", func() bool {
		return hasEmptyTopicsRow(f.tt) && !f.tt.HasExactText("Loading conversations…")
	})

	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	waitCleared(t, f, "Researcher")

	if f.tt.HasText("Could not clear conversation") {
		t.Errorf("an error line shown for a new chat with nothing to clear; texts %q", f.tt.Texts())
	}
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer = %q, want empty", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New chat"); ok {
		t.Errorf("New chat button shown for an empty new chat; texts %q", f.tt.Texts())
	}
	removeReqs := trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")
	if len(removeReqs) != 1 {
		t.Fatalf("message.removeMessagesByAssistant requests = %d, want 1", len(removeReqs))
	}
	input := trpcInput(t, removeReqs[0].Input)
	if input["agentId"] != "agt-1" || len(input) != 1 {
		t.Errorf("message.removeMessagesByAssistant input = %v, want only {agentId: agt-1}", input)
	}
	if _, present := input["topicId"]; present {
		t.Errorf("message.removeMessagesByAssistant input = %v, want no topicId for a new chat", input)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 0 {
		t.Errorf("topic.removeTopic requests = %d, want 0 for a new chat", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requests = %d, want 2 (the open load and the clear's reload)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatClearFailureShowsErrorAndKeepsView checks a failed
// message.removeMessagesByAssistant: the error line (chat-clear-error) names
// the failure with the server's answer, the confirmation closes, the message
// view, the selected conversation and its draft stay as they were, nothing is
// reloaded — and retrying Clear after the server recovers clears the
// conversation.
func TestShellChatClearFailureShowsErrorAndKeepsView(t *testing.T) {
	f := draftFixture(t, func(s *sessiontest.Server) {
		s.FailRemoveMessagesByAssistant(500, "the message store is down")
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	openConversation(t, f, "First chat")
	typeComposer(t, f, "first draft")

	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	eventually(t, f.tt, "the clear error line", func() bool {
		return f.tt.HasText("Could not clear conversation") && !f.sh.chatClearing.Peek()
	})
	for _, want := range []string{"Could not clear conversation", "HTTP 500", "the message store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("clear error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "OK"); ok {
		t.Errorf("confirmation dialog still open after the failed clear")
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings after the failed clear = %q, want [First chat] kept", hs)
	}
	if !f.tt.HasExactText("Old question") {
		t.Errorf("messages lost after the failed clear; texts %q", f.tt.Texts())
	}
	if got := composerValue(t, f); got != "first draft" {
		t.Errorf("composer after the failed clear = %q, want %q kept", got, "first draft")
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-1")); got != "first draft" {
		t.Errorf("First chat's draft after the failed clear = %q, want %q kept", got, "first draft")
	}
	if !f.tt.HasExactText("First chat") || !f.tt.HasExactText("Second chat") {
		t.Errorf("conversations missing after the failed clear; texts %q", f.tt.Texts())
	}
	if st := f.sh.hist.State(); st.SelectedTopicId != "t-1" {
		t.Errorf("selected topic after the failed clear = %q, want t-1 kept", st.SelectedTopicId)
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")); got != 1 {
		t.Errorf("message.removeMessagesByAssistant requests after the failure = %d, want 1", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 0 {
		t.Errorf("topic.removeTopic requests after the failure = %d, want 0", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests after the failure = %d, want 1 (no reload)", got)
	}
	if topics := f.stub.Topics("agt-1"); len(topics) != 2 {
		t.Errorf("server topics after the failure = %+v, want both kept", topics)
	}
	if stored := f.stub.Messages("t-1"); len(stored) != 1 {
		t.Errorf("server messages after the failure = %+v, want the seeded message kept", stored)
	}
	if btn, ok := clearButton(f.tt); !ok || btn.Disabled {
		t.Errorf("Clear button after the failed clear = %+v (present %v), want enabled for the retry", btn, ok)
	}

	// After the server recovers, Clear retries and clears the conversation.
	f.stub.FailRemoveMessagesByAssistant(0, "")
	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	waitCleared(t, f, "Researcher")
	if got := columnTitles(f.tt, []string{"First chat"}); len(got) != 0 {
		t.Errorf("the cleared conversation still listed = %q; texts %q", got, f.tt.Texts())
	}
	if got := columnTitles(f.tt, []string{"Second chat"}); len(got) != 1 {
		t.Errorf("the other conversation listed = %q, want [Second chat]", got)
	}
	if f.tt.HasText("Could not clear conversation") {
		t.Errorf("error line still shown after the successful retry; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Old question") {
		t.Errorf("the cleared conversation's messages still shown after the retry; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")); got != 2 {
		t.Errorf("message.removeMessagesByAssistant requests after the retry = %d, want 2", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 1 {
		t.Errorf("topic.removeTopic requests after the retry = %d, want 1", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requests after the retry = %d, want 2 (the open load and the reload)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatClearTopicDeleteFailureKeepsView checks a failed
// topic.removeTopic after the messages were cleared: the error line names the
// failure, the view and the selected conversation stay as they were, nothing
// is reloaded — and retrying Clear after the server recovers clears the
// conversation.
func TestShellChatClearTopicDeleteFailureKeepsView(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.FailRemoveTopic(500, "the topic store is down")
	})
	openSavedTopic(t, f)

	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	eventually(t, f.tt, "the clear error line", func() bool {
		return f.tt.HasText("Could not clear conversation") && !f.sh.chatClearing.Peek()
	})
	for _, want := range []string{"Could not clear conversation", "HTTP 500", "the topic store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("clear error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings after the failed clear = %q, want [First chat] kept", hs)
	}
	if !f.tt.HasExactText("Old question") || !f.tt.HasText("Old answer") {
		t.Errorf("messages lost after the failed clear; texts %q", f.tt.Texts())
	}
	if st := f.sh.hist.State(); st.SelectedTopicId != "t-1" {
		t.Errorf("selected topic after the failed clear = %q, want t-1 kept", st.SelectedTopicId)
	}
	if !f.tt.HasExactText("First chat") {
		t.Errorf("the conversation row missing after the failed clear; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")); got != 1 {
		t.Errorf("message.removeMessagesByAssistant requests = %d, want 1", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 1 {
		t.Errorf("topic.removeTopic requests = %d, want 1", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests = %d, want 1 (no reload on the failure)", got)
	}
	if topics := f.stub.Topics("agt-1"); len(topics) != 1 || topics[0].Id != "t-1" {
		t.Errorf("server topics after the failed delete = %+v, want t-1 kept", topics)
	}

	f.stub.FailRemoveTopic(0, "")
	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	waitCleared(t, f, "Researcher")
	if got := columnTitles(f.tt, []string{"First chat"}); len(got) != 0 {
		t.Errorf("the cleared conversation still listed = %q; texts %q", got, f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 2 {
		t.Errorf("topic.removeTopic requests after the retry = %d, want 2", got)
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")); got != 2 {
		t.Errorf("message.removeMessagesByAssistant requests after the retry = %d, want 2", got)
	}
	if topics := f.stub.Topics("agt-1"); len(topics) != 0 {
		t.Errorf("server topics after the retry = %+v, want none", topics)
	}
	if stored := f.stub.Messages("t-1"); len(stored) != 0 {
		t.Errorf("server messages after the retry = %+v, want none", stored)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatClearDisabledInFlight checks that while the clear request is
// in flight the Clear button is disabled, a click on it opens nothing and
// sends no second request; once the server answers the clear completes and
// the button is enabled again.
func TestShellChatClearDisabledInFlight(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.HoldRemoveMessagesByAssistant()
	})
	t.Cleanup(f.stub.ReleaseRemoveMessagesByAssistant)
	openSavedTopic(t, f)

	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	eventually(t, f.tt, "the clear request in flight", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")) == 1 &&
			f.sh.chatClearing.Peek()
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "OK"); ok {
		t.Errorf("confirmation dialog still open while the clear is in flight")
	}
	btn, ok := clearButton(f.tt)
	if !ok {
		t.Fatalf("Clear button missing while the clear is in flight; texts %q", f.tt.Texts())
	}
	if !btn.Disabled {
		t.Errorf("Clear button while the clear is in flight = %+v, want disabled", btn)
	}
	f.tt.ClickAt(btn.Bounds.Center())
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "OK"); ok {
		t.Errorf("the confirmation opened from a disabled Clear button while the clear is in flight")
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")); got != 1 {
		t.Errorf("message.removeMessagesByAssistant requests while in flight = %d, want 1 (no double submit)", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 0 {
		t.Errorf("topic.removeTopic requests while the clear is in flight = %d, want 0", got)
	}

	f.stub.ReleaseRemoveMessagesByAssistant()
	waitCleared(t, f, "Researcher")
	if got := columnTitles(f.tt, []string{"First chat"}); len(got) != 0 {
		t.Errorf("the cleared conversation still listed = %q; texts %q", got, f.tt.Texts())
	}
	if btn, ok := clearButton(f.tt); !ok || btn.Disabled {
		t.Errorf("Clear button after the clear = %+v (present %v), want enabled", btn, ok)
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")); got != 1 {
		t.Errorf("message.removeMessagesByAssistant requests after the clear = %d, want 1", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 1 {
		t.Errorf("topic.removeTopic requests after the clear = %d, want 1", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatClearDisabledWhileStreaming checks that while a reply streams
// the Clear button is disabled and opens no confirmation, and is enabled again
// once the reply is done.
func TestShellChatClearDisabledWhileStreaming(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("Reply")
		s.HoldChatBefore()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openSavedTopic(t, f)

	sendChatMessage(t, f, "new question")
	eventually(t, f.tt, "the reply streaming", func() bool {
		return f.sh.chatStreaming.Peek() && len(f.stub.ChatRequests()) == 1
	})
	btn, ok := clearButton(f.tt)
	if !ok {
		t.Fatalf("Clear button missing while a reply streams; texts %q", f.tt.Texts())
	}
	if !btn.Disabled {
		t.Errorf("Clear button while a reply streams = %+v, want disabled", btn)
	}
	f.tt.ClickAt(btn.Bounds.Center())
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "OK"); ok {
		t.Errorf("the confirmation opened from the disabled Clear button while a reply streams")
	}

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the reply done", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("Reply")
	})
	if btn, ok := clearButton(f.tt); !ok || btn.Disabled {
		t.Errorf("Clear button after the reply = %+v (present %v), want enabled", btn, ok)
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")); got != 0 {
		t.Errorf("message.removeMessagesByAssistant requests = %d, want 0", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatClearDisabledWhileComposerDisabled checks that while a selected
// conversation's messages load, and after their load failed, the Clear button
// is disabled and opens no confirmation; once the messages load (or Retry
// succeeds) it is enabled.
func TestShellChatClearDisabledWhileComposerDisabled(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.HoldMessages()
	})
	t.Cleanup(f.stub.ReleaseMessages)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat")
	})
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the loading messages with a disabled composer", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && msg.Disabled && f.tt.HasExactText("Loading messages…")
	})
	btn, ok := clearButton(f.tt)
	if !ok {
		t.Fatalf("Clear button missing while the messages load; texts %q", f.tt.Texts())
	}
	if !btn.Disabled {
		t.Errorf("Clear button while the messages load = %+v, want disabled", btn)
	}
	f.tt.ClickAt(btn.Bounds.Center())
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "OK"); ok {
		t.Errorf("the confirmation opened from the disabled Clear button while the messages load")
	}

	f.stub.ReleaseMessages()
	eventually(t, f.tt, "the loaded conversation", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled && f.tt.HasExactText("Old question")
	})
	if btn, ok := clearButton(f.tt); !ok || btn.Disabled {
		t.Errorf("Clear button after the messages loaded = %+v (present %v), want enabled", btn, ok)
	}

	// A failed message load disables the composer, and Clear with it, until
	// Retry succeeds.
	f2 := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.FailMessages(500, "the message store is down")
	})
	openChat(t, f2, "Researcher")
	eventually(t, f2.tt, "the conversations", func() bool {
		return f2.tt.HasExactText("First chat")
	})
	if err := f2.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f2.tt, "the failed message load", func() bool {
		msg, ok := f2.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && msg.Disabled && f2.tt.HasText("Could not load messages")
	})
	btn, ok = clearButton(f2.tt)
	if !ok {
		t.Fatalf("Clear button missing after the failed message load; texts %q", f2.tt.Texts())
	}
	if !btn.Disabled {
		t.Errorf("Clear button after the failed message load = %+v, want disabled", btn)
	}
	f2.stub.FailMessages(0, "")
	clickButtonNamed(t, f2.tt, "Retry", 0)
	eventually(t, f2.tt, "the retried message load", func() bool {
		msg, ok := f2.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled && f2.tt.HasExactText("Old question")
	})
	if btn, ok := clearButton(f2.tt); !ok || btn.Disabled {
		t.Errorf("Clear button after the retried message load = %+v (present %v), want enabled", btn, ok)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
	if u := f2.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatClear401RefreshAndRetries checks the shell path of a 401 on
// message.removeMessagesByAssistant: the first call is refused, the auth
// service refreshes the token once, and the retried call clears the
// conversation; topic.removeTopic and the topic.getTopics reload then run
// with the refreshed token.
func TestShellChatClear401RefreshAndRetries(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.RequireRemoveMessagesByAssistantToken(sessiontest.NewAccessToken)
	})
	openSavedTopic(t, f)

	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	waitCleared(t, f, "Researcher")
	eventually(t, f.tt, "the cleared conversation after the token refresh", func() bool {
		st := f.sh.hist.State()
		return st.TopicsStatus == history.Ready && st.SelectedTopicId == "" &&
			len(st.Topics) == 0 && len(f.sh.chatMessages.Peek()) == 0
	})
	reqs := trpcRequestsFor(f.stub, "message.removeMessagesByAssistant")
	if len(reqs) != 2 {
		t.Fatalf("message.removeMessagesByAssistant requests = %d, want 2 (401 then retry)", len(reqs))
	}
	if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
		reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
			reqs[0].Authorization, reqs[1].Authorization)
	}
	for i, req := range reqs {
		if req.Method != "POST" || req.Path != "/trpc/lambda/message.removeMessagesByAssistant" {
			t.Errorf("request %d = %s %s, want POST /trpc/lambda/message.removeMessagesByAssistant", i, req.Method, req.Path)
		}
		input := trpcInput(t, req.Input)
		if input["agentId"] != "agt-1" || input["topicId"] != "t-1" || len(input) != 2 {
			t.Errorf("request %d input = %v, want the same {agentId: agt-1, topicId: t-1} retried", i, input)
		}
	}
	forms := f.stub.TokenForms()
	if len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token forms = %v, want one refresh_token grant", forms)
	}
	topicReqs := trpcRequestsFor(f.stub, "topic.removeTopic")
	if len(topicReqs) != 1 {
		t.Fatalf("topic.removeTopic requests = %d, want 1", len(topicReqs))
	}
	if topicReqs[0].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("topic.removeTopic Authorization = %q, want the refreshed token %s",
			topicReqs[0].Authorization, sessiontest.NewAccessToken)
	}
	topicsReqs := trpcRequestsFor(f.stub, "topic.getTopics")
	if len(topicsReqs) != 2 {
		t.Fatalf("topic.getTopics requests = %d, want 2 (the open load and the clear's reload)", len(topicsReqs))
	}
	if topicsReqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("reload Authorization = %q, want the refreshed token %s",
			topicsReqs[1].Authorization, sessiontest.NewAccessToken)
	}
	for _, text := range f.tt.Texts() {
		if strings.Contains(text, sessiontest.AccessToken) || strings.Contains(text, sessiontest.NewAccessToken) {
			t.Errorf("the window shows a token: %q", text)
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
