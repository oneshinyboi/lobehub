package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// renameField returns the inline rename field of the Conversations column.
func renameField(tt *ui.Tester) (ui.AccessInfo, bool) {
	return tt.AccessByRole(ui.RoleTextField, "Conversation title")
}

// startRename clicks the i-th conversation row's Rename action (top to
// bottom) and checks the row turned into the focused inline editor.
func startRename(t *testing.T, tt *ui.Tester, i int) ui.AccessInfo {
	t.Helper()
	clickButtonNamed(t, tt, "Rename", i)
	field, ok := renameField(tt)
	if !ok {
		t.Fatalf("rename field missing after clicking Rename; texts %q", tt.Texts())
	}
	return field
}

// replaceFieldText selects the focused field's text and types text in its
// place.
func replaceFieldText(tt *ui.Tester, text string) {
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(text)
}

// TestShellChatRenameTopicEnterSaves checks inline rename through the shell:
// each conversation row has Rename and Delete actions; clicking Rename turns
// the row title into a focused single-line field pre-filled with the current
// title; Enter sends topic.updateTopic {id, value: {title}} as a superjson
// POST with the Bearer token, and on success the row and the selected chat's
// header show the new title while the other conversation stays.
func TestShellChatRenameTopicEnterSaves(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	if got := len(buttonsNamed(f.tt, "Rename")); got != 2 {
		t.Fatalf("Rename buttons = %d, want one per conversation", got)
	}
	if got := len(buttonsNamed(f.tt, "Delete")); got != 2 {
		t.Fatalf("Delete buttons = %d, want one per conversation", got)
	}

	// Select the conversation, so its title is the chat header too.
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the selected conversation's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "First chat" && f.tt.HasText("Saved answer")
	})

	field := startRename(t, f.tt, 0)
	if field.Value != "First chat" {
		t.Errorf("rename field value = %q, want the current title %q", field.Value, "First chat")
	}
	if field.Multiline {
		t.Errorf("rename field is multiline: %+v", field)
	}
	if !f.tt.Focused("Conversation title") {
		t.Errorf("rename field does not have the focus after clicking Rename")
	}
	if got := len(buttonsNamed(f.tt, "Rename")); got != 1 {
		t.Errorf("Rename buttons while editing = %d, want 1 (the other conversation)", got)
	}

	replaceFieldText(f.tt, "Renamed chat")
	if field, _ := renameField(f.tt); field.Value != "Renamed chat" {
		t.Fatalf("rename field value after typing = %q, want Renamed chat", field.Value)
	}
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the renamed conversation and header", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Renamed chat" && f.tt.HasExactText("Renamed chat")
	})
	if f.tt.HasExactText("First chat") {
		t.Errorf("old title still shown after the rename; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Second chat") {
		t.Errorf("the other conversation missing after the rename; texts %q", f.tt.Texts())
	}
	if _, ok := renameField(f.tt); ok {
		t.Errorf("rename field still shown after saving; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Rename")); got != 2 {
		t.Errorf("Rename buttons after saving = %d, want 2", got)
	}

	reqs := trpcRequestsFor(f.stub, "topic.updateTopic")
	if len(reqs) != 1 {
		t.Fatalf("topic.updateTopic requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "POST" {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/topic.updateTopic" {
		t.Errorf("path = %q, want /trpc/lambda/topic.updateTopic", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	input := trpcInput(t, req.Input)
	if input["id"] != "t-1" {
		t.Errorf("input id = %v, want t-1", input["id"])
	}
	value, ok := input["value"].(map[string]any)
	if !ok {
		t.Fatalf("input value = %v, want an object with the title", input["value"])
	}
	if value["title"] != "Renamed chat" {
		t.Errorf("input value.title = %v, want Renamed chat", value["title"])
	}
	if len(value) != 1 {
		t.Errorf("input value = %v, want only the title", value)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests = %d, want 1 (rename does not reload the list)", got)
	}
	if stored := f.stub.Topics("agt-1"); len(stored) != 2 || stored[0].Title == nil || *stored[0].Title != "Renamed chat" {
		t.Errorf("server topics after rename = %+v, want t-1 titled Renamed chat", stored)
	}

	// Renaming the other (unselected) conversation changes its row and keeps
	// the selected conversation's header.
	clickButtonNamed(t, f.tt, "Rename", 1)
	replaceFieldText(f.tt, "Second renamed")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the second conversation renamed", func() bool {
		_, open := renameField(f.tt)
		return !open && f.tt.HasExactText("Second renamed") && f.tt.HasExactText("Renamed chat") &&
			len(trpcRequestsFor(f.stub, "topic.updateTopic")) == 2
	})
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Renamed chat" {
		t.Errorf("headings after renaming the unselected conversation = %q, want [Renamed chat]", hs)
	}
	reqs = trpcRequestsFor(f.stub, "topic.updateTopic")
	if len(reqs) != 2 {
		t.Fatalf("topic.updateTopic requests = %d, want 2", len(reqs))
	}
	if input := trpcInput(t, reqs[1].Input); input["id"] != "t-2" {
		t.Errorf("second rename input id = %v, want t-2", input["id"])
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRenameTopicEscapeCancels checks that Escape leaves the inline
// editor without saving: the row shows its old title again and no mutation
// is sent.
func TestShellChatRenameTopicEscapeCancels(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})

	startRename(t, f.tt, 0)
	replaceFieldText(f.tt, "Should not save")
	if field, _ := renameField(f.tt); field.Value != "Should not save" {
		t.Fatalf("rename field value after typing = %q, want Should not save", field.Value)
	}
	f.tt.Key(0, ui.KeyEscape)
	if _, ok := renameField(f.tt); ok {
		t.Errorf("rename field still shown after Escape; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("First chat") || !f.tt.HasExactText("Second chat") {
		t.Errorf("conversations missing after Escape; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Should not save") {
		t.Errorf("the cancelled text is shown; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Rename")); got != 2 {
		t.Errorf("Rename buttons after Escape = %d, want 2", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopic")); got != 0 {
		t.Errorf("topic.updateTopic requests after Escape = %d, want 0", got)
	}
}

// TestShellChatRenameTopicEmptyTitleIgnored checks that an empty or
// whitespace-only title is ignored: Enter ends the editor, the old title
// stays and no mutation is sent.
func TestShellChatRenameTopicEmptyTitleIgnored(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })

	startRename(t, f.tt, 0)
	replaceFieldText(f.tt, "   ")
	f.tt.Key(0, ui.KeyEnter)
	if _, ok := renameField(f.tt); ok {
		t.Errorf("rename field still shown after an empty title; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("First chat") {
		t.Errorf("old title missing after an empty title; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Could not rename conversation") {
		t.Errorf("an empty title shows an error line; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopic")); got != 0 {
		t.Errorf("topic.updateTopic requests for an empty title = %d, want 0", got)
	}
}

// TestShellChatRenameTopicDisabledInFlight checks that while the rename
// save is in flight the field is disabled and no second request is sent;
// once the server answers the row shows the new title.
func TestShellChatRenameTopicDisabledInFlight(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.HoldUpdateTopic()
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })

	startRename(t, f.tt, 0)
	replaceFieldText(f.tt, "Renamed chat")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the rename request in flight", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.updateTopic")) == 1
	})
	field, ok := renameField(f.tt)
	if !ok {
		t.Fatalf("rename field gone while the save is in flight; texts %q", f.tt.Texts())
	}
	if !field.Disabled {
		t.Errorf("rename field while saving = %+v, want disabled", field)
	}
	// Pressing Enter again while in flight sends no second request.
	f.tt.Key(0, ui.KeyEnter)
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopic")); got != 1 {
		t.Errorf("topic.updateTopic requests while in flight = %d, want 1 (no double submit)", got)
	}

	f.stub.ReleaseUpdateTopic()
	eventually(t, f.tt, "the renamed conversation", func() bool {
		_, open := renameField(f.tt)
		return !open && f.tt.HasExactText("Renamed chat")
	})
	if _, ok := renameField(f.tt); ok {
		t.Errorf("rename field still shown after the save; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopic")); got != 1 {
		t.Errorf("topic.updateTopic requests after the save = %d, want 1", got)
	}
}

// TestShellChatRenameTopicFailureKeepsTitle checks that a failed rename
// shows an error line in the Conversations column, keeps the old title in the
// row and the header, and closes the editor.
func TestShellChatRenameTopicFailureKeepsTitle(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
		s.FailUpdateTopic(500, "the topic store is down")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the selected conversation", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "First chat" && f.tt.HasText("Saved answer")
	})

	startRename(t, f.tt, 0)
	replaceFieldText(f.tt, "Renamed chat")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the rename error line", func() bool {
		return f.tt.HasText("Could not rename conversation")
	})
	for _, want := range []string{"Could not rename conversation", "HTTP 500", "the topic store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if _, ok := renameField(f.tt); ok {
		t.Errorf("rename field still shown after the failure; texts %q", f.tt.Texts())
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings after the failed rename = %q, want [First chat] kept", hs)
	}
	if !f.tt.HasExactText("First chat") {
		t.Errorf("old title missing after the failed rename; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Renamed chat") || f.tt.HasText("Renamed chat") {
		t.Errorf("the failed title is shown; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Rename")); got != 1 {
		t.Errorf("Rename buttons after the failed rename = %d, want 1", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopic")); got != 1 {
		t.Errorf("topic.updateTopic requests = %d, want 1", got)
	}
}

// TestShellChatDeleteTopicConfirmRemovesSelected checks delete through the
// shell: Delete switches the row to Confirm and Cancel; Confirm sends
// topic.removeTopic {id} as a superjson POST with the Bearer token, removes
// the row, and when the deleted conversation was the selected one the chat
// returns to a new chat — header back to the agent, the composer shown, the
// read-only history gone.
func TestShellChatDeleteTopicConfirmRemovesSelected(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the selected conversation's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "First chat" && f.tt.HasText("Saved answer")
	})

	clickButtonNamed(t, f.tt, "Delete", 0)
	confirm, ok := f.tt.AccessByRole(ui.RoleButton, "Confirm")
	if !ok {
		t.Fatalf("Confirm button missing in the delete confirmation; texts %q", f.tt.Texts())
	}
	if confirm.Disabled {
		t.Errorf("Confirm button in the delete confirmation is disabled: %+v", confirm)
	}
	if cancel, ok := f.tt.AccessByRole(ui.RoleButton, "Cancel"); !ok || cancel.Disabled {
		t.Errorf("Cancel button in the delete confirmation = %+v (present %v), want present and enabled", cancel, ok)
	}
	if !f.tt.HasExactText("First chat") || !f.tt.HasExactText("Second chat") {
		t.Errorf("conversation titles missing in the confirmation state; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 0 {
		t.Errorf("topic.removeTopic requests before Confirm = %d, want 0", got)
	}

	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	eventually(t, f.tt, "the deleted conversation and the new chat", func() bool {
		hs := headings(f.tt)
		_, field := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return len(hs) == 1 && hs[0] == "Researcher" && !f.tt.HasExactText("First chat") && field
	})
	if !f.tt.HasExactText("Second chat") {
		t.Errorf("the other conversation missing after the delete; texts %q", f.tt.Texts())
	}
	for _, unwanted := range []string{
		"First chat",
		"Saved answer",
		"Read-only history — start a new chat to write",
		"Confirm",
		"Cancel",
	} {
		if f.tt.HasText(unwanted) {
			t.Errorf("%q still shown after deleting the selected conversation; texts %q", unwanted, f.tt.Texts())
		}
	}
	if msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || msg.Value != "" {
		t.Errorf("new chat composer after the delete = %+v (present %v), want present and empty", msg, ok)
	}
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Send after the delete = %+v (present %v), want present and disabled", send, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New chat"); ok {
		t.Errorf("New chat button shown in the new chat state; texts %q", f.tt.Texts())
	}
	if ms := f.sh.chatMessages.Peek(); len(ms) != 0 {
		t.Errorf("messages after deleting the selected conversation = %d, want 0", len(ms))
	}
	if st := f.sh.hist.State(); st.SelectedTopicId != "" || len(st.Topics) != 1 || st.Topics[0].Id != "t-2" {
		t.Errorf("history state after deleting the selected conversation = %+v, want t-2 only and no selection", st)
	}

	reqs := trpcRequestsFor(f.stub, "topic.removeTopic")
	if len(reqs) != 1 {
		t.Fatalf("topic.removeTopic requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "POST" {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/topic.removeTopic" {
		t.Errorf("path = %q, want /trpc/lambda/topic.removeTopic", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	input := trpcInput(t, req.Input)
	if input["id"] != "t-1" {
		t.Errorf("input id = %v, want t-1", input["id"])
	}
	if len(input) != 1 {
		t.Errorf("input = %v, want only id", input)
	}
	if stored := f.stub.Topics("agt-1"); len(stored) != 1 || stored[0].Id != "t-2" {
		t.Errorf("server topics after delete = %+v, want only t-2", stored)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatDeleteTopicCancelRestoresRow checks that Cancel in the delete
// confirmation restores the row with its Rename and Delete actions and sends
// nothing.
func TestShellChatDeleteTopicCancelRestoresRow(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})

	clickButtonNamed(t, f.tt, "Delete", 0)
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Confirm"); !ok {
		t.Fatalf("Confirm button missing in the delete confirmation; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Cancel"); !ok {
		t.Fatalf("Cancel button missing in the delete confirmation; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Confirm"); ok {
		t.Errorf("Confirm still shown after Cancel; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Cancel"); ok {
		t.Errorf("Cancel still shown after Cancel; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Rename")); got != 2 {
		t.Errorf("Rename buttons after Cancel = %d, want 2", got)
	}
	if got := len(buttonsNamed(f.tt, "Delete")); got != 2 {
		t.Errorf("Delete buttons after Cancel = %d, want 2", got)
	}
	if !f.tt.HasExactText("First chat") || !f.tt.HasExactText("Second chat") {
		t.Errorf("conversations missing after Cancel; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 0 {
		t.Errorf("topic.removeTopic requests after Cancel = %d, want 0", got)
	}
}

// TestShellChatDeleteTopicLastRowShowsEmpty checks that deleting the only
// conversation leaves the column showing "No conversations yet" and the
// chat's new-chat composer.
func TestShellChatDeleteTopicLastRowShowsEmpty(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("Only chat")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Only chat") })

	clickButtonNamed(t, f.tt, "Delete", 0)
	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	eventually(t, f.tt, "the empty conversations state", func() bool {
		return f.tt.HasExactText("No conversations yet") && !f.tt.HasExactText("Only chat")
	})
	if f.tt.HasText("Loading conversations…") {
		t.Errorf("Loading conversations… shown after the delete; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Delete")); got != 0 {
		t.Errorf("Delete buttons after deleting the last conversation = %d, want 0", got)
	}
	if got := len(buttonsNamed(f.tt, "Rename")); got != 0 {
		t.Errorf("Rename buttons after deleting the last conversation = %d, want 0", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok {
		t.Errorf("new chat composer missing after deleting the last conversation; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 1 {
		t.Errorf("topic.removeTopic requests = %d, want 1", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatDeleteTopicDisabledInFlight checks that while the delete is
// in flight the row's buttons are disabled and a second click sends no
// second request; once the server answers the row is gone.
func TestShellChatDeleteTopicDisabledInFlight(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.HoldRemoveTopic()
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	clickButtonNamed(t, f.tt, "Delete", 0)
	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	eventually(t, f.tt, "the delete request in flight", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.removeTopic")) == 1
	})
	for _, name := range []string{"Confirm", "Cancel", "Rename", "Delete"} {
		for _, b := range buttonsNamed(f.tt, name) {
			if !b.Disabled {
				t.Errorf("%s button while the delete is in flight = %+v, want disabled", name, b)
			}
		}
	}
	if confirms := buttonsNamed(f.tt, "Confirm"); len(confirms) != 1 {
		t.Fatalf("Confirm buttons while in flight = %d, want 1", len(confirms))
	}
	clickButtonNamed(t, f.tt, "Confirm", 0)
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 1 {
		t.Errorf("topic.removeTopic requests while in flight = %d, want 1 (no double submit)", got)
	}

	f.stub.ReleaseRemoveTopic()
	eventually(t, f.tt, "the deleted conversation", func() bool {
		return !f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 1 {
		t.Errorf("topic.removeTopic requests after the delete = %d, want 1", got)
	}
}

// TestShellChatDeleteTopicFailureKeepsRow checks that a failed delete shows
// an error line in the Conversations column and keeps the row (and its
// selection); retrying after the server recovers deletes the row.
func TestShellChatDeleteTopicFailureKeepsRow(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
		s.FailRemoveTopic(500, "the topic store is down")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the selected conversation", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "First chat" && f.tt.HasText("Saved answer")
	})

	clickButtonNamed(t, f.tt, "Delete", 0)
	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	eventually(t, f.tt, "the delete error line", func() bool {
		return f.tt.HasText("Could not delete conversation")
	})
	for _, want := range []string{"Could not delete conversation", "HTTP 500", "the topic store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Confirm"); ok {
		t.Errorf("Confirm still shown after the failed delete; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("First chat") || !f.tt.HasExactText("Second chat") {
		t.Errorf("conversations missing after the failed delete; texts %q", f.tt.Texts())
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings after the failed delete = %q, want [First chat] kept", hs)
	}
	if !f.tt.HasText("Saved answer") {
		t.Errorf("the selected conversation's messages lost after the failed delete; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Rename")); got != 2 {
		t.Errorf("Rename buttons after the failed delete = %d, want 2", got)
	}
	if got := len(buttonsNamed(f.tt, "Delete")); got != 2 {
		t.Errorf("Delete buttons after the failed delete = %d, want 2", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 1 {
		t.Errorf("topic.removeTopic requests after the failure = %d, want 1", got)
	}

	// Once the server recovers the same row deletes.
	f.stub.FailRemoveTopic(0, "")
	clickButtonNamed(t, f.tt, "Delete", 0)
	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm after recovery: %v", err)
	}
	eventually(t, f.tt, "the deleted conversation after retry", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Researcher" && !f.tt.HasExactText("First chat")
	})
	reqs := trpcRequestsFor(f.stub, "topic.removeTopic")
	if len(reqs) != 2 {
		t.Fatalf("topic.removeTopic requests after the retry = %d, want 2", len(reqs))
	}
	var ids []string
	for _, req := range reqs {
		id, _ := trpcInput(t, req.Input)["id"].(string)
		ids = append(ids, id)
	}
	if !slices.Equal(ids, []string{"t-1", "t-1"}) {
		t.Errorf("topic.removeTopic ids = %v, want both t-1", ids)
	}
}
