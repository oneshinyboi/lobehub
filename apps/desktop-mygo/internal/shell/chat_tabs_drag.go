package shell

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// LobeHub's useTabDrag.ts and tabDrag.ts constants: a pointer press on a
// tab must move chatTabDragThreshold DIPs sideways before it is a drag —
// the threshold of the pointer sensor it replaced, so that a plain press
// stays a click — and a candidate drop in the other run than the dragged
// tab's carries chatTabGroupSwitchPenalty DIPs of distance, since crossing
// between the pinned and the flow run reflows the whole strip and a
// pointer resting on the divider must not flip the tab back and forth.
const (
	chatTabDragThreshold      = 4
	chatTabGroupSwitchPenalty = 12
	// chatTabGrabCentre is where along a tab the drag holds it when its
	// width is not known yet: the middle.
	chatTabGrabCentre = 0.5
)

// chatTabDrop is one candidate drop of a dragged tab: the tab, the strip
// slot it would take — the place it has in the strip's order with the tab
// put there — and the run it would join. Its empty id means no drag
// previews a drop.
type chatTabDrop struct {
	id      string
	pinned  bool
	toIndex int
}

// chatTabDrag is a pointer press on a tab while it is held: the tab, where
// along its width the press grabbed it and where the press began, whether
// the press went past the drag threshold, and the candidate drop its
// preview shows. A canceled drag (Escape, or the window losing the
// keyboard) keeps the press but gives the drag up, so its release commits
// nothing.
type chatTabDrag struct {
	id           string
	grabFraction float32
	startX       float32
	engaged      bool
	canceled     bool
	hasDrop      bool
	drop         chatTabDrop
}

// absDip returns the distance between two DIPs, as a positive number.
func absDip(d float32) float32 {
	if d < 0 {
		return -d
	}
	return d
}

// resolveChatTabDropTarget is LobeHub's resolveDropTarget: every slot of
// both runs — the pinned run and the flow run — is a candidate, each
// candidate order laid out with layoutChatTabs over the active tab and the
// strip's measured width; the candidate whose slot centre is nearest the
// dragged tab's centre wins, where the dragged tab's centre is measured at
// the candidate's own width — pointerX + (0.5 - grabFraction) * width, so
// a tab crossing into the pinned run is judged as the pill it would
// become, held at the same spot. A candidate in the other run than the
// dragged tab's carries chatTabGroupSwitchPenalty DIPs, and ties keep the
// earliest slot: dragging past the visible end never files the tab behind
// the tabs hidden in the overflow. tabs is the strip's order with the
// dragged tab wherever its last candidate put it; the candidate returned
// is that order with the dragged tab at the winning slot. A tab with no
// slot anywhere (hidden in the overflow) leaves tabs as it was.
func resolveChatTabDropTarget(activeID, draggedID string, grabFraction, pointerX, stripWidth float32, tabs []chatTab) []chatTab {
	at := -1
	for i := range tabs {
		if tabs[i].id == draggedID {
			at = i
			break
		}
	}
	if at < 0 {
		return tabs
	}
	dragged := tabs[at]
	others := make([]chatTab, 0, len(tabs)-1)
	others = append(others, tabs[:at]...)
	others = append(others, tabs[at+1:]...)

	best := tabs
	bestDistance := float32(math.Inf(1))
	for _, pinned := range []bool{true, false} {
		run := make([]chatTab, 0, len(others))
		rest := make([]chatTab, 0, len(others))
		for _, t := range others {
			if t.pinned == pinned {
				run = append(run, t)
				continue
			}
			rest = append(rest, t)
		}
		for slot := 0; slot <= len(run); slot++ {
			moved := dragged
			moved.pinned = pinned
			candidateRun := make([]chatTab, 0, len(run)+1)
			candidateRun = append(candidateRun, run[:slot]...)
			candidateRun = append(candidateRun, moved)
			candidateRun = append(candidateRun, run[slot:]...)
			candidate := make([]chatTab, 0, len(tabs))
			if pinned {
				candidate = append(candidate, candidateRun...)
				candidate = append(candidate, rest...)
			} else {
				candidate = append(candidate, rest...)
				candidate = append(candidate, candidateRun...)
			}
			var placement placedChatTab
			placed := false
			for _, s := range placeChatTabs(layoutChatTabs(candidate, activeID, stripWidth)) {
				if s.id == draggedID {
					placement, placed = s, true
					break
				}
			}
			if !placed {
				continue
			}
			centre := pointerX + (0.5-grabFraction)*placement.width
			distance := absDip(placement.x + placement.width/2 - centre)
			if pinned != dragged.pinned {
				distance += chatTabGroupSwitchPenalty
			}
			if distance < bestDistance {
				best, bestDistance = candidate, distance
			}
		}
	}
	return best
}

// chatTabPointer follows the pointer on the tab id: the middle button
// closes it, and the left button presses it for a click or drags it to
// another place in the strip — LobeHub's TabItem handleAuxClick and
// handlePointerDown with its useTabDrag listeners.
func (sh *Shell) chatTabPointer(id string, tab ui.Element, ev ui.PointerEvent) {
	if ev.Button == 2 {
		sh.middleClickTab(id, ev)
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		sh.pressChatTab(id, tab, ev)
	case ui.PointerMove:
		sh.moveChatTabDrag(ev)
	case ui.PointerRelease:
		sh.releaseChatTab(id, tab, ev)
	case ui.PointerCancel:
		// The press ends without a release — the system took it, or the
		// window lost the keyboard — so the drag leaves the order as it is.
		sh.finishChatTabDrag(false)
	}
}

// pressChatTab begins the press on the tab id: a left-button press with no
// Ctrl — a Ctrl+press starts no drag — records where along the tab it
// grabbed the tab and where the pointer stands, and the drag itself
// begins once the pointer moves chatTabDragThreshold DIPs.
func (sh *Shell) pressChatTab(id string, tab ui.Element, ev ui.PointerEvent) {
	if ev.Button != 0 || ev.Mods&ui.Ctrl != 0 {
		return
	}
	sh.finishChatTabDrag(false)
	grab := float32(chatTabGrabCentre)
	if b := tab.LayoutBounds(); b.W > 0 {
		grab = (ev.Window.X - b.X) / b.W
	}
	sh.chatTabDrag = &chatTabDrag{id: id, grabFraction: grab, startX: ev.Window.X}
}

// moveChatTabDrag follows the pointer while a press on a tab is held: the
// press becomes a drag once the pointer has moved chatTabDragThreshold
// DIPs sideways, and shows the candidate drop the pointer stands nearest.
func (sh *Shell) moveChatTabDrag(ev ui.PointerEvent) {
	d := sh.chatTabDrag
	if d == nil || d.canceled || ev.Button != 0 {
		return
	}
	if !d.engaged {
		if absDip(ev.Window.X-d.startX) < chatTabDragThreshold {
			return
		}
		d.engaged = true
	}
	sh.updateChatTabDrop(ev.Window.X)
}

// updateChatTabDrop works out the candidate drop the drag shows with the
// pointer at clientX, as LobeHub's useTabDrag update does: the candidate
// resolveChatTabDropTarget returns over the agent's tab order with the
// dragged tab in the run its last candidate put it, previewed at the slot
// the tab takes there. A pointer over a candidate the preview already
// shows changes nothing; a dragged tab that has left the strip gives the
// drag up.
func (sh *Shell) updateChatTabDrop(clientX float32) {
	d := sh.chatTabDrag
	if d == nil || sh.chatTabDrop == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	own := tabIndex(st, d.id)
	if own < 0 {
		sh.finishChatTabDrag(false)
		return
	}
	tabs := make([]chatTab, len(st.tabs))
	copy(tabs, st.tabs)
	pinned := tabs[own].pinned
	if d.hasDrop {
		pinned = d.drop.pinned
	}
	for i := range tabs {
		if tabs[i].id == d.id {
			tabs[i].pinned = pinned
		}
	}
	stripWidth := float32(0)
	if sh.chatTabsSize != nil {
		stripWidth = sh.chatTabsSize.Peek().Width
	}
	target := resolveChatTabDropTarget(st.active, d.id, d.grabFraction, clientX-sh.chatTabOriginX(), stripWidth, tabs)
	toIndex, at := -1, false
	for i := range target {
		if target[i].id == d.id {
			toIndex, at = i, target[i].pinned
			break
		}
	}
	if toIndex < 0 {
		return
	}
	if d.hasDrop && d.drop.toIndex == toIndex && d.drop.pinned == at {
		return
	}
	d.hasDrop = true
	d.drop = chatTabDrop{id: d.id, pinned: at, toIndex: toIndex}
	sh.chatTabDrop.Set(d.drop)
}

// chatTabOriginX is where the strip starts in the window: a drag measures
// its pointer from there, as LobeHub's useTabDrag measures pointerX from
// the strip's own left edge.
func (sh *Shell) chatTabOriginX() float32 {
	if !sh.chatTabsStrip.Valid() {
		return 0
	}
	return sh.chatTabsStrip.Bounds().X
}

// releaseChatTab ends the press on the tab id: a press that stayed a click
// activates the tab, as a click does, and a drag commits its candidate
// drop through moveChatTab — unless it was canceled, which leaves the
// order as it was. Either way the preview goes.
func (sh *Shell) releaseChatTab(id string, tab ui.Element, ev ui.PointerEvent) {
	d := sh.chatTabDrag
	if d == nil || d.id != id {
		return
	}
	if d.engaged {
		sh.finishChatTabDrag(!d.canceled)
		return
	}
	sh.finishChatTabDrag(false)
	if tab.LayoutBounds().Contains(ev.Window) {
		sh.activateTab(id)
	}
}

// finishChatTabDrag ends the press's drag: it commits the candidate drop
// through moveChatTab when commit says so and a candidate is previewed,
// and drops the preview and the press either way.
func (sh *Shell) finishChatTabDrag(commit bool) {
	d := sh.chatTabDrag
	sh.chatTabDrag = nil
	sh.previewChatTabDrop(chatTabDrop{})
	if d == nil || !d.engaged {
		return
	}
	if commit && !d.canceled && d.hasDrop {
		sh.moveChatTab(d.id, d.drop.toIndex, d.drop.pinned)
	}
}

// cancelChatTabDrag gives the drag the press holds up, as LobeHub's Escape
// does: the preview goes and the order stays as it was, and the press's
// release commits nothing.
func (sh *Shell) cancelChatTabDrag() {
	d := sh.chatTabDrag
	if d == nil || !d.engaged || d.canceled {
		return
	}
	d.canceled = true
	sh.previewChatTabDrop(chatTabDrop{})
}

// previewChatTabDrop publishes the candidate drop the strip previews.
func (sh *Shell) previewChatTabDrop(drop chatTabDrop) {
	if sh.chatTabDrop != nil {
		sh.chatTabDrop.Set(drop)
	}
}

// chatTabKey takes the keys a focused tab acts on, as LobeHub's TabItem
// handleKeyDown does: Alt+Shift+ArrowLeft and Alt+Shift+ArrowRight move
// the tab one slot along the strip, and Escape gives up the drag the
// pointer holds.
func (sh *Shell) chatTabKey(id string, k ui.KeyEvent) bool {
	if k.Key == ui.KeyEscape && k.Mods == 0 {
		if d := sh.chatTabDrag; d != nil && d.engaged && !d.canceled {
			sh.cancelChatTabDrag()
			return true
		}
		return false
	}
	if k.Mods&(ui.Alt|ui.Shift) != ui.Alt|ui.Shift {
		return false
	}
	switch k.Key {
	case ui.KeyLeft:
		sh.moveChatTabBy(id, -1)
	case ui.KeyRight:
		sh.moveChatTabBy(id, 1)
	default:
		return false
	}
	return true
}

// moveChatTabBy moves the tab id delta slots along the strip, as LobeHub's
// handleMoveBy does: the neighbour one slot over in strip order — when the
// neighbour is in the other run (the pinned boundary) nothing moves — and
// the move goes through moveChatTab, which keeps the tab's pinned state.
func (sh *Shell) moveChatTabBy(id string, delta int) {
	if sh.chatTabs == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	index := tabIndex(st, id)
	if index < 0 {
		return
	}
	next := index + delta
	if next < 0 || next >= len(st.tabs) {
		return
	}
	if st.tabs[next].pinned != st.tabs[index].pinned {
		return
	}
	sh.moveChatTab(id, next, st.tabs[next].pinned)
}

// moveChatTab moves the tab id to toIndex in the strip and into the run
// pinned names, as LobeHub's moveTab rule does: the tab is taken out of
// the order, then placed at the clamped slot of the run it lands in —
// pinned slots in 0..pinnedCount, flow slots from pinnedCount to the end
// of the rest — with the pinned state of that run, so dropping a flow tab
// on the pinned run pins it and dropping a pinned tab on the flow run
// unpins it. The active tab and the conversation the chat view shows do
// not change, and a move that lands the tab where it already stands
// changes nothing.
func (sh *Shell) moveChatTab(id string, toIndex int, pinned bool) {
	if sh.chatTabs == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.tabState(sh.chatAgentId)
	index := tabIndex(st, id)
	if index < 0 {
		return
	}
	rest := make([]chatTab, 0, len(st.tabs)-1)
	rest = append(rest, st.tabs[:index]...)
	rest = append(rest, st.tabs[index+1:]...)
	pinnedCount := 0
	for i := range rest {
		if rest[i].pinned {
			pinnedCount++
		}
	}
	position := 0
	if pinned {
		position = min(max(toIndex, 0), pinnedCount)
	} else {
		position = min(max(toIndex, pinnedCount), len(rest))
	}
	if position == index && st.tabs[index].pinned == pinned {
		return
	}
	moved := st.tabs[index]
	moved.pinned = pinned
	next := make([]chatTab, 0, len(st.tabs))
	next = append(next, rest[:position]...)
	next = append(next, moved)
	next = append(next, rest[position:]...)
	st.tabs = next
	sh.publishTabs(sh.chatAgentId)
}
