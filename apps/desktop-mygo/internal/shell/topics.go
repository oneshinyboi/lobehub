package shell

import (
	"strconv"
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
	// conversationsHeading is the conversations column's heading row: the
	// "Topics" title and, beside it while the agent has conversations, its
	// count, as LobeHub's Topic section shows topic:sidebar.title with the
	// topic count next to it.
	conversationsHeading = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(4),
		s.Align(s.Center),
	)
	// conversationsCount is the count beside the "Topics" heading: small and
	// muted, as LobeHub's section count (topic:sidebar.title with
	// fontSize 11, type secondary) shows it.
	conversationsCount = s.Of(
		s.FontSize(11),
		s.TextColor(s.Palette.TextMuted),
	)
	// chatStartNewTopic is the conversations column's Start new topic entry:
	// a full-width sidebar row above the heading and search field whose
	// MessageSquarePlus glyph and title come from LobeHub's NavItem for
	// topic:actions.addNewTopic, with the row's hover and disabled look.
	chatStartNewTopic = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Width(s.Fill),
		s.Padding(6, 8),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Disabled(s.Cursor(s.CursorDefault)),
	)
	// chatStartNewTopicLabel is the Start new topic entry's title.
	chatStartNewTopicLabel = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.Text),
		s.Grow(1),
		s.SingleLine(true),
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

// messageSquarePlusIcon is Lucide's message-square-plus icon, the glyph of
// the conversations column's Start new topic entry (LobeHub's NavItem icon
// for topic:actions.addNewTopic).
var messageSquarePlusIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 17a2 2 0 0 1-2 2H6.828a2 2 0 0 0-1.414.586l-2.202 2.202A.71.71 0 0 1 2 21.286V5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2z"/><path d="M12 8v6"/><path d="M9 11h6"/></svg>`))

// conversationsColumnView is the conversations column of the open chat: the
// Start new topic entry, the "Topics" heading with the agent's topic count
// beside it while the count is greater than zero, the search field above the
// rows, the loading, empty and error states, or the agent's topics in server
// order, each with its Pin, Rename and Delete actions, the Show more button
// under the loaded rows while the agent has more conversations than are
// loaded, and the error line of a failed conversation action. While a search
// shows, its rows take the place of the list (topicSearchResultsView).
func (sh *Shell) conversationsColumnView() {
	ui.Column().Style(conversationsColumn).Key("chat-topics").Children(func() {
		sh.startNewTopicEntry()
		ui.Row().Style(conversationsHeading).Children(func() {
			ui.Text("Topics").Key("chat-topics-title").Style(conversationsTitle)
			ui.Show(func() bool { return sh.chatTopicsTotal != nil && sh.chatTopicsTotal.Get() > 0 }, func() {
				ui.Text(func() string { return strconv.Itoa(sh.chatTopicsTotal.Get()) }).
					Key("chat-topics-count").
					Style(conversationsCount)
			})
		})
		ui.Show(func() bool { return sh.chatTopicsStatus.Get() == history.Ready }, func() {
			sh.topicSearchField()
		})
		ui.Show(sh.topicsLoading, func() {
			ui.Text("Loading conversations…").Key("chat-topics-loading").Style(placeholder)
		})
		ui.Show(func() bool { return sh.chatTopicsStatus.Get() == history.Ready }, func() {
			ui.Show(sh.topicSearchActive, func() {
				sh.topicSearchResultsView()
			}, func() {
				sh.topicsList()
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

// startNewTopicEntry is the conversations column's Start new topic entry at
// the top of the column: LobeHub's NavItem for topic:actions.addNewTopic,
// its MessageSquarePlus glyph beside the title. It opens the open agent's
// new chat — the same result as the chat's New chat control and the tab
// strip's + (the New chat tab is added when absent and made active, the
// new-chat view shows) — and is disabled while the composer is disabled (a
// selected conversation's messages loading, or after their load failed), as
// the other chat controls are.
func (sh *Shell) startNewTopicEntry() {
	btn := ui.ButtonBase().
		Key("chat-start-new-topic").
		Label("Start new topic").
		Style(chatStartNewTopic).
		Disabled(func() bool { return sh.chatComposerDisabled() }).
		OnClick(sh.newChat)
	btn.Children(func() {
		ui.Icon(messageSquarePlusIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
		ui.Text("Start new topic").Style(chatStartNewTopicLabel)
	})
}

// topicsLoading reports, for a binding, whether the column shows its loading
// line: the agent's conversations are loading, or a search is in flight.
func (sh *Shell) topicsLoading() bool {
	if sh.chatTopicsStatus == nil {
		return false
	}
	if sh.chatTopicsStatus.Get() == history.Loading {
		return true
	}
	return sh.chatTopicSearchStatus != nil && sh.chatTopicSearchStatus.Get() == history.Loading
}

// topicSearchActive reports, for a binding, whether the column shows a
// search's outcome in place of the conversation list: a search ran and was
// neither cleared nor reset since — in flight, failed or showing its rows.
func (sh *Shell) topicSearchActive() bool {
	return sh.chatTopicSearchStatus != nil && sh.chatTopicSearchStatus.Get() != history.Idle
}

// topicsList is the agent's conversations as the column lists them at rest:
// "No conversations yet" when the agent has none, otherwise the rows with
// their actions and the Show more button under them.
func (sh *Shell) topicsList() {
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
}

// topicSearchField is the Conversations column's search field, above the
// rows: MyGo's search field (magnifier, and a clear control once it holds
// text) carrying LobeHub's topic search placeholder and the accessible name
// "Search topics". Typing only changes the field's text. Enter searches the
// open agent's conversations for the trimmed keyword through
// topic.searchTopics, or, for empty trimmed text, leaves search mode; the
// field's clear control empties the field and leaves search mode too.
func (sh *Shell) topicSearchField() {
	field := ui.SearchField(sh.chatTopicSearch)
	field.Key("chat-topics-search")
	field.Label("Search topics")
	field.Placeholder("Search topics...")
	field.OnSubmit(sh.startTopicSearch)
	field.OnChange(sh.onTopicSearchChange)
}

// topicSearchResultsView is what the column shows while a search is the one
// on show: a failed search's error line with a Retry button that repeats the
// same keyword, or the search's rows — the same conversation rows as the
// list, without Show more — or, when nothing matched, the muted text "No
// search results found.". A search in flight shows the column's loading
// line, above.
func (sh *Shell) topicSearchResultsView() {
	ui.Show(func() bool { return sh.chatTopicSearchStatus.Get() == history.Error }, func() {
		ui.Text(func() string { return sh.chatTopicSearchErr.Get() }).Key("chat-topics-search-error").Style(alertText)
		ui.Button("Retry").Key("chat-topics-search-retry").OnClick(sh.retryTopicSearch)
	})
	ui.Show(func() bool { return sh.chatTopicSearchStatus.Get() == history.Ready }, func() {
		ui.Show(func() bool { return len(sh.chatTopicSearchTopics.Get()) == 0 }, func() {
			ui.Text("No search results found.").Key("chat-topics-search-empty").Style(placeholder)
		}, func() {
			ui.ScrollView().Style(conversationsScroll).Children(func() {
				ui.Column().Style(conversationsList).Children(func() {
					ui.For(sh.chatTopicSearchTopics, func(t history.Topic) string { return t.Id }, func(t history.Topic) {
						sh.conversationRow(t)
					})
				})
			})
		})
	})
}

// startTopicSearch runs the Conversations column's search from the field's
// text when Enter is pressed: a trimmed-empty keyword leaves search mode —
// the field emptied and the normal conversation list back — and any other
// keyword searches the open agent's conversations through topic.searchTopics
// {agentId, keywords}. Pressing Enter again while the same keyword's search
// is in flight or its rows already show does nothing.
func (sh *Shell) startTopicSearch() {
	if sh.chatTopicSearch == nil || sh.chatTopicSearchStatus == nil || sh.chatTopicSearchErr == nil ||
		sh.chatTopicSearchTopics == nil || sh.hist == nil {
		return
	}
	keyword := strings.TrimSpace(sh.chatTopicSearch.Peek())
	if keyword == "" {
		sh.resetTopicSearch()
		return
	}
	if keyword == sh.chatTopicSearchFor {
		if status := sh.chatTopicSearchStatus.Peek(); status == history.Loading || status == history.Ready {
			return
		}
	}
	sh.runTopicSearch(keyword)
}

// runTopicSearch starts a search of the open agent's conversations for
// keyword through the history manager's topic.searchTopics call and shows
// the column's loading line until it answers. A search in flight is
// superseded and its answer dropped.
func (sh *Shell) runTopicSearch(keyword string) {
	if sh.hist == nil || sh.chatAgentId == "" || sh.chatCtx == nil || sh.chatTopicSearchStatus == nil {
		return
	}
	agentId := sh.chatAgentId
	c := sh.chatCtx
	sh.chatTopicSearchSeq++
	seq := sh.chatTopicSearchSeq
	sh.chatTopicSearchFor = keyword
	if sh.chatTopicSearchErr != nil {
		sh.chatTopicSearchErr.Set("")
	}
	if sh.chatTopicSearchTopics != nil {
		sh.chatTopicSearchTopics.Set(nil)
	}
	sh.chatTopicSearchStatus.Set(history.Loading)
	go func() {
		topics, err := sh.hist.SearchTopics(agentId, keyword)
		c.Post(func() { sh.finishTopicSearch(seq, topics, err) })
	}()
}

// finishTopicSearch publishes a search's answer on the main thread: its
// rows, or the error line of a failed search. An answer a newer search, a
// clear or a reset superseded is dropped.
func (sh *Shell) finishTopicSearch(seq int, topics []history.Topic, err error) {
	if sh.chatTopicSearchStatus == nil || seq != sh.chatTopicSearchSeq {
		return
	}
	if err != nil {
		sh.chatTopicSearchTopics.Set(nil)
		sh.chatTopicSearchErr.Set(err.Error())
		sh.chatTopicSearchStatus.Set(history.Error)
		return
	}
	sh.chatTopicSearchErr.Set("")
	sh.chatTopicSearchTopics.Set(topics)
	sh.chatTopicSearchStatus.Set(history.Ready)
}

// retryTopicSearch repeats the failed search's keyword: the Retry button of
// the search's error line. The field's text stays as it was.
func (sh *Shell) retryTopicSearch() {
	if sh.chatTopicSearchStatus == nil || sh.chatTopicSearchStatus.Peek() != history.Error {
		return
	}
	if sh.chatTopicSearchFor == "" {
		return
	}
	sh.runTopicSearch(sh.chatTopicSearchFor)
}

// onTopicSearchChange follows the search field's text as the user edits it:
// emptying the field — through its clear control, or by deleting the text —
// leaves search mode, the normal conversation list back. Typing a keyword
// only changes the field's text until Enter runs the search.
func (sh *Shell) onTopicSearchChange() {
	if sh.chatTopicSearch == nil || sh.chatTopicSearchStatus == nil {
		return
	}
	if sh.chatTopicSearch.Peek() == "" && sh.chatTopicSearchStatus.Peek() != history.Idle {
		sh.resetTopicSearch()
	}
}

// resetTopicSearch leaves search mode: the field empties, the search's
// keyword, rows and error line go, the column's normal conversation list
// shows again, and an answer still on its way is dropped. It runs when the
// search is cleared, and when a chat opens or closes — switching agents or
// signing out starts with an empty field and the normal list.
func (sh *Shell) resetTopicSearch() {
	if sh.chatTopicSearchStatus == nil {
		return
	}
	sh.chatTopicSearchSeq++
	sh.chatTopicSearchFor = ""
	if sh.chatTopicSearch != nil {
		sh.chatTopicSearch.Set("")
	}
	if sh.chatTopicSearchErr != nil {
		sh.chatTopicSearchErr.Set("")
	}
	if sh.chatTopicSearchTopics != nil {
		sh.chatTopicSearchTopics.Set(nil)
	}
	sh.chatTopicSearchStatus.Set(history.Idle)
}

// updateTopicSearchRow rewrites the search result row for topicId with fn
// while search rows show, so a rename or pin made from a result row shows
// there as it shows in the loaded list.
func (sh *Shell) updateTopicSearchRow(topicId string, fn func(history.Topic) history.Topic) {
	if sh.chatTopicSearchTopics == nil {
		return
	}
	rows := sh.chatTopicSearchTopics.Peek()
	for i := range rows {
		if rows[i].Id != topicId {
			continue
		}
		next := append([]history.Topic(nil), rows...)
		next[i] = fn(next[i])
		sh.chatTopicSearchTopics.Set(next)
		return
	}
}

// removeTopicSearchRow drops topicId from the search result rows while they
// show: the conversation was deleted from its result row.
func (sh *Shell) removeTopicSearchRow(topicId string) {
	if sh.chatTopicSearchTopics == nil {
		return
	}
	rows := sh.chatTopicSearchTopics.Peek()
	kept := make([]history.Topic, 0, len(rows))
	removed := false
	for _, row := range rows {
		if row.Id == topicId {
			removed = true
			continue
		}
		kept = append(kept, row)
	}
	if removed {
		sh.chatTopicSearchTopics.Set(kept)
	}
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
		c.Post(func() { sh.finishFavoriteTopic(id, favorite, err) })
	}()
}

// finishFavoriteTopic ends a pin or unpin once topic.updateTopic and the
// reload of the conversation list answered: the busy lock goes, a success
// shows the new pin state on the conversation's search result row when one
// shows, and a failure's message becomes the column's error line. A finish
// whose row is no longer the one in flight (the chat closed or the app
// signed out) is ignored.
func (sh *Shell) finishFavoriteTopic(id string, favorite bool, err error) {
	if sh.chatTopicBusy == nil || sh.chatTopicBusy.Peek() != id {
		return
	}
	sh.chatTopicBusy.Set("")
	if err != nil {
		if sh.chatTopicActionErr != nil {
			sh.chatTopicActionErr.Set(err.Error())
		}
		return
	}
	sh.updateTopicSearchRow(id, func(t history.Topic) history.Topic {
		t.Favorite = favorite
		return t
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
		c.Post(func() { sh.finishRenameTopic(id, title, err) })
	}()
}

// finishRenameTopic ends the rename once topic.updateTopic answered: the
// editor closes, the row shows the new title (or the old one when it failed)
// — on a search result row too — and a failure's message becomes the
// column's error line. A finish whose row is no longer the one in flight
// (the chat closed or the app signed out) is ignored.
func (sh *Shell) finishRenameTopic(id, title string, err error) {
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
		return
	}
	sh.renameChatTab(id, title)
	sh.updateTopicSearchRow(id, func(t history.Topic) history.Topic {
		t.Title = title
		return t
	})
	sh.refreshRecents()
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
// confirmation closes, the deleted conversation's search result row and
// draft go and a failure's message becomes the column's error line with the
// row kept. A finish whose row is no longer the one in flight (the chat
// closed or the app signed out) is ignored.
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
	sh.removeTopicSearchRow(id)
	sh.removeDraft(draftKey(sh.chatAgentId, id))
	sh.dropDeletedTopicTab(id)
	sh.refreshRecents()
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
