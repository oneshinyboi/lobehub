package shell

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// historyServerConfig configures the stub with two agents — agt-1
// "Researcher" and agt-2 "Writer" — each with a model, and a reply.
func historyServerConfig(s *sessiontest.Server) {
	s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	s.SetAgents(
		chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."),
		chatAgent("agt-2", "Writer", "openai", "gpt-4o", "You write."),
	)
	s.SetChatChunks("Reply received.")
}

// newInputHistorySession returns a signed-in shell on dir (a fresh temporary
// directory when dir is ""), with historyServerConfig's agents.
func newInputHistorySession(t *testing.T, dir string) *sessionFixture {
	t.Helper()
	if dir == "" {
		dir = t.TempDir()
	}
	return newSessionFixtureIn(t, dir, historyServerConfig)
}

// writeHistoryEntries writes history.json into dir holding the agents'
// prompts, newest first, as the shell writes them.
func writeHistoryEntries(t *testing.T, dir string, agents map[string][]string) {
	t.Helper()
	stored := map[string][]inputHistoryEntry{}
	for agentId, texts := range agents {
		entries := make([]inputHistoryEntry, 0, len(texts))
		for i, text := range texts {
			entries = append(entries, inputHistoryEntry{Text: text, SentAt: int64(100000 - i)})
		}
		stored[agentId] = entries
	}
	data, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, InputHistoryFileName), append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
}

// readHistoryEntries reads dir's history.json as the shell writes it.
func readHistoryEntries(t *testing.T, dir string) map[string][]inputHistoryEntry {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, InputHistoryFileName))
	if err != nil {
		t.Fatalf("read history.json: %v", err)
	}
	var stored map[string][]inputHistoryEntry
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatalf("decode history.json: %v\n%s", err, data)
	}
	return stored
}

// historyTexts returns entries' texts in order.
func historyTexts(entries []inputHistoryEntry) []string {
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry.Text)
	}
	return out
}

// historyPopupRows returns the rows of the input-history popup in order as
// assistive technology reads them, and whether the popup shows at all.
func historyPopupRows(tt *ui.Tester) ([]ui.AccessInfo, bool) {
	list, ok := tt.AccessByRole(ui.RoleList, "Input history")
	if !ok {
		return nil, false
	}
	var rows []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleListItem && a.ParentID == list.ID {
			rows = append(rows, a)
		}
	}
	return rows, true
}

// historyPopupNames returns the row labels of the input-history popup in
// order.
func historyPopupNames(tt *ui.Tester) []string {
	rows, _ := historyPopupRows(tt)
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.Name)
	}
	return out
}

// historyActiveRow returns the label of the input-history popup's
// selected row, "" when none is selected.
func historyActiveRow(tt *ui.Tester) string {
	rows, _ := historyPopupRows(tt)
	for _, row := range rows {
		if row.Selected {
			return row.Name
		}
	}
	return ""
}

// sendPromptByEnter focuses the composer, types text and sends it with
// Enter, waiting for the reply to finish.
func sendPromptByEnter(t *testing.T, f *sessionFixture, text string) {
	t.Helper()
	before := len(f.stub.ChatRequests())
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type(text)
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, fmt.Sprintf("the reply to %q", text), func() bool {
		return len(f.stub.ChatRequests()) == before+1 && !f.sh.chatStreaming.Peek()
	})
}

// TestShellInputHistoryRecordsSentPrompts checks that sending from the
// composer records the trimmed prompt at the front of the open agent's
// history in history.json beside drafts.json, mode 0600: newest first with
// its sentAt, the same trimmed prompt moved to the front instead of
// duplicated, and a blank composer recording nothing.
func TestShellInputHistoryRecordsSentPrompts(t *testing.T) {
	dir := t.TempDir()
	f := newInputHistorySession(t, dir)
	path := filepath.Join(dir, InputHistoryFileName)
	if got := InputHistoryPath(f.svc.ConfigPath()); got != path {
		t.Fatalf("InputHistoryPath = %q, want %q", got, path)
	}
	if got, want := filepath.Dir(path), filepath.Dir(DraftsPath(f.svc.ConfigPath())); got != want {
		t.Errorf("history.json's directory = %q, want drafts.json's %q", got, want)
	}
	openChat(t, f, "Researcher")

	// The prompt is recorded trimmed.
	sendPromptByEnter(t, f, "  first prompt  ")
	if got, want := historyTexts(f.sh.inputHistoryEntries()), []string{"first prompt"}; !slices.Equal(got, want) {
		t.Errorf("history after the first send = %q, want %q", got, want)
	}
	stored := readHistoryEntries(t, dir)
	entries := stored["agt-1"]
	if len(entries) != 1 || entries[0].Text != "first prompt" {
		t.Fatalf("history.json agt-1 = %+v, want one entry first prompt", entries)
	}
	if entries[0].SentAt <= 0 {
		t.Errorf("history.json sentAt = %d, want a timestamp", entries[0].SentAt)
	}
	if len(stored) != 1 {
		t.Errorf("history.json holds %d agents, want 1; %v", len(stored), stored)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat history.json: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("history.json mode = %o, want 600", perm)
	}

	// A later send goes in front, newest first.
	sendPromptByEnter(t, f, "second prompt")
	entries = readHistoryEntries(t, dir)["agt-1"]
	if got, want := historyTexts(entries), []string{"second prompt", "first prompt"}; !slices.Equal(got, want) {
		t.Errorf("history after the second send = %q, want %q", got, want)
	}
	if entries[0].SentAt <= entries[1].SentAt {
		t.Errorf("sentAt = %d then %d, want newest first", entries[0].SentAt, entries[1].SentAt)
	}

	// The same trimmed text moves to the front instead of duplicating.
	sendPromptByEnter(t, f, "first prompt")
	if got, want := historyTexts(readHistoryEntries(t, dir)["agt-1"]),
		[]string{"first prompt", "second prompt"}; !slices.Equal(got, want) {
		t.Errorf("history after resending the first prompt = %q, want %q", got, want)
	}
	sendPromptByEnter(t, f, " second prompt ")
	if got, want := historyTexts(readHistoryEntries(t, dir)["agt-1"]),
		[]string{"second prompt", "first prompt"}; !slices.Equal(got, want) {
		t.Errorf("history after resending the second prompt trimmed = %q, want %q", got, want)
	}

	// A blank composer sends and records nothing.
	typeComposer(t, f, "   ")
	f.tt.Key(0, ui.KeyEnter)
	f.tt.Frame()
	if got, want := historyTexts(readHistoryEntries(t, dir)["agt-1"]),
		[]string{"second prompt", "first prompt"}; !slices.Equal(got, want) {
		t.Errorf("history after Enter on a blank composer = %q, want %q", got, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellInputHistoryPerAgentAndPerConversation checks that the history
// is the open agent's whatever conversation a prompt was sent in — the
// new chat and a saved conversation share the agent's entries — and that
// another agent has its own history in history.json.
func TestShellInputHistoryPerAgentAndPerConversation(t *testing.T) {
	dir := t.TempDir()
	f := newSessionFixtureIn(t, dir, func(s *sessiontest.Server) {
		historyServerConfig(s)
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetTopics("agt-2", sessiontest.Topic{Id: "t-3", Title: strptr("Third chat")})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")})
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	openConversation(t, f, "First chat")
	sendPromptByEnter(t, f, "in first chat")
	if got, want := historyTexts(f.sh.inputHistoryEntries()), []string{"in first chat"}; !slices.Equal(got, want) {
		t.Errorf("history in First chat = %q, want %q", got, want)
	}

	// A new chat of the same agent records into the same history.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	sendPromptByEnter(t, f, "in new chat")
	if got, want := historyTexts(f.sh.inputHistoryEntries()),
		[]string{"in new chat", "in first chat"}; !slices.Equal(got, want) {
		t.Errorf("history after the new chat = %q, want %q", got, want)
	}

	// Another agent's chat opens with its own (empty) history.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents", func() bool { return f.tt.HasExactText("Writer") })
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("open Writer: %v", err)
	}
	eventually(t, f.tt, "Writer's conversation", func() bool { return f.tt.HasExactText("Third chat") })
	if got := f.sh.inputHistoryEntries(); len(got) != 0 {
		t.Errorf("Writer's history = %v, want empty", historyTexts(got))
	}
	focusComposer(t, f)
	f.tt.Key(0, ui.KeyUp)
	if _, ok := historyPopupRows(f.tt); ok {
		t.Errorf("popup opened for Writer with no history")
	}

	sendPromptByEnter(t, f, "writer prompt")
	stored := readHistoryEntries(t, dir)
	if got, want := historyTexts(stored["agt-1"]),
		[]string{"in new chat", "in first chat"}; !slices.Equal(got, want) {
		t.Errorf("history.json agt-1 = %q, want %q (Writer's send must not touch it)", got, want)
	}
	if got, want := historyTexts(stored["agt-2"]), []string{"writer prompt"}; !slices.Equal(got, want) {
		t.Errorf("history.json agt-2 = %q, want %q", got, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellInputHistoryLoadsFromFileAndListsAboveComposer checks that
// history.json is read at start-up — each agent's entries newest first,
// blank ones dropped — and that ArrowUp on the empty composer opens the
// input-history popup above the composer listing the open agent's entries
// as rows labelled by their text, the most recent one active first.
func TestShellInputHistoryLoadsFromFileAndListsAboveComposer(t *testing.T) {
	dir := t.TempDir()
	const historyJSON = `{
  "agt-1": [
    {"text": "newest prompt", "sentAt": 3000},
    {"text": "middle prompt", "sentAt": 2000},
    {"text": "oldest prompt", "sentAt": 1000},
    {"text": "   ", "sentAt": 500},
    {"text": "stamped prompt", "sentAt": "2026-01-01T00:00:00Z"}
  ],
  "agt-2": [
    {"text": "writer prompt", "sentAt": 4000}
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, InputHistoryFileName), []byte(historyJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	f := newInputHistorySession(t, dir)
	openChat(t, f, "Researcher")
	want := []string{"newest prompt", "middle prompt", "oldest prompt", "stamped prompt"}
	if got := historyTexts(f.sh.inputHistoryEntries()); !slices.Equal(got, want) {
		t.Fatalf("loaded history = %q, want %q", got, want)
	}

	focusComposer(t, f)
	f.tt.Key(0, ui.KeyUp)
	rows, ok := historyPopupRows(f.tt)
	if !ok {
		t.Fatalf("input-history popup missing after ArrowUp; access %+v", f.tt.AccessAll())
	}
	if got := historyPopupNames(f.tt); !slices.Equal(got, want) {
		t.Fatalf("popup rows = %q, want %q", got, want)
	}
	if !rows[0].Selected {
		t.Errorf("row 0 is not active first; rows %+v", rows)
	}
	for i, row := range rows[1:] {
		if row.Selected {
			t.Errorf("row %d %q is active too; only row 0 should be", i+1, row.Name)
		}
	}

	// The popup sits above the composer.
	composer, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message field missing; texts %q", f.tt.Texts())
	}
	for _, row := range rows {
		if row.Bounds.Y+row.Bounds.H > composer.Bounds.Y+0.5 {
			t.Errorf("row %q at y=%.1f..%.1f is not above the composer at y=%.1f",
				row.Name, row.Bounds.Y, row.Bounds.Y+row.Bounds.H, composer.Bounds.Y)
		}
	}

	// Only the open agent's entries show.
	for _, name := range historyPopupNames(f.tt) {
		if strings.Contains(name, "writer") {
			t.Errorf("another agent's entry %q listed", name)
		}
	}
	if f.tt.HasExactText("writer prompt") {
		t.Errorf("Writer's prompt shown in Researcher's popup; texts %q", f.tt.Texts())
	}

	// Escape closes the popup, leaving the composer empty.
	f.tt.Key(0, ui.KeyEscape)
	if _, ok := historyPopupRows(f.tt); ok {
		t.Errorf("input-history popup still open after Escape")
	}
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer after Escape = %q, want empty", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellInputHistoryNavigation checks the popup's keys: ArrowUp moves
// the active row to the next older entry and stays on the last one,
// ArrowDown moves it to the next newer entry, and from the most recent
// row closes the popup leaving the composer empty.
func TestShellInputHistoryNavigation(t *testing.T) {
	dir := t.TempDir()
	writeHistoryEntries(t, dir, map[string][]string{
		"agt-1": {"newest prompt", "middle prompt", "oldest prompt"},
	})
	f := newInputHistorySession(t, dir)
	openChat(t, f, "Researcher")
	focusComposer(t, f)

	f.tt.Key(0, ui.KeyUp)
	if got := historyActiveRow(f.tt); got != "newest prompt" {
		t.Fatalf("active row when opened = %q, want newest prompt", got)
	}
	f.tt.Key(0, ui.KeyUp)
	if got := historyActiveRow(f.tt); got != "middle prompt" {
		t.Errorf("active row after ArrowUp = %q, want middle prompt", got)
	}
	f.tt.Key(0, ui.KeyUp)
	if got := historyActiveRow(f.tt); got != "oldest prompt" {
		t.Errorf("active row after second ArrowUp = %q, want oldest prompt", got)
	}
	// ArrowUp on the last entry stays there.
	f.tt.Key(0, ui.KeyUp)
	if got := historyActiveRow(f.tt); got != "oldest prompt" {
		t.Errorf("active row after ArrowUp on the last entry = %q, want oldest prompt", got)
	}

	f.tt.Key(0, ui.KeyDown)
	if got := historyActiveRow(f.tt); got != "middle prompt" {
		t.Errorf("active row after ArrowDown = %q, want middle prompt", got)
	}
	f.tt.Key(0, ui.KeyDown)
	if got := historyActiveRow(f.tt); got != "newest prompt" {
		t.Errorf("active row after second ArrowDown = %q, want newest prompt", got)
	}
	// ArrowDown on the most recent row closes the popup; the composer stays
	// empty.
	f.tt.Key(0, ui.KeyDown)
	if _, ok := historyPopupRows(f.tt); ok {
		t.Errorf("popup still open after ArrowDown from the most recent row")
	}
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer after closing with ArrowDown = %q, want empty", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellInputHistoryRecallsByEnterTabAndClick checks that Enter or Tab
// on the active row puts its text in the composer and closes the popup,
// keeping the focus in the field so the text can be edited and sent, and
// that clicking a row recalls it the same way.
func TestShellInputHistoryRecallsByEnterTabAndClick(t *testing.T) {
	dir := t.TempDir()
	writeHistoryEntries(t, dir, map[string][]string{
		"agt-1": {"newest prompt", "middle prompt", "oldest prompt"},
	})
	f := newInputHistorySession(t, dir)
	openChat(t, f, "Researcher")
	focusComposer(t, f)

	// Enter recalls the active entry.
	f.tt.Key(0, ui.KeyUp)
	f.tt.Key(0, ui.KeyUp)
	if got := historyActiveRow(f.tt); got != "middle prompt" {
		t.Fatalf("active row = %q, want middle prompt", got)
	}
	f.tt.Key(0, ui.KeyEnter)
	if got := composerValue(t, f); got != "middle prompt" {
		t.Errorf("composer after Enter recall = %q, want middle prompt", got)
	}
	if _, ok := historyPopupRows(f.tt); ok {
		t.Errorf("popup still open after Enter recall")
	}
	if got := len(f.stub.ChatRequests()); got != 0 {
		t.Errorf("Enter on the popup sent %d chat requests, want none", got)
	}
	if !f.tt.Focused("Message") {
		t.Errorf("focus left the Message field after Enter recall")
	}

	// The recalled text is editable and can be sent.
	f.tt.Type("!")
	if got := composerValue(t, f); got != "middle prompt!" {
		t.Errorf("composer after editing the recalled text = %q, want middle prompt!", got)
	}
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the recalled prompt to send", func() bool {
		return len(f.stub.ChatRequests()) == 1 && !f.sh.chatStreaming.Peek() && composerValue(t, f) == ""
	})
	bodies := sentBodies(t, f.stub)
	msgs := bodies[len(bodies)-1].Messages
	if got := msgs[len(msgs)-1].Content; got != "middle prompt!" {
		t.Errorf("sent message = %q, want middle prompt!", got)
	}
	if got, want := historyTexts(f.sh.inputHistoryEntries()),
		[]string{"middle prompt!", "newest prompt", "middle prompt", "oldest prompt"}; !slices.Equal(got, want) {
		t.Errorf("history after sending the recalled text = %q, want %q", got, want)
	}

	// Tab recalls the active entry too, keeping the focus in the field.
	focusComposer(t, f)
	f.tt.Key(0, ui.KeyUp)
	f.tt.Key(0, ui.KeyUp)
	if got := historyActiveRow(f.tt); got != "newest prompt" {
		t.Fatalf("active row for Tab = %q, want newest prompt", got)
	}
	f.tt.Key(0, ui.KeyTab)
	if got := composerValue(t, f); got != "newest prompt" {
		t.Errorf("composer after Tab recall = %q, want newest prompt", got)
	}
	if _, ok := historyPopupRows(f.tt); ok {
		t.Errorf("popup still open after Tab recall")
	}
	if !f.tt.Focused("Message") {
		t.Errorf("focus left the Message field after Tab recall")
	}

	// Clicking a row recalls that entry the same way.
	clearComposer(t, f)
	focusComposer(t, f)
	f.tt.Key(0, ui.KeyUp)
	if _, ok := historyPopupRows(f.tt); !ok {
		t.Fatalf("popup did not open for the click recall")
	}
	if err := f.tt.Click("oldest prompt"); err != nil {
		t.Fatalf("click the oldest prompt row: %v", err)
	}
	if got := composerValue(t, f); got != "oldest prompt" {
		t.Errorf("composer after clicking a row = %q, want oldest prompt", got)
	}
	if _, ok := historyPopupRows(f.tt); ok {
		t.Errorf("popup still open after clicking a row")
	}
	if !f.tt.Focused("Message") {
		t.Errorf("focus left the Message field after clicking a row")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellInputHistoryOtherKeysClose checks that Escape closes the popup
// and that any other key closes it and then acts on the composer as usual.
func TestShellInputHistoryOtherKeysClose(t *testing.T) {
	dir := t.TempDir()
	writeHistoryEntries(t, dir, map[string][]string{"agt-1": {"newest prompt", "middle prompt"}})
	f := newInputHistorySession(t, dir)
	openChat(t, f, "Researcher")
	focusComposer(t, f)

	// Typing a character closes the popup and types it.
	f.tt.Key(0, ui.KeyUp)
	if _, ok := historyPopupRows(f.tt); !ok {
		t.Fatalf("popup did not open on ArrowUp")
	}
	f.tt.Type("x")
	if _, ok := historyPopupRows(f.tt); ok {
		t.Errorf("popup still open after typing")
	}
	if got := composerValue(t, f); got != "x" {
		t.Errorf("composer after typing with the popup open = %q, want x", got)
	}

	// Backspace closes the popup too and acts on the composer.
	clearComposer(t, f)
	f.tt.Key(0, ui.KeyUp)
	if _, ok := historyPopupRows(f.tt); !ok {
		t.Fatalf("popup did not reopen after clearing the composer")
	}
	f.tt.Key(0, ui.KeyBackspace)
	if _, ok := historyPopupRows(f.tt); ok {
		t.Errorf("popup still open after Backspace")
	}
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer after Backspace = %q, want empty", got)
	}

	// Escape closes it, empty composer kept.
	f.tt.Key(0, ui.KeyUp)
	if _, ok := historyPopupRows(f.tt); !ok {
		t.Fatalf("popup did not open again")
	}
	f.tt.Key(0, ui.KeyEscape)
	if _, ok := historyPopupRows(f.tt); ok {
		t.Errorf("popup still open after Escape")
	}
	if got := composerValue(t, f); got != "" {
		t.Errorf("composer after Escape = %q, want empty", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellInputHistoryArrowUpNeedsEmptyComposerAndHistory checks that
// ArrowUp only opens the popup on an empty (whitespace-only) composer when
// the agent has a history: with text in the field, with a modifier, or
// with no history it does nothing special, the field keeping its own
// cursor-up.
func TestShellInputHistoryArrowUpNeedsEmptyComposerAndHistory(t *testing.T) {
	t.Run("text in the composer", func(t *testing.T) {
		dir := t.TempDir()
		writeHistoryEntries(t, dir, map[string][]string{"agt-1": {"newest prompt"}})
		f := newInputHistorySession(t, dir)
		openChat(t, f, "Researcher")
		typeComposer(t, f, "typed text")
		f.tt.Key(0, ui.KeyUp)
		if _, ok := historyPopupRows(f.tt); ok {
			t.Errorf("popup opened with text in the composer")
		}
		if got := composerValue(t, f); got != "typed text" {
			t.Errorf("composer after ArrowUp = %q, want typed text", got)
		}
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})

	t.Run("whitespace only composer", func(t *testing.T) {
		dir := t.TempDir()
		writeHistoryEntries(t, dir, map[string][]string{"agt-1": {"newest prompt"}})
		f := newInputHistorySession(t, dir)
		openChat(t, f, "Researcher")
		typeComposer(t, f, "   ")
		f.tt.Key(0, ui.KeyUp)
		if _, ok := historyPopupRows(f.tt); !ok {
			t.Errorf("popup did not open with a whitespace-only composer")
		}
	})

	t.Run("shift ArrowUp", func(t *testing.T) {
		dir := t.TempDir()
		writeHistoryEntries(t, dir, map[string][]string{"agt-1": {"newest prompt"}})
		f := newInputHistorySession(t, dir)
		openChat(t, f, "Researcher")
		focusComposer(t, f)
		f.tt.Key(ui.Shift, ui.KeyUp)
		if _, ok := historyPopupRows(f.tt); ok {
			t.Errorf("popup opened on Shift+ArrowUp")
		}
	})

	t.Run("no history", func(t *testing.T) {
		f := newInputHistorySession(t, "")
		openChat(t, f, "Researcher")
		focusComposer(t, f)
		f.tt.Key(0, ui.KeyUp)
		if _, ok := historyPopupRows(f.tt); ok {
			t.Errorf("popup opened with no history")
		}
		if got := composerValue(t, f); got != "" {
			t.Errorf("composer after ArrowUp = %q, want empty", got)
		}

		// Once a prompt is sent ArrowUp opens the popup with it.
		sendPromptByEnter(t, f, "first prompt")
		focusComposer(t, f)
		f.tt.Key(0, ui.KeyUp)
		rows, ok := historyPopupRows(f.tt)
		if !ok || len(rows) != 1 || rows[0].Name != "first prompt" {
			t.Fatalf("popup rows = %+v (open %v), want one row first prompt", rows, ok)
		}
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})
}

// TestShellInputHistoryCapsAt50PerAgent checks that an agent keeps at most
// 50 entries: 50 loaded entries and one more prompt sent keeps the newest
// 50, dropping the oldest in memory and in history.json, without touching
// another agent's history.
func TestShellInputHistoryCapsAt50PerAgent(t *testing.T) {
	dir := t.TempDir()
	earlier := make([]string, 0, MaxInputHistory)
	for i := 0; i < MaxInputHistory; i++ {
		earlier = append(earlier, fmt.Sprintf("earlier prompt %02d", i))
	}
	writeHistoryEntries(t, dir, map[string][]string{
		"agt-1": earlier,
		"agt-2": {"writer prompt"},
	})
	f := newInputHistorySession(t, dir)
	openChat(t, f, "Researcher")
	if got := len(f.sh.inputHistoryEntries()); got != MaxInputHistory {
		t.Fatalf("loaded history entries = %d, want %d", got, MaxInputHistory)
	}

	sendPromptByEnter(t, f, "latest prompt")
	stored := readHistoryEntries(t, dir)
	entries := stored["agt-1"]
	if len(entries) != MaxInputHistory {
		t.Fatalf("history.json holds %d entries for agt-1, want %d", len(entries), MaxInputHistory)
	}
	want := append([]string{"latest prompt"}, earlier[:MaxInputHistory-1]...)
	if got := historyTexts(entries); !slices.Equal(got, want) {
		t.Errorf("history.json agt-1 = %q, want %q", got, want)
	}
	if got, want := historyTexts(stored["agt-2"]), []string{"writer prompt"}; !slices.Equal(got, want) {
		t.Errorf("history.json agt-2 = %q, want %q", got, want)
	}

	// The popup lists the 50 kept entries, newest first.
	focusComposer(t, f)
	f.tt.Key(0, ui.KeyUp)
	if got := historyPopupNames(f.tt); !slices.Equal(got, want) {
		t.Errorf("popup rows = %q, want %q", got, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellInputHistoryPersistsAcrossRestart checks that a prompt sent in
// one shell is in the next shell's history on the same user data
// directory, as drafts are: ArrowUp opens the popup with it.
func TestShellInputHistoryPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	first := newInputHistorySession(t, dir)
	openChat(t, first, "Researcher")
	sendPromptByEnter(t, first, "remember me")

	second := newInputHistorySession(t, dir)
	openChat(t, second, "Researcher")
	focusComposer(t, second)
	second.tt.Key(0, ui.KeyUp)
	rows, ok := historyPopupRows(second.tt)
	if !ok || len(rows) != 1 || rows[0].Name != "remember me" || !rows[0].Selected {
		t.Fatalf("popup after restart = %+v (open %v), want remember me selected", rows, ok)
	}
	if u := second.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
