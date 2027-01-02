package shell

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// TitleBarHeight is the height of the window's title bar row in DIPs, as
// LobeHub's Electron title bar (TITLE_BAR_HEIGHT = 38).
const TitleBarHeight = 38

// The title bar's geometry, as LobeHub's TitleBar and its parts size it on
// Linux: the bar has 12 DIPs of padding at its right end; NavigationBar spans
// the sidebar's width less 12 DIPs (never narrower than the 150 DIP collapsed
// width) with its controls 8 DIPs in from its end; the controls are 24 DIP
// squares with 14 DIP icons 2 DIPs apart; the status icon is another 24 DIP
// square; the divider is 1 by 14 DIPs, 8 DIPs clear either side; and
// WinControl is 112 DIPs wide, the window buttons 28 DIP squares with 14 DIP
// icons 4 DIPs apart.
const (
	titleBarPaddingRight = 12
	titleBarNavInset     = 12
	titleBarNavMinWidth  = 150
	titleBarNavWidth     = SidebarWidth - titleBarNavInset
	titleBarButtonSize   = 24
	titleBarIconSize     = 14
	titleBarNavGap       = 8
	titleBarNavIconGap   = 2
	titleBarDividerWidth = 1
	titleBarDividerHigh  = 14
	titleBarDividerSpace = 8
	titleBarRightGap     = 4
	windowControlWidth   = 112
	windowButtonSize     = 28
	windowButtonIconSize = 14
	windowButtonGap      = 4
)

// The title bar's controls' names — the tooltips and accessible names of
// LobeHub's Electron title bar, from its electron locale: the Back and
// Forward controls, the Clock button that opens the RecentlyViewed popover
// (navigation.recentView), the connection status icon's three states
// (sync.inCloud, sync.inLocalStorage, sync.isIniting) and the window buttons
// (window.minimize, window.maximize, window.restore, window.close).
const (
	titleBarBackLabel    = "Back"
	titleBarForwardLabel = "Forward"
	titleBarClockLabel   = "Recent pages"
	statusCloudLabel     = "Currently using cloud sync"
	statusLocalLabel     = "Currently using local storage"
	statusInitLabel      = "Initializing..."
	windowMinimizeLabel  = "Minimize window"
	windowMaximizeLabel  = "Maximize window"
	windowRestoreLabel   = "Restore window"
	windowCloseLabel     = "Close window"
)

// zoomDefault is the zoom percentage the zoom controls start at and the
// zoom level resets to.
const zoomDefault = 100

// zoomSteps are the zoom percentages the zoom controls step through, as
// LobeHub's nextZoom steps: 100 → 110 → 125 → 150 → 175 → 200 and
// 100 → 90 → 80 → 75 → 67 → 50.
var zoomSteps = []int{50, 67, 75, 80, 90, 100, 110, 125, 150, 175, 200}

// The title bar's icons, from Lucide as the rest of the shell's are: Back is
// ArrowLeft, Forward ArrowRight, the Clock is the recently viewed pages'
// Clock, the status icon is Wifi while signed in and WifiOff otherwise (the
// spinner's Loader while a sign-in is being checked), and the window buttons
// are Minus, Maximize2 / Minimize2 and X — the glyphs LobeHub's Electron
// NavigationBar, RemoteStatus and WinControl show.
var (
	arrowLeftIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 19-7-7 7-7"/><path d="M19 12H5"/></svg>`))
	arrowRightIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="m12 5 7 7-7 7"/></svg>`))
	clockIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/></svg>`))
	wifiIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h.01"/><path d="M2 8.82a15 15 0 0 1 20 0"/><path d="M5 12.859a10 10 0 0 1 14 0"/><path d="M8.5 16.429a5 5 0 0 1 7 0"/></svg>`))
	wifiOffIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 20h.01"/><path d="M8.5 16.429a5 5 0 0 1 7 0"/><path d="M5 12.859a10 10 0 0 1 5.17-2.69"/><path d="M19 12.859a10 10 0 0 0-2.007-1.523"/><path d="M2 8.82a15 15 0 0 1 4.177-2.643"/><path d="M22 8.82a15 15 0 0 0-11.288-3.764"/><path d="m2 2 20 20"/></svg>`))
	loaderIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2v4"/><path d="m16.2 7.8 2.9-2.9"/><path d="M18 12h4"/><path d="m16.2 16.2 2.9 2.9"/><path d="M12 18v4"/><path d="m4.9 19.1 2.9-2.9"/><path d="M2 12h4"/><path d="m4.9 4.9 2.9 2.9"/></svg>`))
	minusIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/></svg>`))
	maximize2Icon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 3h6v6"/><path d="m21 3-7 7"/><path d="m3 21 7-7"/><path d="M9 21H3v-6"/></svg>`))
	minimize2Icon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m14 10 7-7"/><path d="M20 10h-6V4"/><path d="m3 21 7-7"/><path d="M4 14h6v6"/></svg>`))
)

var (
	// windowLayout is the window's root: the title bar row above the body.
	windowLayout = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Stretch),
		s.Background(s.Palette.Background),
	)
	// titleBarStyle is the window's title bar: LobeHub's TitleBar — 38 DIPs
	// high across the window with 12 DIPs of padding at its right end (Linux)
	// and no border under it — holding NavigationBar, the tab strip and the
	// right cluster. The row moves the window: a press on it, or on what it
	// holds that takes no press of its own, drags the window round, and a
	// double click maximises it, as on the system's title bar.
	titleBarStyle = s.Of(
		s.Height(TitleBarHeight),
		s.Width(s.Fill),
		s.NoShrink(true),
		s.Padding(0, titleBarPaddingRight, 0, 0),
		s.Gap(0),
		s.Align(s.Center),
		s.Background(s.Palette.Background),
	)
	// titleBarNav is NavigationBar: the room above the sidebar's right edge,
	// with Back, Forward and the RecentlyViewed Clock grouped at its end.
	titleBarNav = s.Of(
		s.Width(titleBarNavWidth),
		s.NoShrink(true),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.End),
		s.Gap(titleBarNavGap),
		s.Padding(0, titleBarNavGap, 0, 0),
	)
	// titleBarNavGroup is NavigationBar's group of controls: Back, Forward
	// and the Clock, 2 DIPs apart.
	titleBarNavGroup = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(titleBarNavIconGap),
	)
	// titleBarButton is one icon control of the title bar — Back, Forward,
	// the Clock and the connection status icon: LobeHub's ActionIcon at size
	// small, a 24 DIP square with a 14 DIP glyph, rounded 4 DIPs, in the muted
	// text colour and on the hover surface while hovered.
	titleBarButton = s.Of(
		s.Width(titleBarButtonSize),
		s.Height(titleBarButtonSize),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(4),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
	)
	// titleBarButtonOpen is the title bar button whose popover shows: the
	// Clock while its RecentlyViewed popover is open, as LobeHub's
	// data-popup-open style paints it.
	titleBarButtonOpen = s.Of(
		s.Background(s.Palette.SurfaceHover),
		s.TextColor(s.Palette.Text),
	)
	// titleBarIcon is a title bar control's glyph: 14 DIPs, in the colour of
	// the control it is in.
	titleBarIcon = s.Of(
		s.Width(titleBarIconSize),
		s.Height(titleBarIconSize),
	)
	// titleBarRight is the right-hand cluster of the title bar: the
	// connection status icon, the divider and the window controls, 4 DIPs
	// apart, as LobeHub's TitleBar's end holds them.
	titleBarRight = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(titleBarRightGap),
		s.NoShrink(true),
	)
	// titleBarDivider is the 1 by 14 DIP line between the status icon and
	// the window controls, 8 DIPs clear of either.
	titleBarDivider = s.Of(
		s.Width(titleBarDividerWidth),
		s.Height(titleBarDividerHigh),
		s.NoShrink(true),
		s.Background(s.Palette.Border),
		s.MarginLeft(titleBarDividerSpace),
		s.MarginRight(titleBarDividerSpace),
	)
	// windowControls is WinControl: the three window buttons at the title
	// bar's end, 112 DIPs wide with the buttons held to its right end, 4 DIPs
	// apart.
	windowControls = s.Of(
		s.Width(windowControlWidth),
		s.NoShrink(true),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.End),
		s.Gap(windowButtonGap),
	)
	// windowButton is one window control — minimize, maximize/restore and
	// close: LobeHub's 28 DIP square, rounded 6 DIPs, with a 14 DIP glyph in
	// the muted text colour, on the hover surface — the text colour while
	// hovered.
	windowButton = s.Of(
		s.Width(windowButtonSize),
		s.Height(windowButtonSize),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
	)
	// windowCloseButton is the close window control: on hover it takes the
	// danger fill, its glyph turning the window's background colour, as
	// LobeHub's closeButton turns colorError and colorBgBase.
	windowCloseButton = s.Of(
		windowButton,
		s.Hover(s.Background(s.Palette.Danger), s.TextColor(s.Palette.Background)),
	)
	// windowButtonIcon is a window control's glyph: 14 DIPs, in the colour
	// of the control it is in.
	windowButtonIcon = s.Of(
		s.Width(windowButtonIconSize),
		s.Height(windowButtonIconSize),
	)
)

// titleBarView is the window's title bar, as LobeHub's Electron TitleBar on
// Linux lays it out: a 38 DIP row at the top of the window holding
// NavigationBar at the left — Back, Forward and the RecentlyViewed Clock —
// then the window's tab strip filling the room between it and the right
// cluster, and at the end the connection status icon, a divider and the
// window controls (minimize, maximize or restore, close). The row moves the
// window by a drag, as the system's title bar did, and double click
// maximises it. The title bar's own actions LobeHub keeps out of the row —
// reload, zoom and the history shortcuts — are the window's keys
// (registerTitleBarShortcuts).
func (sh *Shell) titleBarView() {
	sh.registerTitleBarShortcuts()
	ui.Row().Style(titleBarStyle).Key("chrome-bar").Role(ui.RoleBanner).DragWindow().Children(func() {
		sh.titleBarNavigationView()
		sh.chatTabsView()
		sh.titleBarRightView()
	})
}

// registerTitleBarShortcuts binds the keys LobeHub's application menu gives
// the title bar's actions: zoom in (CmdOrCtrl+= and CmdOrCtrl+Plus), zoom out
// (CmdOrCtrl+-) and reset zoom (CmdOrCtrl+0) from the View menu, reload
// (CmdOrCtrl+R) and force reload (CmdOrCtrl+Shift+R) from the dev menu, Back
// and Forward (Alt+Left and Alt+Right) from the History menu, and the
// RecentlyViewed popover (Ctrl+Y) from NavigationBar's own key handler.
func (sh *Shell) registerTitleBarShortcuts() {
	ui.Shortcut(ui.Cmd, ui.KeyEqual, sh.zoomIn)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyEqual, sh.zoomIn)
	ui.Shortcut(ui.Cmd, ui.KeyMinus, sh.zoomOut)
	ui.Shortcut(ui.Cmd, ui.Key0, sh.resetZoom)
	ui.Shortcut(ui.Cmd, ui.KeyR, sh.reloadView)
	ui.Shortcut(ui.Cmd|ui.Shift, ui.KeyR, sh.reloadView)
	ui.Shortcut(ui.Alt, ui.KeyLeft, sh.goBack)
	ui.Shortcut(ui.Alt, ui.KeyRight, sh.goForward)
	ui.Shortcut(ui.Cmd, ui.KeyY, sh.toggleClock)
}

// titleBarNavigationView is NavigationBar: the room above the sidebar holds
// the group of Back, Forward and Clock at its right end, as LobeHub's
// NavigationBar groups them on Linux.
func (sh *Shell) titleBarNavigationView() {
	ui.Row().Style(titleBarNav).Key("chrome-nav").Children(func() {
		group := ui.Row().Style(titleBarNavGroup).Key("chrome-nav-group")
		group.Children(func() {
			sh.chromeIconButton("chrome-back", titleBarBackLabel, arrowLeftIcon,
				func() bool { return !sh.canGoBack() }, sh.goBack)
			sh.chromeIconButton("chrome-forward", titleBarForwardLabel, arrowRightIcon,
				func() bool { return !sh.canGoForward() }, sh.goForward)
			sh.titleBarClockButton()
		})
	})
}

// chromeIconButton is one 24 DIP icon control of the title bar: key key,
// accessible name name, the icon glyph, disabled while disabled reports true
// (nil for never), which runs click.
func (sh *Shell) chromeIconButton(key, name string, icon *ui.SVG, disabled func() bool, click func()) {
	btn := ui.ButtonBase().
		Key(key).
		Label(name).
		Style(titleBarButton).
		OnClick(click)
	if disabled != nil {
		btn.Disabled(disabled)
	}
	btn.Children(func() {
		ui.Icon(icon).Style(titleBarIcon)
	})
}

// titleBarClockButton is the title bar's Clock control: the trigger of the
// RecentlyViewed popover, named as LobeHub names it (navigation.recentView),
// on the hover surface while its popover shows.
func (sh *Shell) titleBarClockButton() {
	btn := ui.ButtonBase().
		Key("chrome-clock").
		Label(titleBarClockLabel).
		Tooltip(titleBarClockLabel).
		HasPopup(ui.PopupMenu).
		Style(titleBarButton, s.When(func() bool {
			return sh.clockOpen != nil && sh.clockOpen.Get()
		}, titleBarButtonOpen))
	btn.OnClick(sh.toggleClock)
	btn.Children(func() {
		ui.Icon(clockIcon).Style(titleBarIcon)
	})
	if sh.clockOpen != nil {
		ui.Popover(btn, sh.clockOpen, func(panel ui.Element) {
			panel.Key("chrome-clock-panel")
			panel.Style(clockPanel)
			sh.clockPanelView()
		}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 8})
	}
}

// titleBarRightView is the title bar's right-hand cluster: the connection
// status icon, a divider and the window controls.
func (sh *Shell) titleBarRightView() {
	ui.Row().Style(titleBarRight).Key("chrome-right").Children(func() {
		sh.titleBarStatusButton()
		divider := ui.Box().Style(titleBarDivider).Key("chrome-divider")
		divider.AccessHidden(true)
		sh.windowControlView()
	})
}

// authPhase returns the sign-in phase the shell shows now, SignedOut when it
// has none (a shell with no sign-in service).
func (sh *Shell) authPhase() auth.Phase {
	if sh.phase == nil {
		return auth.SignedOut
	}
	return sh.phase.Get()
}

// statusLabel is the connection status icon's name and tooltip: LobeHub's
// RemoteStatus wording — cloud sync while signed in, local storage while
// signed out, and "Initializing..." while a sign-in is being checked.
func (sh *Shell) statusLabel() string {
	switch sh.authPhase() {
	case auth.SignedIn:
		return statusCloudLabel
	case auth.Waiting, auth.Verifying:
		return statusInitLabel
	default:
		return statusLocalLabel
	}
}

// statusIcon is the connection status icon: Wifi while signed in, the
// spinner's Loader while a sign-in is checked, WifiOff otherwise.
func (sh *Shell) statusIcon() *ui.SVG {
	switch sh.authPhase() {
	case auth.SignedIn:
		return wifiIcon
	case auth.Waiting, auth.Verifying:
		return loaderIcon
	default:
		return wifiOffIcon
	}
}

// titleBarStatusButton is the title bar's connection status icon: a 24 DIP
// icon button whose glyph and tooltip follow the sign-in state. Clicking it
// opens LobeHub's Connection drawer.
func (sh *Shell) titleBarStatusButton() {
	btn := ui.ButtonBase().
		Key("chrome-status").
		Label(sh.statusLabel).
		Tooltip(sh.statusLabel).
		Style(titleBarButton)
	btn.OnClick(sh.openConnection)
	btn.Children(func() {
		ui.Icon(sh.statusIcon).Style(titleBarIcon)
	})
}

// clockKey gives a text field the Clock's Ctrl+Y: LobeHub's NavigationBar
// toggles its RecentlyViewed popover on Ctrl+Y wherever the focus is, while
// MyGo's text fields take Ctrl+Y as redo. A field's own key handler runs
// before its editing, so taking the key here keeps it from the field; the
// caller hands over the field's Element, its node.
func (sh *Shell) clockKey(field ui.Element) {
	field.OnShortcut(ui.Cmd, ui.KeyY, sh.toggleClock)
}

// windowControlView is WinControl: minimize, maximize (restore while the
// window is maximized) and close, at the title bar's end.
func (sh *Shell) windowControlView() {
	ui.Row().Style(windowControls).Key("chrome-window-controls").Children(func() {
		sh.windowControlButton("chrome-minimize", func() string { return windowMinimizeLabel },
			func() *ui.SVG { return minusIcon }, windowButton, sh.minimizeWindowAction)
		sh.windowControlButton("chrome-maximize", sh.maximizeButtonLabel, sh.maximizeButtonIcon,
			windowButton, sh.toggleMaximizeWindowAction)
		sh.windowControlButton("chrome-close", func() string { return windowCloseLabel },
			func() *ui.SVG { return xIcon }, windowCloseButton, sh.closeWindowAction)
	})
}

// windowControlButton is one window control: key key, the accessible name
// and the glyph both read (they change with the window's state), which runs
// click, and style the button's look.
func (sh *Shell) windowControlButton(key string, label func() string, icon func() *ui.SVG, style s.Attr, click func()) {
	btn := ui.ButtonBase().
		Key(key).
		Label(label).
		Tooltip(label).
		Style(style)
	btn.OnClick(click)
	btn.Children(func() {
		ui.Icon(icon).Style(windowButtonIcon)
	})
}

// windowIsMaximized reports whether the window is maximized now: the state
// the title bar's maximize button follows, to show the restore glyph and
// name.
func (sh *Shell) windowIsMaximized() bool {
	return sh.windowMaximized != nil && sh.windowMaximized.Get()
}

// maximizeButtonLabel is the maximize button's name: LobeHub's
// window.maximize while the window is not maximized, window.restore while it
// is.
func (sh *Shell) maximizeButtonLabel() string {
	if sh.windowIsMaximized() {
		return windowRestoreLabel
	}
	return windowMaximizeLabel
}

// maximizeButtonIcon is the maximize button's glyph: Maximize2 while the
// window is not maximized, Minimize2 while it is.
func (sh *Shell) maximizeButtonIcon() *ui.SVG {
	if sh.windowIsMaximized() {
		return minimize2Icon
	}
	return maximize2Icon
}

// watchWindowState follows the window's maximized state for the maximize
// button: the window's OnMaximize and OnUnmaximize events set the signal the
// button's glyph and name read. It does nothing outside a window (tests).
func (sh *Shell) watchWindowState() {
	win := mygo.CurrentWindow()
	if win == nil || sh.windowMaximized == nil {
		return
	}
	c := ui.Current()
	win.OnMaximize(func() { c.Post(func() { sh.windowMaximized.Set(true) }) })
	win.OnUnmaximize(func() { c.Post(func() { sh.windowMaximized.Set(false) }) })
}

// minimizeWindowAction minimizes the window: the WinControl's minimize
// button.
func (sh *Shell) minimizeWindowAction() {
	if sh.minimizeWindow != nil {
		sh.minimizeWindow()
		return
	}
	if win := mygo.CurrentWindow(); win != nil {
		win.Minimize()
	}
}

// toggleMaximizeWindowAction maximizes the window, or restores it while it
// is maximized: the WinControl's maximize button.
func (sh *Shell) toggleMaximizeWindowAction() {
	if sh.toggleMaximizeWindow != nil {
		sh.toggleMaximizeWindow()
		return
	}
	if win := mygo.CurrentWindow(); win != nil {
		win.ToggleMaximize()
	}
}

// closeWindowAction closes the window: the WinControl's close button.
func (sh *Shell) closeWindowAction() {
	if sh.closeWindow != nil {
		sh.closeWindow()
		return
	}
	if win := mygo.CurrentWindow(); win != nil {
		win.Close()
	}
}

// SetWindowControls replaces what the title bar's window buttons do to the
// window — minimize, toggle maximize and close — and the maximized state
// they show. Tests hand in recorders; nil restores the window itself.
func (sh *Shell) SetWindowControls(minimize, toggleMaximize, closeWindow func()) {
	sh.minimizeWindow = minimize
	sh.toggleMaximizeWindow = toggleMaximize
	sh.closeWindow = closeWindow
}

// zoomPercent returns the current zoom percentage, 100 when the shell has no
// zoom signal. LobeHub's title bar shows no zoom level: the zoom is an
// application-menu action (registerTitleBarShortcuts).
func (sh *Shell) zoomPercent() int {
	if sh.zoom == nil {
		return zoomDefault
	}
	return sh.zoom.Get()
}

// zoomIn steps the zoom up one step of LobeHub's zoom steps, e.g. 100% to
// 110% and 175% to 200%; at the top step it stays.
func (sh *Shell) zoomIn() {
	sh.setZoom(adjacentZoom(sh.zoomValue(), 1))
}

// zoomOut steps the zoom down one step of LobeHub's zoom steps, e.g. 100%
// to 90% and 67% to 50%; at the bottom step it stays.
func (sh *Shell) zoomOut() {
	sh.setZoom(adjacentZoom(sh.zoomValue(), -1))
}

// resetZoom sets the zoom back to 100%: the View menu's Reset zoom
// (CmdOrCtrl+0).
func (sh *Shell) resetZoom() {
	sh.setZoom(zoomDefault)
}

// zoomValue returns the zoom percentage now, without following the signal.
func (sh *Shell) zoomValue() int {
	if sh.zoom == nil {
		return zoomDefault
	}
	return sh.zoom.Peek()
}

// setZoom makes percent the zoom: the window's content is zoomed by it
// through the view's context, as a browser zooms a page. The zoom stays
// across view changes.
func (sh *Shell) setZoom(percent int) {
	if sh.zoom != nil {
		sh.zoom.Set(percent)
	}
	if sh.zoomCtx != nil {
		sh.zoomCtx.SetZoom(float32(percent) / 100)
	}
}

// adjacentZoom returns the zoom step after cur in direction: the next higher
// step for 1, the next lower for -1, and cur itself at the end of the steps.
func adjacentZoom(cur, direction int) int {
	if direction > 0 {
		for _, step := range zoomSteps {
			if step > cur {
				return step
			}
		}
		return cur
	}
	for i := len(zoomSteps) - 1; i >= 0; i-- {
		if zoomSteps[i] < cur {
			return zoomSteps[i]
		}
	}
	return cur
}

// reloadView reloads the current view's data as opening it does: in a chat
// conversation the agent's conversations and the selected conversation's
// messages from the server, in the Agents view the agent list, and in the
// Library view the Docs surface's knowledge bases and documents; in the
// views with no server data nothing is requested. The conversation's Browser
// tab reloads its page with its own Reload control. LobeHub offers Reload as
// the application menu's CmdOrCtrl+R (and CmdOrCtrl+Shift+R to force it).
func (sh *Shell) reloadView() {
	sh.refreshRecents()
	switch sh.selected.Peek() {
	case "agents":
		if sh.chatOpen != nil && sh.chatOpen.Peek() {
			sh.reloadChat()
			return
		}
		sh.retrySession()
	case "library":
		sh.reloadDocs()
	}
}

// reloadChat re-reads the open agent's conversations and, when a
// conversation is selected, its messages from the server.
func (sh *Shell) reloadChat() {
	if sh.hist == nil || sh.chatAgentId == "" {
		return
	}
	sh.hist.Reload(sh.chatAgentId)
}

// documentTitle returns the window title for the shell's state, as
// LobeHub's useDesktopDocumentTitle writes it: "<active tab title> · LobeHub"
// for the active tab's route, whatever screen it shows, and the bare brand
// LobeHub when the title is empty or is the brand itself. It reads the
// signals it follows, so the binding running it updates when the active tab
// or its title changes.
func (sh *Shell) documentTitle() string {
	if sh.chatTabs == nil || sh.chatTabActive == nil {
		return Brand
	}
	active := sh.chatTabActive.Get()
	if active == "" {
		return Brand
	}
	for _, tab := range sh.chatTabs.Get() {
		if tab.id != active {
			continue
		}
		// As useDesktopDocumentTitle: a tab titled as the brand itself is
		// not written out twice.
		if tab.title == "" || tab.title == Brand {
			return Brand
		}
		return tab.title + " · " + Brand
	}
	return Brand
}

// WindowTitle returns the OS window title the shell shows for its current
// state: the title the shell last set on its window. It follows the same
// rule as documentTitle and changes with the active tab, its title and the
// view shown.
func (sh *Shell) WindowTitle() string {
	if sh.windowTitle == nil {
		return Brand
	}
	return sh.windowTitle.Peek()
}

// applyWindowTitle puts title on the OS window — when the view runs in a
// window — and on the windowTitle signal. The watch around documentTitle
// calls it whenever the title changes.
func (sh *Shell) applyWindowTitle(title string) {
	if sh.windowTitle != nil {
		sh.windowTitle.Set(title)
	}
	if win := mygo.CurrentWindow(); win != nil {
		win.SetTitle(title)
	}
}
