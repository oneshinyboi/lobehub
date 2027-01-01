package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// InputHistoryFileName is the input history file's name in the app's user
// data directory: the directory holding config.json and drafts.json.
const InputHistoryFileName = "history.json"

// MaxInputHistory is the most prompts kept per agent, in memory and in
// history.json: past it the oldest prompt is dropped.
const MaxInputHistory = 50

var (
	// inputHistoryPanel is the input-history popup's panel: the popover's
	// look, with its rows stretched across it.
	inputHistoryPanel = s.Of(
		s.Padding(4),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// inputHistoryList is the popup's list of entries: a column of rows,
	// scrolling once they pass its height.
	inputHistoryList = s.Of(
		s.Gap(2),
		s.Align(s.Stretch),
		s.MaxHeight(240),
		s.Overflow(s.Scroll),
	)
	// inputHistoryRowStyle is one entry's row: its text on one line.
	inputHistoryRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Padding(6, 10),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// inputHistoryText is the prompt's text on its row.
	inputHistoryText = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
)

// inputHistoryEntry is one prompt sent from the composer and when it was
// sent, in Unix milliseconds: an agent's entries are kept newest first.
type inputHistoryEntry struct {
	Text   string `json:"text"`
	SentAt int64  `json:"sentAt"`
}

// UnmarshalJSON reads an entry, taking sentAt as Unix milliseconds, the
// form history.json is written in, or as an RFC 3339 time a hand-edited
// file may hold.
func (e *inputHistoryEntry) UnmarshalJSON(data []byte) error {
	var raw struct {
		Text   string          `json:"text"`
		SentAt json.RawMessage `json:"sentAt"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	e.Text, e.SentAt = raw.Text, 0
	if len(raw.SentAt) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw.SentAt, &e.SentAt); err == nil {
		return nil
	}
	var stamp string
	if json.Unmarshal(raw.SentAt, &stamp) == nil {
		if at, err := time.Parse(time.RFC3339, stamp); err == nil {
			e.SentAt = at.UnixMilli()
		}
	}
	return nil
}

// InputHistoryPath returns the history.json file beside configPath, in
// the app's user data directory — beside drafts.json. An empty configPath
// has no history file.
func InputHistoryPath(configPath string) string {
	if configPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(configPath), InputHistoryFileName)
}

// initInputHistory sets up the shell's input history: an empty store per
// agent, loaded from history.json in the user data directory holding
// svc's config.json, beside drafts.json.
func (sh *Shell) initInputHistory(svc *auth.Service) {
	sh.inputHistory = map[string][]inputHistoryEntry{}
	sh.inputHistoryClock = 0
	sh.inputHistoryShown = nil
	sh.inputHistoryOpen = ui.NewSignal(false)
	sh.inputHistoryActive = ui.NewSignal(0)
	if svc != nil {
		sh.inputHistoryPath = InputHistoryPath(svc.ConfigPath())
	}
	sh.loadInputHistory()
}

// loadInputHistory reads history.json, a JSON object keyed by agent id
// holding each agent's prompts newest first: a missing, unreadable or
// invalid file leaves the store empty, entries without text are dropped,
// and an agent keeps its first MaxInputHistory entries.
func (sh *Shell) loadInputHistory() {
	if sh.inputHistoryPath == "" {
		return
	}
	data, err := os.ReadFile(sh.inputHistoryPath)
	if err != nil {
		return
	}
	var stored map[string][]inputHistoryEntry
	if err := json.Unmarshal(data, &stored); err != nil {
		return
	}
	for agentId, entries := range stored {
		if agentId == "" {
			continue
		}
		kept := make([]inputHistoryEntry, 0, len(entries))
		for _, entry := range entries {
			entry.Text = strings.TrimSpace(entry.Text)
			if entry.Text == "" {
				continue
			}
			if entry.SentAt > sh.inputHistoryClock {
				sh.inputHistoryClock = entry.SentAt
			}
			kept = append(kept, entry)
			if len(kept) == MaxInputHistory {
				break
			}
		}
		if len(kept) > 0 {
			sh.inputHistory[agentId] = kept
		}
	}
}

// inputHistoryEntries returns the open agent's prompts, newest first:
// nil while no chat is open or the agent has sent none.
func (sh *Shell) inputHistoryEntries() []inputHistoryEntry {
	if sh.chatAgentId == "" || sh.inputHistory == nil {
		return nil
	}
	return sh.inputHistory[sh.chatAgentId]
}

// recordInputHistory puts text at the front of the open agent's input
// history: the trimmed text as its own entry, an earlier entry with the
// same trimmed text moved to the front instead of duplicated, and the
// oldest entry dropped past MaxInputHistory. Prompts belong to the agent,
// whatever conversation they were sent in, and the history is written to
// history.json. Nothing is recorded without an open agent or text.
func (sh *Shell) recordInputHistory(text string) {
	text = strings.TrimSpace(text)
	if text == "" || sh.chatAgentId == "" || sh.inputHistory == nil {
		return
	}
	entries := sh.inputHistory[sh.chatAgentId]
	next := make([]inputHistoryEntry, 0, len(entries)+1)
	next = append(next, inputHistoryEntry{Text: text, SentAt: sh.nextInputHistoryTime()})
	for _, entry := range entries {
		if strings.TrimSpace(entry.Text) == text {
			continue
		}
		next = append(next, entry)
	}
	if len(next) > MaxInputHistory {
		next = next[:MaxInputHistory]
	}
	sh.inputHistory[sh.chatAgentId] = next
	sh.writeInputHistory()
}

// nextInputHistoryTime returns the timestamp for a newly sent prompt,
// after every timestamp used before so the times stay in order.
func (sh *Shell) nextInputHistoryTime() int64 {
	now := time.Now().UnixMilli()
	if now <= sh.inputHistoryClock {
		now = sh.inputHistoryClock + 1
	}
	sh.inputHistoryClock = now
	return now
}

// writeInputHistory writes every agent's history to history.json (mode
// 0600), replacing the file atomically as drafts.json is written. A
// failure keeps the in-memory history as it is.
func (sh *Shell) writeInputHistory() {
	if sh.inputHistoryPath == "" {
		return
	}
	data, err := json.MarshalIndent(sh.inputHistory, "", "  ")
	if err != nil {
		return
	}
	_ = writeUserDataFile(sh.inputHistoryPath, append(data, '\n'))
}

// chatInputHistoryKey handles a key pressed in the composer's Message
// field for the input-history popup, before the field sees it, and
// reports whether it took the key. With the popup closed, ArrowUp with no
// modifier on an empty composer (whitespace only) opens it when the open
// agent has a history, taking the key; otherwise the key is the field's,
// as cursor-up with text in it. While the popup is open, ArrowUp makes
// the next older entry active (staying on the last), ArrowDown the next
// newer one (closing the popup from the most recent entry and leaving the
// composer empty), Enter or Tab recalls the active entry into the
// composer, and Escape closes the popup; any other key closes it and then
// goes on to the field.
func (sh *Shell) chatInputHistoryKey(k ui.TextKey) bool {
	if sh.inputHistoryOpen == nil {
		return false
	}
	if sh.inputHistoryOpen.Peek() {
		if k.Mods != 0 {
			sh.closeInputHistory()
			return false
		}
		switch k.Key {
		case ui.KeyUp:
			sh.stepInputHistory(1)
			return true
		case ui.KeyDown:
			if sh.inputHistoryActive.Peek() == 0 {
				sh.closeInputHistory()
			} else {
				sh.stepInputHistory(-1)
			}
			return true
		case ui.KeyEnter, ui.KeyTab:
			sh.recallInputHistory(sh.inputHistoryActive.Peek())
			return true
		case ui.KeyEscape:
			sh.closeInputHistory()
			return true
		default:
			sh.closeInputHistory()
			return false
		}
	}
	if k.Mods != 0 || k.Key != ui.KeyUp || strings.TrimSpace(k.Text()) != "" {
		return false
	}
	if len(sh.inputHistoryEntries()) == 0 {
		return false
	}
	sh.openInputHistory()
	return true
}

// openInputHistory shows the input-history popup for the open agent's
// prompts, newest first, with the most recent row active: the composer's
// ArrowUp on an empty field. It does nothing when the agent has no
// history.
func (sh *Shell) openInputHistory() {
	if sh.inputHistoryOpen == nil || sh.inputHistoryActive == nil {
		return
	}
	entries := sh.inputHistoryEntries()
	if len(entries) == 0 {
		return
	}
	sh.inputHistoryShown = append([]inputHistoryEntry(nil), entries...)
	sh.inputHistoryActive.Set(0)
	sh.inputHistoryOpen.Set(true)
}

// closeInputHistory hides the input-history popup and forgets the entries
// it listed, leaving the composer's text as it is.
func (sh *Shell) closeInputHistory() {
	if sh.inputHistoryOpen == nil {
		return
	}
	sh.inputHistoryShown = nil
	if sh.inputHistoryOpen.Peek() {
		sh.inputHistoryOpen.Set(false)
	}
	if sh.inputHistoryActive != nil && sh.inputHistoryActive.Peek() != 0 {
		sh.inputHistoryActive.Set(0)
	}
}

// stepInputHistory moves the active row steps entries — 1 for the next
// older entry, -1 for the next newer one — staying on the first and last
// entries at the ends.
func (sh *Shell) stepInputHistory(steps int) {
	if sh.inputHistoryActive == nil {
		return
	}
	at := sh.inputHistoryActive.Peek() + steps
	if last := len(sh.inputHistoryShown) - 1; at > last {
		at = last
	}
	if at < 0 {
		at = 0
	}
	if at != sh.inputHistoryActive.Peek() {
		sh.inputHistoryActive.Set(at)
	}
}

// recallInputHistory puts the entry at index of the history the popup
// lists into the composer: the popup closes, the field keeps the focus
// with its caret after the text, and the recalled text is the open
// conversation's draft as typed text would be. Enter, Tab and a click on
// a row recall this way.
func (sh *Shell) recallInputHistory(index int) {
	if index < 0 || index >= len(sh.inputHistoryShown) {
		return
	}
	text := sh.inputHistoryShown[index].Text
	sh.closeInputHistory()
	if sh.chatComposer != nil && sh.chatComposer.Valid() && sh.chatInput != nil {
		sh.chatComposer.ReplaceText(0, utf8.RuneCountInString(sh.chatInput.Peek()), text)
		sh.chatComposer.Focus()
		return
	}
	if sh.chatInput != nil {
		sh.chatInput.Set(text)
		sh.storeComposerDraft()
	}
}

// inputHistoryPopup is the composer's input-history popup, shown above
// the composer: the entries the popup opened with, newest first, as rows
// chat-history-0 to chat-history-n-1, each labelled by the entry's text
// and the active row selected. Clicking a row recalls that entry.
func (sh *Shell) inputHistoryPopup(panel ui.Element) {
	panel.Key("chat-history-popup").Label("Input history").Style(inputHistoryPanel)
	entries := sh.inputHistoryShown
	ui.Column().Style(inputHistoryList).Role(ui.RoleList).Label("Input history").Children(func() {
		for i, entry := range entries {
			sh.inputHistoryRow(i, entry.Text)
		}
	})
}

// inputHistoryRow is one row of the input-history popup: the entry's
// text, selected while it is the active row, recalling the entry when
// clicked and kept in view while active.
func (sh *Shell) inputHistoryRow(i int, text string) {
	row := ui.Row().Style(inputHistoryRowStyle).
		Key("chat-history-" + strconv.Itoa(i)).
		Role(ui.RoleListItem).
		Label(text).
		Selected(func() bool { return sh.inputHistoryActive.Get() == i })
	row.OnClick(func() { sh.recallInputHistory(i) })
	row.Children(func() {
		ui.Text(text).Style(inputHistoryText)
	})
	ui.Effect(func() {
		if sh.inputHistoryActive.Get() == i {
			row.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
		}
	})
}
