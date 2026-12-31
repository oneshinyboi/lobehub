package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// clickButtonNamed clicks the i-th button with accessible name name (top to
// bottom, then left to right) in the window.
func clickButtonNamed(t *testing.T, tt *ui.Tester, name string, i int) {
	t.Helper()
	bs := buttonsNamed(tt, name)
	if len(bs) <= i {
		t.Fatalf("%s buttons = %d, want at least %d; texts %q", name, len(bs), i+1, tt.Texts())
	}
	slices.SortFunc(bs, byPosition)
	b := bs[i]
	if b.Bounds.Empty() {
		t.Fatalf("%s button %d has no visible bounds: %+v", name, i, b)
	}
	tt.ClickAt(b.Bounds.Center())
}

// clickMessageButtonNamed clicks the i-th button with accessible name name
// among the Messages list's message action bars (top to bottom), leaving out
// the Conversations column's own Delete buttons.
func clickMessageButtonNamed(t *testing.T, tt *ui.Tester, name string, i int) {
	t.Helper()
	bs := messageButtonsNamed(tt, name)
	if len(bs) <= i {
		t.Fatalf("message %s buttons = %d, want at least %d; texts %q", name, len(bs), i+1, tt.Texts())
	}
	slices.SortFunc(bs, byPosition)
	b := bs[i]
	if b.Bounds.Empty() {
		t.Fatalf("message %s button %d has no visible bounds: %+v", name, i, b)
	}
	tt.ClickAt(b.Bounds.Center())
}

// inMessagesList reports whether the Messages list shows a text or label
// containing s: a message bubble, a reply or its actions, not the
// Conversations column's conversation titles and actions.
func inMessagesList(tt *ui.Tester, s string) bool {
	list, ok := tt.AccessByRole(ui.RoleList, "Messages")
	if !ok {
		return false
	}
	all := tt.AccessAll()
	parents := make(map[uint64]uint64, len(all))
	for _, a := range all {
		parents[a.ID] = a.ParentID
	}
	inside := func(id uint64) bool {
		for id = parents[id]; id != 0; id = parents[id] {
			if id == list.ID {
				return true
			}
		}
		return false
	}
	for _, a := range all {
		if a.Role == ui.RoleText && inside(a.ID) && strings.Contains(a.Name, s) {
			return true
		}
	}
	return false
}

// messageSnapshot is what a test checks of one chatMessage: its role and
// text.
type messageSnapshot struct {
	role chat.Role
	text string
}

// messageSnapshots returns the roles and texts of ms in order.
func messageSnapshots(ms []*chatMessage) []messageSnapshot {
	out := make([]messageSnapshot, 0, len(ms))
	for _, m := range ms {
		out = append(out, messageSnapshot{role: m.role, text: m.text.Peek()})
	}
	return out
}

// TestShellChatEditTruncatesFillsComposerAndSendsRemaining checks that a
// user message's Edit action removes that message and every message after
// it, puts its text into the composer (replacing the composer's text),
// focuses the composer and sends nothing until the user sends; the following
// send then carries the remaining conversation and the new user text through
// the F-052 path.
func TestShellChatEditTruncatesFillsComposerAndSendsRemaining(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("First reply")
	})
	f.stub.SetChatChunks("Second reply")
	sendChatMessage(t, f, "Second question")
	eventually(t, f.tt, "the second reply", func() bool {
		return len(f.stub.ChatRequests()) == 2 && len(f.sh.chatMessages.Peek()) == 4 &&
			!f.sh.chatStreaming.Peek() && f.tt.HasText("Second reply")
	})

	// Every user message has Edit and every message has Delete; the Edit
	// button sits in its user row beside Copy.
	edits := buttonsNamed(f.tt, "Edit")
	if len(edits) != 2 {
		t.Fatalf("Edit buttons = %d, want 2 (one per user message); texts %q", len(edits), f.tt.Texts())
	}
	deletes := messageButtonsNamed(f.tt, "Delete")
	if len(deletes) != 4 {
		t.Fatalf("Delete buttons = %d, want 4 (one per message); texts %q", len(deletes), f.tt.Texts())
	}
	copies := buttonsNamed(f.tt, "Copy")
	if len(copies) != 4 {
		t.Fatalf("Copy buttons = %d, want 4 (one per message); texts %q", len(copies), f.tt.Texts())
	}
	slices.SortFunc(edits, byPosition)
	slices.SortFunc(copies, byPosition)
	slices.SortFunc(deletes, byPosition)
	for i, copyAt := range []int{0, 2} {
		if dy := edits[i].Bounds.Center().Y - copies[copyAt].Bounds.Center().Y; dy < -4 || dy > 4 {
			t.Errorf("Edit %d at y=%.1f is not in its user message row (Copy at y=%.1f)",
				i, edits[i].Bounds.Center().Y, copies[copyAt].Bounds.Center().Y)
		}
	}
	for i := range copies {
		if dy := deletes[i].Bounds.Center().Y - copies[i].Bounds.Center().Y; dy < -4 || dy > 4 {
			t.Errorf("Delete %d at y=%.1f is not in its message row (Copy at y=%.1f)",
				i, deletes[i].Bounds.Center().Y, copies[i].Bounds.Center().Y)
		}
	}

	// A draft in the composer is replaced by the edited message's text.
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type("a draft to replace")
	beforeReqs := len(f.stub.Requests())

	clickButtonNamed(t, f.tt, "Edit", 1) // the second user message
	wantAfterEdit := []messageSnapshot{
		{chat.RoleUser, "First question"},
		{chat.RoleAssistant, "First reply"},
	}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, wantAfterEdit) {
		t.Fatalf("messages after Edit = %+v, want %+v (the edited message and every message after it dropped)", got, wantAfterEdit)
	}
	if f.tt.HasText("Second reply") {
		t.Errorf("a message after the edited one is still shown; texts %q", f.tt.Texts())
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || field.Value != "Second question" {
		t.Errorf("composer after Edit = %q (present %v), want %q", field.Value, ok, "Second question")
	}
	if !f.tt.Focused("Message") {
		t.Errorf("the composer does not have the focus after Edit")
	}
	if got := len(f.stub.ChatRequests()); got != 2 {
		t.Errorf("chat requests after Edit = %d, want 2 (nothing is sent until the user sends)", got)
	}
	if got := len(f.stub.Requests()); got != beforeReqs {
		t.Errorf("API requests after Edit = %d, want %d (Edit uses no network)", got, beforeReqs)
	}

	// The user changes the text and sends; the request carries the remaining
	// conversation and the new user text.
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Type("Second question, revised")
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || field.Value != "Second question, revised" {
		t.Fatalf("composer after typing = %q (present %v), want %q", field.Value, ok, "Second question, revised")
	}
	f.stub.SetChatChunks("Third reply")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send after Edit: %v", err)
	}
	eventually(t, f.tt, "the third reply", func() bool {
		return len(f.stub.ChatRequests()) == 3 && len(f.sh.chatMessages.Peek()) == 4 &&
			!f.sh.chatStreaming.Peek() && f.tt.HasText("Third reply")
	})
	bodies := sentBodies(t, f.stub)
	if len(bodies) != 3 {
		t.Fatalf("chat requests = %d, want 3", len(bodies))
	}
	wantMessages := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "First question"},
		{Role: chat.RoleAssistant, Content: "First reply"},
		{Role: chat.RoleUser, Content: "Second question, revised"},
	}
	if !slices.Equal(bodies[2].Messages, wantMessages) {
		t.Errorf("send after Edit messages = %+v, want %+v (remaining history then the new user text)", bodies[2].Messages, wantMessages)
	}
	if f.tt.HasText("Second reply") {
		t.Errorf("the dropped reply came back after the send; texts %q", f.tt.Texts())
	}

	// Editing the first user message drops every message and fills the
	// composer.
	clickButtonNamed(t, f.tt, "Edit", 0)
	if got := len(f.sh.chatMessages.Peek()); got != 0 {
		t.Errorf("messages after editing the first user message = %d, want 0", got)
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || field.Value != "First question" {
		t.Errorf("composer after editing the first user message = %q (present %v), want %q", field.Value, ok, "First question")
	}
	if !f.tt.Focused("Message") {
		t.Errorf("the composer does not have the focus after editing the first user message")
	}
	if got := len(f.stub.ChatRequests()); got != 3 {
		t.Errorf("chat requests after editing the first user message = %d, want 3 (nothing sent)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatDeleteRemovesUserAndAssistantMessages checks that every user
// and assistant message of a new chat has a Delete action: deleting removes
// that message from the conversation, keeps the other messages in order and
// sends no request.
func TestShellChatDeleteRemovesUserAndAssistantMessages(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("First reply")
	})
	f.stub.SetChatChunks("Second reply")
	sendChatMessage(t, f, "Second question")
	eventually(t, f.tt, "the second reply", func() bool {
		return len(f.stub.ChatRequests()) == 2 && len(f.sh.chatMessages.Peek()) == 4 &&
			!f.sh.chatStreaming.Peek() && f.tt.HasText("Second reply")
	})
	if got := len(messageButtonsNamed(f.tt, "Delete")); got != 4 {
		t.Fatalf("Delete buttons = %d, want 4 (one per message); texts %q", got, f.tt.Texts())
	}
	beforeReqs := len(f.stub.Requests())

	// Delete the first assistant message (row 2).
	clickMessageButtonNamed(t, f.tt, "Delete", 1)
	wantAfterAssistant := []messageSnapshot{
		{chat.RoleUser, "First question"},
		{chat.RoleUser, "Second question"},
		{chat.RoleAssistant, "Second reply"},
	}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, wantAfterAssistant) {
		t.Errorf("messages after deleting the assistant message = %+v, want %+v (order kept)", got, wantAfterAssistant)
	}
	if f.tt.HasText("First reply") {
		t.Errorf("the deleted assistant message is still shown; texts %q", f.tt.Texts())
	}

	// Delete the first user message (row 1 of what is left).
	clickMessageButtonNamed(t, f.tt, "Delete", 0)
	wantAfterUser := []messageSnapshot{
		{chat.RoleUser, "Second question"},
		{chat.RoleAssistant, "Second reply"},
	}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, wantAfterUser) {
		t.Errorf("messages after deleting the user message = %+v, want %+v (order kept)", got, wantAfterUser)
	}
	if inMessagesList(f.tt, "First question") {
		t.Errorf("the deleted user message is still shown; texts %q", f.tt.Texts())
	}
	if got := len(f.stub.ChatRequests()); got != 2 {
		t.Errorf("chat requests after Delete = %d, want 2 (Delete sends nothing)", got)
	}
	if got := len(f.stub.Requests()); got != beforeReqs {
		t.Errorf("API requests after Delete = %d, want %d (Delete uses no network)", got, beforeReqs)
	}
	if got := len(buttonsNamed(f.tt, "Copy")); got != 2 {
		t.Errorf("Copy buttons after Delete = %d, want 2 (one per remaining message)", got)
	}
	if got := len(buttonsNamed(f.tt, "Edit")); got != 1 {
		t.Errorf("Edit buttons after Delete = %d, want 1 (the remaining user message)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatEditDeleteDisabledWhileStreaming checks that while an
// assistant reply streams Edit and Delete are disabled while Copy keeps
// working, that neither changes the conversation then, and that both are
// enabled again once the reply finishes.
func TestShellChatEditDeleteDisabledWhileStreaming(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
		s.HoldChat()
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the reply mid-stream", func() bool {
		return len(f.stub.ChatRequests()) == 1 && f.sh.chatStreaming.Peek() &&
			len(f.sh.chatMessages.Peek()) == 2 && f.tt.HasText("First reply")
	})

	edits := buttonsNamed(f.tt, "Edit")
	if len(edits) != 1 {
		t.Fatalf("Edit buttons while streaming = %d, want 1; texts %q", len(edits), f.tt.Texts())
	}
	if !edits[0].Disabled {
		t.Errorf("Edit enabled while the reply streams: %+v", edits[0])
	}
	deletes := messageButtonsNamed(f.tt, "Delete")
	if len(deletes) != 2 {
		t.Fatalf("Delete buttons while streaming = %d, want 2; texts %q", len(deletes), f.tt.Texts())
	}
	for i, b := range deletes {
		if !b.Disabled {
			t.Errorf("Delete %d enabled while the reply streams: %+v", i, b)
		}
	}
	if regen, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); !ok || !regen.Disabled {
		t.Errorf("Regenerate while streaming = %+v (present %v), want present and disabled", regen, ok)
	}
	copies := buttonsNamed(f.tt, "Copy")
	if len(copies) != 2 {
		t.Fatalf("Copy buttons while streaming = %d, want 2; texts %q", len(copies), f.tt.Texts())
	}
	for i, b := range copies {
		if b.Disabled {
			t.Errorf("Copy %d disabled while the reply streams: %+v", i, b)
		}
	}

	// Copy keeps working while the reply streams.
	clickButtonNamed(t, f.tt, "Copy", 0)
	if got := f.tt.Clipboard(); got != "First question" {
		t.Errorf("clipboard during the stream = %q, want %q", got, "First question")
	}

	// Disabled buttons ignore clicks, and the handlers refuse as well.
	clickButtonNamed(t, f.tt, "Edit", 0)
	clickMessageButtonNamed(t, f.tt, "Delete", 0)
	f.sh.editChatMessage(f.sh.chatMessages.Peek()[0])
	f.sh.deleteChatMessage(f.sh.chatMessages.Peek()[0])
	f.tt.Frame()
	if got := len(f.sh.chatMessages.Peek()); got != 2 {
		t.Errorf("messages while streaming = %d, want 2 (Edit and Delete disabled)", got)
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || field.Value != "" {
		t.Errorf("composer while streaming = %q (present %v), want empty", field.Value, ok)
	}
	if got := len(f.stub.ChatRequests()); got != 1 {
		t.Errorf("chat requests while streaming = %d, want 1", got)
	}

	// Once the reply is done, Edit and Delete are enabled again.
	f.stub.ReleaseChat()
	eventually(t, f.tt, "the streamed reply to finish", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			f.tt.HasText("First reply")
	})
	eventually(t, f.tt, "Edit and Delete enabled after the stream", func() bool {
		es := buttonsNamed(f.tt, "Edit")
		ds := messageButtonsNamed(f.tt, "Delete")
		return len(es) == 1 && !es[0].Disabled && len(ds) == 2 && !ds[0].Disabled && !ds[1].Disabled
	})
	clickMessageButtonNamed(t, f.tt, "Delete", 1) // the assistant reply
	if got := len(f.sh.chatMessages.Peek()); got != 1 {
		t.Errorf("messages after Delete once the stream ended = %d, want 1", got)
	}
	if f.tt.HasText("First reply") {
		t.Errorf("the deleted assistant reply is still shown; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatHistoryHasNoEditOrDelete checks that the history a selected
// saved conversation loads keeps Copy only: no Edit and no Delete; edit
// and delete calls leave that history untouched and send nothing, while
// the composer shows ready to continue the conversation.
func TestShellChatHistoryHasNoEditOrDelete(t *testing.T) {
	const userText = "Saved **question**"
	const assistantText = "Saved **answer**"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr(userText)},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr(assistantText)},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the topic's messages with Copy buttons", func() bool {
		return f.tt.HasExactText(userText) && f.tt.HasText("Saved answer") &&
			len(buttonsNamed(f.tt, "Copy")) == 2
	})
	if got := len(messageButtonsNamed(f.tt, "Edit")); got != 0 {
		t.Errorf("Edit buttons in saved history = %d, want 0; texts %q", got, f.tt.Texts())
	}
	if got := len(messageButtonsNamed(f.tt, "Delete")); got != 0 {
		t.Errorf("Delete buttons in saved history = %d, want 0; texts %q", got, f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); ok {
		t.Errorf("Regenerate shown in saved history; texts %q", f.tt.Texts())
	}

	beforeReqs := len(f.stub.Requests())
	ms := f.sh.chatMessages.Peek()
	f.sh.editChatMessage(ms[0])
	f.sh.deleteChatMessage(ms[1])
	f.tt.Frame()
	want := []messageSnapshot{
		{chat.RoleUser, userText},
		{chat.RoleAssistant, assistantText},
	}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, want) {
		t.Errorf("history messages after edit/delete calls = %+v, want %+v (unchanged)", got, want)
	}
	if ms := f.sh.chatMessages.Peek(); len(ms) != 2 || !ms[0].fromHistory || !ms[1].fromHistory {
		t.Errorf("history messages lost their saved-history mark after edit/delete calls")
	}
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message composer missing in the selected conversation; texts %q", f.tt.Texts())
	}
	if msg.Disabled {
		t.Errorf("Message composer disabled after the messages loaded: %+v", msg)
	}
	if got := len(f.stub.Requests()); got != beforeReqs {
		t.Errorf("API requests after history edit/delete calls = %d, want %d", got, beforeReqs)
	}
	if got := len(f.stub.ChatRequests()); got != 0 {
		t.Errorf("chat requests from saved history = %d, want 0", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatDeleteLastAssistantRemovesRegenerate checks that deleting the
// last assistant message leaves the conversation ending in the user message,
// with Regenerate absent per the F-059 rules and Copy, Edit and Delete still
// on the remaining row.
func TestShellChatDeleteLastAssistantRemovesRegenerate(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply and Regenerate", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate")
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && ok
	})
	beforeReqs := len(f.stub.Requests())
	clickMessageButtonNamed(t, f.tt, "Delete", 1) // the assistant reply

	want := []messageSnapshot{{chat.RoleUser, "First question"}}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, want) {
		t.Fatalf("messages after deleting the last assistant reply = %+v, want %+v", got, want)
	}
	if f.tt.HasText("First reply") {
		t.Errorf("the deleted assistant reply is still shown; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); ok {
		t.Errorf("Regenerate shown with the conversation ending in the user message; texts %q", f.tt.Texts())
	}
	for name, count := range map[string]int{"Copy": 1, "Edit": 1, "Delete": 1, "Regenerate": 0} {
		if got := len(messageButtonsNamed(f.tt, name)); got != count {
			t.Errorf("%s buttons = %d, want %d; texts %q", name, got, count, f.tt.Texts())
		}
	}
	if got := len(f.stub.ChatRequests()); got != 1 {
		t.Errorf("chat requests after Delete = %d, want 1 (Delete sends nothing)", got)
	}
	if got := len(f.stub.Requests()); got != beforeReqs {
		t.Errorf("API requests after Delete = %d, want %d (Delete uses no network)", got, beforeReqs)
	}
	// Regenerate stays absent with the user message last.
	f.sh.regenerateLastReply()
	f.tt.Frame()
	if got := len(f.sh.chatMessages.Peek()); got != 1 {
		t.Errorf("messages after regenerate with the user message last = %d, want 1 (unchanged)", got)
	}
	if got := len(f.stub.ChatRequests()); got != 1 {
		t.Errorf("chat requests after regenerate with the user message last = %d, want 1", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatDeleteAllLeavesComposerUsable checks that deleting every
// message leaves the empty message list with the composer still usable: a
// new message sends with the agent's SystemRole only.
func TestShellChatDeleteAllLeavesComposerUsable(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("First reply")
	})
	clickMessageButtonNamed(t, f.tt, "Delete", 1) // the assistant reply
	clickMessageButtonNamed(t, f.tt, "Delete", 0) // the user message
	if got := len(f.sh.chatMessages.Peek()); got != 0 {
		t.Fatalf("messages after deleting every message = %d, want 0", got)
	}
	if inMessagesList(f.tt, "First question") || inMessagesList(f.tt, "First reply") {
		t.Errorf("deleted messages still shown; texts %q", f.tt.Texts())
	}
	for _, name := range []string{"Copy", "Edit", "Delete", "Regenerate"} {
		if got := len(messageButtonsNamed(f.tt, name)); got != 0 {
			t.Errorf("%s buttons with an empty conversation = %d, want 0", name, got)
		}
	}

	// The composer stays usable: Send enables with text and sends with the
	// SystemRole and the new user message only.
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok {
		t.Fatalf("Message composer missing after deleting every message; texts %q", f.tt.Texts())
	}
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Send with an empty composer = %+v, want present and disabled", send)
	}
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type("Fresh start")
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || send.Disabled {
		t.Fatalf("Send disabled with text typed after the deletes; texts %q", f.tt.Texts())
	}
	f.stub.SetChatChunks("Fresh reply")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send after the deletes: %v", err)
	}
	eventually(t, f.tt, "the fresh reply", func() bool {
		return len(f.stub.ChatRequests()) == 2 && len(f.sh.chatMessages.Peek()) == 2 &&
			!f.sh.chatStreaming.Peek() && f.tt.HasText("Fresh reply")
	})
	bodies := sentBodies(t, f.stub)
	want := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Fresh start"},
	}
	if len(bodies) != 2 || !slices.Equal(bodies[1].Messages, want) {
		t.Errorf("send after deleting every message = %+v, want %+v", bodies, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
