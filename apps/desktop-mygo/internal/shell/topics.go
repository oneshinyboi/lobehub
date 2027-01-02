package shell

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// topicRowHeight is the height of a conversation row, as LobeHub's NavItem
// (36 DIP).
const topicRowHeight = 36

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
	// draftHint is the red [Draft] hint a saved conversation row shows
	// before its title while its topic holds an unsent composer draft: 12 DIP
	// in the danger colour, as LobeHub's title prefix shows it.
	draftHint = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.Danger),
		s.SingleLine(true),
	)
	// topicRowIconBox is a conversation row's leading slot: the 28 DIP box
	// LobeHub's NavItem shows its row icon in — an empty 16 DIP placeholder
	// for a topic without one — so every title starts at the same inset.
	topicRowIconBox = s.Of(
		s.Width(28),
		s.Height(28),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	)
	// topicRowIconSlot is the 16 DIP placeholder inside the leading slot: an
	// ordinary topic draws no glyph there (LobeHub's idleIconPlaceholder).
	topicRowIconSlot = s.Of(
		s.Width(16),
		s.Height(16),
		s.NoShrink(true),
	)
	// topicRowContent is the row's content beside the icon slot: the [Draft]
	// hint when the topic holds one, then the title.
	topicRowContent = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Grow(1),
		s.MinWidth(0),
	)
	// topicRowMore is a conversation row's hover-revealed ⋯ menu button:
	// LobeHub's 24 DIP borderless ActionIcon at the row's end.
	topicRowMore = s.Of(
		s.Width(24),
		s.Height(24),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// topicEmptyRow is the empty Topics list's Start new topic row, as
	// LobeHub's EmptyNavItem draws it: a 36 DIP row with the Plus glyph in
	// the 28 DIP icon box and the title in the secondary text colour,
	// disabled (and dimmed) while the composer is disabled.
	topicEmptyRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Width(s.Fill),
		s.Height(36),
		s.Padding(0, 4),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Disabled(s.Cursor(s.CursorDefault), s.Opacity(0.5)),
	)
	// topicEmptyLabel is the empty row's title: 14 DIP, secondary.
	topicEmptyLabel = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.TextMuted),
		s.Grow(1),
		s.SingleLine(true),
	)
)

// The conversation row's ⋯ menu icons, from the row's Lucide glyphs: Pin or
// PinOff, the rename pencil and the delete trash.
var (
	pinMenuIcon    = newMenuIcon(pinIcon)
	pinOffMenuIcon = newMenuIcon(pinOffIcon)
	pencilMenuIcon = newMenuIcon(pencilIcon)
	trashMenuIcon  = newMenuIcon(trashIcon)
)

// topicRowMoreLabel is the accessible name of a conversation row's ⋯ menu
// button, as the sidebar's other row menus name theirs.
const topicRowMoreLabel = "More"

// pinIcon is Lucide's pin icon, the glyph of a conversation's Pin action
// while the conversation is not pinned.
var pinIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17v5"/><path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z"/></svg>`))

// pinOffIcon is Lucide's pin-off icon, the glyph of a conversation's Unpin
// action while the conversation is pinned.
var pinOffIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 17v5"/><path d="M15 9.34V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H7.89"/><path d="m2 2 20 20"/><path d="M9 9v1.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h11"/></svg>`))

// messageSquarePlusIcon is Lucide's message-square-plus icon, the glyph of
// the agent sidebar's Start new topic row (LobeHub's NavItem icon for
// topic:actions.addNewTopic).
var messageSquarePlusIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 17a2 2 0 0 1-2 2H6.828a2 2 0 0 0-1.414.586l-2.202 2.202A.71.71 0 0 1 2 21.286V5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2z"/><path d="M12 8v6"/><path d="M9 11h6"/></svg>`))

// topicsLoading reports, for a binding, whether the topics list shows its
// loading line: the agent's conversations are loading, or a search is in
// flight.
func (sh *Shell) topicsLoading() bool {
	if sh.chatTopicsStatus == nil {
		return false
	}
	if sh.chatTopicsStatus.Get() == history.Loading {
		return true
	}
	return sh.chatTopicSearchStatus != nil && sh.chatTopicSearchStatus.Get() == history.Loading
}

// topicSearchActive reports, for a binding, whether the topics list shows a
// search's outcome in place of the conversation list: a search ran and was
// neither cleared nor reset since — in flight, failed or showing its rows.
func (sh *Shell) topicSearchActive() bool {
	return sh.chatTopicSearchStatus != nil && sh.chatTopicSearchStatus.Get() != history.Idle
}

// topicsList is the agent's conversations as the agent sidebar lists them at
// rest: when the agent has none, LobeHub's EmptyNavItem — a Start new topic
// row in place of the list — otherwise the conversation rows in LobeHub's
// groups, the Pinned favourites first and then the updated-time buckets
// (Today, Yesterday, This week, This month, then the months and years
// before), and the Show more button under them while the agent has more
// conversations than are loaded.
func (sh *Shell) topicsList() {
	ui.Show(func() bool { return len(sh.chatTopics.Get()) == 0 }, func() {
		sh.topicsEmptyRow()
	}, func() {
		ui.Column().Style(topicsListStyle).Children(func() {
			ui.For(func() []topicGroup { return sh.topicGroups() },
				func(g topicGroup) string { return g.id },
				func(g topicGroup) { sh.topicGroupView(g) })
			sh.topicsMoreButton()
		})
	})
}

// topicsEmptyRow is the empty Topics list's row, as LobeHub's EmptyNavItem
// draws it: a Plus glyph in the 28 DIP icon box and "Start new topic", which
// opens the agent's new chat; disabled while the composer is disabled, as
// the Start new topic row above the list is.
func (sh *Shell) topicsEmptyRow() {
	btn := ui.ButtonBase().
		Key("chat-topics-empty-new-topic").
		Label(startNewTopicLabel).
		Style(topicEmptyRow).
		Disabled(func() bool { return sh.chatComposerDisabled() }).
		OnClick(sh.newChat)
	btn.Children(func() {
		ui.Box().Style(topicRowIconBox).Children(func() {
			ui.Icon(plusIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(startNewTopicLabel).Style(topicEmptyLabel)
	})
}

// topicSearchField is the agent sidebar's topic search field, under the
// Topics header: MyGo's search field (magnifier, and a clear control once it
// holds text) carrying LobeHub's topic search placeholder and the accessible
// name "Search topics". Typing only changes the field's text. Enter searches
// the open agent's conversations for the trimmed keyword through
// topic.searchTopics, or, for empty trimmed text, leaves search mode; the
// field's clear control empties the field and leaves search mode too. The
// Search navigation row gives the field the focus.
func (sh *Shell) topicSearchField() {
	ui.OnCleanup(func() { sh.topicSearchInput = nil })
	field := ui.SearchField(sh.chatTopicSearch)
	sh.clockKey(field.Element)
	field.Key("chat-topics-search")
	field.Label("Search topics")
	field.Placeholder("Search topics...")
	field.OnSubmit(sh.startTopicSearch)
	field.OnChange(sh.onTopicSearchChange)
	sh.topicSearchInput = field
}

// topicSearchResultsView is what the Topics section shows while a search is
// the one on show: a failed search's error line with a Retry button that
// repeats the same keyword, or the search's rows — the same conversation rows
// as the list, without Show more — or, when nothing matched, the muted text
// "No search results found.". A search in flight shows the list's loading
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
			ui.Column().Style(topicsListStyle).Children(func() {
				ui.For(sh.chatTopicSearchTopics, func(t history.Topic) string { return t.Id }, func(t history.Topic) {
					sh.conversationRow(t)
				})
			})
		})
	})
}

// startTopicSearch runs the Topics search field's search from the field's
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
// the section's loading line until it answers. A search in flight is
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
// keyword, rows and error line go, the section's normal conversation list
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

// resetTopicActions clears the Topics section's inline rename and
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
	if sh.topicRowHover != nil {
		sh.topicRowHover.Set("")
	}
}

// conversationRow is one saved conversation of the agent sidebar's Topics
// section: while its title is edited it is the inline editor, otherwise the
// row itself.
func (sh *Shell) conversationRow(t history.Topic) {
	ui.Show(func() bool { return sh.chatTopicEdit.Get() == t.Id }, func() {
		sh.renameTopicRow(t)
	}, func() {
		sh.topicRow(t)
	})
}

// chatOpenTopicId returns the id of the conversation the chat shows open —
// the selected saved conversation, or the topic its first send created —
// "" for a new chat. It reads the signals, so call it inside a binding.
func (sh *Shell) chatOpenTopicId() string {
	if sh.chatTopicId != nil {
		if id := sh.chatTopicId.Get(); id != "" {
			return id
		}
	}
	return sh.chatSaveTopicId
}

// chatOpenTopicIdPeek is chatOpenTopicId without following any signal: for
// the tab route, the titles and the handlers that work out which
// conversation the open chat shows.
func (sh *Shell) chatOpenTopicIdPeek() string {
	if sh.chatTopicId != nil {
		if id := sh.chatTopicId.Peek(); id != "" {
			return id
		}
	}
	return sh.chatSaveTopicId
}

// topicRow is one conversation of the Topics list, as LobeHub's NavItem
// shows it: the 28 DIP leading icon slot (an ordinary topic draws no glyph),
// the red [Draft] hint while the topic holds an unsent draft and the title;
// the open conversation's row is filled. While the pointer is over the row
// — or the row awaits its delete confirmation or a request for it — its
// trailing actions show: the ⋯ menu of the conversation's actions, or
// Confirm and Cancel. Clicking the row selects the conversation unless it is
// confirming its delete or a request is in flight.
func (sh *Shell) topicRow(t history.Topic) {
	row := ui.Row().
		Style(agentRow, s.Checked(s.Background(s.Palette.SurfaceHover))).
		Key("chat-topic-" + t.Id)
	row.Checked(func() bool { return sh.chatOpenTopicId() == t.Id })
	row.OnHover(func(in bool) {
		if sh.topicRowHover == nil {
			return
		}
		if in {
			sh.topicRowHover.Set(t.Id)
		} else if sh.topicRowHover.Peek() == t.Id {
			sh.topicRowHover.Set("")
		}
	})
	row.OnClick(func() {
		if sh.chatTopicConfirm.Peek() == t.Id || sh.chatTopicBusy.Peek() != "" {
			return
		}
		sh.selectTopic(t)
	})
	row.Children(func() {
		ui.Box().Style(topicRowIconBox).Children(func() {
			ui.Box().Style(topicRowIconSlot)
		})
		ui.Row().Style(topicRowContent).Children(func() {
			ui.Show(func() bool { return sh.showDraftHint(t) }, func() {
				ui.Text("[Draft]").Style(draftHint)
			})
			ui.Text(history.TopicLabel(t)).Style(agentTitle)
		})
		ui.Show(func() bool { return sh.topicRowActionsShown(t.Id) }, func() {
			sh.topicRowActions(t)
		})
	})
}

// topicRowActionsShown reports, for a binding, whether the conversation row
// id shows its trailing actions: while the pointer is over the row, as
// LobeHub's NavItem reveals its actions on hover — and while the row awaits
// its delete confirmation or a conversation request for it is in flight, so
// the controls that started it stay offered.
func (sh *Shell) topicRowActionsShown(id string) bool {
	if sh.topicRowHover != nil && sh.topicRowHover.Get() == id {
		return true
	}
	if sh.chatTopicConfirm != nil && sh.chatTopicConfirm.Get() == id {
		return true
	}
	return sh.chatTopicBusy != nil && sh.chatTopicBusy.Get() == id
}

// topicRowActions is a conversation row's trailing actions: while the row
// confirms its delete, Confirm and Cancel; otherwise the 24 DIP ⋯ menu
// button whose menu holds the conversation's actions (Pin or Unpin, Rename
// and Delete), as LobeHub's row ⋯ menu does.
func (sh *Shell) topicRowActions(t history.Topic) {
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
		btn := ui.ButtonBase().
			Key("chat-topic-more-" + t.Id).
			Label(topicRowMoreLabel).
			Style(topicRowMore)
		btn.Menu(func(m *ui.Menu) { sh.topicRowMenu(m, t) })
		btn.Children(func() {
			ui.Icon(moreIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
		})
	})
}

// topicRowMenu fills a conversation row's ⋯ menu: Pin (Unpin while the
// conversation is pinned), Rename and, under its divider, the danger Delete
// — the conversation's actions a row offers, as LobeHub's row ⋯ menu
// carries them. A request in flight disables the items.
func (sh *Shell) topicRowMenu(m *ui.Menu, t history.Topic) {
	busy := sh.chatTopicBusy != nil && sh.chatTopicBusy.Peek() != ""
	glyph := pinMenuIcon
	if t.Favorite {
		glyph = pinOffMenuIcon
	}
	pinItem := m.Item(pinLabel(t.Favorite)).Icon(glyph).OnClick(func() { sh.toggleFavoriteTopic(t) })
	pinItem.Disabled(busy)
	renameItem := m.Item(topicRenameLabel).Icon(pencilMenuIcon).OnClick(func() { sh.startRenameTopic(t) })
	renameItem.Disabled(busy)
	m.Separator()
	deleteItem := m.Item(topicDeleteLabel).Danger().Icon(trashMenuIcon).OnClick(func() { sh.startDeleteTopic(t) })
	deleteItem.Disabled(busy)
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

// pinLabel returns the accessible name of a conversation's pin action: Pin
// while the conversation is not pinned and Unpin while it is (Lobe's
// actions labels of the same name).
func pinLabel(favorite bool) string {
	if favorite {
		return "Unpin"
	}
	return "Pin"
}

// toggleFavoriteTopic pins or unpins the conversation through
// topic.updateTopic {id, value: {favorite: !t.Favorite}} and reloads the
// agent's conversations so the server's order applies (favourites first). It
// clears the section's error line, ignores clicks while another conversation
// request is in flight, and marks the conversation busy until the reload
// answered; a failure shows the section's error line and keeps the list as it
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
// shows, and a failure's message becomes the section's error line. A finish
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
		ui.Box().Style(topicRowIconBox).Children(func() {
			ui.Box().Style(topicRowIconSlot)
		})
		field := ui.TextInput(sh.chatTopicDraft)
		sh.clockKey(field.Element)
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
// failure shows an error line in the section and keeps the old title.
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
// line in the section and keeps the row.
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
// draft go and a failure's message becomes the section's error line with the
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

// topicsMoreButton is the Topics section's Show more button under the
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
// request is in flight; a failure shows the section's error line and keeps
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
