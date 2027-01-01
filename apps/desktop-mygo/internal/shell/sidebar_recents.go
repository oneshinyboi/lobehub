package shell

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/recent"
)

// LobeHub's Recents group texts and metrics, from the reference (see
// .loop/maps/F-110.md): the section's "Show" page-size menu, the More row,
// the loading and error states, the All recents drawer, and the Rename and
// Delete dialogs.
const (
	// recentsDrawerWidth is the All recents drawer's width, as LobeHub's
	// SideBarDrawer (280).
	recentsDrawerWidth = 280
	// recentsDrawerHeaderHeight is the drawer's header row height (45).
	recentsDrawerHeaderHeight = 45
	// recentsRowHeight is a recent row's height (36).
	recentsRowHeight = 36
	// recentsIconSize and recentsIconBox are a row's leading icon size and
	// its 28 DIP box.
	recentsIconSize = 16
	recentsIconBox  = 28
	// recentsSidebarSkeletonRows and recentsDrawerSkeletonRows are the
	// placeholder rows the sidebar (3) and the drawer (5) show while their
	// lists load.
	recentsSidebarSkeletonRows = 3
	recentsDrawerSkeletonRows  = 5
	// recentsCheckTimeout is how long a topic's file check waits before the
	// delete dialog opens with the files checkbox shown, as LobeHub's
	// TOPIC_FILE_CHECK_TIMEOUT_MS (500 ms).
	recentsCheckTimeout = 500 * time.Millisecond

	recentsShowLabel             = "Show"
	recentsFailedLabel           = "Failed to load"
	recentsRetryLabel            = "Retry"
	recentsMoreLabel             = "More"
	recentsSearchPlaceholder     = "Search recent..."
	recentsSearchEmptyLabel      = "No search results found"
	recentsRenameTitle           = "Rename"
	recentsCancelLabel           = "Cancel"
	recentsSaveLabel             = "Save"
	recentsDeleteTopicTitle      = "Delete this topic?"
	recentsDeleteTopicBody       = "You are about to delete this topic. It will be moved to the trash and can be restored within 30 days."
	recentsDeleteTopicFilesLabel = "Also delete images and files uploaded in this topic"
	recentsDeleteTopicAction     = "Delete topic"
	recentsDeleteDocumentTitle   = "Delete"
	recentsDeleteDocumentBody    = "You are about to delete this file. Once deleted, it cannot be recovered. Please confirm your action."
	recentsDeleteDocumentAction  = "Delete"
)

// recentsPageSizeOptions are the page sizes LobeHub's Recents "Show" menu
// offers.
var recentsPageSizeOptions = []int{5, 10, 15, 20}

// The Recents group's icons, from Lucide as the rest of the shell's are:
// MessageCircleText for a chat row, FileText for a page row (fileTextIcon),
// TriangleAlert for the load error and Search for the empty search result
// (searchIcon).
var (
	messageCircleTextIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3.086 17.509a2 2 0 0 0-.094-1.167 10 10 0 1 1 4.777 4.719 2 2 0 0 0-1.099-.092l-3.413.998a1 1 0 0 1-1.236-1.168z"/><path d="M8 12h9"/><path d="M8 16h5"/><path d="M8 8h7"/></svg>`))
	triangleAlertIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/></svg>`))
	// recentsIndicatorIcon is Lucide's filled play triangle: the 7 DIP
	// accordion indicator LobeHub's sidebar section headers show, pointing
	// right while the section is collapsed and turned down while it is open.
	recentsIndicatorIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1" stroke-linecap="round" stroke-linejoin="round"><path d="M5 5a2 2 0 0 1 3.008-1.728l11.997 6.998a2 2 0 0 1 .003 3.458l-12 7A2 2 0 0 1 5 19z"/></svg>`))
	// recentsRenameMenuIcon, recentsDeleteMenuIcon and recentsShowMenuIcon
	// are the row and section menus' icons: Lucide's pencil-line and trash-2,
	// and hash for Show.
	recentsRenameMenuIcon = newMenuIcon(pencilLineIcon)
	recentsDeleteMenuIcon = newMenuIcon(trashIcon)
	recentsShowMenuIcon   = newMenuIcon(hashIcon)
)

// newMenuIcon builds a template menu icon from an SVG, nil when the SVG
// cannot be drawn.
func newMenuIcon(svg *ui.SVG) *mygo.MenuIcon {
	icon, err := mygo.NewMenuIconSVG(svg, true)
	if err != nil {
		return nil
	}
	return icon
}

var (
	// recentsGroup is the Recents section: its header row and its list.
	recentsGroup = s.Of(s.Gap(2), s.Align(s.Stretch))
	// recentsHeaderRow is the section header: the collapse trigger filling
	// the row and the ⋯ menu button.
	recentsHeaderRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(2),
		s.Padding(0, 2, 0, 0),
	)
	// recentsHeaderTrigger is the header's clickable title: the "Recents"
	// label at the sidebar's left inset, with the validating spinner and the
	// collapse indicator inline after it, as LobeHub and the sidebar's own
	// Agents heading left-align their titles.
	recentsHeaderTrigger = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Gap(4),
		s.Grow(1),
		s.Padding(4, 8, 4, 8),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// recentsHeaderTitle is the section title, as LobeHub's section label
	// (12 px, weight 500, muted).
	recentsHeaderTitle = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
	)
	// recentsIconButton is a small 24 DIP icon button of the section header,
	// a row's action or the drawer's close control.
	recentsIconButton = s.Of(
		s.Width(24),
		s.Height(24),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// recentsList is the section's rows column, as the sidebar's groups.
	recentsList = s.Of(
		s.Gap(1),
		s.Align(s.Stretch),
	)
	// recentsRow is one recent row: the icon, the title and the action
	// button at the end, 36 DIP high with a rounded hover surface, as
	// LobeHub's NavItem row.
	recentsRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(2),
		s.Height(recentsRowHeight),
		s.Padding(0, 4),
		s.Radius(8),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// recentsRowOpen is the row's open button: the icon box and the title,
	// filling the row beside the action button.
	recentsRowOpen = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Grow(1),
		s.MinWidth(0),
		s.Height(recentsRowHeight),
		s.Cursor(s.CursorPointer),
	)
	// recentsRowIconBox is the 28 DIP square holding a row's 16 DIP icon.
	recentsRowIconBox = s.Of(
		s.Width(recentsIconBox),
		s.Height(recentsIconBox),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	// recentsRowTitle is a row's title in LobeHub's text-secondary colour:
	// one line, cut with an ellipsis.
	recentsRowTitle = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.TextMuted),
		s.Grow(1),
		s.MinWidth(0),
		s.SingleLine(true),
	)
	// recentsRowAction is the row's ⋯ button at the row's end (24 DIP),
	// shown while the row is hovered.
	recentsRowAction = s.Of(
		s.Width(24),
		s.Height(24),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfacePressed)),
	)
	// recentsMoreRow is the More row under the sidebar rows: the ellipsis
	// and the "More" label on a row's hover surface.
	recentsMoreRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Height(recentsRowHeight),
		s.Padding(0, 6),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	recentsMoreLabelStyle = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.TextMuted),
		s.Grow(1),
		s.SingleLine(true),
	)
	// recentsSkeletonRow and its blocks are a loading row: the 28 DIP
	// square and the 14 DIP bar, as LobeHub's SkeletonList.
	recentsSkeletonList = s.Of(
		s.Gap(4),
		s.Align(s.Stretch),
		s.Padding(0, 4),
	)
	recentsSkeletonRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Height(recentsRowHeight),
	)
	recentsSkeletonBlock = s.Of(
		s.Width(recentsIconBox),
		s.Height(recentsIconBox),
		s.NoShrink(true),
		s.Radius(6),
		s.Background(s.Palette.SurfaceHover),
	)
	recentsSkeletonBar = s.Of(
		s.Height(14),
		s.Radius(6),
		s.Background(s.Palette.SurfaceHover),
	)
	// recentsErrorRow is the inline load failure: the warning icon, "Failed
	// to load" and a Retry button, as LobeHub's AsyncError inline variant.
	recentsErrorRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(6),
		s.Padding(8, 8),
	)
	recentsErrorText = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
		s.Grow(1),
	)
	// recentsDrawerPanel is the All recents drawer: a 280 DIP side panel at
	// the right edge of the sidebar, below the title bar, full height, with
	// the theme's background and border and a soft shadow to its right.
	recentsDrawerPanel = s.Of(
		s.Position(s.Absolute),
		s.Left(SidebarWidth),
		s.Top(TitleBarHeight),
		s.Bottom(0),
		s.Width(recentsDrawerWidth),
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Background(s.Palette.Background),
		s.BorderWidth(0, 1, 0, 1),
		s.BorderColor(s.Palette.Border),
		s.Shadow(s.BoxShadow{Y: 0, Blur: 8, Color: s.RGBA(0, 0, 0, 0.06)}),
	)
	// recentsDrawerHeader is the drawer's header: the "Recents" title and
	// the close button, 45 DIP high.
	recentsDrawerHeader = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(4),
		s.Height(recentsDrawerHeaderHeight),
		s.NoShrink(true),
		s.Padding(0, 6),
	)
	recentsDrawerTitle = s.Of(
		s.FontSize(14),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
		s.PaddingLeft(8),
	)
	recentsDrawerSearchRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Padding(0, 8, 8, 8),
		s.NoShrink(true),
	)
	recentsDrawerScroll = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Align(s.Stretch),
	)
	recentsDrawerList = s.Of(
		s.Gap(1),
		s.Align(s.Stretch),
		s.Padding(4, 4),
	)
	// recentsDrawerEmpty is the "No search results found" state: centred
	// search icon and description, 24 DIP block padding.
	recentsDrawerEmpty = s.Of(
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(8),
		s.Padding(24, 8),
	)
	recentsDrawerEmptyText = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)
	// The dialog styles: a 16 DIP bold title, a 14 DIP muted body, the row
	// of buttons at the end of the panel and the danger confirm button.
	recentsDialogTitle = s.Of(
		s.FontSize(16),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
	)
	recentsDialogBody = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.TextMuted),
	)
	recentsDialogButtons = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Justify(s.End),
		s.Padding(8, 0, 0, 0),
	)
	recentsDangerButton = s.Of(
		s.TextColor(s.Palette.Danger),
	)
)

// initRecents sets up the Recents group's state and its manager. It runs
// once, from initChat, with the shell's auth service.
func (sh *Shell) initRecents(svc *auth.Service) {
	sh.recents = recent.New(svc)
	sh.recentsItems = ui.NewSignalFunc[[]recent.Item](nil, nil)
	sh.recentsStatus = ui.NewSignal(recent.Idle)
	sh.recentsError = ui.NewSignal("")
	sh.recentsValidating = ui.NewSignal(false)
	sh.recentsPageSize = ui.NewSignal(recent.DefaultPageSize)
	sh.recentsCollapsed = ui.NewSignal(false)
	sh.recentsHoverRow = ui.NewSignal("")
	sh.recentsHoverHeader = ui.NewSignal(false)
	sh.recentsAllItems = ui.NewSignalFunc[[]recent.Item](nil, nil)
	sh.recentsAllStatus = ui.NewSignal(recent.Idle)
	sh.recentsAllError = ui.NewSignal("")
	sh.recentsAllValidating = ui.NewSignal(false)
	sh.recentsDrawerOpen = ui.NewSignal(false)
	sh.recentsDrawerQuery = ui.NewSignal("")
	sh.recentsRenameOpen = ui.NewSignal(false)
	sh.recentsRenameDraft = ui.NewSignal("")
	sh.recentsRenameSaving = ui.NewSignal(false)
	sh.recentsRenameErr = ui.NewSignal("")
	sh.recentsDeleteOpen = ui.NewSignal(false)
	sh.recentsDeleteHasFiles = ui.NewSignal(false)
	sh.recentsDeleteRemoveFiles = ui.NewSignal(true)
	sh.recentsDeleteSaving = ui.NewSignal(false)
	sh.recentsDeleteErr = ui.NewSignal("")
}

// resetRecentsState clears the Recents group's view state — the drawer, the
// search text, the collapsed state, the hovered row and the dialogs — as
// signing out does. The page size stays, as LobeHub's persisted status does.
func (sh *Shell) resetRecentsState() {
	sh.recentsDeleteSeq++
	if sh.recentsDrawerOpen != nil {
		sh.recentsDrawerOpen.Set(false)
	}
	if sh.recentsDrawerQuery != nil {
		sh.recentsDrawerQuery.Set("")
	}
	if sh.recentsCollapsed != nil {
		sh.recentsCollapsed.Set(false)
	}
	if sh.recentsHoverRow != nil {
		sh.recentsHoverRow.Set("")
	}
	if sh.recentsHoverHeader != nil {
		sh.recentsHoverHeader.Set(false)
	}
	if sh.recentsRenameOpen != nil {
		sh.recentsRenameOpen.Set(false)
	}
	if sh.recentsRenameDraft != nil {
		sh.recentsRenameDraft.Set("")
	}
	if sh.recentsRenameSaving != nil {
		sh.recentsRenameSaving.Set(false)
	}
	if sh.recentsRenameErr != nil {
		sh.recentsRenameErr.Set("")
	}
	sh.recentsRenameItem = recent.Item{}
	if sh.recentsDeleteOpen != nil {
		sh.recentsDeleteOpen.Set(false)
	}
	if sh.recentsDeleteHasFiles != nil {
		sh.recentsDeleteHasFiles.Set(false)
	}
	if sh.recentsDeleteRemoveFiles != nil {
		sh.recentsDeleteRemoveFiles.Set(true)
	}
	if sh.recentsDeleteSaving != nil {
		sh.recentsDeleteSaving.Set(false)
	}
	if sh.recentsDeleteErr != nil {
		sh.recentsDeleteErr.Set("")
	}
	sh.recentsDeleteItem = recent.Item{}
}

// bindRecents connects the view to the recent manager: state changes are
// posted to the window's main thread, where the signals are written. It
// runs once, when the view is made.
func (sh *Shell) bindRecents() {
	c := ui.Current()
	sh.recentsCtx = c
	unsubscribe := sh.recents.Subscribe(func(recent.State) {
		c.Post(func() { sh.applyRecents(sh.recents.State()) })
	})
	ui.OnCleanup(unsubscribe)
	c.Post(func() { sh.applyRecents(sh.recents.State()) })
}

// applyRecents mirrors a recent state into the view's signals. It runs on
// the main thread, from a posted callback.
func (sh *Shell) applyRecents(st recent.State) {
	if sh.recentsItems == nil {
		return
	}
	sh.recentsItems.Set(st.Items)
	sh.recentsStatus.Set(st.Status)
	sh.recentsError.Set(st.Error)
	sh.recentsValidating.Set(st.Validating)
	sh.recentsPageSize.Set(st.PageSize)
	sh.recentsAllItems.Set(st.AllItems)
	sh.recentsAllStatus.Set(st.AllStatus)
	sh.recentsAllError.Set(st.AllError)
	sh.recentsAllValidating.Set(st.AllValidating)
}

// refreshRecents revalidates the sidebar's recent rows from the server: the
// title bar's Reload and the writes that change them (a created, renamed,
// deleted or cleared conversation, a deleted page) call it. A no-op without
// a manager.
func (sh *Shell) refreshRecents() {
	if sh.recents != nil {
		sh.recents.Refresh()
	}
}

// retryRecents reloads the sidebar's recent rows after a failed first load:
// the error row's Retry button.
func (sh *Shell) retryRecents() {
	if sh.recents != nil {
		sh.recents.Retry()
	}
}

// retryRecentsAll reloads the All recents drawer's list after a failed load.
func (sh *Shell) retryRecentsAll() {
	if sh.recents != nil {
		sh.recents.LoadAll()
	}
}

// recentsItemKey returns a row's stable key: its type and id, as LobeHub's
// `${type}:${id}` entity ref.
func recentsItemKey(item recent.Item) string {
	return string(item.Type) + ":" + item.Id
}

// recentsRowIcon returns the icon a row shows before its title: LobeHub's
// MessageCircleTextIcon for a chat and FileTextIcon for a page.
func recentsRowIcon(item recent.Item) *ui.SVG {
	if item.Type == recent.Document {
		return fileTextIcon
	}
	return messageCircleTextIcon
}

// recentsPageSizeLabel returns the "Show" submenu's label for a page size:
// LobeHub's common:pageSizeItem "{{count}} items".
func recentsPageSizeLabel(size int) string {
	return fmt.Sprintf("%d items", size)
}

// recentsSectionShown reports, for a binding, whether the Recents section
// shows: it is hidden once the server answered an empty list, as LobeHub
// returns null for a loaded empty Recents; while loading or after a failed
// first load it shows with its skeleton or error row.
func (sh *Shell) recentsSectionShown() bool {
	if sh.recentsStatus == nil || sh.recentsItems == nil {
		return false
	}
	if sh.recentsStatus.Get() == recent.Ready && len(sh.recentsItems.Get()) == 0 {
		return false
	}
	return true
}

// recentsSectionLoading reports, for a binding, whether the sidebar list is
// on its first (or fresh page-size) load with no rows to show: the three
// placeholder rows show then.
func (sh *Shell) recentsSectionLoading() bool {
	if sh.recentsStatus == nil || sh.recentsItems == nil {
		return false
	}
	return sh.recentsStatus.Get() == recent.Loading && len(sh.recentsItems.Get()) == 0
}

// recentsSectionReady reports, for a binding, whether the loaded rows show.
func (sh *Shell) recentsSectionReady() bool {
	return sh.recentsStatus != nil && sh.recentsStatus.Get() == recent.Ready
}

// recentsSectionError reports, for a binding, whether the failed first load
// shows its error row.
func (sh *Shell) recentsSectionError() bool {
	return sh.recentsStatus != nil && sh.recentsStatus.Get() == recent.Error
}

// recentsDisplayItems returns, for a binding, the sidebar rows the section
// lists: the first pageSize rows of the fetched list (LobeHub fetches
// pageSize + 1 and slices the first pageSize).
func (sh *Shell) recentsDisplayItems() []recent.Item {
	if sh.recentsItems == nil {
		return nil
	}
	items := sh.recentsItems.Get()
	pageSize := recent.DefaultPageSize
	if sh.recentsPageSize != nil {
		pageSize = sh.recentsPageSize.Get()
	}
	if pageSize > 0 && len(items) > pageSize {
		items = items[:pageSize]
	}
	return items
}

// recentsHasMore reports, for a binding, whether the fetched list holds more
// rows than the sidebar's page size: the More row shows then.
func (sh *Shell) recentsHasMore() bool {
	if sh.recentsItems == nil {
		return false
	}
	pageSize := recent.DefaultPageSize
	if sh.recentsPageSize != nil {
		pageSize = sh.recentsPageSize.Get()
	}
	return pageSize > 0 && len(sh.recentsItems.Get()) > pageSize
}

// sidebarRecentsGroup is the sidebar's Recents section: its header and, while
// the section is not collapsed, its list — the account's recent chats and
// pages from recent.getAll, as LobeHub's sidebar Recents renders them. The
// whole section hides once the server confirms an empty list.
func (sh *Shell) sidebarRecentsGroup() {
	if sh.recentsStatus == nil || sh.recentsItems == nil {
		return
	}
	ui.Show(sh.recentsSectionShown, func() {
		ui.Column().Style(recentsGroup).Key("sidebar-recents").Children(func() {
			sh.recentsHeader()
			ui.Show(func() bool { return !sh.recentsCollapsed.Get() }, func() {
				ui.Show(sh.recentsSectionLoading, func() {
					sh.recentsSkeleton(recentsSidebarSkeletonRows, "sidebar-recents-loading")
				})
				ui.Show(sh.recentsSectionError, func() {
					sh.recentsErrorView(sh.retryRecents, "sidebar-recents-error")
				})
				ui.Show(sh.recentsSectionReady, func() {
					ui.Column().Style(recentsList).Key("sidebar-recents-list").Children(func() {
						ui.For(sh.recentsDisplayItems, recentsItemKey, func(item recent.Item) {
							sh.recentsRowView(item, "sidebar-recent-")
						})
						ui.Show(sh.recentsHasMore, func() {
							sh.recentsMoreRowView()
						})
					})
				})
			})
		})
	})
}

// recentsHeader is the section header: the collapse trigger — the "Recents"
// label, the validating spinner beside it and the collapse indicator at its
// end — and the ⋯ menu button with the Show page-size submenu.
func (sh *Shell) recentsHeader() {
	row := ui.Row().Style(recentsHeaderRow).Key("sidebar-recents-header")
	row.OnHover(func(in bool) {
		if sh.recentsHoverHeader != nil {
			sh.recentsHoverHeader.Set(in)
		}
	})
	row.Children(func() {
		trigger := ui.ButtonBase().
			Key("sidebar-recents-toggle").
			Label(recentsHeading).
			Style(recentsHeaderTrigger)
		trigger.OnClick(sh.toggleRecentsCollapsed)
		trigger.Children(func() {
			ui.Text(recentsHeading).Style(recentsHeaderTitle)
			ui.Show(func() bool { return sh.recentsValidating != nil && sh.recentsValidating.Get() }, func() {
				ui.Spinner().Label("Loading recent").Style(s.Width(12), s.Height(12))
			})
			ui.Icon(recentsIndicatorIcon).Style(
				s.Width(7),
				s.Height(7),
				s.TextColor(s.Palette.TextMuted),
				s.Dynamic(func() s.Attr {
					if sh.recentsCollapsed.Get() {
						return s.Rotate(0)
					}
					return s.Rotate(90)
				}),
			)
		})
		btn := ui.ButtonBase().
			Key("sidebar-recents-menu").
			Label(recentsMoreLabel).
			Style(s.Of(recentsIconButton, s.Dynamic(func() s.Attr {
				if sh.recentsHeaderHovered() {
					return s.Opacity(1)
				}
				return s.Opacity(0)
			})))
		btn.Menu(sh.recentsHeaderMenu)
		btn.Children(func() {
			ui.Icon(moreIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
		})
	})
}

// recentsHeaderHovered reports, for a binding, whether the section header is
// hovered: the header's ⋯ button shows while it is, as LobeHub's accordion
// action does. The pointer over the title or the button itself counts.
func (sh *Shell) recentsHeaderHovered() bool {
	if sh.recentsHoverHeader == nil {
		return true
	}
	return sh.recentsHoverHeader.Get()
}

// toggleRecentsCollapsed toggles the Recents section's collapsed state: the
// header trigger's click, as LobeHub's accordion header.
func (sh *Shell) toggleRecentsCollapsed() {
	if sh.recentsCollapsed == nil {
		return
	}
	sh.recentsCollapsed.Set(!sh.recentsCollapsed.Peek())
}

// recentsHeaderMenu fills the section header's menu: the Show page-size
// submenu (5, 10, 15 and 20 items, the current size checked), which refetches
// the list at the chosen size, as LobeHub's Recents dropdownMenu does.
// LobeHub shows the current size as the item's trailing text (Show 5); the
// platform menus the shell opens here have no trailing slot, so the size is
// part of the label ("Show 5") to keep it on screen.
func (sh *Shell) recentsHeaderMenu(m *ui.Menu) {
	size := recent.DefaultPageSize
	if sh.recentsPageSize != nil {
		size = sh.recentsPageSize.Peek()
	}
	show := m.Submenu(recentsShowLabelWithSize(size), func(sub *ui.Menu) {
		for _, option := range recentsPageSizeOptions {
			sizeOption := option
			sub.Item(recentsPageSizeLabel(sizeOption)).
				Checked(sizeOption == size).
				OnClick(func() { sh.setRecentsPageSize(sizeOption) })
		}
	})
	show.Icon(recentsShowMenuIcon)
}

// recentsShowLabelWithSize returns the Show menu item's label with the
// current page size beside it, as LobeHub's Show item shows it.
func recentsShowLabelWithSize(size int) string {
	return recentsShowLabel + " " + strconv.Itoa(size)
}

// setRecentsPageSize changes the sidebar's page size and reloads the list
// for it: the Show submenu's click.
func (sh *Shell) setRecentsPageSize(size int) {
	if sh.recents == nil || sh.recentsPageSize == nil {
		return
	}
	if sh.recentsPageSize.Peek() == size {
		return
	}
	sh.recents.SetPageSize(size)
}

// recentsSkeleton is a list's loading state: rows placeholder rows — the 28
// DIP square and the title bar — marked busy for assistive technology, as
// LobeHub's SkeletonList shows while the list loads.
func (sh *Shell) recentsSkeleton(rows int, key string) {
	ui.Column().Style(recentsSkeletonList).Key(key).Busy(true).Children(func() {
		for i := 0; i < rows; i++ {
			ui.Row().Style(recentsSkeletonRow).Key(fmt.Sprintf("%s-%d", key, i)).Children(func() {
				ui.Box().Style(recentsSkeletonBlock)
				ui.Box().Style(recentsSkeletonBar, s.Width(s.Percent(60)))
			})
		}
	})
}

// recentsErrorView is the inline load failure: the warning icon, "Failed to
// load" and a Retry button, as LobeHub's AsyncBoundary inline variant.
func (sh *Shell) recentsErrorView(retry func(), key string) {
	ui.Row().Style(recentsErrorRow).Key(key).Children(func() {
		ui.Icon(triangleAlertIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
		ui.Text(recentsFailedLabel).Style(recentsErrorText)
		ui.Button(recentsRetryLabel).Key(key + "-retry").OnClick(retry)
	})
}

// recentsRowView is one recent row: the type's icon in its 28 DIP box (with
// the agent's title as the topic icon's tooltip), the title, and the ⋯
// action button shown while the row is hovered. Clicking the row opens the
// chat or the page; right-click and the ⋯ button open the row's Rename and
// Delete menu. prefix separates the sidebar's and the drawer's element keys.
func (sh *Shell) recentsRowView(item recent.Item, prefix string) {
	key := recentsItemKey(item)
	row := ui.Row().Style(recentsRow).Key(prefix + key)
	row.OnHover(func(in bool) {
		if sh.recentsHoverRow == nil {
			return
		}
		if in {
			sh.recentsHoverRow.Set(prefix + key)
		} else if sh.recentsHoverRow.Peek() == prefix+key {
			sh.recentsHoverRow.Set("")
		}
	})
	row.ContextMenu(func(m *ui.Menu) { sh.recentsRowMenu(m, item) })
	row.Children(func() {
		open := ui.ButtonBase().
			Key(prefix + "open-" + key).
			Label(item.Title).
			Style(recentsRowOpen)
		open.OnClick(func() { sh.openRecent(item) })
		open.Children(func() {
			box := ui.Row().Style(recentsRowIconBox)
			if item.Type == recent.Topic && item.AgentId != "" {
				agentId := item.AgentId
				box.Tooltip(func() string { return sh.recentsAgentTitle(agentId) })
			}
			box.Children(func() {
				ui.Icon(recentsRowIcon(item)).Style(
					s.Width(recentsIconSize),
					s.Height(recentsIconSize),
					s.TextColor(s.Palette.TextMuted),
				)
			})
			ui.Text(item.Title).Style(recentsRowTitle)
		})
		action := ui.ButtonBase().
			Key(prefix + "more-" + key).
			Label(recentsMoreLabel).
			Style(s.Of(recentsRowAction, s.Dynamic(func() s.Attr {
				if sh.recentsHoverRow != nil && sh.recentsHoverRow.Get() == prefix+key {
					return s.Opacity(1)
				}
				return s.Opacity(0)
			})))
		action.Menu(func(m *ui.Menu) { sh.recentsRowMenu(m, item) })
		action.Children(func() {
			ui.Icon(moreIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
		})
	})
}

// recentsAgentTitle returns, for a binding, the agent's display title for a
// topic row's icon tooltip: the loaded agent's title, or "" when the agent
// is unknown or unnamed (LobeHub's useAgentDisplayMeta with
// fallbackToDefault false).
func (sh *Shell) recentsAgentTitle(agentId string) string {
	if sh.agentList == nil {
		return ""
	}
	for _, a := range sh.agentList.Get() {
		if a.Id != agentId {
			continue
		}
		if a.Title != nil {
			if title := strings.TrimSpace(*a.Title); title != "" {
				return title
			}
		}
		return ""
	}
	return ""
}

// recentsRowMenu fills a recent row's menu — its ⋯ dropdown and its
// right-click context menu: Rename and Delete, in LobeHub's order; while a
// row's menu shows the page it opened on stays.
func (sh *Shell) recentsRowMenu(m *ui.Menu, item recent.Item) {
	m.Item(recentsRenameTitle).
		Icon(recentsRenameMenuIcon).
		OnClick(func() { sh.startRecentsRename(item) })
	m.Item(recentsDeleteDocumentAction).
		Danger().
		Icon(recentsDeleteMenuIcon).
		OnClick(func() { sh.startRecentsDelete(item) })
}

// recentsMoreRowView is the More row under the sidebar's rows: the ellipsis
// icon and the "More" label, opening the All recents drawer.
func (sh *Shell) recentsMoreRowView() {
	row := ui.ButtonBase().
		Key("sidebar-recents-more").
		Label(recentsMoreLabel).
		Style(recentsMoreRow)
	row.OnClick(sh.openRecentsDrawer)
	row.Children(func() {
		box := ui.Row().Style(recentsRowIconBox)
		box.Children(func() {
			ui.Icon(moreIcon).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(recentsMoreLabel).Style(recentsMoreLabelStyle)
	})
}

// openRecent opens a recent row's target and closes the drawer when it is
// open: a topic opens its agent's chat on that conversation (the Agents
// section, the conversation's tab active, its messages loading), a page
// opens its Docs page in the Library section.
func (sh *Shell) openRecent(item recent.Item) {
	sh.closeRecentsDrawer()
	switch item.Type {
	case recent.Topic:
		sh.openRecentTopic(item)
	case recent.Document:
		sh.openRecentDocument(item.Id)
	}
}

// openRecentTopic opens the topic item in its agent's chat: the Agents
// section selected, the agent's chat open, and the conversation selected —
// added to the agent's open tabs as opening any conversation does. An agent
// the loaded list does not hold opens with its id alone. A group chat's
// topic (no agent id and no /agent/ route) is left alone: the native app has
// no group chats.
func (sh *Shell) openRecentTopic(item recent.Item) {
	agentId := item.AgentId
	if agentId == "" {
		agentId = agentIdFromRoute(item.RoutePath)
	}
	if agentId == "" || sh.chatOpen == nil {
		return
	}
	agent, ok := sh.agentByID(agentId)
	if !ok {
		agent = agents.Agent{Id: agentId}
	}
	if sh.selected != nil {
		sh.selected.Set("agents")
	}
	if !sh.openAgentChat(agent) {
		return
	}
	sh.selectTopic(history.Topic{Id: item.Id, Title: item.Title})
}

// agentIdFromRoute reads the agent id out of a topic's route path
// (/agent/<agentId>/<topicId>), "" when the path names no agent.
func agentIdFromRoute(routePath string) string {
	parts := strings.Split(strings.TrimPrefix(routePath, "/"), "/")
	if len(parts) >= 2 && parts[0] == "agent" {
		return parts[1]
	}
	return ""
}

// openRecentDocument opens the page id in the Docs surface: the Library
// section selected (without the selection landing the Docs surface on its
// starting section, as a restored view does) and the document's Docs page
// shown.
func (sh *Shell) openRecentDocument(id string) {
	if id == "" {
		return
	}
	if sh.selected != nil && sh.selected.Peek() != "library" {
		sh.docsRestoredSel = "library"
		sh.selected.Set("library")
	}
	sh.openDocsPage(id)
}
