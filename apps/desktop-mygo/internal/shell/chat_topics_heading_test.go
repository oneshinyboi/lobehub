package shell

import (
	"slices"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// numericShownTexts returns the window's texts that are a bare number: the
// topic count in the "Topics" trigger and any numeric time group title.
func numericShownTexts(tt *ui.Tester) []string {
	var out []string
	for _, s := range tt.Texts() {
		if _, err := strconv.Atoi(s); err == nil {
			out = append(out, s)
		}
	}
	return out
}

// topicsHeaderButton returns the agent sidebar's "Topics" section trigger:
// the button naming the section, with the agent's topic count and the
// collapse indicator beside its title.
func topicsHeaderButton(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	btn, ok := tt.AccessByRole(ui.RoleButton, "Topics")
	if !ok {
		t.Fatalf("Topics heading missing; texts %q", tt.Texts())
	}
	return btn
}

// TestShellChatTopicsHeadingAndCount checks the agent sidebar's Topics
// section header: it reads "Topics" (LobeHub's topic:sidebar.title, not
// "Conversations"), is the section's collapse trigger — expanded while the
// topics show — and shows the agent's topic count beside the title while the
// count is greater than zero.
func TestShellChatTopicsHeadingAndCount(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("Planning")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Notes")},
			sessiontest.Topic{Id: "t-3", Title: strptr("History")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations and their count", func() bool {
		return f.tt.HasExactText("Planning") && f.tt.HasExactText("History") &&
			f.tt.HasExactText("Topics") && f.tt.HasExactText("3")
	})
	if f.tt.HasExactText("Conversations") {
		t.Errorf("old Conversations heading still shown; texts %q", f.tt.Texts())
	}
	header := topicsHeaderButton(t, f.tt)
	if !header.Expanded {
		t.Errorf("Topics trigger = %+v, want expanded while the conversations show", header)
	}
	countBox, ok := f.tt.Find("3")
	if !ok {
		t.Fatalf("topic count 3 missing beside the heading; texts %q", f.tt.Texts())
	}
	if countBox.Empty() {
		t.Errorf("topic count has no visible bounds: %+v", countBox)
	}
	if c := countBox.Center(); !insideBox(countBox, header.Bounds) {
		t.Errorf("topic count at %+v is not inside the Topics trigger %+v", c, header.Bounds)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicsCountShowsServerTotal checks that the count beside the
// "Topics" heading follows the agent's server-side topic total (LobeHub's
// currentTopicCount is currentTopicData(s).total), not the number of loaded
// rows: with 50 of 60 conversations loaded the heading reads 60.
func TestShellChatTopicsCountShowsServerTotal(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", manyChatTopics(60)...)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the first page and the server total beside the heading", func() bool {
		return f.tt.HasExactText("Chat 50") && f.tt.HasExactText("60")
	})
	if st := f.sh.hist.State(); len(st.Topics) != 50 || st.TopicsTotal != 60 {
		t.Fatalf("history = %d of %d, want 50 of 60", len(st.Topics), st.TopicsTotal)
	}
	if f.tt.HasExactText("50") {
		t.Errorf("count shows the loaded row count 50 instead of the server total 60; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Chat 51") {
		t.Errorf("Chat 51 shown before Show more; texts %q", f.tt.Texts())
	}

	// Loading the rest keeps the same total beside the heading.
	scrollConversationsToEnd(t, f.tt)
	clickButtonNamed(t, f.tt, "Show more", 0)
	eventually(t, f.tt, "every conversation loaded", func() bool {
		return f.tt.HasExactText("Chat 60") && len(buttonsNamed(f.tt, "Show more")) == 0
	})
	if !f.tt.HasExactText("60") {
		t.Errorf("the server total 60 left the Topics header after Show more; texts %q", f.tt.Texts())
	}
	groups := map[string]bool{}
	for _, g := range f.sh.topicGroups() {
		groups[g.title] = true
	}
	for _, n := range numericShownTexts(f.tt) {
		if n == "60" || groups[n] {
			continue
		}
		t.Errorf("numeric text %q after Show more, want only the count 60 and the time group titles", n)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicsCountHiddenAtZero checks that the count beside the
// "Topics" heading is hidden when the open agent has no conversations, and
// that it follows the agent across a switch from an agent with conversations
// to one with none.
func TestShellChatTopicsCountHiddenAtZero(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""),
			chatAgent("agt-2", "Empty", "openai", "gpt-4o", ""),
		)
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("Planning")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Notes")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "Researcher's conversations and count", func() bool {
		return f.tt.HasExactText("Planning") && f.tt.HasExactText("Topics") && f.tt.HasExactText("2")
	})
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents list", func() bool {
		return !f.tt.HasExactText("Topics") && f.tt.HasExactText("Empty")
	})
	if err := f.tt.Click("Empty"); err != nil {
		t.Fatalf("click Empty: %v", err)
	}
	eventually(t, f.tt, "Empty's empty conversations state", func() bool {
		return f.tt.HasExactText("No conversations yet") && f.tt.HasExactText("Topics")
	})
	if f.tt.HasExactText("2") {
		t.Errorf("the count 2 is still shown with no conversations; texts %q", f.tt.Texts())
	}
	if got := numericShownTexts(f.tt); len(got) != 0 {
		t.Errorf("numeric texts with no conversations = %q, want none (count hidden at zero)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStartNewTopicEntry checks the conversations column's Start
// new topic entry: a button labelled "Start new topic" at the top of the
// column, above the "Topics" heading and the search field. Clicking it opens
// the open agent's new chat — the New chat tab is added when absent and made
// active, the new-chat view shows — the same result as the chat's New chat
// control and the tab strip's +.
func TestShellChatStartNewTopicEntry(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat")

	entry, ok := f.tt.AccessByRole(ui.RoleButton, "Start new topic")
	if !ok {
		t.Fatalf("Start new topic button missing; texts %q", f.tt.Texts())
	}
	if entry.Disabled {
		t.Errorf("Start new topic disabled on a new chat: %+v", entry)
	}
	headingBox, ok := f.tt.Find("Topics")
	if !ok {
		t.Fatalf("Topics heading missing; texts %q", f.tt.Texts())
	}
	field, ok := searchField(f.tt)
	if !ok {
		t.Fatalf("search field missing; texts %q", f.tt.Texts())
	}
	if entry.Bounds.Y >= headingBox.Y {
		t.Errorf("Start new topic at y=%v is not above the Topics heading at y=%v",
			entry.Bounds.Y, headingBox.Y)
	}
	if entry.Bounds.Y >= field.Bounds.Y {
		t.Errorf("Start new topic at y=%v is not above the search field at y=%v",
			entry.Bounds.Y, field.Bounds.Y)
	}

	// Opening a saved conversation activates its tab; Start new topic then
	// adds the New chat tab, activates it and shows the new-chat view.
	clickConversationRow(t, f.tt, "First chat")
	waitTabs(t, f, "First chat's tab", "First chat")
	waitSelectedTab(t, f, "First chat active", "First chat")
	eventually(t, f.tt, "First chat's messages", func() bool {
		return f.tt.HasText("Old answer")
	})
	if err := f.tt.Click("Start new topic"); err != nil {
		t.Fatalf("click Start new topic: %v", err)
	}
	waitTabs(t, f, "the New chat tab added after First chat", "First chat", "New chat")
	waitSelectedTab(t, f, "the New chat tab active", "New chat")
	if got := f.sh.chatTopicId.Peek(); got != "" {
		t.Errorf("chatTopicId after Start new topic = %q, want empty (new chat)", got)
	}
	if got := f.sh.chatSaveTopicId; got != "" {
		t.Errorf("chatSaveTopicId after Start new topic = %q, want empty (new chat)", got)
	}
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer after Start new topic = %q, want empty", got)
	}
	eventually(t, f.tt, "the new-chat view", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Researcher" && !f.tt.HasText("Old answer")
	})

	// The entry stays on the new chat, enabled, and pressing it again keeps
	// the one New chat tab.
	entry, ok = f.tt.AccessByRole(ui.RoleButton, "Start new topic")
	if !ok || entry.Disabled {
		t.Errorf("Start new topic after opening the new chat = %+v (present %v), want present and enabled", entry, ok)
	}
	if err := f.tt.Click("Start new topic"); err != nil {
		t.Fatalf("click Start new topic again: %v", err)
	}
	f.tt.Frame()
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"First chat", "New chat"}) {
		t.Errorf("tabs after a second Start new topic = %q, want [First chat New chat]", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStartNewTopicDisabledWhileLoading checks that the Start new
// topic entry is disabled while a selected conversation's messages load (as
// the composer and the other chat controls are), takes no click, and is
// enabled again once the messages load.
func TestShellChatStartNewTopicDisabledWhileLoading(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.HoldMessages()
	})
	t.Cleanup(f.stub.ReleaseMessages)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat")
	clickConversationRow(t, f.tt, "First chat")
	eventually(t, f.tt, "the loading state with Start new topic disabled", func() bool {
		btn, ok := f.tt.AccessByRole(ui.RoleButton, "Start new topic")
		msg, msgOk := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && btn.Disabled && msgOk && msg.Disabled && f.tt.HasExactText("Loading messages…")
	})
	if err := f.tt.Click("Start new topic"); err != nil {
		t.Fatalf("click Start new topic while loading: %v", err)
	}
	f.tt.Frame()
	if got := selectedChatTabNames(f.tt); !slices.Equal(got, []string{"First chat"}) {
		t.Errorf("selected tabs after clicking a disabled Start new topic = %q, want [First chat]", got)
	}
	if got := f.sh.chatTopicId.Peek(); got != "t-1" {
		t.Errorf("chatTopicId after clicking a disabled Start new topic = %q, want t-1", got)
	}
	if !f.tt.HasExactText("Loading messages…") {
		t.Errorf("the loading state left after clicking a disabled Start new topic; texts %q", f.tt.Texts())
	}

	f.stub.ReleaseMessages()
	eventually(t, f.tt, "the messages and an enabled Start new topic", func() bool {
		btn, ok := f.tt.AccessByRole(ui.RoleButton, "Start new topic")
		return ok && !btn.Disabled && f.tt.HasText("Old answer")
	})
	if err := f.tt.Click("Start new topic"); err != nil {
		t.Fatalf("click Start new topic after loading: %v", err)
	}
	waitTabs(t, f, "the New chat tab added after loading", "First chat", "New chat")
	waitSelectedTab(t, f, "the New chat tab active after loading", "New chat")
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatStartNewTopicDisabledOnLoadError checks that Start new topic
// stays disabled after a selected conversation's message load failed, as the
// composer and the other chat controls do.
func TestShellChatStartNewTopicDisabledOnLoadError(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.FailMessages(500, "the message store is down")
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat")
	clickConversationRow(t, f.tt, "First chat")
	eventually(t, f.tt, "the failed message load with Start new topic disabled", func() bool {
		btn, ok := f.tt.AccessByRole(ui.RoleButton, "Start new topic")
		msg, msgOk := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && btn.Disabled && msgOk && msg.Disabled && f.tt.HasText("the message store is down")
	})
	if err := f.tt.Click("Start new topic"); err != nil {
		t.Fatalf("click Start new topic after load failure: %v", err)
	}
	f.tt.Frame()
	if got := selectedChatTabNames(f.tt); !slices.Equal(got, []string{"First chat"}) {
		t.Errorf("selected tabs after clicking a disabled Start new topic = %q, want [First chat]", got)
	}
	if got := f.sh.chatTopicId.Peek(); got != "t-1" {
		t.Errorf("chatTopicId after clicking a disabled Start new topic = %q, want t-1", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
