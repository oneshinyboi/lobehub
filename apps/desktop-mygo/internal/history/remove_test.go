package history_test

import (
	"encoding/hex"
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestNewMessageId checks that NewMessageId returns fresh ids of the form
// "app-" followed by 16 hex characters: one per message the app creates.
func TestNewMessageId(t *testing.T) {
	seen := make(map[string]bool, 200)
	for i := 0; i < 200; i++ {
		id := history.NewMessageId()
		if !strings.HasPrefix(id, history.MessageIdPrefix) {
			t.Fatalf("NewMessageId() = %q, want the %q prefix", id, history.MessageIdPrefix)
		}
		rest := strings.TrimPrefix(id, history.MessageIdPrefix)
		if len(rest) != 16 {
			t.Fatalf("NewMessageId() = %q, want 16 hex characters after the prefix", id)
		}
		if _, err := hex.DecodeString(rest); err != nil {
			t.Fatalf("NewMessageId() = %q, want a hex suffix: %v", id, err)
		}
		if seen[id] {
			t.Fatalf("NewMessageId() repeated %q within 200 calls", id)
		}
		seen[id] = true
	}
}

// TestManagerCreateMessageCarriesId checks that CreateMessage sends the
// client-generated id as the input's id: the server stores each message
// under that id, so the saved rows later carry it.
func TestManagerCreateMessageCarriesId(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	userId := history.NewMessageId()
	if err := m.CreateMessage(history.CreateMessageParams{
		Id:       userId,
		Role:     history.RoleUser,
		Content:  "Hello there",
		AgentId:  "agt-1",
		TopicId:  "t-1",
		Model:    "gpt-4o",
		Provider: "openai",
	}); err != nil {
		t.Fatalf("CreateMessage(user): %v", err)
	}
	replyId := history.NewMessageId()
	if replyId == userId {
		t.Fatalf("two generated message ids are equal: %q", userId)
	}
	if err := m.CreateMessage(history.CreateMessageParams{
		Id:       replyId,
		Role:     history.RoleAssistant,
		Content:  "Hi! How can I help?",
		AgentId:  "agt-1",
		TopicId:  "t-1",
		Model:    "gpt-4o",
		Provider: "openai",
	}); err != nil {
		t.Fatalf("CreateMessage(assistant): %v", err)
	}

	reqs := trpcRequestsOf(stub, "message.createMessage")
	if len(reqs) != 2 {
		t.Fatalf("message.createMessage requests = %d, want 2", len(reqs))
	}
	for i, want := range []struct{ role, content, id string }{
		{"user", "Hello there", userId},
		{"assistant", "Hi! How can I help?", replyId},
	} {
		input := decodeTRPCInput(t, reqs[i].Input)
		if input["id"] != want.id {
			t.Errorf("request %d input id = %v, want %q", i, input["id"], want.id)
		}
		if input["role"] != want.role || input["content"] != want.content {
			t.Errorf("request %d input = %v, want role %q content %q", i, input, want.role, want.content)
		}
	}
	stored := stub.Messages("t-1")
	if len(stored) != 2 || stored[0].Id != userId || stored[1].Id != replyId {
		t.Errorf("stored messages = %+v, want them saved under the generated ids %q and %q", stored, userId, replyId)
	}
	m.LoadMessages("agt-1", "t-1", "Hello there")
	eventually(t, "the saved messages", func() bool { return m.State().MessagesStatus == history.Ready })
	msgs := m.State().Messages
	if len(msgs) != 2 || msgs[0].Id != userId || msgs[1].Id != replyId {
		t.Errorf("loaded messages = %+v, want ids %q and %q", msgs, userId, replyId)
	}
}

// TestManagerRemoveMessage checks message.removeMessage through the manager:
// the POST mutation path, the superjson input {id}, the Authorization header,
// and the saved message leaving the server's topic messages.
func TestManagerRemoveMessage(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetMessages("t-1",
		sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Hello")},
		sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Hi there")},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	if err := m.RemoveMessage("m-1"); err != nil {
		t.Fatalf("RemoveMessage: %v", err)
	}
	reqs := trpcRequestsOf(stub, "message.removeMessage")
	if len(reqs) != 1 {
		t.Fatalf("message.removeMessage requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "POST" {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/message.removeMessage" {
		t.Errorf("path = %q, want /trpc/lambda/message.removeMessage", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	requireSuperJSONBody(t, req)
	input := decodeTRPCInput(t, req.Input)
	if input["id"] != "m-1" {
		t.Errorf("input id = %v, want m-1", input["id"])
	}
	if len(input) != 1 {
		t.Errorf("input = %v, want only id", input)
	}

	stored := stub.Messages("t-1")
	if len(stored) != 1 || stored[0].Id != "m-2" {
		t.Errorf("stored messages after removal = %+v, want only m-2", stored)
	}
	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the topic's remaining messages", func() bool {
		return m.State().MessagesStatus == history.Ready
	})
	if msgs := m.State().Messages; len(msgs) != 1 || msgs[0].Id != "m-2" {
		t.Errorf("loaded messages after removal = %+v, want only m-2", msgs)
	}

	// Removing the last message empties the topic.
	if err := m.RemoveMessage("m-2"); err != nil {
		t.Fatalf("RemoveMessage(m-2): %v", err)
	}
	if got := len(trpcRequestsOf(stub, "message.removeMessage")); got != 2 {
		t.Errorf("message.removeMessage requests = %d, want 2", got)
	}
	if stored := stub.Messages("t-1"); len(stored) != 0 {
		t.Errorf("stored messages after removing the last = %+v, want none", stored)
	}
}

// TestManagerRemoveMessage401RefreshAndRetry checks that a 401 on
// message.removeMessage refreshes the access token once through the auth
// service and retries the same superjson {id} input with the refreshed token.
func TestManagerRemoveMessage401RefreshAndRetry(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Hello")})
	stub.RequireRemoveMessageToken(sessiontest.NewAccessToken)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	if err := m.RemoveMessage("m-1"); err != nil {
		t.Fatalf("RemoveMessage after the 401 refresh: %v", err)
	}
	reqs := trpcRequestsOf(stub, "message.removeMessage")
	if len(reqs) != 2 {
		t.Fatalf("message.removeMessage requests = %d, want 2 (401 then retry)", len(reqs))
	}
	if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
		reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
			reqs[0].Authorization, reqs[1].Authorization)
	}
	for i, req := range reqs {
		input := decodeTRPCInput(t, req.Input)
		if input["id"] != "m-1" || len(input) != 1 {
			t.Errorf("request %d input = %v, want the same {id: m-1} retried", i, input)
		}
	}
	forms := stub.TokenForms()
	if len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token forms = %v, want one refresh_token grant", forms)
	}
	if stored := stub.Messages("t-1"); len(stored) != 0 {
		t.Errorf("stored messages after the refreshed removal = %+v, want none", stored)
	}
}

// TestManagerRemoveMessageFailures checks that a failed message.removeMessage
// returns an error naming the failure and the server's answer without
// retrying a 500, that removing while signed out sends nothing, and that an
// empty id sends no request.
func TestManagerRemoveMessageFailures(t *testing.T) {
	t.Run("server error", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Hello")})
		stub.FailRemoveMessage(500, "the message store is down")
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		err := m.RemoveMessage("m-1")
		if err == nil {
			t.Fatalf("RemoveMessage error = nil, want the server's failure")
		}
		for _, want := range []string{"Could not save the conversation", "HTTP 500", "the message store is down"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("RemoveMessage error = %q, want it to contain %q", err.Error(), want)
			}
		}
		if got := len(trpcRequestsOf(stub, "message.removeMessage")); got != 1 {
			t.Errorf("message.removeMessage requests = %d, want 1 (no retry of a 500)", got)
		}
		if stored := stub.Messages("t-1"); len(stored) != 1 || stored[0].Id != "m-1" {
			t.Errorf("stored messages after the failed removal = %+v, want m-1 kept", stored)
		}
	})

	t.Run("signed out", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		svc := newSignedIn(t, stub)
		if err := svc.SignOut(); err != nil {
			t.Fatalf("SignOut: %v", err)
		}
		m := history.New(svc)
		t.Cleanup(m.Close)

		if err := m.RemoveMessage("m-1"); err == nil ||
			!strings.Contains(err.Error(), "Could not save the conversation") {
			t.Errorf("RemoveMessage while signed out = %v, want a could-not-save error", err)
		}
		for _, r := range stub.TRPCRequests() {
			t.Errorf("a request was sent while signed out: %+v", r)
		}
	})

	t.Run("empty id sends nothing", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		if err := m.RemoveMessage("  "); err != nil {
			t.Errorf("RemoveMessage with an empty id = %v, want nil", err)
		}
		if reqs := trpcRequestsOf(stub, "message.removeMessage"); len(reqs) != 0 {
			t.Errorf("message.removeMessage requests = %d, want 0 for an empty id", len(reqs))
		}
	})
}
