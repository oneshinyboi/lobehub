package shell

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// LobeHub's tabLayout.ts strip geometry, in DIPs: a tab is at most 200 wide
// and shrinks toward 40 as more tabs share the strip, the active tab held
// at 150 while the others divide what is left so the current screen keeps a
// readable title; tabs are 2 apart, the New tab button is 26 wide with a
// gap after the last tab next to it, and the overflow control the strip
// shows when the tabs do not fit is 34 wide.
const (
	chatTabMaxWidth       = 200
	chatTabMinWidth       = 40
	chatTabActiveMinWidth = 150
	chatTabGap            = 2
	chatTabNewWidth       = 26
	chatTabNewButtonWidth = chatTabNewWidth + chatTabGap
	chatTabOverflowWidth  = 34
	// chatTabHeight is LobeHub's TAB_HEIGHT: the tab's box.
	chatTabHeight = 26
	// chatTabPadding is the room the tab's title starts after, and
	// chatTabCloseRoom the room its close button takes at its end (the 16
	// DIP button and its 2 DIP inset, beside the title's own).
	chatTabPadding   = 8
	chatTabCloseRoom = 22
	// chatTabAvatarSize is LobeHub's TAB_ICON_SIZE: the 16 DIP avatar that
	// leads every agent tab and is the whole face of a pinned pill.
	chatTabAvatarSize = 16
	// chatTabIconSize is the route icon the other tabs lead with: LobeHub's
	// 14 DIP fallback icon inside the 16 DIP box.
	chatTabIconSize = 14
	// chatTabPinnedWidth is LobeHub's PINNED_TAB_WIDTH: the 16 DIP avatar
	// with an 8 DIP inset either side.
	chatTabPinnedWidth = chatTabAvatarSize + 8*2
	// chatTabPinnedDividerMargin is LobeHub's PINNED_DIVIDER_MARGIN: the
	// 6 DIP the pinned divider stands clear of the pinned run and the flow
	// tabs, either side of its 1 DIP line (PINNED_DIVIDER_WIDTH = 13).
	chatTabPinnedDividerMargin = 6
	chatTabPinnedDividerWidth  = chatTabPinnedDividerMargin*2 + 1
	// chatTabAvatarInset is LobeHub's TAB_INLINE_INSET: where the avatar
	// leads the tab while a title shares it with it.
	chatTabAvatarInset = 8
	// chatTabTitleGap is the room between the avatar and the title.
	chatTabTitleGap = 6
	// chatTabEndPadding is the tab's padding at its end while no close
	// control shows (LobeHub's tab end padding).
	chatTabEndPadding = 6
	// chatTabClosedGroupLimit is LobeHub's CLOSED_TAB_GROUPS_LIMIT: how
	// many closed tabs' groups the window's closed stack keeps, the oldest
	// dropped past it.
	chatTabClosedGroupLimit = 20
)

// chatTab is one tab of the window's strip: its id, the title the tab
// shows, whether it is pinned, and the route (the screen) it shows — a tab
// is a route in LobeHub's tab store, and navigating inside it changes its
// route in place.
type chatTab struct {
	id     string
	title  string
	pinned bool
	route  viewState
}

// chatClosedTab is one tab as it stood when a close took it — LobeHub's
// ClosedTab: the route it showed, the title it showed, whether it was
// pinned, whether it was the active tab, and its place in the strip. A
// close records the tabs it closed as one group on the window's closed
// stack so Reopen closed tab can put them back where they stood.
type chatClosedTab struct {
	route     viewState
	title     string
	pinned    bool
	wasActive bool
	index     int
}

// chatNewState is an agent's unsaved new chat view kept while its route is
// not shown: the messages sent in it before any topic was created, the send
// that last failed and the error line. The composer text is a draft like
// any other conversation's and lives in the drafts store.
type chatNewState struct {
	messages []*chatMessage
	failed   *chatFailedAttempt
	err      string
}

// initChatTabs sets up the window's tab state: the visible signals — a
// drag's candidate drop among them — the open tabs with their active tab,
// one per-tab history, the closed stack and the per-agent unsaved new chat
// views. A window opens on one Home tab, as LobeHub's boot seeds a tab for
// the launch url. It runs once, from the shell's constructors.
func (sh *Shell) initChatTabs() {
	sh.chatTabs = ui.NewSignalFunc[[]chatTab](nil, nil)
	sh.chatTabActive = ui.NewSignal("")
	sh.chatTabOverflowOpen = ui.NewSignal(false)
	sh.chatTabDrop = ui.NewSignal(chatTabDrop{})
	sh.tabHistories = map[string]*tabHistory{}
	sh.winNewChat = map[string]chatNewState{}
	sh.topicTitles = map[string]string{}
	home := viewState{section: DefaultID}
	tab := chatTab{id: sh.nextTabID(), title: sh.tabTitleFor(home, ""), route: home}
	sh.winTabs = []chatTab{tab}
	sh.winTabActive = tab.id
	sh.tabHistories[tab.id] = &tabHistory{entries: []viewState{home}, at: 0}
	sh.publishTabs()
}

// nextTabID returns the id the next tab takes: a window-unique id, as
// LobeHub's generated tab ids are (a tab's identity is its id, not its
// route — New tab always adds a fresh tab, even for a route another tab
// already shows).
func (sh *Shell) nextTabID() string {
	sh.winTabSeq++
	return "tab-" + strconv.Itoa(sh.winTabSeq)
}

// tabIndexByID returns the place of id in the window's tabs, -1 when no
// tab has it.
func (sh *Shell) tabIndexByID(id string) int {
	for i := range sh.winTabs {
		if sh.winTabs[i].id == id {
			return i
		}
	}
	return -1
}

// activeTab returns the active tab, nil when the window has none.
func (sh *Shell) activeTab() *chatTab {
	at := sh.tabIndexByID(sh.winTabActive)
	if at < 0 {
		return nil
	}
	return &sh.winTabs[at]
}

// publishTabs mirrors the window's tab state into the visible signals: the
// tabs in order and the active tab's id.
func (sh *Shell) publishTabs() {
	if sh.chatTabs != nil {
		sh.chatTabs.Set(append([]chatTab(nil), sh.winTabs...))
	}
	if sh.chatTabActive != nil {
		sh.chatTabActive.Set(sh.winTabActive)
	}
}

// syncTabRoute makes v the active tab's route: the tab's title follows its
// route's meta title (the cached title is a fallback while the route's data
// is not loaded) and the strip is published when anything changed.
func (sh *Shell) syncTabRoute(v viewState) {
	tab := sh.activeTab()
	if tab == nil {
		return
	}
	changed := false
	if tab.route != v {
		tab.route = v
		tab.title = sh.tabTitleFor(v, "")
		changed = true
	} else if title := sh.tabTitleFor(v, tab.title); title != tab.title {
		tab.title = title
		changed = true
	}
	if changed {
		sh.publishTabs()
	}
}

// syncTabTitles recomputes every tab's title from its route and the loaded
// data, publishing the strip when any title changed: for data that names
// tabs arriving (conversations, agents, Docs lists).
func (sh *Shell) syncTabTitles() {
	changed := false
	for i := range sh.winTabs {
		title := sh.tabTitleFor(sh.winTabs[i].route, sh.winTabs[i].title)
		if title != sh.winTabs[i].title {
			sh.winTabs[i].title = title
			changed = true
		}
	}
	if changed {
		sh.publishTabs()
	}
	sh.syncClockTitles()
}

// joinTabTitle composes a conversation tab's title as LobeHub's
// AgentDynamicMeta does: the conversation's title and the agent's display
// name joined with " · ", either left out when empty.
func joinTabTitle(topicTitle, agentTitle string) string {
	parts := make([]string, 0, 2)
	if title := strings.TrimSpace(topicTitle); title != "" {
		parts = append(parts, title)
	}
	if title := strings.TrimSpace(agentTitle); title != "" {
		parts = append(parts, title)
	}
	return strings.Join(parts, " · ")
}

// tabAgentTitle returns the display name of the agent with id from the
// loaded agent list, "" when the list does not hold it.
func (sh *Shell) tabAgentTitle(agentId string) string {
	if a, ok := sh.agentByID(agentId); ok {
		return sessionAgentTitle(a)
	}
	return ""
}

// tabTopicTitle returns the conversation topicId's own title as the loaded
// conversations carry it ("" for an untitled conversation) and whether it
// could be read: the open agent's loaded list, or the open chat's title
// while that conversation is the one the chat shows.
func (sh *Shell) tabTopicTitle(agentId, topicId string) (string, bool) {
	if sh.chatTopics != nil && agentId == sh.chatAgentId {
		for _, t := range sh.chatTopics.Peek() {
			if t.Id == topicId {
				return strings.TrimSpace(t.Title), true
			}
		}
	}
	if title, ok := sh.topicTitles[topicId]; ok {
		return title, true
	}
	if agentId == sh.chatAgentId && sh.chatOpenTopicIdPeek() == topicId && sh.chatTitle != nil {
		if title := strings.TrimSpace(sh.chatTitle.Peek()); title != "" && title != sh.chatAgentTitle {
			return title, true
		}
	}
	return "", false
}

// rememberTopicTitle records a conversation's title in the window's topic
// title cache, used by tab titles while the agent's list is not loaded.
func (sh *Shell) rememberTopicTitle(id, title string) {
	if id == "" || sh.topicTitles == nil {
		return
	}
	sh.topicTitles[id] = strings.TrimSpace(title)
}

// tabTopicHint returns the conversation's title for selectTopic when a tab's
// conversation route is shown: the loaded conversation's title, or the one
// the tab's cached title carries ("<topic> · <agent>", or the agent's name
// alone for an untitled conversation).
func (sh *Shell) tabTopicHint(r viewState) string {
	if _, _, ok := sh.tabRouteConversation(r); ok {
		if title, found := sh.tabTopicTitle(r.agent, r.topic); found {
			return title
		}
	}
	tab := sh.activeTab()
	if tab == nil {
		return ""
	}
	agentTitle := sh.tabAgentTitle(r.agent)
	title := tab.title
	if agentTitle != "" {
		if suffix := " · " + agentTitle; strings.HasSuffix(title, suffix) {
			return strings.TrimSuffix(title, suffix)
		}
		if title == agentTitle {
			return ""
		}
	}
	return title
}

// tabRouteConversation is a small helper reporting whether r names a saved
// conversation (an agent's topic) and returning its agent and topic.
func (sh *Shell) tabRouteConversation(r viewState) (string, string, bool) {
	if r.section == "agents" && r.agent != "" && r.topic != "" {
		return r.agent, r.topic, true
	}
	return "", "", false
}

// tabTitleFor returns the title the tab showing route r shows, as LobeHub's
// resolveTab resolves a tab's title from its route meta: the screen's own
// title — Home, Agents, the Docs section or item, the settings tab, the
// agent's name for an agent route and "<topic> · <agent>" for a conversation
// — with cached as the fallback while the route's data is not loaded.
func (sh *Shell) tabTitleFor(r viewState, cached string) string {
	switch r.section {
	case "chats":
		return "Home"
	case "agents":
		if r.agent == "" {
			return "Agents"
		}
		agentTitle := sh.tabAgentTitle(r.agent)
		if r.topic == "" {
			if agentTitle != "" {
				return agentTitle
			}
			if cached != "" {
				return cached
			}
			return "Chat"
		}
		if topicTitle, ok := sh.tabTopicTitle(r.agent, r.topic); ok {
			return joinTabTitle(topicTitle, agentTitle)
		}
		if cached != "" {
			return cached
		}
		return joinTabTitle("", agentTitle)
	case "library":
		switch r.docs {
		case docsSectionPage:
			if doc, ok := sh.docsDocumentByIDPeek(r.docsItem); ok {
				return docsDocumentTitle(doc)
			}
			if cached != "" {
				return cached
			}
			return "Pages"
		case docsSectionBase:
			if kb, ok := sh.docsBaseByIDPeek(r.docsItem); ok && strings.TrimSpace(kb.Name) != "" {
				return kb.Name
			}
			if cached != "" {
				return cached
			}
			return "Knowledge base"
		case docsSectionDrive:
			return docsDriveTitle
		case docsSectionLibrary:
			return "Knowledge base"
		case docsSectionWorks:
			return docsWorksTitle
		case docsSectionSandbox:
			return docsSandboxTitle
		case docsSectionArtboards:
			return docsArtboardsTitle
		default:
			return docsBreadcrumbTitle
		}
	case "settings":
		if r.settings == "" || r.settings == settingsTabProfile {
			return settingsProfileLabel
		}
		if tab, ok := settingsTabByKey(r.settings); ok {
			return tab.label
		}
		return settingsProfileLabel
	}
	return Brand
}

// chatTabLayout is the strip's allocation for the window's tabs at the width
// the strip measured: read in the bindings of the strip, it follows the
// tabs, the active tab, the strip's width and a drag's candidate drop.
func (sh *Shell) chatTabLayout() chatTabStrip {
	if sh.chatTabs == nil || sh.chatTabActive == nil {
		return chatTabStrip{}
	}
	tabs := sh.chatTabStripOrder()
	if len(tabs) == 0 {
		return chatTabStrip{}
	}
	width := float32(0)
	if sh.chatTabsSize != nil {
		width = sh.chatTabsSize.Get().Width
	}
	return layoutChatTabs(tabs, sh.chatTabActive.Get(), width)
}

// chatTabStripOrder is the tabs the strip lays out: the window's tabs in
// strip order, with a drag's candidate drop placed over them while a drag
// previews one — LobeHub's stripOrder, where the dragged tab leaves the
// order and goes back at the candidate's slot, in the run the candidate
// puts it, the others closing up around it.
func (sh *Shell) chatTabStripOrder() []chatTab {
	tabs := sh.chatTabs.Get()
	if sh.chatTabDrop == nil {
		return tabs
	}
	drop := sh.chatTabDrop.Get()
	if drop.id == "" {
		return tabs
	}
	rest := make([]chatTab, 0, len(tabs))
	moved, found := chatTab{}, false
	for _, t := range tabs {
		if t.id == drop.id {
			moved, found = t, true
			continue
		}
		rest = append(rest, t)
	}
	if !found {
		return tabs
	}
	moved.pinned = drop.pinned
	at := min(max(drop.toIndex, 0), len(rest))
	next := make([]chatTab, 0, len(tabs))
	next = append(next, rest[:at]...)
	next = append(next, moved)
	next = append(next, rest[at:]...)
	return next
}

// chatTabStripRow is one row of the strip's list: a tab with the width the
// layout gives it, or the divider that marks the end of the pinned run while
// any tab is pinned.
type chatTabStripRow struct {
	key     chatTabRowKey
	tab     chatTab
	width   float32
	divider bool
}

// chatTabRowKey keys one row of the strip's list: a tab's id, or the pinned
// divider.
type chatTabRowKey struct {
	id      string
	divider bool
}

// chatTabStripRows is the strip's list in strip order: the pinned run, the
// divider while any tab is pinned, then the flow tabs the strip shows.
// LobeHub's strip is one keyed list for pinned and flowing tabs alike, so a
// tab crossing between the runs keeps its row.
func (sh *Shell) chatTabStripRows() []chatTabStripRow {
	strip := sh.chatTabLayout()
	rows := make([]chatTabStripRow, 0, len(strip.pinned)+len(strip.visible)+1)
	for _, p := range strip.pinned {
		rows = append(rows, chatTabStripRow{key: chatTabRowKey{id: p.tab.id}, tab: p.tab, width: p.width})
	}
	if strip.showDivider {
		rows = append(rows, chatTabStripRow{key: chatTabRowKey{divider: true}, divider: true})
	}
	for _, p := range strip.visible {
		rows = append(rows, chatTabStripRow{key: chatTabRowKey{id: p.tab.id}, tab: p.tab, width: p.width})
	}
	return rows
}

// activateTab makes the tab id the active tab and shows its route: the
// window shows the screen the tab holds — its section, Docs place, settings
// tab or agent conversation — as switching to a tab's router shows its route
// in LobeHub. The tab's own history stays as it was, so Back and Forward
// walk the tab's views.
func (sh *Shell) activateTab(id string) {
	at := sh.tabIndexByID(id)
	if at < 0 {
		return
	}
	tab := sh.winTabs[at]
	if id == sh.winTabActive && tab.route == sh.currentViewPeek() {
		sh.publishTabs()
		return
	}
	if sh.winTabActive != id {
		sh.closeChatTabOverflow()
		sh.finishChatTabDrag(false)
		sh.winTabActive = id
	}
	h := sh.tabHistories[id]
	if h == nil || len(h.entries) == 0 {
		sh.tabHistories[id] = &tabHistory{entries: []viewState{tab.route}, at: 0}
	} else {
		if h.at < 0 {
			h.at = 0
		}
		if h.at >= len(h.entries) {
			h.at = len(h.entries) - 1
		}
		h.entries[h.at] = tab.route
	}
	sh.publishTabs()
	sh.applyRoute(tab.route)
	sh.syncChrome()
}

// newTab is the strip's + button (New tab): LobeHub's addNewTab('/') — it
// appends a fresh Home tab at the end of the strip, even when the window
// already has a Home tab, and makes it the active tab, so the window shows
// Home while the tab the user was on stays in the strip.
func (sh *Shell) newTab() {
	sh.finishChatTabDrag(false)
	route := viewState{section: DefaultID}
	tab := chatTab{id: sh.nextTabID(), title: sh.tabTitleFor(route, ""), route: route}
	sh.winTabs = append(sh.winTabs, tab)
	sh.tabHistories[tab.id] = &tabHistory{entries: []viewState{route}, at: 0}
	sh.activateTab(tab.id)
}

// closeTab closes the tab with id: an inactive tab leaves the active tab and
// the screen as they are; the active tab makes its neighbour active — the
// next tab to the right, else the one to the left — and shows that tab's
// route. A lone tab is not closable (LobeHub's isTabClosable), so closing the
// window's only tab does nothing. The close is recorded as a closed group on
// the window's closed stack so Reopen closed tab can bring it back.
func (sh *Shell) closeTab(id string) {
	at := sh.tabIndexByID(id)
	if at < 0 || len(sh.winTabs) <= 1 {
		return
	}
	sh.rememberClosed([]int{at})
	wasActive := sh.winTabActive == id
	next := ""
	if wasActive {
		if at+1 < len(sh.winTabs) {
			next = sh.winTabs[at+1].id
		} else if at > 0 {
			next = sh.winTabs[at-1].id
		}
	}
	closed := sh.winTabs[at]
	sh.winTabs = append(sh.winTabs[:at], sh.winTabs[at+1:]...)
	sh.forgetTabState(closed)
	if !wasActive {
		sh.publishTabs()
		sh.syncChrome()
		return
	}
	sh.activateTab(next)
}

// forgetTabState drops what belonged to a tab that left the strip: its own
// history, and an unsaved new chat view its route was showing.
func (sh *Shell) forgetTabState(tab chatTab) {
	if sh.tabHistories != nil {
		delete(sh.tabHistories, tab.id)
	}
	if sh.agentTrails != nil {
		delete(sh.agentTrails, tab.id)
	}
	if tab.route.section == "agents" && tab.route.agent != "" && tab.route.topic == "" {
		if sh.winNewChat != nil {
			delete(sh.winNewChat, tab.route.agent)
		}
	}
}

// showNewChatView switches the chat view to the open agent's unsaved new
// chat: the conversation being left keeps its draft, a reply in flight
// stops, the message list clears, the composer holds the agent's new-chat
// draft and uploads, and the messages the agent's new-chat route kept show
// again.
func (sh *Shell) showNewChatView(agentId string) {
	sh.storeComposerDraft()
	sh.cancelChatStream()
	if sh.hist != nil {
		sh.hist.NewChat()
	}
	sh.chatHistoryMsgs = nil
	sh.chatMessages.Set(nil)
	sh.chatError.Set("")
	sh.chatFailed = nil
	sh.chatStreaming.Set(false)
	sh.chatTopicId.Set("")
	sh.chatMessagesStatus.Set(history.Idle)
	sh.chatMessagesErr.Set("")
	sh.chatTitle.Set(sh.chatAgentTitle)
	sh.resetChatTopicHeader()
	sh.resetChatSave()
	sh.resetChatBranch()
	sh.resetChatTranslation()
	sh.resetChatClear()
	sh.resetChatTopicModel()
	sh.restoreComposerDraft(agentId, "")
	sh.restoreNewChatSnapshot(agentId)
	sh.syncChatConversation()
}

// saveActiveNewChatState keeps the open agent's unsaved new chat view when
// the chat leaves its new-chat route — another route is shown or the chat
// closes — so returning to the agent's new-chat route shows what it held.
func (sh *Shell) saveActiveNewChatState() {
	if sh.winNewChat == nil || sh.chatAgentId == "" || sh.chatOpen == nil || !sh.chatOpen.Peek() {
		return
	}
	if sh.chatOpenTopicIdPeek() != "" {
		return
	}
	var msgs []*chatMessage
	if sh.chatMessages != nil {
		msgs = append([]*chatMessage(nil), sh.chatMessages.Peek()...)
	}
	var errLine string
	if sh.chatError != nil {
		errLine = sh.chatError.Peek()
	}
	sh.winNewChat[sh.chatAgentId] = chatNewState{
		messages: msgs,
		failed:   sh.chatFailed,
		err:      errLine,
	}
}

// restoreNewChatSnapshot puts the open agent's kept new chat messages, failed
// send and error line back into the chat view: the new-chat route returning.
func (sh *Shell) restoreNewChatSnapshot(agentId string) {
	st, ok := sh.winNewChat[agentId]
	if !ok {
		return
	}
	if msgs := st.messages; len(msgs) > 0 && sh.chatMessages != nil {
		sh.chatMessages.Set(append([]*chatMessage(nil), msgs...))
	}
	sh.chatFailed = st.failed
	if sh.chatError != nil {
		sh.chatError.Set(st.err)
	}
}

// clearChatTabs resets the window's tabs, as signing out does: one tab
// showing the screen the shell is on (the Settings sign-in panel), active,
// with the closed stack, every tab's history and the saved new chat views
// gone.
func (sh *Shell) clearChatTabs() {
	sh.closeChatTabOverflow()
	sh.finishChatTabDrag(false)
	sh.winClosed = nil
	sh.winNewChat = map[string]chatNewState{}
	sh.tabHistories = map[string]*tabHistory{}
	sh.agentTrails = map[string][]agentTrailEntry{}
	sh.topicTitles = map[string]string{}
	route := sh.currentViewPeek()
	if route.section == "" {
		route = viewState{section: DefaultID}
	}
	tab := chatTab{id: sh.nextTabID(), title: sh.tabTitleFor(route, ""), route: route}
	sh.winTabs = []chatTab{tab}
	sh.winTabActive = tab.id
	sh.tabHistories[tab.id] = &tabHistory{entries: []viewState{route}, at: 0}
	sh.agentTrails[tab.id] = pushAgentTrail(nil, route)
	sh.publishTabs()
	sh.syncChrome()
}

// claimChatTab makes the conversation topic id — just created by the open
// new chat's first send — the active tab's route: the new-chat tab route
// becomes the created conversation's route, titled from the user text, as
// LobeHub's route sync replaces the new-chat url with the topic url.
func (sh *Shell) claimChatTab(id, userText string) {
	if id == "" || sh.chatAgentId == "" || sh.chatTabs == nil {
		return
	}
	tab := sh.activeTab()
	if tab == nil {
		return
	}
	if tab.route.section != "agents" || tab.route.agent != sh.chatAgentId || tab.route.topic != "" {
		return
	}
	old := tab.route
	tab.route.topic = id
	created := history.TitleFromText(userText)
	sh.rememberTopicTitle(id, created)
	tab.title = joinTabTitle(history.TopicTitle(created), sh.tabAgentTitle(tab.route.agent))
	// The new chat's history entry becomes the conversation's, as LobeHub's
	// route sync replaces the new-chat url with the topic url: Back from the
	// conversation leaves for the view before the new chat, not the empty
	// new chat again.
	if h := sh.tabHistoryOf(tab.id); h != nil && h.at >= 0 && h.at < len(h.entries) && h.entries[h.at] == old {
		h.entries[h.at] = tab.route
	}
	sh.publishTabs()
}

// renameChatTab changes the title the tabs of the renamed conversation show,
// when that conversation is open in a tab.
func (sh *Shell) renameChatTab(id, title string) {
	if sh.chatTabs == nil || id == "" {
		return
	}
	changed := false
	for i := range sh.winTabs {
		tab := &sh.winTabs[i]
		if tab.route.section != "agents" || tab.route.topic != id {
			continue
		}
		sh.rememberTopicTitle(id, title)
		next := joinTabTitle(title, sh.tabAgentTitle(tab.route.agent))
		if next == "" {
			next = history.TopicTitle(title)
		}
		if next != tab.title {
			tab.title = next
			changed = true
		}
	}
	if changed {
		sh.publishTabs()
	}
}

// dropDeletedTopicTab turns the tabs showing a conversation deleted from the
// Topics list over to the agent's new-chat route, and takes the deleted
// conversation out of every tab's history.
func (sh *Shell) dropDeletedTopicTab(id string) {
	if id == "" {
		return
	}
	sh.dropTopicTabs(id)
	sh.forgetTopicViews(id)
}

// dropClearedTopicTab turns the tabs showing a conversation the Clear action
// emptied and removed over to the agent's new-chat route, and drops a
// cleared new chat's kept view.
func (sh *Shell) dropClearedTopicTab(id string) {
	if id == "" {
		if sh.chatAgentId != "" && sh.winNewChat != nil {
			delete(sh.winNewChat, sh.chatAgentId)
		}
		return
	}
	sh.dropTopicTabs(id)
	sh.forgetTopicViews(id)
}

// dropTopicTabs makes every tab whose route is a conversation id show that
// agent's new-chat route instead.
func (sh *Shell) dropTopicTabs(id string) {
	changed := false
	for i := range sh.winTabs {
		tab := &sh.winTabs[i]
		if tab.route.section != "agents" || tab.route.topic != id {
			continue
		}
		tab.route.topic = ""
		tab.title = sh.tabTitleFor(tab.route, "")
		changed = true
	}
	if changed {
		sh.publishTabs()
	}
}

// rememberClosed records the tabs at the given places in the strip as one
// group on the window's closed stack, newest last, as LobeHub's
// #rememberClosed snapshots the tabs it closes: each tab's route, the title
// it showed, its pinned state, whether it was the active tab and its place
// in the strip. The stack keeps chatTabClosedGroupLimit groups, the oldest
// dropped past it.
func (sh *Shell) rememberClosed(indices []int) {
	if len(indices) == 0 {
		return
	}
	group := make([]chatClosedTab, 0, len(indices))
	for _, i := range indices {
		if i < 0 || i >= len(sh.winTabs) {
			continue
		}
		t := sh.winTabs[i]
		group = append(group, chatClosedTab{
			route:     t.route,
			title:     t.title,
			pinned:    t.pinned,
			wasActive: t.id == sh.winTabActive,
			index:     i,
		})
	}
	if len(group) == 0 {
		return
	}
	sh.winClosed = append(sh.winClosed, group)
	if len(sh.winClosed) > chatTabClosedGroupLimit {
		sh.winClosed = sh.winClosed[len(sh.winClosed)-chatTabClosedGroupLimit:]
	}
}

// reopenClosedTab undoes the newest close on the window's closed stack, as
// LobeHub's reopenClosedTab does: the group's tabs come back at their old
// places with their pinned state kept — a tab already open on the same route
// is reused rather than duplicated — and the closed group's active tab, or
// the last restored when none was active, becomes the active tab and its
// route shows. Only the route comes back: a reopened tab starts a fresh
// history, and a reopened new-chat route starts with fresh state. With no
// closed group it does nothing.
func (sh *Shell) reopenClosedTab() {
	if sh.chatTabs == nil || len(sh.winClosed) == 0 {
		return
	}
	group := sh.winClosed[len(sh.winClosed)-1]
	sh.winClosed = sh.winClosed[:len(sh.winClosed)-1]
	if len(group) == 0 {
		return
	}
	ordered := append([]chatClosedTab(nil), group...)
	slices.SortStableFunc(ordered, func(a, b chatClosedTab) int { return a.index - b.index })
	hadActive := false
	for i := range ordered {
		if ordered[i].wasActive {
			hadActive = true
		}
	}
	matched := map[string]bool{}
	focus := ""
	for _, closed := range ordered {
		existing := -1
		for i := range sh.winTabs {
			if matched[sh.winTabs[i].id] {
				continue
			}
			if sh.winTabs[i].route == closed.route {
				existing = i
				matched[sh.winTabs[i].id] = true
				break
			}
		}
		id := ""
		if existing >= 0 {
			id = sh.winTabs[existing].id
		} else {
			pinnedCount := 0
			for i := range sh.winTabs {
				if sh.winTabs[i].pinned {
					pinnedCount++
				}
			}
			position := 0
			if closed.pinned {
				position = min(max(closed.index, 0), pinnedCount)
			} else {
				position = min(max(closed.index, pinnedCount), len(sh.winTabs))
			}
			id = sh.nextTabID()
			tab := chatTab{
				id:     id,
				title:  sh.tabTitleFor(closed.route, closed.title),
				pinned: closed.pinned,
				route:  closed.route,
			}
			sh.winTabs = append(sh.winTabs, chatTab{})
			copy(sh.winTabs[position+1:], sh.winTabs[position:])
			sh.winTabs[position] = tab
			sh.tabHistories[id] = &tabHistory{entries: []viewState{closed.route}, at: 0}
			matched[id] = true
			if closed.route.section == "agents" && closed.route.agent != "" && closed.route.topic == "" {
				delete(sh.winNewChat, closed.route.agent)
			}
		}
		if closed.wasActive || !hadActive {
			focus = id
		}
	}
	if focus == "" {
		sh.publishTabs()
		sh.syncChrome()
		return
	}
	sh.activateTab(focus)
}
