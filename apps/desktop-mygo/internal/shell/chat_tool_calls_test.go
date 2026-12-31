package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// exactTextCount returns how many of the window's texts are exactly s.
func exactTextCount(tt *ui.Tester, s string) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == s {
			n++
		}
	}
	return n
}

// assistantCopyButton returns the assistant message's Copy button: the
// bottom-most Copy button of the window (the user's message comes first).
func assistantCopyButton(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	copies := buttonsNamed(tt, "Copy")
	if len(copies) == 0 {
		t.Fatalf("no Copy button; texts %q", tt.Texts())
	}
	slices.SortFunc(copies, byPosition)
	return copies[len(copies)-1]
}

// TestShellChatStreamsToolCallCardLiveAndAfterCompletion checks a reply
// streamed with a tool call: the card shows the "Tool call" header and the
// function name in it, and its accumulated arguments grow live as their
// pieces stream in; after the reply completes the card stays with the full
// arguments, between the answer and the action row.
func TestShellChatStreamsToolCallCardLiveAndAfterCompletion(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Let me check the weather."})
		s.SetLobeChatToolCalls(
			sessiontest.ChatToolCall{Index: 0, Id: "call_1", Name: "get_weather"},
			sessiontest.ChatToolCall{Index: 0, Arguments: `{"city":`},
			sessiontest.ChatToolCall{Index: 0, Arguments: `"Paris"}`},
		)
		s.HoldChatAfterToolCalls(2)
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "What is the weather in Paris?")

	// The stream is held after the name and the first arguments piece: the
	// card, its header and the partial arguments show while it streams, and
	// the answer has finished revealing (its reveal paces words by the
	// tester's clock, independently of the held stream).
	eventually(t, f.tt, "the tool call card streaming", func() bool {
		return f.sh.chatStreaming.Peek() && f.tt.HasExactText("Tool call") &&
			f.tt.HasExactText("get_weather") && f.tt.HasExactText(`{"city":`) &&
			f.tt.HasExactText("Let me check the weather.")
	})
	if f.tt.HasText(`"Paris"}`) {
		t.Errorf("an arguments piece not streamed yet is shown; texts %q", f.tt.Texts())
	}
	if got := exactTextCount(f.tt, "Tool call"); got != 1 {
		t.Errorf("tool call headers = %d, want 1; texts %q", got, f.tt.Texts())
	}
	answerBox, ok := f.tt.Find("Let me check the weather.")
	if !ok {
		t.Fatalf("answer text not found; texts %q", f.tt.Texts())
	}
	cardBox, ok := f.tt.Find("Tool call")
	if !ok {
		t.Fatalf("tool call header not found; texts %q", f.tt.Texts())
	}
	if cardBox.Y <= answerBox.Y {
		t.Errorf("tool call card y=%.1f is not under the answer y=%.1f", cardBox.Y, answerBox.Y)
	}
	assistantCopy := assistantCopyButton(t, f.tt)
	if cardBox.Y+cardBox.H > assistantCopy.Bounds.Y+0.5 {
		t.Errorf("tool call card y=%.1f..%.1f is not above the action row y=%.1f",
			cardBox.Y, cardBox.Y+cardBox.H, assistantCopy.Bounds.Y)
	}

	// The rest of the arguments arrives: the card's arguments text updates
	// live, and the card stays after the reply completes.
	f.stub.ReleaseChat()
	eventually(t, f.tt, "the complete arguments on the card", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasExactText(`{"city":"Paris"}`)
	})
	if f.tt.HasExactText(`{"city":`) {
		t.Errorf("the partial arguments text is still shown after completion; texts %q", f.tt.Texts())
	}
	if got := exactTextCount(f.tt, "Tool call"); got != 1 {
		t.Errorf("tool call headers after completion = %d, want 1; texts %q", got, f.tt.Texts())
	}
	if !f.tt.HasExactText("get_weather") {
		t.Errorf("the function name is gone after completion; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Copy")); got != 2 {
		t.Errorf("Copy buttons after completion = %d, want 2 (one per message)", got)
	}
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 {
		t.Fatalf("messages = %d, want the user's and the assistant's", len(ms))
	}
	wantCalls := []chat.ToolCall{{Index: 0, Id: "call_1", Name: "get_weather", Arguments: `{"city":"Paris"}`}}
	if got := ms[1].toolCalls.Peek(); !slices.Equal(got, wantCalls) {
		t.Errorf("tool calls = %+v, want %+v", got, wantCalls)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatToolCallCardsForInterleavedCalls checks two calls streamed
// interleaved by index: the reply shows two cards, one per call, in the
// order the calls first appeared, each with its own name and arguments, the
// first card above the second.
func TestShellChatToolCallCardsForInterleavedCalls(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Working on both."})
		s.SetLobeChatToolCalls(
			sessiontest.ChatToolCall{Index: 0, Id: "call_0", Name: "get_weather"},
			sessiontest.ChatToolCall{Index: 1, Id: "call_1", Name: "search_docs"},
			sessiontest.ChatToolCall{Index: 0, Arguments: `{"city":"Paris"}`},
			sessiontest.ChatToolCall{Index: 1, Arguments: `{"query":"lobehub"}`},
		)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Do both")
	eventually(t, f.tt, "the reply with both tool call cards", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasExactText(`{"city":"Paris"}`) &&
			f.tt.HasExactText(`{"query":"lobehub"}`)
	})
	if got := exactTextCount(f.tt, "Tool call"); got != 2 {
		t.Errorf("tool call headers = %d, want 2 (one card per call); texts %q", got, f.tt.Texts())
	}
	order := []string{"get_weather", `{"city":"Paris"}`, "search_docs", `{"query":"lobehub"}`}
	prevY := float32(-1e9)
	for _, text := range order {
		box, ok := f.tt.Find(text)
		if !ok {
			t.Fatalf("card text %q not found; texts %q", text, f.tt.Texts())
		}
		if box.Y <= prevY {
			t.Errorf("card text %q at y=%.1f is not below the previous card text at y=%.1f (cards out of order)",
				text, box.Y, prevY)
		}
		prevY = box.Y
	}
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 {
		t.Fatalf("messages = %d, want 2", len(ms))
	}
	wantCalls := []chat.ToolCall{
		{Index: 0, Id: "call_0", Name: "get_weather", Arguments: `{"city":"Paris"}`},
		{Index: 1, Id: "call_1", Name: "search_docs", Arguments: `{"query":"lobehub"}`},
	}
	if got := ms[1].toolCalls.Peek(); !slices.Equal(got, wantCalls) {
		t.Errorf("tool calls = %+v, want %+v", got, wantCalls)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatToolCallCardWithinMessageOrder checks where the card sits in
// the assistant message: the collapsed Thinking block above the answer, the
// tool call card between the answer and the action row, and the F-066 stats
// line under the actions.
func TestShellChatToolCallCardWithinMessageOrder(t *testing.T) {
	const statsLine = "120 tokens · 42.4 tok/s · TTFT 1.25s"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Reasoning: "Thinking about it.", Content: "The answer."})
		s.SetLobeChatToolCalls(
			sessiontest.ChatToolCall{Index: 0, Id: "call_1", Name: "get_weather"},
			sessiontest.ChatToolCall{Index: 0, Arguments: `{"city":"Paris"}`},
		)
		s.SetLobeChatStats(sessiontest.ChatStats{
			Usage: map[string]any{"totalTokens": 120},
			Speed: map[string]any{"tps": 42.36, "ttft": 1250},
		})
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Explain")
	eventually(t, f.tt, "the reply with its card and stats line", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasExactText("The answer.") &&
			f.tt.HasExactText(`{"city":"Paris"}`) &&
			f.tt.HasExactText(statsLine)
	})
	thinking, ok := f.tt.AccessByRole(ui.RoleButton, "Thinking")
	if !ok {
		t.Fatalf("Thinking row missing; texts %q", f.tt.Texts())
	}
	answerBox, ok := f.tt.Find("The answer.")
	if !ok {
		t.Fatalf("answer text not found; texts %q", f.tt.Texts())
	}
	cardBox, ok := f.tt.Find("Tool call")
	if !ok {
		t.Fatalf("tool call header not found; texts %q", f.tt.Texts())
	}
	assistantCopy := assistantCopyButton(t, f.tt)
	statsBox, ok := f.tt.Find(statsLine)
	if !ok {
		t.Fatalf("stats line not found; texts %q", f.tt.Texts())
	}
	if thinking.Bounds.Y >= answerBox.Y {
		t.Errorf("Thinking row y=%.1f is not above the answer y=%.1f", thinking.Bounds.Y, answerBox.Y)
	}
	if cardBox.Y <= answerBox.Y {
		t.Errorf("tool call card y=%.1f is not under the answer y=%.1f", cardBox.Y, answerBox.Y)
	}
	if cardBox.Y+cardBox.H > assistantCopy.Bounds.Y+0.5 {
		t.Errorf("tool call card y=%.1f..%.1f is not above the action row y=%.1f",
			cardBox.Y, cardBox.Y+cardBox.H, assistantCopy.Bounds.Y)
	}
	if statsBox.Y <= assistantCopy.Bounds.Y {
		t.Errorf("stats line y=%.1f is not under the action row y=%.1f", statsBox.Y, assistantCopy.Bounds.Y)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatToolCallCopyExcludesCards checks that the assistant
// message's Copy still copies the answer's raw Markdown only: the card's
// header, function name and arguments are not in the clipboard.
func TestShellChatToolCallCopyExcludesCards(t *testing.T) {
	const answer = "The **answer** is 42."
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: answer})
		s.SetLobeChatToolCalls(
			sessiontest.ChatToolCall{Index: 0, Id: "call_1", Name: "get_weather"},
			sessiontest.ChatToolCall{Index: 0, Arguments: `{"city":"Paris"}`},
		)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Weather?")
	eventually(t, f.tt, "the reply with its tool call card", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasExactText("Tool call") &&
			f.tt.HasExactText(`{"city":"Paris"}`)
	})
	clickCopy(t, f.tt, 1)
	if got := f.tt.Clipboard(); got != answer {
		t.Errorf("clipboard after the assistant Copy = %q, want the answer only %q", got, answer)
	}
	for _, cardText := range []string{"Tool call", "get_weather", `{"city":"Paris"}`} {
		if strings.Contains(f.tt.Clipboard(), cardText) {
			t.Errorf("clipboard contains card text %q: %q", cardText, f.tt.Clipboard())
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRegenerateReplacesToolCallCards checks that Regenerate
// removes the old reply together with its tool call cards and the new
// reply's cards come from the new stream only.
func TestShellChatRegenerateReplacesToolCallCards(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "First reply"})
		s.SetLobeChatToolCalls(
			sessiontest.ChatToolCall{Index: 0, Id: "call_old", Name: "old_tool", Arguments: `{"old":true}`},
		)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply with its tool call card", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasExactText("old_tool") &&
			f.tt.HasExactText(`{"old":true}`)
	})
	if got := exactTextCount(f.tt, "Tool call"); got != 1 {
		t.Fatalf("tool call headers = %d, want 1; texts %q", got, f.tt.Texts())
	}

	// The regenerated reply carries a different tool call.
	f.stub.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Second reply"})
	f.stub.SetLobeChatToolCalls(
		sessiontest.ChatToolCall{Index: 0, Id: "call_new", Name: "new_tool", Arguments: `{"new":1}`},
	)
	if err := f.tt.Click("Regenerate"); err != nil {
		t.Fatalf("click Regenerate: %v", err)
	}
	eventually(t, f.tt, "the regenerated reply with its own card", func() bool {
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasExactText("Second reply") && f.tt.HasExactText("new_tool") &&
			f.tt.HasExactText(`{"new":1}`)
	})
	for _, gone := range []string{"old_tool", `{"old":true}`} {
		if f.tt.HasText(gone) {
			t.Errorf("the old card text %q is still shown after Regenerate; texts %q", gone, f.tt.Texts())
		}
	}
	if got := exactTextCount(f.tt, "Tool call"); got != 1 {
		t.Errorf("tool call headers after Regenerate = %d, want 1 (the new reply's only); texts %q", got, f.tt.Texts())
	}
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 {
		t.Fatalf("messages after Regenerate = %d, want 2", len(ms))
	}
	wantCalls := []chat.ToolCall{{Index: 0, Id: "call_new", Name: "new_tool", Arguments: `{"new":1}`}}
	if got := ms[1].toolCalls.Peek(); !slices.Equal(got, wantCalls) {
		t.Errorf("tool calls after Regenerate = %+v, want %+v", got, wantCalls)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatEditAndDeleteDropToolCallCards checks that Edit drops the
// edited user message and every message after it — the reply with its tool
// call cards included — and that Delete removes a message together with its
// cards.
func TestShellChatEditAndDeleteDropToolCallCards(t *testing.T) {
	t.Run("edit", func(t *testing.T) {
		f := newSessionFixture(t, func(s *sessiontest.Server) {
			s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
			s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
			s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "First reply"})
			s.SetLobeChatToolCalls(
				sessiontest.ChatToolCall{Index: 0, Id: "call_1", Name: "get_weather", Arguments: `{"city":"Paris"}`},
			)
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "First question")
		eventually(t, f.tt, "the reply with its tool call card", func() bool {
			return !f.sh.chatStreaming.Peek() && f.tt.HasExactText("get_weather") &&
				f.tt.HasExactText(`{"city":"Paris"}`)
		})
		clickButtonNamed(t, f.tt, "Edit", 0)
		if got := len(f.sh.chatMessages.Peek()); got != 0 {
			t.Errorf("messages after Edit = %d, want 0 (the edited message and the reply after it dropped)", got)
		}
		for _, gone := range []string{"Tool call", "get_weather", `{"city":"Paris"}`} {
			if f.tt.HasText(gone) {
				t.Errorf("card text %q is still shown after Edit; texts %q", gone, f.tt.Texts())
			}
		}
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})
	t.Run("delete", func(t *testing.T) {
		f := newSessionFixture(t, func(s *sessiontest.Server) {
			s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
			s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
			s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "First reply"})
			s.SetLobeChatToolCalls(
				sessiontest.ChatToolCall{Index: 0, Id: "call_1", Name: "get_weather", Arguments: `{"city":"Paris"}`},
			)
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "First question")
		eventually(t, f.tt, "the reply with its tool call card", func() bool {
			return !f.sh.chatStreaming.Peek() && f.tt.HasExactText("get_weather") &&
				f.tt.HasExactText(`{"city":"Paris"}`)
		})
		// The assistant message is the second message Delete button (the
		// user's message comes first).
		clickMessageButtonNamed(t, f.tt, "Delete", 1)
		ms := f.sh.chatMessages.Peek()
		if len(ms) != 1 || ms[0].role != chat.RoleUser {
			t.Fatalf("messages after Delete = %d, want the user's message only", len(ms))
		}
		for _, gone := range []string{"Tool call", "get_weather", `{"city":"Paris"}`, "First reply"} {
			if f.tt.HasText(gone) {
				t.Errorf("card text %q is still shown after Delete; texts %q", gone, f.tt.Texts())
			}
		}
		if !f.tt.HasExactText("First question") {
			t.Errorf("the user message is gone after deleting the reply; texts %q", f.tt.Texts())
		}
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})
}

// TestShellChatStopKeepsToolCallCardsReceivedSoFar checks that Stop keeps
// the partial reply with the tool call cards received so far — their
// arguments included — and that the rest of the stream never arrives, with
// no error line and the message keeping its actions.
func TestShellChatStopKeepsToolCallCardsReceivedSoFar(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Checking "})
		s.SetLobeChatToolCalls(
			sessiontest.ChatToolCall{Index: 0, Id: "call_1", Name: "get_weather"},
			sessiontest.ChatToolCall{Index: 0, Arguments: `{"city":`},
			sessiontest.ChatToolCall{Index: 0, Arguments: `"Paris"}`},
		)
		s.HoldChatAfterToolCalls(2)
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Weather?")
	eventually(t, f.tt, "the tool call card before Stop", func() bool {
		return len(f.stub.ChatRequests()) == 1 && f.sh.chatStreaming.Peek() &&
			f.tt.HasExactText("Tool call") && f.tt.HasExactText("get_weather") &&
			f.tt.HasExactText(`{"city":`)
	})
	if f.tt.HasText(`"Paris"}`) {
		t.Errorf("an arguments piece not streamed yet is shown; texts %q", f.tt.Texts())
	}

	if err := f.tt.Click("Stop"); err != nil {
		t.Fatalf("click Stop: %v", err)
	}
	eventually(t, f.tt, "the stopped reply with its card", func() bool {
		return !f.sh.chatStreaming.Peek() && f.stub.ChatAborts() == 1
	})
	if got := exactTextCount(f.tt, "Tool call"); got != 1 {
		t.Errorf("tool call headers after Stop = %d, want 1 (the card received so far); texts %q", got, f.tt.Texts())
	}
	if !f.tt.HasExactText("get_weather") {
		t.Errorf("the card's function name is gone after Stop; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText(`{"city":`) {
		t.Errorf("the arguments received before Stop are gone; texts %q", f.tt.Texts())
	}
	if f.tt.HasText(`"Paris"}`) {
		t.Errorf("arguments that never arrived are shown after Stop; texts %q", f.tt.Texts())
	}
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 || len(ms[1].toolCalls.Peek()) != 1 {
		t.Fatalf("messages after Stop = %d, want the user's and the partial reply with one call", len(ms))
	}
	wantCalls := []chat.ToolCall{{Index: 0, Id: "call_1", Name: "get_weather", Arguments: `{"city":`}}
	if got := ms[1].toolCalls.Peek(); !slices.Equal(got, wantCalls) {
		t.Errorf("tool calls after Stop = %+v, want %+v (what arrived before Stop)", got, wantCalls)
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
	if regen, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); !ok || regen.Disabled {
		t.Errorf("Regenerate after Stop = %+v (present %v), want present and enabled", regen, ok)
	}

	// Releasing the held stream never delivers the rest: Stop cancelled it.
	f.stub.ReleaseChat()
	for i := 0; i < 3; i++ {
		f.tt.Frame()
	}
	if f.tt.HasText(`"Paris"}`) {
		t.Errorf("the rest of the stopped stream arrived after Stop; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatToolCallCardWhileNameMissing checks the card before its
// function name arrives: the header is just "Tool call" and the arguments
// stream in; when a later chunk carries the name the header gains it.
func TestShellChatToolCallCardWhileNameMissing(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatToolCalls(
			sessiontest.ChatToolCall{Index: 0, Arguments: `{"city":`},
			sessiontest.ChatToolCall{Index: 0, Name: "get_weather", Arguments: `"Paris"}`},
		)
		s.HoldChatAfterToolCalls(1)
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Weather?")
	eventually(t, f.tt, "the card with only its header and arguments", func() bool {
		return f.sh.chatStreaming.Peek() && f.tt.HasExactText("Tool call") &&
			f.tt.HasExactText(`{"city":`)
	})
	if got := exactTextCount(f.tt, "Tool call"); got != 1 {
		t.Errorf("tool call headers = %d, want 1 (just 'Tool call' while the name is missing); texts %q", got, f.tt.Texts())
	}
	if f.tt.HasText("get_weather") {
		t.Errorf("the function name is shown before its chunk arrived; texts %q", f.tt.Texts())
	}

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the function name and the rest of the arguments", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasExactText("get_weather") &&
			f.tt.HasExactText(`{"city":"Paris"}`)
	})
	if got := exactTextCount(f.tt, "Tool call"); got != 1 {
		t.Errorf("tool call headers after the name arrived = %d, want 1; texts %q", got, f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatToolCallOnlyReply checks a reply that makes a tool call with
// no answer text: the assistant message stays with its card and its normal
// actions, and Copy copies an empty answer (the cards are not part of it).
func TestShellChatToolCallOnlyReply(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatToolCalls(
			sessiontest.ChatToolCall{Index: 0, Id: "call_1", Name: "get_weather"},
			sessiontest.ChatToolCall{Index: 0, Arguments: `{"city":"Paris"}`},
		)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Weather?")
	eventually(t, f.tt, "the tool call card of a tool-call-only reply", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasExactText("Tool call") &&
			f.tt.HasExactText("get_weather") && f.tt.HasExactText(`{"city":"Paris"}`)
	})
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 || ms[1].role != chat.RoleAssistant {
		t.Fatalf("messages = %d, want the user's and the assistant's tool-call reply", len(ms))
	}
	if got := ms[1].text.Peek(); got != "" {
		t.Errorf("reply text = %q, want empty", got)
	}
	if got := len(buttonsNamed(f.tt, "Copy")); got != 2 {
		t.Errorf("Copy buttons = %d, want 2", got)
	}
	clickCopy(t, f.tt, 1)
	if got := f.tt.Clipboard(); got != "" {
		t.Errorf("clipboard after Copy of a tool-call-only reply = %q, want empty (the answer only)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRetryDiscardsToolCallCards checks Retry after a stream
// error: the partial reply the failed stream left keeps its tool call cards
// until Retry, and clicking Retry discards it — cards included — and
// streams the retried reply into a fresh assistant message.
func TestShellChatRetryDiscardsToolCallCards(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatToolCalls(
			sessiontest.ChatToolCall{Index: 0, Id: "call_1", Name: "get_weather"},
			sessiontest.ChatToolCall{Index: 0, Arguments: `{"city":"Paris"}`},
		)
		s.FailChatStream("upstream exploded")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Weather?")
	eventually(t, f.tt, "the stream error and the partial reply's card", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasExactText("Tool call") &&
			f.tt.HasExactText("get_weather") && f.tt.HasText("upstream exploded")
	})
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 || len(ms[1].toolCalls.Peek()) != 1 {
		t.Fatalf("messages after the failed stream = %d, want the user's and the partial reply with its call", len(ms))
	}
	failedPartial := ms[1]
	retry, ok := f.tt.AccessByRole(ui.RoleButton, "Retry")
	if !ok || retry.Disabled {
		t.Fatalf("Retry on the stream error line = %+v (present %v), want present and enabled", retry, ok)
	}

	// The server recovers and the retried reply carries no tool call.
	f.stub.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Fresh answer"})
	f.stub.SetLobeChatToolCalls()
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the retried reply without the old cards", func() bool {
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Fresh answer")
	})
	for _, gone := range []string{"Tool call", "get_weather", `{"city":"Paris"}`, "upstream exploded"} {
		if f.tt.HasText(gone) {
			t.Errorf("text %q is still shown after Retry; texts %q", gone, f.tt.Texts())
		}
	}
	ms = f.sh.chatMessages.Peek()
	if len(ms) != 2 || ms[1] == failedPartial {
		t.Fatalf("messages after Retry = %d, want the user's and a fresh reply", len(ms))
	}
	if len(ms[1].toolCalls.Peek()) != 0 {
		t.Errorf("tool calls after Retry = %+v, want none", ms[1].toolCalls.Peek())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatNoToolCallCardsWithoutEvent checks that a reply whose
// stream carries no tool_calls event shows no card: LobeHub's text-only
// stream, a raw choices-delta stream and read-only history from the server
// all render exactly as before.
func TestShellChatNoToolCallCardsWithoutEvent(t *testing.T) {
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
		if got := exactTextCount(f.tt, "Tool call"); got != 0 {
			t.Errorf("tool call headers = %d, want none without a tool_calls event; texts %q", got, f.tt.Texts())
		}
		if ms := f.sh.chatMessages.Peek(); len(ms) != 2 || len(ms[1].toolCalls.Peek()) != 0 {
			t.Errorf("tool calls = %+v, want none", ms[len(ms)-1].toolCalls.Peek())
		}
		if got := len(buttonsNamed(f.tt, "Copy")); got != 2 {
			t.Errorf("Copy buttons = %d, want 2", got)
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
		if got := exactTextCount(f.tt, "Tool call"); got != 0 {
			t.Errorf("tool call headers = %d, want none for a raw choices stream; texts %q", got, f.tt.Texts())
		}
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})
	t.Run("read-only history", func(t *testing.T) {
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
		eventually(t, f.tt, "the read-only history", func() bool {
			return f.tt.HasExactText("Saved question") && f.tt.HasText("Saved answer")
		})
		if got := exactTextCount(f.tt, "Tool call"); got != 0 {
			t.Errorf("tool call headers = %d, want none in read-only history; texts %q", got, f.tt.Texts())
		}
		ms := f.sh.chatMessages.Peek()
		if len(ms) != 2 || ms[1].toolCalls != nil {
			t.Errorf("history assistant message toolCalls = %v, want nil (history tool calls stay out)", ms[len(ms)-1].toolCalls)
		}
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})
}
