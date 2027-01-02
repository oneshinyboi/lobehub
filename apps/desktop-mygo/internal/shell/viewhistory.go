package shell

import (
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
)

// viewState identifies a place the shell shows: the sidebar section and, in
// the Agents section with a chat open, the agent and the chat's active
// conversation tab, and in the Library section the Docs surface's place. An
// empty agent is no open chat (the Agents list, or any other section's
// content); an empty tab is the chat's new-chat view with no active tab, and
// chatTabNewID is the New chat tab. docs is the Docs surface's section key
// ("home", "drive", "library", "works") or the view an opened item shows
// ("page", "kb"), and docsItem that document or knowledge base's id ("" for
// a section).
type viewState struct {
	section  string
	agent    string
	tab      string
	docs     string
	docsItem string
}

// initChrome sets up the title bar's state: the view history at the
// section the shell opens on, the Back and Forward enabled signals (both
// off), the zoom percentage (100), and the window title (the brand alone).
func (sh *Shell) initChrome() {
	sh.zoom = ui.NewSignal(zoomDefault)
	sh.canBack = ui.NewSignal(false)
	sh.canForward = ui.NewSignal(false)
	sh.windowTitle = ui.NewSignal(Brand)
	sh.nav = []viewState{{section: DefaultID}}
	sh.navAt = 0
	sh.agentTrail = []agentTrailEntry{{section: DefaultID}}
}

// bindChrome follows the view the shell shows and its document title: every
// view change is recorded into the app's view history, and the window's
// title is put on the OS window. It runs once, when the view is made.
func (sh *Shell) bindChrome() {
	ui.Watch(sh.currentView, func(v, _ viewState) { sh.recordView(v) })
	ui.Watch(sh.documentTitle, func(title, _ string) { sh.applyWindowTitle(title) })
}

// currentView returns the view the shell shows now, reading the signals it
// follows: the sidebar section, in the Agents section with a chat open the
// agent and the chat's active conversation tab, and in the Library section
// the Docs surface's place.
func (sh *Shell) currentView() viewState {
	v := viewState{section: sh.selected.Get()}
	if isDocsSection(v.section) {
		v.docs, v.docsItem = sh.docsRoute()
		return v
	}
	if v.section != "agents" || sh.chatOpen == nil || !sh.chatOpen.Get() {
		return v
	}
	v.agent = sh.chatAgentId
	if sh.chatAgentID != nil {
		v.agent = sh.chatAgentID.Get()
	}
	if sh.chatTabActive != nil {
		v.tab = sh.chatTabActive.Get()
	}
	return v
}

// currentViewPeek returns the view the shell shows now without following
// any signal: for the history's maintenance and its navigation.
func (sh *Shell) currentViewPeek() viewState {
	v := viewState{section: sh.selected.Peek()}
	if isDocsSection(v.section) {
		if sh.docsSection != nil {
			v.docs = sh.docsSection.Peek()
		}
		if sh.docsItem != nil && (v.docs == docsSectionPage || v.docs == docsSectionBase) {
			v.docsItem = sh.docsItem.Peek()
		}
		return v
	}
	if v.section != "agents" || sh.chatOpen == nil || !sh.chatOpen.Peek() {
		return v
	}
	v.agent = sh.chatAgentId
	if sh.chatTabActive != nil {
		v.tab = sh.chatTabActive.Peek()
	}
	return v
}

// showable reports whether the shell can show the view v: every section
// can, an agent's chat when the agent is loaded, and its conversation tab
// when the agent still has that tab open.
func (sh *Shell) showable(v viewState) bool {
	if v.section != "agents" || v.agent == "" {
		return true
	}
	if sh.chatOpen == nil {
		return false
	}
	if _, ok := sh.agentByID(v.agent); !ok {
		return false
	}
	if v.tab == "" {
		return true
	}
	st := sh.chatTabsByAgent[v.agent]
	return st != nil && tabIndex(st, v.tab) >= 0
}

// navTarget returns the index of the history entry a Back (-1) or Forward
// (+1) press shows: the nearest entry in that direction that can be shown
// and differs from the view shown now, or -1 when there is none. Entries
// whose tab was closed, or whose agent is gone, are skipped, so an enabled
// Back or Forward always changes the view.
func (sh *Shell) navTarget(direction int) int {
	if direction == 0 || len(sh.nav) == 0 {
		return -1
	}
	cur := sh.currentViewPeek()
	at := sh.navAt
	if at < 0 {
		at = 0
	}
	if at >= len(sh.nav) {
		at = len(sh.nav) - 1
	}
	for i := at + direction; i >= 0 && i < len(sh.nav); i += direction {
		target := sh.nav[i]
		if target == cur || !sh.showable(target) {
			continue
		}
		return i
	}
	return -1
}

// recordView records v as the view the shell now shows: an entry after the
// one shown, discarding the entries forward of it. A view equal to the one
// shown records nothing, so a change that keeps the view leaves the history
// as it was.
func (sh *Shell) recordView(v viewState) {
	sh.recordAgentTrail(v)
	if len(sh.nav) == 0 {
		sh.nav = []viewState{v}
		sh.navAt = 0
		sh.syncChrome()
		return
	}
	if sh.navAt < 0 {
		sh.navAt = 0
	}
	if sh.navAt >= len(sh.nav) {
		sh.navAt = len(sh.nav) - 1
	}
	if sh.nav[sh.navAt] == v {
		sh.syncChrome()
		return
	}
	sh.nav = append(sh.nav[:sh.navAt+1], v)
	sh.navAt = len(sh.nav) - 1
	sh.syncChrome()
}

// syncChrome publishes what the view history allows: whether Back has an
// entry behind the view shown and Forward one ahead that can be shown and
// changes the view.
func (sh *Shell) syncChrome() {
	if sh.canBack != nil {
		sh.canBack.Set(sh.navTarget(-1) >= 0)
	}
	if sh.canForward != nil {
		sh.canForward.Set(sh.navTarget(1) >= 0)
	}
}

// canGoBack reports, for a binding, whether the view history has an entry
// behind the view shown: whether Back is enabled.
func (sh *Shell) canGoBack() bool {
	return sh.canBack != nil && sh.canBack.Get()
}

// canGoForward reports, for a binding, whether the view history has an
// entry ahead of the view shown: whether Forward is enabled.
func (sh *Shell) canGoForward() bool {
	return sh.canForward != nil && sh.canForward.Get()
}

// goBack shows the previous view of the app's history: the title bar's
// Back.
func (sh *Shell) goBack() { sh.goHistory(-1) }

// goForward shows the next view of the app's history: the title bar's
// Forward.
func (sh *Shell) goForward() { sh.goHistory(1) }

// goHistory shows the nearest entry of the history in direction (-1 for
// Back, +1 for Forward) that the shell can show and that differs from the
// view shown now.
func (sh *Shell) goHistory(direction int) {
	i := sh.navTarget(direction)
	if i < 0 {
		sh.syncChrome()
		return
	}
	if !sh.restoreView(sh.nav[i]) {
		sh.syncChrome()
		return
	}
	sh.navAt = i
	sh.syncChrome()
}

// restoreView shows v: the sidebar section, in the Library section the Docs
// surface's place, and in the Agents section the chat open on the agent with
// its active conversation tab. It reports whether v could be shown: a chat
// whose agent is gone, or whose conversation tab was closed, cannot.
func (sh *Shell) restoreView(v viewState) bool {
	if !sh.showable(v) {
		return false
	}
	if v.section != "agents" || v.agent == "" {
		if isDocsSection(v.section) {
			if sh.docsSection != nil {
				sh.docsSection.Set(v.docs)
			}
			if sh.docsItem != nil {
				sh.docsItem.Set(v.docsItem)
			}
			// A restored Docs place keeps its own section: the sidebar
			// selection watch would otherwise land it on the shell
			// section's starting section.
			if sh.selected != nil && sh.selected.Peek() != v.section {
				sh.docsRestoredSel = v.section
			}
		}
		if sh.selected != nil {
			sh.selected.Set(v.section)
		}
		if v.section == "agents" && sh.chatOpen != nil && sh.chatOpen.Peek() {
			sh.closeChat()
		}
		return true
	}
	a, ok := sh.agentByID(v.agent)
	if !ok {
		return false
	}
	if sh.selected != nil {
		sh.selected.Set(v.section)
	}
	if !sh.chatOpen.Peek() || sh.chatAgentId != v.agent {
		sh.openChat(a)
	}
	if sh.chatAgentId != v.agent {
		return false
	}
	sh.showTab(v.tab)
	return true
}

// forgetTab takes the agent's tab tabId out of the view history: its tab
// closed or its conversation was deleted, so the shell can no longer show
// the entries that named it. The view shown stays where the entries around
// it leave it.
func (sh *Shell) forgetTab(agentId, tabId string) {
	sh.filterNav(func(v viewState) bool {
		return !(v.section == "agents" && v.agent == agentId && v.tab == tabId)
	})
}

// forgetChatViews takes the history's chat views out: signing out clears
// every agent's tabs and the agents they showed.
func (sh *Shell) forgetChatViews() {
	sh.filterNav(func(v viewState) bool {
		return !(v.section == "agents" && v.agent != "")
	})
}

// retargetTab follows a tab that took another id — the New chat tab that
// claimChatTab turns into the conversation its first send created — so the
// history's entries for it show that conversation.
func (sh *Shell) retargetTab(agentId, from, to string) {
	if from == to || len(sh.nav) == 0 {
		return
	}
	changed := false
	for i := range sh.nav {
		v := &sh.nav[i]
		if v.section == "agents" && v.agent == agentId && v.tab == from {
			v.tab = to
			changed = true
		}
	}
	if changed {
		sh.compactNav()
		sh.syncChrome()
	}
}

// filterNav rebuilds the view history without the entries keep turns down:
// the entry where the history stood stays when it is kept, otherwise the
// closest kept entry before it takes its place, and consecutive entries of
// the same view collapse to one.
func (sh *Shell) filterNav(keep func(viewState) bool) {
	if len(sh.nav) == 0 {
		sh.syncChrome()
		return
	}
	cur := sh.navAt
	if cur < 0 {
		cur = 0
	}
	if cur >= len(sh.nav) {
		cur = len(sh.nav) - 1
	}
	next := make([]viewState, 0, len(sh.nav))
	at := 0
	for i, v := range sh.nav {
		if !keep(v) {
			continue
		}
		if i <= cur {
			at = len(next)
		}
		next = append(next, v)
	}
	if len(next) == 0 {
		sh.nav = []viewState{sh.currentViewPeek()}
		sh.navAt = 0
		sh.syncChrome()
		return
	}
	sh.nav = next
	if at >= len(next) {
		at = len(next) - 1
	}
	sh.navAt = at
	sh.compactNav()
	sh.syncChrome()
}

// compactNav collapses consecutive history entries of the same view,
// keeping navAt on the entry of the view shown.
func (sh *Shell) compactNav() {
	if len(sh.nav) == 0 {
		sh.navAt = 0
		return
	}
	if sh.navAt < 0 {
		sh.navAt = 0
	}
	if sh.navAt >= len(sh.nav) {
		sh.navAt = len(sh.nav) - 1
	}
	out := make([]viewState, 0, len(sh.nav))
	for i, v := range sh.nav {
		if len(out) > 0 && out[len(out)-1] == v {
			if sh.navAt >= i {
				sh.navAt--
			}
			continue
		}
		out = append(out, v)
	}
	sh.nav = out
	if sh.navAt < 0 {
		sh.navAt = 0
	}
	if sh.navAt >= len(sh.nav) {
		sh.navAt = len(sh.nav) - 1
	}
}

// agentByID returns the loaded agent with id.
func (sh *Shell) agentByID(id string) (agents.Agent, bool) {
	if sh.agentList == nil {
		return agents.Agent{}, false
	}
	for _, a := range sh.agentList.Peek() {
		if a.Id == id {
			return a, true
		}
	}
	return agents.Agent{}, false
}

// showTab makes tab the open agent's active conversation tab and shows it:
// a saved conversation's messages load as selecting it does, chatTabNewID
// shows the New chat tab, and "" shows the new-chat view with no active
// tab.
func (sh *Shell) showTab(tab string) {
	if sh.chatTabs == nil || sh.chatAgentId == "" {
		return
	}
	if sh.chatTabActive != nil && sh.chatTabActive.Peek() == tab {
		return
	}
	if tab == "" {
		st := sh.tabState(sh.chatAgentId)
		st.active = ""
		sh.showNewChatView(sh.chatAgentId)
		sh.publishTabs(sh.chatAgentId)
		return
	}
	sh.activateTab(tab)
}

// agentTrailEntry is one step of the trail that led to the open agent's
// chat: a page — a view outside any agent's chat, named by its section — or
// an agent's chat, named by its agent id.
type agentTrailEntry struct {
	section string
	agent   string
}

// agentTrailMax is how many entries the trail keeps, dropping the oldest:
// LobeHub's MAX_STACK (50).
const agentTrailMax = 50

// recordAgentTrail records the view v in the trail that led to the open
// agent's chat, as LobeHub's backOrigin recorder does: a page — a view
// outside any agent's chat — starts a new trail; entering an agent's chat
// appends it, or cuts the trail back to the agent's earlier entry when the
// agent is already on the trail, so hopping between two agents and back
// leaves toward the page they were opened from.
func (sh *Shell) recordAgentTrail(v viewState) {
	if v.section == "agents" && v.agent != "" {
		for i := len(sh.agentTrail) - 1; i >= 0; i-- {
			if sh.agentTrail[i].agent == v.agent {
				sh.agentTrail = sh.agentTrail[:i+1]
				return
			}
		}
		sh.agentTrail = append(sh.agentTrail, agentTrailEntry{section: v.section, agent: v.agent})
		if len(sh.agentTrail) > agentTrailMax {
			sh.agentTrail = sh.agentTrail[len(sh.agentTrail)-agentTrailMax:]
		}
		return
	}
	sh.agentTrail = []agentTrailEntry{{section: v.section}}
}

// agentBackOrigin returns the entry the agent sidebar's Back button goes
// to: the entry before the open agent's own in the trail — the page the
// agent was opened from, or the agent entered before this one. ok is false
// when nothing is before it (the chat opened with no trail), and Back then
// goes Home, as LobeHub's agent sidebar back falls back to the home page.
func (sh *Shell) agentBackOrigin() (agentTrailEntry, bool) {
	for i := len(sh.agentTrail) - 1; i >= 0; i-- {
		if sh.agentTrail[i].agent != sh.chatAgentId {
			continue
		}
		if i == 0 {
			return agentTrailEntry{}, false
		}
		return sh.agentTrail[i-1], true
	}
	return agentTrailEntry{}, false
}
