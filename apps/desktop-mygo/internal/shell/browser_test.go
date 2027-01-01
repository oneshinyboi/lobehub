package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// fakePage is the window's browser page without a window: it keeps a
// history the way a browser does, records every call the chrome makes on it,
// reports its loading state and reports changes to its watchers through
// OnChange.
type fakePage struct {
	history  []string
	index    int
	redirect map[string]string

	loads    []string
	reloads  int
	stops    int
	reloaded []string
	loading  bool

	watchers []*fakeWatcher
}

// fakeWatcher is a function the fake page calls when it changes.
type fakeWatcher struct{ fn func() }

func newFakePage() *fakePage {
	return &fakePage{index: -1}
}

// LoadURL records the URL and navigates to it, following redirect when one
// is set for the URL, as a site that redirects does, and starts a load.
func (p *fakePage) LoadURL(url string) error {
	p.loads = append(p.loads, url)
	target := url
	if to, ok := p.redirect[url]; ok {
		target = to
	}
	p.history = append(p.history[:p.index+1], target)
	p.index = len(p.history) - 1
	p.loading = true
	p.notify()
	return nil
}

func (p *fakePage) Reload() {
	p.reloads++
	p.reloaded = append(p.reloaded, p.URL())
	p.loading = true
	p.notify()
}

func (p *fakePage) Stop() {
	p.stops++
	p.loading = false
	p.notify()
}

func (p *fakePage) URL() string {
	if p.index < 0 {
		return ""
	}
	return p.history[p.index]
}

func (p *fakePage) IsLoading() bool { return p.loading }

// finishLoad ends the load the page is in, as a page that finished loading.
func (p *fakePage) finishLoad() {
	p.loading = false
	p.notify()
}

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

// browserFixture is a session fixture whose window has one fake browser
// page and one *ui.TestWebView: the shell's browser factory hands them out,
// as the app makes one web view of its window for every conversation.
// created counts how many times the shell asked for a page: the app keeps
// one live web view per window, for all conversations.
type browserFixture struct {
	*sessionFixture
	page    *fakePage
	view    *ui.TestWebView
	created int
}

func newBrowserFixture(t *testing.T, configure func(*sessiontest.Server)) *browserFixture {
	t.Helper()
	f := &browserFixture{
		page: newFakePage(),
		view: &ui.TestWebView{},
	}
	f.sessionFixture = newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetUser(sessiontest.User{FullName: "Miao Miao"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Old answer")},
		)
		s.SetMessages("t-2",
			sessiontest.Message{Id: "m-3", Role: "assistant", Content: strptr("Other answer")},
		)
		if configure != nil {
			configure(s)
		}
	})
	f.sh.SetBrowserFactory(func() (page, ui.NativeWebView) {
		f.created++
		return f.page, f.view
	})
	return f
}

// openPanel opens the fixture's first conversation and shows the working
// panel beside it (the header's Working panel button), on its Overview tab.
func (f *browserFixture) openPanel(t *testing.T) {
	t.Helper()
	openSavedTopic(t, f.sessionFixture)
	if err := f.tt.Click("Working panel"); err != nil {
		t.Fatalf("click Working panel: %v", err)
	}
	f.tt.Frame()
}

// clickPanelTab clicks the working panel's tab named name.
func clickPanelTab(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	tab, ok := tt.AccessByRole(ui.RoleTab, name)
	if !ok {
		t.Fatalf("working panel tab %q missing; texts %q", name, tt.Texts())
	}
	tt.ClickAt(tab.Bounds.Center())
	tt.Frame()
}

// browserPanel returns the working panel's box with its Browser tab shown.
func browserPanel(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleRegion, "Browser")
	if !ok {
		t.Fatalf("browser working panel missing; texts %q", tt.Texts())
	}
	return info.Bounds
}

// browserBodyPoint is a point in the Browser tab's page area, below the
// toolbar: where the browser's web view shows.
func browserBodyPoint(t *testing.T, tt *ui.Tester) ui.Point {
	t.Helper()
	panel := browserPanel(t, tt)
	return ui.Point{X: panel.X + panel.W/2, Y: panel.Y + panel.H*0.75}
}

// findPanelButton returns the Browser tab's button named name — the working
// panel's own Back, Forward, Reload/Stop or Open in system browser, not the
// title bar's control of the same name.
func findPanelButton(tt *ui.Tester, name string) (ui.AccessInfo, bool) {
	info, ok := tt.AccessByRole(ui.RoleRegion, "Browser")
	if !ok {
		return ui.AccessInfo{}, false
	}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == name && insideBox(a.Bounds, info.Bounds) {
			return a, true
		}
	}
	return ui.AccessInfo{}, false
}

// panelButton returns the Browser tab's button named name, failing when it
// is missing.
func panelButton(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	b, ok := findPanelButton(tt, name)
	if !ok {
		t.Fatalf("browser %q button missing in the working panel; texts %q", name, tt.Texts())
	}
	return b
}

// clickPanelButton clicks the Browser tab's button named name, failing when
// it is disabled.
func clickPanelButton(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	b := panelButton(t, tt, name)
	if b.Disabled {
		t.Fatalf("browser %q button is disabled", name)
	}
	tt.ClickAt(b.Bounds.Center())
	tt.Frame()
}

// address returns the Browser tab's address field text.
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

// enterAddress types value in the address field and presses Enter.
func (f *browserFixture) enterAddress(t *testing.T, value string) {
	t.Helper()
	f.typeAddress(t, value)
	f.tt.Key(0, ui.KeyEnter)
	f.tt.Frame()
}

// TestNormalizeAddress checks the address normalisation, as LobeHub's
// normalizeBrowserUrl: a local address gets http://, text with a space or no
// dot is a Bing search, anything else gets https://, an explicit http:// or
// https:// scheme is used as given, about:blank and the empty address stay
// as they are.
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
		"localhost:8080":            "http://localhost:8080",
		"127.0.0.1:3000/app":        "http://127.0.0.1:3000/app",
		"about:blank":               "about:blank",
		"hello world":               "https://www.bing.com/search?q=hello+world",
		"hello":                     "https://www.bing.com/search?q=hello",
	}
	for in, want := range cases {
		if got := normalizeAddress(in); got != want {
			t.Errorf("normalizeAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestShellBrowserNotInSidebar checks that the top-level Browser sidebar row
// and its section are gone: the sidebar lists Chats, Agents, Pages, Library
// and Settings only and no section shows a browser toolbar or address field.
func TestShellBrowserNotInSidebar(t *testing.T) {
	tt := newTester(t)

	var items []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTreeItem {
			items = append(items, a.Name)
		}
	}
	want := []string{"Chats", "Agents", "Pages", "Library", "Settings"}
	if !slices.Equal(items, want) {
		t.Fatalf("sidebar items %q, want %q", items, want)
	}
	if _, ok := tt.AccessByRole(ui.RoleTreeItem, "Browser"); ok {
		t.Errorf("Browser sidebar item still shown; texts %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "Address"); ok {
		t.Errorf("an address field shows outside a conversation's working panel; texts %q", tt.Texts())
	}
	if tt.HasExactText("Browser placeholder") {
		t.Errorf("Browser placeholder shown; texts %q", tt.Texts())
	}
}

// TestShellWorkingPanelBrowserTab checks the working panel's tab strip: the
// Overview tab as F-099 built it and the Browser tab (Globe icon, label
// "Browser"); switching tabs shows that tab's content — the Browser tab's
// toolbar (Back, Forward, Reload, the address field and Open in system
// browser) and, before any page is opened, its empty state "Start browsing"
// over "Enter an address or search above to open a page" — and the panel
// still opens and closes as before.
func TestShellWorkingPanelBrowserTab(t *testing.T) {
	f := newBrowserFixture(t, nil)
	f.openPanel(t)

	if _, ok := f.tt.AccessByRole(ui.RoleTabList, "Working panel tabs"); !ok {
		t.Fatalf("working panel tab strip missing; texts %q", f.tt.Texts())
	}
	overview, ok := f.tt.AccessByRole(ui.RoleTab, "Overview")
	if !ok {
		t.Fatalf("Overview tab missing; texts %q", f.tt.Texts())
	}
	browser, ok := f.tt.AccessByRole(ui.RoleTab, "Browser")
	if !ok {
		t.Fatalf("Browser tab missing; texts %q", f.tt.Texts())
	}
	if !overview.Selected || browser.Selected {
		t.Errorf("tabs selected = Overview:%v Browser:%v, want Overview selected first", overview.Selected, browser.Selected)
	}
	if overview.Bounds.X >= browser.Bounds.X {
		t.Errorf("Overview tab at x=%.1f is not left of the Browser tab at x=%.1f", overview.Bounds.X, browser.Bounds.X)
	}

	// The Overview tab shows F-099's Overview content as before.
	if _, ok := f.tt.AccessByRole(ui.RoleHeading, "Overview"); !ok {
		t.Errorf("Overview heading missing; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Ready to work") {
		t.Errorf("Overview empty state title missing; texts %q", f.tt.Texts())
	}

	// Switching to the Browser tab shows its toolbar and empty state.
	clickPanelTab(t, f.tt, "Browser")
	if tab, ok := f.tt.AccessByRole(ui.RoleTab, "Browser"); !ok || !tab.Selected {
		t.Errorf("Browser tab not selected after its click; texts %q", f.tt.Texts())
	}
	if tab, _ := f.tt.AccessByRole(ui.RoleTab, "Overview"); tab.Selected {
		t.Errorf("Overview tab still selected after the Browser tab's click")
	}
	if f.tt.HasExactText("Ready to work") {
		t.Errorf("Overview content still shown on the Browser tab; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Start browsing") {
		t.Errorf("browser empty state title missing; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Enter an address or search above to open a page") {
		t.Errorf("browser empty state description missing; texts %q", f.tt.Texts())
	}
	for _, name := range []string{"Back", "Forward", "Reload", "Open in system browser"} {
		if _, ok := findPanelButton(f.tt, name); !ok {
			t.Errorf("browser %q control missing; texts %q", name, f.tt.Texts())
		}
	}
	addr, ok := f.tt.AccessByRole(ui.RoleTextField, "Address")
	if !ok {
		t.Fatalf("Address field missing; texts %q", f.tt.Texts())
	}
	if addr.Placeholder != "Search or enter address" {
		t.Errorf("address placeholder = %q, want %q", addr.Placeholder, "Search or enter address")
	}

	// Switching back to Overview shows its content again and hides the
	// browser controls.
	clickPanelTab(t, f.tt, "Overview")
	if _, ok := f.tt.AccessByRole(ui.RoleHeading, "Overview"); !ok {
		t.Errorf("Overview heading missing after switching back; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Ready to work") {
		t.Errorf("Overview empty state missing after switching back; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Start browsing") {
		t.Errorf("browser empty state still shown on the Overview tab; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Address"); ok {
		t.Errorf("Address field shown on the Overview tab")
	}

	// The panel's close control collapses it and the Working panel button
	// opens it again.
	if err := f.tt.Click("Close panel"); err != nil {
		t.Fatalf("click Close panel: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleRegion, "Overview"); ok {
		t.Errorf("working panel still shown after its close control; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Working panel"); err != nil {
		t.Fatalf("click Working panel: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleTabList, "Working panel tabs"); !ok {
		t.Errorf("working panel missing after the Working panel button; texts %q", f.tt.Texts())
	}

	// The header's Overview toggle shows the Overview tab when it opens the
	// panel, even after the Browser tab was the panel's last tab.
	clickPanelTab(t, f.tt, "Browser")
	if err := f.tt.Click("Overview"); err != nil {
		t.Fatalf("click Overview toggle: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleRegion, "Overview"); ok {
		t.Errorf("working panel still shown after the Overview toggle's close")
	}
	if err := f.tt.Click("Overview"); err != nil {
		t.Fatalf("click Overview toggle again: %v", err)
	}
	f.tt.Frame()
	if tab, ok := f.tt.AccessByRole(ui.RoleTab, "Overview"); !ok || !tab.Selected {
		t.Errorf("Overview tab not selected after the Overview toggle opened the panel; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Ready to work") {
		t.Errorf("Overview content missing after the Overview toggle opened the panel; texts %q", f.tt.Texts())
	}
	if f.created != 1 {
		t.Errorf("browser factory called %d times, want 1 (one web view for the window)", f.created)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellBrowserAddressLoad checks the Browser tab's address field: Enter
// loads the normalised address on the window's browser page, the field shows
// the page's URL, the empty state gives way to the page's web view, and
// while the page loads Reload reads "Stop loading" and stops the load.
func TestShellBrowserAddressLoad(t *testing.T) {
	f := newBrowserFixture(t, nil)
	f.openPanel(t)
	clickPanelTab(t, f.tt, "Browser")

	if f.page == nil || f.view == nil {
		t.Fatalf("browser fixture has no page or view")
	}
	if got := f.tt.WebViewAt(browserBodyPoint(t, f.tt)); got != nil {
		t.Errorf("WebViewAt = %v before any page is opened, want none", got)
	}

	f.enterAddress(t, "example.com")
	if !slices.Equal(f.page.loads, []string{"https://example.com"}) {
		t.Errorf("LoadURL calls = %q, want [https://example.com]", f.page.loads)
	}
	if got := f.address(t); got != "https://example.com" {
		t.Errorf("address field = %q, want https://example.com", got)
	}
	if f.tt.HasExactText("Start browsing") {
		t.Errorf("empty state still shown after loading a page; texts %q", f.tt.Texts())
	}
	if got := f.tt.WebViewAt(browserBodyPoint(t, f.tt)); got != f.view {
		t.Errorf("WebViewAt = %v, want the window's web view", got)
	}

	// The page is loading: the reload control reads "Stop loading" and
	// stops the load.
	if _, ok := findPanelButton(f.tt, "Stop loading"); !ok {
		t.Errorf("Stop loading control missing while the page loads; texts %q", f.tt.Texts())
	}
	if _, ok := findPanelButton(f.tt, "Reload"); ok {
		t.Errorf("Reload control shown while the page loads")
	}
	clickPanelButton(t, f.tt, "Stop loading")
	if f.page.stops != 1 {
		t.Errorf("Stop calls = %d, want 1", f.page.stops)
	}
	if _, ok := findPanelButton(f.tt, "Reload"); !ok {
		t.Errorf("Reload control missing after stopping the load; texts %q", f.tt.Texts())
	}
	if f.created != 1 {
		t.Errorf("browser factory called %d times, want 1 (one web view for the window)", f.created)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellBrowserEmptyAddressDoesNothing checks that Enter on an empty or
// blank address does nothing: the page's LoadURL is not called and the
// empty state stays.
func TestShellBrowserEmptyAddressDoesNothing(t *testing.T) {
	f := newBrowserFixture(t, nil)
	f.openPanel(t)
	clickPanelTab(t, f.tt, "Browser")

	if err := f.tt.Click("Address"); err != nil {
		t.Fatalf("focus Address: %v", err)
	}
	f.tt.Key(0, ui.KeyEnter)
	f.tt.Frame()
	if len(f.page.loads) != 0 {
		t.Errorf("empty address called LoadURL %q, want nothing", f.page.loads)
	}

	f.typeAddress(t, "   ")
	f.tt.Key(0, ui.KeyEnter)
	f.tt.Frame()
	if len(f.page.loads) != 0 {
		t.Errorf("blank address called LoadURL %q, want nothing", f.page.loads)
	}
	if !f.tt.HasExactText("Start browsing") {
		t.Errorf("empty state gone after an empty address; texts %q", f.tt.Texts())
	}
}

// TestShellBrowserToolbarControls checks the toolbar controls: Back and
// Forward are disabled with no history and walk it once pages were loaded,
// Reload reloads the current URL, and a navigation the page makes on its own
// updates the address field and history.
func TestShellBrowserToolbarControls(t *testing.T) {
	f := newBrowserFixture(t, nil)
	f.openPanel(t)
	clickPanelTab(t, f.tt, "Browser")

	if b := panelButton(t, f.tt, "Back"); !b.Disabled {
		t.Errorf("Back enabled with no history")
	}
	if b := panelButton(t, f.tt, "Forward"); !b.Disabled {
		t.Errorf("Forward enabled with no history")
	}
	if b := panelButton(t, f.tt, "Reload"); b.Disabled {
		t.Errorf("Reload disabled with an attached page")
	}
	if b := panelButton(t, f.tt, browserOpenExternalLabel); !b.Disabled {
		t.Errorf("Open in system browser enabled before any page is opened")
	}

	f.enterAddress(t, "a.test")
	f.page.finishLoad()
	f.tt.Frame()
	f.enterAddress(t, "b.test")
	f.page.finishLoad()
	f.tt.Frame()
	if got := f.address(t); got != "https://b.test" {
		t.Fatalf("address field = %q after loading A then B, want https://b.test", got)
	}
	if b := panelButton(t, f.tt, "Forward"); !b.Disabled {
		t.Errorf("Forward enabled at the newest history entry")
	}

	clickPanelButton(t, f.tt, "Back")
	f.page.finishLoad()
	f.tt.Frame()
	if got := f.address(t); got != "https://a.test" {
		t.Errorf("address field after Back = %q, want https://a.test", got)
	}
	if b := panelButton(t, f.tt, "Forward"); b.Disabled {
		t.Errorf("Forward disabled after going back")
	}
	if got := f.page.URL(); got != "https://a.test" {
		t.Errorf("page URL after Back = %q, want https://a.test", got)
	}
	clickPanelButton(t, f.tt, "Forward")
	f.page.finishLoad()
	f.tt.Frame()
	if got := f.address(t); got != "https://b.test" {
		t.Errorf("address field after Forward = %q, want https://b.test", got)
	}
	if got := f.page.URL(); got != "https://b.test" {
		t.Errorf("page URL after Forward = %q, want https://b.test", got)
	}
	if b := panelButton(t, f.tt, "Forward"); !b.Disabled {
		t.Errorf("Forward enabled again at the newest history entry")
	}

	clickPanelButton(t, f.tt, "Reload")
	if f.page.reloads != 1 {
		t.Errorf("Reload calls = %d, want 1", f.page.reloads)
	}
	if !slices.Equal(f.page.reloaded, []string{"https://b.test"}) {
		t.Errorf("Reload requested %q, want https://b.test", f.page.reloaded)
	}
	if _, ok := findPanelButton(f.tt, "Stop loading"); !ok {
		t.Errorf("Stop loading missing while Reload loads the page; texts %q", f.tt.Texts())
	}
	f.page.finishLoad()
	f.tt.Frame()
	if _, ok := findPanelButton(f.tt, "Reload"); !ok {
		t.Errorf("Reload missing after the load finished; texts %q", f.tt.Texts())
	}

	// The page follows a link on its own: the address field follows it and
	// Back returns to the URL before the link.
	f.page.navigate("https://b.test/next")
	f.tt.Frame()
	if got := f.address(t); got != "https://b.test/next" {
		t.Errorf("address field after the page navigated = %q, want https://b.test/next", got)
	}
	clickPanelButton(t, f.tt, "Back")
	if got := f.address(t); got != "https://b.test" {
		t.Errorf("address field after Back from a link = %q, want https://b.test", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellBrowserRedirectReplacesHistoryEntry checks that a redirect lands
// on the redirected URL as the history entry: the address shows where it
// landed and Back has nowhere to go, as a browser replaces the URL asked for
// with the one it redirected to.
func TestShellBrowserRedirectReplacesHistoryEntry(t *testing.T) {
	f := newBrowserFixture(t, nil)
	f.page.redirect = map[string]string{"https://example.com": "https://example.com/home"}
	f.openPanel(t)
	clickPanelTab(t, f.tt, "Browser")

	f.enterAddress(t, "example.com")
	if got := f.address(t); got != "https://example.com/home" {
		t.Errorf("address field = %q after a redirect, want https://example.com/home", got)
	}
	if b := panelButton(t, f.tt, "Back"); !b.Disabled {
		t.Errorf("Back enabled after a redirect replaced the entry asked for")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellBrowserOpenInSystemBrowser checks the toolbar's Open in system
// browser control: it hands the page's current URL to the system browser
// through SetOpenExternal.
func TestShellBrowserOpenInSystemBrowser(t *testing.T) {
	f := newBrowserFixture(t, nil)
	var opened []string
	f.sh.SetOpenExternal(func(u string) error {
		opened = append(opened, u)
		return nil
	})
	f.openPanel(t)
	clickPanelTab(t, f.tt, "Browser")

	f.enterAddress(t, "example.com/page")
	f.page.finishLoad()
	f.tt.Frame()
	clickPanelButton(t, f.tt, browserOpenExternalLabel)
	if !slices.Equal(opened, []string{"https://example.com/page"}) {
		t.Errorf("opened in the system browser = %q, want [https://example.com/page]", opened)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellBrowserPerConversationRetention checks that each conversation
// keeps its own browser page while the window has one web view: switching
// conversations restores that conversation's page and address, a
// conversation with no page shows the empty state, closing and reopening the
// panel keeps the conversation's page and address, and a new conversation
// starts empty.
func TestShellBrowserPerConversationRetention(t *testing.T) {
	f := newBrowserFixture(t, nil)
	f.openPanel(t)
	clickPanelTab(t, f.tt, "Browser")

	f.enterAddress(t, "first.example")
	f.page.finishLoad()
	f.tt.Frame()
	if got := f.address(t); got != "https://first.example" {
		t.Fatalf("address field = %q, want https://first.example", got)
	}
	if got := f.tt.WebViewAt(browserBodyPoint(t, f.tt)); got != f.view {
		t.Fatalf("WebViewAt = %v, want the window's web view", got)
	}

	// Switching to the second conversation keeps the Browser tab shown and
	// starts that conversation empty: no page of its own yet.
	if err := f.tt.Click("Second chat"); err != nil {
		t.Fatalf("click Second chat: %v", err)
	}
	eventually(t, f.tt, "the second conversation's messages", func() bool {
		return f.tt.HasExactText("Other answer")
	})
	if tab, ok := f.tt.AccessByRole(ui.RoleTab, "Browser"); !ok || !tab.Selected {
		t.Errorf("Browser tab not selected after switching conversations; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Start browsing") {
		t.Errorf("second conversation's browser is not empty; texts %q", f.tt.Texts())
	}
	if got := f.address(t); got != "" {
		t.Errorf("second conversation's address field = %q, want empty", got)
	}
	if got := f.tt.WebViewAt(browserBodyPoint(t, f.tt)); got != nil {
		t.Errorf("WebViewAt = %v in the empty second conversation, want none", got)
	}

	// Loading a page in the second conversation shows it in the window's
	// one web view.
	before := len(f.page.loads)
	f.enterAddress(t, "second.example")
	f.page.finishLoad()
	f.tt.Frame()
	if got := f.address(t); got != "https://second.example" {
		t.Errorf("second conversation's address field = %q, want https://second.example", got)
	}
	if got := f.tt.WebViewAt(browserBodyPoint(t, f.tt)); got != f.view {
		t.Errorf("WebViewAt = %v, want the window's web view", got)
	}
	if len(f.page.loads) != before+1 || f.page.loads[before] != "https://second.example" {
		t.Errorf("LoadURL calls = %q, want https://second.example after %q", f.page.loads, f.page.loads[:before])
	}

	// Switching back restores the first conversation's page and address by
	// loading its saved URL in the window's web view.
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the first conversation's messages", func() bool {
		return f.tt.HasExactText("Old answer")
	})
	if got := f.address(t); got != "https://first.example" {
		t.Errorf("first conversation's address field = %q, want https://first.example", got)
	}
	if got := f.tt.WebViewAt(browserBodyPoint(t, f.tt)); got != f.view {
		t.Errorf("WebViewAt = %v, want the window's web view", got)
	}
	if f.page.URL() != "https://first.example" {
		t.Errorf("page URL = %q after returning to the first conversation, want https://first.example", f.page.URL())
	}

	// And the second conversation still shows its own page.
	if err := f.tt.Click("Second chat"); err != nil {
		t.Fatalf("click Second chat again: %v", err)
	}
	eventually(t, f.tt, "the second conversation's messages", func() bool {
		return f.tt.HasExactText("Other answer")
	})
	if got := f.address(t); got != "https://second.example" {
		t.Errorf("second conversation's address field = %q, want https://second.example", got)
	}
	if f.page.URL() != "https://second.example" {
		t.Errorf("page URL = %q after returning to the second conversation, want https://second.example", f.page.URL())
	}

	// Closing and reopening the panel keeps the conversation's page, address
	// and the window's one web view; the page is already showing, so it is
	// not loaded again.
	loads := len(f.page.loads)
	clickPanelButton(t, f.tt, "Close panel")
	if _, ok := f.tt.AccessByRole(ui.RoleRegion, "Browser"); ok {
		t.Errorf("working panel still shown after its close control")
	}
	if err := f.tt.Click("Working panel"); err != nil {
		t.Fatalf("click Working panel: %v", err)
	}
	f.tt.Frame()
	if tab, ok := f.tt.AccessByRole(ui.RoleTab, "Browser"); !ok || !tab.Selected {
		t.Errorf("Browser tab not selected after reopening the panel; texts %q", f.tt.Texts())
	}
	if got := f.address(t); got != "https://second.example" {
		t.Errorf("address field = %q after reopening the panel, want https://second.example", got)
	}
	if got := f.tt.WebViewAt(browserBodyPoint(t, f.tt)); got != f.view {
		t.Errorf("WebViewAt = %v after reopening the panel, want the window's web view", got)
	}
	if len(f.page.loads) != loads {
		t.Errorf("LoadURL calls = %q after reopening the panel, want no new load", f.page.loads[loads:])
	}

	// A new conversation starts empty, with no page loaded for it.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	if !f.tt.HasExactText("Start browsing") {
		t.Errorf("new conversation's browser is not empty; texts %q", f.tt.Texts())
	}
	if got := f.address(t); got != "" {
		t.Errorf("new conversation's address field = %q, want empty", got)
	}
	if got := f.tt.WebViewAt(browserBodyPoint(t, f.tt)); got != nil {
		t.Errorf("WebViewAt = %v in a new conversation, want none", got)
	}
	if len(f.page.loads) != loads {
		t.Errorf("LoadURL calls = %q for a new conversation, want no load", f.page.loads[loads:])
	}

	// Every conversation used the window's one browser page: its web view
	// is made once.
	if f.created != 1 {
		t.Errorf("browser factory called %d times, want 1 (one web view for the window)", f.created)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
