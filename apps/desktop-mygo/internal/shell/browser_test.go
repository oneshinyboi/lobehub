package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// fakePage is a page without a window: it keeps a history the way a browser
// does (Back and Forward move through it), records every call the chrome
// makes on it, and reports changes to its watchers through OnChange.
type fakePage struct {
	history  []string
	index    int
	titles   map[string]string
	redirect map[string]string

	loads    []string
	backs    int
	forwards int
	reloads  int
	reloaded []string

	watchers []*fakeWatcher
}

// fakeWatcher is a function the fake page calls when it changes.
type fakeWatcher struct{ fn func() }

func newFakePage() *fakePage {
	return &fakePage{index: -1, titles: map[string]string{}}
}

// LoadURL records the URL and navigates to it, following redirect when one
// is set for the URL, as a site that redirects does.
func (p *fakePage) LoadURL(url string) error {
	p.loads = append(p.loads, url)
	target := url
	if to, ok := p.redirect[url]; ok {
		target = to
	}
	p.history = append(p.history[:p.index+1], target)
	p.index = len(p.history) - 1
	p.notify()
	return nil
}

func (p *fakePage) GoBack() {
	p.backs++
	if p.index > 0 {
		p.index--
		p.notify()
	}
}

func (p *fakePage) GoForward() {
	p.forwards++
	if p.index+1 < len(p.history) {
		p.index++
		p.notify()
	}
}

func (p *fakePage) Reload() {
	p.reloads++
	p.reloaded = append(p.reloaded, p.URL())
}

func (p *fakePage) URL() string {
	if p.index < 0 {
		return ""
	}
	return p.history[p.index]
}

func (p *fakePage) Title() string { return p.titles[p.URL()] }

// navigate moves the page on its own, as one following a link does.
func (p *fakePage) navigate(url string) {
	p.history = append(p.history[:p.index+1], url)
	p.index = len(p.history) - 1
	p.notify()
}

func (p *fakePage) OnChange(fn func()) (off func()) {
	w := &fakeWatcher{fn: fn}
	p.watchers = append(p.watchers, w)
	return func() {
		p.watchers = slices.DeleteFunc(p.watchers, func(o *fakeWatcher) bool { return o == w })
	}
}

func (p *fakePage) notify() {
	for _, w := range slices.Clone(p.watchers) {
		w.fn()
	}
}

// browserFixture is a shell whose Browser section drives a fake page and
// shows a ui.TestWebView in place of the window's web view.
type browserFixture struct {
	page *fakePage
	view *ui.TestWebView
	sh   *Shell
	tt   *ui.Tester
}

func newBrowserFixture(t *testing.T) *browserFixture {
	t.Helper()
	p := newFakePage()
	v := &ui.TestWebView{}
	sh := NewWithBrowser(p, v)
	tt := ui.NewTester(sh.View, 1280, 800)
	t.Cleanup(tt.Close)
	return &browserFixture{page: p, view: v, sh: sh, tt: tt}
}

// open clicks the Browser sidebar item and shows its section.
func (f *browserFixture) open(t *testing.T) {
	t.Helper()
	if err := f.tt.Click("Browser"); err != nil {
		t.Fatalf("click Browser: %v", err)
	}
	f.tt.Frame()
}

// address returns the address field's text.
func (f *browserFixture) address(t *testing.T) string {
	t.Helper()
	info, ok := f.tt.AccessByRole(ui.RoleTextField, "Address")
	if !ok {
		t.Fatalf("Address field missing; texts %q", f.tt.Texts())
	}
	return info.Value
}

// typeAddress replaces the address field's text with value.
func (f *browserFixture) typeAddress(t *testing.T, value string) {
	t.Helper()
	if err := f.tt.Click("Address"); err != nil {
		t.Fatalf("focus Address: %v", err)
	}
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Type(value)
}

// pressGo clicks the Go button.
func (f *browserFixture) pressGo(t *testing.T) {
	t.Helper()
	if err := f.tt.Click("Go"); err != nil {
		t.Fatalf("click Go: %v", err)
	}
	f.tt.Frame()
}

// enter presses Enter in the focused address field.
func (f *browserFixture) enter(t *testing.T) {
	t.Helper()
	f.tt.Key(0, ui.KeyEnter)
	f.tt.Frame()
}

// TestNormalizeAddress checks the address normalisation: a URL without a
// scheme gets https:// in front, an explicit http:// or https:// scheme is
// used as given, and an empty address stays empty.
func TestNormalizeAddress(t *testing.T) {
	cases := map[string]string{
		"":                          "",
		"   ":                       "",
		"example.com":               "https://example.com",
		"  example.com  ":           "https://example.com",
		"example.com/path?q=1#frag": "https://example.com/path?q=1#frag",
		"http://example.com":        "http://example.com",
		"https://example.com":       "https://example.com",
		"HTTP://Example.com/A":      "HTTP://Example.com/A",
		"localhost:8080":            "https://localhost:8080",
	}
	for in, want := range cases {
		if got := normalizeAddress(in); got != want {
			t.Errorf("normalizeAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

// browserButton returns the Browser section's own button named name — the
// chrome row's Back, Forward, Reload or Go — not the title bar's control of
// the same name, which sits above it in the title bar row.
func browserButton(tt *ui.Tester, name string) (ui.AccessInfo, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == name && a.Bounds.Y >= TitleBarHeight {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// clickBrowserButton clicks the Browser section's own button named name.
func clickBrowserButton(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	b, ok := browserButton(tt, name)
	if !ok {
		t.Fatalf("browser %s button missing; texts %q", name, tt.Texts())
	}
	tt.ClickAt(b.Bounds.Center())
	tt.Frame()
}

// TestShellBrowserSidebarEntry checks the Browser sidebar item and its
// section: Browser comes after Library and before Settings, and selecting
// it shows the header, the chrome row (Back, Forward, Reload, the address
// field and Go) with the web view filling the content below the chrome.
func TestShellBrowserSidebarEntry(t *testing.T) {
	f := newBrowserFixture(t)

	var items []string
	for _, a := range f.tt.AccessAll() {
		if a.Role == ui.RoleTreeItem {
			items = append(items, a.Name)
		}
	}
	want := []string{"Chats", "Agents", "Pages", "Library", "Browser", "Settings"}
	if !slices.Equal(items, want) {
		t.Fatalf("sidebar items %q, want %q", items, want)
	}
	info, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Browser")
	if !ok {
		t.Fatalf("Browser sidebar item missing; texts %q", f.tt.Texts())
	}
	if !info.Selectable {
		t.Errorf("Browser sidebar item is not selectable")
	}

	f.open(t)
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Browser" {
		t.Errorf("headings %q, want [Browser]", hs)
	}
	for _, label := range []string{"Back", "Forward", "Reload", "Go"} {
		if _, ok := browserButton(f.tt, label); !ok {
			t.Errorf("%s browser button missing; texts %q", label, f.tt.Texts())
		}
	}
	addr, ok := f.tt.AccessByRole(ui.RoleTextField, "Address")
	if !ok {
		t.Fatalf("Address field missing; texts %q", f.tt.Texts())
	}
	if addr.Value != "" {
		t.Errorf("address field = %q on a fresh page, want empty", addr.Value)
	}

	// The web view fills the content area below the chrome and not the
	// sidebar or the header.
	inView := ui.Point{X: addr.Bounds.X + 100, Y: addr.Bounds.Y + addr.Bounds.H + 40}
	if got := f.tt.WebViewAt(inView); got != f.view {
		t.Errorf("WebViewAt(%v) = %v, want the browser's web view", inView, got)
	}
	if got := f.tt.WebViewAt(ui.Point{X: 700, Y: 760}); got != f.view {
		t.Errorf("WebViewAt(700, 760) = %v, want the web view to reach the bottom of the section", got)
	}
	if got := f.tt.WebViewAt(ui.Point{X: 40, Y: 400}); got != nil {
		t.Errorf("WebViewAt in the sidebar = %v, want none", got)
	}
	if got := f.tt.WebViewAt(ui.Point{X: 400, Y: 20}); got != nil {
		t.Errorf("WebViewAt in the header = %v, want none", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellBrowserGoAndEnter checks that typing an address and pressing Go
// or Enter navigates the page: text without a scheme gets https:// in
// front, an explicit http:// or https:// is used as given, and the address
// field then shows the page's current URL.
func TestShellBrowserGoAndEnter(t *testing.T) {
	cases := []struct {
		typed string
		want  string
		enter bool
	}{
		{"example.com", "https://example.com", false},
		{"example.com/docs?q=1", "https://example.com/docs?q=1", true},
		{"http://example.com/plain", "http://example.com/plain", false},
		{"https://example.com/secure", "https://example.com/secure", true},
	}
	for _, tc := range cases {
		f := newBrowserFixture(t)
		f.page.titles[tc.want] = "Page " + tc.typed
		f.open(t)
		f.typeAddress(t, tc.typed)
		if tc.enter {
			f.enter(t)
		} else {
			f.pressGo(t)
		}
		if !slices.Equal(f.page.loads, []string{tc.want}) {
			t.Errorf("%q: LoadURL calls = %q, want [%q]", tc.typed, f.page.loads, tc.want)
		}
		if got := f.page.URL(); got != tc.want {
			t.Errorf("%q: page URL = %q, want %q", tc.typed, got, tc.want)
		}
		if got := f.address(t); got != tc.want {
			t.Errorf("%q: address field = %q, want the page's URL %q", tc.typed, got, tc.want)
		}
		if !f.tt.HasExactText("Page " + tc.typed) {
			t.Errorf("%q: page title not shown; texts %q", tc.typed, f.tt.Texts())
		}
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("%q: signals read once, outside any binding, at %v", tc.typed, u)
		}
	}
}

// TestShellBrowserEmptyAddressDoesNothing checks that Go and Enter on an
// empty or blank address do nothing: the page's LoadURL is not called.
func TestShellBrowserEmptyAddressDoesNothing(t *testing.T) {
	f := newBrowserFixture(t)
	f.open(t)
	if got := f.address(t); got != "" {
		t.Fatalf("address field = %q, want empty", got)
	}
	f.pressGo(t)
	f.enter(t)
	if len(f.page.loads) != 0 {
		t.Errorf("empty address called LoadURL %q, want nothing", f.page.loads)
	}
	if got := f.address(t); got != "" {
		t.Errorf("address field = %q after empty Go/Enter, want empty", got)
	}

	f.typeAddress(t, "   ")
	f.pressGo(t)
	f.enter(t)
	if len(f.page.loads) != 0 {
		t.Errorf("blank address called LoadURL %q, want nothing", f.page.loads)
	}
}

// TestShellBrowserAddressFollowsPageURL checks that the address field shows
// the page's current URL and the page's title: after a navigation that ends
// at another URL (a redirect), and after the page navigates on its own.
func TestShellBrowserAddressFollowsPageURL(t *testing.T) {
	f := newBrowserFixture(t)
	f.page.redirect = map[string]string{"https://example.com": "https://example.com/home"}
	f.page.titles["https://example.com/home"] = "Example Home"
	f.page.titles["https://example.com/next"] = "Next Page"
	f.open(t)

	f.typeAddress(t, "example.com")
	f.pressGo(t)
	if got := f.address(t); got != "https://example.com/home" {
		t.Errorf("address field = %q, want the page's URL https://example.com/home", got)
	}
	if !f.tt.HasExactText("Example Home") {
		t.Errorf("page title not shown; texts %q", f.tt.Texts())
	}

	// The page follows a link on its own: the field and title follow it.
	f.page.navigate("https://example.com/next")
	f.tt.Frame()
	if got := f.address(t); got != "https://example.com/next" {
		t.Errorf("address field after the page navigated = %q, want https://example.com/next", got)
	}
	if !f.tt.HasExactText("Next Page") {
		t.Errorf("page title after the page navigated not shown; texts %q", f.tt.Texts())
	}
}

// TestShellBrowserBackForwardReload checks that Back, Forward and Reload
// call the page's GoBack, GoForward and Reload, and that after loading A
// then B, Back shows A, Forward shows B, and Reload asks for the current
// URL again.
func TestShellBrowserBackForwardReload(t *testing.T) {
	f := newBrowserFixture(t)
	f.page.titles["https://a.test"] = "A"
	f.page.titles["https://b.test"] = "B"
	f.open(t)
	f.typeAddress(t, "a.test")
	f.pressGo(t)
	f.typeAddress(t, "b.test")
	f.enter(t)
	if got := f.address(t); got != "https://b.test" {
		t.Fatalf("address field = %q after loading A then B, want https://b.test", got)
	}

	clickBrowserButton(t, f.tt, "Back")
	f.tt.Frame()
	if f.page.backs != 1 {
		t.Errorf("GoBack calls = %d, want 1", f.page.backs)
	}
	if got := f.address(t); got != "https://a.test" {
		t.Errorf("address field after Back = %q, want https://a.test", got)
	}
	if !f.tt.HasExactText("A") {
		t.Errorf("title A not shown after Back; texts %q", f.tt.Texts())
	}

	clickBrowserButton(t, f.tt, "Forward")
	f.tt.Frame()
	if f.page.forwards != 1 {
		t.Errorf("GoForward calls = %d, want 1", f.page.forwards)
	}
	if got := f.address(t); got != "https://b.test" {
		t.Errorf("address field after Forward = %q, want https://b.test", got)
	}
	if !f.tt.HasExactText("B") {
		t.Errorf("title B not shown after Forward; texts %q", f.tt.Texts())
	}

	clickBrowserButton(t, f.tt, "Reload")
	f.tt.Frame()
	if f.page.reloads != 1 {
		t.Errorf("Reload calls = %d, want 1", f.page.reloads)
	}
	if !slices.Equal(f.page.reloaded, []string{"https://b.test"}) {
		t.Errorf("Reload requested %q, want the current URL https://b.test", f.page.reloaded)
	}
	if got := f.address(t); got != "https://b.test" {
		t.Errorf("address field after Reload = %q, want https://b.test", got)
	}
}

// TestShellBrowserKeepsPageAcrossSections checks that switching to another
// section hides the browser's web view while keeping its page, and that
// returning to Browser shows the same web view with the page still there.
func TestShellBrowserKeepsPageAcrossSections(t *testing.T) {
	f := newBrowserFixture(t)
	f.open(t)
	f.typeAddress(t, "example.com/start")
	f.pressGo(t)
	if got := f.address(t); got != "https://example.com/start" {
		t.Fatalf("address field = %q, want https://example.com/start", got)
	}

	viewPoint := ui.Point{X: 700, Y: 500}
	if got := f.tt.WebViewAt(viewPoint); got != f.view {
		t.Fatalf("WebViewAt(%v) = %v, want the browser's web view", viewPoint, got)
	}

	// Switching to Chats hides the web view but keeps the page.
	if err := f.tt.Click("Chats"); err != nil {
		t.Fatalf("click Chats: %v", err)
	}
	f.tt.Frame()
	if got := f.tt.WebViewAt(viewPoint); got != nil {
		t.Errorf("web view still shown in Chats: %v", got)
	}
	if !f.tt.HasExactText("Chats placeholder") {
		t.Errorf("Chats placeholder missing; texts %q", f.tt.Texts())
	}
	if got := f.page.URL(); got != "https://example.com/start" {
		t.Errorf("page URL = %q after switching sections, want it kept", got)
	}
	if len(f.page.loads) != 1 {
		t.Errorf("LoadURL calls = %q after switching sections, want only the first", f.page.loads)
	}

	// Returning to Browser shows the same web view and its page again.
	if err := f.tt.Click("Browser"); err != nil {
		t.Fatalf("click Browser again: %v", err)
	}
	f.tt.Frame()
	if got := f.tt.WebViewAt(viewPoint); got != f.view {
		t.Errorf("WebViewAt(%v) after returning to Browser = %v, want the same web view", viewPoint, got)
	}
	if got := f.address(t); got != "https://example.com/start" {
		t.Errorf("address field = %q after returning to Browser, want https://example.com/start", got)
	}
	if len(f.page.loads) != 1 {
		t.Errorf("LoadURL calls = %q after returning to Browser, want no new load", f.page.loads)
	}
}
