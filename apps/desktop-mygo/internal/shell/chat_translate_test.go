package shell

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// translateRequestBody is the JSON body of one POST /api/v1/chat/translate
// request the stub received.
type translateRequestBody struct {
	From     string `json:"from"`
	Model    string `json:"model"`
	Provider string `json:"provider"`
	Text     string `json:"text"`
	To       string `json:"to"`
}

// translateBodies decodes every translate request body the stub received,
// with the raw JSON object for its fields.
func translateBodies(t *testing.T, stub *sessiontest.Server) ([]translateRequestBody, []map[string]any) {
	t.Helper()
	var out []translateRequestBody
	var raw []map[string]any
	for _, call := range stub.TranslateRequests() {
		var body translateRequestBody
		if err := json.Unmarshal(call.Body, &body); err != nil {
			t.Fatalf("decode translate body %s: %v", call.Body, err)
		}
		var fields map[string]any
		if err := json.Unmarshal(call.Body, &fields); err != nil {
			t.Fatalf("decode translate body fields %s: %v", call.Body, err)
		}
		out = append(out, body)
		raw = append(raw, fields)
	}
	return out, raw
}

// TestShellChatTranslateActionOnAssistantMessagesOnly checks that the
// Translate action shows in the action bar of assistant messages with text
// and not on the user message's row.
func TestShellChatTranslateActionOnAssistantMessagesOnly(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks("Assistant reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "User question")
	eventually(t, f.tt, "the reply to finish", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Assistant reply")
	})
	eventually(t, f.tt, "the assistant's Translate action", func() bool {
		return len(buttonsNamed(f.tt, "Translate")) == 1
	})
	translates := buttonsNamed(f.tt, "Translate")
	if translates[0].Disabled {
		t.Errorf("Translate disabled for an assistant message with text: %+v", translates[0])
	}
	copies := buttonsNamed(f.tt, "Copy")
	if len(copies) != 2 {
		t.Fatalf("Copy buttons = %d, want 2 (one per message); texts %q", len(copies), f.tt.Texts())
	}
	slices.SortFunc(copies, byPosition)
	if dy := translates[0].Bounds.Center().Y - copies[1].Bounds.Center().Y; dy < -4 || dy > 4 {
		t.Errorf("Translate at y=%.1f is not in the assistant message's action bar (its Copy at y=%.1f)",
			translates[0].Bounds.Center().Y, copies[1].Bounds.Center().Y)
	}
	if dy := translates[0].Bounds.Center().Y - copies[0].Bounds.Center().Y; dy > -4 && dy < 4 {
		t.Errorf("Translate at y=%.1f sits in the user message's action bar (its Copy at y=%.1f)",
			translates[0].Bounds.Center().Y, copies[0].Bounds.Center().Y)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTranslateRequestShapeAndShowHide checks the Translate
// action's request (the message's answer text, to "en", the open chat's
// model and provider, the Bearer token) and the translation block it shows
// under the message: small text separate from the message body, the action
// becomes Hide translation, clicking it hides the block and the message
// stays as it was; showing it again keeps the translation in memory with no
// new request.
func TestShellChatTranslateRequestShapeAndShowHide(t *testing.T) {
	const bodyText = "Original answer."
	const translation = "Translated answer."
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks(bodyText)
		s.SetTranslatedText(translation)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Question")
	eventually(t, f.tt, "the reply to finish", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText(bodyText)
	})
	if err := f.tt.Click("Translate"); err != nil {
		t.Fatalf("click Translate: %v", err)
	}
	eventually(t, f.tt, "the translation block", func() bool {
		return len(f.stub.TranslateRequests()) == 1 && f.tt.HasText(translation) &&
			len(buttonsNamed(f.tt, "Hide translation")) == 1 && len(buttonsNamed(f.tt, "Translate")) == 0
	})

	calls := f.stub.TranslateRequests()
	if len(calls) != 1 {
		t.Fatalf("translate requests = %d, want 1", len(calls))
	}
	if calls[0].Method != "POST" || calls[0].Path != "/api/v1/chat/translate" {
		t.Errorf("translate request = %s %s, want POST /api/v1/chat/translate", calls[0].Method, calls[0].Path)
	}
	if calls[0].ContentType != "application/json" {
		t.Errorf("translate Content-Type = %q, want application/json", calls[0].ContentType)
	}
	if calls[0].Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("translate Authorization = %q, want Bearer %s", calls[0].Authorization, sessiontest.AccessToken)
	}
	bodies, raw := translateBodies(t, f.stub)
	if len(bodies) != 1 {
		t.Fatalf("translate bodies = %d, want 1", len(bodies))
	}
	if bodies[0].Text != bodyText {
		t.Errorf("translate text = %q, want the message's answer text %q", bodies[0].Text, bodyText)
	}
	if bodies[0].To != "en" {
		t.Errorf("translate to = %q, want en", bodies[0].To)
	}
	if bodies[0].Model != "gpt-4o" || bodies[0].Provider != "openai" {
		t.Errorf("translate model/provider = %q/%q, want gpt-4o/openai", bodies[0].Model, bodies[0].Provider)
	}
	if bodies[0].From != "" {
		t.Errorf("translate from = %q, want omitted", bodies[0].From)
	}
	if _, ok := raw[0]["from"]; ok {
		t.Errorf("translate body has an empty from field: %v", raw[0])
	}
	if len(raw[0]) != 4 {
		t.Errorf("translate body fields = %v, want model, provider, text, to", raw[0])
	}

	if !f.tt.HasText(bodyText) {
		t.Errorf("the message text changed after translating; texts %q", f.tt.Texts())
	}
	msgBox, ok := f.tt.Find(bodyText)
	if !ok {
		t.Fatalf("message text %q not shown; texts %q", bodyText, f.tt.Texts())
	}
	trBox, ok := f.tt.Find(translation)
	if !ok {
		t.Fatalf("translation %q not shown; texts %q", translation, f.tt.Texts())
	}
	if trBox.Y < msgBox.Y+msgBox.H-1 {
		t.Errorf("translation at y=%.1f..%.1f is not under the message at y=%.1f..%.1f",
			trBox.Y, trBox.Y+trBox.H, msgBox.Y, msgBox.Y+msgBox.H)
	}

	if err := f.tt.Click("Hide translation"); err != nil {
		t.Fatalf("click Hide translation: %v", err)
	}
	eventually(t, f.tt, "the translation block to hide", func() bool {
		return !f.tt.HasText(translation) && len(buttonsNamed(f.tt, "Translate")) == 1 &&
			len(buttonsNamed(f.tt, "Hide translation")) == 0
	})
	if !f.tt.HasText(bodyText) {
		t.Errorf("the message disappeared when hiding its translation; texts %q", f.tt.Texts())
	}
	if got := len(f.stub.TranslateRequests()); got != 1 {
		t.Errorf("translate requests after hiding = %d, want 1", got)
	}

	if err := f.tt.Click("Translate"); err != nil {
		t.Fatalf("click Translate after hiding: %v", err)
	}
	eventually(t, f.tt, "the translation block from memory", func() bool {
		return f.tt.HasText(translation) && len(buttonsNamed(f.tt, "Hide translation")) == 1
	})
	if got := len(f.stub.TranslateRequests()); got != 1 {
		t.Errorf("translate requests after showing it again = %d, want 1 (kept in memory)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTranslateBusyDisablesAction checks that the Translate action
// is disabled while its request is in flight, refusing another request, and
// returns enabled with the block shown once the translation arrives.
func TestShellChatTranslateBusyDisablesAction(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks("Reply body")
		s.SetTranslatedText("Translated reply")
		s.HoldTranslate()
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Question")
	eventually(t, f.tt, "the reply to finish", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Reply body")
	})
	if err := f.tt.Click("Translate"); err != nil {
		t.Fatalf("click Translate: %v", err)
	}
	eventually(t, f.tt, "the translate request in flight", func() bool {
		bs := buttonsNamed(f.tt, "Translate")
		return len(f.stub.TranslateRequests()) == 1 && len(bs) == 1 && bs[0].Disabled
	})
	reply := f.sh.chatMessages.Peek()[1]
	f.sh.translateChatMessage(reply)
	f.tt.Frame()
	if got := len(f.stub.TranslateRequests()); got != 1 {
		t.Errorf("translate requests while busy = %d, want 1 (a second click refused)", got)
	}
	if f.sh.chatTranslating == nil || !f.sh.chatTranslating.Peek() {
		t.Errorf("chatTranslating = %v, want true while the request is in flight", f.sh.chatTranslating)
	}

	f.stub.ReleaseTranslate()
	eventually(t, f.tt, "the translation block", func() bool {
		return f.tt.HasText("Translated reply") && len(buttonsNamed(f.tt, "Hide translation")) == 1
	})
	hide := buttonsNamed(f.tt, "Hide translation")
	if hide[0].Disabled {
		t.Errorf("Hide translation disabled after the request finished: %+v", hide[0])
	}
	if got := len(f.stub.TranslateRequests()); got != 1 {
		t.Errorf("translate requests = %d, want 1", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTranslateDisabledWithoutText checks that an assistant
// message with no text — the empty reply row while its stream is held
// before the first delta — shows Translate disabled, and enables it once
// the answer text arrives.
func TestShellChatTranslateDisabledWithoutText(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks("Reply body")
		s.HoldChatBefore()
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Question")
	eventually(t, f.tt, "the empty assistant row with Translate disabled", func() bool {
		ms := f.sh.chatMessages.Peek()
		if len(ms) != 2 || ms[1].role != chat.RoleAssistant || ms[1].text.Peek() != "" {
			return false
		}
		bs := buttonsNamed(f.tt, "Translate")
		return len(bs) == 1 && bs[0].Disabled
	})
	f.stub.ReleaseChat()
	eventually(t, f.tt, "the reply and an enabled Translate action", func() bool {
		bs := buttonsNamed(f.tt, "Translate")
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("Reply body") &&
			len(bs) == 1 && !bs[0].Disabled
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTranslateFailureLineAndRetry checks that a failed
// translation shows a message-level error line with the server's message,
// leaves the message as it was, and that clicking Translate again retries
// and shows the translation.
func TestShellChatTranslateFailureLineAndRetry(t *testing.T) {
	const replyText = "Reply body"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks(replyText)
		s.FailTranslate(500, "the translation provider is down")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Question")
	eventually(t, f.tt, "the reply to finish", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText(replyText)
	})
	if err := f.tt.Click("Translate"); err != nil {
		t.Fatalf("click Translate: %v", err)
	}
	eventually(t, f.tt, "the translation error line", func() bool {
		return len(f.stub.TranslateRequests()) == 1 && f.tt.HasText("the translation provider is down")
	})
	for _, want := range []string{"HTTP 500", "the translation provider is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("translation error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if !f.tt.HasText(replyText) {
		t.Errorf("the message changed after a failed translation; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Hide translation")); got != 0 {
		t.Errorf("Hide translation shown after a failed translation = %d, want 0", got)
	}
	translate := buttonsNamed(f.tt, "Translate")
	if len(translate) != 1 || translate[0].Disabled {
		t.Errorf("Translate after a failure = %+v, want one enabled button", translate)
	}
	ms := f.sh.chatMessages.Peek()
	reply := ms[1]
	errLine := ""
	if reply.translation != nil && reply.translation.err != nil {
		errLine = reply.translation.err.Peek()
	}
	if reply.text.Peek() != replyText || errLine == "" {
		t.Errorf("reply after the failure = %q with error %q, want %q and a non-empty error",
			reply.text.Peek(), errLine, replyText)
	}
	errBox, ok := f.tt.Find(errLine)
	if !ok {
		t.Fatalf("the error line is not shown as one message; texts %q", f.tt.Texts())
	}
	msgBox, ok := f.tt.Find(replyText)
	if !ok {
		t.Fatalf("the message text %q is missing; texts %q", replyText, f.tt.Texts())
	}
	if errBox.Y < msgBox.Y {
		t.Errorf("the translation error line at y=%.1f is not under the message at y=%.1f", errBox.Y, msgBox.Y)
	}

	f.stub.FailTranslate(0, "")
	f.stub.SetTranslatedText("Recovered translation")
	if err := f.tt.Click("Translate"); err != nil {
		t.Fatalf("click Translate to retry: %v", err)
	}
	eventually(t, f.tt, "the retried translation", func() bool {
		return len(f.stub.TranslateRequests()) == 2 && f.tt.HasText("Recovered translation")
	})
	if f.tt.HasText("the translation provider is down") {
		t.Errorf("the error line stayed after the retry succeeded; texts %q", f.tt.Texts())
	}
	if len(buttonsNamed(f.tt, "Hide translation")) != 1 {
		t.Errorf("Hide translation missing after the retried translation; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTranslate401RefreshesAndRetries checks that a 401 answer of
// the translate route refreshes the access token once through the auth
// service and retries the request with the new token.
func TestShellChatTranslate401RefreshesAndRetries(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks("Reply body")
		s.SetTranslatedText("Translated after refresh")
		s.RequireTranslateToken(sessiontest.NewAccessToken)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Question")
	eventually(t, f.tt, "the reply to finish", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Reply body")
	})
	if err := f.tt.Click("Translate"); err != nil {
		t.Fatalf("click Translate: %v", err)
	}
	eventually(t, f.tt, "the translation after the token refresh", func() bool {
		return f.tt.HasText("Translated after refresh")
	})
	calls := f.stub.TranslateRequests()
	if len(calls) != 2 {
		t.Fatalf("translate requests = %d, want 2 (401 then retry)", len(calls))
	}
	if calls[0].Authorization != "Bearer "+sessiontest.AccessToken ||
		calls[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("translate Authorization headers = %q then %q, want the stored then the refreshed token",
			calls[0].Authorization, calls[1].Authorization)
	}
	forms := f.stub.TokenForms()
	if len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token endpoint calls = %v, want one refresh_token grant", forms)
	}
	if !f.tt.HasText("Reply body") {
		t.Errorf("the message changed after the retried translation; texts %q", f.tt.Texts())
	}
}

// TestShellChatTranslateUsesOpenChatModel checks that the translate request
// carries the open chat's current model and provider: the pinned model of
// the selected conversation over the agent's own.
func TestShellChatTranslateUsesOpenChatModel(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{
			Id:       "t-1",
			Title:    strptr("Pinned"),
			Model:    strptr("claude-3-5-sonnet"),
			Provider: strptr("anthropic"),
		})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Hi")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Hello there")},
		)
		s.SetTranslatedText("Greetings")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Pinned") })
	if err := f.tt.Click("Pinned"); err != nil {
		t.Fatalf("click Pinned: %v", err)
	}
	eventually(t, f.tt, "the topic's messages", func() bool {
		return f.tt.HasExactText("Hello there") && len(buttonsNamed(f.tt, "Translate")) == 1
	})
	if err := f.tt.Click("Translate"); err != nil {
		t.Fatalf("click Translate: %v", err)
	}
	eventually(t, f.tt, "the translation block", func() bool {
		return f.tt.HasText("Greetings")
	})
	bodies, _ := translateBodies(t, f.stub)
	if len(bodies) != 1 {
		t.Fatalf("translate bodies = %d, want 1", len(bodies))
	}
	if bodies[0].Model != "claude-3-5-sonnet" || bodies[0].Provider != "anthropic" {
		t.Errorf("translate model/provider = %q/%q, want the conversation's pinned claude-3-5-sonnet/anthropic",
			bodies[0].Model, bodies[0].Provider)
	}
	if bodies[0].Text != "Hello there" || bodies[0].To != "en" {
		t.Errorf("translate text/to = %q/%q, want Hello there/en", bodies[0].Text, bodies[0].To)
	}
}

// TestShellChatTranslateClearsOnTopicSwitchAndChatClose checks that
// translations live in memory for the open chat only: loading another
// topic's messages clears them, and closing the chat clears them too.
func TestShellChatTranslateClearsOnTopicSwitchAndChatClose(t *testing.T) {
	const translation = "Translation of one"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Question one")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Answer one")},
		)
		s.SetMessages("t-2",
			sessiontest.Message{Id: "m-3", Role: "user", Content: strptr("Question two")},
			sessiontest.Message{Id: "m-4", Role: "assistant", Content: strptr("Answer two")},
		)
		s.SetTranslatedText(translation)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the first topic's messages", func() bool {
		return f.tt.HasExactText("Answer one") && len(buttonsNamed(f.tt, "Translate")) == 1
	})
	if err := f.tt.Click("Translate"); err != nil {
		t.Fatalf("click Translate: %v", err)
	}
	eventually(t, f.tt, "the translation block", func() bool { return f.tt.HasText(translation) })

	if err := f.tt.Click("Second chat"); err != nil {
		t.Fatalf("click Second chat: %v", err)
	}
	eventually(t, f.tt, "the second topic's messages", func() bool {
		return f.tt.HasExactText("Answer two")
	})
	if f.tt.HasText(translation) {
		t.Errorf("the previous topic's translation is still shown after loading another topic; texts %q", f.tt.Texts())
	}

	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat again: %v", err)
	}
	eventually(t, f.tt, "the first topic's messages again", func() bool {
		return f.tt.HasExactText("Answer one")
	})
	if f.tt.HasText(translation) {
		t.Errorf("the translation came back after another topic's messages loaded; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Hide translation"); ok {
		t.Errorf("Hide translation still shown after another topic loaded; texts %q", f.tt.Texts())
	}

	if err := f.tt.Click("Translate"); err != nil {
		t.Fatalf("click Translate again: %v", err)
	}
	eventually(t, f.tt, "the translation block again", func() bool { return f.tt.HasText(translation) })
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the Agents list after closing the chat", func() bool {
		return f.sh.chatOpen != nil && !f.sh.chatOpen.Peek() && f.tt.HasExactText("Researcher")
	})
	if f.tt.HasText(translation) {
		t.Errorf("the translation stayed shown after closing the chat; texts %q", f.tt.Texts())
	}

	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("reopen the agent: %v", err)
	}
	eventually(t, f.tt, "the reopened conversations", func() bool {
		return f.tt.HasExactText("First chat")
	})
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat after reopening: %v", err)
	}
	eventually(t, f.tt, "the first topic's messages after reopening", func() bool {
		return f.tt.HasExactText("Answer one")
	})
	if f.tt.HasText(translation) {
		t.Errorf("the translation survived closing the chat; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
