package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/health"
)

type observedRequest struct {
	method string
	path   string
}

// TestGeneratedHealthOperationAgainstServer calls the generated health check
// operation against an httptest server, asserts the request path and decodes
// the typed response.
func TestGeneratedHealthOperationAgainstServer(t *testing.T) {
	requests := make(chan observedRequest, 1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- observedRequest{method: r.Method, path: r.URL.Path}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"service":   "lobehub",
			"status":    "ok",
			"timestamp": "2026-12-31T02:00:00Z",
		})
	}))
	defer srv.Close()

	client, err := health.NewClientWithResponses(srv.URL)
	if err != nil {
		t.Fatalf("NewClientWithResponses: %v", err)
	}

	resp, err := client.HealthCheckWithResponse(context.Background())
	if err != nil {
		t.Fatalf("HealthCheckWithResponse: %v", err)
	}

	select {
	case req := <-requests:
		if req.method != http.MethodGet {
			t.Errorf("request method = %q, want GET", req.method)
		}
		if req.path != "/api/v1/health" {
			t.Errorf("request path = %q, want /api/v1/health", req.path)
		}
	default:
		t.Fatal("no request reached the test server")
	}

	if resp.StatusCode() != http.StatusOK {
		t.Fatalf("status code = %d, want 200", resp.StatusCode())
	}
	if resp.JSON200 == nil {
		t.Fatalf("response body was not decoded into JSON200 (body: %s)", resp.Body)
	}
	if resp.JSON200.Service != "lobehub" {
		t.Errorf("JSON200.Service = %q, want lobehub", resp.JSON200.Service)
	}
	if resp.JSON200.Status != health.Ok {
		t.Errorf("JSON200.Status = %q, want %q", resp.JSON200.Status, health.Ok)
	}
	wantTime := time.Date(2026, 12, 31, 2, 0, 0, 0, time.UTC)
	if !resp.JSON200.Timestamp.Equal(wantTime) {
		t.Errorf("JSON200.Timestamp = %s, want %s", resp.JSON200.Timestamp, wantTime)
	}
}
