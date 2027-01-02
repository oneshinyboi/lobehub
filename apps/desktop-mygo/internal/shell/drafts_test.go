package shell

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// draftFixture returns a signed-in shell with two agents and three saved
// conversations for the draft tests: agt-1 "Researcher" has t-1 "First
// chat" and t-2 "Second chat", and agt-2 "Writer" has t-3 "Third chat".
func draftFixture(t *testing.T, configure func(*sessiontest.Server)) *sessionFixture {
	t.Helper()
	return newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."),
			chatAgent("agt-2", "Writer", "openai", "gpt-4o", "You write."),
		)
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetTopics("agt-2", sessiontest.Topic{Id: "t-3", Title: strptr("Third chat")})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")})
		s.SetMessages("t-2", sessiontest.Message{Id: "m-2", Role: "user", Content: strptr("Second question")})
		s.SetMessages("t-3", sessiontest.Message{Id: "m-3", Role: "user", Content: strptr("Third question")})
		if configure != nil {
			configure(s)
		}
	})
}

// waitConversations waits for the open chat's conversation rows titled
// titles to show in the Conversations column, with the list no longer
// loading: an open tab of the same name does not count, since the column
// reloads — showing "Loading conversations…" — when a new chat's first send
// creates its topic.
func waitConversations(t *testing.T, f *sessionFixture, titles ...string) {
	t.Helper()
	eventually(t, f.tt, "the conversations in the Conversations column", func() bool {
		if f.tt.HasExactText("Loading conversations…") {
			return false
		}
		return len(columnTitles(f.tt, titles)) == len(titles)
	})
}

// waitConversationColumn waits until the Conversations column shows the
// history's loaded list: the history finished loading, the column shows one
// row per loaded conversation with its title (or "No conversations yet"
// when there are none) and no "Loading conversations…". A tab of the same
// name, or a message of the same text, does not count as a row.
func waitConversationColumn(t *testing.T, f *sessionFixture) {
	t.Helper()
	eventually(t, f.tt, "the Conversations column loaded", func() bool {
		return f.sh.hist.State().TopicsStatus == history.Ready
	})
	topics := f.sh.hist.State().Topics
	if len(topics) == 0 {
		eventually(t, f.tt, "the empty Conversations column", func() bool {
			return hasEmptyTopicsRow(f.tt) && !f.tt.HasExactText("Loading conversations…")
		})
		return
	}
	titles := make([]string, 0, len(topics))
	for _, topic := range topics {
		titles = append(titles, history.TopicTitle(topic.Title))
	}
	waitConversations(t, f, titles...)
}

// openConversation clicks the conversation row titled title and waits for
// its messages and the enabled composer. It waits for the row to show in
// the Conversations column first.
func openConversation(t *testing.T, f *sessionFixture, title string) {
	t.Helper()
	waitConversations(t, f, title)
	if err := f.tt.Click(title); err != nil {
		t.Fatalf("click conversation %q: %v", title, err)
	}
	eventually(t, f.tt, "the conversation "+title+" with an enabled composer", func() bool {
		hs := headings(f.tt)
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled && len(hs) == 1 && hs[0] == title
	})
}

// focusComposer clicks the Message field.
func focusComposer(t *testing.T, f *sessionFixture) {
	t.Helper()
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
}

// typeComposer focuses the Message field and types text into it.
func typeComposer(t *testing.T, f *sessionFixture, text string) {
	t.Helper()
	focusComposer(t, f)
	f.tt.Type(text)
	f.tt.Frame()
}

// clearComposer empties the Message field through the user's keys.
func clearComposer(t *testing.T, f *sessionFixture) {
	t.Helper()
	focusComposer(t, f)
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Key(0, ui.KeyBackspace)
	f.tt.Frame()
}

// composerValue returns the Message field's text.
func composerValue(t *testing.T, f *sessionFixture) string {
	t.Helper()
	field, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message field missing; texts %q", f.tt.Texts())
	}
	return field.Value
}

// draftHintCount returns how many [Draft] hints the window shows.
func draftHintCount(tt *ui.Tester) int {
	n := 0
	for _, text := range tt.Texts() {
		if text == "[Draft]" {
			n++
		}
	}
	return n
}

// TestShellChatDraftSavedOnSwitchAndRestored checks that unsent composer
// text belongs to its conversation: typing in a saved conversation, a
// second saved conversation and the agent's new chat keeps three separate
// drafts, switching saves the text typed in the conversation being left and
// restores the target's draft, and returning shows the draft again.
func TestShellChatDraftSavedOnSwitchAndRestored(t *testing.T) {
	f := draftFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	if n := draftHintCount(f.tt); n != 0 {
		t.Fatalf("[Draft] hints before any typing = %d, want 0; texts %q", n, f.tt.Texts())
	}

	openConversation(t, f, "First chat")
	typeComposer(t, f, "draft for first")
	if got := composerValue(t, f); got != "draft for first" {
		t.Errorf("composer in First chat = %q, want %q", got, "draft for first")
	}
	if n := draftHintCount(f.tt); n != 1 {
		t.Errorf("[Draft] hints after typing in First chat = %d, want 1; texts %q", n, f.tt.Texts())
	}

	// Selecting another conversation leaves its own draft (none) in the
	// composer; the first conversation's draft stays behind.
	openConversation(t, f, "Second chat")
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer in Second chat = %q, want empty (First chat's draft must not appear)", got)
	}
	typeComposer(t, f, "draft for second")
	if n := draftHintCount(f.tt); n != 2 {
		t.Errorf("[Draft] hints after typing in both conversations = %d, want 2; texts %q", n, f.tt.Texts())
	}

	openConversation(t, f, "First chat")
	if got := composerValue(t, f); got != "draft for first" {
		t.Errorf("composer back in First chat = %q, want %q", got, "draft for first")
	}
	openConversation(t, f, "Second chat")
	if got := composerValue(t, f); got != "draft for second" {
		t.Errorf("composer back in Second chat = %q, want %q", got, "draft for second")
	}

	// The open agent's new chat is its own conversation with its own draft.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer in a new chat = %q, want empty", got)
	}
	typeComposer(t, f, "draft for new chat")
	if n := draftHintCount(f.tt); n != 2 {
		t.Errorf("[Draft] hints in the new chat = %d, want 2 (the two saved conversations only); texts %q", n, f.tt.Texts())
	}

	openConversation(t, f, "First chat")
	if got := composerValue(t, f); got != "draft for first" {
		t.Errorf("composer back in First chat after a new chat = %q, want %q", got, "draft for first")
	}
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat again: %v", err)
	}
	f.tt.Frame()
	if got := composerValue(t, f); got != "draft for new chat" {
		t.Errorf("composer back in the new chat = %q, want %q", got, "draft for new chat")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatDraftsSeparatePerAgent checks that two conversations of one
// agent and two agents' chats never share a draft, and closing and
// reopening a chat restores the agent's tabs — its conversation with its
// draft — and keeps the new-chat draft.
func TestShellChatDraftsSeparatePerAgent(t *testing.T) {
	f := draftFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")

	typeComposer(t, f, "researcher new draft")
	openConversation(t, f, "First chat")
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer in First chat = %q, want empty", got)
	}
	typeComposer(t, f, "researcher first draft")

	// Another agent's chat opens without any of Researcher's drafts.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents", func() bool {
		return f.tt.HasExactText("Researcher") && f.tt.HasExactText("Writer")
	})
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("open Writer: %v", err)
	}
	eventually(t, f.tt, "Writer's conversations", func() bool { return f.tt.HasExactText("Third chat") })
	if got := composerValue(t, f); got != "" {
		t.Errorf("Writer's new-chat composer = %q, want empty (Researcher's draft must not appear)", got)
	}
	if n := draftHintCount(f.tt); n != 0 {
		t.Errorf("Writer's conversations show %d [Draft] hints, want 0; texts %q", n, f.tt.Texts())
	}
	openConversation(t, f, "Third chat")
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer in Third chat = %q, want empty (Researcher's draft must not appear)", got)
	}
	typeComposer(t, f, "writer third draft")

	// Reopening Researcher restores its open tab — First chat, its
	// conversation and draft — without Writer's draft; the New chat
	// control brings back its new-chat draft.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("reopen Researcher: %v", err)
	}
	waitConversations(t, f, "First chat", "Second chat")
	if got := composerValue(t, f); got != "researcher first draft" {
		t.Errorf("Researcher's restored tab composer after reopening = %q, want %q", got, "researcher first draft")
	}
	if n := draftHintCount(f.tt); n != 1 {
		t.Errorf("Researcher's [Draft] hints after reopening = %d, want 1; texts %q", n, f.tt.Texts())
	}
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat after reopening: %v", err)
	}
	f.tt.Frame()
	if got := composerValue(t, f); got != "researcher new draft" {
		t.Errorf("Researcher's new-chat composer after reopening = %q, want %q", got, "researcher new draft")
	}
	openConversation(t, f, "First chat")
	if got := composerValue(t, f); got != "researcher first draft" {
		t.Errorf("composer back in First chat = %q, want %q", got, "researcher first draft")
	}
	openConversation(t, f, "Second chat")
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer in Second chat = %q, want empty", got)
	}

	// Writer's restored tab is its saved conversation with its draft; its
	// new chat is still empty.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents", func() bool { return f.tt.HasExactText("Writer") })
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("reopen Writer: %v", err)
	}
	eventually(t, f.tt, "Writer's conversations", func() bool { return f.tt.HasExactText("Third chat") })
	if got := composerValue(t, f); got != "writer third draft" {
		t.Errorf("Writer's restored tab composer after reopening = %q, want %q", got, "writer third draft")
	}
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat after reopening: %v", err)
	}
	f.tt.Frame()
	if got := composerValue(t, f); got != "" {
		t.Errorf("Writer's new-chat composer after reopening = %q, want empty", got)
	}
	openConversation(t, f, "Third chat")
	if got := composerValue(t, f); got != "writer third draft" {
		t.Errorf("composer back in Third chat = %q, want %q", got, "writer third draft")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatDraftClearedOnSendOnlyForSentConversation checks that sending
// clears the draft of the conversation it was sent from — the composer
// empties and the row loses its [Draft] hint — while another conversation's
// draft stays, and sending in the new chat clears only the new chat's draft.
func TestShellChatDraftClearedOnSendOnlyForSentConversation(t *testing.T) {
	f := draftFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("Reply")
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	openConversation(t, f, "First chat")
	typeComposer(t, f, "keep this draft")
	openConversation(t, f, "Second chat")
	typeComposer(t, f, "send this")
	if n := draftHintCount(f.tt); n != 2 {
		t.Fatalf("[Draft] hints before sending = %d, want 2; texts %q", n, f.tt.Texts())
	}

	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, f.tt, "the reply in Second chat", func() bool {
		return len(f.stub.ChatRequests()) == 1 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Reply")
	})
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer after sending = %q, want empty", got)
	}
	if n := draftHintCount(f.tt); n != 1 {
		t.Errorf("[Draft] hints after sending in Second chat = %d, want 1 (First chat's); texts %q", n, f.tt.Texts())
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-2")); got != "" {
		t.Errorf("Second chat's draft after sending = %q, want empty", got)
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-1")); got != "keep this draft" {
		t.Errorf("First chat's draft after sending in Second chat = %q, want %q", got, "keep this draft")
	}
	openConversation(t, f, "First chat")
	if got := composerValue(t, f); got != "keep this draft" {
		t.Errorf("composer back in First chat = %q, want %q", got, "keep this draft")
	}

	// Sending in the open agent's new chat clears only the new chat's draft.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	typeComposer(t, f, "send the new chat")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send in the new chat: %v", err)
	}
	eventually(t, f.tt, "the reply in the new chat", func() bool {
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek()
	})
	waitConversations(t, f, "First chat", "Second chat")
	if got := f.sh.draftText(draftKey("agt-1", "")); got != "" {
		t.Errorf("new chat's draft after sending = %q, want empty", got)
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-1")); got != "keep this draft" {
		t.Errorf("First chat's draft after sending in the new chat = %q, want %q", got, "keep this draft")
	}
	if n := draftHintCount(f.tt); n != 1 {
		t.Errorf("[Draft] hints after sending in the new chat = %d, want 1; texts %q", n, f.tt.Texts())
	}
}

// TestShellChatDraftClearedWhenComposerEmptied checks that deleting the
// composer's text to empty removes the conversation's draft: its [Draft]
// hint goes away and the draft is not restored when returning to the
// conversation, and a whitespace-only composer holds no draft.
func TestShellChatDraftClearedWhenComposerEmptied(t *testing.T) {
	f := draftFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	openConversation(t, f, "First chat")
	typeComposer(t, f, "typed draft")
	if n := draftHintCount(f.tt); n != 1 {
		t.Fatalf("[Draft] hints after typing = %d, want 1; texts %q", n, f.tt.Texts())
	}

	clearComposer(t, f)
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer after clearing = %q, want empty", got)
	}
	if n := draftHintCount(f.tt); n != 0 {
		t.Errorf("[Draft] hints after clearing the composer = %d, want 0; texts %q", n, f.tt.Texts())
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-1")); got != "" {
		t.Errorf("First chat's draft after clearing the composer = %q, want empty", got)
	}

	// Spaces alone are trimmed-empty: no draft, no [Draft] hint.
	typeComposer(t, f, "   ")
	if n := draftHintCount(f.tt); n != 0 {
		t.Errorf("[Draft] hints with a whitespace-only composer = %d, want 0; texts %q", n, f.tt.Texts())
	}
	clearComposer(t, f)

	openConversation(t, f, "Second chat")
	openConversation(t, f, "First chat")
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer back in First chat = %q, want empty (the emptied draft is gone)", got)
	}

	// The new chat's draft clears the same way.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	typeComposer(t, f, "new chat draft")
	clearComposer(t, f)
	openConversation(t, f, "First chat")
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat again: %v", err)
	}
	f.tt.Frame()
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer back in the new chat = %q, want empty", got)
	}
}

// TestShellChatDraftHintOnConversationRow checks the red [Draft] hint: a
// conversation row holding a draft shows the red text [Draft] before its
// title, rows without drafts show none, clicking a row still selects the
// conversation, and the row's rename field and delete confirmation keep
// today's states.
func TestShellChatDraftHintOnConversationRow(t *testing.T) {
	f := draftFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	openConversation(t, f, "First chat")
	typeComposer(t, f, "a draft")

	if n := draftHintCount(f.tt); n != 1 {
		t.Fatalf("[Draft] hints with one draft = %d, want 1; texts %q", n, f.tt.Texts())
	}
	hint, ok := f.tt.Find("[Draft]")
	if !ok {
		t.Fatalf("[Draft] hint missing; texts %q", f.tt.Texts())
	}
	// The conversation row's title text (not the chat header's heading).
	var title ui.Rect
	foundTitle := false
	for _, a := range f.tt.AccessAll() {
		if a.Role == ui.RoleText && a.Name == "First chat" {
			title = a.Bounds
			foundTitle = true
			break
		}
	}
	if !foundTitle {
		t.Fatalf("conversation title missing; access %+v", f.tt.AccessAll())
	}
	if hint.X+hint.W > title.X+0.5 {
		t.Errorf("[Draft] hint box %+v is not left of the title box %+v", hint, title)
	}
	if dy := hint.Center().Y - title.Center().Y; dy < -4 || dy > 4 {
		t.Errorf("[Draft] hint center y=%.1f is not on the title row center y=%.1f", hint.Center().Y, title.Center().Y)
	}
	img := f.tt.Image()
	red := false
	for y := int(hint.Y); y < int(hint.Y+hint.H) && !red; y++ {
		for x := int(hint.X); x < int(hint.X+hint.W); x++ {
			c := img.RGBAAt(x, y)
			if int(c.R) > int(c.G)+60 && int(c.R) > int(c.B)+60 {
				red = true
				break
			}
		}
	}
	if !red {
		t.Errorf("[Draft] hint is not drawn in the error colour (red); bounds %+v", hint)
	}

	// Clicking a row without a draft still selects its conversation.
	if err := f.tt.Click("Second chat"); err != nil {
		t.Fatalf("click Second chat: %v", err)
	}
	eventually(t, f.tt, "Second chat selected", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Second chat"
	})
	// Returning to the drafted conversation shows its draft again.
	openConversation(t, f, "First chat")
	if got := composerValue(t, f); got != "a draft" {
		t.Errorf("composer back in First chat = %q, want %q", got, "a draft")
	}

	// The delete confirmation keeps today's state: title and Confirm/Cancel,
	// without the [Draft] hint.
	chooseTopicRowAction(t, f.tt, "First chat", "Delete")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Confirm"); !ok {
		t.Fatalf("Confirm missing in the delete confirmation; texts %q", f.tt.Texts())
	}
	if n := draftHintCount(f.tt); n != 0 {
		t.Errorf("[Draft] hints in the delete confirmation = %d, want 0; texts %q", n, f.tt.Texts())
	}
	if !f.tt.HasExactText("First chat") || !f.tt.HasExactText("Second chat") {
		t.Errorf("conversation titles missing in the delete confirmation; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if n := draftHintCount(f.tt); n != 1 {
		t.Errorf("[Draft] hints after cancelling the delete = %d, want 1; texts %q", n, f.tt.Texts())
	}

	// The rename field keeps today's state: the title field with the title,
	// without the [Draft] hint; Escape restores the row.
	chooseTopicRowAction(t, f.tt, "First chat", "Rename")
	field, ok := f.tt.AccessByRole(ui.RoleTextField, "Conversation title")
	if !ok || field.Value != "First chat" {
		t.Fatalf("rename field = %+v (present %v), want value First chat; texts %q", field, ok, f.tt.Texts())
	}
	if n := draftHintCount(f.tt); n != 0 {
		t.Errorf("[Draft] hints in the rename field row = %d, want 0; texts %q", n, f.tt.Texts())
	}
	f.tt.Key(0, ui.KeyEscape)
	f.tt.Frame()
	if n := draftHintCount(f.tt); n != 1 {
		t.Errorf("[Draft] hints after cancelling the rename = %d, want 1; texts %q", n, f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellDraftsPersistedAndRestoredByNewShell checks drafts.json beside
// config.json: a change is written with mode 0600 and a freshly started shell
// on the same directory restores the drafts — the new-chat draft and the
// saved conversation's draft, with its [Draft] hint.
func TestShellDraftsPersistedAndRestoredByNewShell(t *testing.T) {
	dir := t.TempDir()
	configure := func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")})
	}
	first := newSessionFixtureIn(t, dir, configure)
	openChat(t, first, "Researcher")
	waitConversations(t, first, "First chat", "Second chat")
	typeComposer(t, first, "new chat draft")
	openConversation(t, first, "First chat")
	typeComposer(t, first, "first chat draft")

	path := filepath.Join(dir, DraftsFileName)
	if got := DraftsPath(first.svc.ConfigPath()); got != path {
		t.Fatalf("DraftsPath = %q, want %q beside config.json", got, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("drafts.json not written: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("drafts.json mode = %o, want 600", perm)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read drafts.json: %v", err)
	}
	for _, want := range []string{"new chat draft", "first chat draft"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("drafts.json does not hold %q: %s", want, data)
		}
	}
	var stored map[string]draftEntry
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatalf("drafts.json is not the drafts JSON: %v\n%s", err, data)
	}
	if got := stored[draftKey("agt-1", "")].Text; got != "new chat draft" {
		t.Errorf("new-chat draft in drafts.json = %q, want %q", got, "new chat draft")
	}
	if got := stored[draftKey("agt-1", "t-1")].Text; got != "first chat draft" {
		t.Errorf("First chat's draft in drafts.json = %q, want %q", got, "first chat draft")
	}
	if got := len(stored); got != 2 {
		t.Errorf("drafts.json holds %d drafts, want 2", got)
	}

	// A freshly started shell on the same directory restores the drafts.
	second := newSessionFixtureIn(t, dir, configure)
	openChat(t, second, "Researcher")
	waitConversations(t, second, "First chat", "Second chat")
	if got := composerValue(t, second); got != "new chat draft" {
		t.Errorf("restored new-chat composer = %q, want %q", got, "new chat draft")
	}
	if n := draftHintCount(second.tt); n != 1 {
		t.Errorf("restored [Draft] hints = %d, want 1; texts %q", n, second.tt.Texts())
	}
	openConversation(t, second, "First chat")
	if got := composerValue(t, second); got != "first chat draft" {
		t.Errorf("restored First chat composer = %q, want %q", got, "first chat draft")
	}
	openConversation(t, second, "Second chat")
	if got := composerValue(t, second); got != "" {
		t.Errorf("restored Second chat composer = %q, want empty", got)
	}
}

// TestShellDraftsCappedAt50DropsOldest checks the draft cap: drafts.json
// holding 50 drafts restores them, and a new draft typed past the cap drops
// the oldest draft both in memory and in the file, keeping 50.
func TestShellDraftsCappedAt50DropsOldest(t *testing.T) {
	dir := t.TempDir()
	topics := make([]sessiontest.Topic, 0, MaxDrafts)
	for i := 0; i < MaxDrafts; i++ {
		title := fmt.Sprintf("Chat %02d", i)
		topics = append(topics, sessiontest.Topic{Id: fmt.Sprintf("t-%02d", i), Title: &title})
	}
	file := map[string]draftEntry{}
	for i := 0; i < MaxDrafts; i++ {
		file[draftKey("agt-1", fmt.Sprintf("t-%02d", i))] = draftEntry{
			Text:      fmt.Sprintf("draft %02d", i),
			UpdatedAt: int64(1000 + i),
		}
	}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, DraftsFileName), data, 0o600); err != nil {
		t.Fatal(err)
	}

	f := newSessionFixtureIn(t, dir, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", topics...)
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Chat 00", "Chat 49")
	if got := len(f.sh.drafts); got != MaxDrafts {
		t.Fatalf("drafts loaded = %d, want %d", got, MaxDrafts)
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-00")); got != "draft 00" {
		t.Fatalf("oldest loaded draft = %q, want %q", got, "draft 00")
	}

	// A new draft typed in the new chat, past the cap, drops the oldest
	// (Chat 00's).
	typeComposer(t, f, "newest draft")
	if got := len(f.sh.drafts); got != MaxDrafts {
		t.Errorf("drafts kept after a new one = %d, want %d (cap)", got, MaxDrafts)
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-00")); got != "" {
		t.Errorf("oldest draft after the cap = %q, want it dropped", got)
	}
	if got := f.sh.draftText(draftKey("agt-1", "")); got != "newest draft" {
		t.Errorf("newest draft after the cap = %q, want %q", got, "newest draft")
	}
	if n := draftHintCount(f.tt); n != MaxDrafts-1 {
		t.Errorf("[Draft] hints after the cap = %d, want %d; texts %q", n, MaxDrafts-1, f.tt.Texts())
	}

	raw, err := os.ReadFile(filepath.Join(dir, DraftsFileName))
	if err != nil {
		t.Fatalf("read drafts.json: %v", err)
	}
	var stored map[string]draftEntry
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("drafts.json is not the drafts JSON: %v\n%s", err, raw)
	}
	if got := len(stored); got != MaxDrafts {
		t.Errorf("drafts.json holds %d drafts, want %d (cap)", got, MaxDrafts)
	}
	if _, ok := stored[draftKey("agt-1", "t-00")]; ok {
		t.Errorf("drafts.json still holds the oldest draft t-00")
	}
	if got := stored[draftKey("agt-1", "")].Text; got != "newest draft" {
		t.Errorf("drafts.json newest draft = %q, want %q", got, "newest draft")
	}
}

// TestShellDraftsWriteFailureKeepsInMemoryDraft checks that a failed
// drafts.json write keeps the in-memory draft: the [Draft] hint shows and
// switching conversations restores the draft, without crashing, and no
// temporary file is left behind.
func TestShellDraftsWriteFailureKeepsInMemoryDraft(t *testing.T) {
	f := draftFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	path := DraftsPath(f.svc.ConfigPath())
	// A directory at drafts.json's path makes every write fail.
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}

	openConversation(t, f, "First chat")
	typeComposer(t, f, "kept in memory")
	if got := f.sh.draftText(draftKey("agt-1", "t-1")); got != "kept in memory" {
		t.Errorf("in-memory draft after a failed write = %q, want %q", got, "kept in memory")
	}
	if n := draftHintCount(f.tt); n != 1 {
		t.Errorf("[Draft] hints after a failed write = %d, want 1; texts %q", n, f.tt.Texts())
	}
	openConversation(t, f, "Second chat")
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer in Second chat = %q, want empty", got)
	}
	openConversation(t, f, "First chat")
	if got := composerValue(t, f); got != "kept in memory" {
		t.Errorf("composer back in First chat after a failed write = %q, want %q", got, "kept in memory")
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "."+DraftsFileName+".") && strings.HasSuffix(name, ".tmp") {
			t.Errorf("temporary file %q left behind after a failed write", name)
		}
	}
}

// TestShellChatDraftDeletedWithConversation checks that deleting a
// conversation drops its draft — a non-selected row's draft leaves the store
// and drafts.json — and that deleting the selected conversation returns to
// the new chat with the agent's new-chat draft in the composer.
func TestShellChatDraftDeletedWithConversation(t *testing.T) {
	f := draftFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	typeComposer(t, f, "new chat draft")
	openConversation(t, f, "First chat")
	typeComposer(t, f, "first draft")
	openConversation(t, f, "Second chat")
	typeComposer(t, f, "second draft")

	// Delete the non-selected First chat row: its draft goes.
	chooseTopicRowAction(t, f.tt, "First chat", "Delete")
	clickButtonNamed(t, f.tt, "Confirm", 0)
	eventually(t, f.tt, "First chat removed", func() bool {
		return !f.tt.HasExactText("First chat") && f.sh.chatTopicBusy.Peek() == ""
	})
	if got := f.sh.draftText(draftKey("agt-1", "t-1")); got != "" {
		t.Errorf("deleted conversation's draft = %q, want empty", got)
	}
	if n := draftHintCount(f.tt); n != 1 {
		t.Errorf("[Draft] hints after deleting First chat = %d, want 1 (Second chat); texts %q", n, f.tt.Texts())
	}

	// Delete the selected Second chat: back to the new chat, whose draft
	// fills the composer.
	chooseTopicRowAction(t, f.tt, "Second chat", "Delete")
	clickButtonNamed(t, f.tt, "Confirm", 0)
	eventually(t, f.tt, "the deleted conversation and the new chat", func() bool {
		hs := headings(f.tt)
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled && len(hs) == 1 && hs[0] == "Researcher"
	})
	if got := f.sh.draftText(draftKey("agt-1", "t-2")); got != "" {
		t.Errorf("deleted selected conversation's draft = %q, want empty", got)
	}
	if got := composerValue(t, f); got != "new chat draft" {
		t.Errorf("composer after deleting the selected conversation = %q, want %q", got, "new chat draft")
	}
}

// TestShellChatEditFillsComposerAsDraft checks that Edit still fills the
// composer with the message's text and that the filled text is the open
// conversation's draft like typed text: the row shows [Draft], leaving and
// returning restores it.
func TestShellChatEditFillsComposerAsDraft(t *testing.T) {
	f := draftFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("Reply")
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	openConversation(t, f, "First chat")
	sendChatMessage(t, f, "Second question")
	eventually(t, f.tt, "the reply", func() bool {
		return len(f.stub.ChatRequests()) == 1 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Reply") && len(f.sh.chatMessages.Peek()) == 3
	})

	clickMessageButtonNamed(t, f.tt, "Edit", 0)
	eventually(t, f.tt, "the composer filled by Edit", func() bool {
		return composerValue(t, f) == "Second question"
	})
	if got := f.sh.draftText(draftKey("agt-1", "t-1")); got != "Second question" {
		t.Errorf("draft after Edit = %q, want %q", got, "Second question")
	}
	if n := draftHintCount(f.tt); n != 1 {
		t.Errorf("[Draft] hints after Edit = %d, want 1; texts %q", n, f.tt.Texts())
	}
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer in the new chat = %q, want empty", got)
	}
	openConversation(t, f, "First chat")
	if got := composerValue(t, f); got != "Second question" {
		t.Errorf("composer back in First chat = %q, want the edited text %q", got, "Second question")
	}
}
