package history_test

import (
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestManagerBranchTopic checks topic.forkTopic through the manager: the POST
// mutation path, the superjson input {id, messageId}, the Authorization
// header, the returned new topic id (the mutation answers the id as a bare
// string), the conversation list reloaded with topic.getTopics carrying the
// new conversation, the selected conversation and its messages kept, and the
// server's source conversation left unchanged.
func TestManagerBranchTopic(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
		sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
	)
	stub.SetMessages("t-1",
		sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")},
		sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Old answer")},
		sessiontest.Message{Id: "m-3", Role: "assistant", Content: strptr("Later answer")},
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

	topic, err := m.BranchTopic("agt-1", "t-1", "m-2")
	if err != nil {
		t.Fatalf("BranchTopic: %v", err)
	}
	if topic.Id != "t-fork-1" {
		t.Errorf("BranchTopic topic id = %q, want the server's t-fork-1", topic.Id)
	}
	if topic.Title != "First chat" {
		t.Errorf("BranchTopic topic title = %q, want the copied First chat", topic.Title)
	}

	// The conversation list reloaded and lists the new conversation first,
	// with the source conversation still there.
	st := m.State()
	if st.TopicsStatus != history.Ready {
		t.Errorf("topics status after branch = %q, want ready", st.TopicsStatus)
	}
	if len(st.Topics) != 3 {
		t.Fatalf("topics after branch = %+v, want 3 (the fork, t-1 and t-2)", st.Topics)
	}
	if st.Topics[0].Id != "t-fork-1" || st.Topics[0].Title != "First chat" {
		t.Errorf("first topic after branch = %+v, want t-fork-1 titled First chat", st.Topics[0])
	}
	if st.Topics[1].Id != "t-1" || st.Topics[1].Title != "First chat" || st.Topics[2].Id != "t-2" {
		t.Errorf("topics after the fork = %+v, want t-1 and t-2 kept after it", st.Topics)
	}
	// The selected conversation and its messages stay as they were.
	if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "First chat" {
		t.Errorf("selection after branch = %q / %q, want t-1 / First chat kept",
			st.SelectedTopicId, st.SelectedTopicTitle)
	}
	if st.MessagesStatus != history.Ready || len(st.Messages) != 3 {
		t.Errorf("messages after branch = %+v status %q, want the source's 3 messages kept",
			st.Messages, st.MessagesStatus)
	}

	reqs := trpcRequestsOf(stub, "topic.forkTopic")
	if len(reqs) != 1 {
		t.Fatalf("topic.forkTopic requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "POST" {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/topic.forkTopic" {
		t.Errorf("path = %q, want /trpc/lambda/topic.forkTopic", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	requireSuperJSONBody(t, req)
	input := decodeTRPCInput(t, req.Input)
	if input["id"] != "t-1" {
		t.Errorf("input id = %v, want t-1", input["id"])
	}
	if input["messageId"] != "m-2" {
		t.Errorf("input messageId = %v, want m-2", input["messageId"])
	}
	if len(input) != 2 {
		t.Errorf("input = %v, want only {id, messageId}", input)
	}

	topicsReqs := trpcRequestsOf(stub, "topic.getTopics")
	if len(topicsReqs) != 2 {
		t.Fatalf("topic.getTopics requests = %d, want 2 (the load and the branch's reload)", len(topicsReqs))
	}
	reload := topicsReqs[1]
	if reload.Method != "GET" {
		t.Errorf("reload method = %q, want GET", reload.Method)
	}
	reloadInput := decodeTRPCInput(t, reload.Input)
	if reloadInput["agentId"] != "agt-1" || reloadInput["pageSize"] != float64(history.TopicsPageSize) {
		t.Errorf("reload input = %v, want {agentId: agt-1, pageSize: %d}", reloadInput, history.TopicsPageSize)
	}

	// The source conversation and its messages stay unchanged on the server;
	// the fork holds only the prefix up to m-2 under new message ids.
	stored := stub.Topics("agt-1")
	if len(stored) != 3 || stored[0].Id != "t-fork-1" || stored[1].Id != "t-1" {
		t.Errorf("server topics after branch = %+v, want t-fork-1 then t-1 and t-2", stored)
	}
	source := stub.Messages("t-1")
	if len(source) != 3 || source[0].Id != "m-1" || source[1].Id != "m-2" || source[2].Id != "m-3" {
		t.Errorf("source messages after branch = %+v, want m-1, m-2 and m-3 unchanged", source)
	}
	forked := stub.Messages("t-fork-1")
	if len(forked) != 2 {
		t.Fatalf("forked messages = %+v, want the two up to m-2", forked)
	}
	if forked[0].Id == "m-1" || forked[1].Id == "m-2" {
		t.Errorf("forked message ids = %q, %q, want fresh ids", forked[0].Id, forked[1].Id)
	}
	if forked[0].Content == nil || *forked[0].Content != "Old question" ||
		forked[1].Content == nil || *forked[1].Content != "Old answer" {
		t.Errorf("forked messages = %+v, want Old question then Old answer", forked)
	}
}

// TestManagerBranchTopic401RefreshesAndRetries checks that a 401 on
// topic.forkTopic refreshes the access token once through the auth service
// and retries the same superjson input with the refreshed token, then loads
// the conversations with the refreshed token too.
func TestManagerBranchTopic401RefreshesAndRetries(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
	stub.SetMessages("t-1",
		sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")},
		sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Old answer")},
	)
	stub.RequireForkTopicToken(sessiontest.NewAccessToken)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	topic, err := m.BranchTopic("agt-1", "t-1", "m-1")
	if err != nil {
		t.Fatalf("BranchTopic after the 401 refresh: %v", err)
	}
	if topic.Id != "t-fork-1" {
		t.Errorf("BranchTopic topic id = %q, want t-fork-1", topic.Id)
	}
	st := m.State()
	if st.TopicsStatus != history.Ready || len(st.Topics) != 2 || st.Topics[0].Id != "t-fork-1" {
		t.Errorf("topics after the refreshed branch = %+v status %q, want the reloaded list with t-fork-1",
			st.Topics, st.TopicsStatus)
	}

	reqs := trpcRequestsOf(stub, "topic.forkTopic")
	if len(reqs) != 2 {
		t.Fatalf("topic.forkTopic requests = %d, want 2 (401 then retry)", len(reqs))
	}
	if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
		reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
			reqs[0].Authorization, reqs[1].Authorization)
	}
	for i, req := range reqs {
		requireSuperJSONBody(t, req)
		input := decodeTRPCInput(t, req.Input)
		if input["id"] != "t-1" || input["messageId"] != "m-1" || len(input) != 2 {
			t.Errorf("request %d input = %v, want the same {id: t-1, messageId: m-1} retried", i, input)
		}
	}
	forms := stub.TokenForms()
	if len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token forms = %v, want one refresh_token grant", forms)
	}
	topicsReqs := trpcRequestsOf(stub, "topic.getTopics")
	if len(topicsReqs) != 1 {
		t.Fatalf("topic.getTopics requests = %d, want 1 (the branch's reload)", len(topicsReqs))
	}
	if topicsReqs[0].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("reload Authorization = %q, want the refreshed token %s",
			topicsReqs[0].Authorization, sessiontest.NewAccessToken)
	}
}

// TestManagerBranchTopicFailureLeavesState checks that a failed fork returns
// an error saying the conversation could not be branched with the server's
// answer, and leaves the conversations, the selection, the messages and the
// server as they were — and reloads nothing.
func TestManagerBranchTopicFailureLeavesState(t *testing.T) {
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
	stub.FailForkTopic(500, "the topic store is down")
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })
	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the selected topic's messages", func() bool {
		return m.State().MessagesStatus == history.Ready
	})

	_, err := m.BranchTopic("agt-1", "t-1", "m-2")
	if err == nil {
		t.Fatalf("BranchTopic error = nil, want the server's failure")
	}
	for _, want := range []string{"Could not branch the conversation", "HTTP 500", "the topic store is down"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("BranchTopic error = %q, want it to contain %q", err.Error(), want)
		}
	}
	st := m.State()
	if len(st.Topics) != 2 || st.Topics[0].Id != "t-1" || st.Topics[1].Id != "t-2" {
		t.Errorf("topics after the failed branch = %+v, want t-1 and t-2 kept", st.Topics)
	}
	if st.TopicsStatus != history.Ready {
		t.Errorf("topics status after the failed branch = %q, want ready", st.TopicsStatus)
	}
	if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "First chat" {
		t.Errorf("selection after the failed branch = %q / %q, want t-1 / First chat kept",
			st.SelectedTopicId, st.SelectedTopicTitle)
	}
	if st.MessagesStatus != history.Ready || len(st.Messages) != 2 {
		t.Errorf("messages after the failed branch = %+v status %q, want the two loaded messages kept",
			st.Messages, st.MessagesStatus)
	}
	if got := len(trpcRequestsOf(stub, "topic.forkTopic")); got != 1 {
		t.Errorf("topic.forkTopic requests = %d, want 1 (no retry of a 500)", got)
	}
	if got := len(trpcRequestsOf(stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests = %d, want 1 (no reload on a failed fork)", got)
	}
	if stored := stub.Topics("agt-1"); len(stored) != 2 || stored[0].Id != "t-1" {
		t.Errorf("server topics after the failed branch = %+v, want t-1 and t-2 kept", stored)
	}
	if stored := stub.Messages("t-1"); len(stored) != 2 {
		t.Errorf("server messages after the failed branch = %+v, want the two kept", stored)
	}
}
