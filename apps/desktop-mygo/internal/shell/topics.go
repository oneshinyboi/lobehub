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
	// conversationsScroll is the conversations column's scrolled list: it
	// fills the column's room and scrolls when the agent has more
	// conversations than fit, so the Show more button under the loaded rows
	// is reached by scrolling.
	conversationsScroll = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Align(s.Stretch),
		s.Gap(8),
	)
	// draftHint is the red [Draft] hint a saved conversation row shows
	// before its title while its topic holds an unsent composer draft.
	draftHint = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.Danger),
		s.SingleLine(true),
		s.MarginRight(4),
	)
)

// pinIcon is Lucide's pin icon, the glyph of a conversation's Pin action
// while the conversation is not pinned.
var pinIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/></svg>`))

// pinOffIcon is Lucide's pin-off icon, the glyph of a conversation's Unpin
// action while the conversation is pinned.
var pinOffIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17v5"/><path d="M15 9.34V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H7.89"/><path d="m2 2 20 20"/><path d="M9 9v1.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h11"/></svg>`))

// conversationsColumnView is the conversations column of the open chat: the
// heading, the loading, empty and error states, or the agent's topics in
// server order, each with its Pin, Rename and Delete actions, the Show more
// button under the loaded rows while the agent has more conversations than
// are loaded, and the error line of a failed conversation action.
func (sh *Shell) conversationsColumnView() {
	ui.Column().Style(conversationsColumn).Key("chat-topics").Children(func() {
		ui.Text("Conversations").Style(conversationsTitle)
		ui.Show(func() bool { return sh.chatTopicsStatus.Get() == history.Loading }, func() {
			ui.Text("Loading conversations…").Key("chat-topics-loading").Style(placeholder)
		})
		ui.Show(func() bool { return sh.chatTopicsStatus.Get() == history.Ready }, func() {
			ui.Show(func() bool { return len(sh.chatTopics.Get()) == 0 }, func() {
				ui.Text("No conversations yet").Key("chat-topics-empty").Style(placeholder)
			}, func() {
				ui.ScrollView().Style(conversationsScroll).Children(func() {
					ui.Column().Style(conversationsList).Children(func() {
						ui.For(sh.chatTopics, func(t history.Topic) string { return t.Id }, func(t history.Topic) {
							sh.conversationRow(t)
						})
					})
					sh.topicsMoreButton()
				})
			})
		})
		ui.Show(func() bool { return sh.chatTopicActionErr.Get() != "" }, func() {
			ui.Text(func() string { return sh.chatTopicActionErr.Get() }).Key("chat-topics-action-error").Style(alertText)
		})
		ui.Show(func() bool { return sh.chatTopicsStatus.Get() == history.Error }, func() {
			ui.Text(func() string { return sh.chatTopicsError.Get() }).Key("chat-topics-error").Style(alertText)
			ui.Button("Retry").Key("chat-topics-retry").OnClick(sh.retryTopics)
		})
	})
}

// resetTopicActions clears the conversations column's inline rename and
// delete state: the row being renamed and its draft, the row awaiting delete
// confirmation, the row with a request in flight, the Show more request in
// flight and the error line. It runs when a chat opens or closes and when
// the app signs out.
func (sh *Shell) resetTopicActions() {
	if sh.chatTopicEdit == nil {
		return
	}
	sh.chatTopicEdit.Set("")
	sh.chatTopicDraft.Set("")
	sh.chatTopicConfirm.Set("")
	sh.chatTopicBusy.Set("")
	sh.chatTopicActionErr.Set("")
	if sh.chatTopicsMore != nil {
		sh.chatTopicsMore.Set(false)
	}
}

// conversationRow is one saved conversation in the Conversations column: its
// title (clicking the row selects the conversation) with the small Pin,
// Rename and Delete actions; while being renamed the title is an editable
// single line field, and while being deleted the row asks to Confirm or
// Cancel.
func (sh *Shell) conversationRow(t history.Topic) {
	ui.Show(func() bool { return sh.chatTopicEdit.Get() == t.Id }, func() {
		sh.renameTopicRow(t)
	}, func() {
		sh.topicRow(t)
	})
}

// topicRow is a conversation row at rest or awaiting delete confirmation:
// the red [Draft] hint when the topic holds a draft, the title, then either
// the Pin, Rename and Delete actions or, in the confirmation state, Confirm
// and Cancel. Clicking the row selects the conversation unless it is
// confirming its delete.
func (sh *Shell) topicRow(t history.Topic) {
	row := ui.Row().Style(agentRow).Key("chat-topic-" + t.Id)
	row.OnClick(func() {
		if sh.chatTopicConfirm.Peek() == t.Id || sh.chatTopicBusy.Peek() != "" {
			return
		}
		sh.selectTopic(t)
	})
	row.Children(func() {
		ui.Show(func() bool { return sh.showDraftHint(t) }, func() {
			ui.Text("[Draft]").Style(draftHint)
		})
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
				sh.pinTopicButton(t)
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

// showDraftHint reports whether the conversation row for t shows its red
// [Draft] hint before its title: the topic holds an unsent composer draft
// and the row is at rest — a row confirming its delete keeps today's
// state, and a row being renamed shows its edit field alone.
func (sh *Shell) showDraftHint(t history.Topic) bool {
	if sh.chatTopicConfirm != nil && sh.chatTopicConfirm.Get() == t.Id {
		return false
	}
	return sh.hasDraft(t.Id)
}

// pinLabel returns the accessible name of a conversation's pin toggle: Pin
// while the conversation is not pinned and Unpin while it is (Lobe's actions
// labels of the same name).
func pinLabel(favorite bool) string {
	if favorite {
		return "Unpin"
	}
	return "Pin"
}

// pinTopicButton is a conversation row's pin toggle beside Rename and
// Delete: a button named Pin when the conversation is not pinned and Unpin
// when it is, with Lucide's Pin or PinOff glyph, disabled while a
// conversation request is in flight. Clicking it pins or unpins the
// conversation.
func (sh *Shell) pinTopicButton(t history.Topic) {
	glyph := pinIcon
	if t.Favorite {
		glyph = pinOffIcon
	}
	ui.ButtonBase().
		Key("chat-topic-pin-" + t.Id).
		Label(pinLabel(t.Favorite)).
		Style(chatIconButton).
		Disabled(func() bool { return sh.chatTopicBusy.Get() != "" }).
		OnClick(func() { sh.toggleFavoriteTopic(t) }).
		Children(func() {
			ui.Icon(glyph).Style(s.Width(14), s.Height(14))
		})
}

// toggleFavoriteTopic pins or unpins the conversation through
// topic.updateTopic {id, value: {favorite: !t.Favorite}} and reloads the
// agent's conversations so the server's order applies (favourites first). It
// clears the column's error line, ignores clicks while another conversation
// request is in flight, and marks the conversation busy until the reload
// answered; a failure shows the column's error line and keeps the list as it
// was.
func (sh *Shell) toggleFavoriteTopic(t history.Topic) {
	if sh.chatTopicBusy == nil || sh.chatTopicActionErr == nil || sh.hist == nil {
		return
	}
	if sh.chatTopicBusy.Peek() != "" {
		return
	}
	c := sh.chatCtx
	if c == nil {
		return
	}
	agentId := sh.chatAgentId
	id := t.Id
	favorite := !t.Favorite
	sh.chatTopicActionErr.Set("")
	sh.chatTopicBusy.Set(id)
	go func() {
		err := sh.hist.FavoriteTopic(agentId, id, favorite)
		c.Post(func() { sh.finishFavoriteTopic(id, err) })
	}()
}

// finishFavoriteTopic ends a pin or unpin once topic.updateTopic and the
// reload of the conversation list answered: the busy lock goes and a
// failure's message becomes the column's error line. A finish whose row is
// no longer the one in flight (the chat closed or the app signed out) is
// ignored.
func (sh *Shell) finishFavoriteTopic(id string, err error) {
	if sh.chatTopicBusy == nil || sh.chatTopicBusy.Peek() != id {
		return
	}
	sh.chatTopicBusy.Set("")
	if err != nil && sh.chatTopicActionErr != nil {
		sh.chatTopicActionErr.Set(err.Error())
	}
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
// confirmation closes, the deleted conversation's draft goes and a failure's
// message becomes the column's error line with the row kept. A finish whose
// row is no longer the one in flight (the chat closed or the app signed out)
// is ignored.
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
		return
	}
	sh.removeDraft(draftKey(sh.chatAgentId, id))
}

// topicsMoreButton is the conversations column's Show more button under the
// list: it shows while the agent has more conversations on the server than
// are loaded (len(Topics) < TopicsTotal), is disabled while the next page
// loads, and is gone once every conversation is loaded.
func (sh *Shell) topicsMoreButton() {
	ui.Show(func() bool {
		return sh.chatTopicsTotal != nil && len(sh.chatTopics.Get()) < sh.chatTopicsTotal.Get()
	}, func() {
		ui.Button("Show more").
			Key("chat-topics-more").
			Disabled(func() bool { return sh.chatTopicsMore != nil && sh.chatTopicsMore.Get() }).
			OnClick(sh.loadMoreTopics)
	})
}

// loadMoreTopics loads the next page of the open agent's conversations: the
// Show more button requests it through the history manager, which appends
// the rows not yet listed and updates the total. It ignores clicks while the
// request is in flight; a failure shows the column's error line and keeps
// the loaded rows.
func (sh *Shell) loadMoreTopics() {
	if sh.hist == nil || sh.chatTopicsMore == nil || sh.chatTopicActionErr == nil {
		return
	}
	if sh.chatTopicsMore.Peek() {
		return
	}
	agentId := sh.chatAgentId
	if agentId == "" {
		return
	}
	c := sh.chatCtx
	if c == nil {
		return
	}
	sh.chatTopicActionErr.Set("")
	sh.chatTopicsMore.Set(true)
	go func() {
		err := sh.hist.LoadMoreTopics(agentId)
		c.Post(func() { sh.finishLoadMoreTopics(err) })
	}()
}

// finishLoadMoreTopics ends loading the next page of conversations: the
// Show more button is enabled again and a failure's message becomes the
// column's error line. An answer whose chat closed or signed out meanwhile
// (the in-flight flag already cleared) is ignored.
func (sh *Shell) finishLoadMoreTopics(err error) {
	if sh.chatTopicsMore == nil || !sh.chatTopicsMore.Peek() {
		return
	}
	sh.chatTopicsMore.Set(false)
	if err != nil && sh.chatTopicActionErr != nil {
		sh.chatTopicActionErr.Set(err.Error())
	}
}
