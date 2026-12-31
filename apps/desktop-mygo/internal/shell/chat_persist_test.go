package shell

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// saveCalls returns the recorded save mutation requests — topic.createTopic
// and message.createMessage — in order.
func saveCalls(stub *sessiontest.Server) []sessiontest.TRPCRequest {
	var out []sessiontest.TRPCRequest
	for _, r := range stub.TRPCRequests() {
		if r.Procedure == "topic.createTopic" || r.Procedure == "message.createMessage" {
			out = append(out, r)
		}
	}
	return out
}

// createMessageInputs returns the decoded superjson inputs of the recorded
// message.createMessage requests, in order.
func createMessageInputs(t *testing.T, stub *sessiontest.Server) []map[string]any {
	t.Helper()
	reqs := trpcRequestsFor(stub, "message.createMessage")
	out := make([]map[string]any, 0, len(reqs))
	for _, req := range reqs {
		out = append(out, trpcInput(t, req.Input))
	}
	return out
}

// requireSaveMutation checks one recorded save request: the lambda tRPC
// mutation POST path, the Bearer access token and a superjson body whose
// envelope carries the input as its json payload.
func requireSaveMutation(t *testing.T, req sessiontest.TRPCRequest) {
	t.Helper()
	if req.Method != "POST" {
		t.Errorf("%s method = %q, want POST", req.Procedure, req.Method)
	}
	if want := "/trpc/lambda/" + req.Procedure; req.Path != want {
		t.Errorf("%s path = %q, want %q", req.Procedure, req.Path, want)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("%s Authorization = %q, want Bearer %s", req.Procedure, req.Authorization, sessiontest.AccessToken)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(req.Body, &envelope); err != nil {
		t.Fatalf("%s body is not JSON: %v (body %s)", req.Procedure, err, req.Body)
	}
	if raw, ok := envelope["json"]; !ok || len(raw) == 0 || string(raw) == "null" {
		t.Fatalf("%s body has no superjson json payload: %s", req.Procedure, req.Body)
	}
	for key := range envelope {
		if key != "json" && key != "meta" {
			t.Errorf("%s superjson envelope has unexpected field %q: %s", req.Procedure, key, req.Body)
		}
	}
}

// requireInput checks that input has exactly want's keys with want's values.
// A message.createMessage input (one naming a role) also carries the
// generated client id the message is saved under.
func requireInput(t *testing.T, what string, input map[string]any, want map[string]any) {
	t.Helper()
	for key, value := range want {
		if input[key] != value {
			t.Errorf("%s input %s = %v, want %v (input %v)", what, key, input[key], value, input)
		}
	}
	extra := 0
	if _, isMessage := want["role"]; isMessage {
		extra = 1
		id, _ := input["id"].(string)
		if !strings.HasPrefix(id, "app-") {
			t.Errorf("%s input id = %v, want a generated app- id (input %v)", what, input["id"], input)
		}
	}
	if len(input) != len(want)+extra {
		t.Errorf("%s input = %v, want only %v and its generated id", what, input, want)
	}
}

// TestShellChatFirstSendSavesConversation checks the first send of a new
// chat: it creates the conversation on the server with topic.createTopic
// {title from the first 50 runes of the text, agentId, model, provider},
// saves the user message with message.createMessage {role: user} into the
// new topic id, saves the assistant reply {role: assistant} once it
// completes, and reloads the Conversations list (topic.getTopics) so the new
// conversation shows under its title. The chat stays writable in memory, and
// selecting the conversation shows the history the server saved with the
// composer ready to continue it.
func TestShellChatFirstSendSavesConversation(t *testing.T) {
	const first = "The quick brown fox jumps over the lazy dog and keeps on running far"
	wantTitle := string([]rune(first)[:history.TitleRunes])
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Saved reply.")
	})
	openChat(t, f, "Researcher")
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Fatalf("topic.getTopics requests after opening the chat = %d, want 1", got)
	}
	sendChatMessage(t, f, first)

	eventually(t, f.tt, "the reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Saved reply.") && len(saveCalls(f.stub)) == 3
	})

	calls := saveCalls(f.stub)
	if calls[0].Procedure != "topic.createTopic" ||
		calls[1].Procedure != "message.createMessage" || calls[2].Procedure != "message.createMessage" {
		t.Fatalf("save call sequence = %q, %q, %q, want topic.createTopic, message.createMessage, message.createMessage",
			calls[0].Procedure, calls[1].Procedure, calls[2].Procedure)
	}
	for _, req := range calls {
		requireSaveMutation(t, req)
	}
	requireInput(t, "topic.createTopic", trpcInput(t, calls[0].Input), map[string]any{
		"title":    wantTitle,
		"agentId":  "agt-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "message.createMessage (user)", trpcInput(t, calls[1].Input), map[string]any{
		"role":     "user",
		"content":  first,
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "message.createMessage (assistant)", trpcInput(t, calls[2].Input), map[string]any{
		"role":     "assistant",
		"content":  "Saved reply.",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Fatalf("topic.getTopics requests after the first send = %d, want 2 (the open load and the reload)", got)
	}

	// The Conversations list reloaded and shows the new conversation under
	// the title from the first message, with its row actions.
	eventually(t, f.tt, "the new conversation in the list", func() bool {
		return f.tt.HasExactText(wantTitle) && len(buttonsNamed(f.tt, "Rename")) == 1
	})
	// The chat stays an in-memory, writable chat: the composer shows and no
	// read-only note does.
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok {
		t.Errorf("composer missing after the first send; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("start a new chat to write") {
		t.Errorf("a read-only note shown after the first send; texts %q", f.tt.Texts())
	}
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 || ms[0].role != "user" || ms[1].role != "assistant" || ms[1].text.Peek() != "Saved reply." {
		t.Errorf("messages after the first send = %+v, want the user's and the saved reply", messageSnapshots(ms))
	}
	if f.sh.chatSaveErr.Peek() != "" {
		t.Errorf("save error after a successful save = %q, want none", f.sh.chatSaveErr.Peek())
	}

	// Selecting the conversation shows the history the server saved — the
	// user's message and the assistant's reply — with the composer ready to
	// continue it.
	if err := f.tt.Click(wantTitle); err != nil {
		t.Fatalf("click the new conversation: %v", err)
	}
	eventually(t, f.tt, "the saved conversation's history", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled &&
			f.tt.HasText("Saved reply.") && len(f.sh.chatMessages.Peek()) == 2
	})
	if f.tt.HasText("start a new chat to write") {
		t.Errorf("a read-only note shown in the saved conversation; texts %q", f.tt.Texts())
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != wantTitle {
		t.Errorf("headings after selecting the new conversation = %q, want [%s]", hs, wantTitle)
	}
	if !f.tt.HasExactText(first) {
		t.Errorf("the saved user message is missing from the loaded history; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatLaterSendReusesTopic checks that a second send in the same
// chat reuses the conversation's topic id: no second topic.createTopic, the
// user and assistant messages go to the same topic, and the Conversations
// list is not reloaded again.
func TestShellChatLaterSendReusesTopic(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First message")
	eventually(t, f.tt, "the first reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() && len(saveCalls(f.stub)) == 3
	})

	f.stub.SetChatChunks("Second reply")
	sendChatMessage(t, f, "Second message")
	eventually(t, f.tt, "the second reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 4 && !f.sh.chatStreaming.Peek() && len(saveCalls(f.stub)) == 5
	})

	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 1 {
		t.Errorf("topic.createTopic requests = %d, want 1 (later sends reuse the topic)", got)
	}
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 4 {
		t.Fatalf("message.createMessage requests = %d, want 4", len(inputs))
	}
	requireInput(t, "second user message", inputs[2], map[string]any{
		"role":     "user",
		"content":  "Second message",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "second assistant message", inputs[3], map[string]any{
		"role":     "assistant",
		"content":  "Second reply",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requests = %d, want 2 (the open load and the one reload after the first topic)", got)
	}
}

// TestShellChatStopSavesPartialReply checks that Stop after partial content
// saves the partial answer as the assistant message: the reply's content
// text as received before the stop.
func TestShellChatStopSavesPartialReply(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(
			sessiontest.ChatDelta{Content: "Partial "},
			sessiontest.ChatDelta{Content: "answer."},
		)
		s.HoldChat()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Explain")

	eventually(t, f.tt, "the first streamed chunk", func() bool {
		return f.sh.chatStreaming.Peek() && f.tt.HasText("Partial")
	})
	if err := f.tt.Click("Stop"); err != nil {
		t.Fatalf("click Stop: %v", err)
	}
	eventually(t, f.tt, "the stopped reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && f.stub.ChatAborts() == 1 &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})

	inputs := createMessageInputs(t, f.stub)
	requireInput(t, "stopped assistant message", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "Partial ",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if f.tt.HasText("answer.") {
		t.Errorf("the chunk after Stop is shown; texts %q", f.tt.Texts())
	}
	if f.sh.chatSaveErr.Peek() != "" {
		t.Errorf("save error after saving the partial reply = %q, want none", f.sh.chatSaveErr.Peek())
	}
}

// TestShellChatEmptyReplyIsNotSaved checks that an assistant reply with no
// content text (only reasoning) saves no assistant message: the user message
// is saved, the reply is not.
func TestShellChatEmptyReplyIsNotSaved(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Reasoning: "Only thinking, no answer."})
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the reasoning-only reply", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			len(saveCalls(f.stub)) == 2
	})
	// Give a (wrong) empty assistant save time to reach the server.
	for i := 0; i < 20; i++ {
		f.tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	if got := len(trpcRequestsFor(f.stub, "message.createMessage")); got != 1 {
		t.Fatalf("message.createMessage requests = %d, want 1 (the user's only; an empty reply saves nothing)", got)
	}
	inputs := createMessageInputs(t, f.stub)
	requireInput(t, "user message", inputs[0], map[string]any{
		"role":     "user",
		"content":  "Hello",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if f.sh.chatSaveErr.Peek() != "" {
		t.Errorf("save error after an empty reply = %q, want none", f.sh.chatSaveErr.Peek())
	}
}

// TestShellChatSave401RefreshesAndRetries checks that a 401 on a save call
// — the topic creation or a message save — refreshes the access token once
// through the auth service and retries the same call with the refreshed
// token.
func TestShellChatSave401RefreshesAndRetries(t *testing.T) {
	t.Run("topic.createTopic", func(t *testing.T) {
		f := newSessionFixture(t, func(s *sessiontest.Server) {
			s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
			s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
			s.SetChatChunks("Hi")
			s.RequireCreateTopicToken(sessiontest.NewAccessToken)
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "Hello")
		eventually(t, f.tt, "the saves after the 401 refresh", func() bool {
			return !f.sh.chatStreaming.Peek() && len(saveCalls(f.stub)) == 4 &&
				len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
		})

		calls := saveCalls(f.stub)
		if calls[0].Procedure != "topic.createTopic" || calls[1].Procedure != "topic.createTopic" {
			t.Fatalf("save call sequence = %q, %q, ...; want the createTopic retried", calls[0].Procedure, calls[1].Procedure)
		}
		wantAuth := []string{
			"Bearer " + sessiontest.AccessToken,
			"Bearer " + sessiontest.NewAccessToken,
			"Bearer " + sessiontest.NewAccessToken,
			"Bearer " + sessiontest.NewAccessToken,
		}
		for i, req := range calls {
			if req.Authorization != wantAuth[i] {
				t.Errorf("%s request %d Authorization = %q, want %q", req.Procedure, i, req.Authorization, wantAuth[i])
			}
		}
		first := trpcInput(t, calls[0].Input)
		retry := trpcInput(t, calls[1].Input)
		for key, value := range first {
			if retry[key] != value {
				t.Errorf("retried createTopic input %s = %v, want %v (same input)", key, retry[key], value)
			}
		}
		if first["title"] != "Hello" || first["agentId"] != "agt-1" || first["model"] != "gpt-4o" || first["provider"] != "openai" {
			t.Errorf("createTopic input = %v, want {title: Hello, agentId: agt-1, model: gpt-4o, provider: openai}", first)
		}
		if forms := f.stub.TokenForms(); len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
			t.Errorf("token forms = %v, want one refresh_token grant", forms)
		}
		if f.sh.chatSaveErr.Peek() != "" {
			t.Errorf("save error after the retried save = %q, want none", f.sh.chatSaveErr.Peek())
		}
	})

	t.Run("message.createMessage", func(t *testing.T) {
		f := newSessionFixture(t, func(s *sessiontest.Server) {
			s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
			s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
			s.SetChatChunks("Hi")
			s.RequireCreateMessageToken(sessiontest.NewAccessToken)
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "Hello")
		eventually(t, f.tt, "the saves after the 401 refresh", func() bool {
			return !f.sh.chatStreaming.Peek() && len(saveCalls(f.stub)) == 4 &&
				len(trpcRequestsFor(f.stub, "message.createMessage")) == 3
		})

		calls := saveCalls(f.stub)
		wantAuth := []string{
			"Bearer " + sessiontest.AccessToken,
			"Bearer " + sessiontest.AccessToken,
			"Bearer " + sessiontest.NewAccessToken,
			"Bearer " + sessiontest.NewAccessToken,
		}
		for i, req := range calls {
			if req.Authorization != wantAuth[i] {
				t.Errorf("%s request %d Authorization = %q, want %q", req.Procedure, i, req.Authorization, wantAuth[i])
			}
		}
		first := trpcInput(t, calls[1].Input)
		retry := trpcInput(t, calls[2].Input)
		if first["role"] != "user" || first["content"] != "Hello" || first["topicId"] != "t-new-1" {
			t.Errorf("createMessage input = %v, want the user message in t-new-1", first)
		}
		for key, value := range first {
			if retry[key] != value {
				t.Errorf("retried createMessage input %s = %v, want %v (same input)", key, retry[key], value)
			}
		}
		if forms := f.stub.TokenForms(); len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
			t.Errorf("token forms = %v, want one refresh_token grant", forms)
		}
		if f.sh.chatSaveErr.Peek() != "" {
			t.Errorf("save error after the retried save = %q, want none", f.sh.chatSaveErr.Peek())
		}
	})
}

// TestShellChatFailedMessageSaveShowsErrorAndKeepsChat checks a failed
// message save: the chat shows an error line, the user's message and the
// reply stay in the list and on screen, the stream was not stopped, and the
// chat stays usable — the next send clears the error line and saves into the
// same conversation.
func TestShellChatFailedMessageSaveShowsErrorAndKeepsChat(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("The reply")
		s.FailCreateMessage(500, "the message store is down")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")

	eventually(t, f.tt, "the save error line", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			f.tt.HasText("Could not save the conversation")
	})
	for _, want := range []string{"Could not save the conversation", "HTTP 500", "the message store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	// The reply stays on screen and in the list; nothing was removed.
	eventually(t, f.tt, "the reply on screen", func() bool { return f.tt.HasText("The reply") })
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 || ms[0].role != "user" || ms[0].text.Peek() != "Hello" ||
		ms[1].role != "assistant" || ms[1].text.Peek() != "The reply" {
		t.Errorf("messages after the failed save = %+v, want the user's and the reply", messageSnapshots(ms))
	}
	// The reply completed: Stop is gone and the composer is back.
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Stop"); ok {
		t.Errorf("Stop still shown after the failed save; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown for a save failure; texts %q", f.tt.Texts())
	}
	// Both message saves were attempted (the chat request streamed despite
	// the failure): the user message and the reply.
	if got := len(trpcRequestsFor(f.stub, "message.createMessage")); got != 2 {
		t.Errorf("message.createMessage requests = %d, want 2 (user and assistant attempted)", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 1 {
		t.Errorf("topic.createTopic requests = %d, want 1", got)
	}

	// The chat stays usable: the next send clears the error line and saves
	// its messages into the same conversation.
	f.stub.FailCreateMessage(0, "")
	f.stub.SetChatChunks("Second reply")
	sendChatMessage(t, f, "Second question")
	eventually(t, f.tt, "the second reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 4
	})
	if f.tt.HasText("Could not save the conversation") {
		t.Errorf("the old save error line is still shown after the next save; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 1 {
		t.Errorf("topic.createTopic requests = %d, want 1 (the second send reuses the topic)", got)
	}
	inputs := createMessageInputs(t, f.stub)
	if inputs[2]["content"] != "Second question" || inputs[2]["topicId"] != "t-new-1" ||
		inputs[3]["content"] != "Second reply" || inputs[3]["topicId"] != "t-new-1" {
		t.Errorf("second send inputs = %v, %v; want the messages in t-new-1", inputs[2], inputs[3])
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatFailedTopicCreationSavesNothingAndNextSendRetries checks
// that a failed topic creation saves nothing of that send — no user or
// assistant message — while the reply still streams and shows, an error
// line says the conversation could not be saved, and the next send tries
// the topic creation again and saves its messages into the new topic.
func TestShellChatFailedTopicCreationSavesNothingAndNextSendRetries(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Still answers")
		s.FailCreateTopic(500, "the topic store is down")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")

	eventually(t, f.tt, "the reply and the save error line", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			f.tt.HasText("Still answers") && f.tt.HasText("Could not save the conversation")
	})
	if !f.tt.HasText("the topic store is down") {
		t.Errorf("the server's reason is missing from the error line; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 1 {
		t.Errorf("topic.createTopic requests = %d, want 1", got)
	}
	if got := len(trpcRequestsFor(f.stub, "message.createMessage")); got != 0 {
		t.Errorf("message.createMessage requests = %d, want 0 (a failed topic creation saves nothing)", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests = %d, want 1 (no reload without a topic)", got)
	}
	if ms := f.sh.chatMessages.Peek(); len(ms) != 2 || ms[1].text.Peek() != "Still answers" {
		t.Errorf("messages after the failed topic creation = %+v, want the user's and the reply", messageSnapshots(ms))
	}

	// The server recovers: the next send tries the topic creation again and
	// saves its own messages under the new title.
	f.stub.FailCreateTopic(0, "")
	f.stub.SetChatChunks("Second answer")
	sendChatMessage(t, f, "Second question")
	eventually(t, f.tt, "the second send saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			len(trpcRequestsFor(f.stub, "topic.createTopic")) == 2 &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	topics := trpcRequestsFor(f.stub, "topic.createTopic")
	requireInput(t, "retried topic.createTopic", trpcInput(t, topics[1].Input), map[string]any{
		"title":    "Second question",
		"agentId":  "agt-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	inputs := createMessageInputs(t, f.stub)
	requireInput(t, "saved user message", inputs[0], map[string]any{
		"role":     "user",
		"content":  "Second question",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "saved assistant message", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "Second answer",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if f.tt.HasText("Could not save the conversation") {
		t.Errorf("the old save error line is still shown after the retry succeeded; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "the new conversation in the list", func() bool {
		return f.tt.HasExactText("Second question") && len(buttonsNamed(f.tt, "Rename")) == 1
	})
}

// TestShellChatSaveUsesPickedModel checks that the conversation and its
// messages are saved with the model and provider the chat request ran on:
// the model picker's override when one is picked, the agent's own otherwise.
func TestShellChatSaveUsesPickedModel(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Reply")
	})
	openChat(t, f, "Researcher")
	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the reply saved with the picked model", func() bool {
		return !f.sh.chatStreaming.Peek() && len(saveCalls(f.stub)) == 3
	})
	calls := saveCalls(f.stub)
	requireInput(t, "topic.createTopic", trpcInput(t, calls[0].Input), map[string]any{
		"title":    "Hello",
		"agentId":  "agt-1",
		"model":    "deepseek-v4-pro",
		"provider": "deepseek",
	})
	inputs := createMessageInputs(t, f.stub)
	requireInput(t, "user message", inputs[0], map[string]any{
		"role":     "user",
		"content":  "Hello",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "deepseek-v4-pro",
		"provider": "deepseek",
	})
	requireInput(t, "assistant message", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "Reply",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "deepseek-v4-pro",
		"provider": "deepseek",
	})
}

// TestShellChatRegenerateSavesNewReply checks that Regenerate saves its new
// assistant reply into the same topic (no second topic.createTopic, no
// duplicate user message): the old server messages stay as they were.
func TestShellChatRegenerateSavesNewReply(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(saveCalls(f.stub)) == 3
	})

	f.stub.SetChatChunks("Regenerated reply")
	if err := f.tt.Click("Regenerate"); err != nil {
		t.Fatalf("click Regenerate: %v", err)
	}
	eventually(t, f.tt, "the regenerated reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			f.sh.chatMessages.Peek()[1].text.Peek() == "Regenerated reply" &&
			len(saveCalls(f.stub)) == 4
	})
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 3 {
		t.Fatalf("message.createMessage requests = %d, want 3 (the user message and two replies)", len(inputs))
	}
	requireInput(t, "regenerated assistant message", inputs[2], map[string]any{
		"role":     "assistant",
		"content":  "Regenerated reply",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 1 {
		t.Errorf("topic.createTopic requests = %d, want 1", got)
	}
}

// TestShellChatEditSavesNewUserAndReply checks that Edit followed by Send
// saves the edited user message and its reply into the same topic: the old
// server messages stay.
func TestShellChatEditSavesNewUserAndReply(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "First question")
	eventually(t, f.tt, "the first reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(saveCalls(f.stub)) == 3
	})

	clickButtonNamed(t, f.tt, "Edit", 0)
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Type("Edited question")
	f.stub.SetChatChunks("Edited reply")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send after Edit: %v", err)
	}
	eventually(t, f.tt, "the edited message and reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			len(saveCalls(f.stub)) == 5
	})
	inputs := createMessageInputs(t, f.stub)
	requireInput(t, "edited user message", inputs[2], map[string]any{
		"role":     "user",
		"content":  "Edited question",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "edited reply", inputs[3], map[string]any{
		"role":     "assistant",
		"content":  "Edited reply",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 1 {
		t.Errorf("topic.createTopic requests = %d, want 1", got)
	}
}

// TestShellChatRetrySavesNewReplyOnly checks that Retry after a failed
// stream saves the new assistant reply into the same topic without saving
// the user message a second time: that send's user message was already
// saved, and the failed stream saved no reply.
func TestShellChatRetrySavesNewReplyOnly(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the error line and the saves before the failure", func() bool {
		return !f.sh.chatStreaming.Peek() && len(saveCalls(f.stub)) == 2 &&
			f.tt.HasText("Could not send the message")
	})
	if got := len(trpcRequestsFor(f.stub, "message.createMessage")); got != 1 {
		t.Fatalf("message.createMessage requests after the failed stream = %d, want 1 (the user's only)", got)
	}

	f.stub.FailChat(0, "")
	f.stub.SetChatChunks("Recovered reply")
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the retried reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			f.tt.HasText("Recovered reply") && len(saveCalls(f.stub)) == 3
	})
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 2 {
		t.Fatalf("message.createMessage requests = %d, want 2 (the user's once and the retried reply)", len(inputs))
	}
	requireInput(t, "retried assistant message", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "Recovered reply",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 1 {
		t.Errorf("topic.createTopic requests = %d, want 1", got)
	}
}

// TestShellChatSaveSignOutClears checks that signing out clears the open
// chat's save state: the save error line goes, and after signing in again a
// new chat creates its own conversation instead of reusing the old topic.
func TestShellChatSaveSignOutClears(t *testing.T) {
	f := newSignInFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Reply")
		s.FailCreateMessage(500, "the message store is down")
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
	eventually(t, f.tt, "the agents", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	f.tt.Frame()
	sendChatMessage(t, f, "First chat")
	eventually(t, f.tt, "the save error line", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("Could not save the conversation") &&
			len(trpcRequestsFor(f.stub, "topic.createTopic")) == 1
	})
	if got := len(trpcRequestsFor(f.stub, "message.createMessage")); got == 0 {
		t.Fatalf("message.createMessage requests = 0, want the failed saves recorded")
	}

	// Sign out clears the chat, its error line and its conversation.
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
	if f.sh.chatSaveTopicId != "" {
		t.Errorf("chatSaveTopicId after Sign out = %q, want empty", f.sh.chatSaveTopicId)
	}
	if f.tt.HasText("Could not save the conversation") {
		t.Errorf("the save error line is still shown after Sign out; texts %q", f.tt.Texts())
	}

	// Sign in again: a new chat creates its own conversation.
	f.stub.FailCreateMessage(0, "")
	f.stub.SetChatChunks("Second reply")
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings again: %v", err)
	}
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in again: %v", err)
	}
	eventually(t, f.tt, "signed in again", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents again: %v", err)
	}
	eventually(t, f.tt, "the agents again", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher again: %v", err)
	}
	eventually(t, f.tt, "the conversations again", func() bool { return f.tt.HasExactText("First chat") })
	sendChatMessage(t, f, "Another chat")
	eventually(t, f.tt, "the new conversation saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(trpcRequestsFor(f.stub, "topic.createTopic")) == 2 &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 4
	})
	topics := trpcRequestsFor(f.stub, "topic.createTopic")
	if title := trpcInput(t, topics[1].Input)["title"]; title != "Another chat" {
		t.Errorf("second sign-in's topic title = %v, want Another chat (a new conversation)", title)
	}
	inputs := createMessageInputs(t, f.stub)
	last := inputs[len(inputs)-1]
	if last["topicId"] == "t-new-1" {
		t.Errorf("the new chat's messages went to the old topic %v; want a new conversation", last["topicId"])
	}
	if last["topicId"] != "t-new-2" || last["role"] != "assistant" || last["content"] != "Second reply" {
		t.Errorf("the new chat's reply = %v, want the assistant reply in t-new-2", last)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
