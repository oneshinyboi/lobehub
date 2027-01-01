package trpc_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/trpc"
)

// TestClientSendsOidcAuthHeader checks that a token-source client sends the
// access token in Oidc-Auth — the header the server's lambda tRPC context
// authenticates OIDC from — beside the bearer Authorization header.
func TestClientSendsOidcAuthHeader(t *testing.T) {
	requests := make(chan capturedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- captureRequest(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"result":{"data":{"json":[]}}}`)
	}))
	defer server.Close()

	source := &tokenSource{token: "token-1"}
	client := trpc.NewClient(server.URL, trpc.WithTokenSource(source))
	if _, err := client.Call(context.Background(), "topic.getTopics", map[string]any{"agentId": "agt-1"}); err != nil {
		t.Fatalf("Call: %v", err)
	}

	request := <-requests
	if got := request.header.Get("Oidc-Auth"); got != "token-1" {
		t.Errorf("Oidc-Auth = %q, want token-1", got)
	}
	if got := request.header.Get("Authorization"); got != "Bearer token-1" {
		t.Errorf("Authorization = %q, want Bearer token-1", got)
	}
}

// TestClient401RetrySendsRefreshedOidcAuth checks that after a 401 refreshes
// the token the retry carries the new token in Oidc-Auth.
func TestClient401RetrySendsRefreshedOidcAuth(t *testing.T) {
	var mu sync.Mutex
	var tokens []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		tokens = append(tokens, r.Header.Get("Oidc-Auth"))
		n := len(tokens)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"json":{"message":"the access token was refused","code":-32001,"data":{"code":"UNAUTHORIZED","httpStatus":401,"path":"topic.getTopics"}}}}`)
			return
		}
		_, _ = io.WriteString(w, `{"result":{"data":{"json":[]}}}`)
	}))
	defer server.Close()

	source := &tokenSource{token: "token-1", next: "token-2"}
	client := trpc.NewClient(server.URL, trpc.WithTokenSource(source))
	if _, err := client.Call(context.Background(), "topic.getTopics", map[string]any{"agentId": "agt-1"}); err != nil {
		t.Fatalf("Call after 401: %v", err)
	}
	mu.Lock()
	got := append([]string(nil), tokens...)
	mu.Unlock()
	if len(got) != 2 || got[0] != "token-1" || got[1] != "token-2" {
		t.Errorf("Oidc-Auth headers = %q, want token-1 then token-2", got)
	}
}
