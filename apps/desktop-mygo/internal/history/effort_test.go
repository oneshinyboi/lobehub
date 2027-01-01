package history_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestManagerLoadsTopicReasoningEffort checks that a conversation's saved
// reasoning-effort pin comes back from topic.getTopics metadata
// (metadata.reasoningConfig.reasoningEffort) into Topic.ReasoningEffort, and
// a conversation without one parses it empty.
func TestManagerLoadsTopicReasoningEffort(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{
			Id: "t-1", Title: strptr("Pinned effort"),
			Model: strptr("claude-fable-5"), Provider: strptr("anthropic"), ReasoningEffort: "max",
		},
		sessiontest.Topic{Id: "t-2", Title: strptr("No pin")},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics to load", func() bool { return m.State().TopicsStatus == history.Ready })
	st := m.State()
	if len(st.Topics) != 2 {
		t.Fatalf("topics = %+v, want 2", st.Topics)
	}
	if st.Topics[0].ReasoningEffort != "max" {
		t.Errorf("topic t-1 reasoning effort = %q, want max", st.Topics[0].ReasoningEffort)
	}
	if st.Topics[1].ReasoningEffort != "" {
		t.Errorf("topic t-2 reasoning effort = %q, want empty when the metadata has none", st.Topics[1].ReasoningEffort)
	}
}

// TestManagerSetTopicReasoningEffort checks topic.updateTopicMetadata through
// the manager: the POST mutation path, the superjson input {id, metadata:
// {reasoningConfig: {reasoningEffort}}} with nothing else, the Authorization
// header, the loaded conversation carrying the new effort while the others
// stay as they were, and the server's stored conversation updated. A failed
// mutation returns an error and leaves the conversation as it was.
func TestManagerSetTopicReasoningEffort(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-1", Title: strptr("First chat"), ReasoningEffort: "high"},
		sessiontest.Topic{Id: "t-2", Title: strptr("Second chat"), ReasoningEffort: "low"},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })

	published := false
	unsub := m.Subscribe(func(st history.State) {
		if len(st.Topics) == 2 && st.Topics[0].Id == "t-1" && st.Topics[0].ReasoningEffort == "xhigh" {
			published = true
		}
	})
	if err := m.SetTopicReasoningEffort("t-1", "xhigh"); err != nil {
		unsub()
		t.Fatalf("SetTopicReasoningEffort: %v", err)
	}
	unsub()
	if !published {
		t.Errorf("SetTopicReasoningEffort published no state with t-1 carrying xhigh")
	}

	st := m.State()
	if len(st.Topics) != 2 {
		t.Fatalf("topics after SetTopicReasoningEffort = %+v, want 2", st.Topics)
	}
	if st.Topics[0].ReasoningEffort != "xhigh" || st.Topics[1].ReasoningEffort != "low" {
		t.Errorf("topics after SetTopicReasoningEffort = %q and %q, want xhigh and low kept",
			st.Topics[0].ReasoningEffort, st.Topics[1].ReasoningEffort)
	}

	reqs := trpcRequestsOf(stub, "topic.updateTopicMetadata")
	if len(reqs) != 1 {
		t.Fatalf("topic.updateTopicMetadata requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "POST" {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/topic.updateTopicMetadata" {
		t.Errorf("path = %q, want /trpc/lambda/topic.updateTopicMetadata", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	requireSuperJSONBody(t, req)
	input := decodeTRPCInput(t, req.Input)
	if input["id"] != "t-1" {
		t.Errorf("input id = %v, want t-1", input["id"])
	}
	metadata, _ := input["metadata"].(map[string]any)
	reasoningConfig, _ := metadata["reasoningConfig"].(map[string]any)
	if reasoningConfig["reasoningEffort"] != "xhigh" {
		t.Errorf("input metadata = %v, want reasoningConfig.reasoningEffort xhigh", metadata)
	}
	if len(input) != 2 || len(metadata) != 1 || len(reasoningConfig) != 1 {
		t.Errorf("input = %v, want only id and metadata.reasoningConfig.reasoningEffort", input)
	}

	stored := stub.Topics("agt-1")
	if len(stored) != 2 || stored[0].ReasoningEffort != "xhigh" || stored[1].ReasoningEffort != "low" {
		t.Errorf("server topics after SetTopicReasoningEffort = %+v, want t-1 xhigh and t-2 low kept", stored)
	}

	// A failed mutation returns an error and leaves the conversation as it
	// was.
	stub.FailUpdateTopicMetadata(500, "the server is down")
	err := m.SetTopicReasoningEffort("t-1", "max")
	if err == nil {
		t.Fatalf("SetTopicReasoningEffort with the server failing = nil, want an error")
	}
	if !strings.Contains(err.Error(), "Could not update the reasoning effort") {
		t.Errorf("error = %q, want it to say the reasoning effort could not be updated", err)
	}
	if got := m.State().Topics[0].ReasoningEffort; got != "xhigh" {
		t.Errorf("t-1 reasoning effort after the failed save = %q, want xhigh kept", got)
	}
}

// TestManagerSetAgentReasoningEffort checks agent.updateAgentConfig through
// the manager: the POST mutation path, the superjson input {agentId, value:
// {chatConfig: {reasoningEffort}}} with nothing else, the Authorization
// header, the server's stored agent chatConfig updated (keeping its other
// fields), and a failed mutation returning an error.
func TestManagerSetAgentReasoningEffort(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetAgents(sessiontest.Agent{
		Id:         "agt-1",
		ChatConfig: map[string]any{"enableReasoning": true},
	})
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	if err := m.SetAgentReasoningEffort("agt-1", "max"); err != nil {
		t.Fatalf("SetAgentReasoningEffort: %v", err)
	}

	reqs := trpcRequestsOf(stub, "agent.updateAgentConfig")
	if len(reqs) != 1 {
		t.Fatalf("agent.updateAgentConfig requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "POST" {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/agent.updateAgentConfig" {
		t.Errorf("path = %q, want /trpc/lambda/agent.updateAgentConfig", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	requireSuperJSONBody(t, req)
	input := decodeTRPCInput(t, req.Input)
	if input["agentId"] != "agt-1" {
		t.Errorf("input agentId = %v, want agt-1", input["agentId"])
	}
	value, _ := input["value"].(map[string]any)
	chatConfig, _ := value["chatConfig"].(map[string]any)
	if chatConfig["reasoningEffort"] != "max" {
		t.Errorf("input value = %v, want chatConfig.reasoningEffort max", value)
	}
	if len(input) != 2 || len(value) != 1 || len(chatConfig) != 1 {
		t.Errorf("input = %v, want only agentId and value.chatConfig.reasoningEffort", input)
	}

	agents := stub.Agents()
	if len(agents) != 1 || agents[0].ChatConfig["reasoningEffort"] != "max" || agents[0].ChatConfig["enableReasoning"] != true {
		t.Errorf("server agent chatConfig after SetAgentReasoningEffort = %+v, want reasoningEffort max with enableReasoning kept",
			agents[0].ChatConfig)
	}

	// A failed mutation returns an error.
	stub.FailUpdateAgentConfig(500, "the server is down")
	err := m.SetAgentReasoningEffort("agt-1", "low")
	if err == nil {
		t.Fatalf("SetAgentReasoningEffort with the server failing = nil, want an error")
	}
	if !strings.Contains(err.Error(), "Could not update the reasoning effort") {
		t.Errorf("error = %q, want it to say the reasoning effort could not be updated", err)
	}
	if got := stub.Agents()[0].ChatConfig["reasoningEffort"]; got != "max" {
		t.Errorf("server agent reasoningEffort after the failed save = %v, want max kept", got)
	}
}

// TestManagerReasoningEffortSignedOut checks the two effort saves refuse
// while signed out.
func TestManagerReasoningEffortSignedOut(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	m := history.New(nil)
	t.Cleanup(m.Close)
	if err := m.SetTopicReasoningEffort("t-1", "max"); !errors.Is(err, auth.ErrSignedOut) {
		t.Errorf("SetTopicReasoningEffort signed out = %v, want auth.ErrSignedOut", err)
	}
	if err := m.SetAgentReasoningEffort("agt-1", "max"); !errors.Is(err, auth.ErrSignedOut) {
		t.Errorf("SetAgentReasoningEffort signed out = %v, want auth.ErrSignedOut", err)
	}
}
