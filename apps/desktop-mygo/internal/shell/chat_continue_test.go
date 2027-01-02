package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// savedTopicFixture returns a session fixture whose agent has the saved
// conversation t-1 with a user and an assistant message.
func savedTopicFixture(t *testing.T, configure func(*sessiontest.Server)) *sessionFixture {
	t.Helper()
	return newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Old answer")},
		)
		if configure != nil {
			configure(s)
		}
	})
}

// openSavedTopic opens the fixture's chat and selects its saved topic,
// waiting for the messages and the enabled composer.
func openSavedTopic(t *testing.T, f *sessionFixture) {
	t.Helper()
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat")
	})
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the saved conversation's messages and enabled composer", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled && f.tt.HasExactText("Old question") && f.tt.HasText("Old answer")
	})
}

// TestShellChatTopicComposerDisabledWhileLoading checks that selecting a
// saved conversation shows the normal composer (Message, the model chip and
// Send) disabled while its messages load, with no placeholder Add context
// field and no read-only note, and with New chat available; once the
// messages arrive the composer is enabled.
func TestShellChatTopicComposerDisabledWhileLoading(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.HoldMessages()
	})
	t.Cleanup(f.stub.ReleaseMessages)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat")
	})

	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the loading state with a disabled composer", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		send, sendOk := f.tt.AccessByRole(ui.RoleButton, "Send")
		return ok && msg.Disabled && sendOk && send.Disabled && f.tt.HasExactText("Loading messages…")
	})
	if f.tt.HasText("start a new chat to write") {
		t.Errorf("a read-only note shown while the topic loads; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Add context") {
		t.Errorf("Add context text shown while loading; texts %q", f.tt.Texts())
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Context"); ok {
		t.Errorf("Context token field shown while loading: %+v; want it removed", field)
	}
	if btn, ok := f.tt.AccessByRole(ui.RoleButton, "Model"); !ok || !btn.Disabled {
		t.Errorf("Model chip while loading = %+v (present %v), want present and disabled", btn, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New chat"); !ok {
		t.Errorf("New chat button missing while loading; texts %q", f.tt.Texts())
	}

	// A disabled composer takes no input: clicking the Message field and
	// typing leaves the draft empty.
	if err := f.tt.Click("Message"); err == nil {
		f.tt.Type("typed while loading")
	}
	f.tt.Frame()
	if got := f.sh.chatInput.Peek(); got != "" {
		t.Errorf("draft after typing into the disabled composer = %q, want empty", got)
	}

	// The send handler refuses while the topic is loading.
	f.sh.chatInput.Set("unsent")
	f.sh.chatSend()
	f.tt.Frame()
	if got := len(f.stub.ChatRequests()); got != 0 {
		t.Errorf("chat requests while the topic loads = %d, want 0", got)
	}
	if got := len(f.sh.chatMessages.Peek()); got != 0 {
		t.Errorf("messages while the topic loads = %d, want 0", got)
	}
	f.sh.chatInput.Set("")

	f.stub.ReleaseMessages()
	eventually(t, f.tt, "the messages and the enabled composer", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled && f.tt.HasExactText("Old question") && f.tt.HasText("Old answer")
	})
	if f.tt.HasText("Loading messages…") {
		t.Errorf("Loading messages… still shown after the load; texts %q", f.tt.Texts())
	}
	if btn, ok := f.tt.AccessByRole(ui.RoleButton, "Model"); !ok || btn.Disabled {
		t.Errorf("Model chip after the load = %+v (present %v), want present and enabled", btn, ok)
	}
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Send after the load = %+v (present %v), want present and disabled (empty text)", send, ok)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicLoadFailureKeepsComposerDisabled checks that after a
// failed message.getMessages the existing error line and Retry stay, the
// composer stays disabled (and refuses to send), and Retry loads the
// messages and enables the composer.
func TestShellChatTopicLoadFailureKeepsComposerDisabled(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.FailMessages(500, "the message store is down")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat")
	})
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the error line with Retry and a disabled composer", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		_, retry := f.tt.AccessByRole(ui.RoleButton, "Retry")
		return ok && msg.Disabled && retry && f.tt.HasText("Could not load messages")
	})
	for _, want := range []string{"Could not load messages", "HTTP 500", "the message store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Send after a failed load = %+v (present %v), want present and disabled", send, ok)
	}
	if btn, ok := f.tt.AccessByRole(ui.RoleButton, "Model"); !ok || !btn.Disabled {
		t.Errorf("Model chip after a failed load = %+v (present %v), want present and disabled", btn, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New chat"); !ok {
		t.Errorf("New chat button missing after a failed load; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("start a new chat to write") {
		t.Errorf("a read-only note shown after a failed load; texts %q", f.tt.Texts())
	}

	// The handler refuses to send while the load failed.
	f.sh.chatInput.Set("unsent")
	f.sh.chatSend()
	f.tt.Frame()
	if got := len(f.stub.ChatRequests()); got != 0 {
		t.Errorf("chat requests after a failed load = %d, want 0", got)
	}
	f.sh.chatInput.Set("")

	// Retry loads the messages and enables the composer.
	f.stub.FailMessages(0, "")
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the messages and the enabled composer after Retry", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled && f.tt.HasExactText("Old question") && f.tt.HasText("Old answer")
	})
	if f.tt.HasText("Could not load messages") {
		t.Errorf("the load error line is still shown after Retry; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "message.getMessages")); got != 2 {
		t.Errorf("message.getMessages requests = %d, want 2 (the failed load and Retry)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatSendInTopicCarriesHistoryAndContinuesConversation checks
// sending in a selected saved conversation: the request body carries the
// agent's SystemRole first, then the loaded messages in order, then the
// session messages, then the new user text; the reply streams into the list
// under the loaded history; both the user message and the reply are saved
// with message.createMessage into the same topicId (no topic.createTopic);
// further sends keep the session messages in context; and the Conversations
// list is not reloaded.
func TestShellChatSendInTopicCarriesHistoryAndContinuesConversation(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("New reply")
	})
	openSavedTopic(t, f)
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Fatalf("topic.getTopics requests before sending = %d, want 1", got)
	}

	sendChatMessage(t, f, "Follow-up")
	eventually(t, f.tt, "the reply streamed into the topic and saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("New reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	// The reply streams into the same message list under the loaded history.
	if !f.tt.HasExactText("Follow-up") || !f.tt.HasExactText("Old question") || !f.tt.HasText("Old answer") {
		t.Errorf("conversation texts missing after the send; texts %q", f.tt.Texts())
	}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); len(got) != 4 {
		t.Errorf("messages = %+v, want loaded history, the user message and the reply", got)
	}

	calls := f.stub.ChatRequests()
	if len(calls) != 1 {
		t.Fatalf("chat requests = %d, want 1", len(calls))
	}
	if calls[0].Path != "/webapi/chat/openai" {
		t.Errorf("chat path = %q, want /webapi/chat/openai", calls[0].Path)
	}
	if calls[0].Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("chat Authorization = %q, want Bearer %s", calls[0].Authorization, sessiontest.AccessToken)
	}
	firstBody := sentBodies(t, f.stub)[0]
	if firstBody.Model != "gpt-4o" || firstBody.Provider != "openai" {
		t.Errorf("model/provider = %q/%q, want gpt-4o/openai", firstBody.Model, firstBody.Provider)
	}
	wantMessages := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Old question"},
		{Role: chat.RoleAssistant, Content: "Old answer"},
		{Role: chat.RoleUser, Content: "Follow-up"},
	}
	if !slices.Equal(firstBody.Messages, wantMessages) {
		t.Errorf("request messages = %+v, want %+v", firstBody.Messages, wantMessages)
	}

	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 0 {
		t.Errorf("topic.createTopic requests = %d, want 0 (sends in a saved topic create nothing)", got)
	}
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 2 {
		t.Fatalf("message.createMessage requests = %d, want 2 (the user message and the reply)", len(inputs))
	}
	requireInput(t, "saved user message", inputs[0], map[string]any{
		"role":     "user",
		"content":  "Follow-up",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "saved assistant reply", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "New reply",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests after the send = %d, want 1 (no reload for sends in an existing topic)", got)
	}

	// The messages sent in this session get the same local actions as a new
	// chat (Edit, Delete, Regenerate); the loaded history keeps Copy only.
	if got := len(messageButtonsNamed(f.tt, "Edit")); got != 1 {
		t.Errorf("Edit buttons after the send = %d, want 1 (the session user message only)", got)
	}
	if got := len(messageButtonsNamed(f.tt, "Delete")); got != 2 {
		t.Errorf("Delete buttons after the send = %d, want 2 (the session messages only)", got)
	}
	if got := len(buttonsNamed(f.tt, "Copy")); got != 4 {
		t.Errorf("Copy buttons after the send = %d, want 4 (one per message)", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); !ok {
		t.Errorf("Regenerate missing for the session reply; texts %q", f.tt.Texts())
	}

	// A further send keeps the session messages in the request context and
	// saves into the same topic, still without creating a topic or
	// reloading the list.
	f.stub.SetChatChunks("Second reply")
	sendChatMessage(t, f, "Another question")
	eventually(t, f.tt, "the second reply streamed and saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 6 &&
			f.tt.HasText("Second reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 4
	})
	bodies := sentBodies(t, f.stub)
	if len(bodies) != 2 {
		t.Fatalf("chat requests = %d, want 2", len(bodies))
	}
	wantSecond := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Old question"},
		{Role: chat.RoleAssistant, Content: "Old answer"},
		{Role: chat.RoleUser, Content: "Follow-up"},
		{Role: chat.RoleAssistant, Content: "New reply"},
		{Role: chat.RoleUser, Content: "Another question"},
	}
	if !slices.Equal(bodies[1].Messages, wantSecond) {
		t.Errorf("second request messages = %+v, want %+v", bodies[1].Messages, wantSecond)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 0 {
		t.Errorf("topic.createTopic requests after the second send = %d, want 0", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests after the second send = %d, want 1", got)
	}
	inputs = createMessageInputs(t, f.stub)
	requireInput(t, "second saved user message", inputs[2], map[string]any{
		"role":     "user",
		"content":  "Another question",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "second saved assistant reply", inputs[3], map[string]any{
		"role":     "assistant",
		"content":  "Second reply",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicSendUsesModelOverride checks that a send in a selected
// saved conversation uses the model picked in its Model control (the pick is
// pinned on the conversation with topic.updateTopicModel, and the request's
// path, model and provider and the saved messages carry it), and that an
// agent without a SystemRole sends no system message.
func TestShellChatTopicSendUsesModelOverride(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Old answer")},
		)
		s.SetChatChunks("Picked reply")
	})
	openSavedTopic(t, f)
	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	eventually(t, f.tt, "the picked model pinned on the saved conversation", func() bool {
		return modelButtonLabel(t, f.tt) == "DeepSeek V4 Pro High"
	})

	sendChatMessage(t, f, "Hi there")
	eventually(t, f.tt, "the reply saved with the picked model", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("Picked reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	calls := f.stub.ChatRequests()
	if len(calls) != 1 || calls[0].Path != "/webapi/chat/deepseek" {
		t.Fatalf("chat requests = %+v, want one POST /webapi/chat/deepseek", calls)
	}
	body := sentBodies(t, f.stub)[0]
	if body.Model != "deepseek-v4-pro" || body.Provider != "deepseek" {
		t.Errorf("model/provider = %q/%q, want deepseek-v4-pro/deepseek", body.Model, body.Provider)
	}
	wantMessages := []chat.Message{
		{Role: chat.RoleUser, Content: "Old question"},
		{Role: chat.RoleAssistant, Content: "Old answer"},
		{Role: chat.RoleUser, Content: "Hi there"},
	}
	if !slices.Equal(body.Messages, wantMessages) {
		t.Errorf("request messages = %+v, want %+v (no system message for an empty SystemRole)", body.Messages, wantMessages)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 0 {
		t.Errorf("topic.createTopic requests = %d, want 0", got)
	}
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 2 {
		t.Fatalf("message.createMessage requests = %d, want 2", len(inputs))
	}
	for i, wantRole := range []string{"user", "assistant"} {
		requireInput(t, "saved message "+wantRole, inputs[i], map[string]any{
			"role":     wantRole,
			"content":  []string{"Hi there", "Picked reply"}[i],
			"agentId":  "agt-1",
			"topicId":  "t-1",
			"model":    "deepseek-v4-pro",
			"provider": "deepseek",
		})
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicStopSavesPartialReply checks that Stop in a selected
// conversation keeps the partial reply in the list and saves its content so
// far with message.createMessage {role: assistant} into the same topicId.
func TestShellChatTopicStopSavesPartialReply(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.SetLobeChatDeltas(
			sessiontest.ChatDelta{Content: "Partial "},
			sessiontest.ChatDelta{Content: "answer."},
		)
		s.HoldChat()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openSavedTopic(t, f)
	sendChatMessage(t, f, "Explain")

	eventually(t, f.tt, "the first streamed chunk", func() bool {
		return f.sh.chatStreaming.Peek() && f.tt.HasText("Partial")
	})
	if err := f.tt.Click("Stop"); err != nil {
		t.Fatalf("click Stop: %v", err)
	}
	eventually(t, f.tt, "the stopped partial reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && f.stub.ChatAborts() == 1 &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	inputs := createMessageInputs(t, f.stub)
	requireInput(t, "saved user message", inputs[0], map[string]any{
		"role":     "user",
		"content":  "Explain",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "stopped assistant message", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "Partial ",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if f.tt.HasText("answer.") {
		t.Errorf("the chunk after Stop is shown; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 0 {
		t.Errorf("topic.createTopic requests = %d, want 0", got)
	}
	if got := len(f.sh.chatMessages.Peek()); got != 4 {
		t.Errorf("messages = %d, want 4 (loaded history, the user message and the partial reply)", got)
	}
	if f.sh.chatSaveErr.Peek() != "" {
		t.Errorf("save error after saving the partial reply = %q, want none", f.sh.chatSaveErr.Peek())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicFailedSaveShowsErrorAndKeepsMessages checks that a
// failed save in a selected conversation shows the save error line without
// losing the messages or the reply, and that the next send clears the error
// and saves into the same topic.
func TestShellChatTopicFailedSaveShowsErrorAndKeepsMessages(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("The reply")
		s.FailCreateMessage(500, "the message store is down")
	})
	openSavedTopic(t, f)
	sendChatMessage(t, f, "Hello")

	eventually(t, f.tt, "the save error line with the messages kept", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("The reply") && f.tt.HasText("Could not save the conversation")
	})
	if !f.tt.HasText("the message store is down") {
		t.Errorf("the server's reason is missing from the save error line; texts %q", f.tt.Texts())
	}
	for _, want := range []string{"Old question", "Hello", "The reply"} {
		if !f.tt.HasText(want) {
			t.Errorf("%q missing after the failed save; texts %q", want, f.tt.Texts())
		}
	}
	if got := messageSnapshots(f.sh.chatMessages.Peek()); len(got) != 4 ||
		got[2].text != "Hello" || got[3].text != "The reply" {
		t.Errorf("messages after the failed save = %+v, want the history, Hello and The reply", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 0 {
		t.Errorf("topic.createTopic requests = %d, want 0", got)
	}
	if got := len(trpcRequestsFor(f.stub, "message.createMessage")); got != 2 {
		t.Errorf("message.createMessage requests = %d, want 2 (the user message and the reply attempted)", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown for a save failure; texts %q", f.tt.Texts())
	}

	// The next send clears the error line and saves into the same topic.
	f.stub.FailCreateMessage(0, "")
	f.stub.SetChatChunks("Second reply")
	sendChatMessage(t, f, "Next")
	eventually(t, f.tt, "the second reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 6 &&
			f.tt.HasText("Second reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 4
	})
	if f.tt.HasText("Could not save the conversation") {
		t.Errorf("the old save error line is still shown after the next save; texts %q", f.tt.Texts())
	}
	inputs := createMessageInputs(t, f.stub)
	requireInput(t, "later saved user message", inputs[2], map[string]any{
		"role":     "user",
		"content":  "Next",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "later saved assistant reply", inputs[3], map[string]any{
		"role":     "assistant",
		"content":  "Second reply",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicSendFailureRetrySavesReplyOnce checks that a failed
// send in a selected conversation shows the error line with Retry, that its
// user message was saved, and that Retry resends the same conversation and
// saves only the assistant reply into the same topicId.
func TestShellChatTopicSendFailureRetrySavesReplyOnce(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	})
	openSavedTopic(t, f)
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the error line with Retry and the saved user message", func() bool {
		retry, ok := f.tt.AccessByRole(ui.RoleButton, "Retry")
		return !f.sh.chatStreaming.Peek() && ok && !retry.Disabled &&
			f.tt.HasText("Could not send the message") &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 1
	})
	if got := len(f.sh.chatMessages.Peek()); got != 3 {
		t.Errorf("messages after the failed stream = %d, want 3 (loaded history and the user message)", got)
	}

	f.stub.FailChat(0, "")
	f.stub.SetChatChunks("Recovered reply")
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the retried reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("Recovered reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	bodies := sentBodies(t, f.stub)
	if len(bodies) != 2 {
		t.Fatalf("chat requests = %d, want 2", len(bodies))
	}
	wantMessages := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Old question"},
		{Role: chat.RoleAssistant, Content: "Old answer"},
		{Role: chat.RoleUser, Content: "Hello"},
	}
	if !slices.Equal(bodies[0].Messages, wantMessages) || !slices.Equal(bodies[1].Messages, wantMessages) {
		t.Errorf("request messages = %+v then %+v, want both %+v", bodies[0].Messages, bodies[1].Messages, wantMessages)
	}
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 2 {
		t.Fatalf("message.createMessage requests = %d, want 2 (the user's once and the retried reply)", len(inputs))
	}
	requireInput(t, "retried assistant reply", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "Recovered reply",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 0 {
		t.Errorf("topic.createTopic requests = %d, want 0", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); ok {
		t.Errorf("Retry shown after the retried reply succeeded; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicRegenerateSavesNewReplyInSameTopic checks that, once a
// reply was sent in a selected conversation, Regenerate replaces that reply
// with the conversation up to its user message as the request's messages
// and saves the new assistant reply into the same topicId without saving
// the user message again.
func TestShellChatTopicRegenerateSavesNewReplyInSameTopic(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("First reply")
	})
	openSavedTopic(t, f)
	sendChatMessage(t, f, "Follow-up")
	eventually(t, f.tt, "the first reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("First reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})

	f.stub.SetChatChunks("Better reply")
	if err := f.tt.Click("Regenerate"); err != nil {
		t.Fatalf("click Regenerate: %v", err)
	}
	eventually(t, f.tt, "the regenerated reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.sh.chatMessages.Peek()[3].text.Peek() == "Better reply" &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 3
	})
	bodies := sentBodies(t, f.stub)
	if len(bodies) != 2 {
		t.Fatalf("chat requests = %d, want 2 (the send and Regenerate)", len(bodies))
	}
	wantRegen := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Old question"},
		{Role: chat.RoleAssistant, Content: "Old answer"},
		{Role: chat.RoleUser, Content: "Follow-up"},
	}
	if !slices.Equal(bodies[1].Messages, wantRegen) {
		t.Errorf("Regenerate request messages = %+v, want %+v", bodies[1].Messages, wantRegen)
	}
	inputs := createMessageInputs(t, f.stub)
	requireInput(t, "regenerated assistant reply", inputs[2], map[string]any{
		"role":     "assistant",
		"content":  "Better reply",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 0 {
		t.Errorf("topic.createTopic requests = %d, want 0", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatNewChatAndAnotherTopicStartFresh checks that after sending
// in a selected conversation, New chat returns to the empty new-chat view
// with the composer and starts a fresh conversation (its own topic, a
// request body without the saved topic's history), and selecting another
// saved conversation starts fresh from that conversation's messages with
// its own topicId.
func TestShellChatNewChatAndAnotherTopicStartFresh(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Old answer")},
		)
		s.SetMessages("t-2",
			sessiontest.Message{Id: "m-3", Role: "user", Content: strptr("Other question")},
			sessiontest.Message{Id: "m-4", Role: "assistant", Content: strptr("Other answer")},
		)
		s.SetChatChunks("Reply one")
	})
	openSavedTopic(t, f)
	sendChatMessage(t, f, "Follow-up")
	eventually(t, f.tt, "the first topic's reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("Reply one") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})

	// New chat returns to the empty new-chat view with the composer, and
	// sends start a fresh conversation of their own.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Researcher" {
		t.Errorf("headings after New chat = %q, want [Researcher]", hs)
	}
	if got := len(f.sh.chatMessages.Peek()); got != 0 {
		t.Errorf("messages after New chat = %d, want 0", got)
	}
	if msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || msg.Disabled || msg.Value != "" {
		t.Errorf("Message composer after New chat = %+v (present %v), want present, enabled and empty", msg, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New chat"); ok {
		t.Errorf("New chat button shown in a new chat; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("First chat") || !f.tt.HasExactText("Second chat") {
		t.Errorf("conversations missing after New chat; texts %q", f.tt.Texts())
	}

	f.stub.SetChatChunks("Fresh reply")
	sendChatMessage(t, f, "Fresh question")
	eventually(t, f.tt, "the fresh chat's reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			f.tt.HasText("Fresh reply") && len(trpcRequestsFor(f.stub, "topic.createTopic")) == 1 &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 4
	})
	bodies := sentBodies(t, f.stub)
	wantFresh := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Fresh question"},
	}
	if len(bodies) != 2 || !slices.Equal(bodies[1].Messages, wantFresh) {
		t.Fatalf("fresh chat request messages = %+v, want %+v", bodies[len(bodies)-1].Messages, wantFresh)
	}
	topicReqs := trpcRequestsFor(f.stub, "topic.createTopic")
	if got := trpcInput(t, topicReqs[0].Input)["title"]; got != "Fresh question" {
		t.Errorf("new topic title = %v, want Fresh question", got)
	}
	inputs := createMessageInputs(t, f.stub)
	if inputs[2]["content"] != "Fresh question" || inputs[2]["topicId"] != "t-new-1" ||
		inputs[3]["content"] != "Fresh reply" || inputs[3]["topicId"] != "t-new-1" {
		t.Errorf("fresh chat saves = %v, %v; want the messages in t-new-1", inputs[2], inputs[3])
	}

	// Selecting another saved conversation starts fresh from its messages
	// and saves into its own topic. The fresh chat's first send reloaded
	// the conversations, adding the created one: wait for the reloaded
	// column before selecting another conversation.
	waitConversations(t, f, "First chat", "Second chat", "Fresh question")
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requests = %d, want 2 (the open load and the new chat's reload)", got)
	}
	if err := f.tt.Click("Second chat"); err != nil {
		t.Fatalf("click Second chat: %v", err)
	}
	eventually(t, f.tt, "the second topic's messages and enabled composer", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled && f.tt.HasExactText("Other question") && f.tt.HasText("Other answer")
	})
	if inMessagesList(f.tt, "Old question") || inMessagesList(f.tt, "Fresh question") {
		t.Errorf("messages of another conversation still in the message list; texts %q", f.tt.Texts())
	}
	if got := len(f.sh.chatMessages.Peek()); got != 2 {
		t.Errorf("messages after selecting the second topic = %d, want 2", got)
	}

	f.stub.SetChatChunks("Second topic reply")
	sendChatMessage(t, f, "Second follow-up")
	eventually(t, f.tt, "the second topic's reply saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("Second topic reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 6
	})
	bodies = sentBodies(t, f.stub)
	wantSecond := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Other question"},
		{Role: chat.RoleAssistant, Content: "Other answer"},
		{Role: chat.RoleUser, Content: "Second follow-up"},
	}
	if len(bodies) != 3 || !slices.Equal(bodies[2].Messages, wantSecond) {
		t.Fatalf("second topic request messages = %+v, want %+v", bodies[len(bodies)-1].Messages, wantSecond)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 1 {
		t.Errorf("topic.createTopic requests = %d, want 1 (only the new chat created a topic)", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requests = %d, want 2 (the open load and the new chat's reload)", got)
	}
	inputs = createMessageInputs(t, f.stub)
	requireInput(t, "second topic's saved user message", inputs[4], map[string]any{
		"role":     "user",
		"content":  "Second follow-up",
		"agentId":  "agt-1",
		"topicId":  "t-2",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "second topic's saved assistant reply", inputs[5], map[string]any{
		"role":     "assistant",
		"content":  "Second topic reply",
		"agentId":  "agt-1",
		"topicId":  "t-2",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatDeletedSelectedTopicStartsFresh checks that deleting the
// selected conversation returns to a new chat whose next send creates a
// fresh topic instead of writing into the deleted topic id.
func TestShellChatDeletedSelectedTopicStartsFresh(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("Reply one")
	})
	openSavedTopic(t, f)
	sendChatMessage(t, f, "Follow-up")
	eventually(t, f.tt, "the saved reply", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("Reply one") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})

	// Delete the selected conversation from the list.
	chooseTopicRowAction(t, f.tt, "First chat", "Delete")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Confirm"); !ok {
		t.Fatalf("Confirm button missing after clicking the conversation's Delete; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	eventually(t, f.tt, "the new chat after deleting the selected conversation", func() bool {
		hs := headings(f.tt)
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return len(hs) == 1 && hs[0] == "Researcher" && ok && !msg.Disabled &&
			len(f.sh.chatMessages.Peek()) == 0 && !f.tt.HasExactText("First chat")
	})
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 1 {
		t.Fatalf("topic.removeTopic requests = %d, want 1", got)
	}

	// The next send starts a fresh conversation of its own.
	f.stub.SetChatChunks("Fresh reply")
	sendChatMessage(t, f, "Fresh question")
	eventually(t, f.tt, "the fresh conversation saved", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			f.tt.HasText("Fresh reply") && len(trpcRequestsFor(f.stub, "topic.createTopic")) == 1 &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 4
	})
	body := sentBodies(t, f.stub)
	wantMessages := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Fresh question"},
	}
	if len(body) != 2 || !slices.Equal(body[1].Messages, wantMessages) {
		t.Fatalf("fresh chat request messages = %+v, want %+v", body[len(body)-1].Messages, wantMessages)
	}
	topics := trpcRequestsFor(f.stub, "topic.createTopic")
	if title := trpcInput(t, topics[0].Input)["title"]; title != "Fresh question" {
		t.Errorf("new topic title = %v, want Fresh question", title)
	}
	inputs := createMessageInputs(t, f.stub)
	requireInput(t, "fresh saved user message", inputs[2], map[string]any{
		"role":     "user",
		"content":  "Fresh question",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "fresh saved assistant reply", inputs[3], map[string]any{
		"role":     "assistant",
		"content":  "Fresh reply",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
