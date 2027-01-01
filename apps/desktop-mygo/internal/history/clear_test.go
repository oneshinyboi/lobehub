package history_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// clearProcedures returns the procedures of the stub's recorded tRPC
// requests, in order.
func clearProcedures(stub *sessiontest.Server) []string {
	reqs := stub.TRPCRequests()
	out := make([]string, 0, len(reqs))
	for _, req := range reqs {
		out = append(out, req.Procedure)
	}
	return out
}

// TestManagerClearConversationSavedTopic checks ClearConversation for a saved
// conversation: message.removeMessagesByAssistant is called with
// {agentId, topicId} as a superjson POST with the Bearer token, then
// topic.removeTopic {id} removes the conversation, and the agent's messages
// for that topic are dropped on the server while the other conversations and
// their messages stay.
func TestManagerClearConversationSavedTopic(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
		sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
	)
	stub.SetMessages("t-1",
		sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")},
		sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Old answer")},
	)
	stub.SetMessages("t-2", sessiontest.Message{Id: "m-3", Role: "user", Content: strptr("Second question")})
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)
	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })

	if err := m.ClearConversation("agt-1", "t-1"); err != nil {
		t.Fatalf("ClearConversation: %v", err)
	}

	reqs := trpcRequestsOf(stub, "message.removeMessagesByAssistant")
	if len(reqs) != 1 {
		t.Fatalf("message.removeMessagesByAssistant requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "POST" {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/message.removeMessagesByAssistant" {
		t.Errorf("path = %q, want /trpc/lambda/message.removeMessagesByAssistant", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	requireSuperJSONBody(t, req)
	input := decodeTRPCInput(t, req.Input)
	if input["agentId"] != "agt-1" {
		t.Errorf("input agentId = %v, want agt-1", input["agentId"])
	}
	if input["topicId"] != "t-1" {
		t.Errorf("input topicId = %v, want t-1", input["topicId"])
	}
	if len(input) != 2 {
		t.Errorf("input = %v, want only {agentId, topicId}", input)
	}

	topicReqs := trpcRequestsOf(stub, "topic.removeTopic")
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
	requireSuperJSONBody(t, topicReq)
	topicInput := decodeTRPCInput(t, topicReq.Input)
	if topicInput["id"] != "t-1" || len(topicInput) != 1 {
		t.Errorf("topic.removeTopic input = %v, want only {id: t-1}", topicInput)
	}

	// The messages went first, then the conversation itself.
	if got := clearProcedures(stub); !slices.Equal(got, []string{"topic.getTopics", "message.removeMessagesByAssistant", "topic.removeTopic"}) {
		t.Errorf("procedures = %v, want the load, then message.removeMessagesByAssistant, then topic.removeTopic", got)
	}

	// The server dropped the cleared conversation's messages and the
	// conversation, keeping the other one and its messages.
	if stored := stub.Messages("t-1"); len(stored) != 0 {
		t.Errorf("stored messages of the cleared conversation = %+v, want none", stored)
	}
	if stored := stub.Messages("t-2"); len(stored) != 1 || stored[0].Id != "m-3" {
		t.Errorf("stored messages of the other conversation = %+v, want m-3 kept", stored)
	}
	if topics := stub.Topics("agt-1"); len(topics) != 1 || topics[0].Id != "t-2" {
		t.Errorf("server topics after the clear = %+v, want only t-2", topics)
	}
}

// TestManagerClearConversationNewChat checks ClearConversation for a new chat
// with no saved conversation: message.removeMessagesByAssistant is called with
// {agentId} alone — no topicId field —, no topic.removeTopic is sent, and the
// agent's seeded messages are dropped while another agent's stay.
func TestManagerClearConversationNewChat(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
		sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
	)
	stub.SetTopics("agt-2", sessiontest.Topic{Id: "t-9", Title: strptr("Other agent's chat")})
	stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("First")})
	stub.SetMessages("t-2", sessiontest.Message{Id: "m-2", Role: "user", Content: strptr("Second")})
	stub.SetMessages("t-9", sessiontest.Message{Id: "m-9", Role: "user", Content: strptr("Another")})
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	if err := m.ClearConversation("agt-1", ""); err != nil {
		t.Fatalf("ClearConversation: %v", err)
	}

	reqs := trpcRequestsOf(stub, "message.removeMessagesByAssistant")
	if len(reqs) != 1 {
		t.Fatalf("message.removeMessagesByAssistant requests = %d, want 1", len(reqs))
	}
	requireSuperJSONBody(t, reqs[0])
	input := decodeTRPCInput(t, reqs[0].Input)
	if input["agentId"] != "agt-1" {
		t.Errorf("input agentId = %v, want agt-1", input["agentId"])
	}
	if _, present := input["topicId"]; present {
		t.Errorf("input = %v, want no topicId field for a new chat", input)
	}
	if len(input) != 1 {
		t.Errorf("input = %v, want only agentId", input)
	}
	if got := len(trpcRequestsOf(stub, "topic.removeTopic")); got != 0 {
		t.Errorf("topic.removeTopic requests = %d, want 0 for a new chat", got)
	}
	if got := clearProcedures(stub); !slices.Equal(got, []string{"message.removeMessagesByAssistant"}) {
		t.Errorf("procedures = %v, want only message.removeMessagesByAssistant", got)
	}

	// All of the agent's seeded messages were dropped; the other agent's
	// conversation and its messages stayed.
	if stored := stub.Messages("t-1"); len(stored) != 0 {
		t.Errorf("stored messages of t-1 = %+v, want none", stored)
	}
	if stored := stub.Messages("t-2"); len(stored) != 0 {
		t.Errorf("stored messages of t-2 = %+v, want none", stored)
	}
	if stored := stub.Messages("t-9"); len(stored) != 1 || stored[0].Id != "m-9" {
		t.Errorf("stored messages of the other agent's conversation = %+v, want m-9 kept", stored)
	}
	if topics := stub.Topics("agt-1"); len(topics) != 2 {
		t.Errorf("topics after clearing a new chat = %+v, want both kept", topics)
	}
}

// TestManagerClearConversationFailures checks that a failed clear names the
// failure and the server's answer, stops before the later calls, and that a
// failed topic.removeTopic is reported too; a clear while signed out sends
// nothing.
func TestManagerClearConversationFailures(t *testing.T) {
	t.Run("removeMessagesByAssistant fails", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Hello")})
		stub.FailRemoveMessagesByAssistant(500, "the message store is down")
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		err := m.ClearConversation("agt-1", "t-1")
		if err == nil {
			t.Fatalf("ClearConversation error = nil, want the server's failure")
		}
		for _, want := range []string{"Could not clear conversation", "HTTP 500", "the message store is down"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("ClearConversation error = %q, want it to contain %q", err.Error(), want)
			}
		}
		if got := len(trpcRequestsOf(stub, "message.removeMessagesByAssistant")); got != 1 {
			t.Errorf("message.removeMessagesByAssistant requests = %d, want 1 (no retry of a 500)", got)
		}
		if got := len(trpcRequestsOf(stub, "topic.removeTopic")); got != 0 {
			t.Errorf("topic.removeTopic requests = %d, want 0 after the messages call failed", got)
		}
		if stored := stub.Messages("t-1"); len(stored) != 1 || stored[0].Id != "m-1" {
			t.Errorf("stored messages after the failure = %+v, want m-1 kept", stored)
		}
		if topics := stub.Topics("agt-1"); len(topics) != 1 || topics[0].Id != "t-1" {
			t.Errorf("topics after the failure = %+v, want t-1 kept", topics)
		}
	})

	t.Run("removeTopic fails", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Hello")})
		stub.FailRemoveTopic(500, "the topic store is down")
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		err := m.ClearConversation("agt-1", "t-1")
		if err == nil {
			t.Fatalf("ClearConversation error = nil, want the server's failure")
		}
		for _, want := range []string{"Could not clear conversation", "HTTP 500", "the topic store is down"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("ClearConversation error = %q, want it to contain %q", err.Error(), want)
			}
		}
		if got := len(trpcRequestsOf(stub, "message.removeMessagesByAssistant")); got != 1 {
			t.Errorf("message.removeMessagesByAssistant requests = %d, want 1", got)
		}
		if got := len(trpcRequestsOf(stub, "topic.removeTopic")); got != 1 {
			t.Errorf("topic.removeTopic requests = %d, want 1", got)
		}
		if topics := stub.Topics("agt-1"); len(topics) != 1 || topics[0].Id != "t-1" {
			t.Errorf("topics after the failed delete = %+v, want t-1 kept", topics)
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

		err := m.ClearConversation("agt-1", "t-1")
		if err == nil || !strings.Contains(err.Error(), "Could not clear conversation") {
			t.Errorf("ClearConversation while signed out = %v, want a could-not-clear error", err)
		}
		for _, r := range stub.TRPCRequests() {
			t.Errorf("a request was sent while signed out: %+v", r)
		}
	})
}

// TestManagerClearConversation401RefreshAndRetry checks that a 401 on
// message.removeMessagesByAssistant refreshes the access token once, retries
// the same input with the refreshed token, and sends topic.removeTopic with
// it too.
func TestManagerClearConversation401RefreshAndRetry(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
	stub.RequireRemoveMessagesByAssistantToken(sessiontest.NewAccessToken)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	if err := m.ClearConversation("agt-1", "t-1"); err != nil {
		t.Fatalf("ClearConversation after the 401 refresh: %v", err)
	}
	reqs := trpcRequestsOf(stub, "message.removeMessagesByAssistant")
	if len(reqs) != 2 {
		t.Fatalf("message.removeMessagesByAssistant requests = %d, want 2 (401 then retry)", len(reqs))
	}
	if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
		reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
			reqs[0].Authorization, reqs[1].Authorization)
	}
	for i, req := range reqs {
		requireSuperJSONBody(t, req)
		input := decodeTRPCInput(t, req.Input)
		if input["agentId"] != "agt-1" || input["topicId"] != "t-1" || len(input) != 2 {
			t.Errorf("request %d input = %v, want the same {agentId: agt-1, topicId: t-1} retried", i, input)
		}
	}
	forms := stub.TokenForms()
	if len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token forms = %v, want one refresh_token grant", forms)
	}
	topicReqs := trpcRequestsOf(stub, "topic.removeTopic")
	if len(topicReqs) != 1 {
		t.Fatalf("topic.removeTopic requests = %d, want 1", len(topicReqs))
	}
	if topicReqs[0].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("topic.removeTopic Authorization = %q, want the refreshed token %s",
			topicReqs[0].Authorization, sessiontest.NewAccessToken)
	}
	if topics := stub.Topics("agt-1"); len(topics) != 0 {
		t.Errorf("topics after the clear = %+v, want none", topics)
	}
}
