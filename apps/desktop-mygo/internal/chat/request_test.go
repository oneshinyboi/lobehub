package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// TestSendPostsReasoningParams checks the chat request body carries the
// reasoning parameters the agent holds, as LobeHub's chat payload carries
// them: reasoning_effort for the effort level and thinking {type} when the
// model's effort switches thinking. An agent with neither sends neither key.
func TestSendPostsReasoningParams(t *testing.T) {
	stream := func(w http.ResponseWriter, r *http.Request, n int) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		sse(w, `data: [DONE]`)
	}
	tests := []struct {
		name        string
		agent       Agent
		wantEffort  string
		wantThink   string
		noEffortKey bool
		noThinkKey  bool
	}{
		{
			name: "effort with thinking enabled",
			agent: Agent{
				Provider: "deepseek", Model: "deepseek-v4-pro",
				ReasoningEffort: "max", Thinking: "enabled",
			},
			wantEffort: `"max"`,
			wantThink:  `{"type":"enabled"}`,
		},
		{
			name: "thinking disabled at Off carries no effort",
			agent: Agent{
				Provider: "deepseek", Model: "deepseek-v4-pro",
				Thinking: "disabled",
			},
			wantThink:   `{"type":"disabled"}`,
			noEffortKey: true,
		},
		{
			name: "model without a reasoning control sends neither",
			agent: Agent{
				Provider: "openai", Model: "gpt-4o",
				SystemRole: "You are helpful.",
			},
			noEffortKey: true,
			noThinkKey:  true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, stream)
			if err := New(f.svc).Send(context.Background(), tc.agent, nil, "Hi", func(string) {}); err != nil {
				t.Fatalf("Send: %v", err)
			}
			calls := f.chatCalls()
			if len(calls) != 1 {
				t.Fatalf("chat requests = %d, want 1", len(calls))
			}
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(calls[0].Body, &raw); err != nil {
				t.Fatalf("decode body: %v; body %s", err, calls[0].Body)
			}
			effort, hasEffort := raw["reasoning_effort"]
			if tc.noEffortKey {
				if hasEffort {
					t.Errorf("reasoning_effort = %s, want the key absent", effort)
				}
			} else if !hasEffort || string(effort) != tc.wantEffort {
				t.Errorf("reasoning_effort = %s, want %s", effort, tc.wantEffort)
			}
			think, hasThink := raw["thinking"]
			if tc.noThinkKey {
				if hasThink {
					t.Errorf("thinking = %s, want the key absent", think)
				}
			} else if !hasThink || string(think) != tc.wantThink {
				t.Errorf("thinking = %s, want %s", think, tc.wantThink)
			}
		})
	}
}
