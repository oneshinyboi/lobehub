package trpc_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/trpc"
)

type capturedRequest struct {
	method string
	path   string
	query  url.Values
	header http.Header
	body   []byte
}

func captureRequest(r *http.Request) capturedRequest {
	body, _ := io.ReadAll(r.Body)
	return capturedRequest{
		method: r.Method,
		path:   r.URL.Path,
		query:  r.URL.Query(),
		header: r.Header.Clone(),
		body:   body,
	}
}

func TestClientCallsQueryWithGETAndSuperJSONInput(t *testing.T) {
	requests := make(chan capturedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- captureRequest(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"result":{"data":{"json":{"post":{"id":"abc","createdAt":"2026-12-31T02:03:04.567Z"},"title":"Hello"},"meta":{"values":{"post.createdAt":["Date"]},"v":1}}}}`)
	}))
	defer server.Close()

	client := trpc.NewClient(server.URL)
	since := time.Date(2026, 12, 30, 10, 11, 12, 0, time.UTC)
	result, err := client.Call(context.Background(), "changelog.getPostById", map[string]any{
		"id":    "abc",
		"since": since,
	})
	if err != nil {
		t.Fatalf("Call: %v", err)
	}

	request := <-requests
	if request.method != http.MethodGet {
		t.Errorf("query method = %q, want GET", request.method)
	}
	if request.path != "/trpc/lambda/changelog.getPostById" {
		t.Errorf("query path = %q, want /trpc/lambda/changelog.getPostById", request.path)
	}
	if len(request.body) != 0 {
		t.Errorf("query body = %q, want empty", request.body)
	}
	inputParam := request.query.Get("input")
	if inputParam == "" {
		t.Fatal("query has no input parameter")
	}
	var inputEnvelope struct {
		JSON map[string]any `json:"json"`
		Meta struct {
			Values map[string][]string `json:"values"`
			V      int                 `json:"v"`
		} `json:"meta"`
	}
	if err := json.Unmarshal([]byte(inputParam), &inputEnvelope); err != nil {
		t.Fatalf("query input is not a superjson envelope: %v\n%s", err, inputParam)
	}
	if inputEnvelope.JSON["id"] != "abc" {
		t.Errorf("input json.id = %v, want abc", inputEnvelope.JSON["id"])
	}
	if inputEnvelope.JSON["since"] != "2026-12-30T10:11:12.000Z" {
		t.Errorf("input json.since = %v, want 2026-12-30T10:11:12.000Z", inputEnvelope.JSON["since"])
	}
	if kinds := inputEnvelope.Meta.Values["since"]; len(kinds) != 1 || kinds[0] != "Date" {
		t.Errorf("input meta.values.since = %v, want [Date]", kinds)
	}
	if inputEnvelope.Meta.V != 1 {
		t.Errorf("input meta.v = %d, want 1", inputEnvelope.Meta.V)
	}

	resultMap, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("decoded result has type %T, want map[string]any", result)
	}
	if resultMap["title"] != "Hello" {
		t.Errorf("result title = %v, want Hello", resultMap["title"])
	}
	post, ok := resultMap["post"].(map[string]any)
	if !ok {
		t.Fatalf("result post has type %T, want map[string]any", resultMap["post"])
	}
	createdAt, ok := post["createdAt"].(time.Time)
	if !ok || !createdAt.Equal(time.Date(2026, 12, 31, 2, 3, 4, 567_000_000, time.UTC)) {
		t.Errorf("result post.createdAt = %#v, want 2026-12-31T02:03:04.567Z", post["createdAt"])
	}
}

func TestClientCallsMutationWithPOSTAndSuperJSONInput(t *testing.T) {
	requests := make(chan capturedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- captureRequest(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"result":{"data":{"json":{"messageId":"m-1","createdAt":"2026-12-31T02:03:04.567Z","error":null},"meta":{"values":{"createdAt":["Date"],"error":["undefined"]},"v":1}}}}`)
	}))
	defer server.Close()

	client := trpc.NewClient(server.URL)
	dueAt := time.Date(2026, 12, 31, 2, 3, 4, 567_000_000, time.UTC)
	result, err := client.Call(context.Background(), "message.createMessage", map[string]any{
		"content": "hello",
		"dueAt":   dueAt,
	})
	if err != nil {
		t.Fatalf("Call: %v", err)
	}

	request := <-requests
	if request.method != http.MethodPost {
		t.Errorf("mutation method = %q, want POST", request.method)
	}
	if request.path != "/trpc/lambda/message.createMessage" {
		t.Errorf("mutation path = %q, want /trpc/lambda/message.createMessage", request.path)
	}
	if got := request.header.Get("Content-Type"); got != "application/json" {
		t.Errorf("mutation Content-Type = %q, want application/json", got)
	}
	if len(request.query) != 0 {
		t.Errorf("mutation query = %v, want none", request.query)
	}
	var inputEnvelope struct {
		JSON map[string]any `json:"json"`
		Meta struct {
			Values map[string][]string `json:"values"`
			V      int                 `json:"v"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(request.body, &inputEnvelope); err != nil {
		t.Fatalf("mutation body is not a superjson envelope: %v\n%s", err, request.body)
	}
	if inputEnvelope.JSON["content"] != "hello" {
		t.Errorf("input json.content = %v, want hello", inputEnvelope.JSON["content"])
	}
	if inputEnvelope.JSON["dueAt"] != "2026-12-31T02:03:04.567Z" {
		t.Errorf("input json.dueAt = %v, want 2026-12-31T02:03:04.567Z", inputEnvelope.JSON["dueAt"])
	}
	if kinds := inputEnvelope.Meta.Values["dueAt"]; len(kinds) != 1 || kinds[0] != "Date" {
		t.Errorf("input meta.values.dueAt = %v, want [Date]", kinds)
	}
	if inputEnvelope.Meta.V != 1 {
		t.Errorf("input meta.v = %d, want 1", inputEnvelope.Meta.V)
	}

	resultMap, ok := result.(map[string]any)
	if !ok {
		t.Fatalf("decoded result has type %T, want map[string]any", result)
	}
	if resultMap["messageId"] != "m-1" {
		t.Errorf("result messageId = %v, want m-1", resultMap["messageId"])
	}
	createdAt, ok := resultMap["createdAt"].(time.Time)
	if !ok || !createdAt.Equal(dueAt) {
		t.Errorf("result createdAt = %#v, want %s", resultMap["createdAt"], dueAt)
	}
	if !trpc.IsUndefined(resultMap["error"]) {
		t.Errorf("result error = %#v, want Undefined", resultMap["error"])
	}
}

func TestClientAcceptsRawJSONInput(t *testing.T) {
	requests := make(chan capturedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- captureRequest(r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"result":{"data":{"json":"ok"}}}`)
	}))
	defer server.Close()

	client := trpc.NewClient(server.URL)
	result, err := client.Call(context.Background(), "changelog.getPostById", json.RawMessage(`{"id":"raw","n":2}`))
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if result != "ok" {
		t.Errorf("result = %#v, want ok", result)
	}
	request := <-requests
	if got := request.query.Get("input"); got != `{"json":{"id":"raw","n":2}}` {
		t.Errorf("query input = %s, want {\"json\":{\"id\":\"raw\",\"n\":2}}", got)
	}
}

func TestClientMapsErrorEnvelopeToTypedError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"json":{"message":"Topic not found","code":-32004,"data":{"code":"NOT_FOUND","httpStatus":404,"path":"topic.getTopic"}}}}`)
	}))
	defer server.Close()

	client := trpc.NewClient(server.URL)
	_, err := client.Call(context.Background(), "changelog.getPostById", map[string]any{"id": "missing"})
	if err == nil {
		t.Fatal("Call returned nil error for a tRPC error envelope")
	}
	var trpcErr *trpc.Error
	if !errors.As(err, &trpcErr) {
		t.Fatalf("error has type %T (%v), want *trpc.Error via errors.As", err, err)
	}
	if trpcErr.Message != "Topic not found" {
		t.Errorf("Error.Message = %q, want Topic not found", trpcErr.Message)
	}
	if trpcErr.Code != "NOT_FOUND" {
		t.Errorf("Error.Code = %q, want NOT_FOUND", trpcErr.Code)
	}
	if trpcErr.HTTPStatus != http.StatusNotFound {
		t.Errorf("Error.HTTPStatus = %d, want 404", trpcErr.HTTPStatus)
	}
	if trpcErr.Path != "topic.getTopic" {
		t.Errorf("Error.Path = %q, want topic.getTopic", trpcErr.Path)
	}
	for _, want := range []string{"NOT_FOUND", "404", "topic.getTopic", "Topic not found"} {
		if !strings.Contains(trpcErr.Error(), want) {
			t.Errorf("Error() = %q, want it to contain %q", trpcErr.Error(), want)
		}
	}
}

func TestClientRejectsSubscriptionWithoutStreaming(t *testing.T) {
	requests := make(chan capturedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- captureRequest(r)
		http.Error(w, "unexpected request", http.StatusInternalServerError)
	}))
	defer server.Close()

	client := trpc.NewClient(server.URL)
	_, err := client.Call(context.Background(), "user.watchOnboardingGenerationProgress", map[string]any{"lastEventId": "evt-1"})
	if err == nil {
		t.Fatal("Call returned nil error for a subscription procedure")
	}
	if !strings.Contains(err.Error(), "subscription") {
		t.Errorf("error = %q, want it to mention subscription", err)
	}
	select {
	case request := <-requests:
		t.Fatalf("subscription procedure reached the server: %+v", request)
	default:
	}
}
