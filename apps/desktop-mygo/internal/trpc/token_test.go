package trpc_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/trpc"
)

// tokenSource is a fake TokenSource: it hands out token (a refresh moves to
// next when one is set) and counts the refreshes.
type tokenSource struct {
	mu          sync.Mutex
	token       string
	next        string
	accessErr   error
	refreshErr  error
	accessCalls int
	refreshes   int
}

func (s *tokenSource) AccessToken(context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accessCalls++
	if s.accessErr != nil {
		return "", s.accessErr
	}
	return s.token, nil
}

func (s *tokenSource) Refresh(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshes++
	if s.refreshErr != nil {
		return s.refreshErr
	}
	if s.next != "" {
		s.token = s.next
		s.next = ""
	}
	return nil
}

func (s *tokenSource) counts() (access, refreshes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.accessCalls, s.refreshes
}

// inputEnvelope decodes the superjson envelope of a query's input parameter
// into its json payload.
func inputEnvelope(t *testing.T, raw string) map[string]any {
	t.Helper()
	if raw == "" {
		t.Fatal("query has no input parameter")
	}
	var envelope struct {
		JSON map[string]any `json:"json"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("query input is not a superjson envelope: %v\n%s", err, raw)
	}
	return envelope.JSON
}

// TestClientSendsBearerAndEncodesTopicGetTopics checks the topic.getTopics
// query path: GET under /trpc/lambda, the superjson-encoded input
// {agentId, pageSize: 50}, the Authorization: Bearer header from the token
// source, and the decoded {items, total} result with its superjson Dates.
func TestClientSendsBearerAndEncodesTopicGetTopics(t *testing.T) {
	requests := make(chan capturedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- captureRequest(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"result":{"data":{"json":{"items":[{"id":"t-1","title":"First chat","updatedAt":"2026-01-01T00:00:00.000Z"},{"id":"t-2","title":null,"updatedAt":"2026-01-02T03:04:05.000Z"}],"total":2},"meta":{"values":{"items.0.updatedAt":["Date"],"items.1.updatedAt":["Date"]},"v":1}}}}`)
	}))
	defer server.Close()

	source := &tokenSource{token: "token-1"}
	client := trpc.NewClient(server.URL, trpc.WithTokenSource(source))
	result, err := client.Call(context.Background(), "topic.getTopics", struct {
		AgentId  string `json:"agentId"`
		PageSize int    `json:"pageSize"`
	}{AgentId: "agt-1", PageSize: 50})
	if err != nil {
		t.Fatalf("Call: %v", err)
	}

	request := <-requests
	if request.method != http.MethodGet {
		t.Errorf("method = %q, want GET", request.method)
	}
	if request.path != "/trpc/lambda/topic.getTopics" {
		t.Errorf("path = %q, want /trpc/lambda/topic.getTopics", request.path)
	}
	if got := request.header.Get("Authorization"); got != "Bearer token-1" {
		t.Errorf("Authorization = %q, want Bearer token-1", got)
	}
	input := inputEnvelope(t, request.query.Get("input"))
	if input["agentId"] != "agt-1" {
		t.Errorf("input agentId = %v, want agt-1", input["agentId"])
	}
	if input["pageSize"] != float64(50) {
		t.Errorf("input pageSize = %v, want 50", input["pageSize"])
	}
	if _, hasMeta := input["meta"]; hasMeta {
		t.Errorf("input has unexpected meta: %v", input["meta"])
	}

	resultMap, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("result has type %T, want map[string]any", result)
	}
	items, ok := resultMap["items"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("result items = %#v, want 2 items", resultMap["items"])
	}
	first, _ := items[0].(map[string]any)
	if first["id"] != "t-1" || first["title"] != "First chat" {
		t.Errorf("first item = %#v, want t-1 / First chat", first)
	}
	if updatedAt, ok := first["updatedAt"].(time.Time); !ok || !updatedAt.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("first updatedAt = %#v, want 2026-01-01T00:00:00Z", first["updatedAt"])
	}
	second, _ := items[1].(map[string]any)
	if second["title"] != nil {
		t.Errorf("second title = %v, want nil", second["title"])
	}
	if got := resultMap["total"]; got != float64(2) {
		t.Errorf("total = %v, want 2", got)
	}
	if access, refreshes := source.counts(); access != 1 || refreshes != 0 {
		t.Errorf("token source access/refresh = %d/%d, want 1/0", access, refreshes)
	}
}

// TestClientSendsBearerAndEncodesMessageGetMessages checks the
// message.getMessages query path: GET under /trpc/lambda, the
// superjson-encoded input {topicId, agentId}, the Authorization header, and
// the decoded messages array with its superjson Dates.
func TestClientSendsBearerAndEncodesMessageGetMessages(t *testing.T) {
	requests := make(chan capturedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- captureRequest(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"result":{"data":{"json":[{"id":"m-1","role":"user","content":"Hello","createdAt":"2026-01-01T00:00:00.000Z"},{"id":"m-2","role":"assistant","content":"Hi **there**","createdAt":"2026-01-01T00:00:01.000Z"}],"meta":{"values":{"0.createdAt":["Date"],"1.createdAt":["Date"]},"v":1}}}}`)
	}))
	defer server.Close()

	source := &tokenSource{token: "token-1"}
	client := trpc.NewClient(server.URL, trpc.WithTokenSource(source))
	result, err := client.Call(context.Background(), "message.getMessages", struct {
		TopicId string `json:"topicId"`
		AgentId string `json:"agentId"`
	}{TopicId: "t-1", AgentId: "agt-1"})
	if err != nil {
		t.Fatalf("Call: %v", err)
	}

	request := <-requests
	if request.method != http.MethodGet {
		t.Errorf("method = %q, want GET", request.method)
	}
	if request.path != "/trpc/lambda/message.getMessages" {
		t.Errorf("path = %q, want /trpc/lambda/message.getMessages", request.path)
	}
	if got := request.header.Get("Authorization"); got != "Bearer token-1" {
		t.Errorf("Authorization = %q, want Bearer token-1", got)
	}
	input := inputEnvelope(t, request.query.Get("input"))
	if input["topicId"] != "t-1" {
		t.Errorf("input topicId = %v, want t-1", input["topicId"])
	}
	if input["agentId"] != "agt-1" {
		t.Errorf("input agentId = %v, want agt-1", input["agentId"])
	}

	messages, ok := result.([]any)
	if !ok || len(messages) != 2 {
		t.Fatalf("result = %#v, want 2 messages", result)
	}
	first, _ := messages[0].(map[string]any)
	if first["id"] != "m-1" || first["role"] != "user" || first["content"] != "Hello" {
		t.Errorf("first message = %#v, want m-1 user Hello", first)
	}
	createdAt, ok := first["createdAt"].(time.Time)
	if !ok || !createdAt.Equal(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("first createdAt = %#v, want 2026-01-01T00:00:00Z", first["createdAt"])
	}
	second, _ := messages[1].(map[string]any)
	if second["role"] != "assistant" || second["content"] != "Hi **there**" {
		t.Errorf("second message = %#v, want assistant markdown", second)
	}
}

// TestClient401RefreshesOnceAndRetries checks that a 401 answer refreshes
// the token once through the source and retries the call with the refreshed
// token.
func TestClient401RefreshesOnceAndRetries(t *testing.T) {
	var mu sync.Mutex
	var auths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auths = append(auths, r.Header.Get("Authorization"))
		n := len(auths)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"json":{"message":"the access token was refused","code":-32001,"data":{"code":"UNAUTHORIZED","httpStatus":401,"path":"topic.getTopics"}}}}`)
			return
		}
		_, _ = io.WriteString(w, `{"result":{"data":{"json":{"items":[],"total":0}}}}`)
	}))
	defer server.Close()

	source := &tokenSource{token: "token-1", next: "token-2"}
	client := trpc.NewClient(server.URL, trpc.WithTokenSource(source))
	result, err := client.Call(context.Background(), "topic.getTopics", struct {
		AgentId  string `json:"agentId"`
		PageSize int    `json:"pageSize"`
	}{AgentId: "agt-1", PageSize: 50})
	if err != nil {
		t.Fatalf("Call after 401: %v", err)
	}
	if resultMap, ok := result.(map[string]any); !ok || resultMap["total"] != float64(0) {
		t.Errorf("result = %#v, want empty list", result)
	}
	mu.Lock()
	got := append([]string(nil), auths...)
	mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("requests = %d, want 2 (401 then retry)", len(got))
	}
	if got[0] != "Bearer token-1" || got[1] != "Bearer token-2" {
		t.Errorf("Authorization headers = %q then %q, want token-1 then token-2", got[0], got[1])
	}
	if _, refreshes := source.counts(); refreshes != 1 {
		t.Errorf("refreshes = %d, want 1", refreshes)
	}
}

// TestClient401RetriesOnlyOnce checks that a 401 that stays after the
// refresh is returned after a single retry: two requests and one refresh.
func TestClient401RetriesOnlyOnce(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"json":{"message":"still refused","code":-32001,"data":{"code":"UNAUTHORIZED","httpStatus":401,"path":"topic.getTopics"}}}}`)
	}))
	defer server.Close()

	source := &tokenSource{token: "token-1", next: "token-2"}
	client := trpc.NewClient(server.URL, trpc.WithTokenSource(source))
	_, err := client.Call(context.Background(), "topic.getTopics", map[string]any{"agentId": "agt-1"})
	if err == nil {
		t.Fatal("Call returned nil error for a persistent 401")
	}
	var trpcErr *trpc.Error
	if !errors.As(err, &trpcErr) || trpcErr.HTTPStatus != http.StatusUnauthorized {
		t.Errorf("error = %v, want a 401 *trpc.Error", err)
	}
	mu.Lock()
	n := requests
	mu.Unlock()
	if n != 2 {
		t.Errorf("requests = %d, want 2 (401, refresh, one retry)", n)
	}
	if _, refreshes := source.counts(); refreshes != 1 {
		t.Errorf("refreshes = %d, want 1", refreshes)
	}
}

// TestClient401RefreshFailureIsReturned checks that a failed refresh is
// returned without a retry.
func TestClient401RefreshFailureIsReturned(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"json":{"message":"refused","code":-32001,"data":{"code":"UNAUTHORIZED","httpStatus":401,"path":"topic.getTopics"}}}}`)
	}))
	defer server.Close()

	refreshErr := errors.New("Token refresh failed: 400 Bad Request invalid_grant")
	source := &tokenSource{token: "token-1", refreshErr: refreshErr}
	client := trpc.NewClient(server.URL, trpc.WithTokenSource(source))
	_, err := client.Call(context.Background(), "topic.getTopics", map[string]any{"agentId": "agt-1"})
	if err == nil || err.Error() != refreshErr.Error() {
		t.Errorf("error = %v, want the refresh error %v", err, refreshErr)
	}
	mu.Lock()
	n := requests
	mu.Unlock()
	if n != 1 {
		t.Errorf("requests = %d, want 1 (no retry after the refresh failed)", n)
	}
	if _, refreshes := source.counts(); refreshes != 1 {
		t.Errorf("refreshes = %d, want 1", refreshes)
	}
}

// TestClientNon401ErrorDoesNotRefresh checks that a non-401 tRPC error is
// returned as *trpc.Error and does not refresh the token.
func TestClientNon401ErrorDoesNotRefresh(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, `{"error":{"json":{"message":"boom","code":-32000,"data":{"code":"INTERNAL_SERVER_ERROR","httpStatus":500,"path":"topic.getTopics"}}}}`)
	}))
	defer server.Close()

	source := &tokenSource{token: "token-1", next: "token-2"}
	client := trpc.NewClient(server.URL, trpc.WithTokenSource(source))
	_, err := client.Call(context.Background(), "topic.getTopics", map[string]any{"agentId": "agt-1"})
	if err == nil {
		t.Fatal("Call returned nil error for a 500")
	}
	var trpcErr *trpc.Error
	if !errors.As(err, &trpcErr) || trpcErr.HTTPStatus != http.StatusInternalServerError || trpcErr.Message != "boom" {
		t.Errorf("error = %v, want a 500 *trpc.Error saying boom", err)
	}
	mu.Lock()
	n := requests
	mu.Unlock()
	if n != 1 {
		t.Errorf("requests = %d, want 1", n)
	}
	if _, refreshes := source.counts(); refreshes != 0 {
		t.Errorf("refreshes = %d, want 0 for a non-401 error", refreshes)
	}
}

// TestClientAccessTokenErrorSkipsRequest checks that an error from the
// token source is returned without sending a request.
func TestClientAccessTokenErrorSkipsRequest(t *testing.T) {
	var mu sync.Mutex
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		_, _ = io.WriteString(w, `{"result":{"data":{"json":{}}}}`)
	}))
	defer server.Close()

	accessErr := errors.New("not signed in")
	source := &tokenSource{accessErr: accessErr}
	client := trpc.NewClient(server.URL, trpc.WithTokenSource(source))
	_, err := client.Call(context.Background(), "topic.getTopics", map[string]any{"agentId": "agt-1"})
	if err == nil || !errors.Is(err, accessErr) {
		t.Errorf("error = %v, want %v", err, accessErr)
	}
	mu.Lock()
	n := requests
	mu.Unlock()
	if n != 0 {
		t.Errorf("requests = %d, want 0 when no token is available", n)
	}
}
