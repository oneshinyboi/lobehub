package shell

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestHomeGreetingText checks the Home heading for every part of the day and
// for a user with and without a name, as LobeHub's greeting picks it:
// evening before 6, morning before 12, afternoon before 18, evening after.
func TestHomeGreetingText(t *testing.T) {
	tests := []struct {
		hour int
		name string
		want string
	}{
		{hour: 0, name: "", want: "Good evening."},
		{hour: 5, name: "", want: "Good evening."},
		{hour: 6, name: "", want: "Good morning."},
		{hour: 9, name: "Diamond", want: "Good morning, Diamond."},
		{hour: 11, name: "  Diamond  ", want: "Good morning, Diamond."},
		{hour: 12, name: "", want: "Good afternoon."},
		{hour: 17, name: "Diamond", want: "Good afternoon, Diamond."},
		{hour: 18, name: "", want: "Good evening."},
		{hour: 23, name: "Diamond", want: "Good evening, Diamond."},
	}
	for _, tc := range tests {
		if got := homeGreetingText(tc.hour, tc.name); got != tc.want {
			t.Errorf("homeGreetingText(%d, %q) = %q, want %q", tc.hour, tc.name, got, tc.want)
		}
	}
}

// TestShellHomeShowsHomeSurface checks the signed-out Home surface in the
// Home section: the guest greeting heading, the prompt field with its
// placeholder and disabled Send, the starter suggestions, and no Home
// placeholder any more.
func TestShellHomeShowsHomeSurface(t *testing.T) {
	tt := newTester(t)
	assertHomeSection(t, tt)

	field, ok := tt.AccessByRole(ui.RoleTextField, "Prompt")
	if !ok {
		t.Fatalf("Home prompt field missing; texts %q", tt.Texts())
	}
	if !field.Multiline {
		t.Errorf("Home prompt field is not a multiline text area: %+v", field)
	}
	if field.Placeholder != homePlaceholder {
		t.Errorf("Home prompt placeholder = %q, want %q", field.Placeholder, homePlaceholder)
	}
	send, ok := tt.AccessByRole(ui.RoleButton, "Send")
	if !ok {
		t.Fatalf("Home Send button missing; texts %q", tt.Texts())
	}
	if !send.Disabled {
		t.Errorf("Home Send enabled with an empty prompt: %+v", send)
	}
	for _, want := range []string{
		homeEmptyTitle, homeEmptySubtitle,
		"Summarize something", "Turn rough notes into a concise summary",
		"Make a plan", "Break an outcome into clear next steps",
		"Research a topic", "Explore a topic and organize the findings",
	} {
		if !tt.HasExactText(want) {
			t.Errorf("Home starter text %q missing; texts %q", want, tt.Texts())
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Home agent"); ok {
		t.Errorf("Home agent selector shown while signed out; texts %q", tt.Texts())
	}

	// Signed out, typing a prompt leaves Send disabled: there is no agent to
	// send it to.
	if err := tt.Click("Prompt"); err != nil {
		t.Fatalf("focus the Home prompt: %v", err)
	}
	tt.Type("Hello home")
	if send, ok := tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Home Send while signed out = %+v (present %v), want disabled", send, ok)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellHomeStarterFillsPrompt checks that clicking a starter suggestion
// puts its prompt in the Home composer and gives the composer the focus,
// without sending anything.
func TestShellHomeStarterFillsPrompt(t *testing.T) {
	tt := newTester(t)
	if err := tt.Click("Make a plan"); err != nil {
		t.Fatalf("click the Make a plan starter: %v", err)
	}
	field, ok := tt.AccessByRole(ui.RoleTextField, "Prompt")
	if !ok || field.Value != "Help me create a practical plan for:" {
		t.Fatalf("Home prompt after the starter = %q (present %v), want the starter's prompt", field.Value, ok)
	}
	if !tt.Focused("Prompt") {
		t.Errorf("Home prompt does not hold the focus after the starter filled it")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellHomeSignedInGreetsUser checks the signed-in Home surface: the
// greeting names the user from GET /api/v1/users/me, the Home agent selector
// shows the loaded agent, and a prompt enables Send.
func TestShellHomeSignedInGreetsUser(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetUser(sessiontest.User{FullName: "Diamond"})
	})
	want := homeGreetingText(time.Now().Hour(), "Diamond")
	eventually(t, f.tt, "the Home greeting with the user's name", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == want
	})
	eventually(t, f.tt, "the Home agent selector", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Home agent")
		return ok
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Home agent"); !ok {
		t.Fatalf("Home agent selector missing while signed in; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Researcher") {
		t.Errorf("Home agent selector does not show the loaded agent; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Prompt"); err != nil {
		t.Fatalf("focus the Home prompt: %v", err)
	}
	f.tt.Type("Hello")
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || send.Disabled {
		t.Errorf("Home Send = %+v (present %v) with a prompt and a configured agent, want enabled", send, ok)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellHomeSignedOutThenSignedIn checks the signed-out and signed-in Home
// states through the sign-in flow: signed out the greeting is the guest one
// with no agent selector; after signing in the greeting names the user (the
// username when there is no full name) and the Home agent selector shows the
// loaded agent.
func TestShellHomeSignedOutThenSignedIn(t *testing.T) {
	f := newSignInFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetUser(sessiontest.User{Username: "diamond"})
	})
	assertHomeSection(t, f.tt)
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Home agent"); ok {
		t.Errorf("Home agent selector shown while signed out; texts %q", f.tt.Texts())
	}

	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	eventually(t, f.tt, "signed in", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	if err := f.tt.Click("Home"); err != nil {
		t.Fatalf("click Home: %v", err)
	}
	f.tt.Frame()

	want := homeGreetingText(time.Now().Hour(), "diamond")
	eventually(t, f.tt, "the signed-in Home greeting", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == want
	})
	eventually(t, f.tt, "the Home agent selector after sign-in", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Home agent")
		return ok
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellHomeSignOutReturnsToGuest checks that signing out returns the Home
// surface to its signed-out state: the guest greeting, no agent selector and
// a disabled Send.
func TestShellHomeSignOutReturnsToGuest(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetUser(sessiontest.User{FullName: "Diamond"})
	})
	eventually(t, f.tt, "the signed-in Home greeting", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == homeGreetingText(time.Now().Hour(), "Diamond")
	})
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
	if err := f.tt.Click("Home"); err != nil {
		t.Fatalf("click Home after Sign out: %v", err)
	}
	f.tt.Frame()
	assertHomeSection(t, f.tt)
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Home agent"); ok {
		t.Errorf("Home agent selector still shown after Sign out; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Prompt"); err != nil {
		t.Fatalf("focus the Home prompt: %v", err)
	}
	f.tt.Type("Back home")
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Home Send after Sign out = %+v (present %v), want disabled", send, ok)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellHomeProfileFailureKeepsGreeting checks that a failed user profile
// request leaves the signed-in greeting without a name and keeps the rest of
// the Home surface working.
func TestShellHomeProfileFailureKeepsGreeting(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.FailUserMe(500, "the profile store is down")
	})
	eventually(t, f.tt, "the Home agent selector", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Home agent")
		return ok
	})
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != guestHomeHeading() {
		t.Errorf("headings %q with the profile request failed, want the name-less greeting %q", hs, guestHomeHeading())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellHomeSendStartsChat checks that sending a prompt from the Home
// composer opens a chat with that prompt the way the chat composer does: the
// Agents section shows the agent's new conversation with the user's message,
// the request carries it, the first send creates the conversation on the
// server and saves the user and assistant messages, the reply streams in, and
// Back returns to the Home surface while Forward returns to the conversation.
func TestShellHomeSendStartsChat(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Here is the answer.")
	})
	eventually(t, f.tt, "the Home agent selector", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Home agent")
		return ok
	})
	if err := f.tt.Click("Prompt"); err != nil {
		t.Fatalf("focus the Home prompt: %v", err)
	}
	f.tt.Type("Plan my week")
	send, ok := f.tt.AccessByRole(ui.RoleButton, "Send")
	if !ok || send.Disabled {
		t.Fatalf("Home Send = %+v (present %v) with a prompt and a configured agent, want enabled", send, ok)
	}
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Home Send: %v", err)
	}

	eventually(t, f.tt, "the chat the Home prompt opened", func() bool {
		return f.sh.chatOpen.Peek() && f.sh.chatAgentId == "agt-1" &&
			activeTabTopic(f.sh) == "t-new-1" &&
			f.tt.HasText("Here is the answer.") && !f.sh.chatStreaming.Peek()
	})

	// The chat view is the Agents section with the conversation open, its
	// sidebar the agent's own sidebar.
	assertAgentSidebar(t, f.tt)
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Researcher" {
		t.Errorf("headings %q, want [Researcher] with the chat open", hs)
	}
	if !f.tt.HasExactText("Plan my week") {
		t.Errorf("the Home prompt is not shown as the user message; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt"); ok {
		t.Errorf("the Home prompt field is still shown in the chat view; texts %q", f.tt.Texts())
	}
	if f.sh.homeInput.Peek() != "" {
		t.Errorf("Home prompt after send = %q, want empty", f.sh.homeInput.Peek())
	}
	if hs := chatTabNames(f.tt); !slices.Equal(hs, []string{"Plan my week · Researcher"}) {
		t.Errorf("chat tabs after the Home send = %q, want the conversation tab titled from the prompt and the agent", hs)
	}

	// The request carried the prompt after the agent's SystemRole.
	bodies := sentBodies(t, f.stub)
	if len(bodies) != 1 {
		t.Fatalf("chat requests = %d, want 1", len(bodies))
	}
	wantMessages := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Plan my week"},
	}
	if !slices.Equal(bodies[0].Messages, wantMessages) {
		t.Errorf("messages = %+v, want %+v", bodies[0].Messages, wantMessages)
	}

	// The first send created the conversation and saved both messages.
	calls := saveCalls(f.stub)
	if len(calls) != 3 {
		t.Fatalf("save calls = %d, want 3 (topic.createTopic and two message.createMessage)", len(calls))
	}
	if calls[0].Procedure != "topic.createTopic" ||
		calls[1].Procedure != "message.createMessage" || calls[2].Procedure != "message.createMessage" {
		t.Fatalf("save call sequence = %q, %q, %q", calls[0].Procedure, calls[1].Procedure, calls[2].Procedure)
	}
	requireInput(t, "topic.createTopic", trpcInput(t, calls[0].Input), map[string]any{
		"title":    "Plan my week",
		"agentId":  "agt-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	inputs := createMessageInputs(t, f.stub)
	requireInput(t, "message.createMessage (user)", inputs[0], map[string]any{
		"role":     "user",
		"content":  "Plan my week",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "message.createMessage (assistant)", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "Here is the answer.",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})

	// Back leaves the conversation for the Home surface; Forward returns to
	// the conversation with its messages.
	clickChromeButton(t, f.tt, "Back")
	f.tt.Frame()
	assertHomeSection(t, f.tt)
	eventually(t, f.tt, "the Home agent selector after Back", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Home agent")
		return ok
	})
	if got := f.sh.WindowTitle(); got != "Home · "+Brand {
		t.Errorf("window title on Home after Back = %q, want %q", got, "Home · "+Brand)
	}
	clickChromeButton(t, f.tt, "Forward")
	eventually(t, f.tt, "the conversation after Forward", func() bool {
		return f.tt.HasExactText("Plan my week") && f.tt.HasText("Here is the answer.")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellHomePickAgentSendsToIt checks the Home agent selector: opening it
// lists the loaded agents, picking another one makes it the Home agent, and
// Enter in the Home composer sends the prompt to that agent's chat.
func TestShellHomePickAgentSendsToIt(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""),
			chatAgent("agt-2", "Writer", "openai", "gpt-4o", ""),
		)
		s.SetChatChunks("Writer's reply.")
	})
	eventually(t, f.tt, "the Home agent selector", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Home agent")
		return ok
	})
	if err := f.tt.Click("Home agent"); err != nil {
		t.Fatalf("open the Home agent selector: %v", err)
	}
	f.tt.Frame()
	panel, ok := f.tt.AccessByRole(ui.RoleList, "Agents")
	if !ok {
		t.Fatalf("Home agent selector popup missing; texts %q", f.tt.Texts())
	}
	if panel.Bounds.W <= 0 || panel.Bounds.H <= 0 {
		t.Errorf("Home agent selector popup has no box: %+v", panel.Bounds)
	}
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("pick Writer in the Home agent selector: %v", err)
	}
	f.tt.Frame()
	if got := f.sh.homeAgentID.Peek(); got != "agt-2" {
		t.Errorf("Home agent after picking Writer = %q, want agt-2", got)
	}

	// Enter in the Home composer sends to Writer's chat.
	if err := f.tt.Click("Prompt"); err != nil {
		t.Fatalf("focus the Home prompt: %v", err)
	}
	f.tt.Type("Draft for the writer")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "Writer's chat with the reply", func() bool {
		return f.sh.chatOpen.Peek() && f.sh.chatAgentId == "agt-2" &&
			f.tt.HasText("Writer's reply.") && !f.sh.chatStreaming.Peek()
	})
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Writer" {
		t.Errorf("headings %q, want [Writer] with Writer's chat open", hs)
	}
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) == 0 {
		t.Fatalf("no message.createMessage requests recorded")
	}
	requireInput(t, "topic.createTopic", trpcInput(t, trpcRequestsFor(f.stub, "topic.createTopic")[0].Input), map[string]any{
		"title":    "Draft for the writer",
		"agentId":  "agt-2",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellHomeSendFreshAfterSavedTopic checks that a Home send after opening
// one of the agent's saved conversations starts a fresh conversation: the
// saved conversation's messages do not come back into the chat, the prompt's
// user message and reply show, and the save creates a new conversation for
// the prompt instead of writing into the old one.
func TestShellHomeSendFreshAfterSavedTopic(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-old", Title: strptr("Saved chat")})
		s.SetMessages("t-old", sessiontest.Message{Id: "m-old", Role: "assistant", Content: strptr("Old answer")})
		s.SetChatChunks("Fresh answer.")
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Saved chat")
	clickConversationRow(t, f.tt, "Saved chat")
	eventually(t, f.tt, "the saved conversation's messages", func() bool {
		return f.tt.HasText("Old answer")
	})

	// Back to where the agent was opened from (the Agents directory) and
	// then to Home, where the prompt field is: the agent sidebar's Back
	// button goes to the origin page, and the global sidebar's Home row
	// shows the Home section.
	clickAgentSidebarBack(t, f.tt)
	eventually(t, f.tt, "the Agents directory after Back", func() bool {
		return f.sh.chatOpen != nil && !f.sh.chatOpen.Peek()
	})
	if err := f.tt.Click("Home"); err != nil {
		t.Fatalf("click Home: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the Home prompt field", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt")
		return ok
	})
	if err := f.tt.Click("Prompt"); err != nil {
		t.Fatalf("focus the Home prompt: %v", err)
	}
	f.tt.Type("New question")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Home Send: %v", err)
	}
	eventually(t, f.tt, "the fresh conversation's reply and saves", func() bool {
		return f.sh.chatOpen.Peek() && f.tt.HasText("Fresh answer.") && !f.sh.chatStreaming.Peek() &&
			len(saveCalls(f.stub)) == 3
	})

	assertAgentSidebar(t, f.tt)
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Researcher" {
		t.Errorf("headings %q, want [Researcher] with the fresh chat open", hs)
	}
	if !f.tt.HasExactText("New question") {
		t.Errorf("the Home prompt is not shown as the user message; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Old answer") {
		t.Errorf("the saved conversation's message shown in the fresh chat; texts %q", f.tt.Texts())
	}
	if got := activeTabTopic(f.sh); got != "t-new-1" {
		t.Errorf("active chat tab after the Home send = %q, want the created conversation t-new-1", got)
	}
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 2 {
		t.Fatalf("message.createMessage requests = %d, want 2", len(inputs))
	}
	requireInput(t, "message.createMessage (user)", inputs[0], map[string]any{
		"role":     "user",
		"content":  "New question",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	requireInput(t, "message.createMessage (assistant)", inputs[1], map[string]any{
		"role":     "assistant",
		"content":  "Fresh answer.",
		"agentId":  "agt-1",
		"topicId":  "t-new-1",
		"model":    "gpt-4o",
		"provider": "openai",
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellHomeNoModelKeepsSendDisabled checks the Home composer for a home
// agent without a provider or model: the card notes "No model configured",
// Send stays disabled with a prompt typed, and Enter sends nothing.
func TestShellHomeNoModelKeepsSendDisabled(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "", "", ""))
	})
	eventually(t, f.tt, "the Home agent selector", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Home agent")
		return ok
	})
	if !f.tt.HasExactText("No model configured") {
		t.Errorf("No model configured note missing; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Prompt"); err != nil {
		t.Fatalf("focus the Home prompt: %v", err)
	}
	f.tt.Type("Hello")
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Home Send for an agent with no model = %+v (present %v), want disabled", send, ok)
	}
	f.tt.Key(0, ui.KeyEnter)
	f.tt.Frame()
	if got := len(f.stub.ChatRequests()); got != 0 {
		t.Errorf("chat requests = %d, want 0 for an agent with no model", got)
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt"); !ok || field.Value != "Hello" {
		t.Errorf("Home prompt after Enter = %q (present %v), want the text kept", field.Value, ok)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
