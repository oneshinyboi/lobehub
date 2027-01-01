package history_test

import (
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestManagerLoadsTopicModels checks that topic.getTopics rows carry the
// conversation's pinned model and provider: each topic gets its Model and
// Provider, and a row without them parses them empty.
func TestManagerLoadsTopicModels(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("Pinned"), Model: strptr("deepseek-v4-pro"), Provider: strptr("deepseek")},
		sessiontest.Topic{Id: "t-2", Title: strptr("Unpinned")},
		sessiontest.Topic{Id: "t-3", Title: strptr("Model only"), Model: strptr("claude-fable-5")},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics to load", func() bool { return m.State().TopicsStatus == history.Ready })
	st := m.State()
	if len(st.Topics) != 3 {
		t.Fatalf("topics = %+v, want 3", st.Topics)
	}
	if st.Topics[0].Model != "deepseek-v4-pro" || st.Topics[0].Provider != "deepseek" {
		t.Errorf("topic t-1 model/provider = %q/%q, want deepseek-v4-pro/deepseek",
			st.Topics[0].Model, st.Topics[0].Provider)
	}
	if st.Topics[1].Model != "" || st.Topics[1].Provider != "" {
		t.Errorf("topic t-2 model/provider = %q/%q, want empty when absent",
			st.Topics[1].Model, st.Topics[1].Provider)
	}
	if st.Topics[2].Model != "claude-fable-5" || st.Topics[2].Provider != "" {
		t.Errorf("topic t-3 model/provider = %q/%q, want claude-fable-5 with an empty provider",
			st.Topics[2].Model, st.Topics[2].Provider)
	}
}

// TestManagerSetTopicModel checks topic.updateTopicModel through the
// manager: the POST mutation path, the superjson input {id, model,
// provider} with nothing else, the Authorization header, the loaded topic
// carrying the new model and provider while the other topics stay as they
// were, and the server's stored row updated.
func TestManagerSetTopicModel(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
		sessiontest.Topic{Id: "t-2", Title: strptr("Second chat"), Model: strptr("gpt-4o"), Provider: strptr("openai")},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })

	published := false
	unsub := m.Subscribe(func(st history.State) {
		if len(st.Topics) == 2 && st.Topics[0].Id == "t-1" &&
			st.Topics[0].Model == "deepseek-v4-pro" && st.Topics[0].Provider == "deepseek" {
			published = true
		}
	})
	if err := m.SetTopicModel("t-1", "deepseek-v4-pro", "deepseek"); err != nil {
		unsub()
		t.Fatalf("SetTopicModel: %v", err)
	}
	unsub()
	if !published {
		t.Errorf("SetTopicModel published no state with t-1 carrying the new model and provider")
	}

	st := m.State()
	if len(st.Topics) != 2 {
		t.Fatalf("topics after SetTopicModel = %+v, want 2", st.Topics)
	}
	if st.Topics[0].Id != "t-1" || st.Topics[0].Title != "First chat" ||
		st.Topics[0].Model != "deepseek-v4-pro" || st.Topics[0].Provider != "deepseek" {
		t.Errorf("topic after SetTopicModel = %+v, want t-1 titled First chat pinned to deepseek-v4-pro/deepseek",
			st.Topics[0])
	}
	if st.Topics[1].Id != "t-2" || st.Topics[1].Model != "gpt-4o" || st.Topics[1].Provider != "openai" {
		t.Errorf("other topic after SetTopicModel = %+v, want t-2's gpt-4o/openai kept", st.Topics[1])
	}

	reqs := trpcRequestsOf(stub, "topic.updateTopicModel")
	if len(reqs) != 1 {
		t.Fatalf("topic.updateTopicModel requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "POST" {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/topic.updateTopicModel" {
		t.Errorf("path = %q, want /trpc/lambda/topic.updateTopicModel", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	requireSuperJSONBody(t, req)
	input := decodeTRPCInput(t, req.Input)
	if input["id"] != "t-1" || input["model"] != "deepseek-v4-pro" || input["provider"] != "deepseek" {
		t.Errorf("input = %v, want {id: t-1, model: deepseek-v4-pro, provider: deepseek}", input)
	}
	if len(input) != 3 {
		t.Errorf("input = %v, want only id, model and provider", input)
	}

	stored := stub.Topics("agt-1")
	if len(stored) != 2 || stored[0].Model == nil || *stored[0].Model != "deepseek-v4-pro" ||
		stored[0].Provider == nil || *stored[0].Provider != "deepseek" {
		t.Errorf("server topics after SetTopicModel = %+v, want t-1 pinned to deepseek-v4-pro/deepseek", stored)
	}
}

// TestManagerSetTopicModel401RefreshesAndRetries checks that a 401 on
// topic.updateTopicModel refreshes the access token once through the auth
// service and retries the same superjson input with the refreshed token.
func TestManagerSetTopicModel401RefreshesAndRetries(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
	stub.RequireUpdateTopicModelToken(sessiontest.NewAccessToken)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })

	if err := m.SetTopicModel("t-1", "claude-fable-5", "anthropic"); err != nil {
		t.Fatalf("SetTopicModel after the 401 refresh: %v", err)
	}
	if st := m.State(); len(st.Topics) != 1 || st.Topics[0].Model != "claude-fable-5" ||
		st.Topics[0].Provider != "anthropic" {
		t.Errorf("topics after the refreshed update = %+v, want t-1 pinned to claude-fable-5/anthropic", st.Topics)
	}
	reqs := trpcRequestsOf(stub, "topic.updateTopicModel")
	if len(reqs) != 2 {
		t.Fatalf("topic.updateTopicModel requests = %d, want 2 (401 then retry)", len(reqs))
	}
	if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
		reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
			reqs[0].Authorization, reqs[1].Authorization)
	}
	for i, req := range reqs {
		input := decodeTRPCInput(t, req.Input)
		if input["id"] != "t-1" || input["model"] != "claude-fable-5" || input["provider"] != "anthropic" {
			t.Errorf("request %d input = %v, want the same {id: t-1, model: claude-fable-5, provider: anthropic} retried",
				i, input)
		}
	}
	forms := stub.TokenForms()
	if len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token forms = %v, want one refresh_token grant", forms)
	}
}

// TestManagerSetTopicModelFailure checks that a failed topic.updateTopicModel
// returns an error saying the model could not be updated and leaves the
// loaded conversation and the server's stored row as they were.
func TestManagerSetTopicModelFailure(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1", sessiontest.Topic{
		Id:       "t-1",
		Title:    strptr("First chat"),
		Model:    strptr("gpt-4o"),
		Provider: strptr("openai"),
	})
	stub.FailUpdateTopicModel(500, "the topic store is down")
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })

	err := m.SetTopicModel("t-1", "deepseek-v4-pro", "deepseek")
	if err == nil {
		t.Fatalf("SetTopicModel error = nil, want the server's failure")
	}
	for _, want := range []string{"Could not update the model", "HTTP 500", "the topic store is down"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("SetTopicModel error = %q, want it to contain %q", err.Error(), want)
		}
	}
	st := m.State()
	if len(st.Topics) != 1 || st.Topics[0].Model != "gpt-4o" || st.Topics[0].Provider != "openai" {
		t.Errorf("topics after the failed update = %+v, want t-1's gpt-4o/openai kept", st.Topics)
	}
	if got := len(trpcRequestsOf(stub, "topic.updateTopicModel")); got != 1 {
		t.Errorf("topic.updateTopicModel requests = %d, want 1 (no retry of a 500)", got)
	}
	stored := stub.Topics("agt-1")
	if len(stored) != 1 || stored[0].Model == nil || *stored[0].Model != "gpt-4o" ||
		stored[0].Provider == nil || *stored[0].Provider != "openai" {
		t.Errorf("server topics after the failed update = %+v, want the old gpt-4o/openai kept", stored)
	}
}

// TestManagerSetTopicModelSignedOut checks that SetTopicModel while signed
// out returns an error saying the model could not be updated and sends no
// request.
func TestManagerSetTopicModelSignedOut(t *testing.T) {
	m := history.New(nil)
	t.Cleanup(m.Close)
	err := m.SetTopicModel("t-1", "deepseek-v4-pro", "deepseek")
	if err == nil {
		t.Fatalf("SetTopicModel signed out error = nil, want an error")
	}
	for _, want := range []string{"Could not update the model", "not signed in"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("SetTopicModel error = %q, want it to contain %q", err.Error(), want)
		}
	}
}
