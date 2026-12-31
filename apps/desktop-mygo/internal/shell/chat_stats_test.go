package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// chatStatsTexts returns the window's texts that look like a reply stats
// line: a token count, a tok/s speed or a TTFT time.
func chatStatsTexts(tt *ui.Tester) []string {
	var out []string
	for _, text := range tt.Texts() {
		if strings.Contains(text, " tokens") || strings.Contains(text, " tok/s") || strings.Contains(text, "TTFT ") {
			out = append(out, text)
		}
	}
	return out
}

// usageSpeedStats returns the Stats objects of a usage event with
// totalTokens and a speed event with tps and ttft.
func usageSpeedStats(totalTokens int, tps float64, ttft int) sessiontest.ChatStats {
	return sessiontest.ChatStats{
		Usage: map[string]any{"totalTokens": totalTokens},
		Speed: map[string]any{"tps": tps, "ttft": ttft},
	}
}

// TestShellChatStatsLineAfterReply checks that a completed streamed reply
// shows the stats line the server's usage and speed events reported, as one
// muted text node under the assistant message's actions row: total tokens as
// an integer, tps with one decimal and ttft in seconds with two decimals,
// joined by " · ".
func TestShellChatStatsLineAfterReply(t *testing.T) {
	const want = "120 tokens · 42.4 tok/s · TTFT 1.25s"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "The **answer**."})
		s.SetLobeChatStats(sessiontest.ChatStats{
			Usage: map[string]any{"totalTokens": 120, "totalInputTokens": 70, "totalOutputTokens": 50},
			Speed: map[string]any{"tps": 42.36, "ttft": 1250, "duration": 1400, "latency": 1500},
		})
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Explain")
	eventually(t, f.tt, "the reply and its stats line", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("The answer.") && f.tt.HasExactText(want)
	})
	if got := chatStatsTexts(f.tt); len(got) != 1 || got[0] != want {
		t.Errorf("stats texts = %q, want [%q]", got, want)
	}
	statsBox, ok := f.tt.Find(want)
	if !ok {
		t.Fatalf("stats line %q not found; texts %q", want, f.tt.Texts())
	}
	copies := buttonsNamed(f.tt, "Copy")
	if len(copies) != 2 {
		t.Fatalf("Copy buttons = %d, want 2 (the user's and the assistant's); texts %q", len(copies), f.tt.Texts())
	}
	slices.SortFunc(copies, byPosition)
	if statsBox.Y <= copies[1].Bounds.Y {
		t.Errorf("stats line y=%.1f is not under the assistant actions row y=%.1f",
			statsBox.Y, copies[1].Bounds.Y)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStatsFormatsParts checks the rendered line for each part the
// server may send: the token count alone (with the sum of totalInputTokens
// and totalOutputTokens when totalTokens is absent, and totalTokens winning
// when present), speed and ttft alone, their combinations, and no line at
// all when a count is zero or the values are missing.
func TestShellChatStatsFormatsParts(t *testing.T) {
	cases := []struct {
		name   string
		stats  sessiontest.ChatStats
		want   string
		absent bool
	}{
		{
			name:  "usage and speed",
			stats: usageSpeedStats(120, 42.36, 1250),
			want:  "120 tokens · 42.4 tok/s · TTFT 1.25s",
		},
		{
			name:  "sum fallback when totalTokens is absent",
			stats: sessiontest.ChatStats{Usage: map[string]any{"totalInputTokens": 70, "totalOutputTokens": 50}},
			want:  "120 tokens",
		},
		{
			name:  "totalTokens wins over the sum",
			stats: sessiontest.ChatStats{Usage: map[string]any{"totalTokens": 999, "totalInputTokens": 70, "totalOutputTokens": 50}},
			want:  "999 tokens",
		},
		{
			name:  "tokens only",
			stats: sessiontest.ChatStats{Usage: map[string]any{"totalTokens": 7}},
			want:  "7 tokens",
		},
		{
			name:  "speed only",
			stats: sessiontest.ChatStats{Speed: map[string]any{"tps": 12.34, "ttft": 500}},
			want:  "12.3 tok/s · TTFT 0.50s",
		},
		{
			name:  "tps only",
			stats: sessiontest.ChatStats{Speed: map[string]any{"tps": 3.14}},
			want:  "3.1 tok/s",
		},
		{
			name:  "ttft only",
			stats: sessiontest.ChatStats{Speed: map[string]any{"ttft": 1234}},
			want:  "TTFT 1.23s",
		},
		{
			name:   "zero and negative values leave no line",
			stats:  sessiontest.ChatStats{Usage: map[string]any{"totalTokens": 0}, Speed: map[string]any{"tps": -1}},
			absent: true,
		},
		{
			name:   "incomplete usage leaves no line",
			stats:  sessiontest.ChatStats{Usage: map[string]any{"totalInputTokens": 70}},
			absent: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newSessionFixture(t, func(s *sessiontest.Server) {
				s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
				s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
				s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Reply"})
				s.SetLobeChatStats(tc.stats)
			})
			openChat(t, f, "Researcher")
			sendChatMessage(t, f, "Hi")
			eventually(t, f.tt, "the reply to finish", func() bool {
				return !f.sh.chatStreaming.Peek() && f.tt.HasExactText("Reply")
			})
			if tc.absent {
				if got := chatStatsTexts(f.tt); len(got) != 0 {
					t.Errorf("stats texts = %q, want none", got)
				}
			} else {
				eventually(t, f.tt, "the stats line", func() bool { return f.tt.HasExactText(tc.want) })
				if got := chatStatsTexts(f.tt); len(got) != 1 || got[0] != tc.want {
					t.Errorf("stats texts = %q, want [%q]", got, tc.want)
				}
			}
			if u := f.tt.Untracked(); len(u) > 0 {
				t.Errorf("signals read once, outside any binding, at %v", u)
			}
		})
	}
}

// TestShellChatStatsHiddenWhileStreaming checks that a reply whose stats
// events have already arrived still shows no stats line while it streams; the
// line appears when the reply completes.
func TestShellChatStatsHiddenWhileStreaming(t *testing.T) {
	const want = "120 tokens · 42.4 tok/s · TTFT 1.25s"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetLobeChatDeltas(
			sessiontest.ChatDelta{Content: "Streaming "},
			sessiontest.ChatDelta{Content: "reply."},
		)
		s.SetLobeChatStats(usageSpeedStats(120, 42.36, 1250))
		s.HoldChatAfterStats()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hi")

	// The usage and speed events arrived while the server still holds the
	// reply's stop event open: the reply is streaming.
	eventually(t, f.tt, "the reply streaming with its stats received", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(ms) == 2 && f.sh.chatStreaming.Peek() &&
			ms[1].statsNow.get().Line() == want && f.tt.HasText("Streaming") && f.tt.HasText("reply.")
	})
	if got := chatStatsTexts(f.tt); len(got) != 0 {
		t.Errorf("stats line shown while streaming: %q", got)
	}
	if f.tt.HasText("tok/s") || f.tt.HasText("TTFT") {
		t.Errorf("stats text shown while streaming; texts %q", f.tt.Texts())
	}

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the reply to complete with its stats line", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasExactText(want)
	})
	if got := chatStatsTexts(f.tt); len(got) != 1 || got[0] != want {
		t.Errorf("stats texts after completion = %q, want [%q]", got, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStatsAbsentWithoutEvents checks that a completed reply whose
// stream carried no usage or speed events stays unchanged: no stats line for
// either LobeHub's SSE protocol or a raw choices-delta stream.
func TestShellChatStatsAbsentWithoutEvents(t *testing.T) {
	t.Run("LobeHub text only", func(t *testing.T) {
		f := newSessionFixture(t, func(s *sessiontest.Server) {
			s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
			s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
			s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Plain **reply**"})
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "Hi")
		eventually(t, f.tt, "the reply to finish", func() bool {
			return !f.sh.chatStreaming.Peek() && f.tt.HasText("Plain") && f.tt.HasText("reply")
		})
		if got := chatStatsTexts(f.tt); len(got) != 0 {
			t.Errorf("stats texts = %q, want none without stats events", got)
		}
		if got := f.sh.chatMessages.Peek()[1].stats.Peek().Line(); got != "" {
			t.Errorf("reply stats line = %q, want empty", got)
		}
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})
	t.Run("raw choices stream", func(t *testing.T) {
		f := newSessionFixture(t, func(s *sessiontest.Server) {
			s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
			s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
			s.SetChatChunks("Plain reply")
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "Hi")
		eventually(t, f.tt, "the reply to finish", func() bool {
			return !f.sh.chatStreaming.Peek() && f.tt.HasText("Plain") && f.tt.HasText("reply")
		})
		if got := chatStatsTexts(f.tt); len(got) != 0 {
			t.Errorf("stats texts = %q, want none for a raw choices stream", got)
		}
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})
}

// TestShellChatStatsHistoryKeepsNoLine checks that saved history messages
// loaded from the server keep no stats line.
func TestShellChatStatsHistoryKeepsNoLine(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("Saved chat")})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Saved question")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Saved answer")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Saved chat") })
	if err := f.tt.Click("Saved chat"); err != nil {
		t.Fatalf("click Saved chat: %v", err)
	}
	eventually(t, f.tt, "the saved conversation's messages", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled &&
			f.tt.HasExactText("Saved question") && f.tt.HasText("Saved answer")
	})
	if got := chatStatsTexts(f.tt); len(got) != 0 {
		t.Errorf("stats texts in saved history = %q, want none", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStatsStopKeepsReceivedStats checks that Stop after the usage
// and speed events arrived keeps the partial reply with the stats received
// so far, shown once the reply stops, and with no error line.
func TestShellChatStatsStopKeepsReceivedStats(t *testing.T) {
	const want = "120 tokens · 42.4 tok/s · TTFT 1.25s"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetLobeChatDeltas(
			sessiontest.ChatDelta{Content: "Partial "},
			sessiontest.ChatDelta{Content: "answer."},
		)
		s.SetLobeChatStats(usageSpeedStats(120, 42.36, 1250))
		s.HoldChatAfterStats()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Explain")
	eventually(t, f.tt, "the stats received while the reply streams", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(ms) == 2 && f.sh.chatStreaming.Peek() &&
			ms[1].statsNow.get().Line() == want && f.tt.HasText("Partial") && f.tt.HasText("answer.")
	})
	if got := chatStatsTexts(f.tt); len(got) != 0 {
		t.Errorf("stats line shown while streaming: %q", got)
	}

	if err := f.tt.Click("Stop"); err != nil {
		t.Fatalf("click Stop: %v", err)
	}
	eventually(t, f.tt, "the stopped reply with its stats line", func() bool {
		return !f.sh.chatStreaming.Peek() && f.stub.ChatAborts() == 1 && f.tt.HasExactText(want)
	})
	if got := chatStatsTexts(f.tt); len(got) != 1 || got[0] != want {
		t.Errorf("stats texts after Stop = %q, want [%q]", got, want)
	}
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 || ms[1].text.Peek() != "Partial answer." {
		t.Fatalf("messages after Stop = %+v, want the user's and the partial reply", messageSnapshots(ms))
	}
	if !ms[1].done.Peek() {
		t.Errorf("stopped reply not marked done")
	}
	if f.sh.chatError.Peek() != "" || f.tt.HasText("Could not send") {
		t.Errorf("error line shown after Stop; error %q texts %q", f.sh.chatError.Peek(), f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Stop"); ok {
		t.Errorf("Stop still shown after stopping; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown after Stop; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStatsStopBeforeStatsLeavesNoLine checks that Stop before any
// usage or speed event arrived keeps the partial reply with no stats line.
func TestShellChatStatsStopBeforeStatsLeavesNoLine(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetLobeChatDeltas(
			sessiontest.ChatDelta{Content: "Partial "},
			sessiontest.ChatDelta{Content: "answer."},
		)
		s.SetLobeChatStats(usageSpeedStats(120, 42.36, 1250))
		s.HoldChat()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Explain")
	eventually(t, f.tt, "the first chunk before the stats", func() bool {
		return f.sh.chatStreaming.Peek() && f.tt.HasText("Partial")
	})
	if err := f.tt.Click("Stop"); err != nil {
		t.Fatalf("click Stop: %v", err)
	}
	eventually(t, f.tt, "the stopped reply without a stats line", func() bool {
		return !f.sh.chatStreaming.Peek() && f.stub.ChatAborts() == 1
	})
	if got := chatStatsTexts(f.tt); len(got) != 0 {
		t.Errorf("stats texts after Stop before the stats = %q, want none", got)
	}
	if !f.tt.HasText("Partial") || f.tt.HasText("answer.") {
		t.Errorf("stopped partial reply = %q, want only the first chunk", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStatsRegenerateReplacesLine checks that Regenerate removes
// the old reply and its stats line and gives the new reply its own line from
// the new stream's events.
func TestShellChatStatsRegenerateReplacesLine(t *testing.T) {
	const first = "120 tokens · 42.4 tok/s · TTFT 1.25s"
	const second = "250 tokens · 9.9 tok/s · TTFT 0.50s"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "First reply"})
		s.SetLobeChatStats(usageSpeedStats(120, 42.36, 1250))
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Explain")
	eventually(t, f.tt, "the first reply with its stats", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("First") && f.tt.HasExactText(first)
	})

	f.stub.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Second reply"})
	f.stub.SetLobeChatStats(sessiontest.ChatStats{
		Usage: map[string]any{"totalTokens": 250},
		Speed: map[string]any{"tps": 9.87, "ttft": 500},
	})
	if err := f.tt.Click("Regenerate"); err != nil {
		t.Fatalf("click Regenerate: %v", err)
	}
	eventually(t, f.tt, "the regenerated reply with its own stats", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() &&
			len(ms) == 2 && ms[1].text.Peek() == "Second reply" &&
			f.tt.HasText("Second") && f.tt.HasExactText(second)
	})
	if f.tt.HasExactText(first) || f.tt.HasText("120 tokens") || f.tt.HasText("42.4 tok/s") {
		t.Errorf("old stats line still shown after Regenerate; texts %q", f.tt.Texts())
	}
	if got := chatStatsTexts(f.tt); len(got) != 1 || got[0] != second {
		t.Errorf("stats texts after Regenerate = %q, want [%q]", got, second)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStatsEditGivesNewReplyItsOwnStats checks that editing a user
// message drops its reply with its stats line, and the next send's reply
// shows its own line.
func TestShellChatStatsEditGivesNewReplyItsOwnStats(t *testing.T) {
	const first = "120 tokens · 42.4 tok/s · TTFT 1.25s"
	const second = "88 tokens · 9.9 tok/s · TTFT 0.50s"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "First reply"})
		s.SetLobeChatStats(usageSpeedStats(120, 42.36, 1250))
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply with its stats", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("First") && f.tt.HasExactText(first)
	})

	clickButtonNamed(t, f.tt, "Edit", 0)
	if got := chatStatsTexts(f.tt); len(got) != 0 {
		t.Errorf("stats texts after Edit = %q, want none (the old reply and line went)", got)
	}
	if f.tt.HasText("First reply") {
		t.Errorf("the edited-away reply is still shown; texts %q", f.tt.Texts())
	}

	f.stub.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Edited reply"})
	f.stub.SetLobeChatStats(sessiontest.ChatStats{
		Usage: map[string]any{"totalTokens": 88},
		Speed: map[string]any{"tps": 9.87, "ttft": 500},
	})
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send after Edit: %v", err)
	}
	eventually(t, f.tt, "the edited reply with its own stats", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() &&
			len(ms) == 2 && ms[1].text.Peek() == "Edited reply" &&
			f.tt.HasText("Edited") && f.tt.HasExactText(second)
	})
	if f.tt.HasExactText(first) || f.tt.HasText("120 tokens") {
		t.Errorf("old stats line still shown after Edit; texts %q", f.tt.Texts())
	}
	if got := chatStatsTexts(f.tt); len(got) != 1 || got[0] != second {
		t.Errorf("stats texts after Edit = %q, want [%q]", got, second)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStatsRetryGivesNewReplyItsOwnStats checks that Retry after a
// failed send streams the reply into a fresh assistant message that shows
// the stats of the retried stream.
func TestShellChatStatsRetryGivesNewReplyItsOwnStats(t *testing.T) {
	const want = "120 tokens · 42.4 tok/s · TTFT 1.25s"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the error line with Retry", func() bool {
		retry, ok := f.tt.AccessByRole(ui.RoleButton, "Retry")
		return ok && !retry.Disabled && f.tt.HasText("ProviderBizError")
	})
	if got := chatStatsTexts(f.tt); len(got) != 0 {
		t.Errorf("stats texts after the failed send = %q, want none", got)
	}

	f.stub.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Recovered reply"})
	f.stub.SetLobeChatStats(usageSpeedStats(120, 42.36, 1250))
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the retried reply with its stats", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() &&
			len(ms) == 2 && ms[1].text.Peek() == "Recovered reply" &&
			f.tt.HasText("Recovered") && f.tt.HasExactText(want)
	})
	if got := chatStatsTexts(f.tt); len(got) != 1 || got[0] != want {
		t.Errorf("stats texts after Retry = %q, want [%q]", got, want)
	}
	if f.tt.HasText("ProviderBizError") || f.sh.chatError.Peek() != "" {
		t.Errorf("error line still shown after Retry; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStatsPerReply checks that two replies in one conversation
// each keep their own stats line, the earlier reply's staying after the
// second message's reply arrives.
func TestShellChatStatsPerReply(t *testing.T) {
	const first = "120 tokens · 42.4 tok/s · TTFT 1.25s"
	const second = "250 tokens · 9.9 tok/s · TTFT 0.50s"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "First reply"})
		s.SetLobeChatStats(usageSpeedStats(120, 42.36, 1250))
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "One")
	eventually(t, f.tt, "the first reply with its stats", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("First") && f.tt.HasExactText(first)
	})

	f.stub.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Second reply"})
	f.stub.SetLobeChatStats(sessiontest.ChatStats{
		Usage: map[string]any{"totalTokens": 250},
		Speed: map[string]any{"tps": 9.87, "ttft": 500},
	})
	sendChatMessage(t, f, "Two")
	eventually(t, f.tt, "the second reply with its own stats", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() &&
			len(ms) == 4 && ms[3].text.Peek() == "Second reply" &&
			f.tt.HasText("Second reply") && f.tt.HasExactText(second)
	})
	got := chatStatsTexts(f.tt)
	if len(got) != 2 || got[0] != first || got[1] != second {
		t.Errorf("stats texts = %q, want [%q %q] (one line per reply)", got, first, second)
	}
	if got := len(f.sh.chatMessages.Peek()); got != 4 {
		t.Errorf("messages = %d, want 4", got)
	}
	// The second reply's line is the later one in the window.
	firstBox, ok := f.tt.Find(first)
	if !ok {
		t.Fatalf("first stats line not found; texts %q", f.tt.Texts())
	}
	secondBox, ok := f.tt.Find(second)
	if !ok {
		t.Fatalf("second stats line not found; texts %q", f.tt.Texts())
	}
	if secondBox.Y <= firstBox.Y {
		t.Errorf("second stats line y=%.1f is not below the first y=%.1f", secondBox.Y, firstBox.Y)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
