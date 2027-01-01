package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// selectConversation clicks a conversation in the Conversations column and
// waits until its messages show with an enabled Model control. It waits for
// the row to show in the column first: the column reloads — "Loading
// conversations…" — while a new chat's first send creates its topic.
func selectConversation(t *testing.T, f *sessionFixture, title, reply string) {
	t.Helper()
	waitConversations(t, f, title)
	if err := f.tt.Click(title); err != nil {
		t.Fatalf("click conversation %q: %v", title, err)
	}
	eventually(t, f.tt, "the conversation "+title, func() bool {
		btn, ok := f.tt.AccessByRole(ui.RoleButton, "Model")
		return ok && !btn.Disabled && f.tt.HasText(reply)
	})
}

// TestShellChatSavedTopicShowsItsModel checks that a saved conversation's
// pinned model and provider show in the Model control when the conversation
// is selected — ahead of the agent's override — while a conversation without
// both falls back to the override and a new chat keeps it.
func TestShellChatSavedTopicShowsItsModel(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{
				Id:       "t-1",
				Title:    strptr("Pinned chat"),
				Model:    strptr("claude-fable-5"),
				Provider: strptr("anthropic"),
			},
			sessiontest.Topic{Id: "t-2", Title: strptr("Plain chat")},
			sessiontest.Topic{Id: "t-3", Title: strptr("Half pinned"), Model: strptr("deepseek-v4-pro")},
		)
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Pinned answer")})
		s.SetMessages("t-2", sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Plain answer")})
		s.SetMessages("t-3", sessiontest.Message{Id: "m-3", Role: "assistant", Content: strptr("Half answer")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("Pinned chat") && f.tt.HasExactText("Plain chat") && f.tt.HasExactText("Half pinned")
	})
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Fatalf("model label in a new chat = %q, want the agent's GPT-4o", got)
	}

	// Pick a model in the new chat: the agent's override only, no saved
	// conversation is written.
	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Fatalf("model label after picking in the new chat = %q, want DeepSeek V4 Pro High", got)
	}

	// The pinned conversation shows its own model and provider.
	selectConversation(t, f, "Pinned chat", "Pinned answer")
	if got := modelButtonLabel(t, f.tt); got != "Claude Fable 5 High" {
		t.Errorf("model label in the pinned conversation = %q, want its Claude Fable 5", got)
	}

	// A conversation without a pinned model falls back to the agent's
	// override.
	selectConversation(t, f, "Plain chat", "Plain answer")
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("model label in the unpinned conversation = %q, want the override DeepSeek V4 Pro High", got)
	}

	// A conversation naming only a model (no provider) falls back too.
	selectConversation(t, f, "Half pinned", "Half answer")
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("model label in the half-pinned conversation = %q, want the override DeepSeek V4 Pro High", got)
	}

	// New chat is back on the agent's override.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	modelButton(t, f.tt)
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("model label after New chat = %q, want the override DeepSeek V4 Pro High", got)
	}

	if got := len(trpcRequestsFor(f.stub, "topic.updateTopicModel")); got != 0 {
		t.Errorf("topic.updateTopicModel requests = %d, want 0 (selecting and new-chat picks write nothing)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatSavedTopicSendUsesPinnedModel checks that a send in a
// selected conversation whose row pins a model and provider uses them — over
// the agent's picked override — for the request and the saved messages,
// without writing the topic's model again.
func TestShellChatSavedTopicSendUsesPinnedModel(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1", sessiontest.Topic{
			Id:       "t-1",
			Title:    strptr("Pinned chat"),
			Model:    strptr("claude-fable-5"),
			Provider: strptr("anthropic"),
		})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Saved question")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Saved answer")},
		)
		s.SetChatChunks("Pinned reply")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Pinned chat") })
	// The agent's override applies to new chats only.
	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Fatalf("model label in the new chat = %q, want the override DeepSeek V4 Pro High", got)
	}

	selectConversation(t, f, "Pinned chat", "Saved answer")
	if got := modelButtonLabel(t, f.tt); got != "Claude Fable 5 High" {
		t.Fatalf("model label in the pinned conversation = %q, want its Claude Fable 5", got)
	}
	sendChatMessage(t, f, "Another question")
	eventually(t, f.tt, "the reply from the pinned model", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("Pinned reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	calls := f.stub.ChatRequests()
	if len(calls) != 1 || calls[0].Path != "/webapi/chat/anthropic" {
		t.Fatalf("chat requests = %+v, want one POST /webapi/chat/anthropic (the conversation's provider)", calls)
	}
	if body := sentBodies(t, f.stub)[0]; body.Model != "claude-fable-5" || body.Provider != "anthropic" {
		t.Errorf("chat body model/provider = %q/%q, want the conversation's claude-fable-5/anthropic",
			body.Model, body.Provider)
	}
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 2 {
		t.Fatalf("message.createMessage requests = %d, want 2", len(inputs))
	}
	requireInput(t, "saved user message", inputs[0], map[string]any{
		"role":     "user",
		"content":  "Another question",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "claude-fable-5",
		"provider": "anthropic",
	})
	requireInput(t, "saved assistant message", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "Pinned reply",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "claude-fable-5",
		"provider": "anthropic",
	})
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopicModel")); got != 0 {
		t.Errorf("topic.updateTopicModel requests after the send = %d, want 0 (the conversation is already pinned)", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 0 {
		t.Errorf("topic.createTopic requests after the send = %d, want 0", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPickModelInSavedTopicUpdatesTopicAndNextSend checks that
// picking a model in a selected saved conversation calls topic.updateTopicModel
// {id, model, provider} for that conversation, updates the header label and
// the server's stored row, and that the next send — and the messages it saves
// — use the picked model and provider. Reopening the conversation shows the
// pinned model again while New chat is back on the agent's model.
func TestShellChatPickModelInSavedTopicUpdatesTopicAndNextSend(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1", sessiontest.Topic{
			Id:       "t-1",
			Title:    strptr("First chat"),
			Model:    strptr("gpt-4o"),
			Provider: strptr("openai"),
		})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Old answer")},
		)
		s.SetChatChunks("Fresh reply")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	selectConversation(t, f, "First chat", "Old answer")
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Fatalf("model label in the saved conversation = %q, want its pinned GPT-4o", got)
	}

	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models"); ok {
		t.Errorf("Search models still shown after picking a row; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "the topic model update and header label", func() bool {
		btn, ok := f.tt.AccessByRole(ui.RoleButton, "Model")
		return ok && !btn.Disabled && modelButtonLabel(t, f.tt) == "DeepSeek V4 Pro High"
	})
	if f.tt.HasExactText("GPT-4o") {
		t.Errorf("old model label GPT-4o still shown after the update; texts %q", f.tt.Texts())
	}

	reqs := trpcRequestsFor(f.stub, "topic.updateTopicModel")
	if len(reqs) != 1 {
		t.Fatalf("topic.updateTopicModel requests = %d, want 1", len(reqs))
	}
	requireSaveMutation(t, reqs[0])
	requireInput(t, "topic.updateTopicModel", trpcInput(t, reqs[0].Input), map[string]any{
		"id":       "t-1",
		"model":    "deepseek-v4-pro",
		"provider": "deepseek",
	})
	stored := f.stub.Topics("agt-1")
	if len(stored) != 1 || stored[0].Model == nil || *stored[0].Model != "deepseek-v4-pro" ||
		stored[0].Provider == nil || *stored[0].Provider != "deepseek" {
		t.Errorf("server topics after the pick = %+v, want t-1 pinned to deepseek-v4-pro/deepseek", stored)
	}

	// The next send in the conversation uses the picked model and provider,
	// and its saved messages carry them too.
	sendChatMessage(t, f, "Next question")
	eventually(t, f.tt, "the reply from the picked model", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("Fresh reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	calls := f.stub.ChatRequests()
	if len(calls) != 1 || calls[0].Path != "/webapi/chat/deepseek" {
		t.Fatalf("chat requests = %+v, want one POST /webapi/chat/deepseek", calls)
	}
	body := sentBodies(t, f.stub)[0]
	if body.Model != "deepseek-v4-pro" || body.Provider != "deepseek" {
		t.Errorf("chat body model/provider = %q/%q, want deepseek-v4-pro/deepseek", body.Model, body.Provider)
	}
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 2 {
		t.Fatalf("message.createMessage requests = %d, want 2", len(inputs))
	}
	requireInput(t, "saved user message", inputs[0], map[string]any{
		"role":     "user",
		"content":  "Next question",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "deepseek-v4-pro",
		"provider": "deepseek",
	})
	requireInput(t, "saved assistant message", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "Fresh reply",
		"agentId":  "agt-1",
		"topicId":  "t-1",
		"model":    "deepseek-v4-pro",
		"provider": "deepseek",
	})
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 0 {
		t.Errorf("topic.createTopic requests = %d, want 0 (sends in a saved conversation create no topic)", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopicModel")); got != 1 {
		t.Errorf("topic.updateTopicModel requests after the send = %d, want 1 (the send updates nothing)", got)
	}

	// New chat uses the agent's model; reopening the conversation shows its
	// pinned model again.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Errorf("model label after New chat = %q, want the agent's GPT-4o", got)
	}
	selectConversation(t, f, "First chat", "Next question")
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("model label after reopening the conversation = %q, want its pinned DeepSeek V4 Pro", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPickModelInSavedNewChatUpdatesTopic checks a new chat whose
// first send already created its conversation (chatSaveTopicId): picking a
// model there calls topic.updateTopicModel for the created topic, and the
// next send uses the picked model while no second topic is created.
func TestShellChatPickModelInSavedNewChatUpdatesTopic(t *testing.T) {
	const first = "Please explain the model pinning behaviour in detail so the title cuts here and keeps going"
	wantTitle := string([]rune(first)[:history.TitleRunes])
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, first)
	eventually(t, f.tt, "the first reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			len(saveCalls(f.stub)) == 3 && f.sh.chatSaveTopicId == "t-new-1"
	})
	eventually(t, f.tt, "the created conversation in the reloaded list", func() bool {
		topics := f.sh.chatTopics.Peek()
		return len(topics) == 1 && topics[0].Id == "t-new-1"
	})

	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	eventually(t, f.tt, "the created topic's model update", func() bool {
		btn, ok := f.tt.AccessByRole(ui.RoleButton, "Model")
		return ok && !btn.Disabled && modelButtonLabel(t, f.tt) == "DeepSeek V4 Pro High"
	})
	reqs := trpcRequestsFor(f.stub, "topic.updateTopicModel")
	if len(reqs) != 1 {
		t.Fatalf("topic.updateTopicModel requests = %d, want 1", len(reqs))
	}
	requireInput(t, "topic.updateTopicModel", trpcInput(t, reqs[0].Input), map[string]any{
		"id":       "t-new-1",
		"model":    "deepseek-v4-pro",
		"provider": "deepseek",
	})
	stored := f.stub.Topics("agt-1")
	if len(stored) != 1 || stored[0].Id != "t-new-1" || stored[0].Model == nil ||
		*stored[0].Model != "deepseek-v4-pro" || stored[0].Provider == nil || *stored[0].Provider != "deepseek" {
		t.Errorf("server topics after the pick = %+v, want t-new-1 pinned to deepseek-v4-pro/deepseek", stored)
	}

	f.stub.SetChatChunks("Second reply")
	sendChatMessage(t, f, "Follow up")
	eventually(t, f.tt, "the second reply from the picked model", func() bool {
		return len(f.sh.chatMessages.Peek()) == 4 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Second reply") && len(saveCalls(f.stub)) == 5
	})
	if got := len(trpcRequestsFor(f.stub, "topic.createTopic")); got != 1 {
		t.Errorf("topic.createTopic requests = %d, want 1 (the created topic is reused)", got)
	}
	calls := f.stub.ChatRequests()
	if len(calls) != 2 || calls[1].Path != "/webapi/chat/deepseek" {
		t.Fatalf("chat requests = %+v, want the second one POST /webapi/chat/deepseek", calls)
	}
	if body := sentBodies(t, f.stub)[1]; body.Model != "deepseek-v4-pro" || body.Provider != "deepseek" {
		t.Errorf("second chat body model/provider = %q/%q, want deepseek-v4-pro/deepseek", body.Model, body.Provider)
	}
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 4 {
		t.Fatalf("message.createMessage requests = %d, want 4", len(inputs))
	}
	for i, want := range []struct{ role, content string }{
		{"user", "Follow up"},
		{"assistant", "Second reply"},
	} {
		requireInput(t, "saved "+want.role+" message", inputs[2+i], map[string]any{
			"role":     want.role,
			"content":  want.content,
			"agentId":  "agt-1",
			"topicId":  "t-new-1",
			"model":    "deepseek-v4-pro",
			"provider": "deepseek",
		})
	}

	// Selecting the created conversation shows its pinned model.
	if err := f.tt.Click(wantTitle); err != nil {
		t.Fatalf("click the created conversation: %v", err)
	}
	eventually(t, f.tt, "the created conversation's saved messages and pinned model", func() bool {
		return f.tt.HasText("First reply") && f.tt.HasText("Second reply") &&
			modelButtonLabel(t, f.tt) == "DeepSeek V4 Pro High"
	})

	// A new chat is back on the agent's model: the pick applied to the
	// created conversation, not to the agent.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Errorf("model label after New chat = %q, want the agent's GPT-4o", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPickModelFailureKeepsPreviousModel checks that a failed
// topic.updateTopicModel shows the chat's model error line and keeps the
// conversation's previous model for the header and the next send.
func TestShellChatPickModelFailureKeepsPreviousModel(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{
			Id:       "t-1",
			Title:    strptr("First chat"),
			Model:    strptr("gpt-4o"),
			Provider: strptr("openai"),
		})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
		s.SetChatChunks("Still the old model")
		s.FailUpdateTopicModel(500, "the topic store is down")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	selectConversation(t, f, "First chat", "Saved answer")
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Fatalf("model label in the saved conversation = %q, want its pinned GPT-4o", got)
	}
	if f.tt.HasText("Could not update the model") {
		t.Errorf("model error line shown before any failed pick; texts %q", f.tt.Texts())
	}

	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	eventually(t, f.tt, "the model error line", func() bool {
		return f.tt.HasText("Could not update the model") && f.tt.HasText("the topic store is down")
	})
	btn := modelButton(t, f.tt)
	if btn.Disabled {
		t.Errorf("Model control disabled after the failed update answered: %+v", btn)
	}
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Errorf("model label after the failed update = %q, want the previous GPT-4o kept", got)
	}
	if f.tt.HasExactText("DeepSeek V4 Pro High") {
		t.Errorf("the rejected DeepSeek V4 Pro shown after the failure; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopicModel")); got != 1 {
		t.Errorf("topic.updateTopicModel requests = %d, want 1", got)
	}
	stored := f.stub.Topics("agt-1")
	if len(stored) != 1 || stored[0].Model == nil || *stored[0].Model != "gpt-4o" ||
		stored[0].Provider == nil || *stored[0].Provider != "openai" {
		t.Errorf("server topics after the failed update = %+v, want the old gpt-4o/openai kept", stored)
	}

	// The next send keeps the previous model and provider.
	sendChatMessage(t, f, "Hello again")
	eventually(t, f.tt, "the reply from the previous model", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 3 &&
			f.tt.HasText("Still the old model")
	})
	calls := f.stub.ChatRequests()
	if len(calls) != 1 || calls[0].Path != "/webapi/chat/openai" {
		t.Fatalf("chat requests = %+v, want one POST /webapi/chat/openai (the previous model)", calls)
	}
	if body := sentBodies(t, f.stub)[0]; body.Model != "gpt-4o" || body.Provider != "openai" {
		t.Errorf("chat body model/provider = %q/%q, want the previous gpt-4o/openai", body.Model, body.Provider)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPickModelDisabledWhileUpdating checks that while a
// topic.updateTopicModel request is in flight the picker is closed, the
// Model control is disabled and opens no picker, and the header keeps the
// previous model until the update answers.
func TestShellChatPickModelDisabledWhileUpdating(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{
			Id:       "t-1",
			Title:    strptr("First chat"),
			Model:    strptr("gpt-4o"),
			Provider: strptr("openai"),
		})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
		s.HoldUpdateTopicModel()
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	selectConversation(t, f, "First chat", "Saved answer")

	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models"); ok {
		t.Errorf("Search models still shown while the update is in flight; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "the Model control disabled in flight", func() bool {
		btn, ok := f.tt.AccessByRole(ui.RoleButton, "Model")
		return ok && btn.Disabled && len(trpcRequestsFor(f.stub, "topic.updateTopicModel")) == 1
	})
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Errorf("model label while the update is in flight = %q, want the previous GPT-4o kept", got)
	}
	if err := f.tt.Click("Model"); err == nil {
		f.tt.Frame()
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models"); ok {
		t.Errorf("the picker opened while the Model control was disabled; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopicModel")); got != 1 {
		t.Errorf("topic.updateTopicModel requests in flight = %d, want 1 (no second request while busy)", got)
	}

	f.stub.ReleaseUpdateTopicModel()
	eventually(t, f.tt, "the update to answer and the label to change", func() bool {
		btn, ok := f.tt.AccessByRole(ui.RoleButton, "Model")
		return ok && !btn.Disabled && modelButtonLabel(t, f.tt) == "DeepSeek V4 Pro High"
	})
	stored := f.stub.Topics("agt-1")
	if len(stored) != 1 || stored[0].Model == nil || *stored[0].Model != "deepseek-v4-pro" ||
		stored[0].Provider == nil || *stored[0].Provider != "deepseek" {
		t.Errorf("server topics after the update = %+v, want t-1 pinned to deepseek-v4-pro/deepseek", stored)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatNewChatPickKeepsOverrideWithoutTopicUpdate checks that a pick
// in a new chat with no conversation sends no topic.updateTopicModel: the
// picker closes, the header shows the model at once, and the first send's
// topic.createTopic and chat request carry the picked model and provider.
func TestShellChatNewChatPickKeepsOverrideWithoutTopicUpdate(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks("Reply")
	})
	openChat(t, f, "Researcher")
	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models"); ok {
		t.Errorf("Search models still shown after picking a row; texts %q", f.tt.Texts())
	}
	btn := modelButton(t, f.tt)
	if btn.Disabled {
		t.Errorf("Model control disabled after a new-chat pick: %+v", btn)
	}
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("model label after the new-chat pick = %q, want DeepSeek V4 Pro High", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopicModel")); got != 0 {
		t.Errorf("topic.updateTopicModel requests after a new-chat pick = %d, want 0", got)
	}

	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the reply and its saves", func() bool {
		return len(f.sh.chatMessages.Peek()) == 2 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Reply") && len(saveCalls(f.stub)) == 3
	})
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopicModel")); got != 0 {
		t.Errorf("topic.updateTopicModel requests after the first send = %d, want 0", got)
	}
	calls := saveCalls(f.stub)
	if calls[0].Procedure != "topic.createTopic" {
		t.Fatalf("first save call = %q, want topic.createTopic", calls[0].Procedure)
	}
	requireInput(t, "topic.createTopic", trpcInput(t, calls[0].Input), map[string]any{
		"title":    "Hello",
		"agentId":  "agt-1",
		"model":    "deepseek-v4-pro",
		"provider": "deepseek",
	})
	chatCalls := f.stub.ChatRequests()
	if len(chatCalls) != 1 || chatCalls[0].Path != "/webapi/chat/deepseek" {
		t.Fatalf("chat requests = %+v, want one POST /webapi/chat/deepseek", chatCalls)
	}
	if body := sentBodies(t, f.stub)[0]; body.Model != "deepseek-v4-pro" || body.Provider != "deepseek" {
		t.Errorf("chat body model/provider = %q/%q, want deepseek-v4-pro/deepseek", body.Model, body.Provider)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
