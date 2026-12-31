package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// buttonsNamed returns the accessible info of the buttons named name, in
// tree order.
func buttonsNamed(tt *ui.Tester, name string) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == name {
			out = append(out, a)
		}
	}
	return out
}

// messageButtonsNamed returns the buttons named name that belong to the
// Messages list (the message action bars), leaving out the Conversations
// column's own Rename and Delete actions.
func messageButtonsNamed(tt *ui.Tester, name string) []ui.AccessInfo {
	list, ok := tt.AccessByRole(ui.RoleList, "Messages")
	if !ok {
		return nil
	}
	var out []ui.AccessInfo
	for _, a := range buttonsNamed(tt, name) {
		if a.Bounds.X >= list.Bounds.X {
			out = append(out, a)
		}
	}
	return out
}

// byPosition orders accessible info top to bottom, then left to right.
func byPosition(a, b ui.AccessInfo) int {
	switch {
	case a.Bounds.Y < b.Bounds.Y:
		return -1
	case a.Bounds.Y > b.Bounds.Y:
		return 1
	case a.Bounds.X < b.Bounds.X:
		return -1
	case a.Bounds.X > b.Bounds.X:
		return 1
	}
	return 0
}

// clickCopy clicks the i-th Copy button (top to bottom) in the window.
func clickCopy(t *testing.T, tt *ui.Tester, i int) {
	t.Helper()
	bs := buttonsNamed(tt, "Copy")
	if len(bs) <= i {
		t.Fatalf("Copy buttons = %d, want at least %d; texts %q", len(bs), i+1, tt.Texts())
	}
	slices.SortFunc(bs, byPosition)
	b := bs[i]
	if b.Bounds.Empty() {
		t.Fatalf("Copy button %d has no visible bounds: %+v", i, b)
	}
	tt.ClickAt(b.Bounds.Center())
}

// TestShellChatCopyUserAndAssistantMessages checks that every message row
// has a Copy button (accessible name "Copy") that writes the message's raw
// text to the clipboard through MyGo, with no network request: the user's
// text as sent and the assistant's raw Markdown source.
func TestShellChatCopyUserAndAssistantMessages(t *testing.T) {
	const userText = "Hello **user**"
	const assistantRaw = "Answer with **bold** and `code`."
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks(assistantRaw)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, userText)
	eventually(t, f.tt, "the reply to finish", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("bold")
	})
	if f.tt.HasText("**bold**") {
		t.Errorf("assistant markdown shown raw; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "one Copy button per message", func() bool {
		return len(buttonsNamed(f.tt, "Copy")) == 2
	})

	before := len(f.stub.Requests())
	clickCopy(t, f.tt, 0)
	if got := f.tt.Clipboard(); got != userText {
		t.Errorf("clipboard after the user Copy = %q, want %q", got, userText)
	}
	clickCopy(t, f.tt, 1)
	if got := f.tt.Clipboard(); got != assistantRaw {
		t.Errorf("clipboard after the assistant Copy = %q, want the raw markdown %q", got, assistantRaw)
	}
	if got := len(f.stub.Requests()); got != before {
		t.Errorf("API requests after Copy = %d, want %d (Copy uses no network)", got, before)
	}
	if got := len(f.stub.ChatRequests()); got != 1 {
		t.Errorf("chat requests after Copy = %d, want 1 (Copy opens no request)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRegenerateReplacesLastReply checks that the last assistant
// reply of a new chat offers Regenerate: it removes that reply, sends the
// conversation up to and including the preceding user message through the
// F-052 chat path, streams the new reply into a fresh assistant row, and is
// disabled while streaming while Copy stays on every row.
func TestShellChatRegenerateReplacesLastReply(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("First reply")
	})
	eventually(t, f.tt, "the Regenerate button after the first reply", func() bool {
		b, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate")
		return ok && !b.Disabled
	})

	f.stub.SetChatChunks("Second reply")
	sendChatMessage(t, f, "Second question")
	eventually(t, f.tt, "the second reply", func() bool {
		return len(f.stub.ChatRequests()) == 2 && len(f.sh.chatMessages.Peek()) == 4 &&
			!f.sh.chatStreaming.Peek() && f.tt.HasText("Second reply")
	})

	// Every message has Copy; only the last assistant reply has Regenerate.
	copies := buttonsNamed(f.tt, "Copy")
	if len(copies) != 4 {
		t.Fatalf("Copy buttons = %d, want 4 (one per message); texts %q", len(copies), f.tt.Texts())
	}
	regens := buttonsNamed(f.tt, "Regenerate")
	if len(regens) != 1 {
		t.Fatalf("Regenerate buttons = %d, want 1 (the last assistant reply only); texts %q", len(regens), f.tt.Texts())
	}
	if regens[0].Disabled {
		t.Errorf("Regenerate disabled with the last reply complete: %+v", regens[0])
	}
	slices.SortFunc(copies, byPosition)
	lastCopy := copies[len(copies)-1]
	if dy := regens[0].Bounds.Center().Y - lastCopy.Bounds.Center().Y; dy < -4 || dy > 4 {
		t.Errorf("Regenerate at y=%.1f is not in the last assistant row (its Copy at y=%.1f)",
			regens[0].Bounds.Center().Y, lastCopy.Bounds.Center().Y)
	}
	oldID := f.sh.chatMessages.Peek()[3].id

	// Regenerate: the old reply leaves, the new one streams into a fresh row.
	f.stub.SetChatChunks("Regenerated ", "answer")
	f.stub.HoldChat()
	if err := f.tt.Click("Regenerate"); err != nil {
		t.Fatalf("click Regenerate: %v", err)
	}
	eventually(t, f.tt, "the regenerated reply mid-stream", func() bool {
		ms := f.sh.chatMessages.Peek()
		return len(f.stub.ChatRequests()) == 3 && f.sh.chatStreaming.Peek() &&
			len(ms) == 4 && ms[3].id != oldID && ms[3].text.Peek() == "Regenerated "
	})
	if f.tt.HasText("Second reply") {
		t.Errorf("the old reply is still shown while regenerating; texts %q", f.tt.Texts())
	}
	if regen, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); !ok || !regen.Disabled {
		t.Errorf("Regenerate while streaming = %+v (present %v), want present and disabled", regen, ok)
	}
	if got := len(buttonsNamed(f.tt, "Copy")); got != 4 {
		t.Errorf("Copy buttons while streaming = %d, want 4 (Copy stays on every row)", got)
	}
	if got := len(f.stub.ChatRequests()); got != 3 {
		t.Errorf("chat requests while streaming = %d, want 3 (Regenerate disabled)", got)
	}

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the regenerated reply to finish", func() bool {
		ms := f.sh.chatMessages.Peek()
		return !f.sh.chatStreaming.Peek() && len(ms) == 4 && ms[3].text.Peek() == "Regenerated answer"
	})
	if !f.tt.HasText("Regenerated answer") {
		t.Errorf("the regenerated reply is not shown; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Second reply") {
		t.Errorf("the old reply is still shown after Regenerate; texts %q", f.tt.Texts())
	}
	if regen, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); !ok || regen.Disabled {
		t.Errorf("Regenerate after the regenerated reply = %+v (present %v), want present and enabled", regen, ok)
	}

	bodies := sentBodies(t, f.stub)
	if len(bodies) != 3 {
		t.Fatalf("chat requests = %d, want 3", len(bodies))
	}
	want := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "First question"},
		{Role: chat.RoleAssistant, Content: "First reply"},
		{Role: chat.RoleUser, Content: "Second question"},
	}
	if !slices.Equal(bodies[2].Messages, want) {
		t.Errorf("regenerate messages = %+v, want %+v (assistant dropped, through the last user message)", bodies[2].Messages, want)
	}
	if bodies[2].Model != "gpt-4o" || bodies[2].Provider != "openai" {
		t.Errorf("regenerate model/provider = %q/%q, want gpt-4o/openai", bodies[2].Model, bodies[2].Provider)
	}
	if bodies[2].Temperature != 1 || !bodies[2].Stream {
		t.Errorf("regenerate temperature/stream = %v/%v, want 1/true", bodies[2].Temperature, bodies[2].Stream)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRegenerateFailureKeepsUserMessage checks that a failed
// regenerate follows the F-052 error-line rules: it shows the HTTP status
// and error type/message, removes the empty replacement reply, keeps the
// user message (now the last item, so Regenerate is absent) and keeps Copy.
func TestShellChatRegenerateFailureKeepsUserMessage(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the first reply", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("First reply")
	})
	f.stub.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	if err := f.tt.Click("Regenerate"); err != nil {
		t.Fatalf("click Regenerate: %v", err)
	}
	eventually(t, f.tt, "the regenerate error line", func() bool {
		return len(f.stub.ChatRequests()) == 2 && f.tt.HasText("ProviderBizError") && f.tt.HasText("the provider is down")
	})
	for _, want := range []string{"HTTP 500", "ProviderBizError", "the provider is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if !f.tt.HasExactText("Hello") {
		t.Errorf("the user message is missing after the failed regenerate; texts %q", f.tt.Texts())
	}
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 1 || ms[0].role != chat.RoleUser {
		t.Errorf("messages after the failed regenerate = %d, want the user's one only", len(ms))
	}
	if f.tt.HasText("First reply") {
		t.Errorf("the old reply is still shown after the failed regenerate; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); ok {
		t.Errorf("Regenerate shown with the last item a user message; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Copy")); got != 1 {
		t.Errorf("Copy buttons = %d, want 1 after the failed regenerate", got)
	}
	bodies := sentBodies(t, f.stub)
	want := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Hello"},
	}
	if len(bodies) != 2 || !slices.Equal(bodies[1].Messages, want) {
		t.Errorf("regenerate messages = %+v, want %+v", bodies, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatRegenerateAbsentWithoutModel checks that an agent without a
// Model (or Provider) shows no Regenerate even with a completed assistant
// reply as the last item of a new chat, while Copy remains.
func TestShellChatRegenerateAbsentWithoutModel(t *testing.T) {
	tests := []struct {
		name  string
		agent sessiontest.Agent
	}{
		{name: "no model", agent: chatAgent("agt-1", "Researcher", "openai", "", "You are helpful.")},
		{name: "no provider", agent: chatAgent("agt-1", "Researcher", "", "gpt-4o", "You are helpful.")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newSessionFixture(t, func(s *sessiontest.Server) {
				s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
				s.SetAgents(tc.agent)
			})
			openChat(t, f, "Researcher")
			// A model-less agent cannot send through the composer, so put a
			// completed exchange in the new chat to check the condition.
			user := &chatMessage{id: 1, role: chat.RoleUser, mine: true, text: ui.NewSignal("Hello"), done: ui.NewSignal(true)}
			reply := &chatMessage{id: 2, role: chat.RoleAssistant, text: ui.NewSignal("Hi there"), done: ui.NewSignal(true)}
			f.sh.chatNext = 2
			f.sh.chatMessages.Set([]*chatMessage{user, reply})
			f.tt.Frame()
			eventually(t, f.tt, "the in-memory messages", func() bool {
				return f.tt.HasExactText("Hello") && f.tt.HasText("Hi there")
			})
			if _, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); ok {
				t.Errorf("Regenerate shown for an agent without a %s; texts %q", tc.name, f.tt.Texts())
			}
			if got := len(buttonsNamed(f.tt, "Copy")); got != 2 {
				t.Errorf("Copy buttons = %d, want 2 (one per message)", got)
			}
			f.sh.regenerateLastReply()
			f.tt.Frame()
			if got := len(f.sh.chatMessages.Peek()); got != 2 {
				t.Errorf("messages after regenerate = %d, want 2 (unchanged)", got)
			}
			if got := len(f.stub.ChatRequests()); got != 0 {
				t.Errorf("chat requests = %d, want 0 for an agent without a %s", got, tc.name)
			}
			if u := f.tt.Untracked(); len(u) > 0 {
				t.Errorf("signals read once, outside any binding, at %v", u)
			}
		})
	}
}

// TestShellChatHistoryCopyOnlyNoRegenerate checks that a selected saved
// conversation shows Copy on every message and no Regenerate: Copy writes
// the raw texts, history is not modified and no chat request is made.
func TestShellChatHistoryCopyOnlyNoRegenerate(t *testing.T) {
	const userText = "Saved **question**"
	const assistantText = "Saved **answer**"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr(userText)},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr(assistantText)},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the topic's messages with Copy buttons", func() bool {
		return f.tt.HasExactText(userText) && f.tt.HasText("Saved answer") &&
			len(buttonsNamed(f.tt, "Copy")) == 2
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); ok {
		t.Errorf("Regenerate shown in read-only history; texts %q", f.tt.Texts())
	}
	before := len(f.stub.Requests())
	clickCopy(t, f.tt, 0)
	if got := f.tt.Clipboard(); got != userText {
		t.Errorf("clipboard after the history user Copy = %q, want the raw text %q", got, userText)
	}
	clickCopy(t, f.tt, 1)
	if got := f.tt.Clipboard(); got != assistantText {
		t.Errorf("clipboard after the history assistant Copy = %q, want the raw markdown %q", got, assistantText)
	}
	if got := len(f.stub.Requests()); got != before {
		t.Errorf("API requests after history Copy = %d, want %d (no network)", got, before)
	}
	// The read-only history is never regenerated or modified.
	f.sh.regenerateLastReply()
	f.tt.Frame()
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 {
		t.Fatalf("history messages after regenerate = %d, want 2 unchanged", len(ms))
	}
	if ms[0].text.Peek() != userText || ms[1].text.Peek() != assistantText || !ms[1].fromHistory {
		t.Errorf("history messages changed: %q, %q (fromHistory=%v)", ms[0].text.Peek(), ms[1].text.Peek(), ms[1].fromHistory)
	}
	if got := len(f.stub.ChatRequests()); got != 0 {
		t.Errorf("chat requests from read-only history = %d, want 0", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); ok {
		t.Errorf("Regenerate shown after the history regenerate call; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
