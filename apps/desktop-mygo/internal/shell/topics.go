package shell

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

var (
	// topicActions holds a conversation row's actions beside its title.
	topicActions = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(2),
		s.Align(s.Center),
	)
	// topicSmallButton is the compact style of the Confirm and Cancel
	// buttons of a row's delete confirmation.
	topicSmallButton = s.Of(
		s.Padding(2, 8),
		s.Radius(6),
	)
)

// resetTopicActions clears the conversations column's inline rename and
// delete state: the row being renamed and its draft, the row awaiting delete
// confirmation, the row with a request in flight and the error line. It runs
// when a chat opens or closes and when the app signs out.
func (sh *Shell) resetTopicActions() {
	if sh.chatTopicEdit == nil {
		return
	}
	sh.chatTopicEdit.Set("")
	sh.chatTopicDraft.Set("")
	sh.chatTopicConfirm.Set("")
	sh.chatTopicBusy.Set("")
	sh.chatTopicActionErr.Set("")
}

// conversationRow is one saved conversation in the Conversations column: its
// title (clicking the row selects the conversation) with the small Rename
// and Delete actions; while being renamed the title is an editable single
// line field, and while being deleted the row asks to Confirm or Cancel.
func (sh *Shell) conversationRow(t history.Topic) {
	ui.Show(func() bool { return sh.chatTopicEdit.Get() == t.Id }, func() {
		sh.renameTopicRow(t)
	}, func() {
		sh.topicRow(t)
	})
}

// topicRow is a conversation row at rest or awaiting delete confirmation:
// the title, then either the Rename and Delete actions or, in the
// confirmation state, Confirm and Cancel. Clicking the row selects the
// conversation unless it is confirming its delete.
func (sh *Shell) topicRow(t history.Topic) {
	row := ui.Row().Style(agentRow).Key("chat-topic-" + t.Id)
	row.OnClick(func() {
		if sh.chatTopicConfirm.Peek() == t.Id || sh.chatTopicBusy.Peek() != "" {
			return
		}
		sh.selectTopic(t)
	})
	row.Children(func() {
		ui.Text(history.TopicLabel(t)).Style(agentTitle)
		ui.Spacer()
		ui.Show(func() bool { return sh.chatTopicConfirm.Get() == t.Id }, func() {
			ui.Row().Style(topicActions).Children(func() {
				ui.Button("Confirm").
					Key("chat-topic-confirm-" + t.Id).
					Style(topicSmallButton).
					Disabled(func() bool { return sh.chatTopicBusy.Get() != "" }).
					OnClick(sh.confirmDeleteTopic)
				ui.Button("Cancel").
					Key("chat-topic-cancel-" + t.Id).
					Style(topicSmallButton).
					Disabled(func() bool { return sh.chatTopicBusy.Get() != "" }).
					OnClick(sh.cancelDeleteTopic)
			})
		}, func() {
			ui.Row().Style(topicActions).Children(func() {
				ui.ButtonBase().
					Key("chat-topic-rename-" + t.Id).
					Label("Rename").
					Style(chatIconButton).
					Disabled(func() bool { return sh.chatTopicBusy.Get() != "" }).
					OnClick(func() { sh.startRenameTopic(t) }).
					Children(func() {
						ui.Icon(pencilIcon).Style(s.Width(14), s.Height(14))
					})
				ui.ButtonBase().
					Key("chat-topic-delete-" + t.Id).
					Label("Delete").
					Style(chatIconButton).
					Disabled(func() bool { return sh.chatTopicBusy.Get() != "" }).
					OnClick(func() { sh.startDeleteTopic(t) }).
					Children(func() {
						ui.Icon(trashIcon).Style(s.Width(14), s.Height(14))
					})
			})
		})
	})
}

// renameTopicRow is a conversation row while its title is edited inline: a
// focused single-line text field pre-filled with the conversation's title.
// Enter saves, Escape cancels, and while the save is in flight the field is
// disabled.
func (sh *Shell) renameTopicRow(t history.Topic) {
	ui.Row().Style(agentRow).Key("chat-topic-" + t.Id).Children(func() {
		field := ui.TextInput(sh.chatTopicDraft)
		field.Key("chat-topic-title-" + t.Id)
		field.Label("Conversation title")
		field.Style(s.Grow(1))
		field.Disabled(func() bool { return sh.chatTopicBusy.Get() != "" })
		field.AutoFocus()
		field.OnSubmit(sh.saveRenameTopic)
		field.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEscape {
				sh.cancelRenameTopic()
				return true
			}
			return false
		})
	})
}

// startRenameTopic turns the conversation's title into the inline editor,
// pre-filled with the current title. It does nothing while another request
// is in flight.
func (sh *Shell) startRenameTopic(t history.Topic) {
	if sh.chatTopicEdit == nil || sh.chatTopicBusy == nil {
		return
	}
	if sh.chatTopicBusy.Peek() != "" {
		return
	}
	sh.chatTopicActionErr.Set("")
	sh.chatTopicConfirm.Set("")
	sh.chatTopicDraft.Set(t.Title)
	sh.chatTopicEdit.Set(t.Id)
}

// cancelRenameTopic leaves the inline editor without saving: the row shows
// the conversation's title again.
func (sh *Shell) cancelRenameTopic() {
	if sh.chatTopicEdit == nil || sh.chatTopicBusy == nil {
		return
	}
	if sh.chatTopicBusy.Peek() != "" {
		return
	}
	sh.chatTopicEdit.Set("")
	sh.chatTopicDraft.Set("")
}

// saveRenameTopic saves the inline editor's text through topic.updateTopic
// {id, value: {title}}: an empty or whitespace-only title is ignored and
// cancels, and an edit already saving ignores further submits. While the
// request is in flight the field is disabled; on success the row (and the
// header, when that conversation is selected) shows the trimmed title; a
// failure shows an error line in the column and keeps the old title.
func (sh *Shell) saveRenameTopic() {
	if sh.chatTopicEdit == nil || sh.chatTopicBusy == nil || sh.hist == nil {
		return
	}
	if sh.chatTopicBusy.Peek() != "" {
		return
	}
	id := sh.chatTopicEdit.Peek()
	if id == "" {
		return
	}
	title := strings.TrimSpace(sh.chatTopicDraft.Peek())
	if title == "" {
		sh.cancelRenameTopic()
		return
	}
	c := sh.chatCtx
	if c == nil {
		return
	}
	sh.chatTopicActionErr.Set("")
	sh.chatTopicBusy.Set(id)
	go func() {
		err := sh.hist.RenameTopic(id, title)
		c.Post(func() { sh.finishRenameTopic(id, err) })
	}()
}

// finishRenameTopic ends the rename once topic.updateTopic answered: the
// editor closes, the row shows the new title (or the old one when it failed)
// and a failure's message becomes the column's error line. A finish whose
// row is no longer the one in flight (the chat closed or the app signed out)
// is ignored.
func (sh *Shell) finishRenameTopic(id string, err error) {
	if sh.chatTopicBusy == nil || sh.chatTopicBusy.Peek() != id {
		return
	}
	sh.chatTopicBusy.Set("")
	if sh.chatTopicEdit.Peek() == id {
		sh.chatTopicEdit.Set("")
	}
	sh.chatTopicDraft.Set("")
	if err != nil {
		sh.chatTopicActionErr.Set(err.Error())
	}
}

// startDeleteTopic switches the conversation's row to its delete confirmation
// state with Confirm and Cancel. It does nothing while another request is in
// flight.
func (sh *Shell) startDeleteTopic(t history.Topic) {
	if sh.chatTopicConfirm == nil || sh.chatTopicBusy == nil {
		return
	}
	if sh.chatTopicBusy.Peek() != "" {
		return
	}
	sh.chatTopicActionErr.Set("")
	sh.chatTopicEdit.Set("")
	sh.chatTopicDraft.Set("")
	sh.chatTopicConfirm.Set(t.Id)
}

// cancelDeleteTopic restores the row from its delete confirmation without
// deleting anything.
func (sh *Shell) cancelDeleteTopic() {
	if sh.chatTopicConfirm == nil || sh.chatTopicBusy == nil {
		return
	}
	if sh.chatTopicBusy.Peek() != "" {
		return
	}
	sh.chatTopicConfirm.Set("")
}

// confirmDeleteTopic deletes the confirming conversation through
// topic.removeTopic {id}. While the request is in flight the row's buttons
// are disabled; on success the conversation leaves the list (and, when it
// was selected, the chat returns to a new chat); a failure shows an error
// line in the column and keeps the row.
func (sh *Shell) confirmDeleteTopic() {
	if sh.chatTopicConfirm == nil || sh.chatTopicBusy == nil || sh.hist == nil {
		return
	}
	if sh.chatTopicBusy.Peek() != "" {
		return
	}
	id := sh.chatTopicConfirm.Peek()
	if id == "" {
		return
	}
	c := sh.chatCtx
	if c == nil {
		return
	}
	sh.chatTopicActionErr.Set("")
	sh.chatTopicBusy.Set(id)
	go func() {
		err := sh.hist.RemoveTopic(id)
		c.Post(func() { sh.finishDeleteTopic(id, err) })
	}()
}

// finishDeleteTopic ends the delete once topic.removeTopic answered: the
// confirmation closes and a failure's message becomes the column's error
// line with the row kept. A finish whose row is no longer the one in flight
// (the chat closed or the app signed out) is ignored.
func (sh *Shell) finishDeleteTopic(id string, err error) {
	if sh.chatTopicBusy == nil || sh.chatTopicBusy.Peek() != id {
		return
	}
	sh.chatTopicBusy.Set("")
	if sh.chatTopicConfirm != nil && sh.chatTopicConfirm.Peek() == id {
		sh.chatTopicConfirm.Set("")
	}
	if err != nil {
		sh.chatTopicActionErr.Set(err.Error())
	}
}
