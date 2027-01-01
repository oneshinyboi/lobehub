package shell

import (
	"bytes"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestShellChatStopCancelsAndKeepsPartialReply checks the Stop control while
// a reply streams: the composer shows Stop in place of Send, clicking it
// cancels the in-flight request (the server sees the request aborted) and
// keeps the partial assistant message — its answer text and reasoning
// received so far — in the list, with no error line, Stop gone and Send back.
// The partial message keeps its normal actions: Copy copies the partial
// content, Regenerate is offered (it replaces the partial with a fresh
// reply), and Edit and Delete are enabled as for any new-chat message.
func TestShellChatStopCancelsAndKeepsPartialReply(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(
			sessiontest.ChatDelta{Reasoning: "First thought, ", Content: "Partial "},
			sessiontest.ChatDelta{Reasoning: "second thought.", Content: "answer."},
		)
		s.HoldChat()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Explain")

	// The first delta arrives and the stream is held before the rest.
	eventually(t, f.tt, "the first reasoning and answer chunks", func() bool {
		return len(f.stub.ChatRequests()) == 1 && f.sh.chatStreaming.Peek() &&
			f.tt.HasText("First thought,") && f.tt.HasText("Partial")
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); ok {
		t.Errorf("Send shown while a reply streams; want Stop in its place; texts %q", f.tt.Texts())
	}
	if stop, ok := f.tt.AccessByRole(ui.RoleButton, "Stop"); !ok || stop.Disabled {
		t.Fatalf("Stop while a reply streams = %+v (present %v), want present and enabled", stop, ok)
	}
	// Edit, Delete and Regenerate stay disabled while streaming; Copy works.
	if edits := buttonsNamed(f.tt, "Edit"); len(edits) != 1 || !edits[0].Disabled {
		t.Errorf("Edit buttons while streaming = %+v, want the user's one disabled", edits)
	}
	if deletes := messageButtonsNamed(f.tt, "Delete"); len(deletes) != 2 || !deletes[0].Disabled || !deletes[1].Disabled {
		t.Errorf("Delete buttons while streaming = %+v, want both disabled", deletes)
	}
	if regen, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); !ok || !regen.Disabled {
		t.Errorf("Regenerate while streaming = %+v (present %v), want present and disabled", regen, ok)
	}

	// A draft typed while streaming stays in the composer when Stop is
	// clicked, so Send comes back enabled for it.
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message mid-stream: %v", err)
	}
	f.tt.Type("next draft")

	if err := f.tt.Click("Stop"); err != nil {
		t.Fatalf("click Stop: %v", err)
	}
	eventually(t, f.tt, "the stopped reply and the aborted request", func() bool {
		return !f.sh.chatStreaming.Peek() && f.stub.ChatAborts() == 1
	})

	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Stop"); ok {
		t.Errorf("Stop still shown after stopping; texts %q", f.tt.Texts())
	}
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || send.Disabled {
		t.Errorf("Send after Stop = %+v (present %v), want present and enabled for the typed draft", send, ok)
	}
	if f.sh.chatError.Peek() != "" {
		t.Errorf("chat error after Stop = %q, want none", f.sh.chatError.Peek())
	}
	if f.tt.HasText("Could not send") {
		t.Errorf("error line shown after Stop; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown after Stop; texts %q", f.tt.Texts())
	}

	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 || ms[0].role != chat.RoleUser || ms[1].role != chat.RoleAssistant {
		t.Fatalf("messages after Stop = %d (%+v), want the user's and the partial assistant's", len(ms), messageSnapshots(ms))
	}
	if got := ms[1].text.Peek(); got != "Partial " {
		t.Errorf("partial answer after Stop = %q, want %q", got, "Partial ")
	}
	if got := ms[1].reasoning.Peek(); got != "First thought, " {
		t.Errorf("partial reasoning after Stop = %q, want %q", got, "First thought, ")
	}
	if !ms[1].done.Peek() {
		t.Errorf("partial assistant message not marked done after Stop")
	}
	if !f.tt.HasText("Partial") {
		t.Errorf("partial answer not shown after Stop; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("answer.") {
		t.Errorf("chunk after Stop is shown; texts %q", f.tt.Texts())
	}

	// The Thinking block keeps the partial reasoning, collapsed after the
	// stream ended and toggleable.
	rows := buttonsNamed(f.tt, "Thinking")
	if len(rows) != 1 {
		t.Fatalf("Thinking rows after Stop = %d, want 1; texts %q", len(rows), f.tt.Texts())
	}
	if rows[0].Expanded {
		t.Errorf("Thinking row after Stop = %+v, want collapsed", rows[0])
	}
	clickButtonNamed(t, f.tt, "Thinking", 0)
	eventually(t, f.tt, "the partial reasoning after Stop", func() bool {
		return f.tt.HasText("First thought,")
	})
	if f.tt.HasText("second thought.") {
		t.Errorf("reasoning after Stop is shown; texts %q", f.tt.Texts())
	}

	// Copy copies the partial content.
	if got := len(buttonsNamed(f.tt, "Copy")); got != 2 {
		t.Fatalf("Copy buttons after Stop = %d, want 2; texts %q", got, f.tt.Texts())
	}
	clickCopy(t, f.tt, 1)
	if got := f.tt.Clipboard(); got != "Partial " {
		t.Errorf("clipboard after copying the stopped reply = %q, want the partial content %q", got, "Partial ")
	}

	// Regenerate, Edit and Delete are available on the partial message.
	if regen, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); !ok || regen.Disabled {
		t.Errorf("Regenerate after Stop = %+v (present %v), want present and enabled", regen, ok)
	}
	if edits := buttonsNamed(f.tt, "Edit"); len(edits) != 1 || edits[0].Disabled {
		t.Errorf("Edit buttons after Stop = %+v, want the user's one enabled", edits)
	}
	if deletes := messageButtonsNamed(f.tt, "Delete"); len(deletes) != 2 || deletes[0].Disabled || deletes[1].Disabled {
		t.Errorf("Delete buttons after Stop = %+v, want both enabled", deletes)
	}

	// Regenerate replaces the stopped partial reply with a fresh one, sending
	// the conversation through the user message only (no partial assistant).
	// Releasing the held stream never delivers the rest: Stop cancelled it.
	f.stub.ReleaseChat()
	for i := 0; i < 3; i++ {
		f.tt.Frame()
	}
	if got := f.sh.chatMessages.Peek()[1].text.Peek(); got != "Partial " {
		t.Errorf("partial answer after releasing the stopped stream = %q, want %q", got, "Partial ")
	}
	if f.tt.HasText("answer.") {
		t.Errorf("the rest of the stopped reply arrived after Stop; texts %q", f.tt.Texts())
	}
	f.stub.SetChatChunks("Regenerated reply")
	if err := f.tt.Click("Regenerate"); err != nil {
		t.Fatalf("click Regenerate after Stop: %v", err)
	}
	eventually(t, f.tt, "the regenerated reply", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() &&
			len(ms) == 2 && ms[1].text.Peek() == "Regenerated reply" && f.tt.HasText("Regenerated reply")
	})
	if f.tt.HasText("Partial") || f.tt.HasText("First thought,") {
		t.Errorf("the stopped partial reply is still shown after Regenerate; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Thinking")); got != 0 {
		t.Errorf("Thinking rows after Regenerate = %d, want 0 (the partial reasoning went with the reply)", got)
	}
	bodies := sentBodies(t, f.stub)
	want := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Explain"},
	}
	if len(bodies) != 2 || !slices.Equal(bodies[1].Messages, want) {
		t.Errorf("regenerate after Stop messages = %+v, want %+v", bodies, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStopBeforeAnyChunkLeavesNoEmptyRow checks that stopping a
// reply before any delta arrived cancels the request, leaves no empty
// assistant row and keeps the user message, with no error line and Send back
// per its normal rule (disabled while the composer is empty).
func TestShellChatStopBeforeAnyChunkLeavesNoEmptyRow(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("should not arrive")
		s.HoldChatBefore()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")

	eventually(t, f.tt, "the in-flight request before any chunk", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(f.stub.ChatRequests()) == 1 && f.sh.chatStreaming.Peek() &&
			len(ms) == 2 && ms[1].text.Peek() == "" && ms[1].reasoning.Peek() == ""
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); ok {
		t.Errorf("Send shown while a reply streams; want Stop in its place; texts %q", f.tt.Texts())
	}
	if stop, ok := f.tt.AccessByRole(ui.RoleButton, "Stop"); !ok || stop.Disabled {
		t.Fatalf("Stop while a reply streams = %+v (present %v), want present and enabled", stop, ok)
	}

	if err := f.tt.Click("Stop"); err != nil {
		t.Fatalf("click Stop: %v", err)
	}
	eventually(t, f.tt, "the stopped request before any chunk", func() bool {
		return !f.sh.chatStreaming.Peek() && f.stub.ChatAborts() == 1
	})

	got := messageSnapshots(f.sh.chatMessages.Peek())
	want := []messageSnapshot{{chat.RoleUser, "Hello"}}
	if !slices.Equal(got, want) {
		t.Errorf("messages after stopping before any delta = %+v, want %+v (no empty assistant row)", got, want)
	}
	if !f.tt.HasExactText("Hello") {
		t.Errorf("user message missing after stopping before any delta; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("should not arrive") {
		t.Errorf("the aborted reply is shown; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Copy")); got != 1 {
		t.Errorf("Copy buttons after stopping before any delta = %d, want 1 (the user's message only)", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); ok {
		t.Errorf("Regenerate shown after stopping before any delta; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Stop"); ok {
		t.Errorf("Stop still shown after stopping; texts %q", f.tt.Texts())
	}
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Send after Stop with an empty composer = %+v (present %v), want present and disabled", send, ok)
	}
	if f.sh.chatError.Peek() != "" || f.tt.HasText("Could not send") {
		t.Errorf("error line shown after Stop; error %q texts %q", f.sh.chatError.Peek(), f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown after Stop; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRetryResendsFailedSend checks the Retry button of the error
// line after a non-2xx send: it is absent without a failed attempt, clicking
// it re-sends the same request body (system message, conversation up to and
// including the user message), removes the error line and streams the reply
// into a fresh assistant row; while that reply streams Stop replaces Send,
// Retry is absent, Edit/Delete/Regenerate stay disabled and Copy keeps
// working.
func TestShellChatRetryResendsFailedSend(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	})
	openChat(t, f, "Researcher")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown in a new chat with no failed attempt; texts %q", f.tt.Texts())
	}

	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the error line and its Retry button", func() bool {
		retry, ok := f.tt.AccessByRole(ui.RoleButton, "Retry")
		return ok && !retry.Disabled && f.tt.HasText("ProviderBizError")
	})
	if retries := buttonsNamed(f.tt, "Retry"); len(retries) != 1 {
		t.Fatalf("Retry buttons on the error line = %d, want 1; texts %q", len(retries), f.tt.Texts())
	}
	if got := len(f.sh.chatMessages.Peek()); got != 1 {
		t.Fatalf("messages after the failed send = %d, want the user's one only", got)
	}

	// The server recovers and holds the retried reply after its first chunk.
	f.stub.SetChatChunks("Recovered", " reply")
	f.stub.HoldChat()
	t.Cleanup(f.stub.ReleaseChat)
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the retried reply mid-stream", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(f.stub.ChatRequests()) == 2 && f.sh.chatStreaming.Peek() &&
			len(ms) == 2 && ms[1].text.Peek() == "Recovered"
	})

	calls := f.stub.ChatRequests()
	if len(calls) != 2 {
		t.Fatalf("chat requests after Retry = %d, want 2", len(calls))
	}
	if !bytes.Equal(calls[0].Body, calls[1].Body) {
		t.Errorf("retried request body = %s, want the failed send's body %s", calls[1].Body, calls[0].Body)
	}
	bodies := sentBodies(t, f.stub)
	want := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Hello"},
	}
	if len(bodies) != 2 || !slices.Equal(bodies[1].Messages, want) {
		t.Errorf("retried messages = %+v, want %+v", bodies, want)
	}

	// The error line is gone while the retried reply streams.
	if f.sh.chatError.Peek() != "" {
		t.Errorf("chat error while the retry streams = %q, want empty", f.sh.chatError.Peek())
	}
	for _, gone := range []string{"ProviderBizError", "the provider is down", "Could not send"} {
		if f.tt.HasText(gone) {
			t.Errorf("error text %q still shown while the retry streams; texts %q", gone, f.tt.Texts())
		}
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown while the retried reply streams; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); ok {
		t.Errorf("Send shown while the retried reply streams; want Stop in its place; texts %q", f.tt.Texts())
	}
	if stop, ok := f.tt.AccessByRole(ui.RoleButton, "Stop"); !ok || stop.Disabled {
		t.Errorf("Stop while the retried reply streams = %+v (present %v), want present and enabled", stop, ok)
	}
	if edits := buttonsNamed(f.tt, "Edit"); len(edits) != 1 || !edits[0].Disabled {
		t.Errorf("Edit buttons while the retried reply streams = %+v, want the user's one disabled", edits)
	}
	if deletes := messageButtonsNamed(f.tt, "Delete"); len(deletes) != 2 || !deletes[0].Disabled || !deletes[1].Disabled {
		t.Errorf("Delete buttons while the retried reply streams = %+v, want both disabled", deletes)
	}
	if regen, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); !ok || !regen.Disabled {
		t.Errorf("Regenerate while the retried reply streams = %+v (present %v), want present and disabled", regen, ok)
	}
	if copies := buttonsNamed(f.tt, "Copy"); len(copies) != 2 || copies[0].Disabled || copies[1].Disabled {
		t.Errorf("Copy buttons while the retried reply streams = %+v, want both enabled", copies)
	}
	clickCopy(t, f.tt, 0)
	if got := f.tt.Clipboard(); got != "Hello" {
		t.Errorf("clipboard after copying the user message mid-stream = %q, want %q", got, "Hello")
	}
	clickCopy(t, f.tt, 1)
	if got := f.tt.Clipboard(); got != "Recovered" {
		t.Errorf("clipboard after copying the streaming reply = %q, want the partial content %q", got, "Recovered")
	}

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the retried reply to finish", func() bool {
		ms := f.sh.chatMessages.Peek()
		return !f.sh.chatStreaming.Peek() && len(ms) == 2 && ms[1].text.Peek() == "Recovered reply" &&
			f.tt.HasText("Recovered reply")
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown after the retried reply succeeded; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Stop"); ok {
		t.Errorf("Stop shown after the retried reply finished; texts %q", f.tt.Texts())
	}
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Send after the retried reply with an empty composer = %+v (present %v), want present and disabled", send, ok)
	}
	if regen, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); !ok || regen.Disabled {
		t.Errorf("Regenerate after the retried reply = %+v (present %v), want present and enabled", regen, ok)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRetryDiscardsStreamErrorPartial checks Retry after a stream
// error: the error line carries Retry, clicking it discards the partial
// assistant reply the failed stream left first, re-sends the same request
// body and streams the reply into a fresh assistant row.
func TestShellChatRetryDiscardsStreamErrorPartial(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatDeltas(
			sessiontest.ChatDelta{Reasoning: "Old thought", Content: "Partial answer"},
		)
		s.FailChatStream("upstream exploded")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the stream error line and the partial reply", func() bool {
		ms := f.sh.chatMessages.Peek()
		return !f.sh.chatStreaming.Peek() && len(ms) == 2 &&
			f.tt.HasText("Partial answer") && f.tt.HasText("upstream exploded")
	})
	retry, ok := f.tt.AccessByRole(ui.RoleButton, "Retry")
	if !ok || retry.Disabled {
		t.Fatalf("Retry on the stream error line = %+v (present %v), want present and enabled", retry, ok)
	}
	failedPartial := f.sh.chatMessages.Peek()[1]
	if failedPartial.text.Peek() != "Partial answer" || failedPartial.reasoning.Peek() != "Old thought" {
		t.Fatalf("failed partial reply = %q / %q, want Partial answer / Old thought",
			failedPartial.text.Peek(), failedPartial.reasoning.Peek())
	}

	// The server recovers and holds the retried reply after its first chunk.
	f.stub.SetLobeChatDeltas(
		sessiontest.ChatDelta{Reasoning: "New thought, ", Content: "Fresh "},
		sessiontest.ChatDelta{Content: "answer"},
	)
	f.stub.HoldChat()
	t.Cleanup(f.stub.ReleaseChat)
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the retried reply mid-stream with the partial discarded", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(f.stub.ChatRequests()) == 2 && f.sh.chatStreaming.Peek() &&
			len(ms) == 2 && ms[1] != failedPartial && ms[1].text.Peek() == "Fresh "
	})
	if f.tt.HasText("Partial answer") || f.tt.HasText("Old thought") {
		t.Errorf("the failed partial reply is still shown after Retry; texts %q", f.tt.Texts())
	}
	if f.sh.chatError.Peek() != "" {
		t.Errorf("chat error while the retry streams = %q, want empty", f.sh.chatError.Peek())
	}
	for _, gone := range []string{"upstream exploded", "Could not send"} {
		if f.tt.HasText(gone) {
			t.Errorf("error text %q still shown while the retry streams; texts %q", gone, f.tt.Texts())
		}
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown while the retried reply streams; texts %q", f.tt.Texts())
	}
	if got := f.sh.chatMessages.Peek()[1].reasoning.Peek(); got != "New thought, " {
		t.Errorf("the fresh reply's reasoning mid-stream = %q, want %q", got, "New thought, ")
	}

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the retried reply to finish", func() bool {
		ms := f.sh.chatMessages.Peek()
		return !f.sh.chatStreaming.Peek() && len(ms) == 2 && ms[1].text.Peek() == "Fresh answer" &&
			f.tt.HasText("Fresh answer")
	})
	if f.tt.HasText("Partial answer") || f.tt.HasText("Old thought") {
		t.Errorf("the failed partial reply is still shown after the retry; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Thinking")); got != 1 {
		t.Errorf("Thinking rows after the retry = %d, want 1 (the fresh reply's reasoning only); texts %q", got, f.tt.Texts())
	}
	clickButtonNamed(t, f.tt, "Thinking", 0)
	eventually(t, f.tt, "the fresh reply's reasoning", func() bool {
		return f.tt.HasText("New thought,")
	})
	if f.tt.HasText("Old thought") {
		t.Errorf("the discarded partial reply's reasoning is shown; texts %q", f.tt.Texts())
	}

	calls := f.stub.ChatRequests()
	if len(calls) != 2 {
		t.Fatalf("chat requests after Retry = %d, want 2", len(calls))
	}
	if !bytes.Equal(calls[0].Body, calls[1].Body) {
		t.Errorf("retried request body = %s, want the failed send's body %s", calls[1].Body, calls[0].Body)
	}
	bodies := sentBodies(t, f.stub)
	want := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Hello"},
	}
	if len(bodies) != 2 || !slices.Equal(bodies[1].Messages, want) {
		t.Errorf("retried messages = %+v, want %+v", bodies, want)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown after the retried reply succeeded; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRetryDisabledWhileStreamingAndAbsentInHistory checks that the
// error line's Retry is disabled while a reply streams (and its handler
// refuses), and that Retry is absent in a saved conversation with no failed
// attempt (F-058) and in a new chat with no failed attempt.
func TestShellChatRetryDisabledWhileStreamingAndAbsentInHistory(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Saved question")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Saved answer")},
		)
		s.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown in a new chat with no failed attempt; texts %q", f.tt.Texts())
	}

	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the error line with Retry", func() bool {
		retry, ok := f.tt.AccessByRole(ui.RoleButton, "Retry")
		return ok && !retry.Disabled && f.tt.HasText("ProviderBizError")
	})

	// While a reply streams the Retry control is disabled and its handler
	// sends nothing.
	f.sh.chatStreaming.Set(true)
	f.tt.Frame()
	if retry, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); !ok || !retry.Disabled {
		t.Errorf("Retry while a reply streams = %+v (present %v), want present and disabled", retry, ok)
	}
	before := len(f.stub.ChatRequests())
	f.sh.retryChatSend()
	f.tt.Frame()
	if got := len(f.stub.ChatRequests()); got != before {
		t.Errorf("chat requests after retryChatSend while streaming = %d, want %d (Retry disabled)", got, before)
	}
	if got := len(f.sh.chatMessages.Peek()); got != 1 {
		t.Errorf("messages after retryChatSend while streaming = %d, want 1 (unchanged)", got)
	}
	f.sh.chatStreaming.Set(false)
	f.tt.Frame()

	// Selecting the saved conversation opens its history with the composer
	// ready: the old error line and Retry are gone and Retry sends nothing.
	// The failed send saved its user message into a new conversation and
	// reloaded the list; wait for that reload — the list loaded and the
	// column showing its rows — so the saved conversation's row is back
	// before clicking it.
	eventually(t, f.tt, "the conversations reloaded after the failed send", func() bool {
		st := f.sh.hist.State()
		return st.TopicsStatus == history.Ready && len(st.Topics) == 2
	})
	waitConversations(t, f, "First chat", "Hello")
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the saved conversation's messages", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled &&
			f.tt.HasExactText("Saved question") && f.tt.HasText("Saved answer")
	})
	for _, gone := range []string{"ProviderBizError", "the provider is down", "Could not send"} {
		if f.tt.HasText(gone) {
			t.Errorf("error text %q shown in the saved conversation; texts %q", gone, f.tt.Texts())
		}
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown in a saved conversation with no failed attempt; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Stop"); ok {
		t.Errorf("Stop shown in the saved conversation; texts %q", f.tt.Texts())
	}
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Send in the saved conversation = %+v (present %v), want present and disabled", send, ok)
	}
	before = len(f.stub.ChatRequests())
	f.sh.retryChatSend()
	f.tt.Frame()
	if got := len(f.stub.ChatRequests()); got != before {
		t.Errorf("chat requests after retryChatSend in the saved conversation = %d, want %d", got, before)
	}
	if f.sh.chatFailed != nil {
		t.Errorf("failed attempt kept after opening a saved conversation")
	}

	// A new chat has the composer again and still no Retry.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown in a new chat with no failed attempt; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok {
		t.Errorf("Send missing in a new chat; texts %q", f.tt.Texts())
	}
	if got := len(f.sh.chatMessages.Peek()); got != 0 {
		t.Errorf("messages in a new chat = %d, want 0", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
