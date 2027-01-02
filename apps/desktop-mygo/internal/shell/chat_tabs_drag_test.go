package shell

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// tabOrder returns the ids of the open agent's tabs in strip order, the
// order the agent's tab state keeps.
func tabOrder(f *sessionFixture) string {
	out := ""
	for _, t := range tabStateOf(f).winTabs {
		key := t.route.topic
		if key == "" {
			key = t.route.section
		}
		out += key
		if t.pinned {
			out += "*"
		}
		out += " "
	}
	return out
}

// wantTabOrder checks the open agent's tab state against the ids expected
// in strip order, a star marking a pinned tab.
func wantTabOrder(t *testing.T, f *sessionFixture, what, want string) {
	t.Helper()
	eventually(t, f.tt, what, func() bool { return tabOrder(f) == want })
}

// tabCentre returns the middle of the named tab's box in its strip.
func tabCentre(t *testing.T, tt *ui.Tester, name string) ui.Point {
	t.Helper()
	r, ok := tabBounds(tt)[name]
	if !ok {
		t.Fatalf("no tab titled %q; tabs %q", name, chatTabNames(tt))
	}
	return r.Center()
}

// pressTab presses the pointer on the middle of the named tab and holds
// it down, as a drag begins.
func pressTab(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	tt.PressButton(tabCentre(t, tt, name), 0, 1)
}

// TestResolveChatTabDropTarget checks LobeHub's resolveDropTarget
// arithmetic: the slot of both runs whose centre is nearest the dragged
// tab's centre wins, ties keep the earlier slot, a candidate in the other
// run than the dragged tab's carries the group-switch penalty, and a tab
// is never filed behind a slot the strip hides in the overflow.
func TestResolveChatTabDropTarget(t *testing.T) {
	flow := []chatTab{{id: "a", title: "A"}, {id: "b", title: "B"}, {id: "c", title: "C"}}
	const width = float32(1200)
	slots := placeChatTabs(layoutChatTabs(flow, "c", width))
	if len(slots) != 3 || slots[0].x != 0 || slots[1].x != 202 || slots[2].x != 404 {
		t.Fatalf("flow slots = %+v, want 200 DIP tabs at x 0, 202 and 404", slots)
	}
	dragIndex := func(tabs []chatTab, id string) int {
		for i := range tabs {
			if tabs[i].id == id {
				return i
			}
		}
		return -1
	}
	for _, c := range []struct {
		pointerX float32
		index    int
		pinned   bool
		name     string
	}{
		{pointerX: 50, index: 0, pinned: true, name: "over the start of the strip: nearer the pinned slot than its own"},
		{pointerX: 302, index: 1, name: "over the second tab's centre"},
		{pointerX: 504, index: 2, name: "over the third tab's centre"},
		{pointerX: 403, index: 1, name: "midway between two centres"},
		{pointerX: 2000, index: 2, name: "past the strip's end"},
	} {
		got := resolveChatTabDropTarget("c", "a", 0.5, c.pointerX, width, flow)
		if idx := dragIndex(got, "a"); idx != c.index || got[idx].pinned != c.pinned {
			t.Errorf("drag a with the pointer at %.0f (%s) puts it at slot %d (pinned %v) of %v, want slot %d pinned %v",
				c.pointerX, c.name, idx, got[idx].pinned, slotIDs(got), c.index, c.pinned)
		}
	}

	pinned := []chatTab{
		{id: "p1", pinned: true}, {id: "p2", pinned: true},
		{id: "a"}, {id: "b"}, {id: "c"},
	}
	pslots := placeChatTabs(layoutChatTabs(pinned, "c", width))
	if len(pslots) != 5 || pslots[0].x != 0 || pslots[1].x != 34 || pslots[2].x != 81 {
		t.Fatalf("pinned slots = %+v, want pills at 0 and 34 and flow at 81", pslots)
	}
	// Resting just past the pinned run: the pinned slot's centre is 84, the
	// flow run's first is 181. At 130 the pinned slot is nearer by 34 DIPs
	// but the 12 DIP group-switch penalty keeps the tab in the flow run;
	// at 100 it wins and the tab joins the pinned run.
	if got := resolveChatTabDropTarget("c", "a", 0.5, 130, width, pinned); dragIndex(got, "a") != 2 || got[2].pinned {
		t.Errorf("pointer at 130 stays in the flow run at slot 2, got %v (pinned %v)", slotIDs(got), got[dragIndex(got, "a")].pinned)
	}
	if got := resolveChatTabDropTarget("c", "a", 0.5, 100, width, pinned); dragIndex(got, "a") != 2 || !got[2].pinned {
		t.Errorf("pointer at 100 joins the pinned run as its last pill, got %v", slotIDs(got))
	}
	// A pinned tab dragged over the first pill takes its place, still
	// pinned; over the flow run it leaves the pinned run.
	if got := resolveChatTabDropTarget("c", "p2", 0.5, 16, width, pinned); dragIndex(got, "p2") != 0 || !got[0].pinned {
		t.Errorf("pinned p2 dragged over the first pill lands at slot 0 pinned, got %v", slotIDs(got))
	}
	if got := resolveChatTabDropTarget("c", "p2", 0.5, 300, width, pinned); dragIndex(got, "p2") != 2 || got[2].pinned {
		t.Errorf("pinned p2 dragged over the flow run unpins to the first flow slot, got %v", slotIDs(got))
	}

	// A strip too narrow for its tabs: a pointer past the end never puts
	// the tab at a slot the layout hides in the overflow.
	var many []chatTab
	for i := 1; i <= 16; i++ {
		many = append(many, chatTab{id: fmt.Sprintf("t-%02d", i), title: fmt.Sprintf("Topic %02d", i)})
	}
	const narrow = float32(600)
	full := layoutChatTabs(many, "t-16", narrow)
	if len(full.hidden) == 0 {
		t.Fatalf("no tabs hidden at %.0f DIPs; the scenario does not exercise the overflow", narrow)
	}
	got := resolveChatTabDropTarget("t-16", "t-01", 0.5, 5000, narrow, many)
	at := dragIndex(got, "t-01")
	if at < 0 {
		t.Fatalf("t-01 missing from %v", slotIDs(got))
	}
	if hidden := layoutChatTabs(got, "t-16", narrow); slices.ContainsFunc(hidden.hidden, func(tb chatTab) bool { return tb.id == "t-01" }) {
		t.Errorf("t-01 dragged past the end lands at slot %d, which the strip hides in the overflow", at)
	}
}

// slotIDs names the tabs of an order, a star marking a pinned one.
func slotIDs(tabs []chatTab) string {
	out := ""
	for _, tb := range tabs {
		out += tb.id
		if tb.pinned {
			out += "*"
		}
		out += " "
	}
	return out
}

// openThreeTabs opens the Researcher's three conversations as tabs, the
// last one active.
func openThreeTabs(t *testing.T) *sessionFixture {
	t.Helper()
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat", "Beta chat", "Gamma chat")
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", "Alpha chat · Researcher")
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	waitTabs(t, f, "Alpha and Beta chat tabs", "Alpha chat · Researcher", "Beta chat · Researcher")
	openTopicInNewTab(t, f, "Researcher", "Gamma chat")
	waitTabs(t, f, "Alpha, Beta and Gamma chat tabs", "Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher")
	waitSelectedTab(t, f, "Gamma chat active", "Gamma chat · Researcher")
	eventually(t, f.tt, "Gamma chat's messages", func() bool { return f.tt.HasText("Gamma answer") })
	return f
}

// TestShellChatTabDragReorders checks dragging a flow tab along the strip
// as LobeHub's useTabDrag does: the strip previews the candidate order
// while the pointer is held — its layout the strip's own layout over the
// candidate — and releasing commits it, the active tab and the chat view
// left as they were, and the hotkeys and the strip's layout following the
// new order.
func TestShellChatTabDragReorders(t *testing.T) {
	f := openThreeTabs(t)
	pressTab(t, f.tt, "Alpha chat · Researcher")
	// A press alone changes nothing yet: no preview, no reorder.
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher"}) {
		t.Fatalf("tabs after the press = %q, want no reorder before the drag starts", got)
	}

	// One slot to the right: the strip previews Beta Alpha Gamma, the tab
	// state still in the old order.
	f.tt.MoveTo(tabCentre(t, f.tt, "Beta chat · Researcher"))
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Beta chat · Researcher", "Alpha chat · Researcher", "Gamma chat · Researcher"}) {
		t.Fatalf("tabs after dragging one slot = %q, want the preview Beta Alpha Gamma", got)
	}
	if got := tabOrder(f); got != "t-1 t-2 t-3 " {
		t.Errorf("tab state while previewing = %q, want the order the drag started with t-1 t-2 t-3", got)
	}
	wantPreviewLayout(t, f, []string{"Beta chat · Researcher", "Alpha chat · Researcher", "Gamma chat · Researcher"})

	// Across several slots: the preview follows the pointer to the end.
	to := tabCentre(t, f.tt, "Gamma chat · Researcher")
	f.tt.MoveTo(to)
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Beta chat · Researcher", "Gamma chat · Researcher", "Alpha chat · Researcher"}) {
		t.Fatalf("tabs after dragging across the strip = %q, want Beta Gamma Alpha", got)
	}
	wantPreviewLayout(t, f, []string{"Beta chat · Researcher", "Gamma chat · Researcher", "Alpha chat · Researcher"})

	f.tt.ReleaseButton(to, 0)
	wantTabOrder(t, f, "the dropped order committed", "t-2 t-3 t-1 ")
	waitSelectedTab(t, f, "the active tab unchanged by the drop", "Gamma chat · Researcher")
	if got := f.sh.chatTopicId.Peek(); got != "t-3" {
		t.Errorf("chat view topic after the drop = %q, want t-3 (the same conversation)", got)
	}
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Beta chat · Researcher", "Gamma chat · Researcher", "Alpha chat · Researcher"}) {
		t.Errorf("tabs after the drop = %q, want Beta Gamma Alpha", got)
	}
	// The strip's own layout over the new order is the strip the drop left.
	wantPreviewLayout(t, f, []string{"Beta chat · Researcher", "Gamma chat · Researcher", "Alpha chat · Researcher"})

	// The hotkeys follow the new order: Cmd/Ctrl+1 is now Beta, 2 Gamma, 3
	// Alpha, and Ctrl+Tab cycles in the new order.
	f.tt.Key(ui.Cmd, ui.Key1)
	waitSelectedTab(t, f, "Beta chat first on Cmd/Ctrl+1", "Beta chat · Researcher")
	f.tt.Key(ui.Cmd, ui.Key3)
	waitSelectedTab(t, f, "Alpha chat third on Cmd/Ctrl+3", "Alpha chat · Researcher")
	f.tt.Key(ui.Ctrl, ui.KeyTab)
	waitSelectedTab(t, f, "Ctrl+Tab wraps to Beta chat from the last tab", "Beta chat · Researcher")

	// The context menu's enable counts follow the new order: the moved
	// tab is the last, so Close tabs to the left reaches the two before it
	// and Close tabs to the right reaches none.
	_, enabled := openTabMenu(t, f, "Alpha chat · Researcher")
	if !enabled[chatTabCloseLeftLabel] || enabled[chatTabCloseRightLabel] {
		t.Errorf("context menu of the moved last tab: Close tabs to the left enabled=%v, Close tabs to the right enabled=%v, want left reachable and right not",
			enabled[chatTabCloseLeftLabel], enabled[chatTabCloseRightLabel])
	}
	f.tt.CloseMenu()

	// The moved tab is the same tab: its title and its conversation.
	if err := f.tt.Click("Alpha chat · Researcher"); err != nil {
		t.Fatalf("click Alpha chat: %v", err)
	}
	waitSelectedTab(t, f, "Alpha chat active again", "Alpha chat · Researcher")
	eventually(t, f.tt, "Alpha chat's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})

	// The closed stack follows the new order too: closing the moved tab and
	// reopening it puts it back where the drop left it, the last slot.
	if err := f.tt.Click("Close Alpha chat · Researcher"); err != nil {
		t.Fatalf("click Close Alpha chat: %v", err)
	}
	waitTabs(t, f, "Alpha chat closed", "Beta chat · Researcher", "Gamma chat · Researcher")
	f.tt.Key(ui.Cmd|ui.Shift, ui.KeyT)
	wantTabOrder(t, f, "Alpha chat reopened at the place its drop gave it", "t-2 t-3 t-1 ")
	waitTabs(t, f, "Alpha chat back at the end of the strip", "Beta chat · Researcher", "Gamma chat · Researcher", "Alpha chat · Researcher")
	waitSelectedTab(t, f, "Alpha chat active after the reopen", "Alpha chat · Researcher")
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// previewTabs returns the order the strip previews: the agent's tabs with
// the drag's candidate drop laid over them — LobeHub's stripOrder, the
// dragged tab leaving the order and going back at the candidate's slot in
// the run the candidate puts it.
func previewTabs(f *sessionFixture) []chatTab {
	state := tabStateOf(f).winTabs
	drop := f.sh.chatTabDrop.Peek()
	if drop.id == "" {
		return state
	}
	rest := make([]chatTab, 0, len(state))
	var moved chatTab
	for _, tb := range state {
		if tb.id == drop.id {
			moved = tb
			continue
		}
		rest = append(rest, tb)
	}
	moved.pinned = drop.pinned
	at := min(max(drop.toIndex, 0), len(rest))
	out := make([]chatTab, 0, len(state))
	out = append(out, rest[:at]...)
	out = append(out, moved)
	out = append(out, rest[at:]...)
	return out
}

// wantPreviewLayout checks the strip draws the tabs of the previewed order
// as layoutChatTabs lays them out: the pinned pills at the head, the
// divider after them, then the flow tabs at the widths the layout gives
// them, each where the strip's own layout puts it.
func wantPreviewLayout(t *testing.T, f *sessionFixture, names []string) {
	t.Helper()
	strip, ok := tabStrip(f.tt)
	if !ok {
		t.Fatalf("tab strip missing; tabs %q", chatTabNames(f.tt))
	}
	order := previewTabs(f)
	titles := make([]string, 0, len(order))
	for _, tb := range order {
		titles = append(titles, tb.title)
	}
	if !slices.Equal(titles, names) {
		t.Fatalf("previewed order = %q, want %q", titles, names)
	}
	layout := layoutChatTabs(order, f.sh.chatTabActive.Peek(), strip.Bounds.W)
	bounds := tabBounds(f.tt)
	x := strip.Bounds.X
	for _, p := range layout.pinned {
		got, ok := bounds[p.tab.title]
		if !ok {
			t.Fatalf("no tab %q in the strip", p.tab.title)
		}
		if got.X != x || got.W != chatTabPinnedWidth {
			t.Errorf("pinned tab %q at x=%.0f w=%.0f, want x=%.0f w=%d", p.tab.title, got.X, got.W, x, chatTabPinnedWidth)
		}
		x += chatTabPinnedWidth + chatTabGap
	}
	if len(layout.pinned) > 0 {
		x += chatTabPinnedDividerWidth
	}
	for _, p := range layout.visible {
		got, ok := bounds[p.tab.title]
		if !ok {
			t.Fatalf("no tab %q in the strip", p.tab.title)
		}
		if got.X != x || got.W != p.width {
			t.Errorf("flow tab %q at x=%.0f w=%.0f, want x=%.0f w=%.0f", p.tab.title, got.X, got.W, x, p.width)
		}
		x += p.width + chatTabGap
	}
}

// TestShellChatTabDragAcrossPinnedRun checks that a drag reaches both runs
// as LobeHub's resolveDropTarget does: a flow tab dragged onto the pinned
// run previews as the 32 DIP pill it would become and drops pinned into
// the pinned slot, a pill dragged over the other pill reorders the pinned
// run, and a pinned tab dragged onto the flow run previews as the flow tab
// it would become and drops unpinned — the pinned flag following the run,
// the pinned tabs leading behind the divider, and the active tab and the
// shown conversation left as they were.
func TestShellChatTabDragAcrossPinnedRun(t *testing.T) {
	f := openThreeTabs(t)
	chooseTabMenu(t, f, "Beta chat · Researcher", "Pin tab")
	wantTabOrder(t, f, "Beta chat pinned to the head", "t-2* t-1 t-3 ")
	waitTabs(t, f, "Beta chat pinned at the head", "Beta chat · Researcher", "Alpha chat · Researcher", "Gamma chat · Researcher")

	// Drag the flow Alpha chat onto the pinned pill: the preview is the
	// pinned run of two 32 DIP pills with Alpha chat first.
	at := tabCentre(t, f.tt, "Alpha chat · Researcher")
	f.tt.PressButton(at, 0, 1)
	to := tabCentre(t, f.tt, "Beta chat · Researcher")
	f.tt.MoveTo(to)
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher"}) {
		t.Fatalf("preview over the pinned pill = %q, want Alpha chat in the pinned run", got)
	}
	wantPreviewLayout(t, f, []string{"Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher"})
	if r := tabBounds(f.tt)["Alpha chat · Researcher"]; r.W != chatTabPinnedWidth {
		t.Errorf("previewed pinned tab width = %.0f, want the %d DIP pill", r.W, chatTabPinnedWidth)
	}
	if got := tabOrder(f); got != "t-2* t-1 t-3 " {
		t.Errorf("tab state while previewing a pinned drop = %q, want it unchanged", got)
	}
	f.tt.ReleaseButton(to, 0)
	wantTabOrder(t, f, "Alpha chat dropped pinned at the head", "t-1* t-2* t-3 ")
	waitTabs(t, f, "two pinned pills ahead of Gamma chat", "Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher")
	waitSelectedTab(t, f, "the active tab unchanged by the pinned drop", "Gamma chat · Researcher")
	if got := f.sh.chatTopicId.Peek(); got != "t-3" {
		t.Errorf("chat view topic after the pinned drop = %q, want t-3", got)
	}
	// The pinned divider stands after both pills, and both pills are 32
	// DIP wide: the layout follows the new order.
	strip, _ := tabStrip(f.tt)
	div, ok := pinnedDivider(f.tt)
	if !ok {
		t.Fatalf("pinned divider missing after the drop")
	}
	wantDivX := strip.Bounds.X + 2*(chatTabPinnedWidth+chatTabGap) + chatTabPinnedDividerMargin
	if div.X != wantDivX {
		t.Errorf("pinned divider at x=%.0f, want x=%.0f after two pinned tabs", div.X, wantDivX)
	}

	// A pill dragged over the other pill reorders the pinned run.
	at = tabCentre(t, f.tt, "Beta chat · Researcher")
	f.tt.PressButton(at, 0, 1)
	to = tabCentre(t, f.tt, "Alpha chat · Researcher")
	f.tt.MoveTo(to)
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Beta chat · Researcher", "Alpha chat · Researcher", "Gamma chat · Researcher"}) {
		t.Fatalf("preview of a pill dragged over the other pill = %q, want Beta chat leading", got)
	}
	wantPreviewLayout(t, f, []string{"Beta chat · Researcher", "Alpha chat · Researcher", "Gamma chat · Researcher"})
	f.tt.ReleaseButton(to, 0)
	wantTabOrder(t, f, "Beta chat dropped at the head of the pinned run, still pinned", "t-2* t-1* t-3 ")
	waitSelectedTab(t, f, "the active tab unchanged by the pinned reorder", "Gamma chat · Researcher")

	// Drag the pinned Alpha chat back onto the flow run: it previews as a
	// flow tab and drops unpinned after the pinned pill.
	strip, _ = tabStrip(f.tt)
	at = tabCentre(t, f.tt, "Alpha chat · Researcher")
	f.tt.PressButton(at, 0, 1)
	to = ui.Point{X: strip.Bounds.X + strip.Bounds.W - 30, Y: at.Y}
	f.tt.MoveTo(to)
	preview := chatTabNames(f.tt)
	if len(preview) != 3 || preview[0] != "Beta chat · Researcher" || preview[2] != "Alpha chat · Researcher" {
		t.Fatalf("preview of a pinned tab dragged onto the flow run = %q, want Beta chat leading and Alpha chat in the flow run", preview)
	}
	if r := tabBounds(f.tt)["Alpha chat · Researcher"]; r.W == chatTabPinnedWidth {
		t.Errorf("previewed flow tab width = %.0f, want a flow width", r.W)
	}
	if got := tabBounds(f.tt)["Gamma chat · Researcher"]; got.W != chatTabFlowWidth(t, f, []string{"Beta chat · Researcher", "Gamma chat · Researcher", "Alpha chat · Researcher"}, "Gamma chat · Researcher") {
		t.Errorf("flow tab Gamma chat width while previewing = %.0f, want the layout's flow width", got.W)
	}
	f.tt.ReleaseButton(to, 0)
	wantTabOrder(t, f, "Alpha chat dropped unpinned into the flow run", "t-2* t-3 t-1 ")
	waitSelectedTab(t, f, "the active tab unchanged by the unpinned drop", "Gamma chat · Researcher")
	if got := tabBounds(f.tt)["Beta chat · Researcher"]; got.W != chatTabPinnedWidth {
		t.Errorf("remaining pinned tab width = %.0f, want the %d DIP pill", got.W, chatTabPinnedWidth)
	}
	if got := tabBounds(f.tt)["Alpha chat · Researcher"]; got.W == chatTabPinnedWidth {
		t.Errorf("unpinned Alpha chat width = %.0f, want a flow width", got.W)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// chatTabFlowWidth returns the width layoutChatTabs gives the named tab
// when the strip shows the tabs in titles' order.
func chatTabFlowWidth(t *testing.T, f *sessionFixture, titles []string, title string) float32 {
	t.Helper()
	strip, ok := tabStrip(f.tt)
	if !ok {
		t.Fatalf("tab strip missing")
	}
	byTitle := map[string]chatTab{}
	for _, tb := range previewTabs(f) {
		byTitle[tb.title] = tb
	}
	order := make([]chatTab, 0, len(titles))
	for _, name := range titles {
		tb, ok := byTitle[name]
		if !ok {
			t.Fatalf("no tab titled %q", name)
		}
		order = append(order, tb)
	}
	layout := layoutChatTabs(order, f.sh.chatTabActive.Peek(), strip.Bounds.W)
	for _, p := range layout.visible {
		if p.tab.title == title {
			return p.width
		}
	}
	t.Fatalf("tab %q is not visible in the layout of %q", title, titles)
	return 0
}

// TestShellChatTabDragThreshold checks the press that is not a drag: a
// pointer that moves less than LobeHub's 4 DIP threshold leaves the press
// a click, which activates the tab, and a Ctrl+press starts no drag at
// all and activates nothing.
func TestShellChatTabDragThreshold(t *testing.T) {
	f := openThreeTabs(t)
	at := tabCentre(t, f.tt, "Alpha chat · Researcher")
	f.tt.PressButton(at, 0, 1)
	f.tt.MoveTo(ui.Point{X: at.X + chatTabDragThreshold - 1, Y: at.Y})
	if f.sh.chatTabDrag == nil || f.sh.chatTabDrag.engaged {
		t.Errorf("drag after %d DIP = %+v, want a press that has not engaged", chatTabDragThreshold-1, f.sh.chatTabDrag)
	}
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher"}) {
		t.Errorf("tabs during a press under the threshold = %q, want unchanged", got)
	}
	f.tt.ReleaseButton(ui.Point{X: at.X + chatTabDragThreshold - 1, Y: at.Y}, 0)
	waitSelectedTab(t, f, "the press under the threshold stayed a click on Alpha chat", "Alpha chat · Researcher")
	if got := tabOrder(f); got != "t-1 t-2 t-3 " {
		t.Errorf("tab order after a click under the threshold = %q, want unchanged", got)
	}

	// Exactly the threshold engages the drag.
	at = tabCentre(t, f.tt, "Gamma chat · Researcher")
	f.tt.PressButton(at, 0, 1)
	f.tt.MoveTo(ui.Point{X: at.X + chatTabDragThreshold, Y: at.Y})
	if d := f.sh.chatTabDrag; d == nil || !d.engaged {
		t.Errorf("drag at %d DIPs = %+v, want the drag engaged", chatTabDragThreshold, d)
	}
	f.tt.Key(0, ui.KeyEscape)
	f.tt.ReleaseButton(ui.Point{X: at.X + chatTabDragThreshold, Y: at.Y}, 0)
	if got := tabOrder(f); got != "t-1 t-2 t-3 " {
		t.Errorf("tab order after a drag given up at once = %q, want unchanged", got)
	}

	// Ctrl+press starts no drag — however far it moves — and activates
	// nothing.
	at = tabCentre(t, f.tt, "Beta chat · Researcher")
	f.tt.HoldModifiers(ui.Ctrl)
	f.tt.PressButton(at, 0, 1)
	f.tt.MoveTo(tabCentre(t, f.tt, "Gamma chat · Researcher"))
	if f.sh.chatTabDrag != nil {
		t.Errorf("Ctrl+press began a drag: %+v", f.sh.chatTabDrag)
	}
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher"}) {
		t.Errorf("tabs during a Ctrl+drag = %q, want unchanged", got)
	}
	f.tt.ReleaseButton(tabCentre(t, f.tt, "Gamma chat · Researcher"), 0)
	f.tt.HoldModifiers(0)
	waitSelectedTab(t, f, "the active tab unchanged by a Ctrl+press", "Alpha chat · Researcher")
	if got := tabOrder(f); got != "t-1 t-2 t-3 " {
		t.Errorf("tab order after a Ctrl+press = %q, want unchanged", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabDragEscapeAndBlurCancel checks the two ways a drag is
// given up: Escape puts the strip back as it was and stops the drag
// following the pointer, and the window losing the keyboard (the pointer
// cancelled) does the same — the release commits nothing either way.
func TestShellChatTabDragEscapeAndBlurCancel(t *testing.T) {
	f := openThreeTabs(t)
	at := tabCentre(t, f.tt, "Alpha chat · Researcher")
	f.tt.PressButton(at, 0, 1)
	to := tabCentre(t, f.tt, "Gamma chat · Researcher")
	f.tt.MoveTo(to)
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Beta chat · Researcher", "Gamma chat · Researcher", "Alpha chat · Researcher"}) {
		t.Fatalf("preview before Escape = %q, want Beta Gamma Alpha", got)
	}
	f.tt.Key(0, ui.KeyEscape)
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher"}) {
		t.Errorf("tabs after Escape = %q, want the order the drag started with", got)
	}
	// The pointer still held, the drag no longer follows it.
	back := tabCentre(t, f.tt, "Beta chat · Researcher")
	f.tt.MoveTo(back)
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher"}) {
		t.Errorf("tabs after moving past a canceled drag = %q, want no preview", got)
	}
	f.tt.ReleaseButton(back, 0)
	if got := tabOrder(f); got != "t-1 t-2 t-3 " {
		t.Errorf("tab order after releasing a canceled drag = %q, want unchanged", got)
	}
	waitSelectedTab(t, f, "the active tab unchanged by a canceled drag", "Gamma chat · Researcher")

	// The window losing the keyboard cancels the drag too.
	at = tabCentre(t, f.tt, "Alpha chat · Researcher")
	f.tt.PressButton(at, 0, 1)
	to = tabCentre(t, f.tt, "Gamma chat · Researcher")
	f.tt.MoveTo(to)
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Beta chat · Researcher", "Gamma chat · Researcher", "Alpha chat · Researcher"}) {
		t.Fatalf("preview before the blur = %q, want Beta Gamma Alpha", got)
	}
	f.tt.SetFocused(false)
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher"}) {
		t.Errorf("tabs after the window lost the keyboard = %q, want the order the drag started with", got)
	}
	if f.sh.chatTabDrag != nil {
		t.Errorf("drag still held after the window lost the keyboard: %+v", f.sh.chatTabDrag)
	}
	f.tt.SetFocused(true)
	f.tt.ReleaseButton(to, 0)
	if got := tabOrder(f); got != "t-1 t-2 t-3 " {
		t.Errorf("tab order after the blur-canceled drag = %q, want unchanged", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// focusChatTab clicks the named tab, which makes it the active tab and
// leaves the keyboard focus on it: a pressed tab takes the focus.
func focusChatTab(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	r, ok := tabBounds(tt)[name]
	if !ok {
		t.Fatalf("no tab titled %q to focus; tabs %q", name, chatTabNames(tt))
	}
	tt.ClickAt(r.Center())
}

// TestShellChatTabKeyboardMove checks Alt+Shift+ArrowLeft and
// Alt+Shift+ArrowRight on a focused tab (LobeHub's TabItem handleKeyDown →
// handleMoveBy): the tab moves one slot within its own run through the
// moveTab rule, keeps its pinned state, the active tab and the shown
// conversation stay as they are, and nothing moves across the pinned
// boundary or past either end of the strip.
func TestShellChatTabKeyboardMove(t *testing.T) {
	f := openThreeTabs(t)
	focusChatTab(t, f.tt, "Beta chat · Researcher")
	waitSelectedTab(t, f, "Beta chat active after the click", "Beta chat · Researcher")
	f.tt.Key(ui.Alt|ui.Shift, ui.KeyLeft)
	wantTabOrder(t, f, "Alt+Shift+ArrowLeft moves Beta chat one slot left", "t-2 t-1 t-3 ")
	waitTabs(t, f, "Beta chat ahead of Alpha chat", "Beta chat · Researcher", "Alpha chat · Researcher", "Gamma chat · Researcher")
	waitSelectedTab(t, f, "the active tab unchanged by the keyboard move", "Beta chat · Researcher")
	f.tt.Key(ui.Alt|ui.Shift, ui.KeyRight)
	wantTabOrder(t, f, "Alt+Shift+ArrowRight moves Beta chat one slot right", "t-1 t-2 t-3 ")
	waitTabs(t, f, "Beta chat back behind Alpha chat", "Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher")
	waitSelectedTab(t, f, "the active tab unchanged by the second keyboard move", "Beta chat · Researcher")
	if got := f.sh.chatTopicId.Peek(); got != "t-2" {
		t.Errorf("chat view topic after the keyboard moves = %q, want t-2 (the same conversation)", got)
	}

	// At the start of the strip nothing moves further left.
	focusChatTab(t, f.tt, "Alpha chat · Researcher")
	waitSelectedTab(t, f, "Alpha chat active after the click", "Alpha chat · Researcher")
	f.tt.Key(ui.Alt|ui.Shift, ui.KeyLeft)
	if got := tabOrder(f); got != "t-1 t-2 t-3 " {
		t.Errorf("tab order after ArrowLeft on the first tab = %q, want unchanged", got)
	}
	// At the end nothing moves right.
	focusChatTab(t, f.tt, "Gamma chat · Researcher")
	waitSelectedTab(t, f, "Gamma chat active after the click", "Gamma chat · Researcher")
	f.tt.Key(ui.Alt|ui.Shift, ui.KeyRight)
	if got := tabOrder(f); got != "t-1 t-2 t-3 " {
		t.Errorf("tab order after ArrowRight on the last tab = %q, want unchanged", got)
	}

	// Pinned tabs move within the pinned run and keep their pin.
	chooseTabMenu(t, f, "Alpha chat · Researcher", "Pin tab")
	chooseTabMenu(t, f, "Beta chat · Researcher", "Pin tab")
	wantTabOrder(t, f, "Alpha chat and Beta chat pinned ahead of Gamma chat", "t-1* t-2* t-3 ")
	focusChatTab(t, f.tt, "Beta chat · Researcher")
	waitSelectedTab(t, f, "Beta chat active after the click on its pill", "Beta chat · Researcher")
	f.tt.Key(ui.Alt|ui.Shift, ui.KeyLeft)
	wantTabOrder(t, f, "Beta chat moved ahead of the other pill, still pinned", "t-2* t-1* t-3 ")
	waitTabs(t, f, "Beta chat ahead of Alpha chat", "Beta chat · Researcher", "Alpha chat · Researcher", "Gamma chat · Researcher")
	waitSelectedTab(t, f, "the active tab unchanged by the pinned move", "Beta chat · Researcher")
	// ArrowRight on the last pill would reach the flow run: nothing moves.
	focusChatTab(t, f.tt, "Alpha chat · Researcher")
	waitSelectedTab(t, f, "Alpha chat active after the click on its pill", "Alpha chat · Researcher")
	f.tt.Key(ui.Alt|ui.Shift, ui.KeyRight)
	if got := tabOrder(f); got != "t-2* t-1* t-3 " {
		t.Errorf("tab order after ArrowRight on the last pill = %q, want nothing moved across the pinned boundary", got)
	}
	// ArrowLeft on the first flow tab would reach the pinned run: nothing.
	focusChatTab(t, f.tt, "Gamma chat · Researcher")
	waitSelectedTab(t, f, "Gamma chat active after the click", "Gamma chat · Researcher")
	f.tt.Key(ui.Alt|ui.Shift, ui.KeyLeft)
	if got := tabOrder(f); got != "t-2* t-1* t-3 " {
		t.Errorf("tab order after ArrowLeft on the first flow tab = %q, want nothing moved across the pinned boundary", got)
	}
	// Other modifiers are not the shortcut (Alt+ArrowLeft is the History
	// menu's Back; the tab move needs Alt+Shift).
	f.tt.Key(ui.Ctrl, ui.KeyLeft)
	if got := tabOrder(f); got != "t-2* t-1* t-3 " {
		t.Errorf("tab order after Ctrl+ArrowLeft = %q, want unchanged", got)
	}
	if got := tabBounds(f.tt)["Beta chat · Researcher"].W; got != chatTabPinnedWidth {
		t.Errorf("moved pinned tab width = %.0f, want the %d DIP pill kept", got, chatTabPinnedWidth)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabDragOverflow checks that the overflow control and its
// list follow a dropped order, and that a drag past the visible end never
// files the tab behind the tabs the strip hides.
func TestShellChatTabDragOverflow(t *testing.T) {
	f := avatarTabsFixture(t, 16)
	openTopicTabs(t, f, 16)
	eventually(t, f.tt, "the 16 tabs", func() bool { return len(chatTabs(f.tt)) == 16 })
	f.tt.Resize(960, 600)
	f.tt.Frame()
	eventually(t, f.tt, "the overflow control", func() bool {
		_, ok := overflowControl(f.tt)
		return ok
	})
	strip, _ := tabStrip(f.tt)
	before := chatTabNames(f.tt)
	layout := layoutChatTabs(tabStateOf(f).winTabs, f.sh.chatTabActive.Peek(), strip.Bounds.W)
	if len(layout.hidden) == 0 {
		t.Fatalf("no tabs hidden at 960 DIPs; the scenario does not exercise the overflow")
	}
	hiddenBefore := 0
	for _, h := range layout.hidden {
		if !slices.Contains(before, h.title) {
			hiddenBefore++
		}
	}
	if len(layout.hidden) != hiddenBefore {
		t.Fatalf("layout hides %d tabs, %d of them outside the strip %q", len(layout.hidden), hiddenBefore, before)
	}

	// Drag the second visible flow tab far past the right end: it lands on
	// the last visible slot, never behind the tabs the overflow hides.
	dragged := before[1]
	at := tabCentre(t, f.tt, dragged)
	f.tt.PressButton(at, 0, 1)
	past := ui.Point{X: strip.Bounds.X + strip.Bounds.W + 400, Y: at.Y}
	f.tt.MoveTo(past)
	preview := chatTabNames(f.tt)
	if len(preview) != len(before) {
		t.Fatalf("preview while dragging past the end = %q, want the same %d visible tabs", preview, len(before))
	}
	if !slices.Contains(preview, dragged) {
		t.Fatalf("preview %q hides the dragged tab %q, want it in the last visible slot", preview, dragged)
	}
	if slices.Index(preview, dragged) <= slices.Index(before, dragged) {
		t.Errorf("dragged tab %q at visible slot %d of %q, want it further along than %d", dragged, slices.Index(preview, dragged), preview, slices.Index(before, dragged))
	}
	f.tt.ReleaseButton(past, 0)
	after := chatTabNames(f.tt)
	if !slices.Equal(after, preview) {
		t.Errorf("visible tabs after the drop = %q, want the previewed %q", after, preview)
	}
	state := tabStateOf(f).winTabs
	order := make([]string, 0, len(state))
	for _, tb := range state {
		order = append(order, tb.title)
	}
	if at := slices.Index(order, dragged); at < 0 || at >= len(preview) {
		t.Errorf("dragged tab %q at place %d of the tab order %q, want it among the %d visible tabs", dragged, at, order, len(preview))
	}

	// The overflow control still counts the hidden tabs, and its list is
	// the hidden ones in the new order: never the dragged tab, and the
	// list plus the visible strip is every tab.
	control, ok := overflowControl(f.tt)
	if !ok {
		t.Fatalf("overflow control gone after the drop; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click(control.Name); err != nil {
		t.Fatalf("click the overflow control: %v", err)
	}
	var menu []string
	for _, a := range f.tt.AccessAll() {
		if a.Role == ui.RoleMenuItem {
			menu = append(menu, a.Name)
		}
	}
	if slices.Contains(menu, dragged) {
		t.Errorf("overflow list %q holds the dragged tab, want only the hidden tabs", menu)
	}
	if len(menu)+len(after) != 16 {
		t.Errorf("overflow list (%d) + visible tabs (%d) = %d, want the 16 tabs", len(menu), len(after), len(menu)+len(after))
	}
	if want := fmt.Sprintf("%d more tabs", len(menu)); control.Name != want {
		t.Errorf("overflow control reads %q, want %q", control.Name, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
