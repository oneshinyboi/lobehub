package history_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// memStore is an in-memory auth.SecretStore for the history tests.
type memStore struct {
	mu     sync.Mutex
	tokens auth.Tokens
	stored bool
}

func (m *memStore) Load() (auth.Tokens, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.stored {
		return auth.Tokens{}, nil
	}
	return m.tokens, nil
}

func (m *memStore) Save(t auth.Tokens) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens, m.stored = t, true
	return nil
}

func (m *memStore) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens, m.stored = auth.Tokens{}, false
	return nil
}

func strptr(s string) *string { return &s }

// newSignedIn wires an auth service signed in from stored tokens to stub.
func newSignedIn(t *testing.T, stub *sessiontest.Server) *auth.Service {
	t.Helper()
	store := &memStore{}
	if err := store.Save(auth.Tokens{
		AccessToken:  sessiontest.AccessToken,
		RefreshToken: sessiontest.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), auth.ConfigFileName)
	if err := auth.SaveConfig(cfg, auth.Config{ServerURL: stub.URL()}); err != nil {
		t.Fatal(err)
	}
	svc := auth.New(auth.Options{
		ConfigPath:   cfg,
		Store:        store,
		Getenv:       func(string) string { return "" },
		OpenExternal: func(string) error { return nil },
	})
	t.Cleanup(svc.Close)
	svc.Load()
	return svc
}

// eventually waits until cond holds, failing after five seconds.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// trpcRequestFor returns the last recorded tRPC request for procedure.
func trpcRequestFor(t *testing.T, stub *sessiontest.Server, procedure string) sessiontest.TRPCRequest {
	t.Helper()
	reqs := stub.TRPCRequests()
	for i := len(reqs) - 1; i >= 0; i-- {
		if reqs[i].Procedure == procedure {
			return reqs[i]
		}
	}
	t.Fatalf("no tRPC request for %s; requests %+v", procedure, reqs)
	return sessiontest.TRPCRequest{}
}

// decodeTRPCInput decodes a recorded tRPC request input.
func decodeTRPCInput(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	if len(raw) == 0 {
		t.Fatalf("tRPC request has no decoded input")
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode tRPC input %s: %v", raw, err)
	}
	return out
}

// TestManagerLoadsTopicsFromServer checks topic.getTopics: the GET query
// path, the superjson input {agentId, pageSize: 50}, the Authorization
// header, server order and parsing (title, empty title and updatedAt Date).
func TestManagerLoadsTopicsFromServer(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1",
		sessiontest.Topic{Id: "t-b", Title: strptr("Writer")},
		sessiontest.Topic{Id: "t-a", Title: strptr("Researcher")},
		sessiontest.Topic{Id: "t-c"},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics to load", func() bool {
		return m.State().TopicsStatus == history.Ready
	})
	st := m.State()
	if len(st.Topics) != 3 {
		t.Fatalf("topics = %+v, want 3 in server order", st.Topics)
	}
	wantIds := []string{"t-b", "t-a", "t-c"}
	wantTitles := []string{"Writer", "Researcher", ""}
	for i, topic := range st.Topics {
		if topic.Id != wantIds[i] || topic.Title != wantTitles[i] {
			t.Errorf("topic %d = %+v, want id %q title %q", i, topic, wantIds[i], wantTitles[i])
		}
	}
	if updated := st.Topics[0].UpdatedAt; !updated.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("topic updatedAt = %s, want 2026-01-01T00:00:00Z", updated)
	}
	if got := history.TopicLabel(st.Topics[2]); got != "Untitled" {
		t.Errorf("TopicLabel of an empty title = %q, want Untitled", got)
	}

	req := trpcRequestFor(t, stub, "topic.getTopics")
	if req.Method != "GET" {
		t.Errorf("method = %q, want GET", req.Method)
	}
	if req.Path != "/trpc/lambda/topic.getTopics" {
		t.Errorf("path = %q, want /trpc/lambda/topic.getTopics", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	input := decodeTRPCInput(t, req.Input)
	if input["agentId"] != "agt-1" {
		t.Errorf("input agentId = %v, want agt-1", input["agentId"])
	}
	if input["pageSize"] != float64(history.TopicsPageSize) {
		t.Errorf("input pageSize = %v, want %d", input["pageSize"], history.TopicsPageSize)
	}
}

// TestManagerLoadsMessagesForTopic checks message.getMessages: the GET query
// path, the superjson input {topicId, agentId}, the Authorization header,
// parsing into server order, keeping only user and assistant messages.
func TestManagerLoadsMessagesForTopic(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetMessages("t-1",
		sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Hello")},
		sessiontest.Message{Id: "m-2", Role: "tool", Content: strptr("tool output")},
		sessiontest.Message{Id: "m-3", Role: "assistant", Content: strptr("Hi **there**")},
		sessiontest.Message{Id: "m-4", Role: "system", Content: strptr("system prompt")},
		sessiontest.Message{Id: "m-5", Role: "assistant", Content: strptr("Second")},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the messages to load", func() bool {
		return m.State().MessagesStatus == history.Ready
	})
	st := m.State()
	if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "First chat" {
		t.Errorf("selection = %q / %q, want t-1 / First chat", st.SelectedTopicId, st.SelectedTopicTitle)
	}
	if len(st.Messages) != 3 {
		t.Fatalf("messages = %+v, want 3 (user and assistant only)", st.Messages)
	}
	want := []struct{ Id, Role, Content string }{
		{"m-1", history.RoleUser, "Hello"},
		{"m-3", history.RoleAssistant, "Hi **there**"},
		{"m-5", history.RoleAssistant, "Second"},
	}
	for i, message := range st.Messages {
		if message.Id != want[i].Id || message.Role != want[i].Role || message.Content != want[i].Content {
			t.Errorf("message %d = %+v, want %+v", i, message, want[i])
		}
	}
	if created := st.Messages[0].CreatedAt; !created.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("message createdAt = %s, want 2026-01-01T00:00:00Z", created)
	}

	req := trpcRequestFor(t, stub, "message.getMessages")
	if req.Method != "GET" {
		t.Errorf("method = %q, want GET", req.Method)
	}
	if req.Path != "/trpc/lambda/message.getMessages" {
		t.Errorf("path = %q, want /trpc/lambda/message.getMessages", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	input := decodeTRPCInput(t, req.Input)
	if input["topicId"] != "t-1" {
		t.Errorf("input topicId = %v, want t-1", input["topicId"])
	}
	if input["agentId"] != "agt-1" {
		t.Errorf("input agentId = %v, want agt-1", input["agentId"])
	}
}

// TestManagerTopicsLoadingAndRetry checks the loading state and the error
// state with a retry of topic.getTopics.
func TestManagerTopicsLoadingAndRetry(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.HoldTopics()
	stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the loading state", func() bool {
		return m.State().TopicsStatus == history.Loading
	})
	if topics := m.State().Topics; len(topics) != 0 {
		t.Errorf("topics while loading = %+v, want none", topics)
	}
	stub.ReleaseTopics()
	eventually(t, "the topics after loading", func() bool {
		return m.State().TopicsStatus == history.Ready
	})

	// A failed load is the error state; loading again succeeds.
	stub.FailTopics(500, "the topic store is down")
	m.LoadTopics("agt-1")
	eventually(t, "the error state", func() bool {
		return m.State().TopicsStatus == history.Error
	})
	st := m.State()
	for _, want := range []string{"Could not load conversations", "HTTP 500", "the topic store is down"} {
		if !strings.Contains(st.TopicsError, want) {
			t.Errorf("TopicsError = %q, want it to contain %q", st.TopicsError, want)
		}
	}
	if len(st.Topics) != 0 {
		t.Errorf("topics on error = %+v, want none", st.Topics)
	}

	stub.FailTopics(0, "")
	m.LoadTopics("agt-1")
	eventually(t, "the topics after retry", func() bool {
		return m.State().TopicsStatus == history.Ready
	})
	if topics := m.State().Topics; len(topics) != 1 || topics[0].Id != "t-1" {
		t.Errorf("topics after retry = %+v, want t-1", topics)
	}
	if got := len(stub.TRPCRequests()); got != 3 {
		t.Errorf("topic.getTopics requests = %d, want 3", got)
	}
}

// TestManagerMessagesError checks the error state of message.getMessages.
func TestManagerMessagesError(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.FailMessages(404, "Topic not found")
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the message error state", func() bool {
		return m.State().MessagesStatus == history.Error
	})
	st := m.State()
	for _, want := range []string{"Could not load messages", "HTTP 404", "Topic not found"} {
		if !strings.Contains(st.MessagesError, want) {
			t.Errorf("MessagesError = %q, want it to contain %q", st.MessagesError, want)
		}
	}
	if len(st.Messages) != 0 {
		t.Errorf("messages on error = %+v, want none", st.Messages)
	}
	if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "First chat" {
		t.Errorf("selection on error = %q / %q, want the selected topic kept", st.SelectedTopicId, st.SelectedTopicTitle)
	}
}

// TestManager401RefreshesAndRetries checks that a 401 on either procedure
// refreshes the access token once through the auth service and retries with
// the new token.
func TestManager401RefreshesAndRetries(t *testing.T) {
	t.Run("topic.getTopics", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.RequireTopicsToken(sessiontest.NewAccessToken)
		stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		m.LoadTopics("agt-1")
		eventually(t, "the topics after the refresh", func() bool {
			return m.State().TopicsStatus == history.Ready
		})
		if topics := m.State().Topics; len(topics) != 1 || topics[0].Id != "t-1" {
			t.Errorf("topics = %+v, want t-1", topics)
		}
		reqs := stub.TRPCRequests()
		if len(reqs) != 2 {
			t.Fatalf("topic.getTopics requests = %d, want 2 (401 then retry)", len(reqs))
		}
		if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
			reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
			t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
				reqs[0].Authorization, reqs[1].Authorization)
		}
		if forms := stub.TokenForms(); len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
			t.Errorf("token forms = %v, want one refresh_token grant", forms)
		}
	})

	t.Run("message.getMessages", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.RequireMessagesToken(sessiontest.NewAccessToken)
		stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Hello")})
		svc := newSignedIn(t, stub)
		m := history.New(svc)
		t.Cleanup(m.Close)

		m.LoadMessages("agt-1", "t-1", "First chat")
		eventually(t, "the messages after the refresh", func() bool {
			return m.State().MessagesStatus == history.Ready
		})
		if messages := m.State().Messages; len(messages) != 1 || messages[0].Content != "Hello" {
			t.Errorf("messages = %+v, want Hello", messages)
		}
		reqs := stub.TRPCRequests()
		if len(reqs) != 2 {
			t.Fatalf("message.getMessages requests = %d, want 2 (401 then retry)", len(reqs))
		}
		if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
			reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
			t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
				reqs[0].Authorization, reqs[1].Authorization)
		}
	})
}

// TestManagerSignOutClearsHistory checks that signing out clears the loaded
// conversations, the selected topic and its messages.
func TestManagerSignOutClearsHistory(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
	stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Hello")})
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })
	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the messages", func() bool { return m.State().MessagesStatus == history.Ready })

	if err := svc.SignOut(); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	eventually(t, "the history to clear on sign out", func() bool {
		st := m.State()
		return st.TopicsStatus == history.Idle && st.MessagesStatus == history.Idle &&
			len(st.Topics) == 0 && len(st.Messages) == 0 && st.SelectedTopicId == ""
	})
	st := m.State()
	if st.TopicsError != "" || st.MessagesError != "" || st.SelectedTopicTitle != "" {
		t.Errorf("state after sign out = %+v, want cleared", st)
	}
}

// TestManagerNewChatKeepsTopics checks that NewChat clears the selected
// topic and its messages while keeping the conversations list.
func TestManagerNewChatKeepsTopics(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
	stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Hello")})
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadTopics("agt-1")
	eventually(t, "the topics", func() bool { return m.State().TopicsStatus == history.Ready })
	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the messages", func() bool { return m.State().MessagesStatus == history.Ready })

	m.NewChat()
	eventually(t, "the selection to clear", func() bool {
		return m.State().SelectedTopicId == "" && m.State().MessagesStatus == history.Idle
	})
	st := m.State()
	if len(st.Messages) != 0 {
		t.Errorf("messages after NewChat = %+v, want none", st.Messages)
	}
	if len(st.Topics) != 1 || st.Topics[0].Id != "t-1" {
		t.Errorf("topics after NewChat = %+v, want the conversations kept", st.Topics)
	}
}
