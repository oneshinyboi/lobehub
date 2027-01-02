package shell

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
)

var (
	// chatTabsRow is the browser-style tab strip in the window's title bar:
	// the window's route tabs in strip order, the New tab button after them
	// and, when the tabs cannot all fit, the overflow control that reaches
	// the rest. It takes the room the title bar leaves between the brand and
	// the controls — as LobeHub's TabBar fills its TitleBar — and is measured
	// to lay its tabs out.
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
	// chatTabItem is the tab itself, the strip's RoleTab: the route's
	// leading icon (the agent's avatar on an agent route, the screen's
	// Lucide icon elsewhere) leading the tab's title text, the title in the
	// room its close button leaves, as wide as the slot allots it, in the
	// muted text and MyGo's selected look (the accent) while it is the
	// active tab. The item at LobeHub's compact and full tiers shows icon,
	// title and close control together.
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
	// chatTabAvatar is an agent route's leading avatar: LobeHub's 16 DIP
	// TabMetaIcon circle, the agent's first letter on the colour its chat
	// header and Agents card avatar wear.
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
	// chatTabIconBox is the 16 DIP leading slot of a non-agent route's tab,
	// where the route's Lucide icon (chatTabIconSize) is centred.
	chatTabIconBox = s.Of(
		s.Width(chatTabAvatarSize),
		s.Height(chatTabAvatarSize),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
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

// filePenIcon is Lucide's file-pen icon, the leading icon of a document's
// tab (LobeHub's DocsItemRouteMeta icon).
var filePenIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12.659 22H18a2 2 0 0 0 2-2V8a2.4 2.4 0 0 0-.706-1.706l-3.588-3.588A2.4 2.4 0 0 0 14 2H6a2 2 0 0 0-2 2v9.34"/><path d="M14 2v5a1 1 0 0 0 1 1h5"/><path d="M10.378 12.622a1 1 0 0 1 3 3.003L8.36 20.637a2 2 0 0 1-.854.506l-2.867.837a.5.5 0 0 1-.62-.62l.836-2.869a2 2 0 0 1 .506-.853z"/></svg>`))

// chatTabsView is the window's tab strip in the title bar: one tab per open
// route — every screen the window holds a tab for, across the whole app —
// each led by the route's icon (the agent's avatar on an agent route, the
// screen's own icon elsewhere) while the tab is wide enough, the pinned run
// of 32 DIP pills at the head of the strip with the separator after it while
// any tab is pinned, then the flow tabs each with a close button while the
// window has more than one tab and the tab is wide enough to show it
// (LobeHub's isTabClosable and resolveTabTier), the active tab shown as
// selected, then the + button (New tab) that opens a fresh Home tab and,
// when the flow tabs cannot all fit at LobeHub's 40 DIP minimum, the overflow
// control that reaches the flow tabs behind it. Pinned tabs never shrink and
// never hide behind the overflow control.
//
// The strip fills the title bar's room between the brand and the controls,
// as LobeHub's TabBar fills its TitleBar, and sits above every screen.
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
// A tab row is the strip's RoleTab named by the tab's title, the route's
// leading icon — the agent's avatar on an agent route, the screen's Lucide
// icon elsewhere — leading the title while the tab is wider than LobeHub's
// icon tier (the icon alone, centred, below 58 DIP), with its close button
// at its end from the compact tier (96 DIP) while the window has more than
// one tab (LobeHub's isTabClosable). A pinned tab is the 32 DIP pill: icon
// tier, so only the icon. Clicking the tab switches to it and shows its
// route; dragging it moves it to another place in the strip, the strip
// previewing the slot it would take; clicking the close button closes it, a
// middle-click on the tab does the same, and a right-click opens the tab
// context menu.
//
// The row is kept while its tab stays in the strip: the width the layout
// gives it, its pinned state, its title and its route are read through its
// store, so a drag's preview reorders and reshapes the strip without taking
// the pointer's tab away.
func (sh *Shell) chatTabRow(row *ui.Store[chatTabStripRow]) {
	if row.Peek().divider {
		ui.Box().Key("chat-tab-pinned-divider").Role(ui.RoleSeparator).Style(chatTabPinnedDivider)
		return
	}
	id := row.Peek().key.id
	width := row.Select(func(r *chatTabStripRow) float32 { return r.width })
	pinned := row.Select(func(r *chatTabStripRow) bool { return r.tab.pinned })
	title := row.Select(func(r *chatTabStripRow) string { return r.tab.title })
	route := row.Select(func(r *chatTabStripRow) viewState { return r.tab.route })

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
			ui.Dynamic(func() { sh.chatTabLeading(route.Get()) })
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
// surface, else its tier — LobeHub's icon tier is the icon alone centred;
// the narrow tier gives the title the room the close control would take; the
// compact and full tiers show the close control's room too.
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

// chatTabLeading is a tab's leading visual, as LobeHub's TabMetaIcon picks
// it from the route meta: the agent's circular 16 DIP avatar on an agent
// route, and the screen's Lucide icon on every other route — Home's house,
// the Agents directory's bot, the Docs section's or item's icon, Settings'
// gear. Assistive technology skips it: the tab is named by its title.
func (sh *Shell) chatTabLeading(route viewState) {
	if route.section == "agents" && route.agent != "" {
		title := sh.tabAgentTitle(route.agent)
		var info agents.Agent
		if a, ok := sh.agentByID(route.agent); ok {
			info = a
		}
		sh.chatTabAvatar(title, info)
		return
	}
	icon := chatTabRouteIcon(route)
	box := ui.Box().Style(chatTabIconBox)
	box.AccessHidden(true)
	box.Children(func() {
		ui.Icon(icon).Style(s.Width(chatTabIconSize), s.Height(chatTabIconSize), s.TextColor(s.Palette.TextMuted))
	})
}

// chatTabRouteIcon returns the Lucide icon a non-agent route's tab leads
// with, as LobeHub's route meta carries it.
func chatTabRouteIcon(route viewState) *ui.SVG {
	switch route.section {
	case "agents":
		return botIcon
	case "library":
		switch route.docs {
		case docsSectionDrive:
			return hardDriveIcon
		case docsSectionSandbox:
			return serverIcon
		case docsSectionArtboards:
			return frameIcon
		case docsSectionWorks:
			return clipboardListIcon
		case docsSectionPage:
			return filePenIcon
		default:
			return libraryIcon
		}
	case "settings":
		return settingsIcon
	default:
		return homeIcon
	}
}

// chatTabAvatar is an agent tab's leading avatar: the agent's circular 16
// DIP avatar, his first letter on the colour his chat header and Agents card
// avatar wear. Assistive technology skips it: the tab is named by its title.
func (sh *Shell) chatTabAvatar(title string, info agents.Agent) {
	if title == "" {
		title = info.Id
	}
	fill := agentAvatarFill(info, agentCardTitle(info))
	if info.Id == "" {
		fill = avatarColor(title)
	}
	box := ui.Box().Style(s.Of(chatTabAvatar, s.Background(fill)))
	box.AccessHidden(true)
	box.Children(func() {
		ui.Text(avatarInitial(title)).Style(chatTabAvatarInitial)
	})
}

// chatTabClosable reports whether the tab with id is closable now: like
// LobeHub's isTabClosable a lone tab is not — the window's one tab offers no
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

// newTabButton is the tab strip's + button: LobeHub's New tab control, which
// opens a fresh Home tab and activates it.
func (sh *Shell) newTabButton() {
	btn := ui.ButtonBase().Key("chat-tab-new").Label("New tab").Style(chatTabAdd)
	btn.OnClick(sh.newTab)
	btn.Children(func() {
		ui.Icon(plusIcon).Style(s.Width(14), s.Height(14))
	})
}

// chatTabOverflowControl is the strip's overflow control: shown while the
// strip hides tabs, it shows a chevron and how many tabs are hidden
// (LobeHub's 34 DIP overflow button, named "N more tabs" as LobeHub's
// tab.overflow title reads), and its click opens the list of the hidden
// tabs. Each hidden tab's row activates it, which brings it into the strip
// and closes the menu.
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
// LobeHub's desktopTabScope does: Cmd/Ctrl+1–8 jump to the nth tab, Cmd/Ctrl+9
// to the window's last tab as browsers do, Ctrl+Tab cycles to the next tab
// and Ctrl+Shift+Tab to the previous, both wrapping around at the ends, and
// Ctrl+Shift+T (Cmd+Shift+T on macOS — LobeHub's File > Reopen Closed Tab
// accelerator) reopens the newest closed group.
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
// for a number key: digits 1–8 the nth tab of the window's tabs when it has
// that many, digit 9 the last tab as in browsers.
func (sh *Shell) selectChatTabDigit(digit int) {
	tabs := sh.winTabs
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

// cycleChatTab activates the window's tab delta places from the active one,
// wrapping around at the ends: Ctrl+Tab is +1, Ctrl+Shift+Tab is -1. With no
// tab active it starts at the first (or, cycled back, as desktopTabScope's
// arithmetic lands).
func (sh *Shell) cycleChatTab(delta int) {
	tabs := sh.winTabs
	if len(tabs) == 0 {
		return
	}
	current := -1
	for i := range tabs {
		if tabs[i].id == sh.winTabActive {
			current = i
			break
		}
	}
	next := ((current+delta)%len(tabs) + len(tabs)) % len(tabs)
	sh.activateTab(tabs[next].id)
}

// sessionAgentTitle returns the agent's display title, as session.AgentTitle
// names it: its Title, or its id when the Title is blank.
func sessionAgentTitle(a agents.Agent) string {
	return session.AgentTitle(a)
}
