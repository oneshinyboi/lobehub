package history_test

import (
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestManagerLoadsMessagePerformance checks that message.getMessages' parser
// reads each message's recorded generation speed into
// history.Message.Performance: the canonical metadata.performance object's
// tps and ttft, the deprecated flat fields beside it when the object is
// absent, keeping whichever number a field carries, and nil for a message
// with no metadata, one whose metadata carries no speed and one whose
// values are not numbers.
func TestManagerLoadsMessagePerformance(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetMessages("t-1",
		sessiontest.Message{
			Id:      "m-1",
			Role:    "assistant",
			Content: strptr("Answer"),
			Metadata: map[string]any{
				"performance": map[string]any{"tps": 42.5, "ttft": 1250, "duration": 3000, "latency": 4000},
			},
		},
		sessiontest.Message{
			Id:       "m-2",
			Role:     "assistant",
			Content:  strptr("Plain answer"),
			Metadata: map[string]any{"tps": 12.25, "ttft": 500},
		},
		sessiontest.Message{
			Id:       "m-3",
			Role:     "assistant",
			Content:  strptr("No speed"),
			Metadata: map[string]any{"performance": map[string]any{"duration": 3000}},
		},
		sessiontest.Message{
			Id:      "m-4",
			Role:    "assistant",
			Content: strptr("Malformed speed"),
			Metadata: map[string]any{
				"performance": map[string]any{"tps": "fast", "ttft": 1200},
			},
		},
		sessiontest.Message{Id: "m-5", Role: "user", Content: strptr("Question")},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the messages to load", func() bool {
		return m.State().MessagesStatus == history.Ready
	})
	st := m.State()
	if len(st.Messages) != 5 {
		t.Fatalf("messages = %d, want 5", len(st.Messages))
	}
	perf := st.Messages[0].Performance
	if perf == nil || perf.TPS == nil || *perf.TPS != 42.5 || perf.TTFT == nil || *perf.TTFT != 1250 {
		t.Errorf("metadata.performance = %+v, want tps 42.5 and ttft 1250", perf)
	}
	flat := st.Messages[1].Performance
	if flat == nil || flat.TPS == nil || *flat.TPS != 12.25 || flat.TTFT == nil || *flat.TTFT != 500 {
		t.Errorf("flat metadata speed = %+v, want tps 12.25 and ttft 500", flat)
	}
	if got := st.Messages[2].Performance; got != nil {
		t.Errorf("performance without tps or ttft = %+v, want nil", got)
	}
	partial := st.Messages[3].Performance
	if partial == nil || partial.TPS != nil || partial.TTFT == nil || *partial.TTFT != 1200 {
		t.Errorf("partly malformed performance = %+v, want only ttft 1200", partial)
	}
	if got := st.Messages[4].Performance; got != nil {
		t.Errorf("user message performance = %+v, want nil", got)
	}
}
