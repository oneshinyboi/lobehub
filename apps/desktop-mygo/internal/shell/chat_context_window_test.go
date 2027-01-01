package shell

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/catalogs"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// percentShownOutsideTitleBar reports whether the window shows a percentage
// in its content: a chat percentage such as the context-window indicator's
// "12%", not the title bar's zoom level above the content.
func percentShownOutsideTitleBar(tt *ui.Tester) bool {
	for _, a := range tt.AccessAll() {
		if strings.Contains(a.Name, "%") && a.Bounds.Y >= TitleBarHeight {
			return true
		}
	}
	return false
}

// contextWindowIndicator returns the composer's context-window indicator: the
// status element whose name is the rounded percentage ("12%"), present on
// every open chat whose current model card states a context window.
func contextWindowIndicator(tt *ui.Tester) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleStatus && strings.HasSuffix(a.Name, "%") {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// mustContextWindowIndicator returns the indicator's accessible node and
// fails the test when it is absent.
func mustContextWindowIndicator(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	node, ok := contextWindowIndicator(tt)
	if !ok {
		t.Fatalf("context-window indicator missing; texts %q", tt.Texts())
	}
	return node
}

// contextRingRect returns the box the indicator's 0..100 ring is drawn in: the
// 14 DIP ring at the badge's left inside its padding (6 DIP inline, 2 block),
// with a little slack either side and stopping before the percent label. The
// darkest pixel in it tells an empty track (the border colour, a light grey)
// from a filled arc (the text colour, near black).
func contextRingRect(node ui.AccessInfo) ui.Rect {
	return ui.Rect{X: node.Bounds.X + 4, Y: node.Bounds.Y, W: 18, H: node.Bounds.H}
}

// contextWindowFixture starts the session fixture with the agent signing in
// and one agent that has a model whose catalog card carries a context window.
func contextWindowFixture(t *testing.T, configure func(*sessiontest.Server)) *sessionFixture {
	t.Helper()
	return newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		if configure != nil {
			configure(s)
		}
	})
}

// replyUsageStats returns ChatStats whose usage event reports totalTokens.
func replyUsageStats(totalTokens int) sessiontest.ChatStats {
	return sessiontest.ChatStats{Usage: map[string]any{"totalTokens": totalTokens}}
}

// TestShellChatContextWindowShowsPercentAndTooltip checks that a new chat with
// a model whose card states a context window shows the chat-context-window
// indicator at 0% — the ring's border track alone, the 0% label and the
// tooltip "Context window: 0 / 128,000 tokens" — and that a reply whose usage
// event reported 15,360 tokens on the 128,000-token GPT-4o card turns it to
// "12%" with the tooltip "Context window: 15,360 / 128,000 tokens": at the
// end of the control bar under the composer, right of the approval-mode
// control. Hovering and focusing it show that tooltip.
func TestShellChatContextWindowShowsPercentAndTooltip(t *testing.T) {
	f := contextWindowFixture(t, func(s *sessiontest.Server) {
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Certainly."})
		s.SetLobeChatStats(replyUsageStats(15360))
	})
	openChat(t, f, "Researcher")

	// A new chat has no reply usage yet, and the indicator is there from the
	// first message on at 0%: LobeHub keeps its context ring visible at
	// every usage level.
	zero := mustContextWindowIndicator(t, f.tt)
	if zero.Name != "0%" {
		t.Errorf("indicator name in a new chat = %q, want %q", zero.Name, "0%")
	}
	const zeroTooltip = "Context window: 0 / 128,000 tokens"
	if zero.Description != zeroTooltip {
		t.Errorf("indicator description in a new chat = %q, want %q", zero.Description, zeroTooltip)
	}
	if !f.tt.HasExactText("0%") {
		t.Errorf("0%% text not shown in a new chat; texts %q", f.tt.Texts())
	}
	// At 0% the ring is its border track alone (a light grey) — no filled
	// arc in the dark usage tone.
	if min := minChannelSum(f.tt.Image(), contextRingRect(zero)); min < 500 {
		t.Errorf("new chat's ring darkest channel sum = %d, want the empty track only (no filled arc)", min)
	} else if min > 720 {
		t.Errorf("new chat's ring darkest channel sum = %d, want the ring's border track drawn", min)
	}

	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the reply and its context-window indicator", func() bool {
		node, ok := contextWindowIndicator(f.tt)
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("Certainly") && ok && node.Name == "12%"
	})

	node := mustContextWindowIndicator(t, f.tt)
	// With usage the ring fills its arc in the usage tone (the theme's text
	// colour below 70%).
	if min := minChannelSum(f.tt.Image(), contextRingRect(node)); min > 300 {
		t.Errorf("12%% ring darkest channel sum = %d, want the filled arc painted", min)
	}
	if node.Name != "12%" {
		t.Errorf("indicator name = %q, want %q", node.Name, "12%")
	}
	const tooltip = "Context window: 15,360 / 128,000 tokens"
	if node.Description != tooltip {
		t.Errorf("indicator description = %q, want %q", node.Description, tooltip)
	}
	if !f.tt.HasExactText("12%") {
		t.Errorf("percent text 12%% not shown; texts %q", f.tt.Texts())
	}

	// It sits in the control bar under the composer, at the bar's right end:
	// right of the approval-mode control and below the Message field.
	approval, ok := f.tt.AccessByRole(ui.RoleButton, approvalModeAutoRunLabel)
	if !ok {
		t.Fatalf("approval-mode control missing; texts %q", f.tt.Texts())
	}
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message field missing; texts %q", f.tt.Texts())
	}
	if gap := node.Bounds.X - (approval.Bounds.X + approval.Bounds.W); gap < -0.5 {
		t.Errorf("indicator at x=%.1f overlaps the approval-mode control ending at x=%.1f",
			node.Bounds.X, approval.Bounds.X+approval.Bounds.W)
	}
	if node.Bounds.Y < msg.Bounds.Y+msg.Bounds.H {
		t.Errorf("indicator at y=%.1f is not below the Message field ending at y=%.1f",
			node.Bounds.Y, msg.Bounds.Y+msg.Bounds.H)
	}
	if dy := node.Bounds.Center().Y - approval.Bounds.Center().Y; dy < -4 || dy > 4 {
		t.Errorf("indicator center y=%.1f is not on the approval-mode control's row center y=%.1f",
			node.Bounds.Center().Y, approval.Bounds.Center().Y)
	}

	// Hovering the indicator shows the tooltip.
	if err := f.tt.Hover("12%"); err != nil {
		t.Fatalf("hover the indicator: %v", err)
	}
	f.tt.Advance(time.Second)
	if _, ok := f.tt.AccessByRole(ui.RoleTooltip, tooltip); !ok {
		t.Errorf("tooltip %q not shown on hover; access %+v", tooltip, f.tt.AccessAll())
	}

	// Moving the pointer away hides the tooltip, and keyboard focus shows it
	// again at once.
	f.tt.MoveTo(ui.Point{X: 1, Y: 1})
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleTooltip, tooltip); ok {
		t.Errorf("tooltip still shown after the pointer left it")
	}
	if err := f.tt.Focus("12%"); err != nil {
		t.Fatalf("focus the indicator: %v", err)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTooltip, tooltip); !ok {
		t.Errorf("tooltip %q not shown on keyboard focus; texts %q", tooltip, f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatContextWindowHidden checks that the indicator stays absent
// when the current model's context window is unknown: a model whose catalog
// card states no context window, a model outside the catalog, and an agent
// with no model chosen. Each stays absent on the new chat and after a reply
// that reported usage.
func TestShellChatContextWindowHidden(t *testing.T) {
	cases := []struct {
		name     string
		provider string
		model    string
	}{
		{name: "model card without a context window", provider: "higress", model: "Baichuan4-Air"},
		{name: "model outside the catalog", provider: "openai", model: "my-local-model"},
		{name: "agent without a model"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSessionFixture(t, func(s *sessiontest.Server) {
				s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
				s.SetAgents(chatAgent("agt-1", "Researcher", tc.provider, tc.model, ""))
				s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Answer"})
				s.SetLobeChatStats(replyUsageStats(15360))
			})
			openChat(t, f, "Researcher")
			if node, ok := contextWindowIndicator(f.tt); ok {
				t.Errorf("context-window indicator shown in a new chat for %s/%s: %+v", tc.provider, tc.model, node)
			}
			if percentShownOutsideTitleBar(f.tt) {
				t.Errorf("a percentage shown in a new chat; texts %q", f.tt.Texts())
			}
			if tc.provider == "" {
				// An agent with no model cannot send a reply: the new chat
				// covers the case.
				return
			}
			sendChatMessage(t, f, "Hello")
			eventually(t, f.tt, "the reply to finish", func() bool {
				return !f.sh.chatStreaming.Peek() && f.tt.HasExactText("Answer")
			})
			if node, ok := contextWindowIndicator(f.tt); ok {
				t.Errorf("context-window indicator shown for %s/%s: %+v", tc.provider, tc.model, node)
			}
			if u := f.tt.Untracked(); len(u) > 0 {
				t.Errorf("signals read once, outside any binding, at %v", u)
			}
		})
	}
}

// TestShellChatContextWindowZeroWithoutUsage checks that the indicator reads
// 0% with the tooltip "Context window: 0 / N tokens" and the ring's track
// alone wherever the open conversation has no reply usage: a new chat, a
// saved conversation whose replies reported none, and a reply that reported
// no usage.
func TestShellChatContextWindowZeroWithoutUsage(t *testing.T) {
	const zeroTooltip = "Context window: 0 / 128,000 tokens"
	checkZero := func(t *testing.T, tt *ui.Tester, what string) {
		t.Helper()
		node := mustContextWindowIndicator(t, tt)
		if node.Name != "0%" {
			t.Errorf("indicator for %s = %q, want %q", what, node.Name, "0%")
		}
		if node.Description != zeroTooltip {
			t.Errorf("indicator description for %s = %q, want %q", what, node.Description, zeroTooltip)
		}
		if !tt.HasExactText("0%") {
			t.Errorf("0%% text not shown for %s; texts %q", what, tt.Texts())
		}
		if min := minChannelSum(tt.Image(), contextRingRect(node)); min < 500 {
			t.Errorf("%s ring darkest channel sum = %d, want the empty track only (no filled arc)", what, min)
		} else if min > 720 {
			t.Errorf("%s ring darkest channel sum = %d, want the ring's border track drawn", what, min)
		}
	}

	t.Run("new chat", func(t *testing.T) {
		f := contextWindowFixture(t, nil)
		openChat(t, f, "Researcher")
		checkZero(t, f.tt, "a new chat")
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})

	t.Run("saved conversation without usage", func(t *testing.T) {
		f := contextWindowFixture(t, func(s *sessiontest.Server) {
			s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("Saved chat")})
			s.SetMessages("t-1",
				sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Saved question")},
				sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Saved answer")},
			)
		})
		openChat(t, f, "Researcher")
		selectConversation(t, f, "Saved chat", "Saved answer")
		checkZero(t, f.tt, "a saved conversation without usage")
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})

	t.Run("reply without usage", func(t *testing.T) {
		f := contextWindowFixture(t, func(s *sessiontest.Server) {
			s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Plain reply"})
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "Hello")
		eventually(t, f.tt, "the reply to finish", func() bool {
			return !f.sh.chatStreaming.Peek() && f.tt.HasExactText("Plain reply")
		})
		checkZero(t, f.tt, "a reply without usage")
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})
}

// TestShellChatContextWindowStreamingUsageEvent checks that the indicator
// follows the reply's usage event as it arrives: it shows 12% while the
// reply still streams once the usage event reported 15,360 tokens, stays
// after the reply completes, and updates when a later reply reports 30,720
// tokens (24%).
func TestShellChatContextWindowStreamingUsageEvent(t *testing.T) {
	f := contextWindowFixture(t, func(s *sessiontest.Server) {
		s.SetLobeChatDeltas(
			sessiontest.ChatDelta{Content: "First "},
			sessiontest.ChatDelta{Content: "reply."},
		)
		s.SetLobeChatStats(replyUsageStats(15360))
		s.HoldChatAfterStats()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")

	eventually(t, f.tt, "the usage event and the indicator while the reply streams", func() bool {
		node, ok := contextWindowIndicator(f.tt)
		return f.sh.chatStreaming.Peek() && ok && node.Name == "12%"
	})

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the reply to complete with its indicator", func() bool {
		node, ok := contextWindowIndicator(f.tt)
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("reply.") && ok && node.Name == "12%"
	})

	// A later reply reporting a larger usage updates the indicator.
	f.stub.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Second reply."})
	f.stub.SetLobeChatStats(replyUsageStats(30720))
	sendChatMessage(t, f, "More")
	eventually(t, f.tt, "the updated indicator after the second reply", func() bool {
		node, ok := contextWindowIndicator(f.tt)
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("Second reply.") &&
			ok && node.Name == "24%" &&
			node.Description == "Context window: 30,720 / 128,000 tokens"
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatContextWindowModelChange checks that changing the model
// changes the indicator's percentage against the new model's context window:
// a chip pick in a conversation updates it (15,360 on CometAPI DeepSeek
// Chat's 64,000 is 24%, on GPT-5 Mini's 400,000 is 4%), and a saved
// conversation pinned to a model uses that model's window.
func TestShellChatContextWindowModelChange(t *testing.T) {
	t.Run("chip pick", func(t *testing.T) {
		f := contextWindowFixture(t, func(s *sessiontest.Server) {
			s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Reply"})
			s.SetLobeChatStats(replyUsageStats(15360))
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "Hello")
		eventually(t, f.tt, "the reply and its 12 percent indicator", func() bool {
			node, ok := contextWindowIndicator(f.tt)
			return !f.sh.chatStreaming.Peek() && ok && node.Name == "12%"
		})

		pickModel(t, f.tt, "deepseek-chat", "DeepSeek Chat")
		eventually(t, f.tt, "the indicator on the picked model's context window", func() bool {
			node, ok := contextWindowIndicator(f.tt)
			return ok && node.Name == "24%" &&
				node.Description == "Context window: 15,360 / 64,000 tokens"
		})

		pickModel(t, f.tt, "gpt-5-mini", "GPT-5 Mini")
		eventually(t, f.tt, "the indicator on the next picked model's context window", func() bool {
			node, ok := contextWindowIndicator(f.tt)
			return ok && node.Name == "4%" &&
				node.Description == "Context window: 15,360 / 400,000 tokens"
		})
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})

	t.Run("saved conversation pin", func(t *testing.T) {
		f := contextWindowFixture(t, func(s *sessiontest.Server) {
			s.SetTopics("agt-1", sessiontest.Topic{
				Id:       "t-1",
				Title:    strptr("Pinned chat"),
				Model:    strptr("deepseek-chat"),
				Provider: strptr("cometapi"),
			})
			s.SetMessages("t-1",
				sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Saved question")},
				sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Saved answer"),
					Usage: map[string]any{"totalTokens": 15360}},
			)
		})
		openChat(t, f, "Researcher")
		selectConversation(t, f, "Pinned chat", "Saved answer")
		eventually(t, f.tt, "the indicator on the pinned model's context window", func() bool {
			node, ok := contextWindowIndicator(f.tt)
			return ok && node.Name == "24%"
		})

		pickModel(t, f.tt, "gpt-5-mini", "GPT-5 Mini")
		eventually(t, f.tt, "the indicator after re-pinning the conversation", func() bool {
			node, ok := contextWindowIndicator(f.tt)
			return ok && node.Name == "4%" &&
				node.Description == "Context window: 15,360 / 400,000 tokens"
		})
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})
}

// TestShellChatContextWindowTopicSwitch checks that selecting a saved
// conversation shows the indicator for its saved reply usage (15,360 tokens
// on GPT-4o's 128,000 tokens is 12%), shows 0% for a conversation whose reply
// reported no usage, uses a pinned conversation's model window (15,360 on
// DeepSeek Chat's 64,000 is 24%), and returns to 12% when switching back; a
// new chat shows 0% too.
func TestShellChatContextWindowTopicSwitch(t *testing.T) {
	f := contextWindowFixture(t, func(s *sessiontest.Server) {
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-used", Title: strptr("Used chat")},
			sessiontest.Topic{Id: "t-unused", Title: strptr("Unused chat")},
			sessiontest.Topic{
				Id:       "t-pinned",
				Title:    strptr("Pinned chat"),
				Model:    strptr("deepseek-chat"),
				Provider: strptr("cometapi"),
			},
		)
		s.SetMessages("t-used",
			sessiontest.Message{Id: "m-u1", Role: "user", Content: strptr("Question one")},
			sessiontest.Message{Id: "m-u2", Role: "assistant", Content: strptr("Answer one"),
				Usage: map[string]any{"totalTokens": 15360}},
		)
		s.SetMessages("t-unused",
			sessiontest.Message{Id: "m-n1", Role: "user", Content: strptr("Question two")},
			sessiontest.Message{Id: "m-n2", Role: "assistant", Content: strptr("Answer two")},
		)
		s.SetMessages("t-pinned",
			sessiontest.Message{Id: "m-p1", Role: "user", Content: strptr("Question three")},
			sessiontest.Message{Id: "m-p2", Role: "assistant", Content: strptr("Answer three"),
				Usage: map[string]any{"totalTokens": 15360}},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("Used chat") && f.tt.HasExactText("Unused chat") && f.tt.HasExactText("Pinned chat")
	})
	if node, ok := contextWindowIndicator(f.tt); !ok || node.Name != "0%" ||
		node.Description != "Context window: 0 / 128,000 tokens" {
		t.Fatalf("new chat's indicator = %+v (present %v), want 0%% / Context window: 0 / 128,000 tokens", node, ok)
	}

	selectConversation(t, f, "Used chat", "Answer one")
	node := mustContextWindowIndicator(t, f.tt)
	if node.Name != "12%" || node.Description != "Context window: 15,360 / 128,000 tokens" {
		t.Errorf("indicator for Used chat = %q / %q, want 12%% / Context window: 15,360 / 128,000 tokens",
			node.Name, node.Description)
	}

	selectConversation(t, f, "Unused chat", "Answer two")
	node = mustContextWindowIndicator(t, f.tt)
	if node.Name != "0%" || node.Description != "Context window: 0 / 128,000 tokens" {
		t.Errorf("indicator for Unused chat = %q / %q, want 0%% / Context window: 0 / 128,000 tokens",
			node.Name, node.Description)
	}

	selectConversation(t, f, "Pinned chat", "Answer three")
	node = mustContextWindowIndicator(t, f.tt)
	if node.Name != "24%" || node.Description != "Context window: 15,360 / 64,000 tokens" {
		t.Errorf("indicator for Pinned chat = %q / %q, want 24%% / Context window: 15,360 / 64,000 tokens",
			node.Name, node.Description)
	}

	selectConversation(t, f, "Used chat", "Answer one")
	node = mustContextWindowIndicator(t, f.tt)
	if node.Name != "12%" {
		t.Errorf("indicator after switching back = %q, want 12%%", node.Name)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatContextWindowNewChatAndClear checks that the indicator falls
// back to 0% — its track ring, the 0% label and the 0-token tooltip — when
// the chat returns to a new chat (New chat) and when the conversation is
// cleared (Clear): a saved conversation with a usage total shows its percent
// first.
func TestShellChatContextWindowNewChatAndClear(t *testing.T) {
	const zeroTooltip = "Context window: 0 / 128,000 tokens"
	newFixture := func(t *testing.T) *sessionFixture {
		t.Helper()
		return contextWindowFixture(t, func(s *sessiontest.Server) {
			s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
			s.SetMessages("t-1",
				sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")},
				sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Old answer"),
					Usage: map[string]any{"totalTokens": 15360}},
			)
		})
	}

	t.Run("New chat", func(t *testing.T) {
		f := newFixture(t)
		openChat(t, f, "Researcher")
		selectConversation(t, f, "First chat", "Old answer")
		node := mustContextWindowIndicator(t, f.tt)
		if node.Name != "12%" {
			t.Errorf("indicator before New chat = %q, want 12%%", node.Name)
		}

		if err := f.tt.Click("New chat"); err != nil {
			t.Fatalf("click New chat: %v", err)
		}
		eventually(t, f.tt, "the indicator to fall back to 0% for the new chat", func() bool {
			node, ok := contextWindowIndicator(f.tt)
			return ok && node.Name == "0%" && node.Description == zeroTooltip && f.sh.chatTopicId.Peek() == ""
		})
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})

	t.Run("Clear", func(t *testing.T) {
		f := newFixture(t)
		openChat(t, f, "Researcher")
		selectConversation(t, f, "First chat", "Old answer")
		node := mustContextWindowIndicator(t, f.tt)
		if node.Name != "12%" {
			t.Errorf("indicator before Clear = %q, want 12%%", node.Name)
		}

		openClearDialog(t, f.tt)
		confirmClear(t, f.tt)
		waitCleared(t, f, "Researcher")
		node, ok := contextWindowIndicator(f.tt)
		if !ok || node.Name != "0%" || node.Description != zeroTooltip {
			t.Errorf("indicator after Clear = %+v (present %v), want 0%% / %s", node, ok, zeroTooltip)
		}
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})
}

// TestShellChatContextWindowMath checks the percentage and token formatting:
// usage.totalTokens / contextWindowTokens rounded and clamped to 0..100, the
// reply token total read as totalTokens or the input+output sum, and the
// tooltip's thousands separators.
func TestShellChatContextWindowMath(t *testing.T) {
	percentCases := []struct {
		used, limit float64
		want        int
	}{
		{used: 15360, limit: 128000, want: 12},
		{used: 15360, limit: 64000, want: 24},
		{used: 15360, limit: 400000, want: 4},
		{used: 1, limit: 1000000, want: 0},
		{used: 200000, limit: 128000, want: 100},
		{used: 64000, limit: 128000, want: 50},
	}
	for _, tc := range percentCases {
		if got := contextWindowPercent(tc.used, tc.limit); got != tc.want {
			t.Errorf("contextWindowPercent(%v, %v) = %d, want %d", tc.used, tc.limit, got, tc.want)
		}
	}

	formatCases := map[float64]string{
		0:       "0",
		7:       "7",
		15360:   "15,360",
		128000:  "128,000",
		1000000: "1,000,000",
	}
	for value, want := range formatCases {
		if got := formatTokens(value); got != want {
			t.Errorf("formatTokens(%v) = %q, want %q", value, got, want)
		}
	}

	num := func(v float64) *float64 { return &v }
	tokenCases := []struct {
		name  string
		stats chat.Stats
		want  float64
		ok    bool
	}{
		{name: "totalTokens", stats: chat.Stats{TotalTokens: num(120)}, want: 120, ok: true},
		{name: "input plus output", stats: chat.Stats{TotalInputTokens: num(70), TotalOutputTokens: num(50)}, want: 120, ok: true},
		{name: "totalTokens wins", stats: chat.Stats{TotalTokens: num(999), TotalInputTokens: num(70), TotalOutputTokens: num(50)}, want: 999, ok: true},
		{name: "zero totalTokens", stats: chat.Stats{TotalTokens: num(0)}},
		{name: "no usage", stats: chat.Stats{}},
	}
	for _, tc := range tokenCases {
		got, ok := replyTokens(tc.stats)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("%s: replyTokens = %v, %v; want %v, %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

// TestShellChatContextWindowCatalogLimit checks the embedded model catalog
// carries the contextWindowTokens the indicator divides by: 128000 on
// openai/gpt-4o, 64000 on cometapi/deepseek-chat, and none on
// higress/Baichuan4-Air's card.
func TestShellChatContextWindowCatalogLimit(t *testing.T) {
	cases := []struct {
		provider, model string
		want            int
		ok              bool
	}{
		{provider: "openai", model: "gpt-4o", want: 128000, ok: true},
		{provider: "cometapi", model: "deepseek-chat", want: 64000, ok: true},
		{provider: "cometapi", model: "gpt-5-mini", want: 400000, ok: true},
		{provider: "higress", model: "Baichuan4-Air", want: 0, ok: true},
		{provider: "openai", model: "my-local-model", ok: false},
	}
	for _, tc := range cases {
		card, found := catalogs.LookupModel(tc.provider, tc.model)
		if found != tc.ok {
			t.Errorf("LookupModel(%q, %q) found = %v, want %v", tc.provider, tc.model, found, tc.ok)
			continue
		}
		if found && card.ContextWindowTokens != tc.want {
			t.Errorf("LookupModel(%q, %q).ContextWindowTokens = %d, want %d",
				tc.provider, tc.model, card.ContextWindowTokens, tc.want)
		}
	}
}
