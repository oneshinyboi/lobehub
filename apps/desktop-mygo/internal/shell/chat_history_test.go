package shell

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// trpcRequestsFor returns the recorded lambda tRPC requests for procedure, in
// order.
func trpcRequestsFor(stub *sessiontest.Server, procedure string) []sessiontest.TRPCRequest {
	var out []sessiontest.TRPCRequest
	for _, r := range stub.TRPCRequests() {
		if r.Procedure == procedure {
			out = append(out, r)
		}
	}
	return out
}

// waitTopicRequests waits until the stub has recorded want topic.getTopics
// requests: opening a chat and the reloads a save or a clear triggers send
// the request from a background goroutine, so a count sampled the minute a
// UI state holds can still be one short.
func waitTopicRequests(t *testing.T, f *sessionFixture, want int) {
	t.Helper()
	eventually(t, f.tt, fmt.Sprintf("%d topic.getTopics requests", want), func() bool {
		return len(trpcRequestsFor(f.stub, "topic.getTopics")) == want
	})
}

// trpcInput decodes a recorded tRPC request's superjson input payload.
func trpcInput(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	if len(raw) == 0 {
		t.Fatalf("tRPC request has no decoded input")
	}
	var input map[string]any
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatalf("decode tRPC input %s: %v", raw, err)
	}
	return input
}

// TestShellChatConversationsLoadingAndReady checks the conversations column
// when an agent's chat opens: the heading, "Loading conversations…" while
// the request is held, then the agent's topics in server order (title,
// "Untitled" when empty), and the request's path, Authorization header and
// {agentId, pageSize: 50} input.
func TestShellChatConversationsLoadingAndReady(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-b", Title: strptr("Planning")},
			sessiontest.Topic{Id: "t-a", Title: strptr("Notes")},
			sessiontest.Topic{Id: "t-c"},
		)
		s.HoldTopics()
	})
	openChat(t, f, "Researcher")

	if !f.tt.HasExactText("Topics") {
		t.Errorf("Topics heading missing; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Loading conversations…") {
		t.Errorf("Loading conversations… missing while loading; texts %q", f.tt.Texts())
	}
	if hasEmptyTopicsRow(f.tt) {
		t.Errorf("the empty-state Start new topic row shown while loading; texts %q", f.tt.Texts())
	}
	for _, unwanted := range []string{"Planning", "Notes", "Untitled"} {
		if f.tt.HasText(unwanted) {
			t.Errorf("%q shown while loading; texts %q", unwanted, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("Retry"); ok {
		t.Errorf("Retry shown while loading; texts %q", f.tt.Texts())
	}

	f.stub.ReleaseTopics()
	eventually(t, f.tt, "the conversations to load", func() bool {
		return f.tt.HasExactText("Planning") && f.tt.HasExactText("Notes") && f.tt.HasExactText("Untitled")
	})
	want := []string{"Planning", "Notes", "Untitled"}
	if got := shown(f.tt.Texts(), want); !slices.Equal(got, want) {
		t.Errorf("conversations %q, want %q in server order; texts %q", got, want, f.tt.Texts())
	}
	for _, unwanted := range []string{"Loading conversations…"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q shown with the conversations listed; texts %q", unwanted, f.tt.Texts())
		}
	}
	if hasEmptyTopicsRow(f.tt) {
		t.Errorf("the empty-state Start new topic row shown with the conversations listed; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.Find("Retry"); ok {
		t.Errorf("Retry shown with the conversations listed; texts %q", f.tt.Texts())
	}

	// The conversations column sits left of the message list.
	convBox, ok := f.tt.Find("Topics")
	if !ok {
		t.Fatalf("no box for Topics; texts %q", f.tt.Texts())
	}
	list, ok := f.tt.AccessByRole(ui.RoleList, "Messages")
	if !ok {
		t.Fatalf("Messages list missing; access %+v", f.tt.AccessAll())
	}
	if convBox.X >= list.Bounds.X {
		t.Errorf("Topics at x=%v is not left of the message list at x=%v", convBox.X, list.Bounds.X)
	}

	reqs := trpcRequestsFor(f.stub, "topic.getTopics")
	if len(reqs) != 1 {
		t.Fatalf("topic.getTopics requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "GET" {
		t.Errorf("method = %q, want GET", req.Method)
	}
	if req.Path != "/trpc/lambda/topic.getTopics" {
		t.Errorf("path = %q, want /trpc/lambda/topic.getTopics", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	input := trpcInput(t, req.Input)
	if input["agentId"] != "agt-1" {
		t.Errorf("input agentId = %v, want agt-1", input["agentId"])
	}
	if input["pageSize"] != float64(50) {
		t.Errorf("input pageSize = %v, want 50", input["pageSize"])
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatConversationsEmpty checks the empty conversations state:
// LobeHub's EmptyNavItem — a Start new topic row in place of the list.
func TestShellChatConversationsEmpty(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the empty conversations state", func() bool {
		return hasEmptyTopicsRow(f.tt) && !f.tt.HasText("Loading conversations…")
	})
	row, _ := emptyTopicsRow(f.tt)
	if row.Disabled {
		t.Errorf("empty-state Start new topic row disabled with nothing loading: %+v", row)
	}
	if err := f.tt.Click("Start new topic"); err != nil {
		t.Errorf("click the empty-state Start new topic row: %v", err)
	}
	f.tt.Frame()
	if got := f.sh.chatTopicId.Peek(); got != "" {
		t.Errorf("chatTopicId after the empty-state Start new topic row = %q, want empty (new chat)", got)
	}
	if !f.tt.HasExactText("Topics") {
		t.Errorf("Topics heading missing; texts %q", f.tt.Texts())
	}
	for _, unwanted := range []string{"Loading conversations…", "Untitled"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q shown for the empty state; texts %q", unwanted, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("Retry"); ok {
		t.Errorf("Retry shown for the empty state; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatConversationsErrorRetry checks that a failed topic.getTopics
// shows the error line and Retry, and that Retry reloads the topics.
func TestShellChatConversationsErrorRetry(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.FailTopics(500, "the topic store is down")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations error state", func() bool {
		return f.tt.HasText("Could not load conversations")
	})
	for _, want := range []string{"Could not load conversations", "HTTP 500", "the topic store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("Retry"); !ok {
		t.Errorf("Retry button missing on the error state; texts %q", f.tt.Texts())
	}
	for _, unwanted := range []string{"Loading conversations…", "First chat"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q shown on the error state; texts %q", unwanted, f.tt.Texts())
		}
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requested %d times, want 1", got)
	}

	f.stub.FailTopics(0, "")
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the conversations after Retry", func() bool {
		return f.tt.HasExactText("First chat")
	})
	if f.tt.HasText("Could not load conversations") || f.tt.HasExactText("Loading conversations…") {
		t.Errorf("error or loading text still shown after Retry; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requested %d times, want 2 (Retry reloads it)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatSelectTopicShowsMessagesWithComposer checks selecting a
// conversation: message.getMessages loads its messages into the message
// list (user plain, assistant Markdown, server order), the header shows the
// topic title ("Untitled" when empty), the normal composer (Message field,
// model chip, Send) shows enabled under them with New chat, and New chat
// returns to the empty composer.
func TestShellChatSelectTopicShowsMessagesWithComposer(t *testing.T) {
	userText := "**plain user**"
	assistantText := "Answer with **bold** text"
	secondText := "Second line"
	untitledReply := "Untitled reply"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2"},
		)
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: &userText},
			sessiontest.Message{Id: "m-2", Role: "tool", Content: strptr("tool output")},
			sessiontest.Message{Id: "m-3", Role: "assistant", Content: &assistantText},
			sessiontest.Message{Id: "m-4", Role: "assistant", Content: &secondText},
		)
		s.SetMessages("t-2", sessiontest.Message{Id: "m-10", Role: "assistant", Content: &untitledReply})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Untitled")
	})

	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the topic's messages", func() bool {
		return f.tt.HasText("bold") && f.tt.HasText("Second line")
	})
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings %q, want [First chat] (the topic title)", hs)
	}
	if !f.tt.HasExactText(userText) {
		t.Errorf("user message not shown plain; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("**bold**") {
		t.Errorf("assistant markdown shown raw; texts %q", f.tt.Texts())
	}
	if !f.tt.HasText("bold") {
		t.Errorf("assistant markdown missing; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("tool output") {
		t.Errorf("non user/assistant message shown; texts %q", f.tt.Texts())
	}
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 3 {
		t.Fatalf("messages = %d, want 3 (user and assistant only)", len(ms))
	}
	wantMsgs := []struct {
		mine bool
		text string
	}{
		{true, userText},
		{false, assistantText},
		{false, secondText},
	}
	for i, m := range ms {
		if m.mine != wantMsgs[i].mine || m.text.Peek() != wantMsgs[i].text {
			t.Errorf("message %d = mine %v text %q, want %+v", i, m.mine, m.text.Peek(), wantMsgs[i])
		}
	}

	// The normal composer shows under the loaded messages, enabled, with
	// the model chip and New chat, and no placeholder Add context field;
	// the old note is gone.
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message composer missing in the selected conversation; texts %q", f.tt.Texts())
	}
	if msg.Disabled {
		t.Errorf("Message composer disabled after the messages loaded: %+v", msg)
	}
	if f.tt.HasText("Add context") {
		t.Errorf("Add context text shown in the selected conversation; texts %q", f.tt.Texts())
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Context"); ok {
		t.Errorf("Context token field shown in the selected conversation: %+v; want it removed", field)
	}
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Send in the selected conversation = %+v (present %v), want present and disabled (empty text)", send, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Model"); !ok {
		t.Errorf("Model chip missing in the selected conversation; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("start a new chat to write") {
		t.Errorf("read-only history note still shown in the selected conversation; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New chat"); !ok {
		t.Errorf("New chat button missing; texts %q", f.tt.Texts())
	}

	reqs := trpcRequestsFor(f.stub, "message.getMessages")
	if len(reqs) != 1 {
		t.Fatalf("message.getMessages requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "GET" || req.Path != "/trpc/lambda/message.getMessages" {
		t.Errorf("message.getMessages = %s %s, want GET /trpc/lambda/message.getMessages", req.Method, req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	input := trpcInput(t, req.Input)
	if input["topicId"] != "t-1" || input["agentId"] != "agt-1" {
		t.Errorf("message.getMessages input = %v, want topicId t-1 and agentId agt-1", input)
	}

	// A topic with an empty title shows and heads as "Untitled".
	if err := f.tt.Click("Untitled"); err != nil {
		t.Fatalf("click Untitled: %v", err)
	}
	eventually(t, f.tt, "the untitled topic's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Untitled" && f.tt.HasText(untitledReply)
	})

	// New chat returns to the normal F-052 composer with an empty message
	// list, keeping the conversations.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Researcher" {
		t.Errorf("headings %q after New chat, want [Researcher]", hs)
	}
	msg, ok = f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message composer missing after New chat; texts %q", f.tt.Texts())
	}
	if msg.Disabled {
		t.Errorf("Message composer disabled in a new chat: %+v", msg)
	}
	if msg.Value != "" {
		t.Errorf("composer value after New chat = %q, want empty", msg.Value)
	}
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Send after New chat = %+v, want present and disabled", send)
	}
	if ms := f.sh.chatMessages.Peek(); len(ms) != 0 {
		t.Errorf("messages after New chat = %d, want 0", len(ms))
	}
	for _, unwanted := range []string{
		"Second line",
		untitledReply,
	} {
		if f.tt.HasText(unwanted) {
			t.Errorf("%q shown after New chat; texts %q", unwanted, f.tt.Texts())
		}
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "New chat"); ok {
		t.Errorf("New chat button shown in a new chat; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("First chat") || !f.tt.HasExactText("Untitled") {
		t.Errorf("conversations missing after New chat; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatHistorySignOutClears checks that signing out clears the
// loaded conversations and messages, and that signing in again reloads the
// agent's conversations when its chat opens.
func TestShellChatHistorySignOutClears(t *testing.T) {
	answer := "Saved answer"
	f := newSignInFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: &answer})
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
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the selected topic's messages", func() bool { return f.tt.HasText("Saved answer") })
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Fatalf("headings %q, want [First chat] with the topic selected", hs)
	}

	// Signing out clears the conversations and the loaded messages.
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
	st := f.sh.hist.State()
	if st.TopicsStatus != history.Idle || st.MessagesStatus != history.Idle ||
		len(st.Topics) != 0 || len(st.Messages) != 0 || st.SelectedTopicId != "" {
		t.Errorf("history state after Sign out = %+v, want cleared", st)
	}
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents after Sign out: %v", err)
	}
	f.tt.Frame()
	if !f.tt.HasExactText("Agents placeholder") {
		t.Errorf("Agents placeholder missing after Sign out; texts %q", f.tt.Texts())
	}
	for _, unwanted := range []string{
		"First chat",
		"Saved answer",
		"Topics",
	} {
		if f.tt.HasText(unwanted) {
			t.Errorf("%q shown after Sign out; texts %q", unwanted, f.tt.Texts())
		}
	}

	// Signing in again loads the conversations when the agent opens.
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings again: %v", err)
	}
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in again: %v", err)
	}
	eventually(t, f.tt, "signed in again", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents after signing in again: %v", err)
	}
	eventually(t, f.tt, "the agents again", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher again: %v", err)
	}
	eventually(t, f.tt, "the conversations again", func() bool { return f.tt.HasExactText("First chat") })
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopics401RefreshesAndRetries checks the shell path of a 401
// on topic.getTopics: the first call is refused, the auth service refreshes
// the token once, and the retried call shows the conversations with the
// refreshed token.
func TestShellChatTopics401RefreshesAndRetries(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.RequireTopicsToken(sessiontest.NewAccessToken)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations after the token refresh", func() bool {
		return f.tt.HasExactText("First chat")
	})
	reqs := trpcRequestsFor(f.stub, "topic.getTopics")
	if len(reqs) != 2 {
		t.Fatalf("topic.getTopics requests = %d, want 2 (401 then retry)", len(reqs))
	}
	if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
		reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("Authorization headers = %q then %q, want the stored then the refreshed token",
			reqs[0].Authorization, reqs[1].Authorization)
	}
	if forms := f.stub.TokenForms(); len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token endpoint calls = %v, want one refresh_token grant", forms)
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
