package history_test

import (
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestManagerFavoriteTopic checks topic.updateTopic {id, value: {favorite}}
// through the manager: the POST mutation path, the superjson input for true
// and for false, the Authorization header, the conversations reloaded with
// topic.getTopics so the server's favourite-first order applies, the
// selected topic and its messages kept, and the server's stored list
// changed.
func TestManagerFavoriteTopic(t *testing.T) {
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

	if err := m.FavoriteTopic("agt-1", "t-2", true); err != nil {
		t.Fatalf("FavoriteTopic: %v", err)
	}
	st := m.State()
	if len(st.Topics) != 2 {
		t.Fatalf("topics after pinning = %+v, want 2", st.Topics)
	}
	if st.Topics[0].Id != "t-2" || !st.Topics[0].Favorite {
		t.Errorf("first topic after pinning = %+v, want the pinned t-2 first", st.Topics[0])
	}
	if st.Topics[1].Id != "t-1" || st.Topics[1].Favorite {
		t.Errorf("second topic after pinning = %+v, want t-1 unpinned", st.Topics[1])
	}
	if st.TopicsTotal != 2 {
		t.Errorf("topics total after pinning = %d, want 2", st.TopicsTotal)
	}
	if st.TopicsStatus != history.Ready {
		t.Errorf("topics status after pinning = %q, want ready", st.TopicsStatus)
	}
	// The selected conversation and its messages stay as they were.
	if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "First chat" {
		t.Errorf("selection after pinning = %q / %q, want t-1 / First chat kept",
			st.SelectedTopicId, st.SelectedTopicTitle)
	}
	if st.MessagesStatus != history.Ready || len(st.Messages) != 1 || st.Messages[0].Id != "m-1" {
		t.Errorf("messages after pinning = %+v status %q, want the selected topic's messages kept",
			st.Messages, st.MessagesStatus)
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
	if input["id"] != "t-2" {
		t.Errorf("input id = %v, want t-2", input["id"])
	}
	if len(input) != 2 {
		t.Errorf("input = %v, want only {id, value}", input)
	}
	value, ok := input["value"].(map[string]any)
	if !ok {
		t.Fatalf("input value = %v, want an object", input["value"])
	}
	if favorite, isBool := value["favorite"].(bool); !isBool || !favorite {
		t.Errorf("input value.favorite = %v, want true", value["favorite"])
	}
	if len(value) != 1 {
		t.Errorf("input value = %v, want only favorite", value)
	}

	// The conversations reloaded with topic.getTopics so the server's
	// order applies.
	topicsReqs := trpcRequestsOf(stub, "topic.getTopics")
	if len(topicsReqs) != 2 {
		t.Fatalf("topic.getTopics requests = %d, want 2 (the load and the pin's reload)", len(topicsReqs))
	}
	reload := topicsReqs[1]
	if reload.Method != "GET" {
		t.Errorf("reload method = %q, want GET", reload.Method)
	}
	reloadInput := decodeTRPCInput(t, reload.Input)
	if reloadInput["agentId"] != "agt-1" || reloadInput["pageSize"] != float64(history.TopicsPageSize) {
		t.Errorf("reload input = %v, want {agentId: agt-1, pageSize: %d}", reloadInput, history.TopicsPageSize)
	}

	// The server stored the pin and lists the favourite first.
	stored := stub.Topics("agt-1")
	if len(stored) != 2 || stored[0].Id != "t-2" || !stored[0].Favorite {
		t.Errorf("server topics after pinning = %+v, want t-2 pinned first", stored)
	}

	// Unpinning sends favorite: false and reloads the list again.
	if err := m.FavoriteTopic("agt-1", "t-2", false); err != nil {
		t.Fatalf("FavoriteTopic(false): %v", err)
	}
	st = m.State()
	if len(st.Topics) != 2 || st.Topics[0].Favorite || st.Topics[1].Favorite {
		t.Errorf("topics after unpinning = %+v, want both unpinned", st.Topics)
	}
	reqs = trpcRequestsOf(stub, "topic.updateTopic")
	if len(reqs) != 2 {
		t.Fatalf("topic.updateTopic requests after unpinning = %d, want 2", len(reqs))
	}
	input = decodeTRPCInput(t, reqs[1].Input)
	if input["id"] != "t-2" {
		t.Errorf("unpin input id = %v, want t-2", input["id"])
	}
	value, _ = input["value"].(map[string]any)
	if favorite, isBool := value["favorite"].(bool); !isBool || favorite {
		t.Errorf("unpin input value = %v, want favorite false", input["value"])
	}
	if len(value) != 1 {
		t.Errorf("unpin input value = %v, want only favorite", value)
	}
	if got := len(trpcRequestsOf(stub, "topic.getTopics")); got != 3 {
		t.Errorf("topic.getTopics requests after unpinning = %d, want 3 (a reload per update)", got)
	}
	if stored := stub.Topics("agt-1"); len(stored) != 2 || stored[0].Favorite || stored[1].Favorite {
		t.Errorf("server topics after unpinning = %+v, want none pinned", stored)
	}
}

// TestManagerFavoriteTopic401RefreshAndRetry checks that a 401 on the pin's
// topic.updateTopic refreshes the access token once through the auth service
// and retries the same superjson input with the refreshed token, then
// reloads the conversations with the refreshed token too.
func TestManagerFavoriteTopic401RefreshAndRetry(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
		sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
	)
	stub.RequireUpdateTopicToken(sessiontest.NewAccessToken)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })

	if err := m.FavoriteTopic("agt-1", "t-2", true); err != nil {
		t.Fatalf("FavoriteTopic after the 401 refresh: %v", err)
	}
	st := m.State()
	if len(st.Topics) != 2 || st.Topics[0].Id != "t-2" || !st.Topics[0].Favorite {
		t.Errorf("topics after the refreshed pin = %+v, want t-2 pinned first", st.Topics)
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
		requireSuperJSONBody(t, req)
		input := decodeTRPCInput(t, req.Input)
		value, _ := input["value"].(map[string]any)
		favorite, _ := value["favorite"].(bool)
		if input["id"] != "t-2" || !favorite || len(value) != 1 {
			t.Errorf("request %d input = %v, want the same {id: t-2, value: {favorite: true}} retried", i, input)
		}
	}
	forms := stub.TokenForms()
	if len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token forms = %v, want one refresh_token grant", forms)
	}
	topicsReqs := trpcRequestsOf(stub, "topic.getTopics")
	if len(topicsReqs) != 2 {
		t.Fatalf("topic.getTopics requests = %d, want 2 (the load and the pin's reload)", len(topicsReqs))
	}
	if topicsReqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("reload Authorization = %q, want the refreshed token %s",
			topicsReqs[1].Authorization, sessiontest.NewAccessToken)
	}
}

// TestManagerFavoriteTopicFailureLeavesState checks that a failed pin
// returns an error saying the conversation could not be updated with the
// server's answer and leaves the conversations, the selection, the messages
// and the server as they were — and reloads nothing. A reload that fails
// after the pin was written returns the same error and leaves the list as it
// was too.
func TestManagerFavoriteTopicFailureLeavesState(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
		sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
	)
	stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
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

	err := m.FavoriteTopic("agt-1", "t-2", true)
	if err == nil {
		t.Fatalf("FavoriteTopic error = nil, want the server's failure")
	}
	for _, want := range []string{"Could not update conversation", "HTTP 500", "the topic store is down"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("FavoriteTopic error = %q, want it to contain %q", err.Error(), want)
		}
	}
	st := m.State()
	if len(st.Topics) != 2 || st.Topics[0].Id != "t-1" || st.Topics[1].Id != "t-2" ||
		st.Topics[0].Favorite || st.Topics[1].Favorite {
		t.Errorf("topics after the failed pin = %+v, want t-1 and t-2 unpinned kept", st.Topics)
	}
	if st.TopicsStatus != history.Ready || st.TopicsError != "" {
		t.Errorf("topics status after the failed pin = %q error %q, want ready with no error",
			st.TopicsStatus, st.TopicsError)
	}
	if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "First chat" {
		t.Errorf("selection after the failed pin = %q / %q, want t-1 / First chat kept",
			st.SelectedTopicId, st.SelectedTopicTitle)
	}
	if st.MessagesStatus != history.Ready || len(st.Messages) != 1 {
		t.Errorf("messages after the failed pin = %+v status %q, want the loaded messages kept",
			st.Messages, st.MessagesStatus)
	}
	if got := len(trpcRequestsOf(stub, "topic.updateTopic")); got != 1 {
		t.Errorf("topic.updateTopic requests = %d, want 1 (no retry of a 500)", got)
	}
	if got := len(trpcRequestsOf(stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests = %d, want 1 (no reload on a failed pin)", got)
	}
	if stored := stub.Topics("agt-1"); len(stored) != 2 || stored[0].Id != "t-1" || stored[1].Favorite {
		t.Errorf("server topics after the failed pin = %+v, want t-1 and t-2 kept unpinned", stored)
	}

	// A reload that fails after the pin was written reports the failure and
	// leaves the list as it was.
	reloadStub := sessiontest.New()
	t.Cleanup(reloadStub.Close)
	reloadStub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
		sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
	)
	reloadSvc := newSignedIn(t, reloadStub)
	reloadManager := history.New(reloadSvc)
	t.Cleanup(reloadManager.Close)
	reloadManager.LoadTopics("agt-1")
	eventually(t, "the reload stub's topics", func() bool {
		return reloadManager.State().TopicsStatus == history.Ready
	})
	reloadStub.FailTopics(500, "the topic store is down")

	reloadErr := reloadManager.FavoriteTopic("agt-1", "t-2", true)
	if reloadErr == nil {
		t.Fatalf("FavoriteTopic error = nil, want the reload's failure")
	}
	for _, want := range []string{"Could not update conversation", "Could not load conversations", "HTTP 500"} {
		if !strings.Contains(reloadErr.Error(), want) {
			t.Errorf("FavoriteTopic error = %q, want it to contain %q", reloadErr.Error(), want)
		}
	}
	reloadState := reloadManager.State()
	if reloadState.TopicsStatus != history.Ready || reloadState.TopicsError != "" {
		t.Errorf("topics status after the failed reload = %q error %q, want ready with no error",
			reloadState.TopicsStatus, reloadState.TopicsError)
	}
	if len(reloadState.Topics) != 2 || reloadState.Topics[0].Id != "t-1" || reloadState.Topics[0].Favorite {
		t.Errorf("topics after the failed reload = %+v, want the list as it was", reloadState.Topics)
	}
}
