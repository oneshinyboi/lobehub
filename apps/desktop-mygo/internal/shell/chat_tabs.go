package shell

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// chatTabNewID is the id of the tab holding the open agent's unsaved new
// chat: its key is chat-tab-new and its title "New chat". No saved
// conversation's id is spelled "new".
const chatTabNewID = "new"

// chatTabNewTitle is the title of the unsaved new chat's tab.
const chatTabNewTitle = "New chat"

// LobeHub's tabLayout.ts strip geometry, in DIPs: a tab is at most 200 wide
// and shrinks toward 40 as more tabs share the strip, the active tab held
// at 150 while the others divide what is left so the current conversation
// keeps a readable title; tabs are 2 apart, the New tab button is 26 wide
// with a gap after the last tab next to it, and the overflow control the
// strip shows when the tabs do not fit is 34 wide.
const (
	chatTabMaxWidth       = 200
	chatTabMinWidth       = 40
	chatTabActiveMinWidth = 150
	chatTabGap            = 2
	chatTabNewWidth       = 26
	chatTabNewButtonWidth = chatTabNewWidth + chatTabGap
	chatTabOverflowWidth  = 34
	// chatTabHeight is LobeHub's TAB_HEIGHT: the tab's box.
	chatTabHeight = 26
	// chatTabPadding is the room the tab's title starts after, and
	// chatTabCloseRoom the room its close button takes at its end (the 16
	// DIP button and its 2 DIP inset, beside the title's own).
	chatTabPadding   = 8
	chatTabCloseRoom = 22
	// chatTabAvatarSize is LobeHub's TAB_ICON_SIZE: the 16 DIP avatar that
	// leads every tab and is the whole face of a pinned pill.
	chatTabAvatarSize = 16
	// chatTabPinnedWidth is LobeHub's PINNED_TAB_WIDTH: the 16 DIP avatar
	// with an 8 DIP inset either side.
	chatTabPinnedWidth = chatTabAvatarSize + 8*2
	// chatTabPinnedDividerMargin is LobeHub's PINNED_DIVIDER_MARGIN: the
	// 6 DIP the pinned divider stands clear of the pinned run and the flow
	// tabs, either side of its 1 DIP line (PINNED_DIVIDER_WIDTH = 13).
	chatTabPinnedDividerMargin = 6
	chatTabPinnedDividerWidth  = chatTabPinnedDividerMargin*2 + 1
	// chatTabAvatarInset is LobeHub's TAB_INLINE_INSET: where the avatar
	// leads the tab while a title shares it with it.
	chatTabAvatarInset = 8
	// chatTabTitleGap is the room between the avatar and the title.
	chatTabTitleGap = 6
	// chatTabEndPadding is the tab's padding at its end while no close
	// control shows (LobeHub's tab end padding).
	chatTabEndPadding = 6
	// chatTabClosedGroupLimit is LobeHub's CLOSED_TAB_GROUPS_LIMIT: how
	// many closed tabs' groups the open agent's closed stack keeps, the
	// oldest dropped past it.
	chatTabClosedGroupLimit = 20
)

var (
	// chatTabsRow is the browser-style tab strip in the window's title bar:
	// the open conversations' tabs in the order they were opened, the New
	// tab button after them and, when the tabs cannot all fit, the overflow
	// control that reaches the rest. It takes the room the title bar leaves
	// between the brand and the controls — as LobeHub's TabBar fills its
	// TitleBar — and is measured to lay its tabs out.
	chatTabsRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(chatTabGap),
		s.Align(s.Center),
		s.Grow(1),
		s.MinWidth(0),
	)
	// chatTabSlot is one tab's box in the strip: as wide as the strip's
	// layout allots it — LobeHub's 200 DIPs at most, shrinking toward 40
	// before the strip overflows — and LobeHub's 26 DIP tab height. Its
	// RoleTab fills it and its close button sits over the end.
	chatTabSlot = s.Of(
		s.Height(chatTabHeight),
		s.NoShrink(true),
		s.Overflow(s.Clip),
		s.Radius(8),
	)
	// chatTabItem is the tab itself, the strip's RoleTab: the agent's
	// avatar leading the tab's title text, the title in the room its close
	// button leaves, as wide as the slot allots it, in the muted text and
	// MyGo's selected look (the accent) while it is the active tab. The
	// item at LobeHub's compact and full tiers shows avatar, title and
	// close control together.
	chatTabItem = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(chatTabTitleGap),
		s.Align(s.Center),
		s.Padding(2, chatTabCloseRoom, 2, chatTabPadding),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.TextColor(s.Palette.Text), s.Background(s.Palette.SurfaceHover)),
	)
	// chatTabNarrowItem is the tab at LobeHub's narrow tier: the avatar and
	// the title with no room kept for a close control, the title running to
	// the tab's end padding.
	chatTabNarrowItem = s.Of(
		chatTabItem,
		s.Padding(2, chatTabEndPadding, 2, chatTabAvatarInset),
	)
	// chatTabIconItem is the tab at LobeHub's icon tier — a pinned pill
	// among them: the avatar alone, centred in the box, its title and the
	// close control given way.
	chatTabIconItem = s.Of(
		chatTabItem,
		s.Justify(s.Center),
		s.Padding(0),
	)
	// chatTabPinnedItem is a pinned tab's pill look: the icon-tier box on
	// LobeHub's tabPinned surface, so the pill reads apart from a flow tab
	// squeezed to the same width. The active tab's accent still shows.
	chatTabPinnedItem = s.Of(
		chatTabIconItem,
		s.Background(s.Palette.SurfaceHover),
	)
	// chatTabAvatar is a tab's leading avatar: LobeHub's 16 DIP TabMetaIcon
	// circle, the agent's first letter on the colour its chat header and
	// Agents card avatar wear.
	chatTabAvatar = s.Of(
		s.Width(chatTabAvatarSize),
		s.Height(chatTabAvatarSize),
		s.NoShrink(true),
		s.Radius(chatTabAvatarSize/2),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	// chatTabAvatarInitial is the avatar's first letter, white on the
	// agent's colour.
	chatTabAvatarInitial = s.Of(
		s.FontSize(9),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Hex("#ffffff")),
	)
	// chatTabPinnedDivider is the line between the pinned run and the flow
	// tabs while any tab is pinned: LobeHub's pinnedDivider, 1 DIP wide and
	// 18 DIP high in the border colour, standing 6 DIP clear of the pinned
	// run and the flow tabs once the strip's 2 DIP gap is counted (6 on
	// the pinned side, 4 plus the gap on the flow side).
	chatTabPinnedDivider = s.Of(
		s.Width(1),
		s.Height(18),
		s.NoShrink(true),
		s.AlignSelf(s.Center),
		s.Background(s.Palette.Border),
		s.MarginLeft(chatTabPinnedDividerMargin),
		s.MarginRight(chatTabPinnedDividerMargin-chatTabGap),
	)
	// chatTabTitle is a tab's title text: one line, given the room beside
	// the close button and cut short with an ellipsis where the tab is
	// narrower than the title.
	chatTabTitle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.FontSize(13),
		s.SingleLine(true),
	)
	// chatTabClose is a tab's close button: the small X at the tab's end,
	// beside its title.
	chatTabClose = s.Of(
		s.NoShrink(true),
		s.Padding(2),
		s.MarginRight(2),
		s.Radius(4),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// chatTabAdd is the tab strip's + button, after the tabs: LobeHub's
	// 26 DIP New tab button.
	chatTabAdd = s.Of(
		s.Width(chatTabNewWidth),
		s.Height(22),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// chatTabOverflow is the strip's overflow control, after the New tab
	// button: LobeHub's 34 DIP button showing a chevron and how many tabs
	// the strip hides, which opens the list of them.
	chatTabOverflow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(2),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Width(chatTabOverflowWidth),
		s.Height(22),
		s.NoShrink(true),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// chatTabOverflowCount is the overflow control's number of hidden tabs.
	chatTabOverflowCount = s.Of(
		s.FontSize(11),
		s.TextColor(s.Palette.TextMuted),
	)
	// chatTabOverflowMenu is the panel the overflow control opens: one row
	// per tab the strip hides.
	chatTabOverflowMenu = s.Of(
		s.MinWidth(180),
		s.Padding(2),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// chatTabOverflowItem is one hidden tab's row in the overflow menu: its
	// title, cut to the panel's width.
	chatTabOverflowItem = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Padding(4, 8),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// chatTabOverflowItemText is a hidden tab's title in the overflow menu.
	chatTabOverflowItemText = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
)

// xIcon is Lucide's x icon, the glyph of each tab's close button.
var xIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`))

// chatTab is one open conversation of an agent in the tab strip: its id —
// the conversation's topic id, or chatTabNewID for the unsaved new chat —
// the title the tab shows and whether it is pinned, as LobeHub's TabItem
// holds pinned on the tab itself.
type chatTab struct {
	id     string
	title  string
	pinned bool
}

// chatClosedTab is one tab as it stood when a close took it — LobeHub's
// ClosedTab: its id, the title it showed, whether it was pinned, whether it
// was the active tab, and its place in the strip. A close records the tabs
// it closed as one group on the open agent's closed stack so Reopen closed
// tab can put them back where they stood.
type chatClosedTab struct {
	id        string
	title     string
	pinned    bool
	wasActive bool
	index     int
}

// chatNewState is the unsaved new chat's in-memory view kept while its
// tab is not shown: the messages sent in it before any topic was created,
// the send that last failed and the error line. The composer text is a
// draft like any other conversation's and lives in the drafts store.
type chatNewState struct {
	messages []*chatMessage
	failed   *chatFailedAttempt
	err      string
}

// agentTabState is one agent's tabs: the conversations opened in its tab
// strip, in the order they were opened with the pinned run at the head,
// which of them is active ("" when the agent's new-chat view shows with no
// tab active), the unsaved new chat's view state and the closed stack —
// the groups of tabs closed this session, newest last, at most
// chatTabClosedGroupLimit groups.
type agentTabState struct {
	tabs    []chatTab
	active  string
	newChat chatNewState
	closed  [][]chatClosedTab
}

// initChatTabs sets up the chat tab state: the visible signals — a drag's
// candidate drop among them — and, per agent, the open tabs with their
// active tab. It runs once, with the chat's other state.
func (sh *Shell) initChatTabs() {
	sh.chatTabs = ui.NewSignalFunc[[]chatTab](nil, nil)
	sh.chatTabActive = ui.NewSignal("")
	sh.chatTabOverflowOpen = ui.NewSignal(false)
	sh.chatTabDrop = ui.NewSignal(chatTabDrop{})
	sh.chatTabsByAgent = map[string]*agentTabState{}
}

// tabState returns the open agent's tab state, making it when the agent
// has none yet.
func (sh *Shell) tabState(agentId string) *agentTabState {
	if sh.chatTabsByAgent == nil {
		sh.chatTabsByAgent = map[string]*agentTabState{}
	}
	st, ok := sh.chatTabsByAgent[agentId]
	if !ok {
		st = &agentTabState{}
		sh.chatTabsByAgent[agentId] = st
	}
	return st
}

// tabIndex returns the place of id in st's tabs, -1 when no tab has it.
func tabIndex(st *agentTabState, id string) int {
	for i := range st.tabs {
		if st.tabs[i].id == id {
			return i
		}
	}
	return -1
}

// findChatTab returns the tab with id and whether the agent has one.
func findChatTab(st *agentTabState, id string) (chatTab, bool) {
	if at := tabIndex(st, id); at >= 0 {
		return st.tabs[at], true
	}
	return chatTab{}, false
}

// publishTabs mirrors the open agent's tab state into the visible signals:
// the tabs in order and the active tab's id.
func (sh *Shell) publishTabs(agentId string) {
	if sh.chatTabs == nil {
		return
	}
	st := sh.tabState(agentId)
	sh.chatTabs.Set(append([]chatTab(nil), st.tabs...))
	sh.chatTabActive.Set(st.active)
}

// chatTabLayout is the strip's allocation for the open agent's tabs at the
// width the strip measured: read in the bindings of the strip, it follows
// the tabs, the active tab, the strip's width and a drag's candidate drop.
func (sh *Shell) chatTabLayout() chatTabStrip {
	if sh.chatTabs == nil || sh.chatTabActive == nil {
		return chatTabStrip{}
	}
	tabs := sh.chatTabStripOrder()
	if len(tabs) == 0 {
		return chatTabStrip{}
	}
	width := float32(0)
	if sh.chatTabsSize != nil {
		width = sh.chatTabsSize.Get().Width
	}
	return layoutChatTabs(tabs, sh.chatTabActive.Get(), width)
}

// chatTabStripOrder is the tabs the strip lays out: the open agent's tabs
// in strip order, with a drag's candidate drop placed over them while a
// drag previews one — LobeHub's stripOrder, where the dragged tab leaves
// the order and goes back at the candidate's slot, in the run the
// candidate puts it, the others closing up around it.
func (sh *Shell) chatTabStripOrder() []chatTab {
	tabs := sh.chatTabs.Get()
	if sh.chatTabDrop == nil {
		return tabs
	}
	drop := sh.chatTabDrop.Get()
	if drop.id == "" {
		return tabs
	}
	rest := make([]chatTab, 0, len(tabs))
	moved, found := chatTab{}, false
	for _, t := range tabs {
		if t.id == drop.id {
			moved, found = t, true
			continue
		}
		rest = append(rest, t)
	}
	if !found {
		return tabs
	}
	moved.pinned = drop.pinned
	at := min(max(drop.toIndex, 0), len(rest))
	next := make([]chatTab, 0, len(tabs))
	next = append(next, rest[:at]...)
	next = append(next, moved)
	next = append(next, rest[at:]...)
	return next
}

// chatTabStripRow is one row of the strip's list: a tab with the width
// the layout gives it, or the divider that marks the end of the pinned
// run while any tab is pinned.
type chatTabStripRow struct {
	key     chatTabRowKey
	tab     chatTab
	width   float32
	divider bool
}

// chatTabRowKey keys one row of the strip's list: a tab's id, or the
// pinned divider.
type chatTabRowKey struct {
	id      string
	divider bool
}

// chatTabStripRows is the strip's list in strip order: the pinned run,
// the divider while any tab is pinned, then the flow tabs the strip
// shows. LobeHub's strip is one keyed list for pinned and flowing tabs
// alike, so a tab crossing between the runs keeps its row.
func (sh *Shell) chatTabStripRows() []chatTabStripRow {
	strip := sh.chatTabLayout()
	rows := make([]chatTabStripRow, 0, len(strip.pinned)+len(strip.visible)+1)
	for _, p := range strip.pinned {
		rows = append(rows, chatTabStripRow{key: chatTabRowKey{id: p.tab.id}, tab: p.tab, width: p.width})
	}
	if strip.showDivider {
		rows = append(rows, chatTabStripRow{key: chatTabRowKey{divider: true}, divider: true})
	}
	for _, p := range strip.visible {
		rows = append(rows, chatTabStripRow{key: chatTabRowKey{id: p.tab.id}, tab: p.tab, width: p.width})
	}
	return rows
}

// chatTabsShown reports, for a binding, whether the tab strip shows in the
// window's title bar: the Agents section with an open chat, whose tabs the
// strip holds. The strip is hidden on the other sections and with no chat
// open, as it was while it was drawn inside the chat view.
func (sh *Shell) chatTabsShown() bool {
	if sh.chatOpen == nil || sh.selected == nil {
		return false
	}
	return sh.current().ID == "agents" && sh.chatOpen.Get()
}

// chatTabsView is the browser-style tab strip in the window's title bar: one
// tab per open conversation of the open agent — the agent's avatar leading
// its title while the tab is wide enough — the pinned run of 32 DIP pills at
// the head of the strip with the separator after it while any tab is
// pinned, then the flow tabs each with a close button while the agent has
// more than one tab and the tab is wide enough to show it (LobeHub's
// isTabClosable and resolveTabTier), the active tab shown as selected, then
// the + button (New tab) that opens a new chat in a new tab and, when the
// flow tabs cannot all fit at LobeHub's 40 DIP minimum, the overflow
// control that reaches the flow tabs behind it. Pinned tabs never shrink
// and never hide behind the overflow control.
//
// The strip fills the title bar's room between the brand and the controls,
// as LobeHub's TabBar fills its TitleBar, and sits above the conversation
// header the content column draws.
//
// The strip is one keyed list of its rows — the tabs of both runs and the
// divider between them — so a drag previewing another order moves and
// reshapes the rows it reorders without taking away the tab the pointer
// holds.
//
// The strip measures its own width (Element.Size) and lays its tabs out
// across it; the width is known after the first frame, so the first frame
// shows the strip without tabs.
func (sh *Shell) chatTabsView() {
	strip := ui.Row().Style(chatTabsRow).Key("chat-tabs").Role(ui.RoleTabList).Label("Chat tabs")
	sh.chatTabsStrip = strip
	sh.chatTabsSize = strip.Size()
	strip.Children(func() {
		ui.ForStore(func() []chatTabStripRow { return sh.chatTabStripRows() },
			func(r chatTabStripRow) chatTabRowKey { return r.key },
			func(r *ui.Store[chatTabStripRow]) { sh.chatTabRow(r) })
		sh.newTabButton()
		sh.chatTabOverflowControl()
	})
	// The overflow menu belongs to the hidden tabs: when the strip hides
	// none any more (the window widened, a tab went) it closes.
	ui.Watch(func() bool { return len(sh.chatTabLayout().hidden) > 0 }, func(has, _ bool) {
		if !has {
			sh.closeChatTabOverflow()
		}
	})
	sh.registerChatTabShortcuts()
}

// chatTabRow is one row of the strip's list: the pinned divider, or a tab
// of the strip. The divider row is the 1 DIP wide 18 DIP high separator
// between the pinned run and the flow tabs.
//
// A tab row is the strip's RoleTab named by the conversation's title, the
// agent's avatar leading the title while the tab is wider than LobeHub's
// icon tier — the avatar alone, centred, below 58 DIP — with its close
// button at its end from the compact tier (96 DIP) while the agent has
// more than one tab (LobeHub's isTabClosable). A pinned tab is the 32 DIP
// pill: icon tier, so only the avatar. Clicking the tab switches the chat
// view to its conversation and makes it the active tab; dragging it moves
// it to another place in the strip, the strip previewing the slot it
// would take; clicking the close button closes it, a middle-click on the
// tab does the same, and a right-click opens the tab context menu.
//
// The row is kept while its tab stays in the strip: the width the layout
// gives it, its pinned state and its title are read through its store, so
// a drag's preview reorders and reshapes the strip without taking the
// pointer's tab away.
func (sh *Shell) chatTabRow(row *ui.Store[chatTabStripRow]) {
	if row.Peek().divider {
		ui.Box().Key("chat-tab-pinned-divider").Role(ui.RoleSeparator).Style(chatTabPinnedDivider)
		return
	}
	id := row.Peek().key.id
	width := row.Select(func(r *chatTabStripRow) float32 { return r.width })
	pinned := row.Select(func(r *chatTabStripRow) bool { return r.tab.pinned })
	title := row.Select(func(r *chatTabStripRow) string { return r.tab.title })

	slot := ui.ZStack().Style(chatTabSlot, s.Width(width)).Key("chat-tab-" + id)
	slot.ContextMenu(func(m *ui.Menu) { sh.chatTabContextMenu(m, id) })
	// A tab that leaves the strip while the pointer holds it takes the drag
	// with it: there is nothing left to drop.
	ui.OnCleanup(func() {
		if d := sh.chatTabDrag; d != nil && d.id == id {
			sh.finishChatTabDrag(false)
		}
	})
	slot.Children(func() {
		tab := ui.Row().
			Role(ui.RoleTab).
			Label(title).
			Focusable().
			Style(
				s.Dynamic(func() s.Attr { return chatTabItemStyle(pinned.Get(), width.Get()) }),
				s.JustifySelf(s.Stretch),
				s.AlignSelf(s.Stretch),
			).
			Selected(func() bool { return sh.chatTabActive.Get() == id })
		tab.OnPointer(func(ev ui.PointerEvent) { sh.chatTabPointer(id, tab, ev) })
		tab.OnKey(func(k ui.KeyEvent) bool { return sh.chatTabKey(id, k) })
		tab.Children(func() {
			sh.chatTabAvatar()
			ui.Show(func() bool { return resolveChatTabTier(width.Get()) != chatTabTierIcon }, func() {
				ui.Text(title).Style(chatTabTitle)
			})
		})
		ui.Show(func() bool { return resolveChatTabTier(width.Get()) >= chatTabTierCompact }, func() {
			closeBtn := ui.ButtonBase().
				Key("chat-tab-close-"+id).
				Label(func() string { return "Close " + title.Get() }).
				Style(chatTabClose, s.JustifySelf(s.End), s.AlignSelf(s.Center)).
				Hidden(func() bool { return !sh.chatTabClosable(id) })
			closeBtn.OnClick(func() { sh.closeTab(id) })
			closeBtn.OnPointer(func(ev ui.PointerEvent) { sh.middleClickTab(id, ev) })
			closeBtn.Children(func() {
				ui.Icon(xIcon).Style(s.Width(12), s.Height(12))
			})
		})
	})
}

// chatTabItemStyle is the tab's look: the pinned pill on its tabPinned
// surface, else its tier — LobeHub's icon tier is the avatar alone
// centred; the narrow tier gives the title the room the close control
// would take; the compact and full tiers show the close control's room too.
func chatTabItemStyle(pinned bool, width float32) s.Attr {
	if pinned {
		return chatTabPinnedItem
	}
	switch resolveChatTabTier(width) {
	case chatTabTierIcon:
		return chatTabIconItem
	case chatTabTierNarrow:
		return chatTabNarrowItem
	default:
		return chatTabItem
	}
}

// chatTabAvatar is a tab's leading avatar: the open agent's circular
// 16 DIP avatar, the first letter on the colour its chat header and Agents
// card avatar wear. Assistive technology skips it: the tab is named by its
// title.
func (sh *Shell) chatTabAvatar() {
	title := sh.chatAgentTitle
	fill := agentAvatarFill(sh.chatAgentInfo, agentCardTitle(sh.chatAgentInfo))
	box := ui.Box().Style(s.Of(chatTabAvatar, s.Background(fill)))
	box.AccessHidden(true)
	box.Children(func() {
		ui.Text(avatarInitial(title)).Style(chatTabAvatarInitial)
	})
}

// chatTabClosable reports whether the tab with id is closable now: like
// LobeHub's isTabClosable a lone tab is not — the agent's one tab offers no
// close control and a middle-click does nothing — while with two or more
// tabs every one closes.
func (sh *Shell) chatTabClosable(id string) bool {
	if sh.chatTabs == nil {
		return false
	}
	tabs := sh.chatTabs.Get()
	if len(tabs) <= 1 {
		return false
	}
	for i := range tabs {
		if tabs[i].id == id {
			return true
		}
	}
	return false
}

// middleClickTab closes the tab a middle-button press lands on, as
// LobeHub's TabItem handleAuxClick does: the middle button's press on the
// tab, its title or its close button, and the lone-tab rule holds as for
// the close control.
func (sh *Shell) middleClickTab(id string, ev ui.PointerEvent) {
	if ev.Button != 2 || ev.Kind != ui.PointerPress {
		return
	}
	sh.closeTab(id)
}

// newTabButton is the tab strip's + button: the New tab control that opens
// a new chat in a new tab and activates it.
func (sh *Shell) newTabButton() {
	btn := ui.ButtonBase().Key("chat-tab-new").Label("New tab").Style(chatTabAdd)
	btn.OnClick(sh.openNewChatTab)
	btn.Children(func() {
		ui.Icon(plusIcon).Style(s.Width(14), s.Height(14))
	})
}

// chatTabOverflowControl is the strip's overflow control: shown while the
// strip hides tabs, it shows a chevron and how many tabs are hidden
// (LobeHub's 34 DIP overflow button, named "N more tabs" as LobeHub's
// tab.overflow title reads), and its click opens the list of the hidden
// tabs. Each hidden tab's row activates its conversation, which brings that
// tab into the strip and closes the menu.
func (sh *Shell) chatTabOverflowControl() {
	if sh.chatTabOverflowOpen == nil {
		return
	}
	ui.Show(func() bool { return len(sh.chatTabLayout().hidden) > 0 }, func() {
		btn := ui.ButtonBase().
			Key("chat-tab-overflow").
			Label(func() string { return sh.chatTabOverflowLabel() }).
			Tooltip(func() string { return sh.chatTabOverflowLabel() }).
			HasPopup(ui.PopupMenu).
			Style(chatTabOverflow).
			OnClick(sh.toggleChatTabOverflow)
		btn.Children(func() {
			ui.Icon(chevronDownIcon).Style(s.Width(12), s.Height(12))
			ui.Text(func() string { return strconv.Itoa(len(sh.chatTabLayout().hidden)) }).Style(chatTabOverflowCount)
		})
		ui.Popover(btn, sh.chatTabOverflowOpen, func(panel ui.Element) {
			panel.Key("chat-tab-overflow-menu")
			panel.Style(chatTabOverflowMenu)
			sh.chatTabOverflowItems()
		}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 4})
	})
}

// chatTabOverflowLabel is the overflow control's name and tooltip: LobeHub's
// tab.overflow, "N more tabs" for the tabs the strip hides.
func (sh *Shell) chatTabOverflowLabel() string {
	return fmt.Sprintf("%d more tabs", len(sh.chatTabLayout().hidden))
}

// toggleChatTabOverflow opens or closes the overflow control's menu: the
// control's click.
func (sh *Shell) toggleChatTabOverflow() {
	if sh.chatTabOverflowOpen == nil {
		return
	}
	sh.chatTabOverflowOpen.Set(!sh.chatTabOverflowOpen.Peek())
}

// closeChatTabOverflow closes the overflow control's menu if it shows.
func (sh *Shell) closeChatTabOverflow() {
	if sh.chatTabOverflowOpen != nil {
		sh.chatTabOverflowOpen.Set(false)
	}
}

// chatTabOverflowItems fills the overflow control's menu: one row per tab
// the strip hides, in strip order, named by the tab's title; picking a row
// closes the menu and activates that tab.
func (sh *Shell) chatTabOverflowItems() {
	ui.For(func() []chatTab { return sh.chatTabLayout().hidden },
		func(t chatTab) string { return t.id },
		func(t chatTab) {
			row := ui.ButtonBase().
				Key("chat-tab-overflow-" + t.id).
				Label(t.title).
				Role(ui.RoleMenuItem).
				Style(chatTabOverflowItem).
				OnClick(func() {
					sh.closeChatTabOverflow()
					sh.activateTab(t.id)
				})
			row.Children(func() {
				ui.Text(t.title).Style(chatTabOverflowItemText)
			})
		})
}

// registerChatTabShortcuts binds the tab strip's keyboard shortcuts, as
// LobeHub's desktopTabScope does: Cmd/Ctrl+1–8 jump to that tab of the open
// agent's, Cmd/Ctrl+9 to its last tab as browsers do, Ctrl+Tab cycles to the
// next tab and Ctrl+Shift+Tab to the previous, both wrapping around at the
// ends, and Ctrl+Shift+T (Cmd+Shift+T on macOS — LobeHub's File > Reopen
// Closed Tab accelerator) reopens the newest closed group. They last as
// long as the chat view that makes the strip.
func (sh *Shell) registerChatTabShortcuts() {
	for digit, key := range []ui.Key{
		ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9,
	} {
		digit, key := digit+1, key
		ui.Shortcut(ui.Cmd, key, func() { sh.selectChatTabDigit(digit) })
	}
	ui.Shortcut(ui.Ctrl, ui.KeyTab, func() { sh.cycleChatTab(1) })
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab, func() { sh.cycleChatTab(-1) })
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyT, sh.reopenClosedTab)
}

// selectChatTabDigit switches to the tab LobeHub's desktopTabScope selects
// for a number key: digits 1–8 the nth tab of the open agent when it has
// that many, digit 9 the last tab as in browsers.
func (sh *Shell) selectChatTabDigit(digit int) {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatTabs == nil {
		return
	}
	tabs := sh.chatTabs.Peek()
	if len(tabs) == 0 {
		return
	}
	n := digit
	if digit == 9 {
		n = len(tabs)
	}
	if n < 1 || n > len(tabs) {
		return
	}
	sh.activateTab(tabs[n-1].id)
}

// cycleChatTab activates the open agent's tab delta places from the active
// one, wrapping around at the ends: Ctrl+Tab is +1, Ctrl+Shift+Tab is -1.
// With no tab active it starts at the first (or, cycled back, as
// desktopTabScope's arithmetic lands).
func (sh *Shell) cycleChatTab(delta int) {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatTabs == nil {
		return
	}
	tabs := sh.chatTabs.Peek()
	if len(tabs) == 0 {
		return
	}
	current := -1
	if sh.chatTabActive != nil {
		active := sh.chatTabActive.Peek()
		for i := range tabs {
			if tabs[i].id == active {
				current = i
				break
			}
		}
	}
	next := ((current+delta)%len(tabs) + len(tabs)) % len(tabs)
	sh.activateTab(tabs[next].id)
}

// restoreAgentTabs shows the tabs openChat just opened for agentId: the
// agent's tabs in the strip with its active tab, and the active tab's
// conversation in the chat view — a saved conversation loads its messages
// as selecting it does, the unsaved new chat keeps the view openChat set
// up and restores the messages it held, and an agent with no active tab
// stays on its new-chat view.
func (sh *Shell) restoreAgentTabs(agentId string) {
	if sh.chatTabs == nil {
		return
	}
	st := sh.tabState(agentId)
	sh.publishTabs(agentId)
	if st.active == "" {
		return
	}
	if st.active == chatTabNewID {
		sh.restoreNewChatSnapshot(agentId)
		return
	}
	tab, ok := findChatTab(st, st.active)
	if !ok {
		st.active = ""
		sh.chatTabActive.Set("")
		return
	}
	sh.selectTopic(history.Topic{Id: tab.id, Title: tab.title})
}

// openTopicTab opens the conversation t as a tab of the open agent — added
// at the end of the strip when it is not open yet, its title refreshed when
// it is — and makes it the active tab. selectTopic calls it for every
// conversation opened (from the agent sidebar's Topics list, a tab press, or a
// branch).
func (sh *Shell) openTopicTab(t history.Topic) {
	if sh.chatTabs == nil || sh.chatAgentId == "" {
		return
	}
	sh.saveActiveNewChatState()
	st := sh.tabState(sh.chatAgentId)
	title := history.TopicLabel(t)
	at := tabIndex(st, t.Id)
	if at < 0 {
		st.tabs = append(st.tabs, chatTab{id: t.Id, title: title})
	} else if st.tabs[at].title != title {
		st.tabs[at].title = title
	}
	st.active = t.Id
	sh.publishTabs(sh.chatAgentId)
}

// activateTab switches the chat view to the tab's conversation and makes
// it the active tab: a saved conversation loads its messages as selecting
// it does, the New chat tab returns to the agent's new chat with its draft;
// pressing the active New chat tab changes nothing.
func (sh *Shell) activateTab(id string) {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId == "" || sh.chatTabs == nil {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	tab, ok := findChatTab(st, id)
	if !ok {
		return
	}
	if id == chatTabNewID {
		sh.openNewChatTab()
		return
	}
	sh.selectTopic(history.Topic{Id: tab.id, Title: tab.title})
}

// openNewChatTab is the tab strip's + button and the chat's New chat
// control: it opens a new chat in the agent's New chat tab — added at the
// end of the strip when it is not open yet, activated when it is — and
// shows the new-chat view: the same state as the existing New chat, the
// composer holding the agent's new-chat draft and an empty message list,
// keeping the agent's loaded conversations. The tab keeps the messages an
// unsaved new chat held while another tab showed.
func (sh *Shell) openNewChatTab() {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId == "" || sh.chatTabs == nil {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	if _, ok := findChatTab(st, chatTabNewID); !ok {
		st.tabs = append(st.tabs, chatTab{id: chatTabNewID, title: chatTabNewTitle})
	}
	if st.active == chatTabNewID {
		sh.publishTabs(sh.chatAgentId)
		return
	}
	sh.showNewChatView(sh.chatAgentId)
	st.active = chatTabNewID
	sh.publishTabs(sh.chatAgentId)
}

// openChatOnNewTab opens agent a's chat on a new conversation for the Home
// prompt: it initializes the chat as openChat does, without selecting a saved
// conversation the agent's active tab had open — no conversation loads, so
// nothing a save of the new chat could take for the previous conversation's
// state comes back — then adds the New chat tab when the agent has none,
// shows the new-chat view and makes the New chat tab active, as clicking the
// tab strip's + button does. It reports whether the shell has a chat to open.
func (sh *Shell) openChatOnNewTab(a agents.Agent) bool {
	if !sh.openAgentChat(a) {
		return false
	}
	if sh.chatTabs != nil {
		st := sh.tabState(a.Id)
		if _, ok := findChatTab(st, chatTabNewID); !ok {
			st.tabs = append(st.tabs, chatTab{id: chatTabNewID, title: chatTabNewTitle})
		}
		sh.showNewChatView(a.Id)
		st.active = chatTabNewID
		sh.publishTabs(a.Id)
	}
	return true
}

// showNewChatView switches the chat view to the open agent's unsaved new
// chat: the conversation being left keeps its draft, a reply in flight
// stops, the message list clears, the composer holds the agent's new-chat
// draft and uploads, and the messages the New chat tab kept show again.
func (sh *Shell) showNewChatView(agentId string) {
	sh.storeComposerDraft()
	sh.cancelChatStream()
	if sh.hist != nil {
		sh.hist.NewChat()
	}
	sh.chatHistoryMsgs = nil
	sh.chatMessages.Set(nil)
	sh.chatError.Set("")
	sh.chatFailed = nil
	sh.chatStreaming.Set(false)
	sh.chatTopicId.Set("")
	sh.chatMessagesStatus.Set(history.Idle)
	sh.chatMessagesErr.Set("")
	sh.chatTitle.Set(sh.chatAgentTitle)
	sh.resetChatTopicHeader()
	sh.resetChatSave()
	sh.resetChatBranch()
	sh.resetChatTranslation()
	sh.resetChatClear()
	sh.resetChatTopicModel()
	sh.restoreComposerDraft(agentId, "")
	sh.restoreNewChatSnapshot(agentId)
	sh.syncChatConversation()
}

// saveActiveNewChatState keeps the unsaved new chat's in-memory view when
// the chat leaves its New chat tab — another tab is activated or the chat
// closes — so returning to the tab shows the conversation it held.
func (sh *Shell) saveActiveNewChatState() {
	if sh.chatTabsByAgent == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.chatTabsByAgent[sh.chatAgentId]
	if st == nil || st.active != chatTabNewID {
		return
	}
	st.newChat = chatNewState{
		messages: append([]*chatMessage(nil), sh.chatMessages.Peek()...),
		failed:   sh.chatFailed,
		err:      sh.chatError.Peek(),
	}
}

// restoreNewChatSnapshot puts the unsaved new chat's kept messages, failed
// send and error line back into the chat view: the New chat tab returning.
func (sh *Shell) restoreNewChatSnapshot(agentId string) {
	st := sh.chatTabsByAgent[agentId]
	if st == nil {
		return
	}
	if msgs := st.newChat.messages; len(msgs) > 0 {
		sh.chatMessages.Set(append([]*chatMessage(nil), msgs...))
	}
	sh.chatFailed = st.newChat.failed
	sh.chatError.Set(st.newChat.err)
}

// closeTab closes the tab with id: an inactive tab leaves the active tab
// and the chat view as they are; the active tab makes its neighbour active
// — the next tab to the right, else the one to the left — and shows that
// conversation. A lone tab is not closable (LobeHub's isTabClosable), so
// closing the agent's only tab does nothing; the agent's new-chat view with
// no tabs is where it started, before any tab opened. A closed New chat
// tab's kept state goes with it. The close is recorded as a closed group on
// the agent's closed stack so Reopen closed tab can bring it back.
func (sh *Shell) closeTab(id string) {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId == "" || sh.chatTabs == nil {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	at := tabIndex(st, id)
	if at < 0 || len(st.tabs) <= 1 {
		return
	}
	st.rememberClosed([]int{at})
	wasActive := st.active == id
	if id == chatTabNewID {
		st.newChat = chatNewState{}
	}
	next := ""
	if wasActive {
		if at+1 < len(st.tabs) {
			next = st.tabs[at+1].id
		} else if at > 0 {
			next = st.tabs[at-1].id
		}
	}
	st.tabs = append(st.tabs[:at], st.tabs[at+1:]...)
	sh.forgetTab(sh.chatAgentId, id)
	if !wasActive {
		sh.publishTabs(sh.chatAgentId)
		return
	}
	st.active = next
	sh.publishTabs(sh.chatAgentId)
	sh.showTabAfterClose(st, next)
}

// showTabAfterClose shows the tab that becomes active when the active tab
// closes: the neighbouring tab, or the agent's new-chat view with no tabs
// when next is "".
func (sh *Shell) showTabAfterClose(st *agentTabState, next string) {
	if next == chatTabNewID {
		sh.showNewChatView(sh.chatAgentId)
		return
	}
	if next == "" {
		sh.showNewChatView(sh.chatAgentId)
		return
	}
	tab, ok := findChatTab(st, next)
	if !ok {
		sh.showNewChatView(sh.chatAgentId)
		return
	}
	sh.selectTopic(history.Topic{Id: tab.id, Title: tab.title})
}

// leaveChatTabs ends the chat view with the open agent's tabs kept per
// agent: leaving a New chat tab keeps its conversation, and the visible
// strip clears until an agent's chat opens again.
func (sh *Shell) leaveChatTabs() {
	sh.saveActiveNewChatState()
	sh.closeChatTabOverflow()
	sh.finishChatTabDrag(false)
	if sh.chatTabs != nil {
		sh.chatTabs.Set(nil)
	}
	if sh.chatTabActive != nil {
		sh.chatTabActive.Set("")
	}
}

// clearChatTabs clears every agent's tabs, as signing out does: the chat
// views leave the app's view history with them.
func (sh *Shell) clearChatTabs() {
	sh.chatTabsByAgent = map[string]*agentTabState{}
	sh.closeChatTabOverflow()
	sh.finishChatTabDrag(false)
	if sh.chatTabs != nil {
		sh.chatTabs.Set(nil)
	}
	if sh.chatTabActive != nil {
		sh.chatTabActive.Set("")
	}
	sh.forgetChatViews()
}

// claimChatTab makes the conversation topic id — just created by the open
// new chat's first send — the open agent's active tab: the active New chat
// tab takes the conversation's id and title from the user text, or a new
// conversation without a New chat tab gets its tab at the end of the
// strip.
func (sh *Shell) claimChatTab(id, userText string) {
	if sh.chatTabs == nil || sh.chatAgentId == "" || id == "" {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	title := history.TopicTitle(history.TitleFromText(userText))
	if at := tabIndex(st, chatTabNewID); at >= 0 && st.active == chatTabNewID {
		st.tabs[at] = chatTab{id: id, title: title, pinned: st.tabs[at].pinned}
		st.newChat = chatNewState{}
		st.active = id
		// The New chat tab took the created conversation's id: the history's
		// entries for the tab follow it there.
		sh.retargetTab(sh.chatAgentId, chatTabNewID, id)
		sh.publishTabs(sh.chatAgentId)
		return
	}
	if at := tabIndex(st, id); at >= 0 {
		st.tabs[at].title = title
	} else {
		st.tabs = append(st.tabs, chatTab{id: id, title: title})
	}
	st.active = id
	sh.publishTabs(sh.chatAgentId)
}

// syncChatTabTitles follows the loaded conversations: every saved
// conversation's tab shows the conversation's current title, as a rename
// or a reload changes it.
func (sh *Shell) syncChatTabTitles(topics []history.Topic) {
	if sh.chatTabsByAgent == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.chatTabsByAgent[sh.chatAgentId]
	if st == nil || len(st.tabs) == 0 {
		return
	}
	changed := false
	for i := range st.tabs {
		if st.tabs[i].id == chatTabNewID {
			continue
		}
		for _, t := range topics {
			if t.Id != st.tabs[i].id {
				continue
			}
			if title := history.TopicTitle(t.Title); title != st.tabs[i].title {
				st.tabs[i].title = title
				changed = true
			}
			break
		}
	}
	if changed {
		sh.publishTabs(sh.chatAgentId)
	}
}

// renameChatTab changes the title the tab of the renamed conversation
// shows, when that conversation is open as a tab.
func (sh *Shell) renameChatTab(id, title string) {
	if sh.chatTabsByAgent == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.chatTabsByAgent[sh.chatAgentId]
	if st == nil {
		return
	}
	at := tabIndex(st, id)
	if at < 0 {
		return
	}
	if renamed := history.TopicTitle(title); renamed != st.tabs[at].title {
		st.tabs[at].title = renamed
		sh.publishTabs(sh.chatAgentId)
	}
}

// dropDeletedTopicTab closes the tab of a conversation deleted from the
// Topics list (or the tab strip): an inactive tab goes leaving the active tab as it
// is; the active tab falls to its neighbour, as closing it does, or to the
// agent's new-chat view with no tabs.
func (sh *Shell) dropDeletedTopicTab(id string) {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId == "" || sh.chatTabs == nil {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	at := tabIndex(st, id)
	if at < 0 {
		return
	}
	wasActive := st.active == id
	next := ""
	if wasActive {
		if at+1 < len(st.tabs) {
			next = st.tabs[at+1].id
		} else if at > 0 {
			next = st.tabs[at-1].id
		}
	}
	st.tabs = append(st.tabs[:at], st.tabs[at+1:]...)
	sh.forgetTab(sh.chatAgentId, id)
	if !wasActive {
		sh.publishTabs(sh.chatAgentId)
		return
	}
	st.active = next
	sh.publishTabs(sh.chatAgentId)
	if next == "" {
		sh.showNewChatView(sh.chatAgentId)
		return
	}
	sh.showTabAfterClose(st, next)
}

// dropClearedTopicTab closes the tab of a conversation the Clear action
// emptied and removed: the chat then shows the agent's new-chat view with
// no active tab, as Clear returns to a new chat; the other tabs stay. A
// cleared new chat (no topic id) keeps its tab without the state it kept.
func (sh *Shell) dropClearedTopicTab(id string) {
	if sh.chatTabsByAgent == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.chatTabsByAgent[sh.chatAgentId]
	if st == nil {
		return
	}
	if id == "" {
		if st.active == chatTabNewID {
			st.newChat = chatNewState{}
		}
		return
	}
	at := tabIndex(st, id)
	if at < 0 {
		return
	}
	wasActive := st.active == id
	st.tabs = append(st.tabs[:at], st.tabs[at+1:]...)
	sh.forgetTab(sh.chatAgentId, id)
	if wasActive {
		st.active = ""
	}
	sh.publishTabs(sh.chatAgentId)
}
