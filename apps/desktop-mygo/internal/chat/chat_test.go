package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// memStore is an in-memory auth.SecretStore for the chat tests.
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

// chatCall is one request the test server's chat route received.
type chatCall struct {
	Method        string
	Path          string
	ContentType   string
	Authorization string
	Body          []byte
}

// fixture is a chat service signed in to an in-process LobeHub server.
type fixture struct {
	t   *testing.T
	srv *httptest.Server
	svc *auth.Service

	mu    sync.Mutex
	calls []chatCall
	forms []url.Values
}

// newFixture returns a chat fixture signed in on the test server, whose chat
// route is answered by respond (n is the number of the request, from 1).
func newFixture(t *testing.T, respond func(w http.ResponseWriter, r *http.Request, n int)) *fixture {
	t.Helper()
	f := &fixture{t: t}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/oidc/token":
			if err := r.ParseForm(); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f.mu.Lock()
			f.forms = append(f.forms, r.PostForm)
			f.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token":  "access-2",
				"refresh_token": "refresh-2",
				"expires_in":    3600,
			})
		case strings.HasPrefix(r.URL.Path, "/webapi/chat/"):
			body, _ := io.ReadAll(r.Body)
			f.mu.Lock()
			f.calls = append(f.calls, chatCall{
				Method:        r.Method,
				Path:          r.URL.Path,
				ContentType:   r.Header.Get("Content-Type"),
				Authorization: r.Header.Get("Authorization"),
				Body:          body,
			})
			n := len(f.calls)
			f.mu.Unlock()
			respond(w, r, n)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.srv.Close)

	store := &memStore{}
	if err := store.Save(auth.Tokens{
		AccessToken:  "access-1",
		RefreshToken: "refresh-1",
		ExpiresAt:    time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(t.TempDir(), auth.ConfigFileName)
	if err := auth.SaveConfig(cfgPath, auth.Config{ServerURL: f.srv.URL}); err != nil {
		t.Fatal(err)
	}
	svc := auth.New(auth.Options{
		ConfigPath:   cfgPath,
		Store:        store,
		Getenv:       func(string) string { return "" },
		OpenExternal: func(string) error { return nil },
	})
	t.Cleanup(svc.Close)
	svc.Load()
	f.svc = svc
	return f
}

func (f *fixture) chatCalls() []chatCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]chatCall(nil), f.calls...)
}

func (f *fixture) tokenForms() []url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]url.Values(nil), f.forms...)
}

// testAgent is an agent with a provider, a model and a system role.
func testAgent() Agent {
	return Agent{Provider: "openai", Model: "gpt-4o", SystemRole: "You are helpful."}
}

// sse writes one SSE data line and flushes.
func sse(w http.ResponseWriter, line string) {
	fmt.Fprintf(w, "%s\n\n", line)
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
}

// TestSendPostsRequestAndStreamsChunks checks the request the send posts:
// the chat path with the agent's provider, the Authorization Bearer header
// and the Content-Type, and the JSON body with the model, provider, the
// system message from the SystemRole, the prior conversation and the new
// user message, temperature 1 and stream true. The reply's chunks are
// assembled in order, empty deltas and unknown fields are ignored, and the
// stream stops at [DONE].
func TestSendPostsRequestAndStreamsChunks(t *testing.T) {
	f := newFixture(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		for _, line := range []string{
			`data: {"id":"c1","choices":[{"index":0,"delta":{"role":"assistant"}}],"unknown":"ignored"}`,
			`data: {"choices":[{"delta":{"content":"Hel"}}]}`,
			`data: {"choices":[{"delta":{"content":""}}]}`,
			`data: {"choices":[{"delta":{"content":"lo, "}}]}`,
			`data: {"choices":[{"delta":{"content":"**world**"}}]}`,
			`data: [DONE]`,
			`data: {"choices":[{"delta":{"content":"after done"}}]}`,
		} {
			sse(w, line)
		}
	})

	var got []string
	history := []Message{
		{Role: RoleUser, Content: "Hi"},
		{Role: RoleAssistant, Content: "Hello!"},
	}
	err := New(f.svc).Send(context.Background(), testAgent(), history, "How are you?", func(delta string) {
		got = append(got, delta)
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	want := []string{"Hel", "lo, ", "**world**"}
	if !slices.Equal(got, want) {
		t.Errorf("deltas = %q, want %q", got, want)
	}

	calls := f.chatCalls()
	if len(calls) != 1 {
		t.Fatalf("chat requests = %d, want 1", len(calls))
	}
	call := calls[0]
	if call.Method != http.MethodPost {
		t.Errorf("method = %q, want POST", call.Method)
	}
	if call.Path != "/webapi/chat/openai" {
		t.Errorf("path = %q, want /webapi/chat/openai", call.Path)
	}
	if call.ContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", call.ContentType)
	}
	if call.Authorization != "Bearer access-1" {
		t.Errorf("Authorization = %q, want Bearer access-1", call.Authorization)
	}

	var body struct {
		Model       string    `json:"model"`
		Provider    string    `json:"provider"`
		Messages    []Message `json:"messages"`
		Temperature float64   `json:"temperature"`
		Stream      bool      `json:"stream"`
	}
	if err := json.Unmarshal(call.Body, &body); err != nil {
		t.Fatalf("decode body: %v; body %s", err, call.Body)
	}
	if body.Model != "gpt-4o" || body.Provider != "openai" {
		t.Errorf("model/provider = %q/%q, want gpt-4o/openai", body.Model, body.Provider)
	}
	if body.Temperature != 1 {
		t.Errorf("temperature = %v, want 1", body.Temperature)
	}
	if !body.Stream {
		t.Error("stream = false, want true")
	}
	wantMessages := []Message{
		{Role: RoleSystem, Content: "You are helpful."},
		{Role: RoleUser, Content: "Hi"},
		{Role: RoleAssistant, Content: "Hello!"},
		{Role: RoleUser, Content: "How are you?"},
	}
	if !slices.Equal(body.Messages, wantMessages) {
		t.Errorf("messages = %+v, want %+v", body.Messages, wantMessages)
	}
	// The raw JSON keeps the literal temperature 1 and stream true fields.
	var raw map[string]any
	if err := json.Unmarshal(call.Body, &raw); err != nil {
		t.Fatalf("decode raw body: %v", err)
	}
	if raw["temperature"] != float64(1) || raw["stream"] != true {
		t.Errorf("raw temperature/stream = %v/%v, want 1/true", raw["temperature"], raw["stream"])
	}
}

// TestSendWithoutSystemRole checks that an agent with no SystemRole sends no
// system message: the conversation starts with the prior messages and the
// new user message.
func TestSendWithoutSystemRole(t *testing.T) {
	f := newFixture(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "text/event-stream")
		sse(w, `data: {"choices":[{"delta":{"content":"ok"}}]}`)
		sse(w, `data: [DONE]`)
	})
	agent := Agent{Provider: "anthropic", Model: "claude-sonnet-4"}
	if err := New(f.svc).Send(context.Background(), agent, nil, "Hi", nil); err != nil {
		t.Fatalf("Send: %v", err)
	}
	calls := f.chatCalls()
	if len(calls) != 1 {
		t.Fatalf("chat requests = %d, want 1", len(calls))
	}
	if calls[0].Path != "/webapi/chat/anthropic" {
		t.Errorf("path = %q, want /webapi/chat/anthropic", calls[0].Path)
	}
	var body struct {
		Messages []Message `json:"messages"`
	}
	if err := json.Unmarshal(calls[0].Body, &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	want := []Message{{Role: RoleUser, Content: "Hi"}}
	if !slices.Equal(body.Messages, want) {
		t.Errorf("messages = %+v, want %+v (no system message)", body.Messages, want)
	}
}

// TestSendReadsLobeHubSSEProtocol checks the server's own SSE events: text
// events carry a JSON string delta, and the stream ends at the end of the
// body with no [DONE]; data, usage and stop events are ignored.
func TestSendReadsLobeHubSSEProtocol(t *testing.T) {
	f := newFixture(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		lines := []string{
			"id: m1\nevent: data\ndata: {\"id\":\"m1\",\"role\":\"assistant\",\"type\":\"message\"}",
			"id: m1\nevent: text\ndata: \"Here is \"",
			"id: m1\nevent: text\ndata: \"**bold**\"",
			"id: m1\nevent: usage\ndata: {\"totalTokens\":5}",
			"id: m1\nevent: stop\ndata: \"message_stop\"",
		}
		for _, l := range lines {
			fmt.Fprintf(w, "%s\n\n", l)
		}
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
	})
	var got []string
	err := New(f.svc).Send(context.Background(), testAgent(), nil, "Hi", func(delta string) {
		got = append(got, delta)
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	want := []string{"Here is ", "**bold**"}
	if !slices.Equal(got, want) {
		t.Errorf("deltas = %q, want %q", got, want)
	}
}

// TestSendStreamError checks that a stream error surfaces as an error: an
// error event, an in-stream error chunk and a malformed data line. The text
// already received stays with the caller.
func TestSendStreamError(t *testing.T) {
	tests := []struct {
		name    string
		events  []string
		wantMsg string
	}{
		{
			name: "error event",
			events: []string{
				`data: {"choices":[{"delta":{"content":"part"}}]}`,
				"event: error\ndata: {\"message\":\"upstream exploded\",\"type\":\"ProviderBizError\"}",
			},
			wantMsg: "upstream exploded",
		},
		{
			name: "error in chunk",
			events: []string{
				`data: {"error":{"message":"rate limited"}}`,
			},
			wantMsg: "rate limited",
		},
		{
			name: "malformed data",
			events: []string{
				`data: not json`,
			},
			wantMsg: "invalid streaming response",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, func(w http.ResponseWriter, r *http.Request, n int) {
				w.Header().Set("Content-Type", "text/event-stream")
				for _, e := range tc.events {
					fmt.Fprintf(w, "%s\n\n", e)
				}
			})
			var got []string
			err := New(f.svc).Send(context.Background(), testAgent(), nil, "Hi", func(delta string) {
				got = append(got, delta)
			})
			if err == nil {
				t.Fatalf("Send error = nil, want a stream error")
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Errorf("error = %q, want it to contain %q", err, tc.wantMsg)
			}
			if tc.name == "error event" && !slices.Equal(got, []string{"part"}) {
				t.Errorf("deltas before the error = %q, want [part]", got)
			}
		})
	}
}

// TestSendNon2xxError checks that a non-2xx answer surfaces the HTTP status,
// the errorType and the error.message of the JSON error body, and delivers no
// text.
func TestSendNon2xxError(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   []string
	}{
		{
			name:   "error.message and errorType",
			status: http.StatusInternalServerError,
			body:   `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`,
			want:   []string{"HTTP 500", "ProviderBizError", "the provider is down"},
		},
		{
			name:   "body.message",
			status: http.StatusBadRequest,
			body:   `{"errorType":"InvalidRequestFormat","body":{"message":"bad payload"}}`,
			want:   []string{"HTTP 400", "InvalidRequestFormat", "bad payload"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, func(w http.ResponseWriter, r *http.Request, n int) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			var got []string
			err := New(f.svc).Send(context.Background(), testAgent(), nil, "Hi", func(delta string) {
				got = append(got, delta)
			})
			if err == nil {
				t.Fatal("Send error = nil, want a non-2xx error")
			}
			var chatErr *Error
			if !errors.As(err, &chatErr) {
				t.Fatalf("error type = %T, want *chat.Error", err)
			}
			if chatErr.Status != tc.status {
				t.Errorf("status = %d, want %d", chatErr.Status, tc.status)
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to contain %q", err, want)
				}
			}
			if len(got) != 0 {
				t.Errorf("deltas on a non-2xx answer = %q, want none", got)
			}
		})
	}
}

// TestSend401RefreshesAndRetries checks that a 401 answer refreshes the
// access token once through the auth service and retries the request with
// the new token, and that the reply streams.
func TestSend401RefreshesAndRetries(t *testing.T) {
	f := newFixture(t, func(w http.ResponseWriter, r *http.Request, n int) {
		if r.Header.Get("Authorization") != "Bearer access-2" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"errorType":"Unauthorized","error":{"message":"the access token was refused"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		sse(w, `data: {"choices":[{"delta":{"content":"after refresh"}}]}`)
		sse(w, `data: [DONE]`)
	})
	var got []string
	err := New(f.svc).Send(context.Background(), testAgent(), nil, "Hi", func(delta string) {
		got = append(got, delta)
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if !slices.Equal(got, []string{"after refresh"}) {
		t.Errorf("deltas = %q, want [after refresh]", got)
	}
	calls := f.chatCalls()
	if len(calls) != 2 {
		t.Fatalf("chat requests = %d, want 2 (401 then retry)", len(calls))
	}
	if calls[0].Authorization != "Bearer access-1" || calls[1].Authorization != "Bearer access-2" {
		t.Errorf("Authorization headers = %q then %q, want Bearer access-1 then Bearer access-2",
			calls[0].Authorization, calls[1].Authorization)
	}
	forms := f.tokenForms()
	if len(forms) != 1 {
		t.Fatalf("token endpoint calls = %d, want one refresh", len(forms))
	}
	if forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token grant_type = %q, want refresh_token", forms[0].Get("grant_type"))
	}
}

// TestSend401RetriesOnce checks that a 401 that stays after the refresh is
// reported after one retry, with no loop.
func TestSend401RetriesOnce(t *testing.T) {
	f := newFixture(t, func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"errorType":"Unauthorized","error":{"message":"still refused"}}`)
	})
	err := New(f.svc).Send(context.Background(), testAgent(), nil, "Hi", nil)
	if err == nil {
		t.Fatal("Send error = nil, want the 401 error")
	}
	if !strings.Contains(err.Error(), "HTTP 401") || !strings.Contains(err.Error(), "still refused") {
		t.Errorf("error = %q, want HTTP 401 and still refused", err)
	}
	if calls := f.chatCalls(); len(calls) != 2 {
		t.Errorf("chat requests = %d, want 2 (one retry)", len(calls))
	}
	if forms := f.tokenForms(); len(forms) != 1 {
		t.Errorf("token endpoint calls = %d, want 1", len(forms))
	}
}

// TestSendSignedOut checks that a signed-out app sends no request.
func TestSendSignedOut(t *testing.T) {
	f := newFixture(t, func(w http.ResponseWriter, r *http.Request, n int) {
		t.Error("chat route called while signed out")
	})
	if err := f.svc.SignOut(); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	err := New(f.svc).Send(context.Background(), testAgent(), nil, "Hi", nil)
	if !errors.Is(err, auth.ErrSignedOut) {
		t.Errorf("error = %v, want auth.ErrSignedOut", err)
	}
	if calls := f.chatCalls(); len(calls) != 0 {
		t.Errorf("chat requests = %d, want 0 while signed out", len(calls))
	}
}

// TestSendNoModelConfigured checks that an agent without a Provider or a
// Model sends no request.
func TestSendNoModelConfigured(t *testing.T) {
	f := newFixture(t, func(w http.ResponseWriter, r *http.Request, n int) {
		t.Error("chat route called for an unconfigured agent")
	})
	for _, agent := range []Agent{
		{Provider: "openai"},
		{Model: "gpt-4o"},
		{},
	} {
		err := New(f.svc).Send(context.Background(), agent, nil, "Hi", nil)
		if err == nil || !strings.Contains(err.Error(), "no model configured") {
			t.Errorf("Send(%+v) error = %v, want no model configured", agent, err)
		}
	}
	if calls := f.chatCalls(); len(calls) != 0 {
		t.Errorf("chat requests = %d, want 0 for an unconfigured agent", len(calls))
	}
}
