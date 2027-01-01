package shell

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// searchField returns the Conversations column's search field: the text
// field accessible as "Search topics".
func searchField(tt *ui.Tester) (ui.AccessInfo, bool) {
	return tt.AccessByRole(ui.RoleTextField, "Search topics")
}

// focusSearch clicks the Conversations column's search field, giving it the
// focus.
func focusSearch(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("Search topics"); err != nil {
		t.Fatalf("click Search topics: %v", err)
	}
}

// typeSearch replaces the search field's text with keyword and presses
// Enter, running the search (or leaving search mode for an empty keyword).
func typeSearch(t *testing.T, tt *ui.Tester, keyword string) {
	t.Helper()
	focusSearch(t, tt)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(keyword)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
}

// releaseTopics returns the conversations of a search test, one per title,
// numbered t-1, t-2, … in the order given.
func releaseTopics(titles ...string) []sessiontest.Topic {
	topics := make([]sessiontest.Topic, 0, len(titles))
	for i, title := range titles {
		topics = append(topics, sessiontest.Topic{Id: fmt.Sprintf("t-%d", i+1), Title: strptr(title)})
	}
	return topics
}

// TestShellTopicSearchFieldAndTypingOnlyChangesText checks the
// Conversations column's search field in the ready state: a single-line
// field labeled "Search topics" with the placeholder "Search topics...",
// sitting above the conversation rows; typing into it changes only the
// field's text — no topic.searchTopics request goes out and the list stays.
func TestShellTopicSearchFieldAndTypingOnlyChangesText(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", releaseTopics("Release notes", "Weekly sync")...)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("Release notes") && f.tt.HasExactText("Weekly sync")
	})

	field, ok := searchField(f.tt)
	if !ok {
		t.Fatalf("search field missing; texts %q", f.tt.Texts())
	}
	if field.Placeholder != "Search topics..." {
		t.Errorf("search field placeholder = %q, want %q", field.Placeholder, "Search topics...")
	}
	if field.Multiline {
		t.Errorf("search field is multiline: %+v", field)
	}
	if got := len(buttonsNamed(f.tt, "Clear")); got != 0 {
		t.Errorf("Clear controls shown in an empty search field = %d, want 0", got)
	}
	row, ok := f.tt.Find("Release notes")
	if !ok {
		t.Fatalf("the conversation row is missing; texts %q", f.tt.Texts())
	}
	if field.Bounds.Y >= row.Y {
		t.Errorf("search field at y=%v is not above the conversation row at y=%v", field.Bounds.Y, row.Y)
	}

	focusSearch(t, f.tt)
	if !f.tt.Focused("Search topics") {
		t.Errorf("search field does not have the focus after clicking it")
	}
	f.tt.Type("release")
	f.tt.Frame()
	field, ok = searchField(f.tt)
	if !ok || field.Value != "release" {
		t.Fatalf("search field after typing = %+v (present %v), want value release", field, ok)
	}
	if got := len(trpcRequestsFor(f.stub, "topic.searchTopics")); got != 0 {
		t.Errorf("topic.searchTopics requests after typing = %d, want 0 (only Enter searches)", got)
	}
	if !f.tt.HasExactText("Release notes") || !f.tt.HasExactText("Weekly sync") {
		t.Errorf("typing changed the conversation list; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("No search results found.") {
		t.Errorf("search results text shown after typing alone; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTopicSearchEnterReplacesRowsAndRendersThemNormally checks Enter on
// the search field: topic.searchTopics is called with {agentId, keywords}
// and the Bearer token, the returned conversations replace the list rows
// with the normal conversation row rendering (title, [Draft] hint,
// Pin/Rename/Delete actions, clicking selects the conversation), Show more
// hides while results show, and a later keyword replaces the rows again.
func TestShellTopicSearchEnterReplacesRowsAndRendersThemNormally(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		topics := []sessiontest.Topic{
			{Id: "t-1", Title: strptr("Release notes")},
			{Id: "t-2", Title: strptr("Release plan")},
			{Id: "t-3", Title: strptr("Weekly sync")},
		}
		for i := 1; i <= 57; i++ {
			topics = append(topics, sessiontest.Topic{
				Id:    fmt.Sprintf("t-f-%d", i),
				Title: strptr(fmt.Sprintf("Chat %d", i)),
			})
		}
		s.SetTopics("agt-1", topics...)
		s.SetMessages("t-2", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved plan answer")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the first page of conversations", func() bool {
		return f.tt.HasExactText("Release notes") && f.tt.HasExactText("Chat 1")
	})
	if got := len(buttonsNamed(f.tt, "Show more")); got != 1 {
		t.Fatalf("Show more buttons before searching = %d, want 1 (60 conversations, 50 loaded)", got)
	}

	// A draft on Release notes gives its result row the [Draft] hint.
	openConversation(t, f, "Release notes")
	typeComposer(t, f, "unsent release draft")
	eventually(t, f.tt, "the [Draft] hint", func() bool { return draftHintCount(f.tt) == 1 })

	typeSearch(t, f.tt, "release")
	eventually(t, f.tt, "the search results", func() bool {
		return f.tt.HasExactText("Release plan") && !f.tt.HasExactText("Weekly sync") &&
			len(trpcRequestsFor(f.stub, "topic.searchTopics")) == 1
	})

	reqs := trpcRequestsFor(f.stub, "topic.searchTopics")
	req := reqs[0]
	if req.Method != "GET" {
		t.Errorf("search method = %q, want GET", req.Method)
	}
	if req.Path != "/trpc/lambda/topic.searchTopics" {
		t.Errorf("search path = %q, want /trpc/lambda/topic.searchTopics", req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("search Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	input := trpcInput(t, req.Input)
	if input["agentId"] != "agt-1" || input["keywords"] != "release" {
		t.Errorf("search input = %v, want {agentId: agt-1, keywords: release}", input)
	}
	if len(input) != 2 {
		t.Errorf("search input = %v, want only agentId and keywords", input)
	}
	if last, ok := f.stub.LastTopicSearch(); !ok || last.AgentId != "agt-1" || last.Keywords != "release" {
		t.Errorf("stub's last search input = %+v (recorded %v), want agt-1 / release", last, ok)
	}

	// The results replace the list: the non-matching conversations are gone,
	// Show more hides, and each row carries its normal actions and hint.
	if f.tt.HasExactText("Weekly sync") || f.tt.HasExactText("Chat 1") {
		t.Errorf("the list rows remained beside the search results; texts %q", f.tt.Texts())
	}
	if got := len(buttonsNamed(f.tt, "Show more")); got != 0 {
		t.Errorf("Show more buttons while search results show = %d, want 0", got)
	}
	if got := len(buttonsNamed(f.tt, "Rename")); got != 2 {
		t.Errorf("Rename buttons on search results = %d, want 2", got)
	}
	if got := len(buttonsNamed(f.tt, "Delete")); got != 2 {
		t.Errorf("Delete buttons on search results = %d, want 2", got)
	}
	if got := len(buttonsNamed(f.tt, "Pin")); got != 2 {
		t.Errorf("Pin buttons on search results = %d, want 2", got)
	}
	if got := draftHintCount(f.tt); got != 1 {
		t.Errorf("[Draft] hints on search results = %d, want 1 (Release notes)", got)
	}

	// Clicking a result selects the conversation.
	if err := f.tt.Click("Release plan"); err != nil {
		t.Fatalf("click Release plan: %v", err)
	}
	eventually(t, f.tt, "the selected search result's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Release plan" && f.tt.HasText("Saved plan answer")
	})

	// A different keyword replaces the rows; while it loads, the column
	// shows its loading line and no result rows.
	f.stub.HoldSearchTopics()
	typeSearch(t, f.tt, "weekly")
	eventually(t, f.tt, "the second search in flight", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.searchTopics")) == 2
	})
	if !f.tt.HasExactText("Loading conversations…") {
		t.Errorf("loading line missing while the search is in flight; texts %q", f.tt.Texts())
	}
	if field, ok := searchField(f.tt); !ok || field.Value != "weekly" {
		t.Errorf("search field while the search is in flight = %+v (present %v), want present with its text", field, ok)
	}
	if got := columnTitles(f.tt, []string{"Release notes", "Weekly sync"}); len(got) != 0 {
		t.Errorf("result rows still shown while the second search loads: %q; texts %q", got, f.tt.Texts())
	}
	f.stub.ReleaseSearchTopics()
	eventually(t, f.tt, "the second search results", func() bool {
		return len(columnTitles(f.tt, []string{"Weekly sync"})) == 1 &&
			len(columnTitles(f.tt, []string{"Release notes"})) == 0 &&
			len(buttonsNamed(f.tt, "Rename")) == 1 && !f.tt.HasExactText("Loading conversations…")
	})
	reqs = trpcRequestsFor(f.stub, "topic.searchTopics")
	if input := trpcInput(t, reqs[1].Input); input["keywords"] != "weekly" || input["agentId"] != "agt-1" {
		t.Errorf("second search input = %v, want {agentId: agt-1, keywords: weekly}", input)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTopicSearchDropsChannelResults checks that search results whose
// trigger is channel are dropped before showing, as LobeHub's
// TopicService.searchTopics filters them, while topics with any other
// trigger stay.
func TestShellTopicSearchDropsChannelResults(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("Release notes")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Release digest"), Trigger: "channel"},
			sessiontest.Topic{Id: "t-3", Title: strptr("Release webinar"), Trigger: "webhook"},
			sessiontest.Topic{Id: "t-4", Title: strptr("Release cron"), Trigger: "cron"},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Release notes") })

	typeSearch(t, f.tt, "release")
	eventually(t, f.tt, "the search results", func() bool {
		return f.tt.HasExactText("Release webinar") && len(trpcRequestsFor(f.stub, "topic.searchTopics")) == 1
	})
	if f.tt.HasExactText("Release digest") {
		t.Errorf("the channel-trigger conversation is shown in the results; texts %q", f.tt.Texts())
	}
	want := []string{"Release notes", "Release webinar", "Release cron"}
	if got := columnTitles(f.tt, want); !slices.Equal(got, want) {
		t.Errorf("search results = %q, want %q in server order (channel dropped)", got, want)
	}
	if got := len(buttonsNamed(f.tt, "Delete")); got != 3 {
		t.Errorf("Delete buttons on results = %d, want 3 (the channel row dropped)", got)
	}

	// A keyword whose only match is a channel conversation shows the
	// empty-results text instead.
	typeSearch(t, f.tt, "digest")
	eventually(t, f.tt, "the empty search result", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.searchTopics")) == 2 &&
			f.tt.HasExactText("No search results found.")
	})
	if f.tt.HasExactText("Release digest") || f.tt.HasExactText("Release notes") {
		t.Errorf("rows shown with only a channel result; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTopicSearchEmptyShowsNoResults checks that a search matching no
// conversation shows the muted text "No search results found." in place of
// the rows.
func TestShellTopicSearchEmptyShowsNoResults(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", releaseTopics("Release notes", "Weekly sync")...)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Release notes") })

	typeSearch(t, f.tt, "nothing matches")
	eventually(t, f.tt, "the empty search results", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.searchTopics")) == 1 &&
			f.tt.HasExactText("No search results found.")
	})
	for _, unwanted := range []string{"Release notes", "Weekly sync"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q still shown with no search results; texts %q", unwanted, f.tt.Texts())
		}
	}
	if got := len(buttonsNamed(f.tt, "Delete")); got != 0 {
		t.Errorf("Delete buttons with no search results = %d, want 0", got)
	}
	if got := len(buttonsNamed(f.tt, "Show more")); got != 0 {
		t.Errorf("Show more buttons with no search results = %d, want 0", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTopicSearchFailureShowsErrorAndRetry checks a failed search: the
// column shows the error line with the server's message and a Retry button,
// the field keeps its text, and Retry repeats the same keyword until the
// server answers with the results.
func TestShellTopicSearchFailureShowsErrorAndRetry(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", releaseTopics("Release notes", "Weekly sync")...)
		s.FailSearchTopics(500, "the topic store is down")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Release notes") })

	typeSearch(t, f.tt, "release")
	eventually(t, f.tt, "the search error line", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.searchTopics")) == 1 &&
			f.tt.HasText("Could not search conversations")
	})
	for _, want := range []string{"Could not search conversations", "HTTP 500", "the topic store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("search error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Retry"); !ok {
		t.Errorf("Retry button missing after a failed search; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Release notes") || f.tt.HasExactText("Weekly sync") {
		t.Errorf("list rows shown after a failed search; texts %q", f.tt.Texts())
	}
	field, ok := searchField(f.tt)
	if !ok || field.Value != "release" {
		t.Errorf("search field after the failed search = %+v (present %v), want its text kept", field, ok)
	}

	// Once the server recovers, Retry repeats the same keyword.
	f.stub.FailSearchTopics(0, "")
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the search results after Retry", func() bool {
		return f.tt.HasExactText("Release notes") && !f.tt.HasText("Could not search conversations") &&
			len(trpcRequestsFor(f.stub, "topic.searchTopics")) == 2
	})
	reqs := trpcRequestsFor(f.stub, "topic.searchTopics")
	for i, req := range reqs {
		if input := trpcInput(t, req.Input); input["keywords"] != "release" || input["agentId"] != "agt-1" {
			t.Errorf("search request %d input = %v, want {agentId: agt-1, keywords: release}", i, input)
		}
	}
	if field, ok := searchField(f.tt); !ok || field.Value != "release" {
		t.Errorf("search field after Retry = %+v (present %v), want its text kept", field, ok)
	}
	if f.tt.HasExactText("Weekly sync") {
		t.Errorf("non-matching conversation shown in the results; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTopicSearchClearReturnsToList checks leaving search mode: with
// the field emptied and Enter pressed, or through the field's clear
// control, the normal topic.getTopics list returns with its Show more,
// Pin/Rename/Delete actions, the field is empty and no search request is
// sent.
func TestShellTopicSearchClearReturnsToList(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		topics := releaseTopics("Release notes", "Weekly sync")
		for i := 1; i <= 50; i++ {
			topics = append(topics, sessiontest.Topic{
				Id:    fmt.Sprintf("t-f-%d", i),
				Title: strptr(fmt.Sprintf("Chat %d", i)),
			})
		}
		s.SetTopics("agt-1", topics...)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the first page of conversations", func() bool {
		return f.tt.HasExactText("Release notes") && f.tt.HasExactText("Chat 48")
	})
	if got := len(buttonsNamed(f.tt, "Show more")); got != 1 {
		t.Fatalf("Show more buttons before searching = %d, want 1", got)
	}

	checkNormalList := func(when string) {
		t.Helper()
		if !f.tt.HasExactText("Release notes") || !f.tt.HasExactText("Chat 48") || !f.tt.HasExactText("Weekly sync") {
			t.Errorf("%s: the normal conversation list did not return; texts %q", when, f.tt.Texts())
		}
		if got := len(buttonsNamed(f.tt, "Show more")); got != 1 {
			t.Errorf("%s: Show more buttons = %d, want 1", when, got)
		}
		if got := len(buttonsNamed(f.tt, "Rename")); got != 50 {
			t.Errorf("%s: Rename buttons = %d, want 50", when, got)
		}
		if got := len(buttonsNamed(f.tt, "Pin")); got != 50 {
			t.Errorf("%s: Pin buttons = %d, want 50", when, got)
		}
		if got := len(buttonsNamed(f.tt, "Delete")); got != 50 {
			t.Errorf("%s: Delete buttons = %d, want 50", when, got)
		}
		if f.tt.HasText("No search results found.") || f.tt.HasText("Could not search conversations") {
			t.Errorf("%s: search state still shown; texts %q", when, f.tt.Texts())
		}
		if field, ok := searchField(f.tt); !ok || field.Value != "" {
			t.Errorf("%s: search field = %+v (present %v), want present and empty", when, field, ok)
		}
	}

	// A search, then the field emptied by its clear control.
	typeSearch(t, f.tt, "release")
	eventually(t, f.tt, "the search results", func() bool {
		return f.tt.HasExactText("Release notes") && !f.tt.HasExactText("Weekly sync")
	})
	if got := len(buttonsNamed(f.tt, "Clear")); got != 1 {
		t.Fatalf("Clear controls with text in the search field = %d, want 1", got)
	}
	if err := f.tt.Click("Clear"); err != nil {
		t.Fatalf("click Clear: %v", err)
	}
	eventually(t, f.tt, "the normal list after Clear", func() bool {
		return f.tt.HasExactText("Weekly sync") && f.tt.HasExactText("Chat 48") &&
			len(buttonsNamed(f.tt, "Show more")) == 1
	})
	checkNormalList("after the clear control")

	// A search, then the field emptied and Enter pressed.
	typeSearch(t, f.tt, "release")
	eventually(t, f.tt, "the second search results", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.searchTopics")) == 2 && !f.tt.HasExactText("Weekly sync")
	})
	focusSearch(t, f.tt)
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Key(0, ui.KeyBackspace)
	f.tt.Key(0, ui.KeyEnter)
	f.tt.Frame()
	eventually(t, f.tt, "the normal list after empty Enter", func() bool {
		return f.tt.HasExactText("Weekly sync") && len(buttonsNamed(f.tt, "Show more")) == 1
	})
	checkNormalList("after empty Enter")
	if got := len(trpcRequestsFor(f.stub, "topic.searchTopics")); got != 2 {
		t.Errorf("topic.searchTopics requests after clearing = %d, want 2 (clearing sends no search)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTopicSearchResetsOnChatCloseAndAgentSwitch checks that closing
// the chat — back to the Agents list, or signing out — and opening another
// agent's chat reset the search: the field is empty, the search results are
// dropped and the normal conversation list loads as before.
func TestShellTopicSearchResetsOnChatCloseAndAgentSwitch(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""),
			chatAgent("agt-2", "Writer", "openai", "gpt-4o", ""),
		)
		s.SetTopics("agt-1", releaseTopics("Release notes", "Weekly sync")...)
		s.SetTopics("agt-2",
			sessiontest.Topic{Id: "t-9", Title: strptr("Release draft")},
			sessiontest.Topic{Id: "t-10", Title: strptr("Style guide")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("Release notes") && f.tt.HasExactText("Weekly sync")
	})
	typeSearch(t, f.tt, "release")
	eventually(t, f.tt, "the search results", func() bool {
		return f.tt.HasExactText("Release notes") && !f.tt.HasExactText("Weekly sync")
	})

	// Back to the Agents list, then open the chat again: the search is gone
	// and the list loads as today.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents list", func() bool {
		return !f.tt.HasExactText("Conversations") && f.tt.HasExactText("Researcher")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations after reopening", func() bool {
		return f.tt.HasExactText("Release notes") && f.tt.HasExactText("Weekly sync")
	})
	if field, ok := searchField(f.tt); !ok || field.Value != "" {
		t.Errorf("search field after reopening the chat = %+v (present %v), want present and empty", field, ok)
	}
	if f.sh.chatTopicSearchFor != "" {
		t.Errorf("search keyword after reopening the chat = %q, want none", f.sh.chatTopicSearchFor)
	}

	// A search on Researcher, then switching to Writer: the new agent's
	// normal list shows with an empty field.
	typeSearch(t, f.tt, "release")
	eventually(t, f.tt, "the second search results", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.searchTopics")) == 2 && !f.tt.HasExactText("Weekly sync")
	})
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents again: %v", err)
	}
	eventually(t, f.tt, "the agents list again", func() bool { return f.tt.HasExactText("Writer") })
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("click Writer: %v", err)
	}
	eventually(t, f.tt, "Writer's conversations", func() bool {
		return f.tt.HasExactText("Release draft") && f.tt.HasExactText("Style guide")
	})
	if field, ok := searchField(f.tt); !ok || field.Value != "" {
		t.Errorf("search field on the other agent = %+v (present %v), want present and empty", field, ok)
	}
	if f.tt.HasExactText("Release notes") {
		t.Errorf("the previous agent's search results shown on the other agent; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.searchTopics")); got != 2 {
		t.Errorf("topic.searchTopics requests after switching agents = %d, want 2 (no search run for the new agent)", got)
	}

	// A search still in flight when the chat closes is dropped: its answer
	// never shows.
	f.stub.HoldSearchTopics()
	typeSearch(t, f.tt, "release")
	eventually(t, f.tt, "the held search", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.searchTopics")) == 3
	})
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents with a search in flight: %v", err)
	}
	eventually(t, f.tt, "the agents list with a search in flight", func() bool {
		return !f.tt.HasExactText("Conversations") && f.tt.HasExactText("Researcher")
	})
	f.stub.ReleaseSearchTopics()
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "Researcher's normal list", func() bool {
		return f.tt.HasExactText("Release notes") && f.tt.HasExactText("Weekly sync")
	})
	// Give the released answer a chance to land; it must not show.
	for range 5 {
		f.tt.Frame()
	}
	if !f.tt.HasExactText("Weekly sync") || f.sh.chatTopicSearchFor != "" {
		t.Errorf("a search answer from the closed chat showed; texts %q", f.tt.Texts())
	}
	if field, ok := searchField(f.tt); !ok || field.Value != "" {
		t.Errorf("search field after the in-flight reset = %+v (present %v), want present and empty", field, ok)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTopicSearchZeroStateUnchanged checks the Conversations column
// with an empty search field and no search run: it renders as before — the
// heading, the rows in server order with their actions, "No conversations
// yet" for an agent without conversations — the field is empty, no search
// request is sent and no search-state text shows.
func TestShellTopicSearchZeroStateUnchanged(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""),
			chatAgent("agt-2", "Writer", "openai", "gpt-4o", ""),
		)
		s.SetTopics("agt-1", releaseTopics("First chat", "Second chat")...)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	want := []string{"First chat", "Second chat"}
	if got := columnTitles(f.tt, want); !slices.Equal(got, want) {
		t.Errorf("conversations = %q, want %q in server order", got, want)
	}
	if got := len(buttonsNamed(f.tt, "Pin")); got != 2 {
		t.Errorf("Pin buttons = %d, want 2", got)
	}
	if got := len(buttonsNamed(f.tt, "Rename")); got != 2 {
		t.Errorf("Rename buttons = %d, want 2", got)
	}
	if got := len(buttonsNamed(f.tt, "Delete")); got != 2 {
		t.Errorf("Delete buttons = %d, want 2", got)
	}
	if got := len(buttonsNamed(f.tt, "Show more")); got != 0 {
		t.Errorf("Show more buttons with every conversation loaded = %d, want 0", got)
	}
	if field, ok := searchField(f.tt); !ok || field.Value != "" {
		t.Errorf("search field in the zero state = %+v (present %v), want present and empty", field, ok)
	}
	for _, unwanted := range []string{"No search results found.", "Loading conversations…", "Retry"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q shown in the zero search state; texts %q", unwanted, f.tt.Texts())
		}
	}
	if got := len(trpcRequestsFor(f.stub, "topic.searchTopics")); got != 0 {
		t.Errorf("topic.searchTopics requests in the zero search state = %d, want 0", got)
	}

	// An agent without conversations still shows the empty state with the
	// field above it.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents list", func() bool { return f.tt.HasExactText("Writer") })
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("click Writer: %v", err)
	}
	eventually(t, f.tt, "the empty conversations state", func() bool {
		return f.tt.HasExactText("No conversations yet")
	})
	if field, ok := searchField(f.tt); !ok || field.Value != "" {
		t.Errorf("search field over the empty state = %+v (present %v), want present and empty", field, ok)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellTopicSearch401RefreshesAndRetries checks the shell path of a 401
// on topic.searchTopics: the first search call is refused, the auth service
// refreshes the token once, and the retried call shows the results with the
// refreshed token.
func TestShellTopicSearch401RefreshesAndRetries(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", releaseTopics("Release notes", "Weekly sync")...)
		s.RequireSearchTopicsToken(sessiontest.NewAccessToken)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Release notes") })

	typeSearch(t, f.tt, "release")
	eventually(t, f.tt, "the search results after the token refresh", func() bool {
		return f.tt.HasExactText("Release notes") && !f.tt.HasExactText("Weekly sync")
	})
	reqs := trpcRequestsFor(f.stub, "topic.searchTopics")
	if len(reqs) != 2 {
		t.Fatalf("topic.searchTopics requests = %d, want 2 (401 then retry)", len(reqs))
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

// TestShellTopicSearchResultRowActions checks that the conversation actions
// work on the rows a search shows as they do on the list's rows: Rename
// swaps the result row's title for the new one, Pin turns its toggle to
// Unpin, and Delete removes the row — leaving "No search results found."
// when the last one goes — all through the same mutations as the list.
func TestShellTopicSearchResultRowActions(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("Release notes")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Release plan")},
			sessiontest.Topic{Id: "t-3", Title: strptr("Weekly sync")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Release notes") })

	typeSearch(t, f.tt, "release")
	eventually(t, f.tt, "the search results", func() bool {
		return f.tt.HasExactText("Release plan") && !f.tt.HasExactText("Weekly sync")
	})

	// Rename the second result.
	clickButtonNamed(t, f.tt, "Rename", 1)
	if _, ok := renameField(f.tt); !ok {
		t.Fatalf("rename field missing on the search result row; texts %q", f.tt.Texts())
	}
	replaceFieldText(f.tt, "Release roadmap")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the renamed result row", func() bool {
		_, editing := renameField(f.tt)
		return !editing && f.tt.HasExactText("Release roadmap") && !f.tt.HasExactText("Release plan") &&
			len(trpcRequestsFor(f.stub, "topic.updateTopic")) == 1
	})
	if !f.tt.HasExactText("Release notes") || f.tt.HasExactText("Weekly sync") {
		t.Errorf("the other result rows changed by the rename; texts %q", f.tt.Texts())
	}

	// Pin the first result.
	clickButtonNamed(t, f.tt, "Pin", 0)
	eventually(t, f.tt, "the pinned result row", func() bool {
		return len(buttonsNamed(f.tt, "Unpin")) == 1 && len(buttonsNamed(f.tt, "Pin")) == 1 &&
			len(trpcRequestsFor(f.stub, "topic.updateTopic")) == 2
	})

	// Delete the first result, then the last one.
	clickButtonNamed(t, f.tt, "Delete", 0)
	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	eventually(t, f.tt, "the first result deleted", func() bool {
		return !f.tt.HasExactText("Release notes") && f.tt.HasExactText("Release roadmap") &&
			len(buttonsNamed(f.tt, "Delete")) == 1 && len(trpcRequestsFor(f.stub, "topic.removeTopic")) == 1
	})
	clickButtonNamed(t, f.tt, "Delete", 0)
	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm on the last result: %v", err)
	}
	eventually(t, f.tt, "the empty search results", func() bool {
		return f.tt.HasExactText("No search results found.") && len(buttonsNamed(f.tt, "Delete")) == 0
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
