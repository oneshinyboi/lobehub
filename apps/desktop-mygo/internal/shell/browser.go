package shell

import (
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	browserColumn = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Gap(8),
		s.Align(s.Stretch),
	)
	browserChrome = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
	)
	browserAddress = s.Of(
		s.Grow(1),
		s.MinWidth(0),
	)
	browserTitle = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
	)
	browserView = s.Of(
		s.Grow(1),
		s.MinHeight(0),
	)
)

// page is the page the Browser section's chrome drives: the navigation and
// state of a MyGo page (Page.LoadURL, GoBack, GoForward, Reload, URL) and
// its Title. A *mygo.Page is driven through mygoPage; a fake implements it
// in a test without a window.
type page interface {
	LoadURL(url string) error
	GoBack()
	GoForward()
	Reload()
	URL() string
	Title() string
}

// pageEvents is a page that announces when its URL or title changed, as a
// MyGo page does through OnDidNavigate and OnPageTitleUpdated. The chrome
// follows it so the address field and the title update when the page
// navigates on its own (a link click, a redirect) and when a navigation
// commits after LoadURL returned. A fake page may implement it.
type pageEvents interface {
	OnChange(fn func()) (off func())
}

// browserTab is the Browser section's one tab: the page its chrome drives,
// the web view that shows the page, and the chrome's state (the address
// field's text, the page title and a load error).
type browserTab struct {
	page page
	view ui.NativeWebView
	// live reports whether view still shows; nil leaves it always live (a
	// test's web view).
	live func() bool
	off  func()

	address *ui.Signal[string]
	title   *ui.Signal[string]
	err     *ui.Signal[string]
}

// newBrowserTab returns a tab driving p, shown in v (nil for no web view).
// live, when not nil, reports whether v still shows: a web view of a window
// is gone once its window closes or it is destroyed.
func newBrowserTab(p page, v ui.NativeWebView, live func() bool) *browserTab {
	b := &browserTab{
		page:    p,
		view:    v,
		live:    live,
		address: ui.NewSignal(p.URL()),
		title:   ui.NewSignal(p.Title()),
		err:     ui.NewSignal(""),
	}
	b.watch()
	return b
}

// alive reports whether the tab's web view still shows.
func (b *browserTab) alive() bool { return b.live == nil || b.live() }

// attach points the tab at a new page and web view, keeping the chrome's
// state: the window gave the shell another web view after the last one was
// destroyed.
func (b *browserTab) attach(p page, v ui.NativeWebView, live func() bool) {
	b.unwatch()
	b.page, b.view, b.live = p, v, live
	b.sync()
	b.watch()
}

// watch follows the page's own changes when it reports them.
func (b *browserTab) watch() {
	if w, ok := b.page.(pageEvents); ok {
		b.off = w.OnChange(b.sync)
	}
}

// unwatch stops following the page.
func (b *browserTab) unwatch() {
	if b.off != nil {
		b.off()
		b.off = nil
	}
}

// sync copies the page's current URL and title into the chrome's state.
// The address changes only when the page has one, so an empty page does
// not wipe what the user typed.
func (b *browserTab) sync() {
	if u := b.page.URL(); u != "" {
		b.address.Set(u)
	}
	b.title.Set(b.page.Title())
}

// normalizeAddress is the URL to load for what the user typed: text with an
// explicit http:// or https:// scheme is used as given, anything else gets
// https:// in front, and the empty address returns "".
func normalizeAddress(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return ""
	}
	l := strings.ToLower(addr)
	if strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
		return addr
	}
	return "https://" + addr
}

// goAddress loads the address field's text: the normalized URL goes to the
// page, and an empty address does nothing.
func (b *browserTab) goAddress() {
	target := normalizeAddress(b.address.Peek())
	if target == "" {
		return
	}
	b.err.Set("")
	before := b.page.URL()
	if err := b.page.LoadURL(target); err != nil {
		b.err.Set(err.Error())
		return
	}
	if cur := b.page.URL(); cur != "" && cur != before {
		// The page navigated at once, as a fake does: show the page's URL.
		b.sync()
		return
	}
	// A real page commits later (pageEvents then syncs the address): show
	// the URL being loaded meanwhile instead of the previous one.
	b.address.Set(target)
	b.title.Set(b.page.Title())
}

// back asks the page to go back and shows where it went.
func (b *browserTab) back() {
	b.page.GoBack()
	b.sync()
}

// forward asks the page to go forward and shows where it went.
func (b *browserTab) forward() {
	b.page.GoForward()
	b.sync()
}

// reload asks the page to load its current URL again.
func (b *browserTab) reload() {
	b.page.Reload()
	b.sync()
}

// NewWithBrowser returns a shell whose Browser section drives p and shows
// it in v: the app's shells get a web view of their window (ensureBrowser),
// and a test gives a fake page and a *ui.TestWebView here.
func NewWithBrowser(p page, v ui.NativeWebView) *Shell {
	sh := New()
	sh.browser = newBrowserTab(p, v, nil)
	return sh
}

// ensureBrowser gives a shell in a window its Browser section's web view:
// one *mygo.WebView of the window the view is in, created for the shell and
// destroyed with the window. A view made anew (a language change) destroys
// the previous web view with its components, and the new one gets another
// from the window. A Tester has no window, so a test page given with
// NewWithBrowser stays.
func (sh *Shell) ensureBrowser() {
	win := mygo.CurrentWindow()
	if win == nil {
		return
	}
	if sh.browser != nil && sh.browser.alive() {
		return
	}
	v, err := win.NewWebView(mygo.WebViewOptions{})
	if err != nil {
		return
	}
	ui.OnCleanup(func() { v.Destroy() })
	p := newMygoPage(v.Page())
	live := func() bool { return !v.IsDestroyed() }
	if sh.browser == nil {
		sh.browser = newBrowserTab(p, v, live)
		return
	}
	sh.browser.attach(p, v, live)
}

// browserSection is the Browser section: the chrome row of Back, Forward and
// Reload, the address field and Go, above the page's web view filling the
// rest of the section. The tab and its web view live on the shell, so the
// page stays while another section shows and shows again on return.
func (sh *Shell) browserSection() {
	b := sh.browser
	ui.Column().Style(browserColumn).Children(func() {
		ui.Row().Style(browserChrome).Children(func() {
			ui.Button("Back").Key("browser-back").OnClick(b.back)
			ui.Button("Forward").Key("browser-forward").OnClick(b.forward)
			ui.Button("Reload").Key("browser-reload").OnClick(b.reload)
			address := ui.TextInput(b.address).
				Placeholder("Enter an address").
				OnSubmit(b.goAddress)
			address.Label("Address").Key("browser-address").Style(browserAddress)
			ui.Button("Go").Key("browser-go").OnClick(b.goAddress)
		})
		ui.Show(func() bool { return b.title.Get() != "" }, func() {
			ui.Text(func() string { return b.title.Get() }).Key("browser-title").Style(browserTitle)
		})
		ui.Show(func() bool { return b.err.Get() != "" }, func() {
			ui.Text(func() string { return b.err.Get() }).Key("browser-error").Style(alertText)
		})
		ui.WebView(b.view).Key("browser-view").Style(browserView)
	})
}

// mygoPage drives a *mygo.Page as a page. MyGo's Page has no Title method:
// the title its OnPageTitleUpdated event reported last stands for it.
type mygoPage struct {
	p *mygo.Page

	mu       sync.Mutex
	title    string
	watchers []*changeWatcher
}

// changeWatcher is a function a page change calls, taken off by dropping it
// from the page's list.
type changeWatcher struct{ fn func() }

// newMygoPage returns p as a page: it keeps the title MyGo reports and tells
// its watchers when the page navigates or its title changes.
func newMygoPage(p *mygo.Page) *mygoPage {
	mp := &mygoPage{p: p}
	p.OnDidNavigate(func(string) { mp.notify() })
	p.OnPageTitleUpdated(func(e *mygo.TitleEvent) {
		mp.mu.Lock()
		mp.title = e.Title
		mp.mu.Unlock()
		mp.notify()
	})
	return mp
}

func (p *mygoPage) LoadURL(address string) error { return p.p.LoadURL(address) }
func (p *mygoPage) GoBack()                      { p.p.GoBack() }
func (p *mygoPage) GoForward()                   { p.p.GoForward() }
func (p *mygoPage) Reload()                      { p.p.Reload() }
func (p *mygoPage) URL() string                  { return p.p.URL() }

// Title returns the title MyGo last reported for the page.
func (p *mygoPage) Title() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.title
}

// OnChange registers fn to run when the page navigated or its title changed,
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
