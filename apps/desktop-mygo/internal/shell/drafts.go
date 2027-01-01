package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// DraftsFileName is the drafts file's name in the app's user data
// directory, the directory holding config.json.
const DraftsFileName = "drafts.json"

// MaxDrafts is the most conversation drafts kept, in memory and in
// drafts.json: past it the oldest draft is dropped.
const MaxDrafts = 50

// draftEntry is one conversation's unsent composer text and when it last
// changed; the oldest entries are the first dropped past MaxDrafts.
type draftEntry struct {
	Text      string `json:"text"`
	UpdatedAt int64  `json:"updatedAt"`
}

// DraftsPath returns the drafts.json file beside configPath, in the app's
// user data directory. An empty configPath has no drafts file.
func DraftsPath(configPath string) string {
	if configPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(configPath), DraftsFileName)
}

// draftKey names one conversation's draft: the agent's new chat (no topic
// selected) when topicId is empty, or its saved topic topicId, so every
// conversation of every agent has its own draft.
func draftKey(agentId, topicId string) string {
	if agentId == "" {
		return ""
	}
	if topicId == "" {
		return "agent:" + agentId + ":new"
	}
	return "agent:" + agentId + ":topic:" + topicId
}

// initDrafts sets up the shell's draft store and loads drafts.json from
// the user data directory holding svc's config.json.
func (sh *Shell) initDrafts(svc *auth.Service) {
	sh.drafts = map[string]draftEntry{}
	sh.draftsRev = ui.NewSignal(0)
	sh.draftsClock = 0
	if svc != nil {
		sh.draftsPath = DraftsPath(svc.ConfigPath())
	}
	sh.loadDrafts()
}

// loadDrafts reads drafts.json, a JSON object keyed by draftKey holding each
// conversation's draft: a missing, unreadable or invalid file leaves the
// store empty, and only entries with text are kept. Entries past MaxDrafts
// keep the newest ones.
func (sh *Shell) loadDrafts() {
	if sh.draftsPath == "" {
		return
	}
	data, err := os.ReadFile(sh.draftsPath)
	if err != nil {
		return
	}
	var stored map[string]draftEntry
	if err := json.Unmarshal(data, &stored); err != nil {
		return
	}
	for key, entry := range stored {
		if key == "" || strings.TrimSpace(entry.Text) == "" {
			continue
		}
		sh.drafts[key] = entry
		if entry.UpdatedAt > sh.draftsClock {
			sh.draftsClock = entry.UpdatedAt
		}
	}
	if sh.evictDrafts() {
		sh.writeDrafts()
	}
}

// draftText returns the conversation key's draft text, "" when it has
// none.
func (sh *Shell) draftText(key string) string {
	if key == "" || sh.drafts == nil {
		return ""
	}
	return sh.drafts[key].Text
}

// hasDraft reports whether the open agent's conversation topicId holds a
// draft; it reads draftsRev so the Conversations column's [Draft] hint
// follows drafts appearing and clearing.
func (sh *Shell) hasDraft(topicId string) bool {
	if sh.draftsRev != nil {
		sh.draftsRev.Get()
	}
	return sh.draftText(draftKey(sh.chatAgentId, topicId)) != ""
}

// currentDraftKey names the open chat's conversation draft: the selected
// or first-send-created saved topic, or the open agent's new chat.
func (sh *Shell) currentDraftKey() string {
	if sh.chatAgentId == "" {
		return ""
	}
	return draftKey(sh.chatAgentId, sh.chatSaveTopicId)
}

// setDraftText stores text as the conversation key's draft: a
// trimmed-empty text removes the draft, so the conversation loses its
// [Draft] hint. A changed draft is written to drafts.json; a write failure
// keeps the in-memory draft.
func (sh *Shell) setDraftText(key, text string) {
	if key == "" || sh.drafts == nil {
		return
	}
	keySetChanged := false
	if strings.TrimSpace(text) == "" {
		if _, ok := sh.drafts[key]; !ok {
			return
		}
		delete(sh.drafts, key)
		keySetChanged = true
	} else {
		if prev, ok := sh.drafts[key]; ok && prev.Text == text {
			return
		}
		if _, ok := sh.drafts[key]; !ok {
			keySetChanged = true
		}
		sh.draftsClock = sh.nextDraftTime()
		sh.drafts[key] = draftEntry{Text: text, UpdatedAt: sh.draftsClock}
		if sh.evictDrafts() {
			keySetChanged = true
		}
	}
	sh.writeDrafts()
	if keySetChanged {
		sh.bumpDraftsRev()
	}
}

// removeDraft drops the conversation key's draft, as sending and deleting
// the conversation do.
func (sh *Shell) removeDraft(key string) { sh.setDraftText(key, "") }

// storeComposerDraft saves the composer's text under the open
// conversation, removing its draft when the text is trimmed-empty, and
// closes the input-history popup as the composer's text changes. It runs
// as the user edits the Message field (its OnChange) and after Edit fills
// the composer with a message's text.
func (sh *Shell) storeComposerDraft() {
	sh.closeInputHistory()
	key := sh.currentDraftKey()
	if key == "" {
		return
	}
	sh.setDraftText(key, sh.chatInput.Peek())
}

// restoreComposerDraft puts the draft of the conversation (agentId,
// topicId) in the composer, empty when it has none, and shows that
// conversation's uploads (in memory) with it. The input-history popup
// closes with the move to the conversation.
func (sh *Shell) restoreComposerDraft(agentId, topicId string) {
	sh.closeInputHistory()
	sh.chatInput.Set(sh.draftText(draftKey(agentId, topicId)))
	sh.restoreChatUploads(agentId, topicId)
}

// nextDraftTime returns the timestamp for a changed draft, after every
// timestamp used before so the oldest draft is ordered.
func (sh *Shell) nextDraftTime() int64 {
	now := time.Now().UnixMilli()
	if now <= sh.draftsClock {
		now = sh.draftsClock + 1
	}
	return now
}

// evictDrafts drops the oldest drafts while more than MaxDrafts are kept,
// reporting whether any was dropped.
func (sh *Shell) evictDrafts() bool {
	dropped := false
	for len(sh.drafts) > MaxDrafts {
		oldestKey := ""
		var oldestAt int64
		for key, entry := range sh.drafts {
			if oldestKey == "" || entry.UpdatedAt < oldestAt {
				oldestKey, oldestAt = key, entry.UpdatedAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(sh.drafts, oldestKey)
		dropped = true
	}
	return dropped
}

// bumpDraftsRev wakes the bindings that read the set of conversations
// holding a draft.
func (sh *Shell) bumpDraftsRev() {
	if sh.draftsRev != nil {
		sh.draftsRev.Set(sh.draftsRev.Peek() + 1)
	}
}

// writeDrafts writes every draft to drafts.json (mode 0600), replacing
// the file atomically. A failure keeps the in-memory drafts as they are.
func (sh *Shell) writeDrafts() {
	if sh.draftsPath == "" {
		return
	}
	data, err := json.MarshalIndent(sh.drafts, "", "  ")
	if err != nil {
		return
	}
	_ = writeUserDataFile(sh.draftsPath, append(data, '\n'))
}

// writeUserDataFile writes data to a file of the app's user data
// directory — drafts.json, history.json — through a temporary file beside
// it renamed into place, so a reader never sees a partial file; the file
// is mode 0600.
func writeUserDataFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	cleanup := func() { _ = os.Remove(name) }
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(name, path); err != nil {
		cleanup()
		return err
	}
	return nil
}
