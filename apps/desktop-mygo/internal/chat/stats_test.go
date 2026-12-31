package chat

import (
	"context"
	"strings"
	"testing"
)

// num returns a pointer to v, for the stats a Stats case expects.
func num(v float64) *float64 { return &v }

// TestSendStreamStatsUsageAndSpeedEvents checks that a LobeHub SSE stream's
// `usage` event (a ModelUsage object) and `speed` event (a ModelPerformance
// object) are collected into the Stats of the reply: the numeric
// totalTokens, totalInputTokens and totalOutputTokens fields and the numeric
// tps and ttft fields, with ttft in milliseconds; the last value wins when
// an event repeats; onStats receives each changed snapshot; and Line formats
// all three parts joined by " · ".
func TestSendStreamStatsUsageAndSpeedEvents(t *testing.T) {
	f := newFixture(t, streamSSE(
		"id: m1\nevent: data\ndata: {\"id\":\"m1\",\"role\":\"assistant\",\"type\":\"message\"}",
		"id: m1\nevent: text\ndata: \"Hel\"",
		"id: m1\nevent: usage\ndata: {\"totalTokens\":10,\"totalInputTokens\":4,\"totalOutputTokens\":6}",
		"id: m1\nevent: speed\ndata: {\"tps\":5.5,\"ttft\":100}",
		"id: m1\nevent: usage\ndata: {\"totalTokens\":120,\"totalInputTokens\":70,\"totalOutputTokens\":50}",
		"id: m1\nevent: speed\ndata: {\"tps\":42.36,\"ttft\":1250,\"duration\":1400,\"latency\":1500}",
		"id: m1\nevent: text\ndata: \"lo\"",
		"id: m1\nevent: stop\ndata: \"message_stop\"",
	))
	var text []string
	var snapshots []Stats
	stats, err := New(f.svc).SendStreamStats(context.Background(), testAgent(), nil, "Hi",
		func(delta string) { text = append(text, delta) },
		nil,
		func(s Stats) { snapshots = append(snapshots, s) },
	)
	if err != nil {
		t.Fatalf("SendStreamStats: %v", err)
	}
	if got := strings.Join(text, ""); got != "Hello" {
		t.Errorf("answer = %q, want Hello", got)
	}
	if stats.TotalTokens == nil || *stats.TotalTokens != 120 {
		t.Errorf("TotalTokens = %v, want 120", stats.TotalTokens)
	}
	if stats.TotalInputTokens == nil || *stats.TotalInputTokens != 70 {
		t.Errorf("TotalInputTokens = %v, want 70", stats.TotalInputTokens)
	}
	if stats.TotalOutputTokens == nil || *stats.TotalOutputTokens != 50 {
		t.Errorf("TotalOutputTokens = %v, want 50", stats.TotalOutputTokens)
	}
	if stats.TPS == nil || *stats.TPS != 42.36 {
		t.Errorf("TPS = %v, want 42.36", stats.TPS)
	}
	if stats.TTFT == nil || *stats.TTFT != 1250 {
		t.Errorf("TTFT = %v, want 1250", stats.TTFT)
	}
	if want := "120 tokens · 42.4 tok/s · TTFT 1.25s"; stats.Line() != want {
		t.Errorf("Line() = %q, want %q", stats.Line(), want)
	}
	// Each event that changes a value reports the stats collected so far:
	// four events, four snapshots, the later ones replacing earlier values.
	if len(snapshots) != 4 {
		t.Fatalf("onStats snapshots = %d, want 4 (%+v)", len(snapshots), snapshots)
	}
	if s := snapshots[0]; s.TotalTokens == nil || *s.TotalTokens != 10 || s.TPS != nil {
		t.Errorf("first snapshot = %+v, want totalTokens 10 and no speed yet", s)
	}
	if s := snapshots[1]; s.TPS == nil || *s.TPS != 5.5 || s.TTFT == nil || *s.TTFT != 100 {
		t.Errorf("second snapshot = %+v, want tps 5.5 and ttft 100", s)
	}
	if s := snapshots[3]; s.TotalTokens == nil || *s.TotalTokens != 120 || s.TPS == nil || *s.TPS != 42.36 {
		t.Errorf("last snapshot = %+v, want totalTokens 120 and tps 42.36", s)
	}
}

// TestSendStreamStatsUsageOnlySumFallback checks a stream with no speed event:
// the stats carry only usage, and when totalTokens is absent but both
// totalInputTokens and totalOutputTokens are present the tokens part is
// their sum. A totalTokens present wins over the sum, and a zero or negative
// count leaves no tokens part.
func TestSendStreamStatsUsageOnlySumFallback(t *testing.T) {
	cases := []struct {
		name   string
		usage  string
		line   string
		total  *float64
		input  *float64
		output *float64
	}{
		{
			name:  "sum fallback",
			usage: `{"totalInputTokens":70,"totalOutputTokens":50}`,
			line:  "120 tokens",
			input: num(70), output: num(50),
		},
		{
			name:  "totalTokens wins",
			usage: `{"totalTokens":999,"totalInputTokens":70,"totalOutputTokens":50}`,
			line:  "999 tokens",
			total: num(999), input: num(70), output: num(50),
		},
		{
			name:  "only input present",
			usage: `{"totalInputTokens":70}`,
			line:  "",
			input: num(70),
		},
		{
			name:   "only output present",
			usage:  `{"totalOutputTokens":50}`,
			line:   "",
			output: num(50),
		},
		{
			name:  "zero totalTokens omitted",
			usage: `{"totalTokens":0,"totalInputTokens":70,"totalOutputTokens":50}`,
			line:  "",
			total: num(0), input: num(70), output: num(50),
		},
		{
			name:  "negative totalTokens omitted",
			usage: `{"totalTokens":-5}`,
			line:  "",
			total: num(-5),
		},
		{
			name:  "zero sum omitted",
			usage: `{"totalInputTokens":0,"totalOutputTokens":0}`,
			line:  "",
			input: num(0), output: num(0),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, streamSSE(
				"id: m1\nevent: text\ndata: \"Answer\"",
				"id: m1\nevent: usage\ndata: "+tc.usage,
				"id: m1\nevent: stop\ndata: \"message_stop\"",
			))
			var onStats int
			stats, err := New(f.svc).SendStreamStats(context.Background(), testAgent(), nil, "Hi",
				nil, nil, func(Stats) { onStats++ })
			if err != nil {
				t.Fatalf("SendStreamStats: %v", err)
			}
			if got := stats.Line(); got != tc.line {
				t.Errorf("Line() = %q, want %q (stats %+v)", got, tc.line, stats)
			}
			if !sameNumber(stats.TotalTokens, tc.total) {
				t.Errorf("TotalTokens = %v, want %v", deref(stats.TotalTokens), deref(tc.total))
			}
			if !sameNumber(stats.TotalInputTokens, tc.input) {
				t.Errorf("TotalInputTokens = %v, want %v", deref(stats.TotalInputTokens), deref(tc.input))
			}
			if !sameNumber(stats.TotalOutputTokens, tc.output) {
				t.Errorf("TotalOutputTokens = %v, want %v", deref(stats.TotalOutputTokens), deref(tc.output))
			}
			if stats.TPS != nil || stats.TTFT != nil {
				t.Errorf("speed stats = %v/%v, want none for a usage-only stream", deref(stats.TPS), deref(stats.TTFT))
			}
			if onStats != 1 {
				t.Errorf("onStats calls = %d, want 1", onStats)
			}
		})
	}
}

// TestSendStreamStatsSpeedOnly checks a stream with only a speed event: the
// stats carry tps and ttft and no usage; a speed part is omitted when its
// field is missing or malformed, and each part alone formats on its own.
func TestSendStreamStatsSpeedOnly(t *testing.T) {
	cases := []struct {
		name  string
		speed string
		line  string
		tps   *float64
		ttft  *float64
	}{
		{name: "tps and ttft", speed: `{"tps":42.36,"ttft":1250}`, line: "42.4 tok/s · TTFT 1.25s", tps: num(42.36), ttft: num(1250)},
		{name: "tps only", speed: `{"tps":12.34}`, line: "12.3 tok/s", tps: num(12.34)},
		{name: "ttft only", speed: `{"tps":null,"ttft":500}`, line: "TTFT 0.50s", ttft: num(500)},
		{name: "zero ttft", speed: `{"ttft":0}`, line: "TTFT 0.00s", ttft: num(0)},
		{name: "zero tps omitted", speed: `{"tps":0,"ttft":50}`, line: "TTFT 0.05s", tps: num(0), ttft: num(50)},
		{name: "negative ttft omitted", speed: `{"tps":3.14,"ttft":-5}`, line: "3.1 tok/s", tps: num(3.14), ttft: num(-5)},
		{name: "unknown fields ignored", speed: `{"duration":1400,"latency":1500}`, line: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, streamSSE(
				"id: m1\nevent: text\ndata: \"Answer\"",
				"id: m1\nevent: speed\ndata: "+tc.speed,
				"id: m1\nevent: stop\ndata: \"message_stop\"",
			))
			stats, err := New(f.svc).SendStreamStats(context.Background(), testAgent(), nil, "Hi", nil, nil, nil)
			if err != nil {
				t.Fatalf("SendStreamStats: %v", err)
			}
			if got := stats.Line(); got != tc.line {
				t.Errorf("Line() = %q, want %q (stats %+v)", got, tc.line, stats)
			}
			if !sameNumber(stats.TPS, tc.tps) {
				t.Errorf("TPS = %v, want %v", deref(stats.TPS), deref(tc.tps))
			}
			if !sameNumber(stats.TTFT, tc.ttft) {
				t.Errorf("TTFT = %v, want %v", deref(stats.TTFT), deref(tc.ttft))
			}
			if stats.TotalTokens != nil || stats.TotalInputTokens != nil || stats.TotalOutputTokens != nil {
				t.Errorf("usage stats = %+v, want none for a speed-only stream", stats)
			}
		})
	}
}

// TestSendStreamStatsMalformedPayloadsIgnored checks that malformed usage and
// speed payloads — a non-JSON body, a JSON array or null, a non-numeric
// field — neither fail the stream nor change the collected stats; a valid
// field in a later event is still collected, and the answer deltas around
// them are delivered.
func TestSendStreamStatsMalformedPayloadsIgnored(t *testing.T) {
	f := newFixture(t, streamSSE(
		"id: m1\nevent: text\ndata: \"Hi\"",
		"id: m1\nevent: usage\ndata: not json at all",
		"id: m1\nevent: usage\ndata: [1,2,3]",
		"id: m1\nevent: usage\ndata: null",
		"id: m1\nevent: usage\ndata: \"a string\"",
		"id: m1\nevent: speed\ndata: {broken",
		"id: m1\nevent: speed\ndata: {\"tps\":\"fast\"}",
		"id: m1\nevent: usage\ndata: {\"totalTokens\":\"many\",\"totalInputTokens\":10}",
		"id: m1\nevent: usage\ndata: {\"totalTokens\":50}",
		"id: m1\nevent: speed\ndata: {\"tps\":20.0,\"ttft\":\"soon\"}",
		"id: m1\nevent: text\ndata: \" there\"",
		"id: m1\nevent: stop\ndata: \"message_stop\"",
	))
	var text []string
	var snapshots int
	stats, err := New(f.svc).SendStreamStats(context.Background(), testAgent(), nil, "Hi",
		func(delta string) { text = append(text, delta) },
		nil,
		func(Stats) { snapshots++ },
	)
	if err != nil {
		t.Fatalf("SendStreamStats: %v, want malformed usage/speed payloads ignored", err)
	}
	if got := strings.Join(text, ""); got != "Hi there" {
		t.Errorf("answer = %q, want Hi there", got)
	}
	if stats.TotalTokens == nil || *stats.TotalTokens != 50 {
		t.Errorf("TotalTokens = %v, want 50", deref(stats.TotalTokens))
	}
	if stats.TotalInputTokens == nil || *stats.TotalInputTokens != 10 {
		t.Errorf("TotalInputTokens = %v, want 10", deref(stats.TotalInputTokens))
	}
	if stats.TotalOutputTokens != nil {
		t.Errorf("TotalOutputTokens = %v, want nil (never sent numerically)", deref(stats.TotalOutputTokens))
	}
	if stats.TPS == nil || *stats.TPS != 20.0 {
		t.Errorf("TPS = %v, want 20", deref(stats.TPS))
	}
	if stats.TTFT != nil {
		t.Errorf("TTFT = %v, want nil (malformed value ignored)", deref(stats.TTFT))
	}
	if want := "50 tokens · 20.0 tok/s"; stats.Line() != want {
		t.Errorf("Line() = %q, want %q", stats.Line(), want)
	}
	// Two payloads changed collected fields: the numeric totalInputTokens and
	// the later totalTokens, then the numeric tps.
	if snapshots != 3 {
		t.Errorf("onStats calls = %d, want 3 (only events with a numeric field)", snapshots)
	}
}

// TestSendStreamStatsMalformedOnlyLeavesNone checks a stream whose only
// usage and speed events are malformed: the call succeeds, carries no stats
// and reports nothing through onStats.
func TestSendStreamStatsMalformedOnlyLeavesNone(t *testing.T) {
	f := newFixture(t, streamSSE(
		"id: m1\nevent: text\ndata: \"Answer\"",
		"id: m1\nevent: usage\ndata: {bad json",
		"id: m1\nevent: speed\ndata: {\"tps\":\"x\",\"ttft\":\"y\"}",
		"id: m1\nevent: stop\ndata: \"message_stop\"",
	))
	var onStats int
	stats, err := New(f.svc).SendStreamStats(context.Background(), testAgent(), nil, "Hi", nil, nil, func(Stats) { onStats++ })
	if err != nil {
		t.Fatalf("SendStreamStats: %v", err)
	}
	if stats.Line() != "" {
		t.Errorf("Line() = %q, want empty for malformed-only stats", stats.Line())
	}
	if stats.TotalTokens != nil || stats.TotalInputTokens != nil || stats.TotalOutputTokens != nil ||
		stats.TPS != nil || stats.TTFT != nil {
		t.Errorf("stats = %+v, want none", stats)
	}
	if onStats != 0 {
		t.Errorf("onStats calls = %d, want 0", onStats)
	}
}

// TestSendStreamStatsNoneForStreamsWithoutEvents checks that a raw
// OpenAI-style choices-delta stream carries no stats even when its chunks
// include usage-looking fields, and that a LobeHub text-only stream carries
// none either; Line is empty and onStats is never called.
func TestSendStreamStatsNoneForStreamsWithoutEvents(t *testing.T) {
	t.Run("raw choices stream", func(t *testing.T) {
		f := newFixture(t, streamSSE(
			`data: {"choices":[{"delta":{"content":"Plain "}}],"usage":{"totalTokens":50}}`,
			`data: {"choices":[{"delta":{"content":"reply"}}],"speed":{"tps":9.5,"ttft":120}}`,
			`data: [DONE]`,
		))
		var onStats int
		stats, err := New(f.svc).SendStreamStats(context.Background(), testAgent(), nil, "Hi", nil, nil, func(Stats) { onStats++ })
		if err != nil {
			t.Fatalf("SendStreamStats: %v", err)
		}
		if stats.Line() != "" {
			t.Errorf("Line() = %q, want empty for a raw choices stream", stats.Line())
		}
		if stats.TotalTokens != nil || stats.TPS != nil || stats.TTFT != nil {
			t.Errorf("stats = %+v, want none for a raw choices stream", stats)
		}
		if onStats != 0 {
			t.Errorf("onStats calls = %d, want 0", onStats)
		}
	})
	t.Run("LobeHub text only", func(t *testing.T) {
		f := newFixture(t, streamSSE(
			"id: m1\nevent: text\ndata: \"Only text\"",
			"id: m1\nevent: stop\ndata: \"message_stop\"",
		))
		var onStats int
		stats, err := New(f.svc).SendStreamStats(context.Background(), testAgent(), nil, "Hi", nil, nil, func(Stats) { onStats++ })
		if err != nil {
			t.Fatalf("SendStreamStats: %v", err)
		}
		if stats.Line() != "" || onStats != 0 {
			t.Errorf("stats = %+v, onStats = %d, want none", stats, onStats)
		}
	})
}

// TestStatsLineFormatting checks the stats line's formatting on its own:
// the three parts joined by " · " with the token count as an integer, tps
// with one decimal and ttft converted from milliseconds to seconds with two
// decimals; missing, zero or negative values drop their part and Stats{}
// formats to "".
func TestStatsLineFormatting(t *testing.T) {
	cases := []struct {
		name  string
		stats Stats
		want  string
	}{
		{name: "empty", stats: Stats{}, want: ""},
		{name: "all parts", stats: Stats{TotalTokens: num(120), TPS: num(42.36), TTFT: num(1250)}, want: "120 tokens · 42.4 tok/s · TTFT 1.25s"},
		{name: "token count integer", stats: Stats{TotalTokens: num(120.4)}, want: "120 tokens"},
		{name: "tps one decimal", stats: Stats{TPS: num(42.0)}, want: "42.0 tok/s"},
		{name: "ttft two decimals", stats: Stats{TTFT: num(1234)}, want: "TTFT 1.23s"},
		{name: "ttft 500 ms", stats: Stats{TTFT: num(500)}, want: "TTFT 0.50s"},
		{name: "tokens and ttft", stats: Stats{TotalTokens: num(7), TTFT: num(50)}, want: "7 tokens · TTFT 0.05s"},
		{name: "tokens and tps", stats: Stats{TotalTokens: num(7), TPS: num(3.14)}, want: "7 tokens · 3.1 tok/s"},
		{name: "sum fallback", stats: Stats{TotalInputTokens: num(70), TotalOutputTokens: num(50)}, want: "120 tokens"},
		{name: "totalTokens over sum", stats: Stats{TotalTokens: num(999), TotalInputTokens: num(70), TotalOutputTokens: num(50)}, want: "999 tokens"},
		{name: "zero count omitted", stats: Stats{TotalTokens: num(0)}, want: ""},
		{name: "negative count omitted", stats: Stats{TotalTokens: num(-3), TPS: num(10)}, want: "10.0 tok/s"},
		{name: "zero sum omitted", stats: Stats{TotalInputTokens: num(0), TotalOutputTokens: num(0)}, want: ""},
		{name: "negative sum omitted", stats: Stats{TotalInputTokens: num(-10), TotalOutputTokens: num(5)}, want: ""},
		{name: "zero tps omitted", stats: Stats{TPS: num(0)}, want: ""},
		{name: "negative tps omitted", stats: Stats{TPS: num(-1)}, want: ""},
		{name: "negative ttft omitted", stats: Stats{TTFT: num(-1)}, want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.stats.Line(); got != tc.want {
				t.Errorf("Line() = %q, want %q", got, tc.want)
			}
		})
	}
}

// sameNumber reports whether got and want hold the same number, both nil or
// both set equal.
func sameNumber(got, want *float64) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	return *got == *want
}

// deref returns the value p points at, or NaN-free descriptive zero for
// error messages when p is nil.
func deref(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}
