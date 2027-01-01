package shell

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// createMessageIds returns the generated ids of the recorded
// message.createMessage inputs, in order.
func createMessageIds(t *testing.T, stub *sessiontest.Server) []string {
	t.Helper()
	var out []string
	for _, input := range createMessageInputs(t, stub) {
		id, _ := input["id"].(string)
		out = append(out, id)
	}
	return out
}

// removeMessageInputs returns the decoded inputs of the recorded
// message.removeMessage requests, in order.
func removeMessageInputs(t *testing.T, stub *sessiontest.Server) []map[string]any {
	t.Helper()
	reqs := trpcRequestsFor(stub, "message.removeMessage")
	out := make([]map[string]any, 0, len(reqs))
	for _, req := range reqs {
		out = append(out, trpcInput(t, req.Input))
	}
	return out
}

// removeMessageIds returns the ids of the recorded message.removeMessage
// requests, in order.
func removeMessageIds(t *testing.T, stub *sessiontest.Server) []string {
	t.Helper()
	var out []string
	for _, input := range removeMessageInputs(t, stub) {
		id, _ := input["id"].(string)
		out = append(out, id)
	}
	return out
}

// requireRemoveRequest checks one recorded message.removeMessage request: the
// lambda tRPC mutation POST path, the Bearer access token named token, the
// superjson body and the input carrying only the removed message's id.
func requireRemoveRequest(t *testing.T, req sessiontest.TRPCRequest, wantId, token string) {
	t.Helper()
	if req.Method != "POST" {
		t.Errorf("message.removeMessage method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/message.removeMessage" {
		t.Errorf("message.removeMessage path = %q, want /trpc/lambda/message.removeMessage", req.Path)
	}
	if req.Authorization != "Bearer "+token {
		t.Errorf("message.removeMessage Authorization = %q, want Bearer %s", req.Authorization, token)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(req.Body, &envelope); err != nil {
		t.Fatalf("message.removeMessage body is not JSON: %v (body %s)", err, req.Body)
	}
	if raw, ok := envelope["json"]; !ok || len(raw) == 0 || string(raw) == "null" {
		t.Fatalf("message.removeMessage body has no superjson json payload: %s", req.Body)
	}
	for key := range envelope {
		if key != "json" && key != "meta" {
			t.Errorf("message.removeMessage superjson envelope has unexpected field %q: %s", key, req.Body)
		}
	}
	input := trpcInput(t, req.Input)
	if input["id"] != wantId {
		t.Errorf("message.removeMessage input id = %v, want %q", input["id"], wantId)
	}
	if len(input) != 1 {
		t.Errorf("message.removeMessage input = %v, want only id", input)
	}
}

// waitForServerIds pumps frames until the chat's in-memory messages number
// count and every one carries the server id its save stored it under.
func waitForServerIds(t *testing.T, f *sessionFixture, count int) {
	t.Helper()
	eventually(t, f.tt, "the messages' server ids", func() bool {
		ms := f.sh.chatMessages.Peek()
		if len(ms) != count {
			return false
		}
		for _, m := range ms {
			if m.serverId == "" {
				return false
			}
		}
		return true
	})
}

// TestShellChatSavesMessagesWithGeneratedIds checks that a new chat's user
// and assistant messages are saved with message.createMessage carrying
// distinct client-generated ids ("app-..." ids), and that each in-memory
// message keeps the id it was saved under so a later removal knows it.
func TestShellChatSavesMessagesWithGeneratedIds(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply.")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("First reply.") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	waitForServerIds(t, f, 2)

	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 2 {
		t.Fatalf("message.createMessage requests = %d, want 2", len(inputs))
	}
	requireInput(t, "message.createMessage (user)", inputs[0], map[string]any{
		"role":     "user",
		"content":  "First question",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "message.createMessage (assistant)", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "First reply.",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	userId, _ := inputs[0]["id"].(string)
	replyId, _ := inputs[1]["id"].(string)
	if userId == "" || replyId == "" {
		t.Fatalf("createMessage ids = %q and %q, want generated ids", userId, replyId)
	}
	if userId == replyId {
		t.Errorf("the user and assistant createMessage ids are both %q, want distinct ids", userId)
	}
	ms := f.sh.chatMessages.Peek()
	if ms[0].serverId != userId || ms[1].serverId != replyId {
		t.Errorf("in-memory server ids = %q and %q, want the generated %q and %q",
			ms[0].serverId, ms[1].serverId, userId, replyId)
	}
	if f.sh.chatSaveErr.Peek() != "" {
		t.Errorf("save error after a successful save = %q, want none", f.sh.chatSaveErr.Peek())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatDeleteRemovesSavedMessagesOnServer checks that deleting a
// saved message removes it from the list at once and calls
// message.removeMessage {id} once for its saved copy, with the id the
// message was saved under; deleting the last message removes it on the
// server too.
func TestShellChatDeleteRemovesSavedMessagesOnServer(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply.")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("First reply.") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	waitForServerIds(t, f, 2)
	ids := createMessageIds(t, f.stub)
	userId, replyId := ids[0], ids[1]

	// Delete the assistant reply (the second message).
	clickMessageButtonNamed(t, f.tt, "Delete", 1)
	wantAfterReply := []messageSnapshot{{chat.RoleUser, "First question"}}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, wantAfterReply) {
		t.Errorf("messages after deleting the reply = %+v, want %+v", got, wantAfterReply)
	}
	if inMessagesList(f.tt, "First reply.") {
		t.Errorf("the deleted reply is still shown; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "the reply's removal on the server", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 1 &&
			len(f.stub.Messages("t-new-1")) == 1
	})
	requireRemoveRequest(t, trpcRequestsFor(f.stub, "message.removeMessage")[0], replyId, sessiontest.AccessToken)
	if stored := f.stub.Messages("t-new-1"); len(stored) != 1 || stored[0].Id != userId {
		t.Errorf("stored messages after removing the reply = %+v, want only the user message %q", stored, userId)
	}

	// Delete the user message: one more removeMessage for its id.
	clickMessageButtonNamed(t, f.tt, "Delete", 0)
	if got := len(f.sh.chatMessages.Peek()); got != 0 {
		t.Errorf("messages after deleting the user message = %d, want 0", got)
	}
	eventually(t, f.tt, "the user message's removal on the server", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 2 &&
			len(f.stub.Messages("t-new-1")) == 0
	})
	requireRemoveRequest(t, trpcRequestsFor(f.stub, "message.removeMessage")[1], userId, sessiontest.AccessToken)
	if stored := f.stub.Messages("t-new-1"); len(stored) != 0 {
		t.Errorf("stored messages after deleting every message = %+v, want none", stored)
	}
	if f.sh.chatSaveErr.Peek() != "" {
		t.Errorf("save error after successful removals = %q, want none", f.sh.chatSaveErr.Peek())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatDeleteUnsavedMessagesSendsNoRemoveMessage checks that deleting
// a message that was never saved — after a failed message save or after a
// failed topic creation — removes it from the list without sending any
// message.removeMessage request.
func TestShellChatDeleteUnsavedMessagesSendsNoRemoveMessage(t *testing.T) {
	t.Run("after a failed message save", func(t *testing.T) {
		f := newSessionFixture(t, func(s *sessiontest.Server) {
			s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
			s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
			s.SetChatChunks("Not saved reply")
			s.FailCreateMessage(500, "the message store is down")
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "Hello")
		eventually(t, f.tt, "the reply and the save error", func() bool {
			return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
				f.tt.HasText("Not saved reply") && f.tt.HasText("Could not save the conversation") &&
				len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
		})
		for i, m := range f.sh.chatMessages.Peek() {
			if m.serverId != "" {
				t.Errorf("message %d has server id %q after a failed save, want none", i, m.serverId)
			}
		}
		clickMessageButtonNamed(t, f.tt, "Delete", 1)
		clickMessageButtonNamed(t, f.tt, "Delete", 0)
		if got := len(f.sh.chatMessages.Peek()); got != 0 {
			t.Fatalf("messages after deleting the unsaved messages = %d, want 0", got)
		}
		for i := 0; i < 20; i++ {
			f.tt.Frame()
			time.Sleep(2 * time.Millisecond)
		}
		if got := len(trpcRequestsFor(f.stub, "message.removeMessage")); got != 0 {
			t.Errorf("message.removeMessage requests for unsaved messages = %d, want 0", got)
		}
	})

	t.Run("after a failed topic creation", func(t *testing.T) {
		f := newSessionFixture(t, func(s *sessiontest.Server) {
			s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
			s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
			s.SetChatChunks("Unsaved reply")
			s.FailCreateTopic(500, "the topic store is down")
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "Hello")
		eventually(t, f.tt, "the reply and the save error", func() bool {
			return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
				f.tt.HasText("Unsaved reply") && f.tt.HasText("Could not save the conversation")
		})
		for i, m := range f.sh.chatMessages.Peek() {
			if m.serverId != "" {
				t.Errorf("message %d has server id %q after a failed topic creation, want none", i, m.serverId)
			}
		}
		clickMessageButtonNamed(t, f.tt, "Delete", 1)
		clickMessageButtonNamed(t, f.tt, "Delete", 0)
		if got := len(f.sh.chatMessages.Peek()); got != 0 {
			t.Fatalf("messages after deleting the unsaved messages = %d, want 0", got)
		}
		for i := 0; i < 20; i++ {
			f.tt.Frame()
			time.Sleep(2 * time.Millisecond)
		}
		if got := len(trpcRequestsFor(f.stub, "message.removeMessage")); got != 0 {
			t.Errorf("message.removeMessage requests after a failed topic creation = %d, want 0", got)
		}
	})
}

// TestShellChatEditRemovesSavedMessagesOnServer checks that editing a user
// message removes it and every later message locally and calls
// message.removeMessage once for each removed message that has a server id,
// that the following send saves new messages under new ids, and that editing
// the first message removes every remaining saved message on the server.
func TestShellChatEditRemovesSavedMessagesOnServer(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("First reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	waitForServerIds(t, f, 2)
	f.stub.SetChatChunks("Second reply")
	sendChatMessage(t, f, "Second question")
	eventually(t, f.tt, "the second reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 4 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Second reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 4
	})
	waitForServerIds(t, f, 4)
	ids := createMessageIds(t, f.stub)
	if len(ids) != 4 {
		t.Fatalf("createMessage ids = %v, want 4", ids)
	}

	// Edit the second user message: it and the reply after it leave the
	// list at once, and each saved copy leaves the server.
	clickButtonNamed(t, f.tt, "Edit", 1)
	wantAfterEdit := []messageSnapshot{
		{chat.RoleUser, "First question"},
		{chat.RoleAssistant, "First reply"},
	}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, wantAfterEdit) {
		t.Errorf("messages after Edit = %+v, want %+v", got, wantAfterEdit)
	}
	if f.tt.HasText("Second reply") || inMessagesList(f.tt, "Second question") {
		t.Errorf("the removed messages are still shown; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "the removed messages' removals on the server", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 2 &&
			len(f.stub.Messages("t-new-1")) == 2
	})
	reqs := trpcRequestsFor(f.stub, "message.removeMessage")
	requireRemoveRequest(t, reqs[0], ids[2], sessiontest.AccessToken)
	requireRemoveRequest(t, reqs[1], ids[3], sessiontest.AccessToken)
	stored := f.stub.Messages("t-new-1")
	if len(stored) != 2 || stored[0].Id != ids[0] || stored[1].Id != ids[1] {
		t.Errorf("stored messages after Edit = %+v, want only the first two saved messages", stored)
	}

	// The following send creates new messages with new ids.
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Type("Second question, revised")
	f.stub.SetChatChunks("Third reply")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send after Edit: %v", err)
	}
	eventually(t, f.tt, "the revised reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 4 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Third reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 6
	})
	waitForServerIds(t, f, 4)
	allIds := createMessageIds(t, f.stub)
	if len(allIds) != 6 {
		t.Fatalf("createMessage requests after the send = %d, want 6", len(allIds))
	}
	newUserId, newReplyId := allIds[4], allIds[5]
	if newUserId == "" || newReplyId == "" || newUserId == newReplyId {
		t.Fatalf("new createMessage ids = %q and %q, want two distinct generated ids", newUserId, newReplyId)
	}
	for _, old := range ids {
		if newUserId == old || newReplyId == old {
			t.Errorf("the send after Edit reused the removed id %q", old)
		}
	}
	ms := f.sh.chatMessages.Peek()
	if ms[2].serverId != newUserId || ms[3].serverId != newReplyId {
		t.Errorf("new in-memory server ids = %q and %q, want %q and %q",
			ms[2].serverId, ms[3].serverId, newUserId, newReplyId)
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessage")); got != 2 {
		t.Errorf("message.removeMessage requests after the following send = %d, want 2 (unchanged)", got)
	}

	// Editing the first user message removes every remaining message and
	// its saved copy on the server.
	clickButtonNamed(t, f.tt, "Edit", 0)
	if got := len(f.sh.chatMessages.Peek()); got != 0 {
		t.Errorf("messages after editing the first message = %d, want 0", got)
	}
	eventually(t, f.tt, "every removed message's removal on the server", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 6 &&
			len(f.stub.Messages("t-new-1")) == 0
	})
	gotIds := removeMessageIds(t, f.stub)
	wantLast := []string{ids[0], ids[1], newUserId, newReplyId}
	if !slices.Equal(gotIds[2:], wantLast) {
		t.Errorf("removal ids for the first edit = %v, want %v", gotIds[2:], wantLast)
	}
	if stored := f.stub.Messages("t-new-1"); len(stored) != 0 {
		t.Errorf("stored messages after editing the first message = %+v, want none", stored)
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || field.Value != "First question" {
		t.Errorf("composer after editing the first message = %q (present %v), want %q", field.Value, ok, "First question")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRemoveMessage401RefreshesAndRetries checks that a 401 on
// message.removeMessage refreshes the access token once through the auth
// service and retries the removal with the refreshed token: two requests
// carrying the same {id}, then the message is gone on the server.
func TestShellChatRemoveMessage401RefreshesAndRetries(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply.")
		s.RequireRemoveMessageToken(sessiontest.NewAccessToken)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("First reply.") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	waitForServerIds(t, f, 2)
	ids := createMessageIds(t, f.stub)

	clickMessageButtonNamed(t, f.tt, "Delete", 1)
	eventually(t, f.tt, "the retried removal", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 2 &&
			len(f.stub.Messages("t-new-1")) == 1
	})
	reqs := trpcRequestsFor(f.stub, "message.removeMessage")
	requireRemoveRequest(t, reqs[0], ids[1], sessiontest.AccessToken)
	requireRemoveRequest(t, reqs[1], ids[1], sessiontest.NewAccessToken)
	forms := f.stub.TokenForms()
	if len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token forms = %v, want one refresh_token grant", forms)
	}
	if f.sh.chatSaveErr.Peek() != "" {
		t.Errorf("save error after the refreshed removal = %q, want none", f.sh.chatSaveErr.Peek())
	}
	wantAfterDelete := []messageSnapshot{{chat.RoleUser, "First question"}}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, wantAfterDelete) {
		t.Errorf("messages after Delete = %+v, want %+v", got, wantAfterDelete)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatFailedRemoveShowsSaveErrorAndKeepsRemoval checks that a failed
// message.removeMessage shows the save error line without restoring the
// removed messages and without stopping later removals: an Edit removing two
// saved messages attempts both removals, shows the error line, and keeps the
// messages removed locally; a later Delete still removes its message locally
// and attempts its own removal.
func TestShellChatFailedRemoveShowsSaveErrorAndKeepsRemoval(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
		s.FailRemoveMessage(500, "the message store is down")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("First reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	waitForServerIds(t, f, 2)
	f.stub.SetChatChunks("Second reply")
	sendChatMessage(t, f, "Second question")
	eventually(t, f.tt, "the second reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 4 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Second reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 4
	})
	waitForServerIds(t, f, 4)
	ids := createMessageIds(t, f.stub)

	clickButtonNamed(t, f.tt, "Edit", 1)
	wantAfterEdit := []messageSnapshot{
		{chat.RoleUser, "First question"},
		{chat.RoleAssistant, "First reply"},
	}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, wantAfterEdit) {
		t.Errorf("messages after the failed Edit removals = %+v, want %+v (not restored)", got, wantAfterEdit)
	}
	eventually(t, f.tt, "the save error line and both removal attempts", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 2 &&
			len(f.stub.Messages("t-new-1")) == 4 &&
			f.sh.chatSaveErr.Peek() != "" && f.tt.HasText("Could not save the conversation")
	})
	for _, wantText := range []string{"Could not save the conversation", "HTTP 500", "the message store is down"} {
		if !f.tt.HasText(wantText) {
			t.Errorf("error line does not show %q; texts %q", wantText, f.tt.Texts())
		}
	}
	if got := strings.Join(removeMessageIds(t, f.stub), ","); got != ids[2]+","+ids[3] {
		t.Errorf("removal ids = %s, want %s,%s (the first failure did not stop the second removal)", got, ids[2], ids[3])
	}
	if inMessagesList(f.tt, "Second question") || f.tt.HasText("Second reply") {
		t.Errorf("a message whose removal failed came back; texts %q", f.tt.Texts())
	}
	if got := len(f.sh.chatMessages.Peek()); got != 2 {
		t.Errorf("messages after the failed removals = %d, want 2 (not restored)", got)
	}
	if stored := f.stub.Messages("t-new-1"); len(stored) != 4 {
		t.Errorf("stored messages after the failed removals = %+v, want all 4 kept", stored)
	}

	// A later Delete still removes its message locally and attempts its own
	// removal on the server.
	clickMessageButtonNamed(t, f.tt, "Delete", 1)
	wantAfterDelete := []messageSnapshot{{chat.RoleUser, "First question"}}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, wantAfterDelete) {
		t.Errorf("messages after deleting the reply = %+v, want %+v", got, wantAfterDelete)
	}
	eventually(t, f.tt, "the third removal attempt", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 3
	})
	if inMessagesList(f.tt, "First reply") {
		t.Errorf("the deleted reply is still shown; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRegenerateLeavesOldServerMessages checks that Regenerate saves
// its new reply under a fresh id and leaves the old reply's server message in
// place: no message.removeMessage is sent.
func TestShellChatRegenerateLeavesOldServerMessages(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("First reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	waitForServerIds(t, f, 2)
	ids := createMessageIds(t, f.stub)

	f.stub.SetChatChunks("Regenerated reply")
	if err := f.tt.Click("Regenerate"); err != nil {
		t.Fatalf("click Regenerate: %v", err)
	}
	eventually(t, f.tt, "the regenerated reply saved", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.sh.chatMessages.Peek()[1].text.Peek() == "Regenerated reply" &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 3
	})
	waitForServerIds(t, f, 2)
	newIds := createMessageIds(t, f.stub)
	if len(newIds) != 3 {
		t.Fatalf("createMessage ids = %v, want 3", newIds)
	}
	if newIds[2] == "" || newIds[2] == ids[1] {
		t.Errorf("regenerated reply id = %q, want a new id distinct from the first reply's %q", newIds[2], ids[1])
	}
	if got := f.sh.chatMessages.Peek()[1].serverId; got != newIds[2] {
		t.Errorf("regenerated reply server id = %q, want %q", got, newIds[2])
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessage")); got != 0 {
		t.Errorf("message.removeMessage requests from Regenerate = %d, want 0 (old server message left)", got)
	}
	stored := f.stub.Messages("t-new-1")
	if len(stored) != 3 || stored[1].Id != ids[1] || stored[2].Id != newIds[2] {
		t.Errorf("stored messages after Regenerate = %+v, want the old reply kept beside the new one", stored)
	}
}

// TestShellChatRetryLeavesOldServerMessages checks that Retry after a failed
// send saves the new reply under a fresh id and sends no message.removeMessage
// for the failed attempt's user message (which stays saved on the server).
func TestShellChatRetryLeavesOldServerMessages(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the error line with Retry and the saved user message", func() bool {
		retry, ok := f.tt.AccessByRole(ui.RoleButton, "Retry")
		return !f.sh.chatStreaming.Peek() && ok && !retry.Disabled &&
			f.tt.HasText("Could not send the message") &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 1
	})
	waitForServerIds(t, f, 1)

	f.stub.FailChat(0, "")
	f.stub.SetChatChunks("Recovered reply")
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the retried reply saved", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Recovered reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	waitForServerIds(t, f, 2)
	ids := createMessageIds(t, f.stub)
	if len(ids) != 2 || ids[0] == "" || ids[1] == "" || ids[0] == ids[1] {
		t.Fatalf("createMessage ids = %v, want two distinct generated ids", ids)
	}
	if got := f.sh.chatMessages.Peek()[1].serverId; got != ids[1] {
		t.Errorf("retried reply server id = %q, want %q", got, ids[1])
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessage")); got != 0 {
		t.Errorf("message.removeMessage requests from Retry = %d, want 0", got)
	}
	if stored := f.stub.Messages("t-new-1"); len(stored) != 2 || stored[0].Id != ids[0] || stored[1].Id != ids[1] {
		t.Errorf("stored messages after Retry = %+v, want the user message and the recovered reply", stored)
	}
}

// TestShellChatRetryAfterFailedTopicSavesUserMessageUnderItsId checks that
// when a first send created no topic and its stream failed, Retry creates the
// topic and saves the existing user message under the id it was created with,
// then saves the reply under its own id.
func TestShellChatRetryAfterFailedTopicSavesUserMessageUnderItsId(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.FailCreateTopic(500, "the topic store is down")
		s.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the failed stream with Retry", func() bool {
		retry, ok := f.tt.AccessByRole(ui.RoleButton, "Retry")
		return !f.sh.chatStreaming.Peek() && ok && !retry.Disabled &&
			f.tt.HasText("Could not send the message") && f.tt.HasText("Could not save the conversation") &&
			len(f.sh.chatMessages.Peek()) == 1
	})
	userId := f.sh.chatMessages.Peek()[0].clientId
	if userId == "" {
		t.Fatalf("the user message has no client id")
	}

	f.stub.FailCreateTopic(0, "")
	f.stub.FailChat(0, "")
	f.stub.SetChatChunks("Recovered reply")
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the retried reply saved", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Recovered reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	waitForServerIds(t, f, 2)
	ids := createMessageIds(t, f.stub)
	if len(ids) != 2 || ids[0] != userId || ids[1] == "" || ids[1] == userId {
		t.Fatalf("createMessage ids = %v, want the user message's %q then a new reply id", ids, userId)
	}
	ms := f.sh.chatMessages.Peek()
	if ms[0].serverId != userId || ms[1].serverId != ids[1] {
		t.Errorf("in-memory server ids = %q and %q, want %q and %q", ms[0].serverId, ms[1].serverId, userId, ids[1])
	}
	stored := f.stub.Messages("t-new-1")
	if len(stored) != 2 || stored[0].Id != userId || stored[1].Id != ids[1] {
		t.Errorf("stored messages after Retry = %+v, want ids %q and %q", stored, userId, ids[1])
	}
}

// TestShellChatHistoryMessagesCarryServerIdsAndStayReadOnly checks that the
// messages loaded from a saved conversation keep their server ids, show no
// Edit or Delete and send no message.removeMessage when edit or delete is
// attempted; continuing the conversation saves the new messages under
// generated ids and deleting one removes only its saved copy.
func TestShellChatHistoryMessagesCarryServerIdsAndStayReadOnly(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("Follow-up reply")
	})
	openSavedTopic(t, f)
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 || ms[0].serverId != "m-1" || ms[1].serverId != "m-2" {
		t.Fatalf("history messages = %+v, want server ids m-1 and m-2", messageSnapshots(ms))
	}
	if got := len(messageButtonsNamed(f.tt, "Edit")); got != 0 {
		t.Errorf("Edit buttons in saved history = %d, want 0", got)
	}
	if got := len(messageButtonsNamed(f.tt, "Delete")); got != 0 {
		t.Errorf("Delete buttons in saved history = %d, want 0", got)
	}
	before := len(f.stub.TRPCRequests())
	f.sh.editChatMessage(ms[0])
	f.sh.deleteChatMessage(ms[1])
	f.tt.Frame()
	if got := len(f.sh.chatMessages.Peek()); got != 2 {
		t.Errorf("history messages after edit/delete calls = %d, want 2 (unchanged)", got)
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessage")); got != 0 {
		t.Errorf("message.removeMessage requests from read-only history = %d, want 0", got)
	}
	if got := len(f.stub.TRPCRequests()); got != before {
		t.Errorf("tRPC requests after edit/delete calls on history = %d, want %d", got, before)
	}

	// Continuing the conversation saves the new user and assistant messages
	// with generated ids; deleting the new reply removes only its saved copy.
	sendChatMessage(t, f, "Follow-up")
	eventually(t, f.tt, "the follow-up reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 4 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Follow-up reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	waitForServerIds(t, f, 4)
	ids := createMessageIds(t, f.stub)
	if len(ids) != 2 || ids[0] == "" || ids[1] == "" || ids[0] == ids[1] {
		t.Fatalf("follow-up createMessage ids = %v, want two distinct generated ids", ids)
	}
	clickMessageButtonNamed(t, f.tt, "Delete", 1) // the follow-up reply (history has no Delete)
	eventually(t, f.tt, "the new reply's removal on the server", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 1 &&
			len(f.stub.Messages("t-1")) == 3
	})
	requireRemoveRequest(t, trpcRequestsFor(f.stub, "message.removeMessage")[0], ids[1], sessiontest.AccessToken)
	stored := f.stub.Messages("t-1")
	if len(stored) != 3 || stored[0].Id != "m-1" || stored[1].Id != "m-2" || stored[2].Id != ids[0] {
		t.Errorf("stored messages after removing the follow-up reply = %+v, want m-1, m-2 and %q kept", stored, ids[0])
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatDeleteDuringAssistantSaveRemovesTheSavedCopy checks the
// in-flight save window: the reply's message.createMessage is still held on
// the server when the user deletes the reply (the UI enables Delete as soon
// as the stream ends). The message leaves the list at once, and once the
// held save returns the copy it stored is removed through
// message.removeMessage, so no saved copy of the deleted reply is left on the
// server.
func TestShellChatDeleteDuringAssistantSaveRemovesTheSavedCopy(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Race reply.")
		s.HoldChat()
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Race question")
	eventually(t, f.tt, "the user message saved and the reply streaming", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Race reply.") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 1
	})

	// Hold the reply's save before the stream finishes, then let the reply
	// complete: the UI enables Delete while that save is still in flight.
	f.stub.HoldCreateMessage()
	f.stub.ReleaseChat()
	eventually(t, f.tt, "the completed reply with its save held in flight", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Race reply.") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	inputs := createMessageInputs(t, f.stub)
	userId, _ := inputs[0]["id"].(string)
	replyId, _ := inputs[1]["id"].(string)
	if userId == "" || replyId == "" || userId == replyId {
		t.Fatalf("createMessage ids = %q and %q, want distinct generated ids", userId, replyId)
	}
	if stored := f.stub.Messages("t-new-1"); len(stored) != 1 || stored[0].Id != userId {
		t.Fatalf("stored messages while the reply's save is held = %+v, want only the user message %q", stored, userId)
	}
	deletes := messageButtonsNamed(f.tt, "Delete")
	if len(deletes) != 2 || deletes[0].Disabled || deletes[1].Disabled {
		t.Fatalf("Delete buttons with the save held = %+v, want both enabled", deletes)
	}

	// Delete the reply while its save is held: it leaves the list at once and
	// no removeMessage goes out yet (nothing is saved under its id so far).
	clickMessageButtonNamed(t, f.tt, "Delete", 1)
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, []messageSnapshot{{chat.RoleUser, "Race question"}}) {
		t.Fatalf("messages after deleting the reply = %+v, want only the user message", got)
	}
	if inMessagesList(f.tt, "Race reply.") {
		t.Errorf("the deleted reply is still shown; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessage")); got != 0 {
		t.Errorf("message.removeMessage requests while the save is held = %d, want 0 (nothing saved yet)", got)
	}

	// Release the held save: it stores the reply, and the copy is removed
	// again because the message left the chat while the save was in flight.
	f.stub.ReleaseCreateMessage()
	eventually(t, f.tt, "the late saved copy removed", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 1 &&
			len(f.stub.Messages("t-new-1")) == 1
	})
	requireRemoveRequest(t, trpcRequestsFor(f.stub, "message.removeMessage")[0], replyId, sessiontest.AccessToken)
	if stored := f.stub.Messages("t-new-1"); len(stored) != 1 || stored[0].Id != userId {
		t.Errorf("stored messages after the late removal = %+v, want only the user message %q", stored, userId)
	}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, []messageSnapshot{{chat.RoleUser, "Race question"}}) {
		t.Errorf("messages after the late removal = %+v, want the reply still gone", got)
	}
	if f.sh.chatSaveErr.Peek() != "" {
		t.Errorf("save error after the late removal = %q, want none", f.sh.chatSaveErr.Peek())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatEditDuringAssistantSaveLeavesNoOrphanReply checks the same
// in-flight save window for Edit: while the reply's message.createMessage is
// held, editing the user message removes the user message's saved copy and
// tombstones the pending reply save, so when the held save returns its stored
// reply is removed too and no orphan assistant message is left on the server.
func TestShellChatEditDuringAssistantSaveLeavesNoOrphanReply(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Edit race reply.")
		s.HoldChat()
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Edit race question")
	eventually(t, f.tt, "the user message saved and the reply streaming", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Edit race reply.") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 1
	})
	f.stub.HoldCreateMessage()
	f.stub.ReleaseChat()
	eventually(t, f.tt, "the completed reply with its save held in flight", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Edit race reply.") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	inputs := createMessageInputs(t, f.stub)
	userId, _ := inputs[0]["id"].(string)
	replyId, _ := inputs[1]["id"].(string)
	if userId == "" || replyId == "" || userId == replyId {
		t.Fatalf("createMessage ids = %q and %q, want distinct generated ids", userId, replyId)
	}
	eventually(t, f.tt, "the user message's server id", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(ms) == 2 && ms[0].serverId == userId && ms[1].serverId == ""
	})

	// Edit the just-sent user message while the reply's save is held.
	clickButtonNamed(t, f.tt, "Edit", 0)
	if got := len(f.sh.chatMessages.Peek()); got != 0 {
		t.Fatalf("messages after Edit = %d, want 0", got)
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || field.Value != "Edit race question" {
		t.Errorf("composer after Edit = %q (present %v), want %q", field.Value, ok, "Edit race question")
	}
	eventually(t, f.tt, "the user message's removal on the server", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 1
	})
	requireRemoveRequest(t, trpcRequestsFor(f.stub, "message.removeMessage")[0], userId, sessiontest.AccessToken)
	if got := len(trpcRequestsFor(f.stub, "message.removeMessage")); got != 1 {
		t.Fatalf("message.removeMessage requests before the reply's save returns = %d, want 1 (the saved user message)", got)
	}

	// Release the held save: the reply is stored, then removed again because
	// the message is no longer in the chat — no orphan assistant row stays.
	f.stub.ReleaseCreateMessage()
	eventually(t, f.tt, "the orphan reply removed", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 2 &&
			len(f.stub.Messages("t-new-1")) == 0
	})
	reqs := trpcRequestsFor(f.stub, "message.removeMessage")
	requireRemoveRequest(t, reqs[1], replyId, sessiontest.AccessToken)
	if stored := f.stub.Messages("t-new-1"); len(stored) != 0 {
		t.Errorf("stored messages after Edit while the reply's save was held = %+v, want none (no orphan reply)", stored)
	}
	if got := len(f.sh.chatMessages.Peek()); got != 0 {
		t.Errorf("messages after the late removal = %d, want 0", got)
	}
	if f.sh.chatSaveErr.Peek() != "" {
		t.Errorf("save error after the late removal = %q, want none", f.sh.chatSaveErr.Peek())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestChatSaveSkipsAMessageRemovedBeforeItsSave checks the window before a
// pending message.createMessage goes out: a message Delete or Edit already
// removed from the chat is never created on the server, and no removal call
// is needed for it.
func TestChatSaveSkipsAMessageRemovedBeforeItsSave(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
	})
	openChat(t, f, "Researcher")
	if f.sh.chatCtx == nil || f.sh.hist == nil {
		t.Fatalf("chat service or history manager missing after opening the chat")
	}
	replyId := history.NewMessageId()
	reply := &chatMessage{clientId: replyId, save: &messageSave{}}
	reply.save.markRemoved()
	save := &chatSaveAttempt{
		sh:       f.sh,
		c:        f.sh.chatCtx,
		live:     f.sh.chatSaveLive,
		agentId:  "agt-1",
		model:    "gpt-4o",
		provider: "openai",
		topicId:  "t-1",
		replyId:  replyId,
		reply:    reply,
	}
	save.saveReply("t-1", "Removed reply.", nil)
	if got := len(trpcRequestsFor(f.stub, "message.createMessage")); got != 0 {
		t.Errorf("message.createMessage requests for a message removed before its save = %d, want 0", got)
	}
	if got := len(trpcRequestsFor(f.stub, "message.removeMessage")); got != 0 {
		t.Errorf("message.removeMessage requests for a message never saved = %d, want 0", got)
	}
}
