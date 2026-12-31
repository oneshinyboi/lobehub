package chat

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// lobeSSE formats one LobeHub SSE event block — its id, event and data
// lines, as the server's sse encoder writes them — for streamSSE.
func lobeSSE(event, data string) string {
	return "id: m1\nevent: " + event + "\ndata: " + data
}

// collectTools runs SendStreamTools against the fixture's stream, returning
// the text deltas and every tool calls snapshot the stream reported.
func collectTools(t *testing.T, f *fixture) ([]string, [][]ToolCall, Stats, error) {
	t.Helper()
	var text []string
	var snapshots [][]ToolCall
	stats, err := New(f.svc).SendStreamTools(context.Background(), testAgent(), nil, "Hi",
		func(delta string) { text = append(text, delta) },
		nil,
		nil,
		func(calls []ToolCall) { snapshots = append(snapshots, calls) },
	)
	return text, snapshots, stats, err
}

// TestSendStreamToolsAccumulatesNameThenArgumentChunks checks that a tool
// call streamed in LobeHub's `tool_calls` events accumulates across chunks:
// the first chunk carries the call's id and function name, and the later
// chunks carry pieces of the arguments string that append to the same call
// (identified by its index). onToolCalls reports the calls accumulated so
// far after each changing event, and each snapshot is a copy that later
// chunks never alter.
func TestSendStreamToolsAccumulatesNameThenArgumentChunks(t *testing.T) {
	f := newFixture(t, streamSSE(
		lobeSSE("text", `"Let me look that up. "`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"id":"call_1","function":{"name":"get_weather","arguments":""}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"arguments":"{\"city\":"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"arguments":"\"Paris\"}"}}]`),
		lobeSSE("stop", `"message_stop"`),
	))
	text, snapshots, stats, err := collectTools(t, f)
	if err != nil {
		t.Fatalf("SendStreamTools: %v", err)
	}
	if got := strings.Join(text, ""); got != "Let me look that up. " {
		t.Errorf("answer = %q, want the text delta", got)
	}
	if stats.Line() != "" {
		t.Errorf("stats = %q, want none for a stream without usage or speed events", stats.Line())
	}
	if len(snapshots) != 3 {
		t.Fatalf("onToolCalls snapshots = %d, want 3 (name, then two argument pieces); %+v", len(snapshots), snapshots)
	}
	want := [][]ToolCall{
		{{Index: 0, Id: "call_1", Name: "get_weather"}},
		{{Index: 0, Id: "call_1", Name: "get_weather", Arguments: `{"city":`}},
		{{Index: 0, Id: "call_1", Name: "get_weather", Arguments: `{"city":"Paris"}`}},
	}
	for i := range want {
		if !slices.Equal(snapshots[i], want[i]) {
			t.Errorf("snapshot %d = %+v, want %+v", i, snapshots[i], want[i])
		}
	}
}

// TestSendStreamToolsInterleavedCallsByIndex checks that two calls streamed
// interleaved — each chunk naming its call by index — accumulate separately:
// each keeps its own name and argument pieces, the calls stay in the order
// they first appeared, and the final snapshot holds both complete.
func TestSendStreamToolsInterleavedCallsByIndex(t *testing.T) {
	f := newFixture(t, streamSSE(
		lobeSSE("text", `"Checking both."`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"id":"call_a","function":{"name":"get_weather"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":1,"id":"call_b","function":{"name":"search_docs"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"arguments":"{\"city\":"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":1,"function":{"arguments":"{\"query\":"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"arguments":"\"Paris\"}"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":1,"function":{"arguments":"\"lobehub\"}"}}]`),
		lobeSSE("stop", `"message_stop"`),
	))
	_, snapshots, _, err := collectTools(t, f)
	if err != nil {
		t.Fatalf("SendStreamTools: %v", err)
	}
	if len(snapshots) != 6 {
		t.Fatalf("onToolCalls snapshots = %d, want 6 (one per changing event)", len(snapshots))
	}
	// After the two names arrived, both calls are reported, named and
	// without arguments yet, in first-appearance order.
	two := snapshots[1]
	wantTwo := []ToolCall{
		{Index: 0, Id: "call_a", Name: "get_weather"},
		{Index: 1, Id: "call_b", Name: "search_docs"},
	}
	if !slices.Equal(two, wantTwo) {
		t.Errorf("snapshot after the names = %+v, want %+v", two, wantTwo)
	}
	final := snapshots[len(snapshots)-1]
	want := []ToolCall{
		{Index: 0, Id: "call_a", Name: "get_weather", Arguments: `{"city":"Paris"}`},
		{Index: 1, Id: "call_b", Name: "search_docs", Arguments: `{"query":"lobehub"}`},
	}
	if !slices.Equal(final, want) {
		t.Errorf("final calls = %+v, want %+v", final, want)
	}
}

// TestSendStreamToolsArrayWithSeveralElements checks one `tool_calls` event
// whose data array carries chunks of two calls: both calls are created from
// that event, in element order, in a single snapshot.
func TestSendStreamToolsArrayWithSeveralElements(t *testing.T) {
	f := newFixture(t, streamSSE(
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"name":"first","arguments":"1"}},{"type":"function","index":1,"function":{"name":"second","arguments":"2"}}]`),
		lobeSSE("stop", `"message_stop"`),
	))
	_, snapshots, _, err := collectTools(t, f)
	if err != nil {
		t.Fatalf("SendStreamTools: %v", err)
	}
	if len(snapshots) != 1 {
		t.Fatalf("onToolCalls snapshots = %d, want 1 for one event", len(snapshots))
	}
	want := []ToolCall{
		{Index: 0, Name: "first", Arguments: "1"},
		{Index: 1, Name: "second", Arguments: "2"},
	}
	if !slices.Equal(snapshots[0], want) {
		t.Errorf("calls = %+v, want %+v", snapshots[0], want)
	}
}

// TestSendStreamToolsFirstAppearanceOrder checks that the calls keep the
// order they first appeared in the stream under their index, even when a
// higher index is announced first: the call created first stays first and a
// call created later is appended after it.
func TestSendStreamToolsFirstAppearanceOrder(t *testing.T) {
	f := newFixture(t, streamSSE(
		lobeSSE("tool_calls", `[{"type":"function","index":2,"function":{"name":"third"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"name":"first"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":2,"function":{"arguments":"{}"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"arguments":"[]"}}]`),
		lobeSSE("stop", `"message_stop"`),
	))
	_, snapshots, _, err := collectTools(t, f)
	if err != nil {
		t.Fatalf("SendStreamTools: %v", err)
	}
	if len(snapshots) == 0 {
		t.Fatal("onToolCalls was never called")
	}
	want := []ToolCall{
		{Index: 2, Name: "third", Arguments: "{}"},
		{Index: 0, Name: "first", Arguments: "[]"},
	}
	if got := snapshots[len(snapshots)-1]; !slices.Equal(got, want) {
		t.Errorf("calls = %+v, want %+v (first-appearance order)", got, want)
	}
}

// TestSendStreamToolsNameSetWhenNonEmpty checks that a call is created by
// its numeric index even before a name arrives, that a non-empty
// function.name sets the name when it comes, and that an empty name never
// clears it; the argument pieces append across the chunks meanwhile.
func TestSendStreamToolsNameSetWhenNonEmpty(t *testing.T) {
	f := newFixture(t, streamSSE(
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"arguments":"{\"x\":"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"name":"do_it","arguments":"1}"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"name":"","arguments":" "}}]`),
		lobeSSE("stop", `"message_stop"`),
	))
	_, snapshots, _, err := collectTools(t, f)
	if err != nil {
		t.Fatalf("SendStreamTools: %v", err)
	}
	if len(snapshots) != 3 {
		t.Fatalf("onToolCalls snapshots = %d, want 3; %+v", len(snapshots), snapshots)
	}
	want := [][]ToolCall{
		{{Index: 0, Arguments: `{"x":`}},
		{{Index: 0, Name: "do_it", Arguments: `{"x":1}`}},
		{{Index: 0, Name: "do_it", Arguments: `{"x":1} `}},
	}
	for i := range want {
		if !slices.Equal(snapshots[i], want[i]) {
			t.Errorf("snapshot %d = %+v, want %+v", i, snapshots[i], want[i])
		}
	}
}

// TestSendStreamToolsMalformedElementsIgnored checks that malformed
// `tool_calls` payloads and elements neither fail the stream nor add a
// call: a payload that is not JSON or not an array, elements that are not
// objects, elements without a numeric index, of an unknown type or with a
// malformed function are ignored, while the valid element beside them still
// accumulates and the text around the events still streams.
func TestSendStreamToolsMalformedElementsIgnored(t *testing.T) {
	f := newFixture(t, streamSSE(
		lobeSSE("text", `"Before "`),
		lobeSSE("tool_calls", `not json at all`),
		lobeSSE("tool_calls", `{"type":"function","index":0,"function":{"name":"not_an_array"}}`),
		lobeSSE("tool_calls", `null`),
		lobeSSE("tool_calls", `"a string"`),
		lobeSSE("tool_calls", `[1, 2, "x", null]`),
		lobeSSE("tool_calls", `[{"type":"function","index":"zero","function":{"name":"string_index"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","function":{"name":"no_index"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":null,"function":{"name":"null_index"}}]`),
		lobeSSE("tool_calls", `[{"type":"other","index":0,"function":{"name":"unknown_type"}}]`),
		lobeSSE("tool_calls", `[{"index":0,"function":{"name":"missing_type"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":"not an object"}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"name":42}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":1,"function":{"name":"real_tool","arguments":"{\"a\":"}}, "junk", {"type":"other","index":2,"function":{"name":"skipped"}}]`),
		lobeSSE("tool_calls", `[{"type":"function","index":1,"function":{"arguments":"1}"}}]`),
		lobeSSE("text", `" after"`),
		lobeSSE("stop", `"message_stop"`),
	))
	text, snapshots, _, err := collectTools(t, f)
	if err != nil {
		t.Fatalf("SendStreamTools: %v, want malformed tool_calls payloads ignored", err)
	}
	if got := strings.Join(text, ""); got != "Before  after" {
		t.Errorf("answer = %q, want the text around the malformed events", got)
	}
	if len(snapshots) != 2 {
		t.Fatalf("onToolCalls snapshots = %d, want 2 (only the valid chunks changed calls); %+v", len(snapshots), snapshots)
	}
	want := []ToolCall{{Index: 1, Name: "real_tool", Arguments: `{"a":1}`}}
	if got := snapshots[len(snapshots)-1]; !slices.Equal(got, want) {
		t.Errorf("calls = %+v, want %+v (only the valid element)", got, want)
	}
}

// TestSendStreamToolsNoneForChoicesDeltaStream checks that a raw
// OpenAI-style choices-delta stream carries no tool calls, even when a
// delta carries a tool_calls field: only the LobeHub `tool_calls` event
// feeds the calls, and the answer deltas still stream.
func TestSendStreamToolsNoneForChoicesDeltaStream(t *testing.T) {
	f := newFixture(t, streamSSE(
		`data: {"choices":[{"delta":{"content":"Plain "}}]}`,
		`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"get_weather","arguments":"{}"}}]}}]}`,
		`data: {"choices":[{"delta":{"content":"reply"}}]}`,
		`data: [DONE]`,
	))
	text, snapshots, stats, err := collectTools(t, f)
	if err != nil {
		t.Fatalf("SendStreamTools: %v", err)
	}
	if got := strings.Join(text, ""); got != "Plain reply" {
		t.Errorf("answer = %q, want Plain reply", got)
	}
	if len(snapshots) != 0 {
		t.Errorf("onToolCalls snapshots = %+v, want none for a raw choices stream", snapshots)
	}
	if stats.Line() != "" {
		t.Errorf("stats = %q, want none for a raw choices stream", stats.Line())
	}
}

// TestSendStreamStatsIgnoresToolCalls checks that the older SendStreamStats
// entry point still delivers the answer and the stats while a stream
// carries tool_calls events, including a malformed one: without a tool calls
// callback those events are simply ignored.
func TestSendStreamStatsIgnoresToolCalls(t *testing.T) {
	f := newFixture(t, streamSSE(
		lobeSSE("text", `"Hi"`),
		lobeSSE("tool_calls", `[{"type":"function","index":0,"function":{"name":"get_weather","arguments":"{}"}}]`),
		lobeSSE("tool_calls", `not json`),
		lobeSSE("usage", `{"totalTokens":12}`),
		lobeSSE("stop", `"message_stop"`),
	))
	var text []string
	stats, err := New(f.svc).SendStreamStats(context.Background(), testAgent(), nil, "Hi",
		func(delta string) { text = append(text, delta) },
		nil,
		nil,
	)
	if err != nil {
		t.Fatalf("SendStreamStats: %v", err)
	}
	if got := strings.Join(text, ""); got != "Hi" {
		t.Errorf("answer = %q, want Hi", got)
	}
	if stats.TotalTokens == nil || *stats.TotalTokens != 12 {
		t.Errorf("TotalTokens = %v, want 12", stats.TotalTokens)
	}
}
