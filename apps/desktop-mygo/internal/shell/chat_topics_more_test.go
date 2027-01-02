package shell

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// manyChatTopics returns count conversations for an agent, numbered from 1:
// ids t-1, t-2, … titled "Chat 1", "Chat 2", …
func manyChatTopics(count int) []sessiontest.Topic {
	topics := make([]sessiontest.Topic, 0, count)
	for i := 1; i <= count; i++ {
		topics = append(topics, sessiontest.Topic{
			Id:    fmt.Sprintf("t-%d", i),
			Title: strptr(fmt.Sprintf("Chat %d", i)),
		})
	}
	return topics
}

// conversationsScrollView returns the Conversations column's scroll view: the
// window's left-most scroll region.
func conversationsScrollView(tt *ui.Tester) (ui.AccessInfo, bool) {
	var found ui.AccessInfo
	ok := false
	for _, a := range tt.AccessAll() {
		if a.Role != ui.RoleScroll {
			continue
		}
		if !ok || a.Bounds.X < found.Bounds.X {
			found, ok = a, true
		}
	}
	return found, ok
}

// scrollConversationsToEnd scrolls the Conversations column's list to its
// end, where the Show more button sits under the loaded conversations.
func scrollConversationsToEnd(t *testing.T, tt *ui.Tester) {
	t.Helper()
	sv, ok := conversationsScrollView(tt)
	if !ok {
		t.Fatalf("the Conversations column has no scroll view; texts %q", tt.Texts())
	}
	for range 4 {
		tt.Scroll(sv.Bounds.Center(), 0, 5000)
	}
}

// TestShellChatShowMoreHiddenWhenAllLoaded checks that the conversations
// column shows no Show more button when the first topic.getTopics page
// carries every conversation: len(Topics) is TopicsTotal.
func TestShellChatShowMoreHiddenWhenAllLoaded(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	if got := len(buttonsNamed(f.tt, "Show more")); got != 0 {
		t.Errorf("Show more buttons with every conversation loaded = %d, want 0; texts %q", got, f.tt.Texts())
	}
	if st := f.sh.hist.State(); st.TopicsTotal != 2 || len(st.Topics) != 2 {
		t.Errorf("history = %d of %d, want 2 of 2", len(st.Topics), st.TopicsTotal)
	}
}

// TestShellChatShowMoreShownByTotalAndAppends checks the Show more button:
// when topic.getTopics reports more conversations (total 60) than its first
// page holds (50), the conversations column shows Show more; scrolling the
// list to its end and clicking it requests the next page ({agentId, pageSize:
// 50, current: 1}), appends the rows in server order and hides the button
// once every conversation is loaded.
func TestShellChatShowMoreShownByTotalAndAppends(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", manyChatTopics(60)...)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the first page", func() bool {
		return f.tt.HasExactText("Chat 1") && f.tt.HasExactText("Chat 50")
	})
	if f.tt.HasExactText("Chat 51") {
		t.Errorf("Chat 51 shown before loading the next page; texts %q", f.tt.Texts())
	}
	mores := buttonsNamed(f.tt, "Show more")
	if len(mores) != 1 {
		t.Fatalf("Show more buttons = %d, want 1 (60 conversations, 50 loaded)", len(mores))
	}
	if mores[0].Disabled {
		t.Errorf("Show more button disabled before clicking: %+v", mores[0])
	}
	st := f.sh.hist.State()
	if len(st.Topics) != 50 || st.TopicsTotal != 60 {
		t.Fatalf("history after the first load = %d of %d, want 50 of 60", len(st.Topics), st.TopicsTotal)
	}
	reqs := trpcRequestsFor(f.stub, "topic.getTopics")
	if len(reqs) != 1 {
		t.Fatalf("topic.getTopics requests = %d, want 1", len(reqs))
	}
	input := trpcInput(t, reqs[0].Input)
	if input["agentId"] != "agt-1" || input["pageSize"] != float64(50) || input["current"] != float64(0) {
		t.Errorf("first request input = %v, want {agentId: agt-1, pageSize: 50, current: 0}", input)
	}

	scrollConversationsToEnd(t, f.tt)
	clickButtonNamed(t, f.tt, "Show more", 0)
	eventually(t, f.tt, "the next page appended and the button gone", func() bool {
		return f.tt.HasExactText("Chat 60") && len(buttonsNamed(f.tt, "Show more")) == 0
	})
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requests after Show more = %d, want 2", got)
	}
	next := trpcRequestsFor(f.stub, "topic.getTopics")[1]
	if next.Method != "GET" {
		t.Errorf("next page method = %q, want GET", next.Method)
	}
	if next.Path != "/trpc/lambda/topic.getTopics" {
		t.Errorf("next page path = %q, want /trpc/lambda/topic.getTopics", next.Path)
	}
	if next.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("next page Authorization = %q, want Bearer %s", next.Authorization, sessiontest.AccessToken)
	}
	nextInput := trpcInput(t, next.Input)
	if nextInput["agentId"] != "agt-1" || nextInput["pageSize"] != float64(50) ||
		nextInput["current"] != float64(1) {
		t.Errorf("next page input = %v, want {agentId: agt-1, pageSize: 50, current: 1}", nextInput)
	}
	if len(nextInput) != 3 {
		t.Errorf("next page input = %v, want only agentId, pageSize and current", nextInput)
	}
	st = f.sh.hist.State()
	if len(st.Topics) != 60 || st.TopicsTotal != 60 {
		t.Errorf("history after Show more = %d of %d, want 60 of 60", len(st.Topics), st.TopicsTotal)
	}
	for i, topic := range st.Topics {
		if want := fmt.Sprintf("t-%d", i+1); topic.Id != want {
			t.Errorf("topic %d = %s, want %s appended in server order", i, topic.Id, want)
		}
	}
	titles := make([]string, 0, 60)
	for i := 1; i <= 60; i++ {
		titles = append(titles, fmt.Sprintf("Chat %d", i))
	}
	if got := columnTitles(f.tt, titles); !slices.Equal(got, titles) {
		t.Errorf("conversations after Show more = %q, want Chat 1 … Chat 60 in server order", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatShowMoreDisabledInFlight checks that while the next page
// loads the Show more button is disabled and a second click sends no second
// request; once the server answers the rest of the conversations are
// appended and the button is gone.
func TestShellChatShowMoreDisabledInFlight(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", manyChatTopics(60)...)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the first page", func() bool {
		return f.tt.HasExactText("Chat 1") && f.tt.HasExactText("Chat 50")
	})
	f.stub.HoldTopics()
	scrollConversationsToEnd(t, f.tt)
	clickButtonNamed(t, f.tt, "Show more", 0)
	eventually(t, f.tt, "the next page in flight", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.getTopics")) == 2
	})
	mores := buttonsNamed(f.tt, "Show more")
	if len(mores) != 1 || !mores[0].Disabled {
		t.Errorf("Show more button while the next page loads = %+v, want one disabled", mores)
	}
	scrollConversationsToEnd(t, f.tt)
	clickButtonNamed(t, f.tt, "Show more", 0)
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requests while in flight = %d, want 2 (no double submit)", got)
	}

	f.stub.ReleaseTopics()
	eventually(t, f.tt, "the rest of the conversations", func() bool {
		return f.tt.HasExactText("Chat 60") && len(buttonsNamed(f.tt, "Show more")) == 0
	})
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requests after the next page = %d, want 2", got)
	}
}

// TestShellChatShowMoreFailureShowsErrorLine checks that a failed next page
// shows the column's error line with the server's message and keeps the
// loaded conversations and the Show more button; after the server recovers
// clicking Show more again appends the rest and clears the error line.
func TestShellChatShowMoreFailureShowsErrorLine(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", manyChatTopics(60)...)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the first page", func() bool {
		return f.tt.HasExactText("Chat 1") && f.tt.HasExactText("Chat 50")
	})
	f.stub.FailTopics(500, "the topic store is down")
	scrollConversationsToEnd(t, f.tt)
	clickButtonNamed(t, f.tt, "Show more", 0)
	eventually(t, f.tt, "the next page error line", func() bool {
		return f.tt.HasText("Could not load conversations")
	})
	for _, want := range []string{"Could not load conversations", "HTTP 500", "the topic store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if !f.tt.HasExactText("Chat 1") || !f.tt.HasExactText("Chat 50") {
		t.Errorf("loaded conversations lost after the failed page; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Chat 51") {
		t.Errorf("Chat 51 shown after the failed page; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Show more")); got != 1 {
		t.Errorf("Show more buttons after the failed page = %d, want 1 kept", got)
	}
	st := f.sh.hist.State()
	if len(st.Topics) != 50 || st.TopicsTotal != 60 || st.TopicsStatus != history.Ready {
		t.Errorf("history after the failed page = %d of %d status %q, want 50 of 60 ready",
			len(st.Topics), st.TopicsTotal, st.TopicsStatus)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requests after the failure = %d, want 2", got)
	}
	if f.tt.HasText("Retry") {
		t.Errorf("Retry shown after a failed next page; texts %q", f.tt.Texts())
	}

	f.stub.FailTopics(0, "")
	scrollConversationsToEnd(t, f.tt)
	clickButtonNamed(t, f.tt, "Show more", 0)
	eventually(t, f.tt, "the next page after recovery", func() bool {
		return f.tt.HasExactText("Chat 60") && len(buttonsNamed(f.tt, "Show more")) == 0 &&
			!f.tt.HasText("Could not load conversations")
	})
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 3 {
		t.Errorf("topic.getTopics requests after the retry = %d, want 3", got)
	}
}

// TestShellChatShowMoreHiddenAfterDeleteWhenAllLoaded checks that deleting a
// conversation from a fully loaded list keeps Show more hidden: the total
// drops with the deleted row, so the column offers no next page that does
// not exist and sends no needless topic.getTopics.
func TestShellChatShowMoreHiddenAfterDeleteWhenAllLoaded(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	if got := len(buttonsNamed(f.tt, "Show more")); got != 0 {
		t.Fatalf("Show more buttons with both conversations loaded = %d, want 0", got)
	}

	// Delete the second conversation: with First chat left, every
	// conversation is loaded.
	chooseTopicRowAction(t, f.tt, "Second chat", "Delete")
	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	eventually(t, f.tt, "the deleted conversation", func() bool {
		return !f.tt.HasExactText("Second chat") && f.tt.HasExactText("First chat")
	})
	if got := len(buttonsNamed(f.tt, "Show more")); got != 0 {
		t.Errorf("Show more buttons after deleting from a fully loaded list = %d, want 0; texts %q",
			got, f.tt.Texts())
	}
	st := f.sh.hist.State()
	if len(st.Topics) != 1 || st.TopicsTotal != 1 {
		t.Errorf("history after the delete = %d of %d, want 1 of 1 (Show more stays hidden)",
			len(st.Topics), st.TopicsTotal)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests after the delete = %d, want 1 (no needless next page)", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 1 {
		t.Errorf("topic.removeTopic requests = %d, want 1", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatShowMoreStaysAfterDeleteWithMorePages checks that deleting
// from a partially loaded list keeps Show more: the deleted row lowers the
// total but unloaded conversations remain.
func TestShellChatShowMoreStaysAfterDeleteWithMorePages(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", manyChatTopics(60)...)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the first page", func() bool {
		return f.tt.HasExactText("Chat 1") && f.tt.HasExactText("Chat 50")
	})

	chooseTopicRowAction(t, f.tt, "Chat 3", "Delete")
	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	eventually(t, f.tt, "the deleted conversation", func() bool {
		return !f.tt.HasExactText("Chat 3") && len(trpcRequestsFor(f.stub, "topic.removeTopic")) == 1
	})
	st := f.sh.hist.State()
	if len(st.Topics) != 49 || st.TopicsTotal != 59 {
		t.Errorf("history after the delete = %d of %d, want 49 of 59", len(st.Topics), st.TopicsTotal)
	}
	if got := len(buttonsNamed(f.tt, "Show more")); got != 1 {
		t.Errorf("Show more buttons after deleting with pages left = %d, want 1; texts %q", got, f.tt.Texts())
	}

	// Show more still loads the rest: with 49 of 50 rows loaded the next
	// page index len(topics)/50 is 0 again, so the first click walks the
	// shifted list (the already listed ids are skipped, the one new row
	// appended) and the second page brings the remaining conversations.
	scrollConversationsToEnd(t, f.tt)
	clickButtonNamed(t, f.tt, "Show more", 0)
	eventually(t, f.tt, "the first new conversation", func() bool {
		return f.tt.HasExactText("Chat 51") && len(trpcRequestsFor(f.stub, "topic.getTopics")) == 2
	})
	st = f.sh.hist.State()
	if len(st.Topics) != 50 || st.TopicsTotal != 59 {
		t.Errorf("history after the first next page = %d of %d, want 50 of 59", len(st.Topics), st.TopicsTotal)
	}
	if got := len(buttonsNamed(f.tt, "Show more")); got != 1 {
		t.Errorf("Show more buttons after the first next page = %d, want 1 (more loaded rows left)", got)
	}
	scrollConversationsToEnd(t, f.tt)
	clickButtonNamed(t, f.tt, "Show more", 0)
	eventually(t, f.tt, "every conversation loaded", func() bool {
		return f.tt.HasExactText("Chat 60") && len(buttonsNamed(f.tt, "Show more")) == 0 &&
			len(trpcRequestsFor(f.stub, "topic.getTopics")) == 3
	})
	st = f.sh.hist.State()
	if len(st.Topics) != 59 || st.TopicsTotal != 59 {
		t.Errorf("history after Show more = %d of %d, want 59 of 59", len(st.Topics), st.TopicsTotal)
	}
}
