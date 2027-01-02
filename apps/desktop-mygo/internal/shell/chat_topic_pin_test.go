package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// columnTitles returns the conversation titles the Topics list shows, top to
// bottom: the text nodes named in titles that lie left of the Messages list —
// a message whose text equals a title, an open tab named like a conversation,
// or the header heading (the selected conversation's title heads the chat too)
// does not count.
func columnTitles(tt *ui.Tester, titles []string) []string {
	wanted := make(map[string]bool, len(titles))
	for _, title := range titles {
		wanted[title] = true
	}
	list, hasList := tt.AccessByRole(ui.RoleList, "Messages")
	var nodes []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role != ui.RoleText || !wanted[a.Name] {
			continue
		}
		if hasList && a.Bounds.X >= list.Bounds.X {
			continue
		}
		nodes = append(nodes, a)
	}
	slices.SortFunc(nodes, byPosition)
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.Name)
	}
	return out
}

// TestShellChatPinTopicToggleReordersList checks pinning through the agent
// sidebar's topic rows: the row actions sit in the hovered row's ⋯ menu —
// Pin (Unpin while pinned), Rename and Delete — and no row shows action
// buttons at rest. Pin on Second chat sends topic.updateTopic {id, value:
// {favorite: true}} as a superjson POST with the Bearer token and reloads the
// list with topic.getTopics, so the Pinned group shows Second chat first
// while the selected conversation's header and messages stay; Second chat's
// menu then reads Unpin. Choosing Unpin sends favorite: false and moves it
// back into its time group, its menu reading Pin again.
func TestShellChatPinTopicToggleReordersList(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	assertNoRowActionsAtRest(t, f.tt)
	if got := topicRowMenuLabels(t, f.tt, "First chat"); !slices.Equal(got, []string{"Pin", "Rename", "-", "Delete"}) {
		t.Errorf("unpinned row menu = %q, want [Pin Rename - Delete]", got)
	}

	// Select First chat: its header and messages must stay through the pin.
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the selected conversation's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "First chat" && f.tt.HasText("Saved answer")
	})

	// Pin the second conversation through its row menu.
	chooseTopicRowAction(t, f.tt, "Second chat", "Pin")
	eventually(t, f.tt, "the pinned conversation first and its Unpin menu item", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.updateTopic")) == 1 &&
			len(trpcRequestsFor(f.stub, "topic.getTopics")) == 2
	})
	want := []string{"Second chat", "First chat"}
	if got := columnTitles(f.tt, want); !slices.Equal(got, want) {
		t.Errorf("conversations after pinning = %q, want %q (the pinned group first)", got, want)
	}
	if got := topicRowMenuLabels(t, f.tt, "Second chat"); len(got) == 0 || got[0] != "Unpin" {
		t.Errorf("pinned row menu = %q, want Unpin first", got)
	}
	if got := topicRowMenuLabels(t, f.tt, "First chat"); len(got) == 0 || got[0] != "Pin" {
		t.Errorf("unpinned row menu = %q, want Pin first", got)
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings after pinning = %q, want [First chat] kept", hs)
	}
	if !f.tt.HasText("Saved answer") {
		t.Errorf("the selected conversation's messages lost after pinning; texts %q", f.tt.Texts())
	}
	st := f.sh.hist.State()
	if st.SelectedTopicId != "t-1" || st.SelectedTopicTitle != "First chat" || st.MessagesStatus != history.Ready {
		t.Errorf("history selection after pinning = %q / %q messages %q, want t-1 / First chat kept",
			st.SelectedTopicId, st.SelectedTopicTitle, st.MessagesStatus)
	}
	if len(st.Topics) != 2 || st.Topics[0].Id != "t-2" || !st.Topics[0].Favorite ||
		st.Topics[1].Id != "t-1" || st.Topics[1].Favorite {
		t.Errorf("history topics after pinning = %+v, want t-2 pinned first then t-1", st.Topics)
	}

	reqs := trpcRequestsFor(f.stub, "topic.updateTopic")
	if len(reqs) != 1 {
		t.Fatalf("topic.updateTopic requests = %d, want 1", len(reqs))
	}
	req := reqs[0]
	if req.Method != "POST" {
		t.Errorf("method = %q, want POST", req.Method)
	}
	if req.Path != "/trpc/lambda/topic.updateTopic" {
		t.Errorf("path = %q, want /trpc/lambda/topic.updateTopic", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	input := trpcInput(t, req.Input)
	if input["id"] != "t-2" {
		t.Errorf("input id = %v, want t-2", input["id"])
	}
	value, ok := input["value"].(map[string]any)
	if !ok {
		t.Fatalf("input value = %v, want an object", input["value"])
	}
	if favorite, isBool := value["favorite"].(bool); !isBool || !favorite {
		t.Errorf("input value.favorite = %v, want true", value["favorite"])
	}
	if len(value) != 1 {
		t.Errorf("input value = %v, want only favorite", value)
	}
	if stored := f.stub.Topics("agt-1"); len(stored) != 2 || stored[0].Id != "t-2" || !stored[0].Favorite {
		t.Errorf("server topics after pinning = %+v, want t-2 pinned first", stored)
	}

	// Unpin the same conversation: favorite false, its menu reading Pin
	// again.
	chooseTopicRowAction(t, f.tt, "Second chat", "Unpin")
	eventually(t, f.tt, "the unpinned list", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.updateTopic")) == 2 &&
			len(trpcRequestsFor(f.stub, "topic.getTopics")) == 3
	})
	if got := topicRowMenuLabels(t, f.tt, "Second chat"); len(got) == 0 || got[0] != "Pin" {
		t.Errorf("unpinned row menu = %q, want Pin first", got)
	}
	reqs = trpcRequestsFor(f.stub, "topic.updateTopic")
	input = trpcInput(t, reqs[1].Input)
	if input["id"] != "t-2" {
		t.Errorf("unpin input id = %v, want t-2", input["id"])
	}
	value, _ = input["value"].(map[string]any)
	if favorite, isBool := value["favorite"].(bool); !isBool || favorite {
		t.Errorf("unpin input value = %v, want favorite false", input["value"])
	}
	if len(value) != 1 {
		t.Errorf("unpin input value = %v, want only favorite", value)
	}
	st = f.sh.hist.State()
	if len(st.Topics) != 2 || st.Topics[0].Favorite || st.Topics[1].Favorite {
		t.Errorf("history topics after unpinning = %+v, want both unpinned", st.Topics)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPinTopicDisabledInFlight checks that while the pin request is
// in flight the row's ⋯ menu items are disabled and a second try sends no
// second request; once the server answers the menu reads Unpin.
func TestShellChatPinTopicDisabledInFlight(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.HoldUpdateTopic()
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })

	chooseTopicRowAction(t, f.tt, "First chat", "Pin")
	eventually(t, f.tt, "the pin request in flight", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.updateTopic")) == 1
	})
	// The row stays busy: its actions stay shown and the menu's items are
	// disabled, so choosing one sends nothing more.
	labels := openTopicRowMenu(t, f.tt, "First chat")
	if len(labels) == 0 {
		t.Fatalf("row menu missing while the pin is in flight; texts %q", f.tt.Texts())
	}
	for _, item := range []string{"Pin", "Rename", "Delete"} {
		if err := f.tt.ChooseMenuItem(item); err == nil {
			t.Errorf("menu item %q could be chosen while the pin is in flight", item)
		} else {
			f.tt.CloseMenu()
		}
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopic")); got != 1 {
		t.Errorf("topic.updateTopic requests while in flight = %d, want 1 (no double submit)", got)
	}

	f.stub.ReleaseUpdateTopic()
	eventually(t, f.tt, "the pinned conversation", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.getTopics")) == 2 &&
			f.sh.chatTopicBusy.Peek() == ""
	})
	if got := topicRowMenuLabels(t, f.tt, "First chat"); len(got) == 0 || got[0] != "Unpin" {
		t.Errorf("pinned row menu = %q, want Unpin first", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopic")); got != 1 {
		t.Errorf("topic.updateTopic requests after the pin = %d, want 1", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 2 {
		t.Errorf("topic.getTopics requests after the pin = %d, want 2 (the load and the reload)", got)
	}
}

// TestShellChatPinTopicFailureShowsErrorLine checks that a failed pin shows
// the section's error line with the server's message, keeps the menu item
// named Pin and the list as it was, and that choosing Pin again after the
// server recovers clears the error line and pins the conversation.
func TestShellChatPinTopicFailureShowsErrorLine(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.FailUpdateTopic(500, "the topic store is down")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})

	chooseTopicRowAction(t, f.tt, "Second chat", "Pin")
	eventually(t, f.tt, "the pin error line", func() bool {
		return f.tt.HasText("Could not update conversation")
	})
	for _, want := range []string{"Could not update conversation", "HTTP 500", "the topic store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if got := topicRowMenuLabels(t, f.tt, "Second chat"); len(got) == 0 || got[0] != "Pin" {
		t.Errorf("row menu after the failed pin = %q, want Pin first (still not pinned)", got)
	}
	wantOrder := []string{"First chat", "Second chat"}
	if got := columnTitles(f.tt, wantOrder); !slices.Equal(got, wantOrder) {
		t.Errorf("conversations after the failed pin = %q, want %q kept", got, wantOrder)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopic")); got != 1 {
		t.Errorf("topic.updateTopic requests after the failure = %d, want 1", got)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != 1 {
		t.Errorf("topic.getTopics requests after the failed pin = %d, want 1 (no reload)", got)
	}
	if st := f.sh.hist.State(); len(st.Topics) != 2 || st.Topics[0].Favorite || st.Topics[1].Favorite {
		t.Errorf("history topics after the failed pin = %+v, want both unpinned kept", st.Topics)
	}

	// Once the server recovers the same command pins the conversation and
	// the error line goes.
	f.stub.FailUpdateTopic(0, "")
	chooseTopicRowAction(t, f.tt, "Second chat", "Pin")
	eventually(t, f.tt, "the pinned conversation after recovery", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.getTopics")) == 2 &&
			!f.tt.HasText("Could not update conversation")
	})
	if got := topicRowMenuLabels(t, f.tt, "Second chat"); len(got) == 0 || got[0] != "Unpin" {
		t.Errorf("row menu after the retried pin = %q, want Unpin first", got)
	}
	wantPinned := []string{"Second chat", "First chat"}
	if got := columnTitles(f.tt, wantPinned); !slices.Equal(got, wantPinned) {
		t.Errorf("conversations after the retried pin = %q, want %q (the pinned group first)", got, wantPinned)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.updateTopic")); got != 2 {
		t.Errorf("topic.updateTopic requests after the retry = %d, want 2", got)
	}
}

// TestShellChatPinnedStateAfterReload checks the pinned state after the list
// reloads: a conversation the server sends as favorite sits in the Pinned
// group above the unpinned ones with its menu reading Unpin, and reopening the
// agent's chat loads the list again with the same pinned state read from
// topic.getTopics.
func TestShellChatPinnedStateAfterReload(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat"), Favorite: true},
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	checkPinned := func(when string, getTopicsWanted int) {
		t.Helper()
		if got := topicRowMenuLabels(t, f.tt, "Second chat"); len(got) == 0 || got[0] != "Unpin" {
			t.Errorf("%s: pinned row menu = %q, want Unpin first", when, got)
		}
		if got := topicRowMenuLabels(t, f.tt, "First chat"); len(got) == 0 || got[0] != "Pin" {
			t.Errorf("%s: unpinned row menu = %q, want Pin first", when, got)
		}
		want := []string{"Second chat", "First chat"}
		if got := columnTitles(f.tt, want); !slices.Equal(got, want) {
			t.Errorf("%s: conversations = %q, want %q (the pinned group first)", when, got, want)
		}
		if got := len(trpcRequestsFor(f.stub, "topic.getTopics")); got != getTopicsWanted {
			t.Errorf("%s: topic.getTopics requests = %d, want %d", when, got, getTopicsWanted)
		}
	}
	checkPinned("after the first load", 1)

	// Leave the chat and open it again: the list reloads with topic.getTopics
	// and the server's favorite still pins the conversation first.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents list after closing the chat", func() bool {
		return !f.tt.HasExactText("Topics") && f.tt.HasExactText("Researcher")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations after reopening the chat", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.getTopics")) == 2 &&
			f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	checkPinned("after reopening the chat", 2)
	if st := f.sh.hist.State(); len(st.Topics) != 2 || st.Topics[0].Id != "t-2" || !st.Topics[0].Favorite {
		t.Errorf("history topics after reopening = %+v, want t-2 pinned first", st.Topics)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
