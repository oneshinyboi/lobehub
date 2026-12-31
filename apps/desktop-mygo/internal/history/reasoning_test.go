package history_test

import (
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestManagerReadsMessageReasoning checks that message.getMessages rows
// carrying a non-empty reasoning field keep it beside the content answer,
// while rows without one (or with an empty one) leave it empty.
func TestManagerReadsMessageReasoning(t *testing.T) {
	reasoning := "Let me think it through."
	empty := ""
	answer := "The answer"
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetMessages("t-1",
		sessiontest.Message{Id: "m-1", Role: "assistant", Content: &answer, Reasoning: &reasoning},
		sessiontest.Message{Id: "m-2", Role: "user", Content: strptr("Question")},
		sessiontest.Message{Id: "m-3", Role: "assistant", Content: &answer, Reasoning: &empty},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the messages to load", func() bool {
		return m.State().MessagesStatus == history.Ready
	})
	ms := m.State().Messages
	if len(ms) != 3 {
		t.Fatalf("messages = %d, want 3", len(ms))
	}
	if ms[0].Reasoning != reasoning || ms[0].Content != answer {
		t.Errorf("assistant message = %+v, want content %q with reasoning %q", ms[0], answer, reasoning)
	}
	if ms[1].Reasoning != "" {
		t.Errorf("user message reasoning = %q, want empty", ms[1].Reasoning)
	}
	if ms[2].Reasoning != "" || ms[2].Content != answer {
		t.Errorf("assistant message without reasoning = %+v, want content %q and empty reasoning", ms[2], answer)
	}
}
