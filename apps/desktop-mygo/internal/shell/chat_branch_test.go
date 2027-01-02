package shell

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestShellChatBranchOnSavedMessagesOnlyCopyAndBranch checks that every
// message loaded from a saved conversation shows a Branch action (accessible
// name "Branch") beside its Copy, and that the loaded history keeps no Edit,
// Delete or Regenerate.
func TestShellChatBranchOnSavedMessagesOnlyCopyAndBranch(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)
	eventually(t, f.tt, "a Branch button per saved message", func() bool {
		return len(messageButtonsNamed(f.tt, "Branch")) == 2
	})
	if got := len(messageButtonsNamed(f.tt, "Copy")); got != 2 {
		t.Errorf("Copy buttons in the loaded history = %d, want 2 (one per message)", got)
	}
	for _, b := range messageButtonsNamed(f.tt, "Branch") {
		if b.Disabled {
			t.Errorf("Branch button on loaded history is disabled: %+v", b)
		}
	}
	if got := len(messageButtonsNamed(f.tt, "Edit")); got != 0 {
		t.Errorf("Edit buttons on loaded history = %d, want 0", got)
	}
	if got := len(messageButtonsNamed(f.tt, "Delete")); got != 0 {
		t.Errorf("Delete buttons on loaded history = %d, want 0", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate"); ok {
		t.Errorf("Regenerate shown on loaded history; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.forkTopic")); got != 0 {
		t.Errorf("topic.forkTopic requests = %d, want 0 (Branch was not clicked)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatBranchAbsentWithoutServerId checks that a message without a
// server id shows no Branch action: an unpersisted new chat whose topic
// creation failed keeps its two messages on screen but sends nothing, and
// neither row has Branch.
func TestShellChatBranchAbsentWithoutServerId(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Answer")
		s.FailCreateTopic(500, "the topic store is down")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the reply and the save error line", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			f.tt.HasText("Answer") && f.tt.HasText("Could not save the conversation")
	})
	if got := len(messageButtonsNamed(f.tt, "Branch")); got != 0 {
		t.Errorf("Branch buttons in an unpersisted new chat = %d, want 0", got)
	}
	ms := f.sh.chatMessages.Peek()
	if ms[0].serverId != "" || ms[1].serverId != "" {
		t.Errorf("message server ids = %q, %q, want none without a saved conversation", ms[0].serverId, ms[1].serverId)
	}
	if f.sh.chatSaveTopicId != "" {
		t.Errorf("chatSaveTopicId = %q, want empty (no conversation was created)", f.sh.chatSaveTopicId)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.forkTopic")); got != 0 {
		t.Errorf("topic.forkTopic requests = %d, want 0", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatBranchAbsentForUnsavedMessage checks that in a saved
// conversation a message whose save failed (no server id) shows no Branch
// action, while the loaded messages that have server ids keep theirs.
func TestShellChatBranchAbsentForUnsavedMessage(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("New reply")
		s.FailCreateMessage(500, "the message store is down")
	})
	openSavedTopic(t, f)
	sendChatMessage(t, f, "Unsaved question")
	eventually(t, f.tt, "the reply and the failed save", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("New reply") && f.tt.HasText("Could not save the conversation") &&
			len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	eventually(t, f.tt, "only the loaded messages' Branch buttons", func() bool {
		return len(messageButtonsNamed(f.tt, "Branch")) == 2
	})
	ms := f.sh.chatMessages.Peek()
	if ms[0].serverId != "m-1" || ms[1].serverId != "m-2" {
		t.Errorf("loaded server ids = %q, %q, want m-1 and m-2", ms[0].serverId, ms[1].serverId)
	}
	if ms[2].serverId != "" || ms[3].serverId != "" {
		t.Errorf("unsaved message server ids = %q, %q, want none", ms[2].serverId, ms[3].serverId)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatBranchSuccessOpensNewTopic checks Branch on a saved message:
// topic.forkTopic is called with {id: the topic id, messageId: the message's
// server id} as a superjson POST with the Bearer token, the conversations
// list reloads with topic.getTopics and lists the new conversation, the new
// topic is selected and its messages load with message.getMessages (only the
// prefix up to the branched message), the composer stays writable and sends
// into the new topic, and the original conversation and its messages are
// unchanged on the server.
func TestShellChatBranchSuccessOpensNewTopic(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Old answer")},
			sessiontest.Message{Id: "m-3", Role: "assistant", Content: strptr("Later answer")},
		)
		s.SetChatChunks("Branched reply")
	})
	openSavedTopic(t, f)
	eventually(t, f.tt, "a Branch button per saved message", func() bool {
		return len(messageButtonsNamed(f.tt, "Branch")) == 3
	})
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Fatalf("topic.getTopics requests before the branch = %d, want 1", got)
	}

	// Branch from the second message (m-2): the fork holds m-1 and m-2.
	clickMessageButtonNamed(t, f.tt, "Branch", 1)
	eventually(t, f.tt, "the forked conversation selected with its messages", func() bool {
		st := f.sh.hist.State()
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		ms := f.sh.chatMessages.Peek()
		return st.SelectedTopicId == "t-fork-1" && st.MessagesStatus == history.Ready &&
			ok && !msg.Disabled && len(ms) == 2 &&
			ms[0].serverId == "m-fork-1" && ms[1].serverId == "m-fork-2" &&
			f.sh.chatTopicId.Peek() == "t-fork-1" && f.sh.chatSaveTopicId == "t-fork-1"
	})
	if !f.tt.HasExactText("Old question") || !f.tt.HasText("Old answer") {
		t.Errorf("the forked prefix is missing; texts %q", f.tt.Texts())
	}
	if inMessagesList(f.tt, "Later answer") {
		t.Errorf("a message after the branch point is shown; texts %q", f.tt.Texts())
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings after the branch = %q, want [First chat] (the forked topic's title)", hs)
	}
	// The new conversation is listed and the loaded history keeps Copy and
	// Branch only.
	eventually(t, f.tt, "the new conversation's row and Branch buttons", func() bool {
		return len(f.sh.chatTopics.Peek()) == 2 && len(messageButtonsNamed(f.tt, "Branch")) == 2
	})
	if got := len(messageButtonsNamed(f.tt, "Edit")); got != 0 {
		t.Errorf("Edit buttons on the forked history = %d, want 0", got)
	}
	topics := f.sh.hist.State().Topics
	if len(topics) != 2 || topics[0].Id != "t-fork-1" || topics[1].Id != "t-1" {
		t.Errorf("topics after the branch = %+v, want t-fork-1 and the source t-1", topics)
	}

	// The fork request: a superjson POST with the Bearer token to
	// topic.forkTopic and the {id, messageId} input.
	reqs := trpcRequestsFor(f.stub, "topic.forkTopic")
	if len(reqs) != 1 {
		t.Fatalf("topic.forkTopic requests = %d, want 1", len(reqs))
	}
	requireSaveMutation(t, reqs[0])
	if reqs[0].Path != "/trpc/lambda/topic.forkTopic" {
		t.Errorf("path = %q, want /trpc/lambda/topic.forkTopic", reqs[0].Path)
	}
	input := trpcInput(t, reqs[0].Input)
	if input["id"] != "t-1" {
		t.Errorf("input id = %v, want t-1", input["id"])
	}
	if input["messageId"] != "m-2" {
		t.Errorf("input messageId = %v, want m-2", input["messageId"])
	}
	if len(input) != 2 {
		t.Errorf("input = %v, want only {id, messageId}", input)
	}

	// The conversations list reloaded with topic.getTopics.
	topicsReqs := trpcRequestsFor(f.stub, "topic.getTopics")
	if len(topicsReqs) != 2 {
		t.Fatalf("topic.getTopics requests after the branch = %d, want 2 (the open load and the branch's reload)", len(topicsReqs))
	}
	reload := trpcInput(t, topicsReqs[1].Input)
	if reload["agentId"] != "agt-1" || reload["pageSize"] != float64(50) {
		t.Errorf("reload input = %v, want {agentId: agt-1, pageSize: 50}", reload)
	}
	if topicsReqs[1].Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("reload Authorization = %q, want Bearer %s", topicsReqs[1].Authorization, sessiontest.AccessToken)
	}

	// The new topic's messages loaded with message.getMessages.
	msgReqs := trpcRequestsFor(f.stub, "message.getMessages")
	if len(msgReqs) != 2 {
		t.Fatalf("message.getMessages requests after the branch = %d, want 2 (the source and the fork)", len(msgReqs))
	}
	load := trpcInput(t, msgReqs[1].Input)
	if load["topicId"] != "t-fork-1" || load["agentId"] != "agt-1" {
		t.Errorf("fork message load input = %v, want {topicId: t-fork-1, agentId: agt-1}", load)
	}

	// The original conversation and its messages are unchanged on the server.
	source := f.stub.Messages("t-1")
	if len(source) != 3 || source[0].Id != "m-1" || source[1].Id != "m-2" || source[2].Id != "m-3" {
		t.Errorf("source messages after the branch = %+v, want m-1, m-2 and m-3 unchanged", source)
	}
	stored := f.stub.Topics("agt-1")
	if len(stored) != 2 || stored[1].Id != "t-1" || stored[1].Title == nil || *stored[1].Title != "First chat" {
		t.Errorf("server topics after the branch = %+v, want the source t-1 kept with its title", stored)
	}

	// The composer is writable for the new topic: a follow-up send saves
	// into the forked topic id.
	sendChatMessage(t, f, "Follow-up")
	eventually(t, f.tt, "the follow-up replied and saved into the forked topic", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 4 &&
			f.tt.HasText("Branched reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	inputs := createMessageInputs(t, f.stub)
	requireInput(t, "forked conversation's follow-up", inputs[0], map[string]any{
		"role":     "user",
		"content":  "Follow-up",
		"agentId":  "agt-1",
		"topicId":  "t-fork-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "forked conversation's reply", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "Branched reply",
		"agentId":  "agt-1",
		"topicId":  "t-fork-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatBranchOnNewChatAfterFirstSave checks that a new chat's
// messages get Branch once their first save stored them in the conversation
// the first send created: clicking Branch on the saved user message calls
// topic.forkTopic with the created topic id and the message's server id,
// and opens the forked topic with only the prefix up to that message.
func TestShellChatBranchOnNewChatAfterFirstSave(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Saved reply.")
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the saved messages with their Branch buttons", func() bool {
		return !f.sh.chatStreaming.Peek() && len(f.sh.chatMessages.Peek()) == 2 &&
			f.tt.HasText("Saved reply.") && len(saveCalls(f.stub)) == 3 &&
			len(messageButtonsNamed(f.tt, "Branch")) == 2
	})
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 2 {
		t.Fatalf("message.createMessage requests = %d, want 2", len(inputs))
	}
	userId, _ := inputs[0]["id"].(string)
	replyId, _ := inputs[1]["id"].(string)
	ms := f.sh.chatMessages.Peek()
	if ms[0].serverId != userId || ms[1].serverId != replyId {
		t.Errorf("message server ids = %q, %q, want the saved ids %q, %q",
			ms[0].serverId, ms[1].serverId, userId, replyId)
	}
	if f.sh.chatSaveTopicId != "t-new-1" {
		t.Fatalf("chatSaveTopicId = %q, want the created t-new-1", f.sh.chatSaveTopicId)
	}

	// Branch from the first (user) message: the fork holds that message only.
	clickMessageButtonNamed(t, f.tt, "Branch", 0)
	eventually(t, f.tt, "the forked conversation from the new chat's message", func() bool {
		st := f.sh.hist.State()
		ms := f.sh.chatMessages.Peek()
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return st.SelectedTopicId == "t-fork-1" && st.MessagesStatus == history.Ready &&
			ok && !msg.Disabled && len(ms) == 1 && ms[0].text.Peek() == "Hello" &&
			ms[0].serverId == "m-fork-1" && f.sh.chatSaveTopicId == "t-fork-1"
	})
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Hello" {
		t.Errorf("headings after branching the new chat = %q, want [Hello] (the forked topic's title)", hs)
	}
	// The conversations list reloaded and now holds both the created and the
	// forked conversation.
	eventually(t, f.tt, "both conversations in the list", func() bool {
		return len(f.sh.chatTopics.Peek()) == 2 && f.tt.HasExactText("Hello")
	})
	topics := f.sh.hist.State().Topics
	if len(topics) != 2 || topics[0].Id != "t-fork-1" || topics[1].Id != "t-new-1" {
		t.Errorf("topics after branching the new chat = %+v, want t-fork-1 and t-new-1", topics)
	}

	reqs := trpcRequestsFor(f.stub, "topic.forkTopic")
	if len(reqs) != 1 {
		t.Fatalf("topic.forkTopic requests = %d, want 1", len(reqs))
	}
	requireSaveMutation(t, reqs[0])
	input := trpcInput(t, reqs[0].Input)
	if input["id"] != "t-new-1" {
		t.Errorf("input id = %v, want the created conversation t-new-1", input["id"])
	}
	if input["messageId"] != userId {
		t.Errorf("input messageId = %v, want the saved message id %q", input["messageId"], userId)
	}
	if len(input) != 2 {
		t.Errorf("input = %v, want only {id, messageId}", input)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 3 {
		t.Errorf("topic.getTopics requests = %d, want 3 (open, first save reload, branch reload)", got)
	}
	msgReqs := trpcRequestsFor(f.stub, "message.getMessages")
	if len(msgReqs) != 1 {
		t.Fatalf("message.getMessages requests = %d, want 1 (the forked topic's messages)", len(msgReqs))
	}
	load := trpcInput(t, msgReqs[0].Input)
	if load["topicId"] != "t-fork-1" || load["agentId"] != "agt-1" {
		t.Errorf("fork message load input = %v, want {topicId: t-fork-1, agentId: agt-1}", load)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatBranchDisabledInFlight checks that while topic.forkTopic is in
// flight every Branch button is disabled and a second click sends no second
// request; once the server answers the forked conversation opens and its
// loaded message shows an enabled Branch button.
func TestShellChatBranchDisabledInFlight(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.HoldForkTopic()
	})
	t.Cleanup(f.stub.ReleaseForkTopic)
	openSavedTopic(t, f)
	eventually(t, f.tt, "a Branch button per saved message", func() bool {
		return len(messageButtonsNamed(f.tt, "Branch")) == 2
	})

	clickMessageButtonNamed(t, f.tt, "Branch", 0)
	eventually(t, f.tt, "the fork request in flight", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.forkTopic")) == 1
	})
	bs := messageButtonsNamed(f.tt, "Branch")
	if len(bs) != 2 {
		t.Fatalf("Branch buttons while the fork is in flight = %d, want 2", len(bs))
	}
	for i, b := range bs {
		if !b.Disabled {
			t.Errorf("Branch button %d while the fork is in flight = %+v, want disabled", i, b)
		}
	}
	// Clicking the other Branch button while in flight sends no second
	// request.
	clickMessageButtonNamed(t, f.tt, "Branch", 1)
	f.tt.Frame()
	if got := len(trpcRequestsFor(f.stub, "topic.forkTopic")); got != 1 {
		t.Errorf("topic.forkTopic requests while in flight = %d, want 1 (no double submit)", got)
	}

	f.stub.ReleaseForkTopic()
	eventually(t, f.tt, "the forked conversation opened", func() bool {
		st := f.sh.hist.State()
		return st.SelectedTopicId == "t-fork-1" && st.MessagesStatus == history.Ready &&
			len(f.sh.chatMessages.Peek()) == 1
	})
	if got := len(trpcRequestsFor(f.stub, "topic.forkTopic")); got != 1 {
		t.Errorf("topic.forkTopic requests after the fork = %d, want 1", got)
	}
	eventually(t, f.tt, "the enabled Branch button on the forked message", func() bool {
		bs := messageButtonsNamed(f.tt, "Branch")
		return len(bs) == 1 && !bs[0].Disabled
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatBranchFailureKeepsCurrentView checks that a failed
// topic.forkTopic shows the error line in the conversation ("Could not branch
// the conversation: …"), keeps the selected conversation, its messages, its
// list and the composer as they were, sends no reload and leaves the server
// unchanged; the Branch buttons are enabled again.
func TestShellChatBranchFailureKeepsCurrentView(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.FailForkTopic(500, "the topic store is down")
	})
	openSavedTopic(t, f)
	eventually(t, f.tt, "a Branch button per saved message", func() bool {
		return len(messageButtonsNamed(f.tt, "Branch")) == 2
	})
	clickMessageButtonNamed(t, f.tt, "Branch", 1)
	eventually(t, f.tt, "the branch error line", func() bool {
		return f.tt.HasText("Could not branch the conversation")
	})
	for _, want := range []string{"Could not branch the conversation", "HTTP 500", "the topic store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}

	st := f.sh.hist.State()
	if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "First chat" {
		t.Errorf("selection after the failed branch = %q / %q, want t-1 / First chat kept",
			st.SelectedTopicId, st.SelectedTopicTitle)
	}
	if len(st.Topics) != 1 || st.Topics[0].Id != "t-1" || st.TopicsStatus != history.Ready {
		t.Errorf("topics after the failed branch = %+v status %q, want t-1 ready kept", st.Topics, st.TopicsStatus)
	}
	if st.MessagesStatus != history.Ready || len(st.Messages) != 2 ||
		st.Messages[0].Id != "m-1" || st.Messages[1].Id != "m-2" {
		t.Errorf("messages after the failed branch = %+v status %q, want m-1 and m-2 kept", st.Messages, st.MessagesStatus)
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings after the failed branch = %q, want [First chat] kept", hs)
	}
	if !f.tt.HasExactText("Old question") || !f.tt.HasText("Old answer") {
		t.Errorf("the current conversation's messages are gone after the failure; texts %q", f.tt.Texts())
	}
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok || msg.Disabled {
		t.Errorf("Message composer after the failed branch = %+v (present %v), want present and enabled", msg, ok)
	}
	bs := messageButtonsNamed(f.tt, "Branch")
	if len(bs) != 2 {
		t.Errorf("Branch buttons after the failed branch = %d, want 2 kept", len(bs))
	}
	for i, b := range bs {
		if b.Disabled {
			t.Errorf("Branch button %d after the failed branch is disabled: %+v", i, b)
		}
	}

	if got := len(trpcRequestsFor(f.stub, "topic.forkTopic")); got != 1 {
		t.Errorf("topic.forkTopic requests = %d, want 1 (no retry of a 500)", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests = %d, want 1 (no reload on a failed fork)", got)
	}
	if got := len(trpcRequestsFor(f.stub, "message.getMessages")); got != 1 {
		t.Errorf("message.getMessages requests = %d, want 1 (the source's only)", got)
	}
	if got := f.stub.Topics("agt-1"); len(got) != 1 || got[0].Id != "t-1" {
		t.Errorf("server topics after the failed branch = %+v, want only t-1", got)
	}
	if got := f.stub.Messages("t-1"); len(got) != 2 {
		t.Errorf("server messages after the failed branch = %+v, want the two unchanged", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatBranch401RefreshesAndRetries checks the shell path of a 401 on
// topic.forkTopic: the first call is refused, the auth service refreshes the
// token once, and the retried call opens the forked conversation; the reload
// and message load then run with the refreshed token.
func TestShellChatBranch401RefreshesAndRetries(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.RequireForkTopicToken(sessiontest.NewAccessToken)
	})
	openSavedTopic(t, f)
	clickMessageButtonNamed(t, f.tt, "Branch", 1)
	eventually(t, f.tt, "the forked conversation after the token refresh", func() bool {
		st := f.sh.hist.State()
		return st.SelectedTopicId == "t-fork-1" && st.MessagesStatus == history.Ready &&
			len(f.sh.chatMessages.Peek()) == 2
	})
	reqs := trpcRequestsFor(f.stub, "topic.forkTopic")
	if len(reqs) != 2 {
		t.Fatalf("topic.forkTopic requests = %d, want 2 (401 then retry)", len(reqs))
	}
	if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
		reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("fork Authorization headers = %q then %q, want the stored then the refreshed token",
			reqs[0].Authorization, reqs[1].Authorization)
	}
	for i, req := range reqs {
		if req.Method != "POST" || req.Path != "/trpc/lambda/topic.forkTopic" {
			t.Errorf("fork request %d = %s %s, want POST /trpc/lambda/topic.forkTopic", i, req.Method, req.Path)
		}
		var envelope map[string]json.RawMessage
		if err := json.Unmarshal(req.Body, &envelope); err != nil {
			t.Fatalf("fork request %d body is not JSON: %v (body %s)", i, err, req.Body)
		}
		if raw, ok := envelope["json"]; !ok || len(raw) == 0 || string(raw) == "null" {
			t.Errorf("fork request %d body has no superjson json payload: %s", i, req.Body)
		}
		input := trpcInput(t, req.Input)
		if input["id"] != "t-1" || input["messageId"] != "m-2" || len(input) != 2 {
			t.Errorf("fork request %d input = %v, want the same {id: t-1, messageId: m-2} retried", i, input)
		}
	}
	forms := f.stub.TokenForms()
	if len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token forms = %v, want one refresh_token grant", forms)
	}
	topicsReqs := trpcRequestsFor(f.stub, "topic.getTopics")
	if len(topicsReqs) != 2 {
		t.Fatalf("topic.getTopics requests = %d, want 2 (the open load and the branch's reload)", len(topicsReqs))
	}
	if topicsReqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("reload Authorization = %q, want the refreshed token %s",
			topicsReqs[1].Authorization, sessiontest.NewAccessToken)
	}
	for _, text := range f.tt.Texts() {
		if strings.Contains(text, sessiontest.AccessToken) || strings.Contains(text, sessiontest.NewAccessToken) {
			t.Errorf("the window shows a token: %q", text)
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
