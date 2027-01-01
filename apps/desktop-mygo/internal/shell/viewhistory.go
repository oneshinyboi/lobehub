package shell

import (
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
)

// viewState identifies a place the shell shows: the sidebar section and, in
// the Agents section with a chat open, the agent and the chat's active
// conversation tab. An empty agent is no open chat (the Agents list, or any
// other section's content); an empty tab is the chat's new-chat view with
// no active tab, and chatTabNewID is the New chat tab.
type viewState struct {
	section string
	agent   string
	tab     string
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
}

// bindChrome follows the view the shell shows and its document title: every
// view change is recorded into the app's view history, and the window's
// title is put on the OS window. It runs once, when the view is made.
func (sh *Shell) bindChrome() {
	ui.Watch(sh.currentView, func(v, _ viewState) { sh.recordView(v) })
	ui.Watch(sh.documentTitle, func(title, _ string) { sh.applyWindowTitle(title) })
}

// currentView returns the view the shell shows now, reading the signals it
// follows: the sidebar section, and in the Agents section with a chat open
// the agent and the chat's active conversation tab.
func (sh *Shell) currentView() viewState {
	v := viewState{section: sh.selected.Get()}
	if v.section != "agents" || sh.chatOpen == nil || !sh.chatOpen.Get() {
		return v
	}
	v.agent = sh.chatAgentId
	if sh.chatTabActive != nil {
		v.tab = sh.chatTabActive.Get()
	}
	return v
}

// recordView records v as the view the shell now shows: an entry after the
// one shown, discarding the entries forward of it. A view equal to the one
// shown records nothing, so a change that keeps the view leaves the history
// as it was.
func (sh *Shell) recordView(v viewState) {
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
		return
	}
	sh.nav = append(sh.nav[:sh.navAt+1], v)
	sh.navAt = len(sh.nav) - 1
	sh.syncChrome()
}

// syncChrome publishes what the view history allows: whether Back has an
// entry behind the view shown and Forward one ahead.
func (sh *Shell) syncChrome() {
	if sh.canBack != nil {
		sh.canBack.Set(sh.navAt > 0)
	}
	if sh.canForward != nil {
		sh.canForward.Set(sh.navAt < len(sh.nav)-1)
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

// goBack shows the view before the one shown: the title bar's Back.
func (sh *Shell) goBack() {
	if sh.navAt <= 0 || sh.navAt >= len(sh.nav) {
		return
	}
	target := sh.nav[sh.navAt-1]
	if !sh.restoreView(target) {
		return
	}
	sh.navAt--
	sh.syncChrome()
}

// goForward shows the view after the one shown: the title bar's Forward.
func (sh *Shell) goForward() {
	if sh.navAt < 0 || sh.navAt+1 >= len(sh.nav) {
		return
	}
	target := sh.nav[sh.navAt+1]
	if !sh.restoreView(target) {
		return
	}
	sh.navAt++
	sh.syncChrome()
}

// restoreView shows v: the sidebar section and, in the Agents section, the
// chat open on the agent with its active conversation tab. It reports
// whether v could be shown: a chat whose agent is no longer loaded cannot.
func (sh *Shell) restoreView(v viewState) bool {
	var a agents.Agent
	needAgent := v.section == "agents" && sh.chatOpen != nil && v.agent != ""
	if needAgent && (!sh.chatOpen.Peek() || sh.chatAgentId != v.agent) {
		found, ok := sh.agentByID(v.agent)
		if !ok {
			return false
		}
		a = found
	}
	if sh.selected != nil {
		sh.selected.Set(v.section)
	}
	if v.section != "agents" || sh.chatOpen == nil {
		return true
	}
	if !needAgent {
		if sh.chatOpen.Peek() {
			sh.closeChat()
		}
		return true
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
