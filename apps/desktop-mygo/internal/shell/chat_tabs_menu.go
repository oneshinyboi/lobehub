package shell

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// LobeHub's electron tab.* labels, the wording of the tab context menu.
const (
	chatTabPinLabel         = "Pin tab"
	chatTabUnpinLabel       = "Unpin tab"
	chatTabCloseLabel       = "Close tab"
	chatTabCloseOthersLabel = "Close other tabs"
	chatTabCloseLeftLabel   = "Close tabs to the left"
	chatTabCloseRightLabel  = "Close tabs to the right"
	chatTabReopenLabel      = "Reopen closed tab"
)

// chatTabContextMenu fills the right-click menu of the tab id as LobeHub's
// buildTabContextMenuItems does: Pin tab, or Unpin tab while the tab is
// pinned; while the strip holds more than one tab, Close tab, Close other
// tabs, Close tabs to the left and Close tabs to the right; and Reopen
// closed tab, offered for a lone tab too since undoing a close is about the
// strip, not the tab. The bulk closes spare pinned tabs, so each entry is
// disabled when it would reach no unpinned tab — the close group is left
// out for a lone tab, which has nothing to close (LobeHub's isTabClosable)
// — and Reopen closed tab is disabled while the open agent's closed stack
// is empty. Pinned tabs occupy the head of the strip, which is what lets
// the reachable counts follow from the tab's index and the pinned count.
func (sh *Shell) chatTabContextMenu(m *ui.Menu, id string) {
	if sh.chatTabsByAgent == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	index := tabIndex(st, id)
	if index < 0 {
		return
	}
	tabs := st.tabs
	total := len(tabs)
	pinned := tabs[index].pinned
	pinnedCount := 0
	for i := range tabs {
		if tabs[i].pinned {
			pinnedCount++
		}
	}
	label := chatTabPinLabel
	if pinned {
		label = chatTabUnpinLabel
	}
	m.Item(label).OnClick(func() { sh.setChatTabPinned(id, !pinned) })

	canReopen := len(st.closed) > 0
	reopen := func() *ui.MenuItem {
		return m.Item(chatTabReopenLabel).Disabled(!canReopen).OnClick(sh.reopenClosedTab)
	}
	if total <= 1 {
		m.Separator()
		reopen()
		return
	}
	closableOthers := total - pinnedCount
	if !pinned {
		closableOthers--
	}
	closableLeft := index - pinnedCount
	if closableLeft < 0 {
		closableLeft = 0
	}
	closableRight := total - max(index+1, pinnedCount)
	if closableRight < 0 {
		closableRight = 0
	}
	m.Separator()
	m.Item(chatTabCloseLabel).OnClick(func() { sh.closeTab(id) })
	m.Item(chatTabCloseOthersLabel).Disabled(closableOthers <= 0).OnClick(func() { sh.closeOtherTabs(id) })
	m.Separator()
	m.Item(chatTabCloseLeftLabel).Disabled(closableLeft == 0).OnClick(func() { sh.closeLeftTabs(id) })
	m.Item(chatTabCloseRightLabel).Disabled(closableRight == 0).OnClick(func() { sh.closeRightTabs(id) })
	m.Separator()
	reopen()
}

// setChatTabPinned pins or unpins the tab id, as LobeHub's pinTab and
// unpinTab do through #setPinned: a pinned tab moves to the end of the
// pinned run at the head of the strip, an unpinned one to the first slot
// after that run. The strip order is the tab order — hotkeys, the overflow
// list, the close-neighbour fallback and the context menu's indexing all
// follow it — and the pinned state lives with the agent's tab state, as
// the tabs themselves do.
func (sh *Shell) setChatTabPinned(id string, pinned bool) {
	if sh.chatTabs == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	at := tabIndex(st, id)
	if at < 0 || st.tabs[at].pinned == pinned {
		return
	}
	target := st.tabs[at]
	target.pinned = pinned
	rest := make([]chatTab, 0, len(st.tabs)-1)
	rest = append(rest, st.tabs[:at]...)
	rest = append(rest, st.tabs[at+1:]...)
	position := len(rest)
	for i := range rest {
		if !rest[i].pinned {
			position = i
			break
		}
	}
	next := make([]chatTab, 0, len(st.tabs))
	next = append(next, rest[:position]...)
	next = append(next, target)
	next = append(next, rest[position:]...)
	st.tabs = next
	sh.publishTabs(sh.chatAgentId)
}

// closeOtherTabs closes every unpinned tab of the open agent's except id:
// the context menu's Close other tabs. Pinned tabs always survive a bulk
// close.
func (sh *Shell) closeOtherTabs(id string) {
	sh.closeTabsExcept(id, func(st *agentTabState, i int) bool { return st.tabs[i].id == id })
}

// closeLeftTabs closes every unpinned tab to the left of id: the context
// menu's Close tabs to the left. Pinned tabs always survive a bulk close.
func (sh *Shell) closeLeftTabs(id string) {
	target := -1
	sh.closeTabsExcept(id, func(st *agentTabState, i int) bool {
		if target < 0 {
			target = tabIndex(st, id)
		}
		return i >= target
	})
}

// closeRightTabs closes every unpinned tab to the right of id: the context
// menu's Close tabs to the right. Pinned tabs always survive a bulk close.
func (sh *Shell) closeRightTabs(id string) {
	target := -1
	sh.closeTabsExcept(id, func(st *agentTabState, i int) bool {
		if target < 0 {
			target = tabIndex(st, id)
		}
		return i <= target
	})
}

// closeTabsExcept is LobeHub's #closeExcept: it closes the open agent's
// unpinned tabs the keep test turns down — pinned tabs always survive — as
// one closed group on the agent's closed stack, and when the active tab was
// among the closed the target tab becomes active and its chat shows;
// otherwise the active tab stays as it is. A bulk close that would reach no
// unpinned tab does nothing.
func (sh *Shell) closeTabsExcept(targetID string, keep func(st *agentTabState, i int) bool) {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId == "" || sh.chatTabs == nil {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	if tabIndex(st, targetID) < 0 {
		return
	}
	kept := make([]bool, len(st.tabs))
	var closed []int
	activeKept := false
	for i := range st.tabs {
		kept[i] = st.tabs[i].pinned || keep(st, i)
		if !kept[i] {
			closed = append(closed, i)
			continue
		}
		if st.tabs[i].id == st.active {
			activeKept = true
		}
	}
	if len(closed) == 0 {
		return
	}
	st.rememberClosed(closed)
	next := make([]chatTab, 0, len(st.tabs)-len(closed))
	for i := range st.tabs {
		if kept[i] {
			next = append(next, st.tabs[i])
			continue
		}
		id := st.tabs[i].id
		if id == chatTabNewID {
			st.newChat = chatNewState{}
		}
		sh.forgetTab(sh.chatAgentId, id)
	}
	st.tabs = next
	if activeKept {
		sh.publishTabs(sh.chatAgentId)
		return
	}
	st.active = targetID
	sh.publishTabs(sh.chatAgentId)
	sh.showTabAfterClose(st, targetID)
}

// rememberClosed records the tabs at the given places in the strip as one
// group on st's closed stack, newest last, as LobeHub's #rememberClosed
// snapshots the tabs it closes: each tab's id, the title it showed, its
// pinned state, whether it was the active tab and its place in the strip.
// The stack keeps chatTabClosedGroupLimit groups, the oldest dropped past
// it.
func (st *agentTabState) rememberClosed(indices []int) {
	if len(indices) == 0 {
		return
	}
	group := make([]chatClosedTab, 0, len(indices))
	for _, i := range indices {
		if i < 0 || i >= len(st.tabs) {
			continue
		}
		t := st.tabs[i]
		group = append(group, chatClosedTab{
			id:        t.id,
			title:     t.title,
			pinned:    t.pinned,
			wasActive: t.id == st.active,
			index:     i,
		})
	}
	if len(group) == 0 {
		return
	}
	st.closed = append(st.closed, group)
	if len(st.closed) > chatTabClosedGroupLimit {
		st.closed = st.closed[len(st.closed)-chatTabClosedGroupLimit:]
	}
}

// reopenClosedTab undoes the newest close on the open agent's closed stack,
// as LobeHub's reopenClosedTab does: the group's tabs come back at their
// old places with their pinned state kept — a tab already open again is
// reused rather than duplicated — and the closed group's active tab, or the
// last restored when none was active, becomes the active tab and the shown
// chat. A reopened New chat tab comes back as the New chat tab with fresh
// state. With no closed group it does nothing.
func (sh *Shell) reopenClosedTab() {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId == "" || sh.chatTabs == nil {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	if len(st.closed) == 0 {
		return
	}
	group := st.closed[len(st.closed)-1]
	st.closed = st.closed[:len(st.closed)-1]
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
		existing := false
		for i := range st.tabs {
			if st.tabs[i].id == closed.id && !matched[st.tabs[i].id] {
				matched[st.tabs[i].id] = true
				existing = true
				break
			}
		}
		if !existing {
			pinnedCount := 0
			for i := range st.tabs {
				if st.tabs[i].pinned {
					pinnedCount++
				}
			}
			position := 0
			if closed.pinned {
				position = min(closed.index, pinnedCount)
			} else {
				position = min(max(closed.index, pinnedCount), len(st.tabs))
			}
			restored := chatTab{id: closed.id, title: closed.title, pinned: closed.pinned}
			st.tabs = append(st.tabs, chatTab{})
			copy(st.tabs[position+1:], st.tabs[position:])
			st.tabs[position] = restored
			if closed.id == chatTabNewID {
				st.newChat = chatNewState{}
			}
		}
		if closed.wasActive || !hadActive {
			focus = closed.id
		}
	}
	if focus == "" {
		sh.publishTabs(sh.chatAgentId)
		return
	}
	if focus == chatTabNewID {
		sh.openNewChatTab()
		return
	}
	sh.activateTab(focus)
}
