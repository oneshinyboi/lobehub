package shell

import (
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
// pinned; while the window has more than one tab, Close tab, Close other
// tabs, Close tabs to the left and Close tabs to the right; and Reopen
// closed tab, offered for a lone tab too since undoing a close is about the
// strip, not the tab. The bulk closes spare pinned tabs, so each entry is
// disabled when it would reach no unpinned tab — the close group is left
// out for a lone tab, which has nothing to close (LobeHub's isTabClosable)
// — and Reopen closed tab is disabled while the window's closed stack is
// empty. Pinned tabs occupy the head of the strip, which is what lets the
// reachable counts follow from the tab's index and the pinned count.
func (sh *Shell) chatTabContextMenu(m *ui.Menu, id string) {
	index := sh.tabIndexByID(id)
	if index < 0 {
		return
	}
	tabs := sh.winTabs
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

	canReopen := len(sh.winClosed) > 0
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
// list and the context menu's indexing all follow it.
func (sh *Shell) setChatTabPinned(id string, pinned bool) {
	if sh.chatTabs == nil {
		return
	}
	at := sh.tabIndexByID(id)
	if at < 0 || sh.winTabs[at].pinned == pinned {
		return
	}
	target := sh.winTabs[at]
	target.pinned = pinned
	rest := make([]chatTab, 0, len(sh.winTabs)-1)
	rest = append(rest, sh.winTabs[:at]...)
	rest = append(rest, sh.winTabs[at+1:]...)
	position := len(rest)
	for i := range rest {
		if !rest[i].pinned {
			position = i
			break
		}
	}
	next := make([]chatTab, 0, len(sh.winTabs))
	next = append(next, rest[:position]...)
	next = append(next, target)
	next = append(next, rest[position:]...)
	sh.winTabs = next
	sh.publishTabs()
}

// closeOtherTabs closes every unpinned tab except id: the context menu's
// Close other tabs. Pinned tabs always survive a bulk close.
func (sh *Shell) closeOtherTabs(id string) {
	sh.closeTabsExcept(id, func(i int) bool { return sh.winTabs[i].id == id })
}

// closeLeftTabs closes every unpinned tab to the left of id: the context
// menu's Close tabs to the left. Pinned tabs always survive a bulk close.
func (sh *Shell) closeLeftTabs(id string) {
	target := sh.tabIndexByID(id)
	if target < 0 {
		return
	}
	sh.closeTabsExcept(id, func(i int) bool { return i >= target })
}

// closeRightTabs closes every unpinned tab to the right of id: the context
// menu's Close tabs to the right. Pinned tabs always survive a bulk close.
func (sh *Shell) closeRightTabs(id string) {
	target := sh.tabIndexByID(id)
	if target < 0 {
		return
	}
	sh.closeTabsExcept(id, func(i int) bool { return i <= target })
}

// closeTabsExcept is LobeHub's #closeExcept: it closes the window's unpinned
// tabs the keep test turns down — pinned tabs always survive — as one closed
// group on the window's closed stack, and when the active tab was among the
// closed the target tab becomes active and its route shows; otherwise the
// active tab stays as it is. A bulk close that would reach no unpinned tab
// does nothing.
func (sh *Shell) closeTabsExcept(targetID string, keep func(i int) bool) {
	if sh.chatTabs == nil || sh.tabIndexByID(targetID) < 0 {
		return
	}
	kept := make([]bool, len(sh.winTabs))
	var closed []int
	activeKept := false
	for i := range sh.winTabs {
		kept[i] = sh.winTabs[i].pinned || keep(i)
		if !kept[i] {
			closed = append(closed, i)
			continue
		}
		if sh.winTabs[i].id == sh.winTabActive {
			activeKept = true
		}
	}
	if len(closed) == 0 {
		return
	}
	sh.rememberClosed(closed)
	next := make([]chatTab, 0, len(sh.winTabs)-len(closed))
	for i := range sh.winTabs {
		if kept[i] {
			next = append(next, sh.winTabs[i])
			continue
		}
		sh.forgetTabState(sh.winTabs[i])
	}
	sh.winTabs = next
	if activeKept {
		sh.publishTabs()
		sh.syncChrome()
		return
	}
	sh.activateTab(targetID)
}
