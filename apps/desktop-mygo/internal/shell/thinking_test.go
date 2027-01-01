package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// isThinkingHeader reports whether label is a Thinking row's header: the row
// reads "Thinking" while its reasoning runs and LobeHub's "Deeply thought"
// wording — "Deeply thought (in N seconds)" when the duration is known —
// once it is done.
func isThinkingHeader(label string) bool {
	return label == thinkingInProgress || label == thinkingDone ||
		strings.HasPrefix(label, thinkingDone+" (in ")
}

// thinkingButton returns the accessible info of the message's Thinking
// toggle row, named by its header text.
func thinkingButton(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	rows := thinkingButtons(tt)
	if len(rows) != 1 {
		t.Fatalf("Thinking rows = %d, want 1; texts %q", len(rows), tt.Texts())
	}
	return rows[0]
}

// thinkingButtons returns the accessible info of every Thinking toggle row,
// top to bottom.
func thinkingButtons(tt *ui.Tester) []ui.AccessInfo {
	var rows []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && isThinkingHeader(a.Name) {
			rows = append(rows, a)
		}
	}
	slices.SortFunc(rows, byPosition)
	return rows
}

// clickThinkingRow clicks the i-th Thinking row, top to bottom.
func clickThinkingRow(t *testing.T, tt *ui.Tester, i int) {
	t.Helper()
	rows := thinkingButtons(tt)
	if len(rows) <= i {
		t.Fatalf("Thinking rows = %d, want at least %d; texts %q", len(rows), i+1, tt.Texts())
	}
	b := rows[i]
	if b.Bounds.Empty() {
		t.Fatalf("Thinking row %d has no visible bounds: %+v", i, b)
	}
	tt.ClickAt(b.Bounds.Center())
}

// focusThinkingRow gives the keyboard focus to the i-th Thinking row.
func focusThinkingRow(t *testing.T, tt *ui.Tester, i int) {
	t.Helper()
	rows := thinkingButtons(tt)
	if len(rows) <= i {
		t.Fatalf("Thinking rows = %d, want at least %d; texts %q", len(rows), i+1, tt.Texts())
	}
	if err := tt.Focus(rows[i].Name); err != nil {
		t.Fatalf("focus the Thinking row: %v", err)
	}
}

// TestShellChatThinkingStreamsThenCollapsesAndToggles checks the Thinking
// block of a streamed reply over the real LobeHub SSE protocol (event:
// reasoning / event: text JSON-string events): while the reasoning streams
// the block is expanded, its header reads "Thinking" and it shows the
// reasoning text live; when the stream completes it collapses to a single
// muted row above the answer whose header reads LobeHub's "Deeply thought
// (in N seconds)" with the reasoning's duration (still rendered as native
// Markdown); clicking the row or pressing Enter/Space on it toggles the
// reasoning text; Copy copies the answer content only.
func TestShellChatThinkingStreamsThenCollapsesAndToggles(t *testing.T) {
	const reasoningText = "First thought, second thought."
	const answerRaw = "The **answer**."
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(
			sessiontest.ChatDelta{Reasoning: "First thought, "},
			sessiontest.ChatDelta{Content: "The "},
			sessiontest.ChatDelta{Reasoning: "second thought."},
			sessiontest.ChatDelta{Content: "**answer**."},
		)
		s.HoldChat()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Explain")

	// While the reply streams the Thinking block is expanded and shows the
	// reasoning text that has arrived so far, live.
	eventually(t, f.tt, "the first reasoning chunk in an expanded Thinking block", func() bool {
		return f.tt.HasText("First thought,") && f.tt.HasExactText("Thinking")
	})
	first := thinkingButton(t, f.tt)
	if !first.Expanded {
		t.Errorf("Thinking row while streaming = %+v, want expanded", first)
	}
	if f.tt.HasText("second thought.") {
		t.Errorf("reasoning not yet streamed is shown; texts %q", f.tt.Texts())
	}
	if !f.sh.chatStreaming.Peek() {
		t.Fatalf("the stream finished before ReleaseChat")
	}

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the reply to finish", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("answer") && !f.tt.HasText("**answer**")
	})
	done := thinkingButton(t, f.tt)
	if done.Expanded {
		t.Errorf("Thinking row after the stream = %+v, want collapsed", done)
	}
	if f.tt.HasText("First thought,") || f.tt.HasText("second thought.") {
		t.Errorf("collapsed Thinking block still shows reasoning; texts %q", f.tt.Texts())
	}
	if !strings.HasPrefix(done.Name, thinkingDone) {
		t.Errorf("collapsed Thinking row = %q, want LobeHub's %q wording; texts %q", done.Name, thinkingDone, f.tt.Texts())
	}
	// The Thinking row sits above the answer text.
	answerBox, ok := f.tt.Find("The answer.")
	if !ok {
		t.Fatalf("answer text not found; texts %q", f.tt.Texts())
	}
	if done.Bounds.Y >= answerBox.Y {
		t.Errorf("Thinking row y=%.1f is not above the answer y=%.1f", done.Bounds.Y, answerBox.Y)
	}

	// Clicking the row expands the block to the whole reasoning text; a
	// second click collapses it.
	clickThinkingRow(t, f.tt, 0)
	eventually(t, f.tt, "the expanded Thinking block", func() bool {
		return f.tt.HasText(reasoningText)
	})
	if b := thinkingButton(t, f.tt); !b.Expanded {
		t.Errorf("Thinking row after click = %+v, want expanded", b)
	}
	clickThinkingRow(t, f.tt, 0)
	eventually(t, f.tt, "the collapsed Thinking block", func() bool {
		return !f.tt.HasText("First thought,") && !f.tt.HasText("second thought.")
	})
	if b := thinkingButton(t, f.tt); b.Expanded {
		t.Errorf("Thinking row after second click = %+v, want collapsed", b)
	}

	// Enter and Space on the focused row toggle it too.
	focusThinkingRow(t, f.tt, 0)
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the Thinking block expanded by Enter", func() bool {
		return f.tt.HasText(reasoningText)
	})
	if b := thinkingButton(t, f.tt); !b.Expanded {
		t.Errorf("Thinking row after Enter = %+v, want expanded", b)
	}
	f.tt.Key(0, ui.KeySpace)
	eventually(t, f.tt, "the Thinking block collapsed by Space", func() bool {
		return !f.tt.HasText("First thought,") && !f.tt.HasText("second thought.")
	})
	if b := thinkingButton(t, f.tt); b.Expanded {
		t.Errorf("Thinking row after Space = %+v, want collapsed", b)
	}
	f.tt.Key(0, ui.KeySpace)
	eventually(t, f.tt, "the Thinking block expanded by Space", func() bool {
		return f.tt.HasText(reasoningText)
	})

	// Copy copies the message's answer only, never its reasoning.
	eventually(t, f.tt, "the Copy buttons", func() bool { return len(buttonsNamed(f.tt, "Copy")) == 2 })
	clickCopy(t, f.tt, 1)
	if got := f.tt.Clipboard(); got != answerRaw {
		t.Errorf("clipboard after the assistant Copy = %q, want the answer content only %q", got, answerRaw)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatNoThinkingWithoutReasoning checks that a reply without
// reasoning renders as before: no Thinking row while it streams and none
// after it completes.
func TestShellChatNoThinkingWithoutReasoning(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Plain **reply**"})
		s.HoldChat()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")

	eventually(t, f.tt, "the first content chunk mid-stream", func() bool {
		return f.sh.chatStreaming.Peek() && f.tt.HasText("Plain")
	})
	if f.tt.HasText("Thinking") {
		t.Errorf("Thinking shown mid-stream without reasoning; texts %q", f.tt.Texts())
	}
	if got := thinkingButtons(f.tt); len(got) != 0 {
		t.Errorf("Thinking row shown mid-stream without reasoning: %+v", got)
	}

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the reply to finish", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("Plain reply")
	})
	if f.tt.HasText("Thinking") || f.tt.HasText(thinkingDone) {
		t.Errorf("Thinking shown after a reply without reasoning; texts %q", f.tt.Texts())
	}
	if got := thinkingButtons(f.tt); len(got) != 0 {
		t.Errorf("Thinking row shown after a reply without reasoning: %+v", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatHistoryReasoningCollapsedAndToggleable checks that history
// messages whose server message carries a non-empty reasoning field — the
// real ModelReasoning object ({"content":"...","duration":...}) and the
// plain-string compatibility shape — show the same Thinking block, collapsed
// initially and toggleable, with their content as the answer; a message
// without reasoning shows no block, read-only history keeps Copy only, and
// Copy copies the answer content only.
func TestShellChatHistoryReasoningCollapsedAndToggleable(t *testing.T) {
	const reasoning = "Saved reasoning about the answer."
	const legacyReasoning = "Legacy reasoning stored as a plain string."
	const answer = "Saved **answer**"
	const legacyAnswer = "Legacy **answer**"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Saved **question**")},
			sessiontest.Message{
				Id: "m-2", Role: "assistant", Content: strptr(answer),
				Reasoning: &sessiontest.ModelReasoning{Content: reasoning, Duration: 1200},
			},
			sessiontest.Message{
				Id: "m-3", Role: "assistant", Content: strptr(legacyAnswer),
				ReasoningText: strptr(legacyReasoning),
			},
			sessiontest.Message{Id: "m-4", Role: "assistant", Content: strptr("No reasoning reply")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the saved messages", func() bool {
		return f.tt.HasText("Saved answer") && f.tt.HasText("Legacy answer") && f.tt.HasText("No reasoning reply")
	})

	// Both reasoning messages (the object shape and the plain string) show a
	// Thinking row, collapsed; the message without reasoning shows none.
	rows := thinkingButtons(f.tt)
	if len(rows) != 2 {
		t.Fatalf("Thinking rows in history = %d, want 2 (one per message with reasoning); texts %q", len(rows), f.tt.Texts())
	}
	if rows[0].Expanded || rows[1].Expanded {
		t.Errorf("history Thinking rows = %+v, want both collapsed initially", rows)
	}
	if f.tt.HasText(reasoning) || f.tt.HasText(legacyReasoning) {
		t.Errorf("collapsed history Thinking blocks show reasoning; texts %q", f.tt.Texts())
	}
	// The ModelReasoning object's duration is in the header, in LobeHub's
	// wording and to one decimal; the plain-string reasoning has none, so
	// its header carries the wording without a duration.
	if rows[0].Name != "Deeply thought (in 1.2 seconds)" {
		t.Errorf("history Thinking row with a duration = %q, want %q", rows[0].Name, "Deeply thought (in 1.2 seconds)")
	}
	if rows[1].Name != thinkingDone {
		t.Errorf("history Thinking row without a duration = %q, want %q", rows[1].Name, thinkingDone)
	}

	// Clicking the first row expands the ModelReasoning content only;
	// clicking the second expands the plain-string reasoning too.
	clickThinkingRow(t, f.tt, 0)
	eventually(t, f.tt, "the expanded ModelReasoning Thinking block", func() bool {
		return f.tt.HasText(reasoning) && !f.tt.HasText(legacyReasoning)
	})
	rows = thinkingButtons(f.tt)
	if !rows[0].Expanded || rows[1].Expanded {
		t.Errorf("history Thinking rows after the first click = %+v, want only the first expanded", rows)
	}
	clickThinkingRow(t, f.tt, 1)
	eventually(t, f.tt, "the expanded plain-string Thinking block", func() bool {
		return f.tt.HasText(legacyReasoning)
	})
	rows = thinkingButtons(f.tt)
	if !rows[0].Expanded || !rows[1].Expanded {
		t.Errorf("history Thinking rows after the second click = %+v, want both expanded", rows)
	}

	// Enter on the first focused row collapses it and Space expands it again.
	focusThinkingRow(t, f.tt, 0)
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the first history Thinking block collapsed by Enter", func() bool {
		return !f.tt.HasText(reasoning)
	})
	if rows := thinkingButtons(f.tt); rows[0].Expanded {
		t.Errorf("history Thinking row 0 after Enter = %+v, want collapsed", rows[0])
	}
	f.tt.Key(0, ui.KeySpace)
	eventually(t, f.tt, "the first history Thinking block expanded by Space", func() bool {
		return f.tt.HasText(reasoning)
	})

	// Saved history keeps Copy only: no Regenerate, Edit or Delete.
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); ok {
		t.Errorf("Regenerate shown in read-only history; texts %q", f.tt.Texts())
	}
	if got := len(messageButtonsNamed(f.tt, "Edit")); got != 0 {
		t.Errorf("Edit buttons in read-only history = %d, want 0", got)
	}
	if got := len(messageButtonsNamed(f.tt, "Delete")); got != 0 {
		t.Errorf("Delete buttons in read-only history = %d, want 0", got)
	}

	// Copy on the reasoning messages copies their answer content, not the
	// reasoning.
	eventually(t, f.tt, "the history Copy buttons", func() bool {
		return len(buttonsNamed(f.tt, "Copy")) == 4
	})
	clickCopy(t, f.tt, 1)
	if got := f.tt.Clipboard(); got != answer {
		t.Errorf("clipboard after the ModelReasoning message's Copy = %q, want the answer content only %q", got, answer)
	}
	clickCopy(t, f.tt, 2)
	if got := f.tt.Clipboard(); got != legacyAnswer {
		t.Errorf("clipboard after the plain-string message's Copy = %q, want the answer content only %q", got, legacyAnswer)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStreamErrorKeepsReasoningAndPartialAnswer checks that a
// stream error after reasoning and answer deltas arrived keeps the assistant
// message with the reasoning received so far (togglable from its Thinking
// row) and the partial answer, beside the error line.
func TestShellChatStreamErrorKeepsReasoningAndPartialAnswer(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatDeltas(
			sessiontest.ChatDelta{Reasoning: "Thought before the error."},
			sessiontest.ChatDelta{Content: "Partial answer"},
		)
		s.FailChatStream("upstream exploded")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the stream error line", func() bool {
		return f.tt.HasText("upstream exploded") && !f.sh.chatStreaming.Peek()
	})
	eventually(t, f.tt, "the partial answer after the stream error", func() bool {
		return f.tt.HasText("Partial answer")
	})
	if got := len(f.sh.chatMessages.Peek()); got != 2 {
		t.Errorf("messages after the stream error = %d, want the user's and the partial assistant message", got)
	}
	if got := thinkingButtons(f.tt); len(got) != 1 {
		t.Fatalf("Thinking rows after the stream error = %d, want 1; texts %q", len(got), f.tt.Texts())
	}
	if b := thinkingButton(t, f.tt); b.Expanded {
		t.Errorf("Thinking row after the stream error = %+v, want collapsed", b)
	}
	clickThinkingRow(t, f.tt, 0)
	eventually(t, f.tt, "the reasoning received before the error", func() bool {
		return f.tt.HasText("Thought before the error.")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatReasoningFollowsMessageActions checks that Regenerate, Delete
// and Edit drop the whole message with its reasoning: the old reply's
// reasoning goes when the reply is replaced or deleted, and a user message's
// Edit drops the reply after it together with its reasoning.
func TestShellChatReasoningFollowsMessageActions(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(
			sessiontest.ChatDelta{Reasoning: "First reasoning"},
			sessiontest.ChatDelta{Content: "First answer"},
		)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reasoning reply", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(ms) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("First answer") &&
			len(thinkingButtons(f.tt)) == 1
	})
	if got := f.sh.chatMessages.Peek()[1].reasoning.Peek(); got != "First reasoning" {
		t.Errorf("first reply reasoning = %q, want First reasoning", got)
	}

	// Regenerate replaces the whole reply, including its reasoning.
	f.stub.SetLobeChatDeltas(
		sessiontest.ChatDelta{Reasoning: "Second reasoning"},
		sessiontest.ChatDelta{Content: "Second answer"},
	)
	if err := f.tt.Click("Regenerate"); err != nil {
		t.Fatalf("click Regenerate: %v", err)
	}
	eventually(t, f.tt, "the regenerated reasoning reply", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(f.stub.ChatRequests()) == 2 && len(ms) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Second answer") && len(thinkingButtons(f.tt)) == 1
	})
	if got := f.sh.chatMessages.Peek()[1].reasoning.Peek(); got != "Second reasoning" {
		t.Errorf("regenerated reply reasoning = %q, want Second reasoning", got)
	}
	clickThinkingRow(t, f.tt, 0)
	eventually(t, f.tt, "the regenerated reasoning expanded", func() bool {
		return f.tt.HasText("Second reasoning")
	})
	if f.tt.HasText("First reasoning") {
		t.Errorf("old reasoning still shown after Regenerate; texts %q", f.tt.Texts())
	}

	// Delete removes the assistant message together with its reasoning.
	clickMessageButtonNamed(t, f.tt, "Delete", 1)
	eventually(t, f.tt, "the deleted reasoning reply", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(ms) == 1 && len(thinkingButtons(f.tt)) == 0 && !f.tt.HasText("Second answer")
	})
	if f.tt.HasText("Second reasoning") || f.tt.HasText(thinkingDone) || f.tt.HasText(thinkingInProgress) {
		t.Errorf("deleted message's reasoning still shown; texts %q", f.tt.Texts())
	}

	// Edit on a user message drops that message and the reply after it,
	// reasoning included.
	f.stub.SetLobeChatDeltas(
		sessiontest.ChatDelta{Reasoning: "Third reasoning"},
		sessiontest.ChatDelta{Content: "Third answer"},
	)
	sendChatMessage(t, f, "Third question")
	eventually(t, f.tt, "the third reasoning reply", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(ms) == 3 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Third answer") &&
			len(thinkingButtons(f.tt)) == 1
	})
	clickButtonNamed(t, f.tt, "Edit", 1) // the second user message, "Third question"
	eventually(t, f.tt, "the edited conversation", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(ms) == 1 && ms[0].text.Peek() == "First question"
	})
	if got := thinkingButtons(f.tt); len(got) != 0 {
		t.Errorf("Thinking rows after Edit = %d, want 0 (the reply was dropped with its reasoning)", len(got))
	}
	if f.tt.HasText("Third reasoning") || f.tt.HasText("Third answer") {
		t.Errorf("the reply dropped by Edit is still shown; texts %q", f.tt.Texts())
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || field.Value != "Third question" {
		t.Errorf("composer after Edit = %q (present %v), want Third question", field.Value, ok)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
