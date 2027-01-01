package history_test

import (
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestManagerReadsMessageReasoning checks that message.getMessages rows keep
// the reasoning text beside the content answer for the server's real
// ModelReasoning object shape ({"content":"...","duration":...}) and for a
// plain JSON string (the compatibility shape), while rows without reasoning
// or with an empty content leave it empty. The object's duration — the
// milliseconds its reasoning took — is kept with the text; the plain-string
// shape has none.
func TestManagerReadsMessageReasoning(t *testing.T) {
	const objectReasoning = "Let me think it through."
	const stringReasoning = "Legacy plain-string reasoning."
	const answer = "The answer"
	const empty = ""
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetMessages("t-1",
		sessiontest.Message{
			Id: "m-1", Role: "assistant", Content: strptr(answer),
			Reasoning: &sessiontest.ModelReasoning{Content: objectReasoning, Duration: 1200},
		},
		sessiontest.Message{Id: "m-2", Role: "user", Content: strptr("Question")},
		sessiontest.Message{
			Id: "m-3", Role: "assistant", Content: strptr(answer),
			ReasoningText: strptr(stringReasoning),
		},
		sessiontest.Message{
			Id: "m-4", Role: "assistant", Content: strptr(answer),
			Reasoning: &sessiontest.ModelReasoning{Content: empty, Duration: 10},
		},
	)
	svc := newSignedIn(t, stub)
	m := history.New(svc)
	t.Cleanup(m.Close)

	m.LoadMessages("agt-1", "t-1", "First chat")
	eventually(t, "the messages to load", func() bool {
		return m.State().MessagesStatus == history.Ready
	})
	ms := m.State().Messages
	if len(ms) != 4 {
		t.Fatalf("messages = %d, want 4", len(ms))
	}
	if ms[0].Reasoning != objectReasoning || ms[0].Content != answer {
		t.Errorf("ModelReasoning object message = %+v, want content %q with reasoning %q", ms[0], answer, objectReasoning)
	}
	if ms[0].ReasoningDuration != 1200 {
		t.Errorf("ModelReasoning duration = %d, want 1200", ms[0].ReasoningDuration)
	}
	if ms[1].Reasoning != "" || ms[1].ReasoningDuration != 0 {
		t.Errorf("user message reasoning = %q (duration %d), want none", ms[1].Reasoning, ms[1].ReasoningDuration)
	}
	if ms[2].Reasoning != stringReasoning || ms[2].Content != answer {
		t.Errorf("plain-string reasoning message = %+v, want content %q with reasoning %q", ms[2], answer, stringReasoning)
	}
	if ms[2].ReasoningDuration != 0 {
		t.Errorf("plain-string reasoning duration = %d, want 0", ms[2].ReasoningDuration)
	}
	if ms[3].Reasoning != "" || ms[3].Content != answer {
		t.Errorf("empty reasoning message = %+v, want content %q and empty reasoning", ms[3], answer)
	}
}
