package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// chatTabNewID is the id of the tab holding the open agent's unsaved new
// chat: its key is chat-tab-new and its title "New chat". No saved
// conversation's id is spelled "new".
const chatTabNewID = "new"

// chatTabNewTitle is the title of the unsaved new chat's tab.
const chatTabNewTitle = "New chat"

var (
	// chatTabsRow is the browser-style tab strip above the chat view: the
	// open conversations' tabs in the order they were opened, the New tab
	// button after them, and a border under the strip.
	chatTabsRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(4),
		s.Align(s.Center),
		s.Padding(0, 0, 6, 0),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(s.Palette.Border),
	)
	// chatTabItem is one tab: its title area and its close button in a
	// row.
	chatTabItem = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(2),
		s.Align(s.Center),
		s.Padding(2, 4),
		s.Radius(8),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// chatTabChoice is a tab's title area, the choice assistive technology
	// reads as the tab: the muted text, and MyGo's selected look (the
	// accent) while it is the active tab.
	chatTabChoice = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Padding(4, 8),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.TextColor(s.Palette.Text)),
	)
	// chatTabTitle is a tab's title text: one line, cut short past the
	// width a tab keeps.
	chatTabTitle = s.Of(
		s.FontSize(13),
		s.MaxWidth(200),
		s.SingleLine(true),
	)
	// chatTabClose is a tab's close button: the small X beside its title.
	chatTabClose = s.Of(
		s.Padding(2),
		s.Radius(4),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// chatTabAdd is the tab strip's + button, after the tabs.
	chatTabAdd = s.Of(
		s.Padding(4),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
)

// xIcon is Lucide's x icon, the glyph of each tab's close button.
var xIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`))

// chatTab is one open conversation of an agent in the tab strip: its id —
// the conversation's topic id, or chatTabNewID for the unsaved new chat —
// and the title the tab shows.
type chatTab struct {
	id    string
	title string
}

// chatNewState is the unsaved new chat's in-memory view kept while its
// tab is not shown: the messages sent in it before any topic was created,
// the send that last failed and the error line. The composer text is a
// draft like any other conversation's and lives in the drafts store.
type chatNewState struct {
	messages []*chatMessage
	failed   *chatFailedAttempt
	err      string
}

// agentTabState is one agent's tabs: the conversations opened in its tab
// strip, in the order they were opened, which of them is active ("" when
// the agent's new-chat view shows with no tab active) and the unsaved new
// chat's view state.
type agentTabState struct {
	tabs    []chatTab
	active  string
	newChat chatNewState
}

// initChatTabs sets up the chat tab state: the visible signals and, per
// agent, the open tabs with their active tab. It runs once, with the chat's
// other state.
func (sh *Shell) initChatTabs() {
	sh.chatTabs = ui.NewSignalFunc[[]chatTab](nil, nil)
	sh.chatTabActive = ui.NewSignal("")
	sh.chatTabsByAgent = map[string]*agentTabState{}
}

// tabState returns the open agent's tab state, making it when the agent
// has none yet.
func (sh *Shell) tabState(agentId string) *agentTabState {
	if sh.chatTabsByAgent == nil {
		sh.chatTabsByAgent = map[string]*agentTabState{}
	}
	st, ok := sh.chatTabsByAgent[agentId]
	if !ok {
		st = &agentTabState{}
		sh.chatTabsByAgent[agentId] = st
	}
	return st
}

// tabIndex returns the place of id in st's tabs, -1 when no tab has it.
func tabIndex(st *agentTabState, id string) int {
	for i := range st.tabs {
		if st.tabs[i].id == id {
			return i
		}
	}
	return -1
}

// findChatTab returns the tab with id and whether the agent has one.
func findChatTab(st *agentTabState, id string) (chatTab, bool) {
	if at := tabIndex(st, id); at >= 0 {
		return st.tabs[at], true
	}
	return chatTab{}, false
}

// publishTabs mirrors the open agent's tab state into the visible signals:
// the tabs in order and the active tab's id.
func (sh *Shell) publishTabs(agentId string) {
	if sh.chatTabs == nil {
		return
	}
	st := sh.tabState(agentId)
	sh.chatTabs.Set(append([]chatTab(nil), st.tabs...))
	sh.chatTabActive.Set(st.active)
}

// chatTabsView is the browser-style tab strip above the chat view: one tab
// per open conversation of the open agent, in the order they were opened —
// the conversation's title over a close button — the active tab shown as
// selected, then the + button (New tab) that opens a new chat in a new tab.
func (sh *Shell) chatTabsView() {
	ui.Row().Style(chatTabsRow).Key("chat-tabs").Role(ui.RoleTabList).Label("Chat tabs").Children(func() {
		ui.For(sh.chatTabs, func(t chatTab) string { return t.id }, func(t chatTab) {
			sh.chatTabRow(t)
		})
		sh.newTabButton()
	})
}

// chatTabRow is one tab of the strip: its title, which switches the chat
// view to that conversation and makes this the active tab, and its close
// button, which closes the tab.
func (sh *Shell) chatTabRow(t chatTab) {
	item := ui.Row().Style(chatTabItem).Key("chat-tab-" + t.id)
	item.OnClick(func() { sh.activateTab(t.id) })
	item.Children(func() {
		title := ui.Row().
			Role(ui.RoleTab).
			Label(t.title).
			Style(chatTabChoice).
			Selected(func() bool { return sh.chatTabActive.Get() == t.id })
		title.OnClick(func() { sh.activateTab(t.id) })
		title.Children(func() {
			ui.Text(t.title).Style(chatTabTitle)
		})
		closeBtn := ui.ButtonBase().
			Key("chat-tab-close-" + t.id).
			Label("Close " + t.title).
			Style(chatTabClose)
		closeBtn.OnClick(func() { sh.closeTab(t.id) })
		closeBtn.Children(func() {
			ui.Icon(xIcon).Style(s.Width(12), s.Height(12))
		})
	})
}

// newTabButton is the tab strip's + button: the New tab control that opens
// a new chat in a new tab and activates it.
func (sh *Shell) newTabButton() {
	btn := ui.ButtonBase().Key("chat-tab-new").Label("New tab").Style(chatTabAdd)
	btn.OnClick(sh.openNewChatTab)
	btn.Children(func() {
		ui.Icon(plusIcon).Style(s.Width(14), s.Height(14))
	})
}

// restoreAgentTabs shows the tabs openChat just opened for agentId: the
// agent's tabs in the strip with its active tab, and the active tab's
// conversation in the chat view — a saved conversation loads its messages
// as selecting it does, the unsaved new chat keeps the view openChat set
// up and restores the messages it held, and an agent with no active tab
// stays on its new-chat view.
func (sh *Shell) restoreAgentTabs(agentId string) {
	if sh.chatTabs == nil {
		return
	}
	st := sh.tabState(agentId)
	sh.publishTabs(agentId)
	if st.active == "" {
		return
	}
	if st.active == chatTabNewID {
		sh.restoreNewChatSnapshot(agentId)
		return
	}
	tab, ok := findChatTab(st, st.active)
	if !ok {
		st.active = ""
		sh.chatTabActive.Set("")
		return
	}
	sh.selectTopic(history.Topic{Id: tab.id, Title: tab.title})
}

// openTopicTab opens the conversation t as a tab of the open agent — added
// at the end of the strip when it is not open yet, its title refreshed when
// it is — and makes it the active tab. selectTopic calls it for every
// conversation opened (from the Conversations column, a tab press, or a
// branch).
func (sh *Shell) openTopicTab(t history.Topic) {
	if sh.chatTabs == nil || sh.chatAgentId == "" {
		return
	}
	sh.saveActiveNewChatState()
	st := sh.tabState(sh.chatAgentId)
	title := history.TopicLabel(t)
	at := tabIndex(st, t.Id)
	if at < 0 {
		st.tabs = append(st.tabs, chatTab{id: t.Id, title: title})
	} else if st.tabs[at].title != title {
		st.tabs[at].title = title
	}
	st.active = t.Id
	sh.publishTabs(sh.chatAgentId)
}

// activateTab switches the chat view to the tab's conversation and makes
// it the active tab: a saved conversation loads its messages as selecting
// it does, the New chat tab returns to the agent's new chat with its draft;
// pressing the active New chat tab changes nothing.
func (sh *Shell) activateTab(id string) {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId == "" || sh.chatTabs == nil {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	tab, ok := findChatTab(st, id)
	if !ok {
		return
	}
	if id == chatTabNewID {
		sh.openNewChatTab()
		return
	}
	sh.selectTopic(history.Topic{Id: tab.id, Title: tab.title})
}

// openNewChatTab is the tab strip's + button and the chat's New chat
// control: it opens a new chat in the agent's New chat tab — added at the
// end of the strip when it is not open yet, activated when it is — and
// shows the new-chat view: the same state as the existing New chat, the
// composer holding the agent's new-chat draft and an empty message list,
// keeping the agent's loaded conversations. The tab keeps the messages an
// unsaved new chat held while another tab showed.
func (sh *Shell) openNewChatTab() {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId == "" || sh.chatTabs == nil {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	if _, ok := findChatTab(st, chatTabNewID); !ok {
		st.tabs = append(st.tabs, chatTab{id: chatTabNewID, title: chatTabNewTitle})
	}
	if st.active == chatTabNewID {
		sh.publishTabs(sh.chatAgentId)
		return
	}
	sh.showNewChatView(sh.chatAgentId)
	st.active = chatTabNewID
	sh.publishTabs(sh.chatAgentId)
}

// openChatOnNewTab opens agent a's chat on a new conversation for the Home
// prompt: it initializes the chat as openChat does, without selecting a saved
// conversation the agent's active tab had open — no conversation loads, so
// nothing a save of the new chat could take for the previous conversation's
// state comes back — then adds the New chat tab when the agent has none,
// shows the new-chat view and makes the New chat tab active, as clicking the
// tab strip's + button does. It reports whether the shell has a chat to open.
func (sh *Shell) openChatOnNewTab(a agents.Agent) bool {
	if !sh.openAgentChat(a) {
		return false
	}
	if sh.chatTabs != nil {
		st := sh.tabState(a.Id)
		if _, ok := findChatTab(st, chatTabNewID); !ok {
			st.tabs = append(st.tabs, chatTab{id: chatTabNewID, title: chatTabNewTitle})
		}
		sh.showNewChatView(a.Id)
		st.active = chatTabNewID
		sh.publishTabs(a.Id)
	}
	return true
}

// showNewChatView switches the chat view to the open agent's unsaved new
// chat: the conversation being left keeps its draft, a reply in flight
// stops, the message list clears, the composer holds the agent's new-chat
// draft and uploads, and the messages the New chat tab kept show again.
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

// saveActiveNewChatState keeps the unsaved new chat's in-memory view when
// the chat leaves its New chat tab — another tab is activated or the chat
// closes — so returning to the tab shows the conversation it held.
func (sh *Shell) saveActiveNewChatState() {
	if sh.chatTabsByAgent == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.chatTabsByAgent[sh.chatAgentId]
	if st == nil || st.active != chatTabNewID {
		return
	}
	st.newChat = chatNewState{
		messages: append([]*chatMessage(nil), sh.chatMessages.Peek()...),
		failed:   sh.chatFailed,
		err:      sh.chatError.Peek(),
	}
}

// restoreNewChatSnapshot puts the unsaved new chat's kept messages, failed
// send and error line back into the chat view: the New chat tab returning.
func (sh *Shell) restoreNewChatSnapshot(agentId string) {
	st := sh.chatTabsByAgent[agentId]
	if st == nil {
		return
	}
	if msgs := st.newChat.messages; len(msgs) > 0 {
		sh.chatMessages.Set(append([]*chatMessage(nil), msgs...))
	}
	sh.chatFailed = st.newChat.failed
	sh.chatError.Set(st.newChat.err)
}

// closeTab closes the tab with id: an inactive tab leaves the active tab
// and the chat view as they are; the active tab makes its neighbour active
// — the next tab to the right, else the one to the left — and shows that
// conversation; closing the last tab returns the agent to its new-chat
// view with no tabs, the strip showing the + button only. A closed New
// chat tab's kept state goes with it.
func (sh *Shell) closeTab(id string) {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId == "" || sh.chatTabs == nil {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	at := tabIndex(st, id)
	if at < 0 {
		return
	}
	wasActive := st.active == id
	if id == chatTabNewID {
		st.newChat = chatNewState{}
	}
	next := ""
	if wasActive {
		if at+1 < len(st.tabs) {
			next = st.tabs[at+1].id
		} else if at > 0 {
			next = st.tabs[at-1].id
		}
	}
	st.tabs = append(st.tabs[:at], st.tabs[at+1:]...)
	sh.forgetTab(sh.chatAgentId, id)
	if !wasActive {
		sh.publishTabs(sh.chatAgentId)
		return
	}
	st.active = next
	sh.publishTabs(sh.chatAgentId)
	sh.showTabAfterClose(st, next)
}

// showTabAfterClose shows the tab that becomes active when the active tab
// closes: the neighbouring tab, or the agent's new-chat view with no tabs
// when next is "".
func (sh *Shell) showTabAfterClose(st *agentTabState, next string) {
	if next == chatTabNewID {
		sh.showNewChatView(sh.chatAgentId)
		return
	}
	if next == "" {
		sh.showNewChatView(sh.chatAgentId)
		return
	}
	tab, ok := findChatTab(st, next)
	if !ok {
		sh.showNewChatView(sh.chatAgentId)
		return
	}
	sh.selectTopic(history.Topic{Id: tab.id, Title: tab.title})
}

// leaveChatTabs ends the chat view with the open agent's tabs kept per
// agent: leaving a New chat tab keeps its conversation, and the visible
// strip clears until an agent's chat opens again.
func (sh *Shell) leaveChatTabs() {
	sh.saveActiveNewChatState()
	if sh.chatTabs != nil {
		sh.chatTabs.Set(nil)
	}
	if sh.chatTabActive != nil {
		sh.chatTabActive.Set("")
	}
}

// clearChatTabs clears every agent's tabs, as signing out does: the chat
// views leave the app's view history with them.
func (sh *Shell) clearChatTabs() {
	sh.chatTabsByAgent = map[string]*agentTabState{}
	if sh.chatTabs != nil {
		sh.chatTabs.Set(nil)
	}
	if sh.chatTabActive != nil {
		sh.chatTabActive.Set("")
	}
	sh.forgetChatViews()
}

// claimChatTab makes the conversation topic id — just created by the open
// new chat's first send — the open agent's active tab: the active New chat
// tab takes the conversation's id and title from the user text, or a new
// conversation without a New chat tab gets its tab at the end of the
// strip.
func (sh *Shell) claimChatTab(id, userText string) {
	if sh.chatTabs == nil || sh.chatAgentId == "" || id == "" {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	title := history.TopicTitle(history.TitleFromText(userText))
	if at := tabIndex(st, chatTabNewID); at >= 0 && st.active == chatTabNewID {
		st.tabs[at] = chatTab{id: id, title: title}
		st.newChat = chatNewState{}
		st.active = id
		// The New chat tab took the created conversation's id: the history's
		// entries for the tab follow it there.
		sh.retargetTab(sh.chatAgentId, chatTabNewID, id)
		sh.publishTabs(sh.chatAgentId)
		return
	}
	if at := tabIndex(st, id); at >= 0 {
		st.tabs[at].title = title
	} else {
		st.tabs = append(st.tabs, chatTab{id: id, title: title})
	}
	st.active = id
	sh.publishTabs(sh.chatAgentId)
}

// syncChatTabTitles follows the loaded conversations: every saved
// conversation's tab shows the conversation's current title, as a rename
// or a reload changes it.
func (sh *Shell) syncChatTabTitles(topics []history.Topic) {
	if sh.chatTabsByAgent == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.chatTabsByAgent[sh.chatAgentId]
	if st == nil || len(st.tabs) == 0 {
		return
	}
	changed := false
	for i := range st.tabs {
		if st.tabs[i].id == chatTabNewID {
			continue
		}
		for _, t := range topics {
			if t.Id != st.tabs[i].id {
				continue
			}
			if title := history.TopicTitle(t.Title); title != st.tabs[i].title {
				st.tabs[i].title = title
				changed = true
			}
			break
		}
	}
	if changed {
		sh.publishTabs(sh.chatAgentId)
	}
}

// renameChatTab changes the title the tab of the renamed conversation
// shows, when that conversation is open as a tab.
func (sh *Shell) renameChatTab(id, title string) {
	if sh.chatTabsByAgent == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.chatTabsByAgent[sh.chatAgentId]
	if st == nil {
		return
	}
	at := tabIndex(st, id)
	if at < 0 {
		return
	}
	if renamed := history.TopicTitle(title); renamed != st.tabs[at].title {
		st.tabs[at].title = renamed
		sh.publishTabs(sh.chatAgentId)
	}
}

// dropDeletedTopicTab closes the tab of a conversation deleted from the
// Conversations column: an inactive tab goes leaving the active tab as it
// is; the active tab falls to its neighbour, as closing it does, or to the
// agent's new-chat view with no tabs.
func (sh *Shell) dropDeletedTopicTab(id string) {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId == "" || sh.chatTabs == nil {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	at := tabIndex(st, id)
	if at < 0 {
		return
	}
	wasActive := st.active == id
	next := ""
	if wasActive {
		if at+1 < len(st.tabs) {
			next = st.tabs[at+1].id
		} else if at > 0 {
			next = st.tabs[at-1].id
		}
	}
	st.tabs = append(st.tabs[:at], st.tabs[at+1:]...)
	sh.forgetTab(sh.chatAgentId, id)
	if !wasActive {
		sh.publishTabs(sh.chatAgentId)
		return
	}
	st.active = next
	sh.publishTabs(sh.chatAgentId)
	if next == "" {
		sh.showNewChatView(sh.chatAgentId)
		return
	}
	sh.showTabAfterClose(st, next)
}

// dropClearedTopicTab closes the tab of a conversation the Clear action
// emptied and removed: the chat then shows the agent's new-chat view with
// no active tab, as Clear returns to a new chat; the other tabs stay. A
// cleared new chat (no topic id) keeps its tab without the state it kept.
func (sh *Shell) dropClearedTopicTab(id string) {
	if sh.chatTabsByAgent == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.chatTabsByAgent[sh.chatAgentId]
	if st == nil {
		return
	}
	if id == "" {
		if st.active == chatTabNewID {
			st.newChat = chatNewState{}
		}
		return
	}
	at := tabIndex(st, id)
	if at < 0 {
		return
	}
	wasActive := st.active == id
	st.tabs = append(st.tabs[:at], st.tabs[at+1:]...)
	sh.forgetTab(sh.chatAgentId, id)
	if wasActive {
		st.active = ""
	}
	sh.publishTabs(sh.chatAgentId)
}
