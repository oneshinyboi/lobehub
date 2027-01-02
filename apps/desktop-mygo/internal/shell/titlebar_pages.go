package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// PinnedPagesFileName is the pinned pages file's name in the app's user data
// directory, the directory holding config.json beside drafts.json.
const PinnedPagesFileName = "pinned-pages.json"

// The RecentlyViewed popover's limits, as LobeHub's recentPages store keeps
// them: the recent list holds 20 pages and the pinned list 10.
const (
	recentPagesLimit = 20
	pinnedPagesLimit = 10
)

// The RecentlyViewed popover's size, as LobeHub's styles size it: a 260 DIP
// wide panel, at most 320 DIPs high, scrolling past that. A page row is 30
// DIPs high with 3 DIPs of padding above and below and 8 either side.
const (
	clockPanelWidth     = 260
	clockPanelMaxHeight = 320
	clockRowHeight      = 30
	clockRowPaddingY    = 3
	clockRowPaddingX    = 8
	clockRowInnerHeight = clockRowHeight - 2*clockRowPaddingY
)

// The RecentlyViewed popover's wording, as LobeHub's electron locale has it:
// the Pinned and Recent pages section titles (drawn capitalized as LobeHub's
// styles capitalize them), the empty line, and the Pin and Unpin page
// actions.
const (
	clockPinnedTitle  = "Pinned"
	clockRecentTitle  = "Recent Pages"
	clockNoPagesLabel = "No pages yet"
	clockPinLabel     = "Pin"
	clockUnpinLabel   = "Unpin"
)

var (
	// clockPanel is the RecentlyViewed popover's panel: 260 DIPs wide, at
	// most 320 DIPs high and scrolling past that, 4 DIPs of padding with
	// nothing between its rows.
	clockPanel = s.Of(
		s.Width(clockPanelWidth),
		s.MaxHeight(clockPanelMaxHeight),
		s.Overflow(s.Scroll),
		s.Gap(0),
		s.Padding(4),
		s.Align(s.Stretch),
	)
	// clockSectionTitle is a section's title — Pinned or Recent Pages: 11 px
	// medium in the muted colour, letter-spaced, padded 4 by 8 DIPs.
	clockSectionTitle = s.Of(
		s.FontSize(11),
		s.FontWeight(s.Medium),
		s.LetterSpacing(0.5),
		s.TextColor(s.Palette.TextMuted),
		s.Padding(4, 8),
	)
	// clockEmpty is the popover's empty state: "No pages yet", centred, 12 px
	// in the muted colour, padded as LobeHub's empty line is.
	clockEmpty = s.Of(
		s.FontSize(12),
		s.TextAlign(s.Center),
		s.TextColor(s.Palette.TextMuted),
		s.Padding(12, 16),
	)
	// clockDivider is the 1 DIP line between the Pinned and the Recent pages
	// sections, 4 DIPs clear above and below, in the border colour.
	clockDivider = s.Of(
		s.Height(1),
		s.Width(s.Fill),
		s.Background(s.Palette.Border),
		s.MarginTop(4),
		s.MarginBottom(4),
	)
	// clockRow is one page row of the popover: 30 DIPs high with 3 by 8 DIPs
	// of padding and 8 DIPs between its parts, rounded 6 DIPs, on the hover
	// surface while hovered.
	clockRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Height(clockRowHeight),
		s.Padding(clockRowPaddingY, clockRowPaddingX),
		s.Radius(6),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// clockRowActive is the row of the page the window shows now: on the
	// surface, as LobeHub's itemActive fills the current page's row.
	clockRowActive = s.Of(
		s.Background(s.Palette.Surface),
	)
	// clockRowOpen is the row's page button: its leading icon and its title,
	// filling the row beside the pin action.
	clockRowOpen = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Height(clockRowInnerHeight),
		s.Grow(1),
		s.MinWidth(0),
		s.Cursor(s.CursorPointer),
	)
	// clockRowTitle is a page row's title: 12 px in the text colour, one
	// line, cut short with an ellipsis where it does not fit.
	clockRowTitle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.Text),
		s.Grow(1),
		s.MinWidth(0),
		s.SingleLine(true),
	)
	// clockRowAction is the row's Pin or Unpin button at the row's end: a 24
	// DIP square hidden until the row is hovered, where the row's group shows
	// it in the text colour, as LobeHub's actionIcon is.
	clockRowAction = s.Of(
		s.Width(24),
		s.Height(24),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted),
		s.Opacity(0),
		s.GroupHover(s.Opacity(1), s.TextColor(s.Palette.Text)),
		s.Hover(s.Background(s.Palette.SurfacePressed)),
	)
)

// titlebarRoute is a page's place in the window — the route a title bar page
// stands for, field for field as the shell's viewState names them, exported
// so the pinned pages file can carry it.
type titlebarRoute struct {
	Section  string `json:"section,omitempty"`
	Agent    string `json:"agent,omitempty"`
	Topic    string `json:"topic,omitempty"`
	Docs     string `json:"docs,omitempty"`
	DocsItem string `json:"docsItem,omitempty"`
	Settings string `json:"settings,omitempty"`
}

// routeOf returns v as the route a title bar page stores.
func routeOf(v viewState) titlebarRoute {
	return titlebarRoute{
		Section: v.section, Agent: v.agent, Topic: v.topic,
		Docs: v.docs, DocsItem: v.docsItem, Settings: v.settings,
	}
}

// view returns the route as the shell's view.
func (r titlebarRoute) view() viewState {
	return viewState{
		section: r.Section, agent: r.Agent, topic: r.Topic,
		docs: r.Docs, docsItem: r.DocsItem, settings: r.Settings,
	}
}

// key returns a stable string for the route, for element keys.
func (r titlebarRoute) key() string {
	return r.Section + "/" + r.Agent + "/" + r.Topic + "/" + r.Docs + "/" + r.DocsItem + "/" + r.Settings
}

// titlebarPage is one page of the title bar's RecentlyViewed popover: a route
// the window has shown (Recent pages) or one the user pinned (Pinned), with
// the title it last showed, the fallback while its route's data is not
// loaded.
type titlebarPage struct {
	Route titlebarRoute `json:"route"`
	Title string        `json:"title"`
}

// PinnedPagesPath returns the pinned-pages.json file beside configPath, in
// the app's user data directory — beside drafts.json. An empty configPath has
// no pinned pages file.
func PinnedPagesPath(configPath string) string {
	if configPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(configPath), PinnedPagesFileName)
}

// initTitlebarPages sets up the title bar's RecentlyViewed state: the Clock
// popover's open signal, its Recent pages and Pinned lists, and the pinned
// pages read from pinned-pages.json in the user data directory holding svc's
// config.json (in memory only with no config path).
func (sh *Shell) initTitlebarPages(svc *auth.Service) {
	sh.clockOpen = ui.NewSignal(false)
	sh.clockRecent = ui.NewSignalFunc([]titlebarPage{}, nil)
	sh.clockPinned = ui.NewSignalFunc([]titlebarPage{}, nil)
	if svc != nil {
		sh.pinnedPath = PinnedPagesPath(svc.ConfigPath())
	}
	sh.loadPinnedPages()
}

// loadPinnedPages reads pinned-pages.json: a missing, unreadable or invalid
// file leaves the Pinned list empty, and the list keeps its first
// pinnedPagesLimit pages.
func (sh *Shell) loadPinnedPages() {
	if sh.pinnedPath == "" || sh.clockPinned == nil {
		return
	}
	data, err := os.ReadFile(sh.pinnedPath)
	if err != nil {
		return
	}
	var stored []titlebarPage
	if err := json.Unmarshal(data, &stored); err != nil {
		return
	}
	kept := make([]titlebarPage, 0, len(stored))
	for _, page := range stored {
		if page.Route.Section == "" || slices.ContainsFunc(kept, func(p titlebarPage) bool { return p.Route == page.Route }) {
			continue
		}
		kept = append(kept, page)
		if len(kept) == pinnedPagesLimit {
			break
		}
	}
	sh.clockPinned.Set(kept)
}

// savePinnedPages writes the Pinned list to pinned-pages.json, as the other
// user data files are written; a failure keeps the list in memory as it is.
func (sh *Shell) savePinnedPages(pages []titlebarPage) {
	if sh.pinnedPath == "" {
		return
	}
	data, err := json.MarshalIndent(pages, "", "  ")
	if err != nil {
		return
	}
	_ = writeUserDataFile(sh.pinnedPath, append(data, '\n'))
}

// toggleClock opens or closes the Clock button's RecentlyViewed popover.
func (sh *Shell) toggleClock() {
	if sh.clockOpen == nil {
		return
	}
	sh.clockOpen.Set(!sh.clockOpen.Peek())
}

// recordRecentPage records v as a page of the Clock popover's Recent pages,
// as LobeHub's useNavigationHistory records each location: the page comes to
// the front of the list, the list is deduplicated by its route and cut to
// recentPagesLimit, and a pinned page is not listed among the recent ones
// (its cached title follows instead).
func (sh *Shell) recordRecentPage(v viewState) {
	if sh.clockRecent == nil || sh.clockPinned == nil {
		return
	}
	route := routeOf(v)
	pinned := sh.clockPinned.Peek()
	for i := range pinned {
		if pinned[i].Route != route {
			continue
		}
		if title := sh.tabTitleFor(v, pinned[i].Title); title != pinned[i].Title {
			updated := slices.Clone(pinned)
			updated[i].Title = title
			sh.clockPinned.Set(updated)
			sh.savePinnedPages(updated)
		}
		return
	}
	recent := sh.clockRecent.Peek()
	cached := ""
	for _, page := range recent {
		if page.Route == route {
			cached = page.Title
			break
		}
	}
	next := make([]titlebarPage, 0, len(recent)+1)
	next = append(next, titlebarPage{Route: route, Title: sh.tabTitleFor(v, cached)})
	for _, page := range recent {
		if page.Route == route {
			continue
		}
		next = append(next, page)
	}
	if len(next) > recentPagesLimit {
		next = next[:recentPagesLimit]
	}
	sh.clockRecent.Set(next)
}

// syncClockTitles refreshes the cached titles of the Clock popover's pages
// from the loaded data, as syncTabTitles refreshes the tabs' titles, so a
// pinned page's fallback title follows a rename. Pages whose title did not
// change are left alone.
func (sh *Shell) syncClockTitles() {
	if sh.clockRecent == nil || sh.clockPinned == nil {
		return
	}
	refresh := func(pages []titlebarPage, save bool) []titlebarPage {
		changed := false
		updated := slices.Clone(pages)
		for i := range updated {
			if title := sh.tabTitleFor(updated[i].Route.view(), updated[i].Title); title != updated[i].Title {
				updated[i].Title = title
				changed = true
			}
		}
		if !changed {
			return pages
		}
		if save {
			sh.savePinnedPages(updated)
		}
		return updated
	}
	if pinned := refresh(sh.clockPinned.Peek(), true); len(pinned) > 0 || len(sh.clockPinned.Peek()) > 0 {
		if !slices.Equal(pinned, sh.clockPinned.Peek()) {
			sh.clockPinned.Set(pinned)
		}
	}
	if recent := refresh(sh.clockRecent.Peek(), false); !slices.Equal(recent, sh.clockRecent.Peek()) {
		sh.clockRecent.Set(recent)
	}
}

// pinPage pins page on the Clock popover's Pinned list: the page leaves the
// Recent pages, joins the end of the Pinned list while it has room
// (pinnedPagesLimit) and the list is written to pinned-pages.json.
func (sh *Shell) pinPage(page titlebarPage) {
	if sh.clockPinned == nil || sh.clockRecent == nil {
		return
	}
	pinned := sh.clockPinned.Peek()
	if len(pinned) >= pinnedPagesLimit || slices.ContainsFunc(pinned, func(p titlebarPage) bool { return p.Route == page.Route }) {
		return
	}
	nextPinned := append(slices.Clone(pinned), page)
	sh.clockPinned.Set(nextPinned)
	sh.savePinnedPages(nextPinned)
	sh.removeRecentRoute(page.Route)
}

// unpinPage unpins a page: it leaves the Pinned list, comes to the front of
// the Recent pages and pinned-pages.json is written without it.
func (sh *Shell) unpinPage(route titlebarRoute) {
	if sh.clockPinned == nil || sh.clockRecent == nil {
		return
	}
	pinned := sh.clockPinned.Peek()
	at := slices.IndexFunc(pinned, func(p titlebarPage) bool { return p.Route == route })
	if at < 0 {
		return
	}
	page := pinned[at]
	nextPinned := slices.Delete(slices.Clone(pinned), at, at+1)
	sh.clockPinned.Set(nextPinned)
	sh.savePinnedPages(nextPinned)
	recent := sh.clockRecent.Peek()
	next := append([]titlebarPage{page}, slices.DeleteFunc(slices.Clone(recent), func(p titlebarPage) bool {
		return p.Route == route
	})...)
	if len(next) > recentPagesLimit {
		next = next[:recentPagesLimit]
	}
	sh.clockRecent.Set(next)
}

// removeRecentRoute drops route from the Recent pages list.
func (sh *Shell) removeRecentRoute(route titlebarRoute) {
	if sh.clockRecent == nil {
		return
	}
	recent := sh.clockRecent.Peek()
	next := slices.DeleteFunc(slices.Clone(recent), func(p titlebarPage) bool { return p.Route == route })
	if len(next) != len(recent) {
		sh.clockRecent.Set(next)
	}
}

// openClockPage shows the page a Clock popover row names: the popover closes
// and the page's route is applied to the window.
func (sh *Shell) openClockPage(page titlebarPage) {
	if sh.clockOpen != nil {
		sh.clockOpen.Set(false)
	}
	sh.restoreView(page.Route.view())
}

// clockPagesEmpty reports whether the Clock popover has no pages at all: no
// pinned and no recent page.
func (sh *Shell) clockPagesEmpty() bool {
	if sh.clockRecent == nil || sh.clockPinned == nil {
		return true
	}
	return len(sh.clockPinned.Get()) == 0 && len(sh.clockRecent.Get()) == 0
}

// clockPanelView fills the Clock button's RecentlyViewed popover, as
// LobeHub's RecentlyViewed does: the Pinned section while any page is
// pinned, a divider while both sections show, and the Recent pages section
// while it holds any page — or, with no pages at all, the "No pages yet"
// line.
func (sh *Shell) clockPanelView() {
	if sh.clockRecent == nil || sh.clockPinned == nil {
		return
	}
	ui.Show(sh.clockPagesEmpty, func() {
		ui.Text(clockNoPagesLabel).Key("clock-empty").Style(clockEmpty)
	})
	ui.Show(func() bool { return len(sh.clockPinned.Get()) > 0 }, func() {
		ui.Text(clockPinnedTitle).Key("clock-pinned-title").Style(clockSectionTitle)
		ui.For(func() []titlebarPage { return sh.clockPinned.Get() },
			func(p titlebarPage) string { return p.Route.key() },
			func(p titlebarPage) { sh.clockPageRow(p, true) })
	})
	ui.Show(func() bool {
		return len(sh.clockPinned.Get()) > 0 && len(sh.clockRecent.Get()) > 0
	}, func() {
		divider := ui.Box().Style(clockDivider).Key("clock-divider")
		divider.AccessHidden(true)
	})
	ui.Show(func() bool { return len(sh.clockRecent.Get()) > 0 }, func() {
		ui.Text(clockRecentTitle).Key("clock-recent-title").Style(clockSectionTitle)
		ui.For(func() []titlebarPage { return sh.clockRecent.Get() },
			func(p titlebarPage) string { return p.Route.key() },
			func(p titlebarPage) { sh.clockPageRow(p, false) })
	})
}

// clockPageRow is one page row of the Clock popover: the route's leading
// icon (the agent's avatar on an agent route, the screen's Lucide icon
// elsewhere), the page's title — its route's title when the data is loaded,
// else the cached one — and the Pin (on a recent page) or Unpin (on a pinned
// page) action, shown while the row is hovered. The row of the page the
// window shows now has the active surface. Clicking the page opens it;
// clicking the action pins or unpins it without leaving the window's view.
func (sh *Shell) clockPageRow(page titlebarPage, pinned bool) {
	route := page.Route
	row := ui.Row().
		Key("clock-row-"+route.key()).
		Group().
		Style(clockRow, s.When(func() bool { return routeOf(sh.currentView()) == route }, clockRowActive))
	row.Children(func() {
		open := ui.ButtonBase().
			Key("clock-page-" + route.key()).
			Label(func() string { return sh.clockPageTitle(page) }).
			Style(clockRowOpen).
			OnClick(func() { sh.openClockPage(page) })
		open.Children(func() {
			sh.clockPageLeading(page)
			ui.Text(func() string { return sh.clockPageTitle(page) }).Style(clockRowTitle)
		})
		label := clockPinLabel
		icon := pinIcon
		if pinned {
			label, icon = clockUnpinLabel, pinOffIcon
		}
		action := ui.ButtonBase().
			Key("clock-pin-" + route.key()).
			Label(label).
			Tooltip(label).
			Style(clockRowAction).
			OnClick(func() {
				if pinned {
					sh.unpinPage(route)
					return
				}
				sh.pinPage(titlebarPage{Route: route, Title: sh.clockPageTitle(page)})
			})
		action.Children(func() {
			ui.Icon(icon).Style(s.Width(14), s.Height(14))
		})
	})
}

// clockPageTitle returns the title a page row shows: its route's title from
// the loaded data, with the cached title as the fallback while the route's
// data is not loaded — the same resolution the window's tabs use.
func (sh *Shell) clockPageTitle(page titlebarPage) string {
	return sh.tabTitleFor(page.Route.view(), page.Title)
}

// clockPageLeading is a page row's leading visual, as LobeHub's TabMetaIcon
// draws it in the RecentlyViewed popover: the agent's 16 DIP avatar on an
// agent route, the screen's 16 DIP Lucide icon box elsewhere.
func (sh *Shell) clockPageLeading(page titlebarPage) {
	sh.chatTabLeading(page.Route.view())
}
