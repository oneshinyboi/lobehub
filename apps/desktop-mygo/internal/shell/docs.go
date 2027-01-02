package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/documents"
	knowledgebases "github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/knowledge-bases"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
)

// The Docs surface's texts, as LobeHub's common (tab.resource) and file
// namespaces write them.
const (
	// docsBreadcrumbTitle heads the Docs sidebar: common tab.resource.
	docsBreadcrumbTitle = "Library"
	// The category menu's sections (file docs.section.*), and the two the
	// server may offer — sandbox storage when it runs the drive service and
	// artboards when it enables them.
	docsHomeTitle      = "Home"
	docsDriveTitle     = "Drive"
	docsSandboxTitle   = "Sandbox storage"
	docsLibraryTitle   = "Knowledge bases"
	docsArtboardsTitle = "Artboards"
	docsWorksTitle     = "Works"
	// The sidebar lists above their rows.
	docsRecentLibrariesTitle = "Recent knowledge bases"
	docsAllLibrariesTitle    = "All knowledge bases"
	docsMyDocsTitle          = "My docs"
	docsSharedDocsTitle      = "Shared docs"
	// docsSharedEmpty is shown in a workspace whose shared docs list is
	// empty (file docs.shared.empty).
	docsSharedEmpty = "No pages shared by teammates yet"
	// The knowledge base card's fallback description (file
	// docs.library.noDescription), the "Updated <time>" line
	// (docs.library.updatedAt) and the empty gallery's title and
	// description (docs.library.emptyTitle, docs.library.emptyDesc).
	docsLibraryNoDescription = "No description"
	docsLibraryUpdatedPrefix = "Updated "
	docsLibraryEmptyTitle    = "No knowledge bases yet"
	docsLibraryEmptyDesc     = "Gather related files and pages into a knowledge base to share them with your team and agents"
	// docsUntitledPage labels a document without a title (pageList.untitled).
	docsUntitledPage = "Untitled"
	// docsKnowledgeBaseHeading labels an opened knowledge base the loaded
	// list no longer holds (after a reload removed it, or before the list
	// arrives).
	docsKnowledgeBaseHeading = "Knowledge base"
)

// The Docs surface's sections: the category menu's keys, plus the two views
// an opened item shows — a document's Docs page (page) and a knowledge base
// (kb).
const (
	docsSectionHome      = "home"
	docsSectionDrive     = "drive"
	docsSectionSandbox   = "sandbox"
	docsSectionLibrary   = "library"
	docsSectionArtboards = "artboards"
	docsSectionWorks     = "works"
	docsSectionPage      = "page"
	docsSectionBase      = "kb"
)

// docsPageIndexLabel is the Docs path an opened document lives under, as
// LobeHub's docsPagePath writes it: /resource/page/:id.
const docsPageIndexLabel = "/resource/page/"

// docsPagePath returns the Docs path an opened document shows: LobeHub's
// docsPagePath, /resource/page/<id> — what a legacy /page/:id link redirects
// to (PagesToDocsRedirect).
func docsPagePath(id string) string {
	return docsPageIndexLabel + url.PathEscape(id)
}

// The Docs surface's icons, from Lucide as the rest of the shell's are: the
// category menu's House (homeIcon), HardDrive, Server, LibraryBig
// (libraryIcon), Frame and ClipboardList; the breadcrumb's ChevronRight
// (chat.go's chevronRightIcon); the group headings' ChevronDown (chat.go's
// chevronDownIcon); the "All knowledge bases" row's ArrowRight
// (chrome.go's arrowRightIcon); the knowledge base rows' LibraryBig and
// Lock; and the documents' FileText (home.go's fileTextIcon) and Globe
// (sidebar.go's globeIcon).
var (
	hardDriveIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10 16h.01"/><path d="M2.212 11.577a2 2 0 0 0-.212.896V18a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-5.527a2 2 0 0 0-.212-.896L18.55 5.11A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/><path d="M21.946 12.013H2.054"/><path d="M6 16h.01"/></svg>`))
	serverIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="20" height="8" x="2" y="2" rx="2" ry="2"/><rect width="20" height="8" x="2" y="14" rx="2" ry="2"/><line x1="6" x2="6.01" y1="6" y2="6"/><line x1="6" x2="6.01" y1="18" y2="18"/></svg>`))
	frameIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="22" x2="2" y1="6" y2="6"/><line x1="22" x2="2" y1="18" y2="18"/><line x1="6" x2="6" y1="2" y2="22"/><line x1="18" x2="18" y1="2" y2="22"/></svg>`))
	clipboardListIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="8" height="4" x="8" y="2" rx="1" ry="1"/><path d="M16 4h2a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2h2"/><path d="M12 11h4"/><path d="M12 16h4"/><path d="M8 11h.01"/><path d="M8 16h.01"/></svg>`))
	lockIcon          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>`))
)

// docsLibraryColor is the knowledge base icon's colour: LobeHub's LibIcon
// draws LibraryBig in geekblue.
var docsLibraryColor = s.Oklch(0.58, 0.16, 260)

// docsCoverColor is one of LobeHub's library cover presets (LibraryCover's
// LIBRARY_COVER_PRESETS): its id and the two colours its gradient runs
// between. A knowledge base without a chosen cover takes the preset its id
// seeds, as LibraryCover does.
type docsCoverPreset struct {
	id       string
	from, to s.Color
}

var docsCoverPresets = []docsCoverPreset{
	{"sky", s.Hex("#a1c4fd"), s.Hex("#c2e9fb")},
	{"aurora", s.Hex("#fbc2eb"), s.Hex("#a6c1ee")},
	{"dawn", s.Hex("#fddb92"), s.Hex("#d1fdff")},
	{"sunset", s.Hex("#f6d365"), s.Hex("#fda085")},
	{"mint", s.Hex("#84fab0"), s.Hex("#8fd3f4")},
	{"meadow", s.Hex("#d4fc79"), s.Hex("#96e6a1")},
	{"mist", s.Hex("#cfd9df"), s.Hex("#e2ebf0")},
	{"dusk", s.Hex("#667eea"), s.Hex("#764ba2")},
}

// docsSection is one row of the Docs sidebar's category menu: the section it
// selects, its label and its Lucide icon.
type docsSection struct {
	key   string
	title string
	icon  *ui.SVG
}

// docsSections returns LobeHub's Docs sections in CategoryMenu's order:
// Home, Drive, [Sandbox storage], Knowledge bases, [Artboards], Works.
func docsSections() []docsSection {
	return []docsSection{
		{docsSectionHome, docsHomeTitle, homeIcon},
		{docsSectionDrive, docsDriveTitle, hardDriveIcon},
		{docsSectionSandbox, docsSandboxTitle, serverIcon},
		{docsSectionLibrary, docsLibraryTitle, libraryIcon},
		{docsSectionArtboards, docsArtboardsTitle, frameIcon},
		{docsSectionWorks, docsWorksTitle, clipboardListIcon},
	}
}

// docsSectionShown reports whether the Docs sidebar lists a category: LobeHub
// lists Sandbox storage only when the server runs the drive service (a
// workspace or the business features, with the sandbox entitlement) and
// Artboards only when the server's enableArtboard flag is on. The shell
// reads neither the server config nor the sandbox entitlement yet, so neither
// is known to be available and both stay out of the menu; the sections every
// server has are always listed.
func docsSectionShown(key string) bool {
	switch key {
	case docsSectionSandbox, docsSectionArtboards:
		return false
	}
	return true
}

// docsLanding returns the Docs section the shell section shellSection lands
// on: the Knowledge bases gallery for Library (/resource/library). Any other
// shell section opens no Docs surface; the Docs home is the surface's own
// default.
func docsLanding(shellSection string) string {
	if shellSection == "library" {
		return docsSectionLibrary
	}
	return docsSectionHome
}

// isDocsSection reports whether shellSection is the sidebar section that
// opens the Docs surface: Library.
func isDocsSection(shellSection string) bool {
	return shellSection == "library"
}

// initDocs sets up the Docs surface's state: its selected section and
// opened item, and the loaded lists with their loading state. It runs once,
// from the shell's constructors.
func (sh *Shell) initDocs() {
	sh.docsSection = ui.NewSignal(docsSectionHome)
	sh.docsItem = ui.NewSignal("")
	sh.docsStatus = ui.NewSignal(history.Idle)
	sh.docsError = ui.NewSignal("")
	sh.docsBases = ui.NewSignalFunc[[]knowledgebases.KnowledgeBaseListItem](nil, slices.Equal)
	sh.docsMyDocs = ui.NewSignalFunc[[]documents.DocumentSummary](nil, slices.Equal)
	sh.docsSharedDocs = ui.NewSignalFunc[[]documents.DocumentSummary](nil, slices.Equal)
	sh.docsSharedStatus = ui.NewSignal(history.Idle)
	sh.docsSharedErr = ui.NewSignal("")
}

// resetDocsState forgets the Docs surface's loaded lists and loading state,
// as signing out does: no knowledge bases or documents stay, and the
// surface lands on its section again. Answers in flight are dropped by the
// sequence numbers.
func (sh *Shell) resetDocsState() {
	sh.docsLoaded = false
	sh.docsLoading = false
	sh.docsSharedLoading = false
	sh.docsSeq++
	sh.docsSharedSeq++
	if sh.docsStatus != nil {
		sh.docsStatus.Set(history.Idle)
	}
	if sh.docsError != nil {
		sh.docsError.Set("")
	}
	if sh.docsSharedStatus != nil {
		sh.docsSharedStatus.Set(history.Idle)
	}
	if sh.docsSharedErr != nil {
		sh.docsSharedErr.Set("")
	}
	if sh.docsBases != nil {
		sh.docsBases.Set(nil)
	}
	if sh.docsMyDocs != nil {
		sh.docsMyDocs.Set(nil)
	}
	if sh.docsSharedDocs != nil {
		sh.docsSharedDocs.Set(nil)
	}
	if sh.docsSection != nil {
		landing := docsSectionHome
		if sh.selected != nil && isDocsSection(sh.selected.Peek()) {
			landing = docsLanding(sh.selected.Peek())
		}
		sh.docsSection.Set(landing)
	}
	if sh.docsItem != nil {
		sh.docsItem.Set("")
	}
}

// docsShown reports, for a binding, whether the Docs surface shows: the
// Library section selected.
func (sh *Shell) docsShown() bool {
	return sh.selected != nil && isDocsSection(sh.selected.Get())
}

// docsShownPeek is docsShown without following the signal.
func (sh *Shell) docsShownPeek() bool {
	return sh.selected != nil && isDocsSection(sh.selected.Peek())
}

// inWorkspace reports, for a binding, whether the session holds a workspace;
// LobeHub shows the Shared docs section only in a workspace.
func (sh *Shell) inWorkspace() bool {
	return sh.workspaceName != nil && sh.workspaceName.Get() != ""
}

// inWorkspacePeek is inWorkspace without following the signal.
func (sh *Shell) inWorkspacePeek() bool {
	return sh.workspaceName != nil && sh.workspaceName.Peek() != ""
}

// bindDocs connects the Docs surface to the view: opening it while signed
// in loads the lists, and a sidebar selection of Library lands on the Docs
// section that row opens on. It runs once, when the view is made,
// before bindChrome so the selection watch sees a sidebar change ahead of the
// view history's currentView watch.
func (sh *Shell) bindDocs() {
	sh.docsCtx = ui.Current()
	ui.Watch(sh.docsShown, func(open, _ bool) {
		if open {
			sh.maybeLoadDocs()
		}
	})
	ui.Watch(func() string {
		if sh.selected == nil {
			return ""
		}
		return sh.selected.Get()
	}, func(sel, _ string) {
		sh.onDocsSelect(sel)
	})
}

// onDocsSelect lands the Docs surface on the section a sidebar selection
// opens on: the Knowledge bases gallery for Library.
// It runs from the selection watch for a choice the sidebar made itself —
// keyboard navigation's Down/Up/Home/End/type-ahead — and is a no-op after a
// click that already landed through showDocs. A view restored by the history
// (restoreView) sets docsRestoredSel so its Docs place is not overwritten.
func (sh *Shell) onDocsSelect(sel string) {
	if !isDocsSection(sel) {
		return
	}
	if sh.docsRestoredSel == sel {
		sh.docsRestoredSel = ""
		return
	}
	if sh.docsSection != nil {
		sh.docsSection.Set(docsLanding(sel))
	}
	if sh.docsItem != nil {
		sh.docsItem.Set("")
	}
}

// docsCanLoad reports whether the Docs surface can ask the server for its
// lists now: the surface shows, the app is signed in and the view runs in a
// window (its context is known).
func (sh *Shell) docsCanLoad() bool {
	if sh.authSvc == nil || sh.docsCtx == nil || sh.phase == nil {
		return false
	}
	if sh.phase.Peek() != auth.SignedIn || !sh.docsShownPeek() {
		return false
	}
	return true
}

// maybeLoadDocs starts the Docs loads the surface still needs: the knowledge
// bases and the user's own documents when the surface opens signed in, and
// the shared documents once the session holds a workspace. It is called
// when the surface opens, when a load's answer lands and when the session
// answers.
func (sh *Shell) maybeLoadDocs() {
	if !sh.docsCanLoad() {
		return
	}
	if !sh.docsLoaded {
		if !sh.docsLoading {
			sh.startDocsLoad()
		}
		return
	}
	if sh.docsSharedLoading || sh.docsSharedStatus == nil {
		return
	}
	if sh.docsSharedStatus.Peek() != history.Idle {
		return
	}
	if sh.sess == nil || sh.sessionStatus == nil || sh.sessionStatus.Peek() != session.Ready {
		return
	}
	if !sh.inWorkspacePeek() {
		return
	}
	sh.startDocsSharedLoad()
}

// reloadDocs re-reads the Docs surface's lists from the server: the title
// bar's Reload in the Library section, and the Retry button of a failed load.
func (sh *Shell) reloadDocs() {
	if sh.authSvc == nil || sh.phase == nil || sh.phase.Peek() != auth.SignedIn {
		return
	}
	sh.docsLoaded = false
	if sh.docsSharedStatus != nil && sh.docsSharedStatus.Peek() != history.Idle {
		sh.docsSharedStatus.Set(history.Idle)
		sh.docsSharedSeq++
		sh.docsSharedLoading = false
	}
	sh.startDocsLoad()
}

// startDocsLoad reads the Docs surface's lists — the knowledge bases
// (KnowledgeBasesList) and the user's own documents (DocumentsList) — in the
// background, publishing them when the answer lands.
func (sh *Shell) startDocsLoad() {
	if sh.authSvc == nil || sh.docsCtx == nil || sh.docsLoading {
		return
	}
	sh.docsLoading = true
	sh.docsSeq++
	seq := sh.docsSeq
	c := sh.docsCtx
	svc := sh.authSvc
	sh.docsStatus.Set(history.Loading)
	sh.docsError.Set("")
	go func() {
		bases, docs, err := fetchDocsLists(svc)
		c.Post(func() {
			if seq != sh.docsSeq {
				return
			}
			sh.docsLoading = false
			if err != nil {
				sh.docsLoaded = false
				sh.docsStatus.Set(history.Error)
				sh.docsError.Set(err.Error())
				return
			}
			sh.docsBases.Set(bases)
			sh.docsMyDocs.Set(docs)
			sh.docsLoaded = true
			sh.docsStatus.Set(history.Ready)
			sh.docsError.Set("")
			sh.syncTabTitles()
			sh.maybeLoadDocs()
		})
	}()
}

// startDocsSharedLoad reads the documents teammates shared in the workspace
// (DocumentsList with creator=others) in the background, publishing them
// when the answer lands.
func (sh *Shell) startDocsSharedLoad() {
	if sh.authSvc == nil || sh.docsCtx == nil || sh.docsSharedLoading {
		return
	}
	sh.docsSharedLoading = true
	sh.docsSharedSeq++
	seq := sh.docsSharedSeq
	c := sh.docsCtx
	svc := sh.authSvc
	sh.docsSharedStatus.Set(history.Loading)
	sh.docsSharedErr.Set("")
	go func() {
		docs, err := fetchSharedDocs(svc)
		c.Post(func() {
			if seq != sh.docsSharedSeq {
				return
			}
			sh.docsSharedLoading = false
			if err != nil {
				sh.docsSharedStatus.Set(history.Error)
				sh.docsSharedErr.Set(err.Error())
				return
			}
			sh.docsSharedDocs.Set(docs)
			sh.docsSharedStatus.Set(history.Ready)
			sh.docsSharedErr.Set("")
			sh.syncTabTitles()
		})
	}()
}

// retryDocs is the Retry button's click after a failed Docs load: it reads
// the lists again.
func (sh *Shell) retryDocs() {
	sh.reloadDocs()
}

// showDocs switches to the Library section, which opens the Docs surface,
// landing on its Docs section: the Knowledge bases gallery.
func (sh *Shell) showDocs(shellSection string) {
	if sh.selected != nil {
		sh.selected.Set(shellSection)
	}
	if sh.docsSection != nil {
		sh.docsSection.Set(docsLanding(shellSection))
	}
	if sh.docsItem != nil {
		sh.docsItem.Set("")
	}
}

// openDocsPage shows a document in the Docs surface: LobeHub's Docs page
// path (/resource/page/:id) — the page view with its title as the heading.
func (sh *Shell) openDocsPage(id string) {
	if sh.docsSection != nil {
		sh.docsSection.Set(docsSectionPage)
	}
	if sh.docsItem != nil {
		sh.docsItem.Set(id)
	}
}

// openDocsKnowledgeBase shows a knowledge base in the Docs surface: the kb
// view with its name as the heading (the detail page itself is a follow-up).
func (sh *Shell) openDocsKnowledgeBase(id string) {
	if sh.docsSection != nil {
		sh.docsSection.Set(docsSectionBase)
	}
	if sh.docsItem != nil {
		sh.docsItem.Set(id)
	}
}

// showDocsSection switches the Docs surface to the category section key —
// the "All knowledge bases" row's click.
func (sh *Shell) showDocsSection(key string) {
	if sh.docsSection != nil {
		sh.docsSection.Set(key)
	}
	if sh.docsItem != nil {
		sh.docsItem.Set("")
	}
}

// docsRoute returns the Docs place the surface shows now, for a binding: the
// section key and, for an opened document or knowledge base, its id.
func (sh *Shell) docsRoute() (section, item string) {
	if sh.docsSection == nil {
		return docsSectionHome, ""
	}
	section = sh.docsSection.Get()
	if sh.docsItem != nil && (section == docsSectionPage || section == docsSectionBase) {
		item = sh.docsItem.Get()
	}
	return section, item
}

// docsAt reports, for a binding, whether the Docs surface shows section
// with the opened item id: the section is selected and, for the page and
// knowledge base views, the item is the open one.
func (sh *Shell) docsAt(section, id string) bool {
	if sh.docsSection == nil || sh.docsSection.Get() != section {
		return false
	}
	if section != docsSectionPage && section != docsSectionBase {
		return true
	}
	return sh.docsItem != nil && sh.docsItem.Get() == id
}

// docsAtSection reports, for a binding, whether the Docs surface shows the
// section.
func (sh *Shell) docsAtSection(section string) bool {
	return sh.docsSection != nil && sh.docsSection.Get() == section
}

// docsHeading returns the content pane's heading for the Docs place the
// surface shows: the section's title (file docs.section.*), an opened
// document's title (pageList.untitled when blank) or an opened knowledge
// base's name.
func (sh *Shell) docsHeading() string {
	section, item := sh.docsRoute()
	switch section {
	case docsSectionPage:
		if doc, ok := sh.docsDocumentByID(item); ok {
			return docsDocumentTitle(doc)
		}
		return docsUntitledPage
	case docsSectionBase:
		if kb, ok := sh.docsBaseByID(item); ok {
			return kb.Name
		}
		return docsKnowledgeBaseHeading
	}
	for _, sec := range docsSections() {
		if sec.key == section {
			return sec.title
		}
	}
	return docsHomeTitle
}

// docsBaseByID returns the loaded knowledge base with id.
func (sh *Shell) docsBaseByID(id string) (knowledgebases.KnowledgeBaseListItem, bool) {
	if sh.docsBases == nil {
		return knowledgebases.KnowledgeBaseListItem{}, false
	}
	return findKnowledgeBase(sh.docsBases.Peek(), id)
}

// findKnowledgeBase returns the knowledge base with id in list.
func findKnowledgeBase(list []knowledgebases.KnowledgeBaseListItem, id string) (knowledgebases.KnowledgeBaseListItem, bool) {
	for _, kb := range list {
		if kb.Id == id {
			return kb, true
		}
	}
	return knowledgebases.KnowledgeBaseListItem{}, false
}

// docsDocumentByIDPeek is docsDocumentByID without following any signal:
// for a tab's title, computed outside bindings.
func (sh *Shell) docsDocumentByIDPeek(id string) (documents.DocumentSummary, bool) {
	if sh.docsMyDocs != nil {
		if doc, ok := findDocument(sh.docsMyDocs.Peek(), id); ok {
			return doc, true
		}
	}
	if sh.docsSharedDocs != nil {
		if doc, ok := findDocument(sh.docsSharedDocs.Peek(), id); ok {
			return doc, true
		}
	}
	return documents.DocumentSummary{}, false
}

// docsBaseByIDPeek is docsBaseByID without following any signal: for a
// tab's title, computed outside bindings.
func (sh *Shell) docsBaseByIDPeek(id string) (knowledgebases.KnowledgeBaseListItem, bool) {
	if sh.docsBases == nil {
		return knowledgebases.KnowledgeBaseListItem{}, false
	}
	return findKnowledgeBase(sh.docsBases.Peek(), id)
}

// docsDocumentByID returns the loaded document (in My docs or Shared docs)
// with id. It reads the lists through Get so the Docs page heading's binding
// follows them as they load: opening a page from the sidebar's Recents group
// lands on the page before the Docs lists answered.
func (sh *Shell) docsDocumentByID(id string) (documents.DocumentSummary, bool) {
	if sh.docsMyDocs != nil {
		if doc, ok := findDocument(sh.docsMyDocs.Get(), id); ok {
			return doc, true
		}
	}
	if sh.docsSharedDocs != nil {
		if doc, ok := findDocument(sh.docsSharedDocs.Get(), id); ok {
			return doc, true
		}
	}
	return documents.DocumentSummary{}, false
}

// findDocument returns the document with id in list.
func findDocument(list []documents.DocumentSummary, id string) (documents.DocumentSummary, bool) {
	for _, doc := range list {
		if doc.Id == id {
			return doc, true
		}
	}
	return documents.DocumentSummary{}, false
}

// docsDocumentTitle returns the title a document row and the page view show:
// the document's title, trimmed, or LobeHub's "Untitled".
func docsDocumentTitle(doc documents.DocumentSummary) string {
	if doc.Title != nil {
		if title := strings.TrimSpace(*doc.Title); title != "" {
			return title
		}
	}
	return docsUntitledPage
}

// docsDocumentIsArtifact reports whether doc is a self-contained HTML page
// rather than a rich-text document; LobeHub gives those the globe icon.
func docsDocumentIsArtifact(doc documents.DocumentSummary) bool {
	return doc.FileType == "custom/html"
}

// docsCoverFill returns the card cover's colour for kb: the gradient preset
// its stored cover names, or the preset its id seeds when it names none
// (LibraryCover's resolveLibraryCover), blended between the preset's two
// colours.
func docsCoverFill(kb knowledgebases.KnowledgeBaseListItem) s.Color {
	preset := docsCoverPresets[docsDefaultCover(kb.Id)]
	if kb.Settings != nil {
		if cover, ok := (*kb.Settings)["cover"].(string); ok {
			if id, isPreset := strings.CutPrefix(cover, "preset:"); isPreset {
				for _, p := range docsCoverPresets {
					if p.id == id {
						preset = p
						break
					}
				}
			}
		}
	}
	return preset.from.Mix(preset.to, 0.5)
}

// docsDefaultCover returns the index of the cover preset a knowledge base
// without a stored cover takes: hashSeed(id) % len, as LibraryCover's
// defaultCoverPreset computes it (the string hash of *31 in a signed 32-bit
// integer, made positive).
func docsDefaultCover(seed string) int {
	var h int32
	for i := 0; i < len(seed); i++ {
		h = h*31 + int32(seed[i])
	}
	n := int64(h)
	if n < 0 {
		n = -n
	}
	return int(n % int64(len(docsCoverPresets)))
}

// docsUpdatedText words a knowledge base's updatedAt as the card under its
// name does: LobeHub's docs.library.updatedAt with dayjs.fromNow()'s span
// ("a month ago", "3 days ago", ...), prefixed "Updated ".
func docsUpdatedText(updatedAt, now time.Time) string {
	return docsLibraryUpdatedPrefix + relativeTimeDefault(updatedAt, now)
}

// relativeTimeDefault words the span from now to t as dayjs's fromNow() with
// the English locale does (relativeTime's thresholds): seconds to 44, a
// minute to 89 seconds, minutes to 44, an hour to 89 minutes, hours to 21, a
// day to 35 hours, days to 25, a month to 45 days, months to 10, a year to
// 17 months, and years after. A span behind now reads "... ago", one ahead
// "in ...".
func relativeTimeDefault(t, now time.Time) string {
	diff := t.Sub(now)
	past := diff <= 0
	abs := diff
	if abs < 0 {
		abs = -abs
	}
	var phrase string
	switch {
	case abs < 45*time.Second:
		phrase = "a few seconds"
	case abs < 90*time.Second:
		phrase = "a minute"
	case abs < 45*time.Minute:
		phrase = pluralSpan(int(roundTo(abs, time.Minute)), "minute", "a")
	case abs < 90*time.Minute:
		phrase = "an hour"
	case abs < 22*time.Hour:
		phrase = pluralSpan(int(roundTo(abs, time.Hour)), "hour", "an")
	case abs < 36*time.Hour:
		phrase = "a day"
	case abs < 26*24*time.Hour:
		phrase = pluralSpan(int(roundTo(abs, 24*time.Hour)), "day", "a")
	case abs < 46*24*time.Hour:
		phrase = "a month"
	case abs < 11*30*24*time.Hour:
		phrase = pluralSpan(int(roundTo(abs, 30*24*time.Hour)), "month", "a")
	case abs < 18*30*24*time.Hour:
		phrase = "a year"
	default:
		phrase = pluralSpan(int(roundTo(abs, 365*24*time.Hour)), "year", "a")
	}
	if past {
		return phrase + " ago"
	}
	return "in " + phrase
}

// roundTo returns abs's span in units of unit, rounded to the nearest whole
// as dayjs's Math.round does.
func roundTo(abs, unit time.Duration) float64 {
	return float64(abs)/float64(unit) + 0.5
}

// docsTimeout is how long a Docs list request may take before it fails.
const docsTimeout = 30 * time.Second

// errDocsUnauthorized marks a 401 answer: the access token was refused.
var errDocsUnauthorized = errors.New("unauthorized")

// docsError is a failed Docs list request: what could not be loaded and why.
type docsError struct {
	what    string
	status  int
	message string
	cause   error
}

// Error says what could not be loaded and why, as the session's list errors
// word it.
func (e *docsError) Error() string {
	msg := "Could not load " + e.what
	if e.status != 0 {
		msg += fmt.Sprintf(": HTTP %d", e.status)
		if text := http.StatusText(e.status); text != "" {
			msg += " " + text
		}
		if e.message != "" {
			msg += ": " + e.message
		}
	}
	if e.cause != nil {
		msg += ": " + e.cause.Error()
	}
	return msg
}

// Unwrap makes errors.Is(err, errDocsUnauthorized) hold for a 401 answer,
// and matches the underlying failure of a request that got no answer.
func (e *docsError) Unwrap() error {
	if e.status == http.StatusUnauthorized {
		return errDocsUnauthorized
	}
	return e.cause
}

// fetchDocsLists reads the Docs surface's two lists with the signed-in
// server's access token: the knowledge bases (KnowledgeBasesList) and the
// user's own documents (DocumentsList with creator=self). A 401 refreshes
// the token once and retries.
func fetchDocsLists(svc *auth.Service) (bases []knowledgebases.KnowledgeBaseListItem, docs []documents.DocumentSummary, err error) {
	bases, err = fetchKnowledgeBases(svc)
	if err != nil {
		return nil, nil, err
	}
	docs, err = fetchDocuments(svc, documents.Self)
	if err != nil {
		return nil, nil, err
	}
	return bases, docs, nil
}

// fetchSharedDocs reads the documents teammates shared in the workspace:
// DocumentsList with creator=others.
func fetchSharedDocs(svc *auth.Service) ([]documents.DocumentSummary, error) {
	return fetchDocuments(svc, documents.Others)
}

// fetchKnowledgeBases reads the first page of the knowledge bases.
func fetchKnowledgeBases(svc *auth.Service) ([]knowledgebases.KnowledgeBaseListItem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), docsTimeout)
	defer cancel()
	list, err := knowledgeBasesAttempt(ctx, svc)
	if err != nil && errors.Is(err, errDocsUnauthorized) && ctx.Err() == nil {
		if rerr := svc.Refresh(ctx); rerr != nil {
			return nil, rerr
		}
		list, err = knowledgeBasesAttempt(ctx, svc)
	}
	return list, err
}

// knowledgeBasesAttempt requests GET /api/v1/knowledge-bases with the
// current access token.
func knowledgeBasesAttempt(ctx context.Context, svc *auth.Service) ([]knowledgebases.KnowledgeBaseListItem, error) {
	bearer, err := docsBearer(ctx, svc)
	if err != nil {
		return nil, err
	}
	client, err := knowledgebases.NewClientWithResponses(svc.ServerURL(),
		knowledgebases.WithHTTPClient(&http.Client{Timeout: docsTimeout}),
		knowledgebases.WithRequestEditorFn(bearer))
	if err != nil {
		return nil, &docsError{what: "knowledge bases", cause: err}
	}
	resp, err := client.KnowledgeBasesListWithResponse(ctx, nil)
	if err != nil {
		return nil, &docsError{what: "knowledge bases", cause: err}
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, docsResponseError("knowledge bases", resp.StatusCode(), resp.Body)
	}
	return resp.JSON200.Data.KnowledgeBases, nil
}

// fetchDocuments reads a page of documents: the caller's own (creator self)
// or what other members shared (creator others), as LobeHub's Docs sidebar
// sections query them — authored pages outside every knowledge base, most
// recently updated first.
func fetchDocuments(svc *auth.Service, creator documents.DocumentsListParamsCreator) ([]documents.DocumentSummary, error) {
	ctx, cancel := context.WithTimeout(context.Background(), docsTimeout)
	defer cancel()
	list, err := documentsAttempt(ctx, svc, creator)
	if err != nil && errors.Is(err, errDocsUnauthorized) && ctx.Err() == nil {
		if rerr := svc.Refresh(ctx); rerr != nil {
			return nil, rerr
		}
		list, err = documentsAttempt(ctx, svc, creator)
	}
	return list, err
}

// documentsAttempt requests GET /api/v1/documents with the current access
// token and the Docs section's query.
func documentsAttempt(ctx context.Context, svc *auth.Service, creator documents.DocumentsListParamsCreator) ([]documents.DocumentSummary, error) {
	bearer, err := docsBearer(ctx, svc)
	if err != nil {
		return nil, err
	}
	client, err := documents.NewClientWithResponses(svc.ServerURL(),
		documents.WithHTTPClient(&http.Client{Timeout: docsTimeout}),
		documents.WithRequestEditorFn(bearer))
	if err != nil {
		return nil, &docsError{what: "documents", cause: err}
	}
	resp, err := client.DocumentsListWithResponse(ctx, docsDocumentParams(creator))
	if err != nil {
		return nil, &docsError{what: "documents", cause: err}
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return nil, docsResponseError("documents", resp.StatusCode(), resp.Body)
	}
	return resp.JSON200.Data.Items, nil
}

// docsDocumentParams returns the DocumentsList query the Docs sidebar's
// sections make in LobeHub: authored pages (sourceTypes api) of the page
// file types, outside every knowledge base (standaloneOnly), newest updated
// first, the section's 20 rows.
func docsDocumentParams(creator documents.DocumentsListParamsCreator) *documents.DocumentsListParams {
	sortBy := documents.UpdatedAt
	standalone := documents.DocumentsListParamsStandaloneOnlyTrue
	fileTypes := "custom/document,custom/html,application/pdf"
	sourceTypes := "api"
	limit := 20
	return &documents.DocumentsListParams{
		Creator:        &creator,
		FileTypes:      &fileTypes,
		Limit:          &limit,
		SortBy:         &sortBy,
		SourceTypes:    &sourceTypes,
		StandaloneOnly: &standalone,
	}
}

// docsBearer returns the request editor that sends Authorization: Bearer
// <token> with svc's current access token.
func docsBearer(ctx context.Context, svc *auth.Service) (func(context.Context, *http.Request) error, error) {
	token, err := svc.AccessToken(ctx)
	if err != nil {
		return nil, err
	}
	return func(_ context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Bearer "+token)
		return nil
	}, nil
}

// docsResponseError builds the error for a Docs list answer that is not the
// 200 the client expected: the server's message when it sent one, with the
// HTTP status. A 401 is a *docsError matching errDocsUnauthorized.
func docsResponseError(what string, status int, body []byte) *docsError {
	if status == http.StatusOK {
		return &docsError{what: what, cause: errors.New("the server sent no data")}
	}
	e := &docsError{what: what, status: status}
	var env struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(body, &env) == nil {
		switch {
		case strings.TrimSpace(env.Message) != "":
			e.message = strings.TrimSpace(env.Message)
		case strings.TrimSpace(env.Error) != "":
			e.message = strings.TrimSpace(env.Error)
		}
	}
	return e
}
