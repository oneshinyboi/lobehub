package shell

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// strptr returns a pointer to s, for the optional fields of sessiontest.Agent.
func strptr(s string) *string { return &s }

// chatAgent is an agent the agent list answers with, with its Provider,
// Model and SystemRole set (empty ones are left unset).
func chatAgent(id, title, provider, model, systemRole string) sessiontest.Agent {
	a := sessiontest.Agent{Id: id, Title: strptr(title)}
	if provider != "" {
		a.Provider = strptr(provider)
	}
	if model != "" {
		a.Model = strptr(model)
	}
	if systemRole != "" {
		a.SystemRole = strptr(systemRole)
	}
	return a
}

// openChat opens the Agents section and clicks the agent titled title, so
// its chat is open.
func openChat(t *testing.T, f *sessionFixture, title string) {
	t.Helper()
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText(title) })
	if err := f.tt.Click(title); err != nil {
		t.Fatalf("click agent %q: %v", title, err)
	}
	f.tt.Frame()
}

// sentBody is the JSON body of one chat request the stub received.
type sentBody struct {
	Model           string         `json:"model"`
	Provider        string         `json:"provider"`
	Messages        []chat.Message `json:"messages"`
	Temperature     int            `json:"temperature"`
	Stream          bool           `json:"stream"`
	ReasoningEffort string         `json:"reasoning_effort"`
	Thinking        *struct {
		Type string `json:"type"`
	} `json:"thinking"`
}

// sentBodies decodes every chat request body the stub received.
func sentBodies(t *testing.T, stub *sessiontest.Server) []sentBody {
	t.Helper()
	var out []sentBody
	for _, call := range stub.ChatRequests() {
		var body sentBody
		if err := json.Unmarshal(call.Body, &body); err != nil {
			t.Fatalf("decode chat body %s: %v", call.Body, err)
		}
		out = append(out, body)
	}
	return out
}

// TestShellChatOpensFromAgent checks that clicking an agent in the Agents
// list opens a chat for that agent: the header shows the agent's Title, the
// message list is empty, and the composer is a multiline TextArea, the model
// chip and a Send button that starts disabled while the text is empty, with
// no placeholder Add context field.
func TestShellChatOpensFromAgent(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
	})
	openChat(t, f, "Researcher")

	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Researcher" {
		t.Errorf("headings %q, want [Researcher] (the agent's Title)", hs)
	}
	msgField, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message text area missing; texts %q", f.tt.Texts())
	}
	if !msgField.Multiline {
		t.Errorf("Message field is not multiline: %+v", msgField)
	}
	if msgField.Placeholder == "" {
		t.Errorf("Message field has no placeholder")
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Context"); ok {
		t.Errorf("Context token field shown; the placeholder Add context field is removed; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Add context") {
		t.Errorf("Add context text shown; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Model"); !ok {
		t.Errorf("Model chip missing in the composer; texts %q", f.tt.Texts())
	}
	send, ok := f.tt.AccessByRole(ui.RoleButton, "Send")
	if !ok {
		t.Fatalf("Send button missing; texts %q", f.tt.Texts())
	}
	if !send.Disabled {
		t.Errorf("Send enabled with an empty composer: %+v", send)
	}
	if f.tt.HasExactText("No model configured") {
		t.Errorf("No model configured shown for a configured agent; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("No agents yet") || f.tt.HasExactText("Agents placeholder") {
		t.Errorf("agent list or placeholder shown with a chat open; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatSendsAndStreamsMarkdown checks the chat's send path through
// the shell: the user message shows, the composer clears, the request carries
// the provider path, the Bearer token, the agent's model and provider, the
// SystemRole and the new message, and the assistant reply streams in as
// native Markdown. Send is disabled while the reply streams, and a second
// message sends the prior user and assistant messages as history.
func TestShellChatSendsAndStreamsMarkdown(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Here is **bold**", "\n\nand `code`.")
		s.HoldChat()
	})
	openChat(t, f, "Researcher")

	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type("Hello there")
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || send.Disabled {
		t.Fatalf("Send disabled with text typed: %+v", send)
	}
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, f.tt, "the chat request", func() bool { return len(f.stub.ChatRequests()) == 1 })
	if !f.tt.HasExactText("Hello there") {
		t.Errorf("user message not shown; texts %q", f.tt.Texts())
	}
	if msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || msg.Value != "" {
		t.Errorf("composer after send = %q, want empty", msg.Value)
	}

	// The first chunk arrives and renders as Markdown (bold, not **bold**).
	eventually(t, f.tt, "the first streamed chunk as Markdown", func() bool {
		return f.tt.HasText("bold") && !f.tt.HasText("**bold**")
	})
	// While the reply streams the composer shows Stop in place of Send.
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message mid-stream: %v", err)
	}
	f.tt.Type("next")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); ok {
		t.Errorf("Send shown while a reply streams; want Stop in its place; texts %q", f.tt.Texts())
	}
	if stop, ok := f.tt.AccessByRole(ui.RoleButton, "Stop"); !ok || stop.Disabled {
		t.Errorf("Stop while a reply streams = %+v (present %v), want present and enabled", stop, ok)
	}
	if got := len(f.stub.ChatRequests()); got != 1 {
		t.Errorf("chat requests mid-stream = %d, want 1 (Stop is not Send)", got)
	}

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the rest of the reply", func() bool {
		return f.tt.HasText("code")
	})
	// The stream is done: Send is enabled again for the typed text.
	eventually(t, f.tt, "Send enabled after the stream", func() bool {
		send, ok := f.tt.AccessByRole(ui.RoleButton, "Send")
		return ok && !send.Disabled
	})

	calls := f.stub.ChatRequests()
	if len(calls) != 1 {
		t.Fatalf("chat requests = %d, want 1", len(calls))
	}
	call := calls[0]
	if call.Method != "POST" {
		t.Errorf("method = %q, want POST", call.Method)
	}
	if call.Path != "/webapi/chat/openai" {
		t.Errorf("path = %q, want /webapi/chat/openai", call.Path)
	}
	if call.ContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", call.ContentType)
	}
	if call.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", call.Authorization, sessiontest.AccessToken)
	}
	body := sentBodies(t, f.stub)[0]
	if body.Model != "gpt-4o" || body.Provider != "openai" {
		t.Errorf("model/provider = %q/%q, want gpt-4o/openai", body.Model, body.Provider)
	}
	if body.Temperature != 1 || !body.Stream {
		t.Errorf("temperature/stream = %v/%v, want 1/true", body.Temperature, body.Stream)
	}
	wantMessages := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Hello there"},
	}
	if !slices.Equal(body.Messages, wantMessages) {
		t.Errorf("messages = %+v, want %+v", body.Messages, wantMessages)
	}

	// The second message sends the prior user and assistant messages in
	// order before the new user message.
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send for the second message: %v", err)
	}
	eventually(t, f.tt, "the second reply", func() bool {
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4
	})
	bodies := sentBodies(t, f.stub)
	wantSecond := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Hello there"},
		{Role: chat.RoleAssistant, Content: "Here is **bold**\n\nand `code`."},
		{Role: chat.RoleUser, Content: "next"},
	}
	if !slices.Equal(bodies[1].Messages, wantSecond) {
		t.Errorf("second messages = %+v, want %+v", bodies[1].Messages, wantSecond)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatListFollowsEnd checks that the message list scrolls to and
// follows the end of the conversation: after enough turns to overflow the
// list, the last reply is in view.
func TestShellChatListFollowsEnd(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	openChat(t, f, "Researcher")

	const turns = 14
	for i := 0; i < turns; i++ {
		reply := fmt.Sprintf("reply-%02d", i)
		f.stub.SetChatChunks(reply)
		if err := f.tt.Click("Message"); err != nil {
			t.Fatalf("focus Message (turn %d): %v", i, err)
		}
		f.tt.Type(fmt.Sprintf("message-%02d", i))
		if err := f.tt.Click("Send"); err != nil {
			t.Fatalf("click Send (turn %d): %v", i, err)
		}
		want := i + 1
		eventually(t, f.tt, fmt.Sprintf("turn %d's reply", i), func() bool {
			return len(f.stub.ChatRequests()) == want &&
				len(f.sh.chatMessages.Peek()) == 2*want &&
				!f.sh.chatStreaming.Peek()
		})
		f.tt.Frame()
	}

	n := len(f.sh.chatMessages.Peek())
	if n != 2*turns {
		t.Fatalf("messages = %d, want %d", n, 2*turns)
	}
	if first, last := f.sh.chatList.Visible(); last < n-1 {
		t.Errorf("list visible rows %d..%d, want the last row %d in view after the replies", first, last, n-1)
	}
	lastReply := fmt.Sprintf("reply-%02d", turns-1)
	if !f.tt.HasText(lastReply) {
		t.Errorf("last reply %q not shown at the end of the list; texts %q", lastReply, f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatEnterSendsShiftAndCtrlEnterNewline checks the composer's keys
// with LobeHub's default Enter-to-send preference: Enter sends the message,
// Shift+Enter adds a newline to it, and Cmd/Ctrl+Enter breaks the line at the
// selection too — LobeHub's onPressEnter leaves Cmd/Ctrl+Enter to the editor
// when Enter sends and the host offers no alternate send, which the native
// app does not.
func TestShellChatEnterSendsShiftAndCtrlEnterNewline(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks("ok")
	})
	openChat(t, f, "Researcher")

	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type("line one")
	f.tt.Key(ui.Shift, ui.KeyEnter)
	f.tt.Type("line two")
	field, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok || field.Value != "line one\nline two" {
		t.Fatalf("Message value = %q, want %q (Shift+Enter adds a newline)", field.Value, "line one\nline two")
	}
	if got := len(f.stub.ChatRequests()); got != 0 {
		t.Fatalf("chat requests before Enter = %d, want 0", got)
	}

	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the chat request from Enter", func() bool { return len(f.stub.ChatRequests()) == 1 })
	eventually(t, f.tt, "the reply stream from Enter to finish", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2
	})
	body := sentBodies(t, f.stub)[0]
	if len(body.Messages) != 1 || body.Messages[0] != (chat.Message{Role: chat.RoleUser, Content: "line one\nline two"}) {
		t.Errorf("messages = %+v, want the two-line user message only (no system role)", body.Messages)
	}
	if msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || msg.Value != "" {
		t.Errorf("composer after Enter = %q, want empty", msg.Value)
	}

	// Cmd/Ctrl+Enter breaks the line at the caret and does not send.
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message again: %v", err)
	}
	f.tt.Type("second")
	// The break is an edit like typing: the conversation's draft holds it.
	if got := f.sh.draftText(f.sh.currentDraftKey()); got != "second" {
		t.Errorf("draft after typing = %q, want %q", got, "second")
	}
	f.tt.Key(ui.Cmd, ui.KeyEnter)
	if got := f.sh.draftText(f.sh.currentDraftKey()); got != "second\n" {
		t.Errorf("draft after Cmd/Ctrl+Enter = %q, want %q", got, "second\n")
	}
	f.tt.Type("line")
	field, ok = f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok || field.Value != "second\nline" {
		t.Errorf("Message value after Cmd/Ctrl+Enter = %q, want %q (Cmd/Ctrl+Enter breaks the line)", field.Value, "second\nline")
	}
	if got := len(f.stub.ChatRequests()); got != 1 {
		t.Errorf("chat requests after Cmd/Ctrl+Enter = %d, want 1 (Cmd/Ctrl+Enter breaks the line, it does not send)", got)
	}
	if got := f.sh.chatInput.Peek(); got != "second\nline" {
		t.Errorf("composer draft after Cmd/Ctrl+Enter = %q, want %q", got, "second\nline")
	}

	// Enter sends the two-line message.
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the chat request from Enter after Cmd/Ctrl+Enter", func() bool {
		return len(f.stub.ChatRequests()) == 2
	})
	if msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || msg.Value != "" {
		t.Errorf("composer after the second Enter = %q, want empty", msg.Value)
	}
	second := sentBodies(t, f.stub)[1]
	if len(second.Messages) == 0 || second.Messages[len(second.Messages)-1] != (chat.Message{Role: chat.RoleUser, Content: "second\nline"}) {
		t.Errorf("second request's last message = %+v, want the two-line user message", second.Messages)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatErrorLine checks that a failed chat request shows an error
// line under the last message with the server's error type and message, and
// that Send is enabled again afterwards.
func TestShellChatErrorLine(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	})
	openChat(t, f, "Researcher")

	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type("Hello")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, f.tt, "the error line", func() bool {
		return f.tt.HasText("ProviderBizError") && f.tt.HasText("the provider is down")
	})
	for _, want := range []string{"HTTP 500", "ProviderBizError", "the provider is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if !f.tt.HasExactText("Hello") {
		t.Errorf("user message missing on the error state; texts %q", f.tt.Texts())
	}
	// A request that failed before any text came leaves no empty assistant
	// message in the conversation.
	if ms := f.sh.chatMessages.Peek(); len(ms) != 1 {
		t.Errorf("messages after the failed request = %d, want only the user's one", len(ms))
	}

	// Send is enabled again for the next message, and the request carries no
	// empty assistant message from the failed turn.
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message after the error: %v", err)
	}
	f.tt.Type("Try again")
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || send.Disabled {
		t.Errorf("Send disabled after the error with text typed: %+v", send)
	}
	f.stub.SetChatChunks("Recovered reply")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send after the error: %v", err)
	}
	eventually(t, f.tt, "the recovered reply", func() bool {
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Recovered reply")
	})
	if f.tt.HasText("ProviderBizError") {
		t.Errorf("error line still shown after the next send; texts %q", f.tt.Texts())
	}
	bodies := sentBodies(t, f.stub)
	want := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Hello"},
		{Role: chat.RoleUser, Content: "Try again"},
	}
	if !slices.Equal(bodies[1].Messages, want) {
		t.Errorf("second request messages = %+v, want %+v (no empty assistant from the failed turn)", bodies[1].Messages, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatNoModelConfigured checks that an agent without a Provider or
// a Model shows "No model configured" in the composer, keeps Send disabled
// and sends no request.
func TestShellChatNoModelConfigured(t *testing.T) {
	tests := []struct {
		name  string
		agent sessiontest.Agent
	}{
		{name: "no provider or model", agent: chatAgent("agt-1", "Researcher", "", "", "You are helpful.")},
		{name: "no model", agent: chatAgent("agt-1", "Researcher", "openai", "", "")},
		{name: "no provider", agent: chatAgent("agt-1", "Researcher", "", "gpt-4o", "")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newSessionFixture(t, func(s *sessiontest.Server) {
				s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
				s.SetAgents(tc.agent)
			})
			openChat(t, f, "Researcher")
			if !f.tt.HasExactText("No model configured") {
				t.Errorf("No model configured missing; texts %q", f.tt.Texts())
			}
			if err := f.tt.Click("Message"); err != nil {
				t.Fatalf("focus Message: %v", err)
			}
			f.tt.Type("Hello")
			if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
				t.Errorf("Send disabled with no model configured = %v, want true", send.Disabled)
			}
			f.tt.Key(0, ui.KeyEnter)
			f.tt.Frame()
			if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || field.Value != "Hello" {
				t.Errorf("composer after Enter = %q, want Hello kept (no request)", field.Value)
			}
			if got := len(f.stub.ChatRequests()); got != 0 {
				t.Errorf("chat requests = %d, want 0 for an agent without a model", got)
			}
		})
	}
}

// TestShellChatPlaceholderContextFieldRemoved checks that the placeholder
// Add context TokenField is gone: no Add context text and no Context field
// show in the composer, while the Message field, the model chip and Send
// stay.
func TestShellChatPlaceholderContextFieldRemoved(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	openChat(t, f, "Researcher")

	if f.tt.HasText("Add context") {
		t.Errorf("Add context text shown; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Context") {
		t.Errorf("Context label shown; texts %q", f.tt.Texts())
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Context"); ok {
		t.Errorf("Context token field shown: %+v; want it removed", field)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok {
		t.Errorf("Message field missing; the composer layout regressed; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Model"); !ok {
		t.Errorf("Model chip missing; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok {
		t.Errorf("Send button missing; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatSignOutClearsChat checks that signing out clears the open
// chat: after signing in again the Agents section is the placeholder (no
// chat, no agent list) until the agents load again.
func TestShellChatSignOutClearsChat(t *testing.T) {
	f := newSignInFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("reply text")
	})
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	eventually(t, f.tt, "signed in", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents after sign-in", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Researcher" {
		t.Fatalf("headings %q, want [Researcher] with the chat open", hs)
	}
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type("Hello")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, f.tt, "the reply", func() bool { return f.tt.HasText("reply text") })

	// Sign out clears the open chat.
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if err := f.tt.Click("Sign out"); err != nil {
		t.Fatalf("click Sign out: %v", err)
	}
	eventually(t, f.tt, "signed out", func() bool {
		_, ok := f.tt.Find("Sign in")
		return ok && !f.tt.HasText("Signed in to ")
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents after Sign out: %v", err)
	}
	f.tt.Frame()
	if !f.tt.HasExactText("Agents placeholder") {
		t.Errorf("Agents placeholder missing after Sign out; texts %q", f.tt.Texts())
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Agents" {
		t.Errorf("headings %q after Sign out, want [Agents]", hs)
	}
	for _, unwanted := range []string{"Researcher", "Hello", "reply text", "No model configured"} {
		if f.tt.HasText(unwanted) {
			t.Errorf("%q shown after Sign out; texts %q", unwanted, f.tt.Texts())
		}
	}
	if f.sh.chatOpen.Peek() {
		t.Error("chat still open after Sign out")
	}
	if got := len(f.stub.ChatRequests()); got != 1 {
		t.Errorf("chat requests = %d, want 1", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChat401RefreshesAndRetriesThroughShell checks the shell path of a
// 401 on the chat route: the first chat request is refused, the auth service
// refreshes the token once, and the retried request streams the reply.
func TestShellChat401RefreshesAndRetriesThroughShell(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.RequireChatToken(sessiontest.NewAccessToken)
		s.SetChatChunks("after refresh")
	})
	openChat(t, f, "Researcher")
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type("Hello")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, f.tt, "the reply after the token refresh", func() bool {
		return f.tt.HasText("after refresh")
	})
	calls := f.stub.ChatRequests()
	if len(calls) != 2 {
		t.Fatalf("chat requests = %d, want 2 (401 then retry)", len(calls))
	}
	if calls[0].Authorization != "Bearer "+sessiontest.AccessToken ||
		calls[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
			calls[0].Authorization, calls[1].Authorization)
	}
	if forms := f.stub.TokenForms(); len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token endpoint calls = %v, want one refresh_token grant", forms)
	}
	// No token ever shows in the window.
	for _, text := range f.tt.Texts() {
		if strings.Contains(text, sessiontest.AccessToken) || strings.Contains(text, sessiontest.NewAccessToken) {
			t.Errorf("the window shows a token: %q", text)
		}
	}
}

// sendChatMessage focuses the composer, types text and clicks Send.
func sendChatMessage(t *testing.T, f *sessionFixture, text string) {
	t.Helper()
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type(text)
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
}

// visibleInMessagesList reports whether text sits inside the Messages list's
// viewport in the last frame.
func visibleInMessagesList(tt *ui.Tester, text string) (bool, string) {
	list, ok := tt.AccessByRole(ui.RoleList, "Messages")
	if !ok {
		return false, "Messages list missing"
	}
	box, ok := tt.Find(text)
	if !ok {
		return false, fmt.Sprintf("text %q not found", text)
	}
	top, bottom := list.Bounds.Y, list.Bounds.Y+list.Bounds.H
	if box.Y < top-0.5 || box.Y+box.H > bottom+0.5 {
		return false, fmt.Sprintf("text y=%.1f..%.1f outside list y=%.1f..%.1f", box.Y, box.Y+box.H, top, bottom)
	}
	return true, ""
}

// TestShellChatFollowsLongSingleChunkReply checks that a reply longer than
// the message list, arriving in one chunk, ends with its last line in view.
func TestShellChatFollowsLongSingleChunkReply(t *testing.T) {
	paragraphs := make([]string, 25)
	for i := range paragraphs {
		paragraphs[i] = fmt.Sprintf("Onechunk paragraph %02d with some words so the reply is tall.", i+1)
	}
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks(strings.Join(paragraphs, "\n\n"))
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "single big chunk")
	last := paragraphs[len(paragraphs)-1]
	eventually(t, f.tt, "the reply to finish", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText(last)
	})
	for i := 0; i < 4; i++ {
		f.tt.Frame()
	}
	if ok, detail := visibleInMessagesList(f.tt, last); !ok {
		t.Errorf("the last line of the long reply is offscreen after completion: %s", detail)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatFollowsLongStreamedReply checks that a long reply streamed in
// many chunks ends with its last line in view.
func TestShellChatFollowsLongStreamedReply(t *testing.T) {
	const count = 30
	chunks := make([]string, count)
	for i := range chunks {
		chunks[i] = fmt.Sprintf("Clean paragraph %02d with some words.", i+1)
		if i > 0 {
			chunks[i] = "\n\n" + chunks[i]
		}
	}
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks(chunks...)
		s.SetChatDelay(2 * time.Millisecond)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "long stream")
	last := fmt.Sprintf("Clean paragraph %02d with some words.", count)
	eventually(t, f.tt, "the streamed reply to finish", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText(last)
	})
	for i := 0; i < 4; i++ {
		f.tt.Frame()
	}
	if ok, detail := visibleInMessagesList(f.tt, last); !ok {
		t.Errorf("the last line of the long streamed reply is offscreen after completion: %s", detail)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
