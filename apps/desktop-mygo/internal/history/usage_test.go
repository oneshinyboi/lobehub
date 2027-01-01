package history_test

import (
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestManagerLoadsMessageUsage checks the message.getMessages parser reads
// each message's usage field — ModelUsage's totalTokens, totalInputTokens and
// totalOutputTokens — into history.Message.Usage, and leaves it nil for a
// message without usage, a usage object carrying no number, and a usage field
// whose values are not numbers.
func TestManagerLoadsMessageUsage(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetMessages("t-1",
		sessiontest.Message{
			Id:      "m-1",
			Role:    "user",
			Content: strptr("Question"),
		},
		sessiontest.Message{
			Id:      "m-2",
			Role:    "assistant",
			Content: strptr("Answer"),
			Usage: map[string]any{
				"totalTokens":       15360,
				"totalInputTokens":  15000,
				"totalOutputTokens": 360,
			},
		},
		sessiontest.Message{
			Id:      "m-3",
			Role:    "assistant",
			Content: strptr("No usage"),
		},
		sessiontest.Message{
			Id:      "m-4",
			Role:    "assistant",
			Content: strptr("Input and output only"),
			Usage:   map[string]any{"totalInputTokens": 70, "totalOutputTokens": 50},
		},
		sessiontest.Message{
			Id:      "m-5",
			Role:    "assistant",
			Content: strptr("Malformed usage"),
			Usage:   map[string]any{"totalTokens": "many"},
		},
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

	if st.Messages[0].Usage != nil {
		t.Errorf("user message usage = %+v, want nil", st.Messages[0].Usage)
	}
	usage := st.Messages[1].Usage
	if usage == nil || usage.TotalTokens == nil || *usage.TotalTokens != 15360 ||
		usage.TotalInputTokens == nil || *usage.TotalInputTokens != 15000 ||
		usage.TotalOutputTokens == nil || *usage.TotalOutputTokens != 360 {
		t.Errorf("assistant message usage = %+v, want totalTokens 15360, totalInputTokens 15000, totalOutputTokens 360", usage)
	}
	if st.Messages[2].Usage != nil {
		t.Errorf("message without usage = %+v, want nil", st.Messages[2].Usage)
	}
	partial := st.Messages[3].Usage
	if partial == nil || partial.TotalTokens != nil ||
		partial.TotalInputTokens == nil || *partial.TotalInputTokens != 70 ||
		partial.TotalOutputTokens == nil || *partial.TotalOutputTokens != 50 {
		t.Errorf("input/output usage = %+v, want totalInputTokens 70, totalOutputTokens 50, totalTokens nil", partial)
	}
	if st.Messages[4].Usage != nil {
		t.Errorf("malformed usage = %+v, want nil", st.Messages[4].Usage)
	}
}
