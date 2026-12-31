package chat

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// streamSSE answers the chat route with the given SSE lines, followed by a
// flushed body, for the reasoning tests.
func streamSSE(lines ...string) func(w http.ResponseWriter, r *http.Request, n int) {
	return func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		for _, line := range lines {
			sse(w, line)
		}
	}
}

// TestSendStreamSeparatesInterleavedReasoningAndContent checks that
// choices[0].delta.reasoning_content and choices[0].delta.content deltas
// interleaved in one stream land in their own callbacks, in order, and never
// in the other's buffer; unknown and non-string delta fields stay ignored
// and [DONE] ends the stream.
func TestSendStreamSeparatesInterleavedReasoningAndContent(t *testing.T) {
	f := newFixture(t, streamSSE(
		`data: {"choices":[{"delta":{"reasoning_content":"Let me "}}]}`,
		`data: {"choices":[{"delta":{"content":"Hel"}}]}`,
		`data: {"choices":[{"delta":{"reasoning_content":"think.","unknown":"ignored"}}]}`,
		`data: {"choices":[{"delta":{"reasoning_content":42,"content":"lo"}}]}`,
		`data: {"choices":[{"delta":{"reasoning_content":"","content":""}}]}`,
		`data: {"choices":[{"delta":{"reasoning_content":"Still thinking."}}]}`,
		`data: [DONE]`,
		`data: {"choices":[{"delta":{"reasoning_content":"after done","content":"after done"}}]}`,
	))

	var text, reasoning []string
	err := New(f.svc).SendStream(context.Background(), testAgent(), nil, "Hi",
		func(delta string) { text = append(text, delta) },
		func(delta string) { reasoning = append(reasoning, delta) },
	)
	if err != nil {
		t.Fatalf("SendStream: %v", err)
	}
	if want := []string{"Hel", "lo"}; !slices.Equal(text, want) {
		t.Errorf("content deltas = %q, want %q", text, want)
	}
	if want := []string{"Let me ", "think.", "Still thinking."}; !slices.Equal(reasoning, want) {
		t.Errorf("reasoning deltas = %q, want %q", reasoning, want)
	}
	if got := strings.Join(text, ""); got != "Hello" {
		t.Errorf("answer buffer = %q, want Hello (not polluted by the reasoning)", got)
	}
	if got := strings.Join(reasoning, ""); got != "Let me think.Still thinking." {
		t.Errorf("reasoning buffer = %q, want Let me think.Still thinking.", got)
	}
}

// TestSendStreamContentOnlyUnchanged checks that a content-only stream sends
// every content delta to onText, nothing to onReasoning, and that the
// original Send entry point still streams content only and ignores reasoning.
func TestSendStreamContentOnlyUnchanged(t *testing.T) {
	f := newFixture(t, streamSSE(
		`data: {"choices":[{"delta":{"content":"Plain "}}]}`,
		`data: {"choices":[{"delta":{"content":"**reply**"}}]}`,
		`data: [DONE]`,
	))
	var text, reasoning []string
	err := New(f.svc).SendStream(context.Background(), testAgent(), nil, "Hi",
		func(delta string) { text = append(text, delta) },
		func(delta string) { reasoning = append(reasoning, delta) },
	)
	if err != nil {
		t.Fatalf("SendStream: %v", err)
	}
	if want := []string{"Plain ", "**reply**"}; !slices.Equal(text, want) {
		t.Errorf("content deltas = %q, want %q", text, want)
	}
	if len(reasoning) != 0 {
		t.Errorf("reasoning deltas = %q, want none for a content-only stream", reasoning)
	}

	// Send (the F-052 entry point) keeps delivering the answer only, even
	// when the stream carries reasoning too.
	f2 := newFixture(t, streamSSE(
		`data: {"choices":[{"delta":{"reasoning_content":"hidden"}}]}`,
		`data: {"choices":[{"delta":{"content":"shown"}}]}`,
		`data: [DONE]`,
	))
	var got []string
	err = New(f2.svc).Send(context.Background(), testAgent(), nil, "Hi", func(delta string) {
		got = append(got, delta)
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if want := []string{"shown"}; !slices.Equal(got, want) {
		t.Errorf("Send content deltas = %q, want %q", got, want)
	}
}

// TestSendStreamReasoningOnly checks a stream that carries only
// reasoning_content deltas: the reasoning callback receives them all and
// the answer callback gets nothing.
func TestSendStreamReasoningOnly(t *testing.T) {
	f := newFixture(t, streamSSE(
		`data: {"choices":[{"delta":{"reasoning_content":"Step one. "}}]}`,
		`data: {"choices":[{"delta":{"reasoning_content":"Step two."}}]}`,
		`data: [DONE]`,
	))
	var text, reasoning []string
	err := New(f.svc).SendStream(context.Background(), testAgent(), nil, "Hi",
		func(delta string) { text = append(text, delta) },
		func(delta string) { reasoning = append(reasoning, delta) },
	)
	if err != nil {
		t.Fatalf("SendStream: %v", err)
	}
	if len(text) != 0 {
		t.Errorf("content deltas = %q, want none for a reasoning-only stream", text)
	}
	if want := []string{"Step one. ", "Step two."}; !slices.Equal(reasoning, want) {
		t.Errorf("reasoning deltas = %q, want %q", reasoning, want)
	}
}

// TestSendStreamErrorKeepsReasoningReceivedSoFar checks that a stream error
// ends the call with an error after delivering the reasoning and partial
// answer received up to then to their callbacks.
func TestSendStreamErrorKeepsReasoningReceivedSoFar(t *testing.T) {
	f := newFixture(t, streamSSE(
		`data: {"choices":[{"delta":{"reasoning_content":"Half a thought"}}]}`,
		`data: {"choices":[{"delta":{"content":"Partial answer"}}]}`,
		`data: {"choices":[{"delta":{"reasoning_content":", then"}}]}`,
		"event: error\ndata: {\"message\":\"upstream exploded\",\"type\":\"ProviderBizError\"}",
	))
	var text, reasoning []string
	err := New(f.svc).SendStream(context.Background(), testAgent(), nil, "Hi",
		func(delta string) { text = append(text, delta) },
		func(delta string) { reasoning = append(reasoning, delta) },
	)
	if err == nil {
		t.Fatal("SendStream error = nil, want the stream error")
	}
	if !strings.Contains(err.Error(), "upstream exploded") {
		t.Errorf("error = %q, want it to contain upstream exploded", err)
	}
	if want := []string{"Partial answer"}; !slices.Equal(text, want) {
		t.Errorf("content deltas before the error = %q, want %q", text, want)
	}
	if want := []string{"Half a thought", ", then"}; !slices.Equal(reasoning, want) {
		t.Errorf("reasoning deltas before the error = %q, want %q", reasoning, want)
	}
}

// TestSendStreamLobeSSEReasoningAndTextEvents checks the chat route's own
// LobeHub SSE protocol: event: reasoning JSON-string data lands in the
// reasoning callback and event: text JSON-string data in the answer
// callback, in order and never mixed; a reasoning payload object with a
// string content or text field is accepted too, unknown events and fields
// stay ignored, and the stream ends cleanly at its stop event without
// [DONE].
func TestSendStreamLobeSSEReasoningAndTextEvents(t *testing.T) {
	f := newFixture(t, streamSSE(
		"id: m1\nevent: data\ndata: {\"id\":\"m1\",\"role\":\"assistant\",\"type\":\"message\"}",
		"id: m1\nevent: reasoning\ndata: \"Let me \"",
		"id: m1\nevent: text\ndata: \"Hel\"",
		"id: m1\nevent: usage\ndata: {\"totalTokens\":5}",
		"id: m1\nevent: reasoning\ndata: \"think.\"",
		"id: m1\nevent: reasoning\ndata: {\"content\":\" (object content)\",\"duration\":12}",
		"id: m1\nevent: reasoning\ndata: {\"text\":\" (object text)\",\"other\":\"ignored\"}",
		"id: m1\nevent: reasoning\ndata: {\"content\":42}",
		"id: m1\nevent: text\ndata: \"lo\"",
		"id: m1\nevent: stop\ndata: \"message_stop\"",
	))
	var text, reasoning []string
	err := New(f.svc).SendStream(context.Background(), testAgent(), nil, "Hi",
		func(delta string) { text = append(text, delta) },
		func(delta string) { reasoning = append(reasoning, delta) },
	)
	if err != nil {
		t.Fatalf("SendStream: %v", err)
	}
	if want := []string{"Hel", "lo"}; !slices.Equal(text, want) {
		t.Errorf("content deltas = %q, want %q", text, want)
	}
	if want := []string{"Let me ", "think.", " (object content)", " (object text)"}; !slices.Equal(reasoning, want) {
		t.Errorf("reasoning deltas = %q, want %q", reasoning, want)
	}
	if got := strings.Join(text, ""); got != "Hello" {
		t.Errorf("answer buffer = %q, want Hello (not polluted by the reasoning)", got)
	}
	if got := strings.Join(reasoning, ""); got != "Let me think. (object content) (object text)" {
		t.Errorf("reasoning buffer = %q", got)
	}
}

// TestSendStreamLobeSSEReasoningOnly checks a LobeHub stream that carries
// only event: reasoning chunks: the reasoning callback receives them all and
// the answer callback gets nothing.
func TestSendStreamLobeSSEReasoningOnly(t *testing.T) {
	f := newFixture(t, streamSSE(
		"id: m1\nevent: reasoning\ndata: \"Step one. \"",
		"id: m1\nevent: reasoning\ndata: \"Step two.\"",
		"id: m1\nevent: stop\ndata: \"message_stop\"",
	))
	var text, reasoning []string
	err := New(f.svc).SendStream(context.Background(), testAgent(), nil, "Hi",
		func(delta string) { text = append(text, delta) },
		func(delta string) { reasoning = append(reasoning, delta) },
	)
	if err != nil {
		t.Fatalf("SendStream: %v", err)
	}
	if len(text) != 0 {
		t.Errorf("content deltas = %q, want none for a reasoning-only stream", text)
	}
	if want := []string{"Step one. ", "Step two."}; !slices.Equal(reasoning, want) {
		t.Errorf("reasoning deltas = %q, want %q", reasoning, want)
	}
}

// TestSendStreamLobeSSEErrorKeepsReasoningAndPartialAnswer checks that an
// event: error on the LobeHub stream ends the call with the error after
// delivering the reasoning and partial answer received up to then to their
// callbacks.
func TestSendStreamLobeSSEErrorKeepsReasoningAndPartialAnswer(t *testing.T) {
	f := newFixture(t, streamSSE(
		"id: m1\nevent: reasoning\ndata: \"Half a thought\"",
		"id: m1\nevent: text\ndata: \"Partial answer\"",
		"id: m1\nevent: reasoning\ndata: \", then\"",
		"id: m1\nevent: error\ndata: {\"message\":\"upstream exploded\",\"type\":\"ProviderBizError\"}",
	))
	var text, reasoning []string
	err := New(f.svc).SendStream(context.Background(), testAgent(), nil, "Hi",
		func(delta string) { text = append(text, delta) },
		func(delta string) { reasoning = append(reasoning, delta) },
	)
	if err == nil {
		t.Fatal("SendStream error = nil, want the stream error")
	}
	if !strings.Contains(err.Error(), "upstream exploded") {
		t.Errorf("error = %q, want it to contain upstream exploded", err)
	}
	if want := []string{"Partial answer"}; !slices.Equal(text, want) {
		t.Errorf("content deltas before the error = %q, want %q", text, want)
	}
	if want := []string{"Half a thought", ", then"}; !slices.Equal(reasoning, want) {
		t.Errorf("reasoning deltas before the error = %q, want %q", reasoning, want)
	}
}
