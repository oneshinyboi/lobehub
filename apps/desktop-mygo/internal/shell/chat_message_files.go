package shell

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// chatMessageFilesUnder renders a message's attachment names under its text:
// one muted line per attachment, in the order the message carries them — the
// same lines F-079 shows under a user message just sent, right-aligned under
// the user's bubble and left-aligned under an assistant's answer. A message
// without attachments renders nothing.
func (sh *Shell) chatMessageFilesUnder(m *chatMessage) {
	if m == nil || len(m.files) == 0 {
		return
	}
	style := chatMessageFilesStart
	if m.mine {
		style = chatMessageFiles
	}
	ui.Column().Style(style).Children(func() {
		for _, f := range m.files {
			ui.Text(f.name).Style(chatMessageFile)
		}
	})
}

// chatFilesFromHistory returns the attachments of a loaded message in the
// order message.getMessages sent them in its fileList.
func chatFilesFromHistory(files []history.File) []chatFile {
	if len(files) == 0 {
		return nil
	}
	out := make([]chatFile, 0, len(files))
	for _, f := range files {
		out = append(out, chatFile{id: f.Id, name: f.Name})
	}
	return out
}

// sameHistoryMessages reports whether a and b hold the same messages in the
// same order: the same ids, roles, text, reasoning, attachments and times.
func sameHistoryMessages(a, b []history.Message) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Id != b[i].Id || a[i].Role != b[i].Role || a[i].Content != b[i].Content ||
			a[i].Reasoning != b[i].Reasoning || a[i].CreatedAt != b[i].CreatedAt ||
			!slices.Equal(a[i].Files, b[i].Files) {
			return false
		}
	}
	return true
}
