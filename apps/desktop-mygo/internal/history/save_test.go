package history_test

import (
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestTitleFromText checks the title a new conversation takes from the
// first user message: the text's whitespace collapsed to single spaces and
// trimmed, cut to its first 50 runes, and "Untitled" when nothing is left.
func TestTitleFromText(t *testing.T) {
	long := strings.Repeat("ab", 40) // 80 runes
	cases := []struct {
		name string
		text string
		want string
	}{
		{"plain", "Hello there", "Hello there"},
		{"trimmed", "  Hello there  ", "Hello there"},
		{"whitespace collapsed", "Hello \t\n  there   world", "Hello there world"},
		{"empty", "", history.Untitled},
		{"whitespace only", "  \t\n ", history.Untitled},
		{"short stays whole", strings.Repeat("a", 50), strings.Repeat("a", 50)},
		{"cut at 50 runes", long, long[:50]},
		{"cut counts runes not bytes", strings.Repeat("é", 60), strings.Repeat("é", 50)},
		{"cut after collapsing", "  " + strings.Repeat("x ", 30), strings.Repeat("x ", 25)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := history.TitleFromText(tc.text); got != tc.want {
				t.Errorf("TitleFromText(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
	if got := []rune(history.TitleFromText(strings.Repeat("é", 60))); len(got) != history.TitleRunes {
		t.Errorf("cut title has %d runes, want %d", len(got), history.TitleRunes)
	}
}

// TestManagerCreateTopic checks topic.createTopic through the manager: the
// POST mutation path, the superjson input {title, agentId, model, provider},
// the Authorization header, the returned topic id (the mutation answers the
// id as a bare string) and the conversation the stub lists afterwards.
func TestManagerCreateTopic(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	id, err := m.CreateTopic("agt-1", "First question", "gpt-4o", "openai")
	if err != nil {
		t.Fatalf("CreateTopic: %v", err)
	}
	if id != "t-new-1" {
		t.Errorf("CreateTopic id = %q, want the server's t-new-1", id)
	}

	reqs := trpcRequestsOf(stub, "topic.createTopic")
	if len(reqs) != 1 {
		t.Fatalf("topic.createTopic requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "POST" {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/topic.createTopic" {
		t.Errorf("path = %q, want /trpc/lambda/topic.createTopic", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	requireSuperJSONBody(t, req)
	input := decodeTRPCInput(t, req.Input)
	for key, want := range map[string]any{
		"title":    "First question",
		"agentId":  "agt-1",
		"model":    "gpt-4o",
		"provider": "openai",
	} {
		if input[key] != want {
			t.Errorf("input %s = %v, want %v", key, input[key], want)
		}
	}
	if len(input) != 4 {
		t.Errorf("input = %v, want only {title, agentId, model, provider}", input)
	}

	topics := stub.Topics("agt-1")
	if len(topics) != 1 || topics[0].Id != "t-new-1" || topics[0].Title == nil || *topics[0].Title != "First question" {
		t.Errorf("server topics after create = %+v, want t-new-1 titled First question", topics)
	}
}

// TestManagerCreateMessage checks message.createMessage through the manager:
// the POST mutation path, the superjson input {role, content, agentId,
// topicId, model, provider} for the user and the assistant message, the
// Authorization header, and the messages the topic serves afterwards.
func TestManagerCreateMessage(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	user := history.CreateMessageParams{
		Role:     history.RoleUser,
		Content:  "Hello there",
		AgentId:  "agt-1",
		TopicId:  "t-1",
		Model:    "gpt-4o",
		Provider: "openai",
	}
	if err := m.CreateMessage(user); err != nil {
		t.Fatalf("CreateMessage(user): %v", err)
	}
	assistant := history.CreateMessageParams{
		Role:     history.RoleAssistant,
		Content:  "Hi! How can I help?",
		AgentId:  "agt-1",
		TopicId:  "t-1",
		Model:    "gpt-4o",
		Provider: "openai",
	}
	if err := m.CreateMessage(assistant); err != nil {
		t.Fatalf("CreateMessage(assistant): %v", err)
	}

	reqs := trpcRequestsOf(stub, "message.createMessage")
	if len(reqs) != 2 {
		t.Fatalf("message.createMessage requests = %d, want 2", len(reqs))
	}
	for i, req := range reqs {
		if req.Method != "POST" {
			t.Errorf("request %d method = %q, want POST", i, req.Method)
		}
		if req.Path != "/trpc/lambda/message.createMessage" {
			t.Errorf("request %d path = %q, want /trpc/lambda/message.createMessage", i, req.Path)
		}
		if req.Authorization != "Bearer "+sessiontest.AccessToken {
			t.Errorf("request %d Authorization = %q, want Bearer %s", i, req.Authorization, sessiontest.AccessToken)
		}
		requireSuperJSONBody(t, req)
	}
	want := []map[string]any{
		{
			"role": "user", "content": "Hello there", "agentId": "agt-1", "topicId": "t-1",
			"model": "gpt-4o", "provider": "openai",
		},
		{
			"role": "assistant", "content": "Hi! How can I help?", "agentId": "agt-1", "topicId": "t-1",
			"model": "gpt-4o", "provider": "openai",
		},
	}
	for i, req := range reqs {
		input := decodeTRPCInput(t, req.Input)
		if len(input) != len(want[i]) {
			t.Errorf("request %d input = %v, want %v", i, input, want[i])
		}
		for key, value := range want[i] {
			if input[key] != value {
				t.Errorf("request %d input %s = %v, want %v", i, key, input[key], value)
			}
		}
	}

	// The saved messages are the topic's history: message.getMessages
	// answers with them in order.
	m.LoadMessages("agt-1", "t-1", "Hello there")
	eventually(t, "the saved messages", func() bool { return m.State().MessagesStatus == history.Ready })
	msgs := m.State().Messages
	if len(msgs) != 2 || msgs[0].Role != history.RoleUser || msgs[0].Content != "Hello there" ||
		msgs[1].Role != history.RoleAssistant || msgs[1].Content != "Hi! How can I help?" {
		t.Errorf("loaded messages = %+v, want the saved user and assistant messages", msgs)
	}
}

// TestManagerSave401RefreshAndRetry checks that a 401 on either save
// mutation refreshes the access token once through the auth service and
// retries the same superjson input with the refreshed token.
func TestManagerSave401RefreshAndRetry(t *testing.T) {
	t.Run("topic.createTopic", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.RequireCreateTopicToken(sessiontest.NewAccessToken)
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		id, err := m.CreateTopic("agt-1", "Hello", "gpt-4o", "openai")
		if err != nil {
			t.Fatalf("CreateTopic after the 401 refresh: %v", err)
		}
		if id != "t-new-1" {
			t.Errorf("CreateTopic id = %q, want t-new-1", id)
		}
		reqs := trpcRequestsOf(stub, "topic.createTopic")
		if len(reqs) != 2 {
			t.Fatalf("topic.createTopic requests = %d, want 2 (401 then retry)", len(reqs))
		}
		if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
			reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
			t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
				reqs[0].Authorization, reqs[1].Authorization)
		}
		for i, req := range reqs {
			input := decodeTRPCInput(t, req.Input)
			if input["title"] != "Hello" || input["agentId"] != "agt-1" ||
				input["model"] != "gpt-4o" || input["provider"] != "openai" {
				t.Errorf("request %d input = %v, want the same createTopic input retried", i, input)
			}
		}
		if forms := stub.TokenForms(); len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
			t.Errorf("token forms = %v, want one refresh_token grant", forms)
		}
	})

	t.Run("message.createMessage", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.RequireCreateMessageToken(sessiontest.NewAccessToken)
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		err := m.CreateMessage(history.CreateMessageParams{
			Role:     history.RoleUser,
			Content:  "Hello",
			AgentId:  "agt-1",
			TopicId:  "t-1",
			Model:    "gpt-4o",
			Provider: "openai",
		})
		if err != nil {
			t.Fatalf("CreateMessage after the 401 refresh: %v", err)
		}
		reqs := trpcRequestsOf(stub, "message.createMessage")
		if len(reqs) != 2 {
			t.Fatalf("message.createMessage requests = %d, want 2 (401 then retry)", len(reqs))
		}
		if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
			reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
			t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
				reqs[0].Authorization, reqs[1].Authorization)
		}
		for i, req := range reqs {
			input := decodeTRPCInput(t, req.Input)
			if input["role"] != "user" || input["content"] != "Hello" || input["topicId"] != "t-1" {
				t.Errorf("request %d input = %v, want the same createMessage input retried", i, input)
			}
		}
		if forms := stub.TokenForms(); len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
			t.Errorf("token forms = %v, want one refresh_token grant", forms)
		}
	})
}

// TestManagerSaveFailures checks that a failed save returns an error naming
// the failure and the server's answer, that a 500 is not retried, and that
// saving while signed out sends nothing.
func TestManagerSaveFailures(t *testing.T) {
	t.Run("topic.createTopic", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.FailCreateTopic(500, "the topic store is down")
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		id, err := m.CreateTopic("agt-1", "Hello", "gpt-4o", "openai")
		if err == nil {
			t.Fatalf("CreateTopic error = nil, want the server's failure (id %q)", id)
		}
		for _, want := range []string{"Could not save the conversation", "HTTP 500", "the topic store is down"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("CreateTopic error = %q, want it to contain %q", err.Error(), want)
			}
		}
		if got := len(trpcRequestsOf(stub, "topic.createTopic")); got != 1 {
			t.Errorf("topic.createTopic requests = %d, want 1 (no retry of a 500)", got)
		}
	})

	t.Run("message.createMessage", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.FailCreateMessage(500, "the message store is down")
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		err := m.CreateMessage(history.CreateMessageParams{
			Role:     history.RoleAssistant,
			Content:  "Hello",
			AgentId:  "agt-1",
			TopicId:  "t-1",
			Model:    "gpt-4o",
			Provider: "openai",
		})
		if err == nil {
			t.Fatalf("CreateMessage error = nil, want the server's failure")
		}
		for _, want := range []string{"Could not save the conversation", "HTTP 500", "the message store is down"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("CreateMessage error = %q, want it to contain %q", err.Error(), want)
			}
		}
		if got := len(trpcRequestsOf(stub, "message.createMessage")); got != 1 {
			t.Errorf("message.createMessage requests = %d, want 1 (no retry of a 500)", got)
		}
	})

	t.Run("signed out", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		svc := newSignedIn(t, stub)
		// Signing out clears the stored tokens: the manager is no longer
		// signed in.
		if err := svc.SignOut(); err != nil {
			t.Fatalf("SignOut: %v", err)
		}
		m := history.New(svc)
		t.Cleanup(m.Close)

		if _, err := m.CreateTopic("agt-1", "Hello", "gpt-4o", "openai"); err == nil ||
			!strings.Contains(err.Error(), "Could not save the conversation") {
			t.Errorf("CreateTopic while signed out = %v, want a could-not-save error", err)
		}
		if err := m.CreateMessage(history.CreateMessageParams{Role: history.RoleUser, Content: "Hello"}); err == nil ||
			!strings.Contains(err.Error(), "Could not save the conversation") {
			t.Errorf("CreateMessage while signed out = %v, want a could-not-save error", err)
		}
		for _, r := range stub.TRPCRequests() {
			t.Errorf("a request was sent while signed out: %+v", r)
		}
	})
}
