package shell

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Browser tab's wording, as LobeHub's chat locale writes it:
// workingPanel.browser.title, the toolbar actions (workingPanel.browser.
// actions.back/forward/reload/stop/openExternal), addressPlaceholder,
// empty.title and empty.desc.
const (
	browserTabTitle           = "Browser"
	browserBackLabel          = "Back"
	browserForwardLabel       = "Forward"
	browserReloadLabel        = "Reload"
	browserStopLabel          = "Stop loading"
	browserOpenExternalLabel  = "Open in system browser"
	browserAddressPlaceholder = "Search or enter address"
	browserEmptyTitle         = "Start browsing"
	browserEmptyDesc          = "Enter an address or search above to open a page"
	browserUnavailable        = "The in-app browser is not available."
)

// The Browser tab's icons the shell does not already carry, from Lucide as
// the rest of the shell's are: Globe2 for the tab, ChevronLeft for Back (the
// chat's ChevronRight is Forward), RefreshCw for Reload, XCircle for Stop
// loading and the settings' ExternalLink for Open in system browser.
var (
	globe2Icon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21.54 15H17a2 2 0 0 0-2 2v4.54"/><path d="M7 3.34V5a3 3 0 0 0 3 3a2 2 0 0 1 2 2c0 1.1.9 2 2 2a2 2 0 0 0 2-2c0-1.1.9-2 2-2h3.17"/><path d="M11 21.95V18a2 2 0 0 0-2-2a2 2 0 0 1-2-2v-1a2 2 0 0 0-2-2H2.05"/><circle cx="12" cy="12" r="10"/></svg>`))
	chevronLeftIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m15 18-6-6 6-6"/></svg>`))
	refreshCwIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/></svg>`))
	circleXIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="m15 9-6 6"/><path d="m9 9 6 6"/></svg>`))
)

var (
	// browserColumn is the Browser tab's layout under the working panel's
	// tab strip: the toolbar, the error line and the page filling the rest.
	browserColumn = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Gap(8),
		s.Align(s.Stretch),
	)
	// browserToolbar is the toolbar row above the page: Back, Forward,
	// Reload/Stop, the address field and Open in system browser.
	browserToolbar = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(4),
		s.Align(s.Center),
	)
	// browserAddress is the address field: it takes the room the buttons
	// leave.
	browserAddress = s.Of(
		s.Grow(1),
		s.MinWidth(0),
	)
	// browserIconButton is a toolbar icon button, as the chat header's icon
	// buttons are.
	browserIconButton = s.Of(
		s.Padding(4),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// browserBody holds the page or the empty state under the toolbar and
	// takes the rest of the panel's height.
	browserBody = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Align(s.Stretch),
	)
	// browserView is the web view showing the page.
	browserView = s.Of(
		s.Grow(1),
		s.MinHeight(0),
	)
)

// page is the window's browser page: the navigation and state of a MyGo
// page (Page.LoadURL, Reload, Stop, URL and IsLoading). A *mygo.Page is
// driven through mygoPage; a fake implements it in a test without a window.
type page interface {
	LoadURL(url string) error
	Reload()
	Stop()
	URL() string
	IsLoading() bool
}

// pageEvents is a page that announces when its URL, loading state or the
// navigation changed, as a MyGo page does through OnDidNavigate,
// OnDidFinishLoad and OnDidFailLoad. The chrome follows it so the address
// field, the Reload/Stop control and Back/Forward update when the page
// navigates on its own (a link click, a redirect) and when a navigation
// commits or ends after LoadURL returned. A fake page may implement it.
type pageEvents interface {
	OnChange(fn func()) (off func())
}

// browserPage is the window's one browser page and web view. MyGo
// 1.0.0-beta.19 on Linux paints only the first live web view of a window —
// a second one shows its page's background but none of its content — so
// every conversation's Browser tab drives this one page, and the chrome
// keeps each conversation's own address and history. owner is the
// conversation whose state the page's events sync into.
type browserPage struct {
	page  page
	view  ui.NativeWebView
	off   func()
	owner string
}

// browserTab is one conversation's browser state: the address field's text,
// the opened URL, whether the conversation's page loads and can go back or
// forward, its visited URLs (history[0..at], history[at] being the URL
// shown), its load error and the URL a load in flight is expected to land
// on. Every conversation shares the window's one browser page.
type browserTab struct {
	key     string
	history []string
	at      int
	pending string

	input      *ui.Signal[string]
	url        *ui.Signal[string]
	err        *ui.Signal[string]
	loading    *ui.Signal[bool]
	attached   *ui.Signal[bool]
	canBack    *ui.Signal[bool]
	canForward *ui.Signal[bool]
}

// newBrowserTab returns the empty browser state of conversation key: no
// page opened yet, no history, and Back and Forward with nowhere to go.
func newBrowserTab(key string) *browserTab {
	return &browserTab{
		key:        key,
		at:         -1,
		input:      ui.NewSignal(""),
		url:        ui.NewSignal(""),
		err:        ui.NewSignal(""),
		loading:    ui.NewSignal(false),
		attached:   ui.NewSignal(false),
		canBack:    ui.NewSignal(false),
		canForward: ui.NewSignal(false),
	}
}

// atHistory moves the conversation's place in its history to i: what Back
// and Forward can reach.
func (b *browserTab) atHistory(i int) {
	b.at = i
	b.canBack.Set(i > 0)
	b.canForward.Set(i >= 0 && i < len(b.history)-1)
}

// pushHistory appends url as the newest history entry after the current
// one, dropping what was ahead, and makes it the current entry.
func (b *browserTab) pushHistory(url string) {
	if b.at >= 0 && b.at < len(b.history) && b.history[b.at] == url {
		return
	}
	b.history = append(b.history[:b.at+1], url)
	b.atHistory(len(b.history) - 1)
}

// replaceCurrent makes url the current history entry, as a redirect
// replaces the URL that was asked for.
func (b *browserTab) replaceCurrent(url string) {
	if b.at >= 0 && b.at < len(b.history) {
		b.history[b.at] = url
		return
	}
	b.pushHistory(url)
}

// pageURL returns u with the blank page read as no page ("").
func pageURL(u string) string {
	if u == "about:blank" {
		return ""
	}
	return u
}

// localURLPattern matches a local address as LobeHub's normalizeBrowserUrl
// recognizes one: localhost, a 127.x address or [::1], with an optional
// port and path.
var localURLPattern = regexp.MustCompile(`(?i)^(?:localhost|127(?:\.\d{1,3}){3}|\[?::1\]?)(?::\d+)?(?:[/?#].*)?$`)

// normalizeAddress is the URL loaded for what the user typed, as LobeHub's
// normalizeBrowserUrl: an http:// or https:// URL or about:blank is used as
// given, a local address gets http:// in front, text with spaces or no dot
// is a Bing search, anything else gets https:// in front, and the empty
// address returns "" (nothing to load).
func normalizeAddress(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ""
	}
	if addr == "about:blank" {
		return addr
	}
	l := strings.ToLower(addr)
	if strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
		return addr
	}
	if localURLPattern.MatchString(addr) {
		return "http://" + addr
	}
	if strings.ContainsAny(addr, " \t\n") || !strings.Contains(addr, ".") {
		q := url.Values{}
		q.Set("q", addr)
		return "https://www.bing.com/search?" + q.Encode()
	}
	return "https://" + addr
}

// SetBrowserFactory replaces how the window's one browser page and web view
// are made: nil — the default — makes a web view of the shell's window
// (windowBrowserPage) when a conversation first shows its Browser tab. A
// test hands in a fake page and a *ui.TestWebView.
func (sh *Shell) SetBrowserFactory(fn func() (page, ui.NativeWebView)) {
	sh.browserSource = fn
}

// windowBrowserPage makes the window's browser page and web view: a web
// view of the shell's window and the page its chrome drives. A Tester has
// no window, so it returns nothing there unless SetBrowserFactory gives a
// page.
func windowBrowserPage() (page, ui.NativeWebView) {
	win := mygo.CurrentWindow()
	if win == nil {
		return nil, nil
	}
	v, err := win.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		return nil, nil
	}
	return newMygoPage(v.Page()), v
}

// chatConversationKey returns the open conversation's key: "topic:<id>" for
// a conversation saved on the server (a selected conversation, or the topic
// a new chat's first send created) and "draft:<agentId>" for a new chat
// before it is saved, "" with no chat open.
func (sh *Shell) chatConversationKey() string {
	id := ""
	if sh.chatTopicId != nil {
		id = sh.chatTopicId.Peek()
	}
	if id == "" {
		id = sh.chatSaveTopicId
	}
	if id != "" {
		return "topic:" + id
	}
	if sh.chatAgentId != "" {
		return "draft:" + sh.chatAgentId
	}
	return ""
}

// syncChatConversation follows the open conversation: it updates the
// conversation key signal when the chat shows another conversation and makes
// the new conversation's browser tab when the working panel shows the
// Browser tab. A draft that gained its topic on the first send leaves its
// browser state behind with the draft, so the next new chat starts empty.
func (sh *Shell) syncChatConversation() {
	sh.syncChatRouteTopic()
	if sh.chatConversation == nil {
		return
	}
	next := sh.chatConversationKey()
	prev := sh.chatConversation.Peek()
	if prev == next {
		return
	}
	topic := ""
	if sh.chatTopicId != nil {
		topic = sh.chatTopicId.Peek()
	}
	if strings.HasPrefix(prev, "draft:") && strings.HasPrefix(next, "topic:") &&
		topic == "" && sh.chatSaveTopicId != "" {
		sh.forgetBrowser(prev)
	}
	sh.chatConversation.Set(next)
	sh.ensureWorkingBrowser()
}

// syncChatRouteTopic follows the open conversation into the route signal:
// chatRouteTopic is the conversation the open chat shows — the selected
// topic, or the topic a new chat's first send created — and "" for a new
// chat, so the view watch keeps an agent tab's route on that conversation.
func (sh *Shell) syncChatRouteTopic() {
	if sh.chatRouteTopic == nil {
		return
	}
	topic := ""
	if sh.chatOpen != nil && sh.chatOpen.Peek() {
		topic = sh.chatOpenTopicIdPeek()
	}
	if sh.chatRouteTopic.Peek() != topic {
		sh.chatRouteTopic.Set(topic)
	}
}

// ensureBrowserPage returns the window's one browser page, making it first
// when the shell has none. A page the factory could not make leaves the
// browser unavailable.
func (sh *Shell) ensureBrowserPage() *browserPage {
	if sh.browser != nil && sh.browser.page != nil {
		return sh.browser
	}
	src := sh.browserSource
	if src == nil {
		src = windowBrowserPage
	}
	p, v := src()
	if sh.browser == nil {
		sh.browser = &browserPage{}
	}
	if p == nil {
		return sh.browser
	}
	if sh.browser.off != nil {
		sh.browser.off()
	}
	sh.browser.page = p
	sh.browser.view = v
	if w, ok := p.(pageEvents); ok {
		sh.browser.off = w.OnChange(sh.syncBrowserPage)
	}
	for _, b := range sh.browsers {
		b.attached.Set(true)
	}
	return sh.browser
}

// ensureBrowserTab returns conversation's browser state, making it first
// when the conversation has none, and shows the conversation's page in the
// window's browser page when it has one opened.
func (sh *Shell) ensureBrowserTab(conversation string) *browserTab {
	if conversation == "" {
		return nil
	}
	if sh.browsers == nil {
		sh.browsers = map[string]*browserTab{}
	}
	b := sh.browsers[conversation]
	if b == nil {
		b = newBrowserTab(conversation)
		sh.browsers[conversation] = b
	}
	page := sh.ensureBrowserPage()
	if page.page != nil && !b.attached.Peek() {
		b.attached.Set(true)
	}
	sh.showBrowserTab(b)
	return b
}

// showBrowserTab shows b's page in the window's one browser page: a
// conversation that has opened a page loads its URL again, since the page
// held the conversation shown last; one that has not opened a page leaves
// the page as it is and its Browser tab shows the empty state.
func (sh *Shell) showBrowserTab(b *browserTab) {
	if b == nil || sh.browser == nil || sh.browser.page == nil {
		return
	}
	u := b.url.Peek()
	if u == "" {
		return
	}
	if sh.browser.owner == b.key && pageURL(sh.browser.page.URL()) == u {
		return
	}
	sh.browserLoad(b, u)
}

// browserLoad loads target in the window's one browser page for b: b's URL
// and address follow it, and the page's navigation and load events sync
// into b.
func (sh *Shell) browserLoad(b *browserTab, target string) {
	if sh.browser == nil || sh.browser.page == nil {
		return
	}
	p := sh.browser.page
	b.err.Set("")
	b.pending = target
	sh.browser.owner = b.key
	if err := p.LoadURL(target); err != nil {
		b.err.Set(err.Error())
		b.pending = ""
		return
	}
	if b.pending == target && pageURL(p.URL()) != target {
		// Not committed yet: show the URL being loaded meanwhile instead of
		// the previous one.
		b.url.Set(target)
		b.input.Set(target)
	}
	b.loading.Set(p.IsLoading())
}

// syncBrowserPage copies the window's browser page's state into the
// conversation it serves: the URL it navigated to (on its own, or the load
// asked for — a redirect replaces the entry asked for), whether it loads and
// that the browser is attached.
func (sh *Shell) syncBrowserPage() {
	if sh.browser == nil || sh.browser.page == nil {
		return
	}
	b := sh.browsers[sh.browser.owner]
	if b == nil {
		return
	}
	p := sh.browser.page
	u := pageURL(p.URL())
	if u != "" && u != b.url.Peek() {
		if b.pending != "" {
			// The load asked for landed on another URL (a redirect): the
			// entry becomes where it landed.
			b.replaceCurrent(u)
			b.pending = ""
		} else {
			// The page navigated on its own (a link click, say): a new entry.
			b.pushHistory(u)
		}
		b.url.Set(u)
		b.input.Set(u)
	} else if b.pending != "" && u == b.pending {
		b.pending = ""
	}
	b.loading.Set(p.IsLoading())
	b.attached.Set(true)
}

// ensureWorkingBrowser makes the open conversation's browser tab when the
// working panel shows its Browser tab: the tab's click, the panel opening
// on it, and a conversation switch while it shows.
func (sh *Shell) ensureWorkingBrowser() {
	if sh.chatWorkingPanelOpen == nil || sh.chatWorkingPanelTab == nil || sh.chatConversation == nil {
		return
	}
	if !sh.chatWorkingPanelOpen.Peek() || sh.chatWorkingPanelTab.Peek() != workingPanelTabBrowser {
		return
	}
	sh.ensureBrowserTab(sh.chatConversation.Peek())
}

// forgetBrowser drops a conversation's browser state.
func (sh *Shell) forgetBrowser(conversation string) {
	if sh.browsers[conversation] == nil {
		return
	}
	if sh.browser != nil && sh.browser.owner == conversation {
		sh.browser.owner = ""
	}
	delete(sh.browsers, conversation)
}

// resetBrowsers drops every conversation's browser state and the window's
// browser page: signing out leaves no saved page behind.
func (sh *Shell) resetBrowsers() {
	if sh.browser != nil {
		if sh.browser.off != nil {
			sh.browser.off()
		}
		if d, ok := sh.browser.view.(interface{ Destroy() }); ok {
			d.Destroy()
		}
	}
	sh.browser = nil
	sh.browsers = nil
}

// selectWorkingPanelTab shows tab in the working panel: a tab click. Opening
// the Browser tab makes the conversation's browser tab and shows its page.
func (sh *Shell) selectWorkingPanelTab(tab string) {
	if sh.chatWorkingPanelTab == nil {
		return
	}
	if tab == workingPanelTabBrowser && sh.chatConversation != nil {
		sh.ensureBrowserTab(sh.chatConversation.Peek())
	}
	sh.chatWorkingPanelTab.Set(tab)
}

// workingPanelBrowserContent is the working panel's Browser tab for
// conversation: the toolbar of Back, Forward, Reload (Stop loading while the
// page loads), the address field and Open in system browser, and below it
// the page — or, before any page is opened, LobeHub's empty state.
func (sh *Shell) workingPanelBrowserContent(conversation string) {
	b := sh.browsers[conversation]
	if b == nil || sh.browser == nil {
		ui.Column().Style(browserColumn).Key("browser-panel").Children(func() {
			browserEmptyStateView()
		})
		return
	}
	ui.Column().Style(browserColumn).Key("browser-panel").Children(func() {
		ui.Row().Style(browserToolbar).Key("browser-toolbar").Children(func() {
			sh.browserToolbarView(b)
		})
		ui.Show(func() bool { return b.err.Get() != "" }, func() {
			ui.Text(func() string { return b.err.Get() }).Key("browser-error").Style(alertText)
		})
		ui.Column().Style(browserBody).Children(func() {
			ui.Show(func() bool { return b.url.Get() == "" }, func() {
				browserEmptyStateView()
			}, func() {
				if sh.browser == nil {
					return
				}
				ui.WebView(sh.browser.view).Key("browser-view").Style(browserView)
			})
		})
	})
}

// browserToolbarView fills the Browser tab's toolbar: Back, Forward,
// Reload/Stop, the address field and Open in system browser.
func (sh *Shell) browserToolbarView(b *browserTab) {
	browserActionButton("browser-back", browserBackLabel, chevronLeftIcon,
		func() bool { return !b.canBack.Get() }, func() { sh.browserBack(b) })
	browserActionButton("browser-forward", browserForwardLabel, chevronRightIcon,
		func() bool { return !b.canForward.Get() }, func() { sh.browserForward(b) })
	reload := ui.ButtonBase().
		Key("browser-reload").
		Label(func() string {
			if b.loading.Get() {
				return browserStopLabel
			}
			return browserReloadLabel
		}).
		Tooltip(func() string {
			if b.loading.Get() {
				return browserStopLabel
			}
			return browserReloadLabel
		}).
		Style(browserIconButton).
		Disabled(func() bool { return !b.attached.Get() }).
		OnClick(func() {
			if b.loading.Peek() {
				sh.browserStop(b)
				return
			}
			sh.browserReload(b)
		})
	reload.Children(func() {
		ui.Show(func() bool { return b.loading.Get() }, func() {
			ui.Icon(circleXIcon).Style(s.Width(14), s.Height(14))
		}, func() {
			ui.Icon(refreshCwIcon).Style(s.Width(14), s.Height(14))
		})
	})
	address := ui.TextInput(b.input).
		Placeholder(browserAddressPlaceholder).
		OnSubmit(func() { sh.browserGoAddress(b.key, b) })
	address.Label("Address").Key("browser-address").Style(browserAddress)
	sh.clockKey(address.Element)
	open := ui.ButtonBase().
		Key("browser-open-external").
		Label(browserOpenExternalLabel).
		Tooltip(browserOpenExternalLabel).
		Style(browserIconButton).
		Disabled(func() bool { return b.url.Get() == "" }).
		OnClick(func() { sh.browserOpenInSystem(b) })
	open.Children(func() {
		ui.Icon(externalLinkIcon).Style(s.Width(14), s.Height(14))
	})
}

// browserActionButton adds one toolbar icon button: key, accessible name and
// tooltip label, the icon glyph, disabled while disabled reports true, which
// runs click.
func browserActionButton(key, label string, icon *ui.SVG, disabled func() bool, click func()) {
	btn := ui.ButtonBase().
		Key(key).
		Label(label).
		Tooltip(label).
		Style(browserIconButton).
		Disabled(disabled).
		OnClick(click)
	btn.Children(func() {
		ui.Icon(icon).Style(s.Width(14), s.Height(14))
	})
}

// browserEmptyStateView is the Browser tab's empty state before any page is
// opened: LobeHub's workingPanel.browser.empty title and line.
func browserEmptyStateView() {
	ui.Column().Style(workingPanelEmptyStyle).Key("browser-empty").Children(func() {
		ui.Icon(globe2Icon).Style(s.Width(40), s.Height(40), s.TextColor(s.Palette.TextMuted))
		ui.Text(browserEmptyTitle).Style(workingPanelEmptyTitleStyle)
		ui.Text(browserEmptyDesc).Style(workingPanelEmptyDescStyle)
	})
}

// browserGoAddress loads the address field's text on the conversation's
// browser page, making the page and the conversation's browser state first
// when they do not exist yet.
func (sh *Shell) browserGoAddress(conversation string, b *browserTab) {
	if b == nil {
		b = sh.ensureBrowserTab(conversation)
	} else if sh.browser == nil || sh.browser.page == nil {
		if page := sh.ensureBrowserPage(); page.page != nil {
			b.attached.Set(true)
		}
	}
	if b == nil {
		return
	}
	if sh.browser == nil || sh.browser.page == nil {
		b.err.Set(browserUnavailable)
		return
	}
	target := normalizeAddress(b.input.Peek())
	if target == "" {
		return
	}
	b.history = append(b.history[:b.at+1], target)
	b.atHistory(len(b.history) - 1)
	sh.browserLoad(b, target)
}

// browserBack moves the conversation to the previous URL of its history and
// loads it in the window's browser page.
func (sh *Shell) browserBack(b *browserTab) {
	if b == nil || b.at <= 0 || sh.browser == nil || sh.browser.page == nil {
		return
	}
	b.atHistory(b.at - 1)
	sh.browserLoad(b, b.history[b.at])
}

// browserForward moves the conversation to the next URL of its history and
// loads it in the window's browser page.
func (sh *Shell) browserForward(b *browserTab) {
	if b == nil || b.at < 0 || b.at+1 >= len(b.history) || sh.browser == nil || sh.browser.page == nil {
		return
	}
	b.atHistory(b.at + 1)
	sh.browserLoad(b, b.history[b.at])
}

// browserReload loads the conversation's current URL again: the window's
// browser page reloads it.
func (sh *Shell) browserReload(b *browserTab) {
	if b == nil || sh.browser == nil || sh.browser.page == nil {
		return
	}
	u := b.url.Peek()
	if u == "" {
		return
	}
	if sh.browser.owner != b.key {
		sh.browserLoad(b, u)
		return
	}
	b.err.Set("")
	b.pending = ""
	sh.browser.page.Reload()
	b.loading.Set(sh.browser.page.IsLoading())
}

// browserStop asks the window's browser page to stop loading the
// conversation's page.
func (sh *Shell) browserStop(b *browserTab) {
	if b == nil || sh.browser == nil || sh.browser.page == nil {
		return
	}
	if sh.browser.owner != b.key {
		return
	}
	sh.browser.page.Stop()
	b.loading.Set(sh.browser.page.IsLoading())
}

// browserOpenInSystem hands the page's current URL to the system browser.
func (sh *Shell) browserOpenInSystem(b *browserTab) {
	if b == nil {
		return
	}
	u := b.url.Peek()
	if u == "" {
		return
	}
	b.err.Set("")
	if err := sh.openExternalURL(u); err != nil {
		b.err.Set(err.Error())
	}
}

// mygoPage drives a *mygo.Page as a page.
type mygoPage struct {
	p *mygo.Page

	mu       sync.Mutex
	watchers []*changeWatcher
}

// changeWatcher is a function a page change calls, taken off by dropping it
// from the page's list.
type changeWatcher struct{ fn func() }

// newMygoPage returns p as a page: it tells its watchers when the page
// navigates, finishes or fails a load.
func newMygoPage(p *mygo.Page) *mygoPage {
	mp := &mygoPage{p: p}
	p.OnDidNavigate(func(string) { mp.notify() })
	p.OnDidFinishLoad(func() { mp.notify() })
	p.OnDidFailLoad(func(*mygo.LoadError) { mp.notify() })
	return mp
}

func (p *mygoPage) LoadURL(address string) error { return p.p.LoadURL(address) }
func (p *mygoPage) Reload()                      { p.p.Reload() }
func (p *mygoPage) Stop()                        { p.p.Stop() }
func (p *mygoPage) URL() string                  { return p.p.URL() }
func (p *mygoPage) IsLoading() bool              { return p.p.IsLoading() }

// OnChange registers fn to run when the page navigated, loaded or changed,
// and returns the function that takes it off.
func (p *mygoPage) OnChange(fn func()) (off func()) {
	w := &changeWatcher{fn: fn}
	p.mu.Lock()
	p.watchers = append(p.watchers, w)
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.watchers = slices.DeleteFunc(p.watchers, func(o *changeWatcher) bool { return o == w })
	}
}

// notify tells the watchers that the page changed.
func (p *mygoPage) notify() {
	p.mu.Lock()
	ws := slices.Clone(p.watchers)
	p.mu.Unlock()
	for _, w := range ws {
		w.fn()
	}
}
