package shell

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// The topic header's wording, as LobeHub's chat and topic locales word it:
// the topic menu's actions (topic.actions.pin/unpin, topic.actions.autoRename,
// common.rename, topic.actions.copySessionId with its success toast, and
// common.delete), the Overview toggle and the Working panel button
// (workingPanel.overview.title, workingPanel.title), the working panel's tabs
// (workingPanel.overview.title, workingPanel.browser.title), its close
// control (workingPanel.tabs.closePanel) and the Overview's empty state
// (workingPanel.overview.emptyTitle, workingPanel.overview.empty).
const (
	topicMenuLabel            = "More actions"
	topicSmartRenameLabel     = "Smart rename"
	topicRenameLabel          = "Rename"
	topicCopyIdLabel          = "Copy topic ID"
	topicCopyIdDone           = "Topic ID copied"
	topicDeleteLabel          = "Delete"
	workingOverviewTitle      = "Overview"
	workingPanelLabel         = "Working panel"
	workingPanelCloseLabel    = "Close panel"
	workingOverviewEmptyTitle = "Ready to work"
	workingOverviewEmptyDesc  = "Workspace activity and outputs will appear here as the agent works."
	topicUpdatedAtPrefix      = "Updated at "
	// workingPanelTabOverview and workingPanelTabBrowser are the working
	// panel's tab keys: the Overview tab and LobeHub's BROWSER_TAB_KEY
	// ('browser').
	workingPanelTabOverview = "overview"
	workingPanelTabBrowser  = "browser"
)

var (
	// moreIcon is Lucide's ellipsis icon (MoreHorizontal): the glyph of the
	// topic menu button, as LobeHub's HeaderActions shows it.
	moreIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/></svg>`))
	// layoutDashboardIcon is Lucide's layout-dashboard icon: the Overview
	// toggle's glyph.
	layoutDashboardIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="7" height="9" x="3" y="3" rx="1"/><rect width="7" height="5" x="14" y="3" rx="1"/><rect width="7" height="9" x="14" y="12" rx="1"/><rect width="7" height="5" x="3" y="16" rx="1"/></svg>`))
	// panelRightOpenIcon is Lucide's panel-right-open icon: the Working panel
	// button's glyph.
	panelRightOpenIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M15 3v18"/><path d="m10 15-3-3 3-3"/></svg>`))
	// panelRightCloseIcon is Lucide's panel-right-close icon: the working
	// panel's close control, as LobeHub's AgentWorkingSidebar header closes the
	// panel with it.
	panelRightCloseIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M15 3v18"/><path d="m8 9 3 3-3 3"/></svg>`))
	// wandIcon is Lucide's wand-sparkles (Wand2) icon: the Smart rename item's
	// glyph.
	wandIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m21.64 3.64-1.28-1.28a1.21 1.21 0 0 0-1.72 0L2.36 18.64a1.21 1.21 0 0 0 0 1.72l1.28 1.28a1.2 1.2 0 0 0 1.72 0L21.64 5.36a1.2 1.2 0 0 0 0-1.72"/><path d="m14 7 3 3"/><path d="M5 6v4"/><path d="M19 14v4"/><path d="M10 2v2"/><path d="M7 8H3"/><path d="M21 16h-4"/><path d="M11 3H9"/></svg>`))
	// pencilLineIcon is Lucide's pencil-line icon: the Rename item's glyph.
	pencilLineIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M13 21h8"/><path d="m15 5 4 4"/><path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z"/></svg>`))
	// hashIcon is Lucide's hash icon: the Copy topic ID item's glyph.
	hashIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="4" x2="20" y1="9" y2="9"/><line x1="4" x2="20" y1="15" y2="15"/><line x1="10" x2="8" y1="3" y2="21"/><line x1="16" x2="14" y1="3" y2="21"/></svg>`))
	// boxesIcon is Lucide's boxes icon: the glyph of LobeHub's Overview empty
	// state (Ready to work).
	boxesIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2.97 12.92A2 2 0 0 0 2 14.63v3.24a2 2 0 0 0 .97 1.71l3 1.8a2 2 0 0 0 2.06 0L12 19v-5.5l-5-3z"/><path d="m7 16.5-4.74-2.85"/><path d="m7 16.5 5-3"/><path d="M7 16.5v5.17"/><path d="M12 13.5V19l3.97 2.38a2 2 0 0 0 2.06 0l3-1.8a2 2 0 0 0 .97-1.71v-3.24a2 2 0 0 0-.97-1.71L17 10.5z"/><path d="m17 16.5-5-3"/><path d="m17 16.5 4.74-2.85"/><path d="M17 16.5v5.17"/><path d="M7.97 4.42A2 2 0 0 0 7 6.13v4.37l5 3 5-3V6.13a2 2 0 0 0-.97-1.71l-3-1.8a2 2 0 0 0-2.06 0z"/><path d="M12 8 7.26 5.15"/><path d="m12 8 4.74-2.85"/><path d="M12 13.5V8"/></svg>`))
)

var (
	// chatHeaderAction is a header-row icon button of the chat view: the look
	// of the chat's icon buttons, with the pressed look LobeHub's ActionIcon
	// shows while its toggle is active.
	chatHeaderAction = s.Of(
		s.Padding(4),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Checked(s.Background(s.Palette.SurfacePressed)),
	)
	// topicMenuPanel is the ⋯ topic menu's dropdown: LobeHub's DropdownMenu
	// panel holding the topic's information at the top and its actions under
	// it, at least as wide as LobeHub's TopicInfoHeader (240).
	topicMenuPanel = s.Of(
		s.MinWidth(240),
		s.Padding(2),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// topicMenuInfoStyle is the ⋯ menu's header: the topic's title over the
	// author and the updated time, as LobeHub's TopicInfoHeader lays them out
	// (8 block, 12 inline padding).
	topicMenuInfoStyle = s.Of(
		s.Padding(8, 12),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// topicMenuTitle is the topic information's title line: bold, one line.
	topicMenuTitleStyle = s.Of(
		s.FontSize(14),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	// topicMenuSubtitle is the topic information's second line: the author
	// and the updated time, smaller and muted.
	topicMenuSubtitleStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
	)
	// topicMenuItemStyle is one action row of the ⋯ topic menu: a full-width
	// row with the action's icon and label.
	topicMenuItemStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Padding(4, 8),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// workingPanelStyle is the right-hand working panel beside the message
	// column: LobeHub's working panel — a bordered, rounded column of the
	// Overview's width (340), holding the tab strip (Overview and Browser),
	// the active tab's content and the close control.
	workingPanelStyle = s.Of(
		s.Width(workingOverviewWidth),
		s.NoShrink(true),
		s.MinHeight(0),
		s.Gap(12),
		s.Align(s.Stretch),
		s.Padding(12),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(12),
		s.Background(s.Palette.Background),
	)
	// workingPanelHeader is the working panel's header row: the tab strip
	// and its close control.
	workingPanelHeaderStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
	)
	// workingPanelTabsStyle is the working panel header's tab list: the
	// Overview and Browser tabs in a row, as LobeHub's WorkspaceTab strip.
	workingPanelTabsStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(2),
		s.MinWidth(0),
	)
	// workingPanelTabStyle is one tab of the working panel's tab strip: a
	// small row of the tab's icon and label, the active one tinted.
	workingPanelTabStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(4),
		s.Height(24),
		s.Padding(0, 8),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.TextColor(s.Palette.Text)),
		s.Checked(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)),
	)
	// workingPanelTabLabelStyle is a tab's label: one line of small text.
	workingPanelTabLabelStyle = s.Of(
		s.FontSize(12),
		s.SingleLine(true),
	)
	// workingPanelContentStyle is the active tab's content under the header:
	// a column filling what room the panel leaves.
	workingPanelContentStyle = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Gap(12),
		s.Align(s.Stretch),
	)
	// workingPanelTitleStyle is the Overview tab's heading.
	workingPanelTitleStyle = s.Of(
		s.FontSize(14),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	// workingPanelEmptyStyle is an empty state: the icon, the title and its
	// line centred in what room the panel leaves.
	workingPanelEmptyStyle = s.Of(
		s.Grow(1),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(8),
		s.Padding(16, 12),
	)
	// workingPanelEmptyTitleStyle is the empty state's title ("Ready to work").
	workingPanelEmptyTitleStyle = s.Of(
		s.FontSize(14),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
	)
	// workingPanelEmptyDescStyle is the empty state's description line.
	workingPanelEmptyDescStyle = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)
)

// workingOverviewWidth is the width of LobeHub's Overview card
// (OVERVIEW_PANEL_WIDTH).
const workingOverviewWidth = 340

// workingPanelMinMessageWidth is LobeHub's MIN_PANEL_WIDTH: the room the
// message column keeps beside the working panel — the width the composer,
// Send, the context ring and the approval control fit unclipped inside the
// column.
const workingPanelMinMessageWidth = 300

// chatSplitChromeWidth is what the chat split takes besides the message
// column: the gap between the message column and the working panel, the
// content column's padding on both sides and the working panel. With the
// panel open the message column is the content column's width less this:
// window - 644 DIP.
const chatSplitChromeWidth = chatSplitGap + 2*contentPadding + workingOverviewWidth

// initChatTopicHeader sets up the chat view's topic header state: whether the
// ⋯ topic menu shows, whether the right-hand working panel shows and which
// of its tabs (Overview or Browser) it shows. It runs once, from initChat.
func (sh *Shell) initChatTopicHeader() {
	sh.chatTopicMenuOpen = ui.NewSignal(false)
	sh.chatWorkingPanelOpen = ui.NewSignal(false)
	sh.chatWorkingPanelTab = ui.NewSignal(workingPanelTabOverview)
}

// resetChatTopicHeader closes the ⋯ topic menu: a chat being opened or closed
// and a conversation being selected start with the menu hidden.
func (sh *Shell) resetChatTopicHeader() {
	if sh.chatTopicMenuOpen != nil {
		sh.chatTopicMenuOpen.Set(false)
	}
}

// chatHeaderShown reports, for a binding, whether the header row is the chat
// view's: the Agents section with an open chat, whose title the header names.
func (sh *Shell) chatHeaderShown() bool {
	if sh.chatOpen == nil || sh.selected == nil {
		return false
	}
	return sh.current().ID == "agents" && sh.chatOpen.Get()
}

// chatOpenTopic returns the conversation the chat view shows open — the
// selected saved conversation (chatTopicId), or the topic the chat's first
// send created (chatSaveTopicId) — with its record from the loaded
// conversations. It reads the conversation signals, so it is called inside a
// binding; ok is false while the open chat has no conversation on the server
// yet (a new chat before its first send).
func (sh *Shell) chatOpenTopic() (history.Topic, bool) {
	if sh.chatTopics == nil {
		return history.Topic{}, false
	}
	topics := sh.chatTopics.Get()
	id := ""
	if sh.chatTopicId != nil {
		id = sh.chatTopicId.Get()
	}
	if id == "" {
		id = sh.chatSaveTopicId
	}
	if id == "" {
		return history.Topic{}, false
	}
	for _, t := range topics {
		if t.Id == id {
			return t, true
		}
	}
	return history.Topic{}, false
}

// chatOpenTopicPeek is chatOpenTopic for a click handler: it peeks at the
// chat's signals instead of following them.
func (sh *Shell) chatOpenTopicPeek() (history.Topic, bool) {
	if sh.chatTopics == nil {
		return history.Topic{}, false
	}
	topics := sh.chatTopics.Peek()
	id := ""
	if sh.chatTopicId != nil {
		id = sh.chatTopicId.Peek()
	}
	if id == "" {
		id = sh.chatSaveTopicId
	}
	if id == "" {
		return history.Topic{}, false
	}
	for _, t := range topics {
		if t.Id == id {
			return t, true
		}
	}
	return history.Topic{}, false
}

// chatTopicMenuButton shows the header row's ⋯ topic menu button beside the
// chat's title while the open chat has a conversation: LobeHub's HeaderActions
// MoreHorizontal ActionIcon. Its click opens the topic menu (chatTopicMenuPanel)
// beside it — the open topic's information and its actions — and closes it
// again. A new chat, which has no conversation on the server yet, shows no
// topic menu: there is no topic to describe or act on.
func (sh *Shell) chatTopicMenuButton() {
	ui.Show(func() bool {
		if !sh.chatHeaderShown() {
			return false
		}
		_, ok := sh.chatOpenTopic()
		return ok
	}, func() {
		btn := ui.ButtonBase().
			Key("chat-topic-menu").
			Label(topicMenuLabel).
			Tooltip(topicMenuLabel).
			HasPopup(ui.PopupMenu).
			Style(chatHeaderAction).
			OnClick(sh.toggleChatTopicMenu)
		btn.Children(func() {
			ui.Icon(moreIcon).Style(s.Width(14), s.Height(14))
		})
		ui.Popover(btn, sh.chatTopicMenuOpen, func(panel ui.Element) {
			panel.Key("chat-topic-menu-panel")
			panel.Style(topicMenuPanel)
			sh.chatTopicMenuPanel()
		}, ui.Placement{Side: ui.SideBottom, Offset: 4})
	})
}

// toggleChatTopicMenu opens or closes the ⋯ topic menu: the menu button's
// click.
func (sh *Shell) toggleChatTopicMenu() {
	if sh.chatTopicMenuOpen == nil {
		return
	}
	if sh.chatTopicMenuOpen.Peek() {
		sh.chatTopicMenuOpen.Set(false)
		return
	}
	if _, ok := sh.chatOpenTopicPeek(); !ok {
		return
	}
	sh.chatTopicMenuOpen.Set(true)
}

// closeChatTopicMenu closes the ⋯ topic menu if it shows.
func (sh *Shell) closeChatTopicMenu() {
	if sh.chatTopicMenuOpen != nil {
		sh.chatTopicMenuOpen.Set(false)
	}
}

// chatTopicMenuPanel fills the ⋯ topic menu: the open topic's information at
// the top and its actions under it, in LobeHub's useMenu order and wording —
// Pin or Unpin, Smart rename and Rename, Copy topic ID, and last the danger
// Delete — with LobeHub's dividers between the groups. LobeHub's items that
// belong to a workspace, a working directory, the desktop window functions,
// the bug report lab or a document's history are left out, as is the Full
// width switch (the native window has no wide-screen layout yet). The menu is
// made anew each time it opens, for the conversation open then.
//
// LobeHub's Smart rename asks the system agent's topic model to summarise the
// conversation's title (topic.actions.autoRename); the native app has no
// system agent to send that request to, so the item opens the rename editor
// on the conversation instead of being a dead end.
func (sh *Shell) chatTopicMenuPanel() {
	t, ok := sh.chatOpenTopicPeek()
	if !ok {
		return
	}
	sh.chatTopicMenuInfo(t)
	ui.Divider().Key("chat-topic-menu-divider-info")
	glyph := pinIcon
	if t.Favorite {
		glyph = pinOffIcon
	}
	sh.chatTopicMenuItem("chat-topic-menu-pin", pinLabel(t.Favorite), glyph, false, func() {
		sh.toggleFavoriteTopic(t)
	})
	ui.Divider().Key("chat-topic-menu-divider-topic")
	sh.chatTopicMenuItem("chat-topic-menu-auto-rename", topicSmartRenameLabel, wandIcon, false, func() {
		sh.startRenameTopic(t)
	})
	sh.chatTopicMenuItem("chat-topic-menu-rename", topicRenameLabel, pencilLineIcon, false, func() {
		sh.startRenameTopic(t)
	})
	ui.Divider().Key("chat-topic-menu-divider-rename")
	sh.chatTopicMenuItem("chat-topic-menu-copy-id", topicCopyIdLabel, hashIcon, false, func() {
		sh.copyTopicId(t.Id)
	})
	ui.Divider().Key("chat-topic-menu-divider-delete")
	sh.chatTopicMenuItem("chat-topic-menu-delete", topicDeleteLabel, trashIcon, true, func() {
		sh.startDeleteTopic(t)
	})
}

// chatTopicMenuInfo is the ⋯ menu's header, LobeHub's TopicInfoHeader: the
// open topic's title on its bold first line and, under it, who wrote it and
// when it last changed. The second line is left out when there is nothing to
// say (no name loaded and no updated time).
func (sh *Shell) chatTopicMenuInfo(t history.Topic) {
	ui.Column().Style(topicMenuInfoStyle).Key("chat-topic-menu-info").Children(func() {
		ui.Text(history.TopicLabel(t)).Style(topicMenuTitleStyle)
		ui.Show(func() bool { return sh.topicInfoLine(t) != "" }, func() {
			ui.Text(func() string { return sh.topicInfoLine(t) }).Style(topicMenuSubtitleStyle)
		})
	})
}

// topicInfoLine is the ⋯ menu header's second line for t: the signed-in
// user's display name — the topic's author, which GET /api/v1/users/me gives
// as it does the Home greeting's and the user message's name — and LobeHub's
// "Updated at <time>" (topic info.updatedAt), space separated. A part that is
// not known is left out; both unknown is "".
func (sh *Shell) topicInfoLine(t history.Topic) string {
	author := ""
	if sh.userName != nil {
		author = strings.TrimSpace(sh.userName.Get())
	}
	return strings.TrimSpace(author + " " + topicUpdatedAtLabel(t.UpdatedAt))
}

// topicUpdatedAtLabel words when a topic last changed as LobeHub's topic menu
// shows it: "Updated at 05/27/2026, 12:15 AM" (topic info.updatedAt around the
// date as its toLocaleString call formats it in the English locale: the
// two-digit month, day and year and the two-digit hour and minute). The zero
// time, which the server did not record, has no label.
func topicUpdatedAtLabel(updatedAt time.Time) string {
	if updatedAt.IsZero() {
		return ""
	}
	return topicUpdatedAtPrefix + updatedAt.In(time.Local).Format("01/02/2006, 03:04 PM")
}

// chatTopicMenuItem adds one action row of the ⋯ topic menu: a menu item
// named label with its icon before the label, in the danger colour for the
// menu's danger item (Delete). Clicking it closes the menu and runs action.
func (sh *Shell) chatTopicMenuItem(key, label string, glyph *ui.SVG, danger bool, action func()) {
	item := ui.ButtonBase().
		Key(key).
		Label(label).
		Role(ui.RoleMenuItem).
		Style(topicMenuItemStyle)
	item.OnClick(func() {
		sh.closeChatTopicMenu()
		action()
	})
	item.Children(func() {
		color := s.TextColor(s.Palette.Text)
		if danger {
			color = s.TextColor(s.Palette.Danger)
		}
		ui.Icon(glyph).Style(s.Width(14), s.Height(14), color)
		ui.Text(label).Style(s.FontSize(14), color)
	})
}

// copyTopicId copies the topic's id to the clipboard and shows LobeHub's
// success toast for topic.actions.copySessionId, "Topic ID copied".
func (sh *Shell) copyTopicId(id string) {
	if id == "" {
		return
	}
	c := ui.Current()
	c.WriteClipboard(id)
	c.Toast(topicCopyIdDone)
}

// chatWorkingPanelToggles shows the chat header's working panel controls at the
// right end of the header row, as LobeHub's WorkingPanelToggle does: the
// Overview toggle — pressed while the panel renders, opening it and closing
// it again — and, while the panel is not rendered, the Working panel button
// that opens it (LobeHub renders it only while its right panel is closed).
// Both carry their label as the tooltip too. The controls follow what the
// panel renders, so with the window too narrow for the panel (see
// chatWorkingPanelFits) the toggle reads unchecked and the Working panel
// button stays offered while the user's own choice is kept.
func (sh *Shell) chatWorkingPanelToggles() {
	ui.Show(sh.chatHeaderShown, func() {
		overview := ui.ButtonBase().
			Key("chat-overview-toggle").
			Label(workingOverviewTitle).
			Tooltip(workingOverviewTitle).
			Style(chatHeaderAction).
			Checked(func() bool { return sh.chatWorkingPanelShown() }).
			OnClick(sh.toggleChatWorkingPanel)
		overview.Children(func() {
			ui.Icon(layoutDashboardIcon).Style(s.Width(14), s.Height(14))
		})
		ui.Show(func() bool { return !sh.chatWorkingPanelShown() }, func() {
			panel := ui.ButtonBase().
				Key("chat-working-panel-toggle").
				Label(workingPanelLabel).
				Tooltip(workingPanelLabel).
				Style(chatHeaderAction).
				OnClick(sh.openChatWorkingPanel)
			panel.Children(func() {
				ui.Icon(panelRightOpenIcon).Style(s.Width(14), s.Height(14))
			})
		})
	})
}

// chatWorkingPanelFits reports, for a binding, whether the message column
// keeps workingPanelMinMessageWidth (LobeHub's MIN_PANEL_WIDTH, 300 DIP)
// beside the working panel. With the panel open the message column is the
// content column's width (the window minus the 240 DIP sidebar) less
// chatSplitChromeWidth: the 16 DIP gap between the message column and the
// panel + the content column's 24 DIP padding each side + the panel 340 =
// 404 DIP, so window - 644 DIP. The panel shows from a 944 DIP window up (the
// window's minimum is 960 DIP). It reads the content column's measured
// width, so the answer follows the window as it resizes.
func (sh *Shell) chatWorkingPanelFits() bool {
	if sh.contentSize == nil {
		return false
	}
	return sh.contentSize.Get().Width-chatSplitChromeWidth >= workingPanelMinMessageWidth
}

// chatWorkingPanelFitsPeek is chatWorkingPanelFits for click handlers,
// reading the measured width without subscribing.
func (sh *Shell) chatWorkingPanelFitsPeek() bool {
	if sh.contentSize == nil {
		return false
	}
	return sh.contentSize.Peek().Width-chatSplitChromeWidth >= workingPanelMinMessageWidth
}

// chatWorkingPanelShown reports, for a binding, whether the right-hand
// working panel renders: the user's own choice (chatWorkingPanelOpen) while
// the message column keeps room for it (chatWorkingPanelFits). As LobeHub's
// showRightPanel, the fit check overrides only the rendered state — the
// choice is kept, so a panel hidden for want of room comes back by itself
// once the window widens past the threshold.
func (sh *Shell) chatWorkingPanelShown() bool {
	if sh.chatWorkingPanelOpen == nil {
		return false
	}
	return sh.chatWorkingPanelOpen.Get() && sh.chatWorkingPanelFits()
}

// chatWorkingPanelShownPeek is chatWorkingPanelShown for click handlers,
// reading the signals without subscribing.
func (sh *Shell) chatWorkingPanelShownPeek() bool {
	if sh.chatWorkingPanelOpen == nil {
		return false
	}
	return sh.chatWorkingPanelOpen.Peek() && sh.chatWorkingPanelFitsPeek()
}

// toggleChatWorkingPanel opens the right-hand working panel on its Overview
// tab, or collapses it when it renders: the Overview toggle's click, which as
// LobeHub's shows the Overview view when it opens. The toggle reads what the
// panel renders, so while the window is too narrow for the panel the click
// still makes the user's choice to open (the panel comes back when the window
// widens).
func (sh *Shell) toggleChatWorkingPanel() {
	if sh.chatWorkingPanelOpen == nil {
		return
	}
	open := !sh.chatWorkingPanelShownPeek()
	if open && sh.chatWorkingPanelTab != nil {
		sh.chatWorkingPanelTab.Set(workingPanelTabOverview)
	}
	sh.chatWorkingPanelOpen.Set(open)
}

// openChatWorkingPanel opens the right-hand working panel: the Working panel
// button's click. It shows the tab the panel last had; a Browser tab makes
// the open conversation's browser page when it has none.
func (sh *Shell) openChatWorkingPanel() {
	if sh.chatWorkingPanelOpen != nil {
		sh.chatWorkingPanelOpen.Set(true)
		sh.ensureWorkingBrowser()
	}
}

// openChatWorkingPanelOverview opens the right-hand working panel on its
// Overview tab: the Plus menu's Tools, Skills and advanced parameters rows,
// which LobeHub opens on tabs of their own the native panel does not carry
// yet.
func (sh *Shell) openChatWorkingPanelOverview() {
	if sh.chatWorkingPanelTab != nil {
		sh.chatWorkingPanelTab.Set(workingPanelTabOverview)
	}
	sh.openChatWorkingPanel()
}

// closeChatWorkingPanel collapses the right-hand working panel: its close
// control's click. The chat column takes the room back.
func (sh *Shell) closeChatWorkingPanel() {
	if sh.chatWorkingPanelOpen != nil {
		sh.chatWorkingPanelOpen.Set(false)
	}
}

// chatWorkingPanelView is the right-hand working panel beside the message
// column, as LobeHub's AgentWorkingSidebar sits right of the conversation:
// its tab strip — the Overview tab and the Browser tab (Globe2Icon, label
// workingPanel.browser.title) — with the panel's close control, and the
// active tab's content. It renders only while the user asked for it and the
// message column keeps 300 DIP beside it (chatWorkingPanelShown), so at a
// narrow window the chat takes the full width instead of the panel trailing
// past the window edge. The Overview tab keeps F-099's Overview view: the
// Overview heading and LobeHub's empty state — "Ready to work" over its line
// about workspace activity and outputs. The Browser tab is
// workingPanelBrowserContent. LobeHub's other working panel tabs and its
// working-directory sections are not built here.
func (sh *Shell) chatWorkingPanelView() {
	ui.Show(sh.chatWorkingPanelShown, func() {
		ui.Column().Style(workingPanelStyle).
			Key("chat-working-panel").
			Role(ui.RoleRegion).
			Label(func() string {
				if sh.chatWorkingPanelTab.Get() == workingPanelTabBrowser {
					return browserTabTitle
				}
				return workingOverviewTitle
			}).
			Children(func() {
				ui.Row().Style(workingPanelHeaderStyle).Children(func() {
					ui.Row().Style(workingPanelTabsStyle).
						Key("chat-working-panel-tabs").
						Role(ui.RoleTabList).
						Label("Working panel tabs").
						Children(func() {
							sh.workingPanelTabItem(workingPanelTabOverview, workingOverviewTitle, layoutDashboardIcon)
							sh.workingPanelTabItem(workingPanelTabBrowser, browserTabTitle, globe2Icon)
						})
					ui.Spacer()
					closeBtn := ui.ButtonBase().
						Key("chat-working-panel-close").
						Label(workingPanelCloseLabel).
						Tooltip(workingPanelCloseLabel).
						Style(chatHeaderAction).
						OnClick(sh.closeChatWorkingPanel)
					closeBtn.Children(func() {
						ui.Icon(panelRightCloseIcon).Style(s.Width(14), s.Height(14))
					})
				})
				ui.Show(func() bool { return sh.chatWorkingPanelTab.Get() == workingPanelTabOverview }, func() {
					sh.chatWorkingPanelOverview()
				})
				ui.Show(func() bool { return sh.chatWorkingPanelTab.Get() == workingPanelTabBrowser }, func() {
					ui.DynamicOn(func() string {
						if sh.chatConversation == nil {
							return ""
						}
						return sh.chatConversation.Get()
					}, func(conversation string) {
						sh.workingPanelBrowserContent(conversation)
					})
				})
			})
	})
}

// workingPanelTabItem adds one tab of the working panel's tab strip: a tab
// named label with the icon glyph, selected while it is the panel's tab,
// which makes it the panel's tab when clicked.
func (sh *Shell) workingPanelTabItem(tab, label string, icon *ui.SVG) {
	el := ui.Row().
		Key("chat-working-panel-tab-" + tab).
		Role(ui.RoleTab).
		Label(label).
		Style(workingPanelTabStyle).
		Selected(func() bool { return sh.chatWorkingPanelTab.Get() == tab })
	el.OnClick(func() { sh.selectWorkingPanelTab(tab) })
	el.Children(func() {
		ui.Icon(icon).Style(s.Width(14), s.Height(14))
		ui.Text(label).Style(workingPanelTabLabelStyle)
	})
}

// chatWorkingPanelOverview is the working panel's Overview tab, as F-099
// built it: the Overview heading over LobeHub's empty state — "Ready to
// work" and its line about workspace activity and outputs.
func (sh *Shell) chatWorkingPanelOverview() {
	ui.Column().Style(workingPanelContentStyle).Key("chat-working-panel-overview").Children(func() {
		ui.Text(workingOverviewTitle).
			Key("chat-working-panel-title").
			Role(ui.RoleHeading).Level(2).
			Style(workingPanelTitleStyle)
		ui.Column().Style(workingPanelEmptyStyle).Children(func() {
			ui.Icon(boxesIcon).Style(s.Width(40), s.Height(40), s.TextColor(s.Palette.TextMuted))
			ui.Text(workingOverviewEmptyTitle).Style(workingPanelEmptyTitleStyle)
			ui.Text(workingOverviewEmptyDesc).Style(workingPanelEmptyDescStyle)
		})
	})
}
