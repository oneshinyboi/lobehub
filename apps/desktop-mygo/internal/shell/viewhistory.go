package shell

import (
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// viewState identifies a place the shell shows — a window tab's route: the
// sidebar section and, inside it, the Docs place in the Library section
// (docs: a category key "home"/"drive"/"library"/"works", or the view an
// opened item shows — "page" for a document, "kb" for a knowledge base — with
// docsItem that item's id), the settings tab in the Settings section, and in
// the Agents section the agent and his open conversation: an empty agent is
// no open chat (the Agents directory), and an empty topic the agent's new
// chat with no conversation selected.
type viewState struct {
	section  string
	agent    string
	topic    string
	docs     string
	docsItem string
	settings string
}

// tabHistory is one tab's own view history — LobeHub's per-tab router
// history: the views the tab has shown, with at naming the one it shows now.
// The title bar's Back and Forward walk the active tab's history; switching
// tabs leaves every tab's history where it was.
type tabHistory struct {
	entries []viewState
	at      int
}

// initChrome sets up the title bar's state: the Back and Forward enabled
// signals (both off), the zoom percentage (100), the window title (the brand
// alone) and the agent trail. It runs once, from the shell's constructors.
func (sh *Shell) initChrome() {
	sh.zoom = ui.NewSignal(zoomDefault)
	sh.canBack = ui.NewSignal(false)
	sh.canForward = ui.NewSignal(false)
	sh.windowTitle = ui.NewSignal(Brand)
	sh.windowMaximized = ui.NewSignal(false)
	sh.connectionOpen = ui.NewSignal(false)
	sh.connectionShowEndpoint = ui.NewSignal(false)
	sh.connectionEndpoint = ui.NewSignal("")
	sh.connectionSignInMethod = ui.NewSignal("")
	sh.connectionSignInError = ui.NewSignal("")
	sh.signInRemaining = ui.NewSignal(0)
	sh.agentTrails = map[string][]agentTrailEntry{}
}

// bindChrome follows the view the shell shows and its document title: every
// view change updates the active tab's route and is recorded into the tab's
// history, and the window's title is put on the OS window. It runs once,
// when the view is made, after bindTabs.
func (sh *Shell) bindChrome() {
	ui.Watch(sh.currentView, func(v, _ viewState) { sh.recordView(v) })
	ui.Watch(sh.documentTitle, func(title, _ string) { sh.applyWindowTitle(title) })
}

// bindTabs connects the window tabs to the sidebar's selection: a sidebar
// click on a section lands on that section's first route — Settings opens
// its profile tab, as LobeHub's /settings redirects to /settings/profile — it
// runs ahead of the view history's currentView watch so the route recorded is
// the landing one. It runs once, when the view is made, after bindDocs.
func (sh *Shell) bindTabs() {
	ui.Watch(func() string {
		if sh.selected == nil {
			return ""
		}
		return sh.selected.Get()
	}, func(sel, _ string) {
		if sel != "settings" {
			return
		}
		// A settings route applied from a tab keeps its own settings tab.
		if tab := sh.activeTab(); tab != nil && tab.route.section == "settings" {
			return
		}
		if sh.settingsTab != nil && sh.settingsTab.Peek() != settingsTabProfile {
			sh.settingsTab.Set(settingsTabProfile)
		}
	})
}

// currentView returns the view (route) the shell shows now, reading the
// signals it follows: the sidebar section, in the Library section the Docs
// place, in the Settings section the settings tab, and in the Agents section
// with a chat open the agent and his conversation.
func (sh *Shell) currentView() viewState {
	v := viewState{section: sh.selected.Get()}
	switch {
	case isDocsSection(v.section):
		v.docs, v.docsItem = sh.docsRoute()
	case v.section == "settings":
		if sh.settingsTab != nil {
			v.settings = sh.settingsTab.Get()
		}
	case v.section == "agents":
		if sh.chatOpen != nil && sh.chatOpen.Get() {
			v.agent = sh.chatAgentId
			if sh.chatAgentID != nil {
				v.agent = sh.chatAgentID.Get()
			}
			if sh.chatRouteTopic != nil {
				v.topic = sh.chatRouteTopic.Get()
			}
		}
	}
	return v
}

// currentViewPeek returns the view the shell shows now without following any
// signal: for the history's maintenance and its navigation.
func (sh *Shell) currentViewPeek() viewState {
	v := viewState{section: sh.selected.Peek()}
	switch {
	case isDocsSection(v.section):
		if sh.docsSection != nil {
			v.docs = sh.docsSection.Peek()
		}
		if sh.docsItem != nil && (v.docs == docsSectionPage || v.docs == docsSectionBase) {
			v.docsItem = sh.docsItem.Peek()
		}
	case v.section == "settings":
		if sh.settingsTab != nil {
			v.settings = sh.settingsTab.Peek()
		}
	case v.section == "agents":
		if sh.chatOpen != nil && sh.chatOpen.Peek() {
			v.agent = sh.chatAgentId
			if sh.chatAgentID != nil {
				v.agent = sh.chatAgentID.Peek()
			}
			if sh.chatRouteTopic != nil {
				v.topic = sh.chatRouteTopic.Peek()
			}
		}
	}
	return v
}

// showable reports whether the shell can show the view v: every section
// can, and an agent's chat when the agent is loaded.
func (sh *Shell) showable(v viewState) bool {
	if v.section != "agents" || v.agent == "" {
		return true
	}
	if sh.chatOpen == nil {
		return false
	}
	_, ok := sh.agentByID(v.agent)
	return ok
}

// tabHistoryOf returns the tab id's history, nil when the tab has none yet.
func (sh *Shell) tabHistoryOf(id string) *tabHistory {
	if sh.tabHistories == nil {
		return nil
	}
	return sh.tabHistories[id]
}

// navTarget returns the index of the active tab's history entry a Back (-1)
// or Forward (+1) press shows: the nearest entry in that direction that can
// be shown and differs from the view shown now, or -1 when there is none.
// Entries whose agent is gone are skipped, so an enabled Back or Forward
// always changes the view.
func (sh *Shell) navTarget(direction int) int {
	if direction == 0 {
		return -1
	}
	h := sh.tabHistoryOf(sh.winTabActive)
	if h == nil || len(h.entries) == 0 {
		return -1
	}
	cur := sh.currentViewPeek()
	at := h.at
	if at < 0 {
		at = 0
	}
	if at >= len(h.entries) {
		at = len(h.entries) - 1
	}
	for i := at + direction; i >= 0 && i < len(h.entries); i += direction {
		target := h.entries[i]
		if target == cur || !sh.showable(target) {
			continue
		}
		return i
	}
	return -1
}

// recordView records v as the view the shell now shows: leaving the Agents
// section's chat closes the open chat (its draft is saved; the conversation
// stays in the drafts store and reloads from the server when its route is
// shown again), the view joins the active tab's history after the entry it
// shows while keeping forward entries discarded as browsing does, and the
// active tab's route and title follow v.
func (sh *Shell) recordView(v viewState) {
	sh.recordAgentTrail(v)
	if v.section != "agents" || v.agent == "" {
		if sh.chatOpen != nil && sh.chatOpen.Peek() {
			sh.closeChat()
		}
	}
	if tab := sh.activeTab(); tab != nil {
		h := sh.tabHistories[tab.id]
		if h == nil {
			h = &tabHistory{}
			sh.tabHistories[tab.id] = h
		}
		if len(h.entries) == 0 {
			h.entries = []viewState{v}
			h.at = 0
		} else {
			at := h.at
			if at < 0 {
				at = 0
			}
			if at >= len(h.entries) {
				at = len(h.entries) - 1
			}
			if h.entries[at] != v {
				h.entries = append(h.entries[:at+1], v)
				h.at = len(h.entries) - 1
			} else {
				h.at = at
			}
		}
	}
	sh.syncTabRoute(v)
	sh.recordRecentPage(v)
	sh.syncChrome()
}

// syncChrome publishes what the view history allows: whether the active
// tab's history has an entry behind the view shown and one ahead that can be
// shown and changes the view.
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

// canGoForward reports, for a binding, whether the view history has an entry
// ahead of the view shown: whether Forward is enabled.
func (sh *Shell) canGoForward() bool {
	return sh.canForward != nil && sh.canForward.Get()
}

// goBack shows the previous view of the active tab's history: the title
// bar's Back.
func (sh *Shell) goBack() { sh.goHistory(-1) }

// goForward shows the next view of the active tab's history: the title bar's
// Forward.
func (sh *Shell) goForward() { sh.goHistory(1) }

// goHistory shows the nearest entry of the active tab's history in direction
// (-1 for Back, +1 for Forward) that the shell can show and that differs
// from the view shown now.
func (sh *Shell) goHistory(direction int) {
	h := sh.tabHistoryOf(sh.winTabActive)
	i := sh.navTarget(direction)
	if i < 0 || h == nil {
		sh.syncChrome()
		return
	}
	if !sh.restoreView(h.entries[i]) {
		sh.syncChrome()
		return
	}
	h.at = i
	sh.syncChrome()
}

// restoreView shows v by applying its route to the shell's view signals. It
// reports whether v could be shown: a chat whose agent is gone cannot.
func (sh *Shell) restoreView(v viewState) bool {
	if !sh.showable(v) {
		return false
	}
	sh.applyRoute(v)
	return true
}

// applyRoute shows route r: the signals every view reads follow the place r
// names — the sidebar section, the Docs place, the settings tab, the open
// agent's chat and conversation — as showing a tab in LobeHub brings up that
// tab's route. The view watch then records the view and keeps the active
// tab's route in step.
func (sh *Shell) applyRoute(r viewState) {
	if sh.selected == nil {
		return
	}
	switch r.section {
	case "library":
		section := r.docs
		if section == "" {
			section = docsLanding(r.section)
		}
		if sh.docsSection != nil {
			sh.docsSection.Set(section)
		}
		if sh.docsItem != nil {
			item := ""
			if section == docsSectionPage || section == docsSectionBase {
				item = r.docsItem
			}
			sh.docsItem.Set(item)
		}
		// A restored Docs place keeps its own section: the sidebar
		// selection watch would otherwise land it on the section's start.
		if sh.selected.Peek() != r.section {
			sh.docsRestoredSel = r.section
		}
		sh.selected.Set(r.section)
	case "settings":
		if sh.settingsTab != nil {
			key := r.settings
			if key == "" {
				key = settingsTabProfile
			}
			sh.settingsTab.Set(key)
		}
		sh.selected.Set(r.section)
	case "agents":
		if r.agent == "" {
			if sh.chatOpen != nil && sh.chatOpen.Peek() {
				sh.closeChat()
			}
			sh.selected.Set(r.section)
			return
		}
		sh.selected.Set(r.section)
		if sh.chatOpen == nil || sh.chatAgentID == nil {
			return
		}
		if !sh.chatOpen.Peek() || sh.chatAgentId != r.agent {
			a, ok := sh.agentByID(r.agent)
			if !ok {
				a = agents.Agent{Id: r.agent}
			}
			if !sh.openAgentChat(a) {
				return
			}
		}
		if r.topic == "" {
			if sh.chatOpenTopicIdPeek() != "" {
				sh.showNewChatView(r.agent)
			}
			return
		}
		if sh.chatOpenTopicIdPeek() == r.topic {
			return
		}
		sh.saveActiveNewChatState()
		sh.selectTopic(history.Topic{Id: r.topic, Title: sh.tabTopicHint(r)})
	default:
		sh.selected.Set(r.section)
	}
}

// forgetTopicViews takes the deleted or cleared conversation topicId out of
// every tab's history: the shell can no longer show the views that named it.
// The view each tab shows stays where the entries around it leave it.
func (sh *Shell) forgetTopicViews(topicId string) {
	drop := func(v viewState) bool { return v.section == "agents" && v.topic == topicId }
	for i := range sh.winTabs {
		tab := &sh.winTabs[i]
		h := sh.tabHistoryOf(tab.id)
		if h == nil || len(h.entries) == 0 {
			continue
		}
		at := h.at
		if at < 0 {
			at = 0
		}
		if at >= len(h.entries) {
			at = len(h.entries) - 1
		}
		next := make([]viewState, 0, len(h.entries))
		nextAt := 0
		for j, v := range h.entries {
			if drop(v) {
				continue
			}
			if j <= at {
				nextAt = len(next)
			}
			next = append(next, v)
		}
		if len(next) == 0 {
			h.entries = []viewState{tab.route}
			h.at = 0
		} else {
			if nextAt >= len(next) {
				nextAt = len(next) - 1
			}
			if next[nextAt] != tab.route {
				next = append(next[:nextAt+1], append([]viewState{tab.route}, next[nextAt+1:]...)...)
			}
			h.entries = next
			h.at = nextAt
		}
		compactTabHistory(h)
	}
	sh.syncChrome()
}

// compactTabHistory collapses consecutive entries of the same view in h,
// keeping h.at on the entry of the view shown.
func compactTabHistory(h *tabHistory) {
	if h == nil || len(h.entries) == 0 {
		return
	}
	if h.at < 0 {
		h.at = 0
	}
	if h.at >= len(h.entries) {
		h.at = len(h.entries) - 1
	}
	out := make([]viewState, 0, len(h.entries))
	for i, v := range h.entries {
		if len(out) > 0 && out[len(out)-1] == v {
			if h.at >= i {
				h.at--
			}
			continue
		}
		out = append(out, v)
	}
	h.entries = out
	if h.at < 0 {
		h.at = 0
	}
	if h.at >= len(out) {
		h.at = len(out) - 1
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

// recordAgentTrail records the view v in the active tab's back-origin trail,
// as LobeHub's backOrigin recorder does per owner (the Electron tab id):
// each tab keeps its own trail, so switching tabs — showing another tab's
// route — is not a navigation of this tab and leaves this tab's trail as it
// was. A page — a view outside any agent's chat — starts a new trail;
// entering an agent's chat appends it, or cuts the trail back to the agent's
// earlier entry when the agent is already on the trail, so hopping between
// two agents and back leaves toward the page they were opened from.
func (sh *Shell) recordAgentTrail(v viewState) {
	if sh.winTabActive == "" {
		return
	}
	if sh.agentTrails == nil {
		sh.agentTrails = map[string][]agentTrailEntry{}
	}
	sh.agentTrails[sh.winTabActive] = pushAgentTrail(sh.agentTrails[sh.winTabActive], v)
}

// pushAgentTrail returns trail with the view v recorded: an agent's chat is
// appended, or the trail cut back to the agent's earlier entry, and a page
// starts a new trail; the trail keeps at most agentTrailMax entries, the
// oldest dropped.
func pushAgentTrail(trail []agentTrailEntry, v viewState) []agentTrailEntry {
	if v.section == "agents" && v.agent != "" {
		for i := len(trail) - 1; i >= 0; i-- {
			if trail[i].agent == v.agent {
				return trail[:i+1]
			}
		}
		trail = append(trail, agentTrailEntry{section: v.section, agent: v.agent})
		if len(trail) > agentTrailMax {
			trail = trail[len(trail)-agentTrailMax:]
		}
		return trail
	}
	return []agentTrailEntry{{section: v.section}}
}

// agentBackOrigin returns the entry the agent sidebar's Back button goes
// to: the entry before the open agent's own in the active tab's trail — the
// page the agent was opened from, or the agent entered before this one. ok
// is false when nothing is before it (the chat opened with no trail), and
// Back then goes Home, as LobeHub's agent sidebar back falls back to the
// home page.
func (sh *Shell) agentBackOrigin() (agentTrailEntry, bool) {
	if sh.winTabActive == "" || sh.agentTrails == nil {
		return agentTrailEntry{}, false
	}
	trail := sh.agentTrails[sh.winTabActive]
	for i := len(trail) - 1; i >= 0; i-- {
		if trail[i].agent != sh.chatAgentId {
			continue
		}
		if i == 0 {
			return agentTrailEntry{}, false
		}
		return trail[i-1], true
	}
	return agentTrailEntry{}, false
}
