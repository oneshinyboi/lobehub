package shell

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/documents"
	knowledgebases "github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/knowledge-bases"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// The Docs surface's metrics, from LobeHub's LibraryGallery and LibraryCard:
// the card grid's 220 DIP minimum column and 16 DIP gap, the card's 88 DIP
// cover, and the list rows' 16 DIP icons.
const (
	docsCardMinColumn = 220
	docsGridGap       = 16
	docsCoverHeight   = 88
	docsRowIconSize   = 16
)

var (
	// docsSurfaceStyle lays the Pages and Library sections out as LobeHub's
	// Docs surface: the Docs sidebar on the left and the content filling the
	// rest, as settingsSurfaceStyle lays out Settings.
	docsSurfaceStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.MinHeight(0),
		s.Height(s.Fill),
		s.Align(s.Stretch),
		s.Gap(0),
	)
	// docsSidebarStyle is the Docs sidebar: a column the width of the
	// shell's sidebar, its header pinned over the scrolling section menu and
	// lists — the same look as settingsSidebarStyle.
	docsSidebarStyle = s.Of(
		s.Width(settingsSidebarWidth),
		s.NoShrink(true),
		s.Direction(s.Vertical),
		s.Padding(0),
		s.Gap(0),
		s.Overflow(s.Visible),
		s.Height(s.Fill),
		s.Align(s.Stretch),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	// docsSidebarScroll is the Docs sidebar's scrolling body under its
	// breadcrumb: the category menu and the Recent knowledge bases, My docs
	// and Shared docs lists.
	docsSidebarScroll = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Overflow(s.Scroll),
		s.Padding(0, 10, 8, 10),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// docsMenuStyle is the category menu's column: Home, Drive, Knowledge
	// bases and Works, one row each.
	docsMenuStyle = s.Of(
		s.Gap(1),
		s.Align(s.Stretch),
	)
	// docsGroupStyle is one list section under the menu: its heading and
	// its rows.
	docsGroupStyle = s.Of(
		s.Gap(1),
		s.Align(s.Stretch),
	)
	// docsGroupHeadingRow is a list section's heading row: its title and
	// LobeHub's accordion chevron at the end.
	docsGroupHeadingRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(6),
		s.Padding(8, 8, 2, 8),
	)
	// docsGroupHeadingText is a list section's heading: LobeHub's SectionTitle
	// (12px, semibold, muted).
	docsGroupHeadingText = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.TextMuted),
		s.Grow(1),
		s.SingleLine(true),
	)
	// docsListRow is one row of the Docs sidebar's lists — a knowledge base, a
	// document or the "All knowledge bases" link: its icon and label, as
	// LobeHub's NavItem shows them.
	docsListRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(5, 8),
		s.Radius(6),
		s.NoShrink(true),
		s.NoWrap(true),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// docsListRowLabel is a list row's label, filling the row after its icon.
	docsListRowLabel = s.Of(
		s.Grow(1),
		s.SingleLine(true),
	)
	// docsListRowIcon is a list row's 16 DIP icon.
	docsListRowIcon = s.Of(
		s.Width(docsRowIconSize),
		s.Height(docsRowIconSize),
		s.NoShrink(true),
	)
	// docsSidebarItem is the shell sidebar's row for a section that opens the
	// Docs surface: the sidebar items' look (see ui.SidebarItem's itemStyle)
	// so the sidebar's rows stay one kind.
	docsSidebarItem = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(6, 8),
		s.Radius(6),
		s.NoShrink(true),
		s.NoWrap(true),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// docsSidebarItemLabel is the shell sidebar row's label after its icon.
	docsSidebarItemLabel = s.Of(
		s.Grow(1),
		s.SingleLine(true),
	)
	// docsSidebarError is the error block in the sidebar when loading the
	// Docs lists failed.
	docsSidebarError = s.Of(
		s.Gap(6),
		s.Align(s.Stretch),
		s.Padding(4, 8),
	)
	// docsEmptyText is the muted note under a list section heading, e.g. the
	// Shared docs empty state.
	docsEmptyText = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.Padding(4, 8),
	)
	// docsContentStyle is the Docs content pane beside the Docs sidebar:
	// the selected place's heading over its content, padded as the shell's
	// content column is.
	docsContentStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.MinHeight(0),
		s.Height(s.Fill),
		s.Padding(24),
		s.Gap(12),
		s.Align(s.Stretch),
	)
	// docsContentScroll is the content pane's scrolling body under its
	// heading.
	docsContentScroll = s.Of(
		s.Grow(1),
		s.Width(s.Fill),
		s.MinHeight(0),
	)
	// docsHeadingRow holds the content pane's heading.
	docsHeadingRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(12),
		s.Align(s.Center),
	)
	// docsCardGrid is LobeHub's LibraryGallery grid: as many 220 DIP columns
	// as the content holds, 16 DIP apart.
	docsCardGrid = s.Of(
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Columns(s.RepeatAutoFill(s.Fr(1).Min(docsCardMinColumn))),
		s.Gap(docsGridGap),
	)
	// docsCardShadow is the lift under a hovered knowledge base card,
	// LobeHub's boxShadowTertiary.
	docsCardShadow = s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.12)}
	// docsCard is LobeHub's LibraryCard: a bordered block on the content's
	// face — the cover band over the name, description and updated line —
	// that rises a DIP with a shadow under the pointer.
	docsCard = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Justify(s.Start),
		s.NoShrink(false),
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(12),
		s.Overflow(s.Clip),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Y(-1), s.Shadow(docsCardShadow)),
	)
	// docsCardCover is the card's 88 DIP cover band, tinted with the
	// knowledge base's cover preset.
	docsCardCover = s.Of(
		s.Width(s.Fill),
		s.Height(docsCoverHeight),
		s.NoShrink(true),
	)
	// docsCardBody is the card's column under the cover: the status icon
	// and name, the description and the updated line.
	docsCardBody = s.Of(
		s.Width(s.Fill),
		s.Padding(12, 16, 12, 16),
		s.Gap(6),
		s.Align(s.Stretch),
	)
	// docsCardNameRow is the card's name row: its status icon before the
	// name.
	docsCardNameRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(6),
	)
	// docsCardName is the card's name: semibold on one line, cut with an
	// ellipsis.
	docsCardName = s.Of(
		s.Grow(1),
		s.FontSize(14),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	// docsCardDescription is the card's description: two lines at most,
	// muted, cut with an ellipsis.
	docsCardDescription = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
		s.MaxLines(2),
		s.BreakAll(true),
	)
	// docsCardUpdated is the card's "Updated <time>" line.
	docsCardUpdated = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
	)
	// docsEmpty is the knowledge bases gallery's empty state: the title and
	// its description, centred in the content pane.
	docsEmpty = s.Of(
		s.Gap(6),
		s.Align(s.Center),
		s.Padding(32),
	)
	docsEmptyTitle = s.Of(
		s.FontSize(15),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
	)
	docsEmptyDesc = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
		s.TextAlign(s.Center),
	)
)

// docsShellItem is the shell sidebar's row for a section that opens the Docs
// surface — Pages and Library: the same look as the sidebar's other rows,
// choosing the section and landing on the Docs section it opens on (the
// Docs home for Pages, the Knowledge bases gallery for Library).
func (sh *Shell) docsShellItem(sec Section) {
	item := ui.ButtonBase().
		Key("sidebar-section-" + sec.ID).
		Label(sec.Label).
		Role(ui.RoleTreeItem).
		Checked(func() bool { return sh.selected != nil && sh.selected.Get() == sec.ID })
	item.Style(s.Of(docsSidebarItem, s.Background(func() s.Color {
		if sh.selected != nil && sh.selected.Get() == sec.ID {
			return s.Palette.SurfacePressed
		}
		return s.Color{}
	})))
	item.OnClick(func() { sh.showDocs(sec.ID) })
	item.Children(func() {
		ui.Icon(sec.Icon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
		ui.Text(sec.Label).Style(docsSidebarItemLabel)
	})
}

// docsSurface is the Pages and Library sections' Docs surface: LobeHub's
// two-pane Docs — the Docs sidebar on the left (the Library breadcrumb, the
// section menu and the Recent knowledge bases, My docs and Shared docs
// lists) and the selected place's content on the right.
func (sh *Shell) docsSurface() {
	ui.Row().Style(docsSurfaceStyle).Key("docs-surface").Children(func() {
		sh.docsSidebarView()
		sh.docsContentView()
	})
}

// docsSidebarView is the Docs sidebar: the Library breadcrumb over the
// scrolling category menu and lists.
func (sh *Shell) docsSidebarView() {
	ui.Sidebar(sh.docsSection, func() {
		sh.docsSidebarHeaderView()
		ui.Column().Style(docsSidebarScroll).Children(func() {
			sh.docsSectionMenuView()
			sh.docsLoadErrorView()
			sh.docsRecentLibrariesView()
			sh.docsMyDocsView()
			sh.docsSharedDocsView()
		})
	}).Label(docsBreadcrumbTitle).Style(docsSidebarStyle).Key("docs-sidebar")
}

// docsSidebarHeaderView is the Docs sidebar's breadcrumb: Lucide's home and
// chevron glyphs and the title "Library" (LobeHub's common tab.resource), as
// LobeHub's SideBarHeaderLayout heads the resource sidebar.
func (sh *Shell) docsSidebarHeaderView() {
	ui.Row().Style(settingsSidebarHeaderStyle).Key("docs-sidebar-header").Children(func() {
		ui.Icon(homeIcon).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
		ui.Icon(chevronRightIcon).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
		ui.Text(docsBreadcrumbTitle).Style(settingsBreadcrumbStyle)
	})
}

// docsSectionMenuView is LobeHub's CategoryMenu: the Docs sections, each
// with its Lucide icon, the active one highlighted by the sidebar.
func (sh *Shell) docsSectionMenuView() {
	ui.Column().Style(docsMenuStyle).Key("docs-sections").Children(func() {
		for _, sec := range docsSections() {
			if !docsSectionShown(sec.key) {
				continue
			}
			ui.SidebarItem(sec.key, sec.icon, sec.title)
		}
	})
}

// docsLoadErrorView is the error the sidebar shows when loading the Docs
// lists failed, with the Retry button that reads them again.
func (sh *Shell) docsLoadErrorView() {
	ui.Show(func() bool { return sh.docsStatus.Get() == history.Error }, func() {
		ui.Column().Style(docsSidebarError).Key("docs-load-error").Children(func() {
			ui.Text(func() string { return sh.docsError.Get() }).Key("docs-error").Style(alertText)
			ui.Button("Retry").Key("docs-retry").OnClick(sh.retryDocs)
		})
	})
}

// docsGroupHeading is one sidebar list section's heading: its title and
// LobeHub's accordion chevron.
func (sh *Shell) docsGroupHeading(key, title string) {
	ui.Row().Style(docsGroupHeadingRow).Key(key).Children(func() {
		ui.Text(title).Style(docsGroupHeadingText)
		ui.Icon(chevronDownIcon).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
	})
}

// docsRecentLibrariesView is the sidebar's "Recent knowledge bases" section:
// the server's knowledge bases from KnowledgeBasesList, each a row that
// opens the knowledge base, above LobeHub's "All knowledge bases" link to
// the Knowledge bases gallery.
func (sh *Shell) docsRecentLibrariesView() {
	ui.Column().Style(docsGroupStyle).Key("docs-recent-libraries").Children(func() {
		sh.docsGroupHeading("docs-recent-libraries-title", docsRecentLibrariesTitle)
		ui.For(sh.docsBases, func(kb knowledgebases.KnowledgeBaseListItem) string { return kb.Id }, func(kb knowledgebases.KnowledgeBaseListItem) {
			sh.docsKnowledgeBaseRow(kb)
		})
		sh.docsAllLibrariesRow()
	})
}

// docsKnowledgeBaseIcon returns the status icon LobeHub's LibraryStatusIcon
// shows for a knowledge base: the library glyph, or a lock for a private one.
func docsKnowledgeBaseIcon(kb knowledgebases.KnowledgeBaseListItem) *ui.SVG {
	if kb.Visibility == knowledgebases.KnowledgeBaseListItemVisibilityPrivate {
		return lockIcon
	}
	return libraryIcon
}

// docsKnowledgeBaseIconColor returns the colour of kb's status icon: muted
// for a private knowledge base's lock, geekblue for the library glyph.
func docsKnowledgeBaseIconColor(kb knowledgebases.KnowledgeBaseListItem) s.Color {
	if kb.Visibility == knowledgebases.KnowledgeBaseListItemVisibilityPrivate {
		return s.Palette.TextMuted
	}
	return docsLibraryColor
}

// docsKnowledgeBaseRow is one knowledge base of the sidebar's Recent
// knowledge bases list: its status icon and name, opening the knowledge
// base's view.
func (sh *Shell) docsKnowledgeBaseRow(kb knowledgebases.KnowledgeBaseListItem) {
	row := ui.ButtonBase().
		Key("docs-kb-" + kb.Id).
		Label(kb.Name).
		Role(ui.RoleTreeItem).
		Checked(func() bool { return sh.docsAt(docsSectionBase, kb.Id) })
	row.Style(s.Of(docsListRow, s.Background(func() s.Color {
		if sh.docsAt(docsSectionBase, kb.Id) {
			return s.Palette.SurfacePressed
		}
		return s.Color{}
	})))
	row.OnClick(func() { sh.openDocsKnowledgeBase(kb.Id) })
	row.Children(func() {
		ui.Icon(docsKnowledgeBaseIcon(kb)).Style(docsListRowIcon, s.TextColor(docsKnowledgeBaseIconColor(kb)))
		ui.Text(kb.Name).Style(docsListRowLabel)
	})
}

// docsAllLibrariesRow is the sidebar's link from Recent knowledge bases to
// the Knowledge bases gallery (LobeHub's docs.allLibraries row with
// ArrowRight).
func (sh *Shell) docsAllLibrariesRow() {
	row := ui.ButtonBase().
		Key("docs-all-libraries").
		Label(docsAllLibrariesTitle).
		Role(ui.RoleTreeItem)
	row.Style(docsListRow)
	row.OnClick(func() { sh.showDocsSection(docsSectionLibrary) })
	row.Children(func() {
		ui.Icon(arrowRightIcon).Style(docsListRowIcon, s.TextColor(s.Palette.TextMuted))
		ui.Text(docsAllLibrariesTitle).Style(docsListRowLabel)
	})
}

// docsMyDocsView is the sidebar's "My docs" section: the user's documents
// from DocumentsList, each a row that opens the document's Docs page.
func (sh *Shell) docsMyDocsView() {
	ui.Column().Style(docsGroupStyle).Key("docs-my-docs").Children(func() {
		sh.docsGroupHeading("docs-my-docs-title", docsMyDocsTitle)
		ui.For(sh.docsMyDocs, func(doc documents.DocumentSummary) string { return doc.Id }, func(doc documents.DocumentSummary) {
			sh.docsDocumentRow(doc)
		})
	})
}

// docsSharedDocsView is the sidebar's "Shared docs" section, shown in a
// workspace: the documents teammates shared from DocumentsList
// (creator=others), its empty note when the workspace shares none and the
// error a failed shared load shows.
func (sh *Shell) docsSharedDocsView() {
	ui.Show(sh.inWorkspace, func() {
		ui.Column().Style(docsGroupStyle).Key("docs-shared-docs").Children(func() {
			sh.docsGroupHeading("docs-shared-docs-title", docsSharedDocsTitle)
			ui.Show(func() bool { return sh.docsSharedStatus.Get() == history.Error }, func() {
				ui.Text(func() string { return sh.docsSharedErr.Get() }).Style(alertText)
			})
			ui.Show(func() bool {
				return sh.docsSharedStatus.Get() == history.Ready && len(sh.docsSharedDocs.Get()) == 0
			}, func() {
				ui.Text(docsSharedEmpty).Key("docs-shared-empty").Style(docsEmptyText)
			})
			ui.For(sh.docsSharedDocs, func(doc documents.DocumentSummary) string { return doc.Id }, func(doc documents.DocumentSummary) {
				sh.docsDocumentRow(doc)
			})
		})
	})
}

// docsDocumentRow is one document of the sidebar's My docs or Shared docs
// list: its icon (a page or an HTML artifact's globe) and title, opening the
// document's Docs page.
func (sh *Shell) docsDocumentRow(doc documents.DocumentSummary) {
	title := docsDocumentTitle(doc)
	row := ui.ButtonBase().
		Key("docs-doc-" + doc.Id).
		Label(title).
		Role(ui.RoleTreeItem).
		Checked(func() bool { return sh.docsAt(docsSectionPage, doc.Id) })
	row.Style(s.Of(docsListRow, s.Background(func() s.Color {
		if sh.docsAt(docsSectionPage, doc.Id) {
			return s.Palette.SurfacePressed
		}
		return s.Color{}
	})))
	row.OnClick(func() { sh.openDocsPage(doc.Id) })
	row.Children(func() {
		icon := fileTextIcon
		if docsDocumentIsArtifact(doc) {
			icon = globeIcon
		}
		ui.Icon(icon).Style(docsListRowIcon, s.TextColor(s.Palette.TextMuted))
		ui.Text(title).Style(docsListRowLabel)
	})
}

// docsContentView is the Docs content pane: the selected place's heading
// over the one place with a body in this slice — the Knowledge bases
// gallery's cards. The other sections show their heading only.
func (sh *Shell) docsContentView() {
	ui.Column().Style(docsContentStyle).Key("docs-content").Children(func() {
		ui.Row().Style(docsHeadingRow).Children(func() {
			ui.Text(sh.docsHeading).Key("docs-page-title").Role(ui.RoleHeading).Level(1).Style(header)
		})
		ui.Divider()
		ui.ScrollView().Style(docsContentScroll).Key("docs-content-scroll").Children(func() {
			ui.Show(func() bool { return sh.docsAtSection(docsSectionLibrary) }, func() {
				sh.docsLibraryGalleryView()
			})
		})
	})
}

// docsLibraryGalleryView is the Knowledge bases section: the server's
// knowledge bases as LobeHub's LibraryCard cover cards, or the gallery's
// empty state when the account holds none.
func (sh *Shell) docsLibraryGalleryView() {
	ui.Show(func() bool { return sh.docsStatus.Get() == history.Ready && len(sh.docsBases.Get()) == 0 }, func() {
		ui.Column().Style(docsEmpty).Key("docs-library-empty").Children(func() {
			ui.Text(docsLibraryEmptyTitle).Style(docsEmptyTitle)
			ui.Text(docsLibraryEmptyDesc).Style(docsEmptyDesc)
		})
	})
	ui.Show(func() bool { return len(sh.docsBases.Get()) > 0 }, func() {
		ui.Box().Style(docsCardGrid).Key("docs-library-grid").Children(func() {
			ui.For(sh.docsBases, func(kb knowledgebases.KnowledgeBaseListItem) string { return kb.Id }, func(kb knowledgebases.KnowledgeBaseListItem) {
				sh.docsLibraryCard(kb)
			})
		})
	})
}

// docsLibraryCard is one knowledge base's cover card in the Knowledge bases
// gallery, as LobeHub's LibraryCard draws it: the cover band, the status
// icon and name, the description (or "No description") and the "Updated
// <time>" line.
func (sh *Shell) docsLibraryCard(kb knowledgebases.KnowledgeBaseListItem) {
	card := ui.ButtonBase().
		Key("docs-card-" + kb.Id).
		Label(kb.Name).
		Style(docsCard)
	card.OnClick(func() { sh.openDocsKnowledgeBase(kb.Id) })
	card.Children(func() {
		ui.Box().Key("docs-card-cover-" + kb.Id).Style(s.Of(docsCardCover, s.Background(docsCoverFill(kb))))
		ui.Column().Style(docsCardBody).Children(func() {
			ui.Row().Style(docsCardNameRow).Children(func() {
				ui.Icon(docsKnowledgeBaseIcon(kb)).Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(docsKnowledgeBaseIconColor(kb)))
				ui.Text(kb.Name).Style(docsCardName)
			})
			ui.Text(docsKnowledgeBaseDescription(kb)).Style(docsCardDescription)
			ui.Text(docsUpdatedText(kb.UpdatedAt, time.Now())).Style(docsCardUpdated)
		})
	})
}

// docsKnowledgeBaseDescription returns kb's description, trimmed, or
// LobeHub's "No description" when it has none.
func docsKnowledgeBaseDescription(kb knowledgebases.KnowledgeBaseListItem) string {
	if kb.Description != nil {
		if desc := strings.TrimSpace(*kb.Description); desc != "" {
			return desc
		}
	}
	return docsLibraryNoDescription
}
