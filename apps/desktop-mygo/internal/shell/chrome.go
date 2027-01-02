package shell

import (
	"fmt"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TitleBarHeight is the height of the window's title bar row in DIPs, as
// LobeHub's Electron title bar (TITLE_BAR_HEIGHT = 38).
const TitleBarHeight = 38

// zoomDefault is the zoom percentage the zoom controls start at and the
// zoom level resets to.
const zoomDefault = 100

// zoomSteps are the zoom percentages the zoom controls step through, as
// LobeHub's nextZoom steps: 100 → 110 → 125 → 150 → 175 → 200 and
// 100 → 90 → 80 → 75 → 67 → 50.
var zoomSteps = []int{50, 67, 75, 80, 90, 100, 110, 125, 150, 175, 200}

// The title bar's controls' icons, from Lucide as the rest of the shell's
// are: Back is ArrowLeft and Forward ArrowRight, Reload is RotateCw and
// the zoom controls are ZoomOut and ZoomIn.
var (
	arrowLeftIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m12 19-7-7 7-7"/><path d="M19 12H5"/></svg>`))
	arrowRightIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="m12 5 7 7-7 7"/></svg>`))
	reloadIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/></svg>`))
	zoomOutIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><line x1="21" x2="16.65" y1="21" y2="16.65"/><line x1="8" x2="14" y1="11" y2="11"/></svg>`))
	zoomInIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="8"/><line x1="21" x2="16.65" y1="21" y2="16.65"/><line x1="11" x2="11" y1="8" y2="14"/><line x1="8" x2="14" y1="11" y2="11"/></svg>`))
)

var (
	// windowLayout is the window's root: the title bar row above the body.
	windowLayout = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Stretch),
		s.Background(s.Palette.Background),
	)
	// titleBar is the title bar row: 38 DIPs high across the window, a
	// border under it, its children centered vertically.
	titleBarStyle = s.Of(
		s.Height(TitleBarHeight),
		s.Width(s.Fill),
		s.NoShrink(true),
		s.Padding(0, 12),
		s.Gap(4),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Background),
	)
	// titleBarBrand is the title bar's brand text.
	titleBarBrandStyle = s.Of(
		s.FontSize(13),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	// chromeButton is a title bar icon button, as the chat's icon buttons
	// are.
	chromeButtonStyle = s.Of(
		s.Padding(4),
		s.Radius(6),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// chromeZoomLevel is the title bar's zoom percentage: a button that
	// resets the zoom.
	chromeZoomLevelStyle = s.Of(
		s.Padding(4, 6),
		s.Radius(6),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.FontSize(12),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
)

// titleBarView is the window's title bar: a 38 DIP row across the top of
// the window, above the sidebar and the content, with the brand LobeHub at
// the left and the controls at the right — the app's view history's Back
// and Forward, Reload, and the zoom controls — as LobeHub's Electron title
// bar carries them. While an agent's chat is open its tab strip fills the
// room between the brand and the controls, as LobeHub's TabBar fills the
// TitleBar between its navigation controls and the window controls; the
// conversation header sits below it in the content column.
func (sh *Shell) titleBarView() {
	ui.Row().Style(titleBarStyle).Key("chrome-bar").Role(ui.RoleBanner).Children(func() {
		ui.Text(Brand).Style(titleBarBrandStyle)
		ui.Show(sh.chatTabsShown, func() {
			sh.chatTabsView()
		}, func() {
			ui.Spacer()
		})
		sh.chromeIconButton("chrome-back", "Back", arrowLeftIcon,
			func() bool { return !sh.canGoBack() }, sh.goBack)
		sh.chromeIconButton("chrome-forward", "Forward", arrowRightIcon,
			func() bool { return !sh.canGoForward() }, sh.goForward)
		sh.chromeIconButton("chrome-reload", "Reload", reloadIcon, nil, sh.reloadView)
		sh.chromeIconButton("chrome-zoom-out", "Zoom out", zoomOutIcon, nil, sh.zoomOut)
		sh.chromeZoomLevelView()
		sh.chromeIconButton("chrome-zoom-in", "Zoom in", zoomInIcon, nil, sh.zoomIn)
	})
}

// chromeIconButton is one icon button of the title bar: key key, accessible
// name name, the icon glyph, disabled while disabled reports true (nil for
// never), which runs click.
func (sh *Shell) chromeIconButton(key, name string, icon *ui.SVG, disabled func() bool, click func()) {
	btn := ui.ButtonBase().
		Key(key).
		Label(name).
		Style(chromeButtonStyle).
		OnClick(click)
	if disabled != nil {
		btn.Disabled(disabled)
	}
	btn.Children(func() {
		ui.Icon(icon).Style(s.Width(14), s.Height(14))
	})
}

// chromeZoomLevelView is the title bar's zoom level: the current percentage
// as text (e.g. "100%") in a button that resets the zoom to 100% when
// clicked.
func (sh *Shell) chromeZoomLevelView() {
	btn := ui.ButtonBase().
		Key("chrome-zoom-level").
		Label(sh.zoomText).
		Style(chromeZoomLevelStyle).
		OnClick(sh.resetZoom)
	btn.Children(func() {
		ui.Text(sh.zoomText).Style(s.FontSize(12), s.TextColor(s.Palette.Text))
	})
}

// zoomText returns the current zoom percentage as the title bar shows it,
// e.g. "100%", reading the zoom signal (use in a binding).
func (sh *Shell) zoomText() string {
	return fmt.Sprintf("%d%%", sh.zoomPercent())
}

// zoomPercent returns the current zoom percentage, 100 when the shell has
// no zoom signal.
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

// resetZoom sets the zoom back to 100%: clicking the zoom level.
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

// setZoom makes percent the zoom: the title bar shows it, and the window's
// content is zoomed by it through the view's context, as a browser zooms a
// page. The zoom stays across view changes.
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
// tab reloads its page with its own Reload control.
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
// LobeHub's useDesktopDocumentTitle writes it: "<tab title> · LobeHub" when
// the chat view has an active conversation tab with a title (a
// conversation's title or "New chat"), and the bare brand LobeHub otherwise.
// It reads the signals it follows, so the binding running it updates when
// the active tab or its title changes.
func (sh *Shell) documentTitle() string {
	if sh.selected == nil || sh.selected.Get() != "agents" {
		return Brand
	}
	if sh.chatOpen == nil || !sh.chatOpen.Get() || sh.chatTabs == nil || sh.chatTabActive == nil {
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
