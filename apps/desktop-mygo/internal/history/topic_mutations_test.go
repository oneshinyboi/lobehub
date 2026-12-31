package history_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// trpcRequestsOf returns the recorded lambda tRPC requests for procedure, in
// order.
func trpcRequestsOf(stub *sessiontest.Server, procedure string) []sessiontest.TRPCRequest {
	var out []sessiontest.TRPCRequest
	for _, r := range stub.TRPCRequests() {
		if r.Procedure == procedure {
			out = append(out, r)
		}
	}
	return out
}

// requireSuperJSONBody checks that body is a superjson envelope: a JSON
// object with a json payload (and optionally meta), as the tRPC client sends
// a mutation's input.
func requireSuperJSONBody(t *testing.T, req sessiontest.TRPCRequest) {
	t.Helper()
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(req.Body, &envelope); err != nil {
		t.Fatalf("%s body is not JSON: %v (body %s)", req.Procedure, err, req.Body)
	}
	if raw, ok := envelope["json"]; !ok || len(raw) == 0 || string(raw) == "null" {
		t.Fatalf("%s body has no superjson json payload: %s", req.Procedure, req.Body)
	}
	for key := range envelope {
		if key != "json" && key != "meta" {
			t.Errorf("%s superjson envelope has unexpected field %q: %s", req.Procedure, key, req.Body)
		}
	}
}

// TestManagerRenameTopic checks topic.updateTopic through the manager: the
// POST mutation path, the superjson input {id, value: {title}} with the
// trimmed title, the Authorization header, the conversation list and the
// selected topic's title updated, and the server's stored title changed.
func TestManagerRenameTopic(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
		sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })
	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the selected topic's messages", func() bool {
		return m.State().MessagesStatus == history.Ready
	})

	if err := m.RenameTopic("t-1", "  Renamed chat  "); err != nil {
		t.Fatalf("RenameTopic: %v", err)
	}
	st := m.State()
	if len(st.Topics) != 2 {
		t.Fatalf("topics after rename = %+v, want 2", st.Topics)
	}
	if st.Topics[0].Id != "t-1" || st.Topics[0].Title != "Renamed chat" {
		t.Errorf("topic after rename = %+v, want t-1 titled the trimmed %q", st.Topics[0], "Renamed chat")
	}
	if st.Topics[1].Id != "t-2" || st.Topics[1].Title != "Second chat" {
		t.Errorf("other topic after rename = %+v, want t-2 unchanged", st.Topics[1])
	}
	if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "Renamed chat" {
		t.Errorf("selection after renaming the selected topic = %q / %q, want t-1 / Renamed chat",
			st.SelectedTopicId, st.SelectedTopicTitle)
	}
	if st.MessagesStatus != history.Ready {
		t.Errorf("messages status after rename = %q, want ready (the loaded messages stay)", st.MessagesStatus)
	}

	reqs := trpcRequestsOf(stub, "topic.updateTopic")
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
	requireSuperJSONBody(t, req)
	input := decodeTRPCInput(t, req.Input)
	if input["id"] != "t-1" {
		t.Errorf("input id = %v, want t-1", input["id"])
	}
	value, ok := input["value"].(map[string]any)
	if !ok {
		t.Fatalf("input value = %v, want an object", input["value"])
	}
	if value["title"] != "Renamed chat" {
		t.Errorf("input value.title = %v, want the trimmed %q", value["title"], "Renamed chat")
	}
	if len(value) != 1 {
		t.Errorf("input value = %v, want only the title", value)
	}
	if _, ok := input["removeFiles"]; ok {
		t.Errorf("topic.updateTopic input carries removeFiles: %v", input)
	}
	if _, ok := input["runOperationId"]; ok {
		t.Errorf("topic.updateTopic input carries runOperationId: %v", input)
	}

	// The server stored the new title.
	stored := stub.Topics("agt-1")
	if len(stored) != 2 || stored[0].Title == nil || *stored[0].Title != "Renamed chat" {
		t.Errorf("server topics after rename = %+v, want t-1 titled Renamed chat", stored)
	}

	// Renaming a topic that is not selected keeps the selected header title.
	if err := m.RenameTopic("t-2", "Second renamed"); err != nil {
		t.Fatalf("RenameTopic of the unselected topic: %v", err)
	}
	st = m.State()
	if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "Renamed chat" {
		t.Errorf("selection after renaming another topic = %q / %q, want t-1 / Renamed chat kept",
			st.SelectedTopicId, st.SelectedTopicTitle)
	}
	if st.Topics[1].Title != "Second renamed" {
		t.Errorf("t-2 title after rename = %q, want Second renamed", st.Topics[1].Title)
	}
	if got := len(trpcRequestsOf(stub, "topic.updateTopic")); got != 2 {
		t.Errorf("topic.updateTopic requests = %d, want 2", got)
	}
}

// TestManagerRemoveTopic checks topic.removeTopic through the manager: the
// POST mutation path, the superjson input {id}, the Authorization header,
// the row leaving the list, the server's stored list changed, and the
// selection returning to a new chat when the selected topic was deleted.
func TestManagerRemoveTopic(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
		sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
	)
	stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })
	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the selected topic's messages", func() bool {
		return m.State().MessagesStatus == history.Ready
	})

	if err := m.RemoveTopic("t-1"); err != nil {
		t.Fatalf("RemoveTopic: %v", err)
	}
	st := m.State()
	if len(st.Topics) != 1 || st.Topics[0].Id != "t-2" || st.Topics[0].Title != "Second chat" {
		t.Errorf("topics after delete = %+v, want only t-2", st.Topics)
	}
	if st.TopicsStatus != history.Ready {
		t.Errorf("topics status after delete = %q, want ready", st.TopicsStatus)
	}
	if st.SelectedTopicId != "" || st.SelectedTopicTitle != "" {
		t.Errorf("selection after deleting the selected topic = %q / %q, want cleared",
			st.SelectedTopicId, st.SelectedTopicTitle)
	}
	if len(st.Messages) != 0 || st.MessagesStatus != history.Idle || st.MessagesError != "" {
		t.Errorf("messages after deleting the selected topic = %+v status %q error %q, want cleared and idle",
			st.Messages, st.MessagesStatus, st.MessagesError)
	}

	reqs := trpcRequestsOf(stub, "topic.removeTopic")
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
	requireSuperJSONBody(t, req)
	input := decodeTRPCInput(t, req.Input)
	if input["id"] != "t-1" {
		t.Errorf("input id = %v, want t-1", input["id"])
	}
	if len(input) != 1 {
		t.Errorf("input = %v, want only id (no removeFiles)", input)
	}
	if stored := stub.Topics("agt-1"); len(stored) != 1 || stored[0].Id != "t-2" {
		t.Errorf("server topics after delete = %+v, want only t-2", stored)
	}

	// Deleting the last conversation leaves an empty, ready list (the empty
	// state the column shows as "No conversations yet").
	if err := m.RemoveTopic("t-2"); err != nil {
		t.Fatalf("RemoveTopic of the last topic: %v", err)
	}
	st = m.State()
	if len(st.Topics) != 0 || st.TopicsStatus != history.Ready || st.SelectedTopicId != "" {
		t.Errorf("state after deleting the last topic = %+v, want an empty ready list and no selection", st)
	}
	if got := len(trpcRequestsOf(stub, "topic.removeTopic")); got != 2 {
		t.Errorf("topic.removeTopic requests = %d, want 2", got)
	}
}

// TestManagerRemoveTopicKeepsAnotherSelection checks that deleting a
// conversation that is not selected leaves the selected conversation and its
// messages alone.
func TestManagerRemoveTopicKeepsAnotherSelection(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
		sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
	)
	stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })
	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the selected topic's messages", func() bool {
		return m.State().MessagesStatus == history.Ready
	})

	if err := m.RemoveTopic("t-2"); err != nil {
		t.Fatalf("RemoveTopic: %v", err)
	}
	st := m.State()
	if len(st.Topics) != 1 || st.Topics[0].Id != "t-1" {
		t.Errorf("topics after deleting another topic = %+v, want t-1 kept", st.Topics)
	}
	if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "First chat" {
		t.Errorf("selection after deleting another topic = %q / %q, want t-1 / First chat kept",
			st.SelectedTopicId, st.SelectedTopicTitle)
	}
	if len(st.Messages) != 1 || st.MessagesStatus != history.Ready {
		t.Errorf("messages after deleting another topic = %+v status %q, want the selected messages kept",
			st.Messages, st.MessagesStatus)
	}
}

// TestManagerTopicMutations401RefreshAndRetry checks that a 401 on either
// mutation refreshes the access token once through the auth service and
// retries the same superjson input with the refreshed token.
func TestManagerTopicMutations401RefreshAndRetry(t *testing.T) {
	t.Run("topic.updateTopic", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		stub.RequireUpdateTopicToken(sessiontest.NewAccessToken)
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		m.LoadTopics("agt-1")
		eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })

		if err := m.RenameTopic("t-1", "Renamed chat"); err != nil {
			t.Fatalf("RenameTopic after the 401 refresh: %v", err)
		}
		if st := m.State(); len(st.Topics) != 1 || st.Topics[0].Title != "Renamed chat" {
			t.Errorf("topics after the refreshed rename = %+v, want t-1 renamed", st.Topics)
		}
		reqs := trpcRequestsOf(stub, "topic.updateTopic")
		if len(reqs) != 2 {
			t.Fatalf("topic.updateTopic requests = %d, want 2 (401 then retry)", len(reqs))
		}
		if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
			reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
			t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
				reqs[0].Authorization, reqs[1].Authorization)
		}
		for i, req := range reqs {
			input := decodeTRPCInput(t, req.Input)
			value, _ := input["value"].(map[string]any)
			if input["id"] != "t-1" || value["title"] != "Renamed chat" {
				t.Errorf("request %d input = %v, want the same {id: t-1, value: {title: Renamed chat}} retried", i, input)
			}
		}
		forms := stub.TokenForms()
		if len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
			t.Errorf("token forms = %v, want one refresh_token grant", forms)
		}
	})

	t.Run("topic.removeTopic", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		stub.RequireRemoveTopicToken(sessiontest.NewAccessToken)
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		m.LoadTopics("agt-1")
		eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })

		if err := m.RemoveTopic("t-1"); err != nil {
			t.Fatalf("RemoveTopic after the 401 refresh: %v", err)
		}
		if st := m.State(); len(st.Topics) != 0 {
			t.Errorf("topics after the refreshed delete = %+v, want none", st.Topics)
		}
		reqs := trpcRequestsOf(stub, "topic.removeTopic")
		if len(reqs) != 2 {
			t.Fatalf("topic.removeTopic requests = %d, want 2 (401 then retry)", len(reqs))
		}
		if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
			reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
			t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
				reqs[0].Authorization, reqs[1].Authorization)
		}
		for i, req := range reqs {
			input := decodeTRPCInput(t, req.Input)
			if input["id"] != "t-1" {
				t.Errorf("request %d input = %v, want the same {id: t-1} retried", i, input)
			}
		}
		if forms := stub.TokenForms(); len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
			t.Errorf("token forms = %v, want one refresh_token grant", forms)
		}
	})
}

// TestManagerTopicMutationFailures checks that a failed mutation returns an
// error carrying the server's message and leaves the conversations, the
// selection and the messages as they were.
func TestManagerTopicMutationFailures(t *testing.T) {
	t.Run("topic.updateTopic", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		stub.FailUpdateTopic(500, "the topic store is down")
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		m.LoadTopics("agt-1")
		eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })
		m.LoadMessages("agt-1", "t-1", "First chat")
		eventually(t, "the selected topic's messages", func() bool {
			return m.State().MessagesStatus == history.Ready
		})

		err := m.RenameTopic("t-1", "Renamed chat")
		if err == nil {
			t.Fatalf("RenameTopic error = nil, want the server's failure")
		}
		for _, want := range []string{"Could not rename conversation", "HTTP 500", "the topic store is down"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("RenameTopic error = %q, want it to contain %q", err.Error(), want)
			}
		}
		st := m.State()
		if len(st.Topics) != 1 || st.Topics[0].Title != "First chat" {
			t.Errorf("topics after the failed rename = %+v, want t-1's old title kept", st.Topics)
		}
		if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "First chat" {
			t.Errorf("selection after the failed rename = %q / %q, want t-1 / First chat kept",
				st.SelectedTopicId, st.SelectedTopicTitle)
		}
		if got := len(trpcRequestsOf(stub, "topic.updateTopic")); got != 1 {
			t.Errorf("topic.updateTopic requests = %d, want 1 (no retry of a 500)", got)
		}
		if stored := stub.Topics("agt-1"); len(stored) != 1 || stored[0].Title == nil || *stored[0].Title != "First chat" {
			t.Errorf("server topics after the failed rename = %+v, want the old title", stored)
		}
	})

	t.Run("topic.removeTopic", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
		stub.FailRemoveTopic(500, "the topic store is down")
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		m.LoadTopics("agt-1")
		eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })
		m.LoadMessages("agt-1", "t-1", "First chat")
		eventually(t, "the selected topic's messages", func() bool {
			return m.State().MessagesStatus == history.Ready
		})

		err := m.RemoveTopic("t-1")
		if err == nil {
			t.Fatalf("RemoveTopic error = nil, want the server's failure")
		}
		for _, want := range []string{"Could not delete conversation", "HTTP 500", "the topic store is down"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("RemoveTopic error = %q, want it to contain %q", err.Error(), want)
			}
		}
		st := m.State()
		if len(st.Topics) != 1 || st.Topics[0].Id != "t-1" {
			t.Errorf("topics after the failed delete = %+v, want t-1 kept", st.Topics)
		}
		if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "First chat" {
			t.Errorf("selection after the failed delete = %q / %q, want t-1 / First chat kept",
				st.SelectedTopicId, st.SelectedTopicTitle)
		}
		if len(st.Messages) != 1 || st.MessagesStatus != history.Ready {
			t.Errorf("messages after the failed delete = %+v status %q, want the loaded messages kept",
				st.Messages, st.MessagesStatus)
		}
		if got := len(trpcRequestsOf(stub, "topic.removeTopic")); got != 1 {
			t.Errorf("topic.removeTopic requests = %d, want 1 (no retry of a 500)", got)
		}
		if stored := stub.Topics("agt-1"); len(stored) != 1 || stored[0].Id != "t-1" {
			t.Errorf("server topics after the failed delete = %+v, want t-1 kept", stored)
		}
	})
}
