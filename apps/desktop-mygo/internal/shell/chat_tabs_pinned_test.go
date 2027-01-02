package shell

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// pinnedDivider returns the box of the strip's pinned divider: the 1 DIP
// wide, 18 DIP high separator between the pinned run and the flow tabs.
func pinnedDivider(tt *ui.Tester) (ui.Rect, bool) {
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleSeparator && a.Bounds.W <= 2 && a.Bounds.H >= 8 {
			return a.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// wantFlowWidths returns the widths the strip's layout gives flowCount flow
// tabs beside pinnedCount pinned tabs across stripWidth: LobeHub's
// allocateTabWidths arithmetic over the usable width the strip leaves —
// stripWidth minus the pinned run, pinnedCount*(32+2) + 13 while any tab
// is pinned, minus the New tab button's 26+2 — with activeFlow the active
// tab's place among the flow tabs, -1 while none of them is active.
func wantFlowWidths(stripWidth float32, pinnedCount, flowCount, activeFlow int) []float32 {
	pinnedWidth := float32(0)
	if pinnedCount > 0 {
		pinnedWidth = float32(pinnedCount*(chatTabPinnedWidth+chatTabGap)) + chatTabPinnedDividerWidth
	}
	_, widths, _ := allocateChatTabWidths(activeFlow, flowCount, stripWidth-pinnedWidth-chatTabNewButtonWidth)
	return widths
}

// TestShellChatTabPinUnpinOrder checks pin and unpin's place in the strip:
// Pin tab moves the tab to the end of the pinned run at the head of the
// strip, Unpin tab to the first slot after that run, and the strip order
// is the tab order — the Ctrl/Cmd+digit hotkeys, Ctrl+Tab cycling, the
// close-neighbour fallback and the pinned state kept per agent all follow
// it.
func TestShellChatTabPinUnpinOrder(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", "Alpha chat")
	clickConversationRow(t, f.tt, "Beta chat")
	waitTabs(t, f, "Beta chat's tab", "Alpha chat", "Beta chat")
	clickConversationRow(t, f.tt, "Gamma chat")
	waitTabs(t, f, "Gamma chat's tab", "Alpha chat", "Beta chat", "Gamma chat")
	waitSelectedTab(t, f, "Gamma chat active", "Gamma chat")

	// Pin Beta: it moves to the head of the strip, the pinned run's first
	// slot.
	chooseTabMenu(t, f, "Beta chat", "Pin tab")
	waitTabs(t, f, "Beta chat pinned to the head", "Beta chat", "Alpha chat", "Gamma chat")
	// Pin Gamma: it goes to the end of the pinned run, ahead of the flow
	// tabs.
	chooseTabMenu(t, f, "Gamma chat", "Pin tab")
	waitTabs(t, f, "Gamma chat at the end of the pinned run", "Beta chat", "Gamma chat", "Alpha chat")

	// The hotkeys follow the strip order: Cmd/Ctrl+1 is Beta, 2 Gamma, 3
	// Alpha, and 9 the last tab.
	f.tt.Key(ui.Cmd, ui.Key1)
	waitSelectedTab(t, f, "Beta chat first tab on Cmd/Ctrl+1", "Beta chat")
	f.tt.Key(ui.Cmd, ui.Key2)
	waitSelectedTab(t, f, "Gamma chat second tab on Cmd/Ctrl+2", "Gamma chat")
	f.tt.Key(ui.Cmd, ui.Key3)
	waitSelectedTab(t, f, "Alpha chat third tab on Cmd/Ctrl+3", "Alpha chat")
	f.tt.Key(ui.Cmd, ui.Key9)
	waitSelectedTab(t, f, "Alpha chat last tab on Cmd/Ctrl+9", "Alpha chat")
	// Ctrl+Tab wraps from the last tab back to the first, the pinned Beta.
	f.tt.Key(ui.Ctrl, ui.KeyTab)
	waitSelectedTab(t, f, "Beta chat first tab on Ctrl+Tab wrap", "Beta chat")

	// Unpin Beta: it moves to the first slot after the pinned run — after
	// Gamma, before Alpha.
	chooseTabMenu(t, f, "Beta chat", "Unpin tab")
	waitTabs(t, f, "Beta chat first after the pinned run", "Gamma chat", "Beta chat", "Alpha chat")
	f.tt.Key(ui.Cmd, ui.Key1)
	waitSelectedTab(t, f, "Gamma chat first tab on Cmd/Ctrl+1", "Gamma chat")
	f.tt.Key(ui.Cmd, ui.Key2)
	waitSelectedTab(t, f, "Beta chat second tab on Cmd/Ctrl+2", "Beta chat")

	// The pinned state lives with the agent's tab state: leaving the chat
	// for another agent and coming back restores the order with Gamma's
	// pinned pill still at the head.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents list", func() bool { return f.tt.HasExactText("Writer") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	waitTabs(t, f, "Researcher's tabs restored", "Gamma chat", "Beta chat", "Alpha chat")
	if r := tabBounds(f.tt)["Gamma chat"]; r.W != chatTabPinnedWidth {
		t.Errorf("restored pinned Gamma chat width = %v, want %d DIP", r.W, chatTabPinnedWidth)
	}
	if r := tabBounds(f.tt)["Beta chat"]; r.W == chatTabPinnedWidth {
		t.Errorf("restored unpinned Beta chat width = %v, want a flow width", r.W)
	}

	// The close-neighbour fallback follows the strip order: with Beta
	// chat active, its close leaves the tab to its right, Alpha chat.
	f.tt.Key(ui.Cmd, ui.Key2)
	waitSelectedTab(t, f, "Beta chat active before its close", "Beta chat")
	eventually(t, f.tt, "Beta chat's messages", func() bool { return f.tt.HasText("Beta answer") })
	if err := f.tt.Click("Close Beta chat"); err != nil {
		t.Fatalf("click Close Beta chat: %v", err)
	}
	waitTabs(t, f, "Beta chat closed", "Gamma chat", "Alpha chat")
	waitSelectedTab(t, f, "the tab to Beta chat's right (Alpha chat) active", "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages after the close", func() bool {
		return f.tt.HasText("Alpha answer")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabPinnedLayout checks LobeHub's pinned-run geometry: each
// pinned tab a fixed 32 DIP pill showing only the centred avatar, the 1 DIP
// wide 18 DIP high separator 6 DIP clear of the pinned run and the flow
// tabs, the flow tabs laid out by allocateTabWidths over the strip width
// less the pinned run and the New tab button, the active flow tab held at
// 150 DIP but no tab held while the active tab is pinned, and the pinned
// run never shrinking nor going behind the overflow control — whose count
// and list cover the unpinned tabs only.
func TestShellChatTabPinnedLayout(t *testing.T) {
	f := avatarTabsFixture(t, 18)
	openTopicTabs(t, f, 18)
	eventually(t, f.tt, "the 18 tabs", func() bool { return len(chatTabs(f.tt)) == 18 })
	waitSelectedTab(t, f, "Topic 18 active", "Topic 18")

	// Pin Topic 02 and Topic 05: the pinned run leads the strip in that
	// order, the flow tabs follow.
	chooseTabMenu(t, f, "Topic 02", "Pin tab")
	chooseTabMenu(t, f, "Topic 05", "Pin tab")
	wantOrder := []string{
		"Topic 02", "Topic 05",
		"Topic 01", "Topic 03", "Topic 04", "Topic 06", "Topic 07",
		"Topic 08", "Topic 09", "Topic 10", "Topic 11", "Topic 12",
		"Topic 13", "Topic 14", "Topic 15", "Topic 16", "Topic 17", "Topic 18",
	}
	eventually(t, f.tt, "the pinned run at the head", func() bool {
		got := chatTabNames(f.tt)
		if len(got) != len(wantOrder) {
			return false
		}
		for i := range got {
			if got[i] != wantOrder[i] {
				return false
			}
		}
		return true
	})

	strip, ok := tabStrip(f.tt)
	if !ok {
		t.Fatalf("tab strip missing; texts %q", f.tt.Texts())
	}
	bounds := tabBounds(f.tt)
	img := f.tt.Image()

	// The pinned pills: 32 DIP wide, 34 DIP apart from the strip's start,
	// the avatar alone and centred in each.
	for i, name := range []string{"Topic 02", "Topic 05"} {
		r := bounds[name]
		if r.W != chatTabPinnedWidth {
			t.Errorf("pinned tab %q width = %v, want the fixed %d DIP pill", name, r.W, chatTabPinnedWidth)
		}
		if want := strip.Bounds.X + float32(i)*(chatTabPinnedWidth+chatTabGap); r.X != want {
			t.Errorf("pinned tab %q at x=%v, want x=%v", name, r.X, want)
		}
		if _, ok := f.tt.AccessByRole(ui.RoleButton, "Close "+name); ok {
			t.Errorf("pinned tab %q offers a close control", name)
		}
		first, last, _ := tabInkColumns(img, r)
		if first < 0 {
			t.Errorf("pinned tab %q shows no avatar", name)
			continue
		}
		if span := float32(last - first + 1); span > chatTabAvatarSize+4 {
			t.Errorf("pinned tab %q ink spans %.0f DIP (x=%d..%d), want only the %d DIP avatar", name, span, first, last, chatTabAvatarSize)
		}
		if mid, want := float32(first+last)/2, r.X+r.W/2; mid < want-2 || mid > want+2 {
			t.Errorf("pinned tab %q avatar centre x=%.1f, want the pill's centre %.1f", name, mid, want)
		}
	}

	// The pinned divider: 1 DIP wide, 18 DIP high, standing 6 DIP clear of
	// the pinned run's end (pinnedCount*(32+2)) and 6 DIP before the first
	// flow tab (which starts pinnedCount*(32+2) + 13 in).
	wantPinnedEnd := float32(2 * (chatTabPinnedWidth + chatTabGap))
	div, ok := pinnedDivider(f.tt)
	if !ok {
		t.Fatalf("pinned divider missing with two pinned tabs; access %+v", f.tt.AccessAll())
	}
	if div.W != 1 {
		t.Errorf("pinned divider width = %v, want 1 DIP", div.W)
	}
	if div.H != 18 {
		t.Errorf("pinned divider height = %v, want 18 DIP", div.H)
	}
	if want := strip.Bounds.X + wantPinnedEnd + chatTabPinnedDividerMargin; div.X != want {
		t.Errorf("pinned divider at x=%v, want x=%v (6 DIP after the pinned run's end)", div.X, want)
	}
	if want := bounds["Topic 02"].Y + 4; div.Y != want {
		t.Errorf("pinned divider top at y=%v, want y=%v (LobeHub's 4 DIP inset in the 26 DIP strip)", div.Y, want)
	}

	// The flow tabs: allocateTabWidths over the strip width less the
	// pinned run and the New tab button, the active Topic 18 held at 150
	// DIP, the first flow tab starting pinnedCount*(32+2) + 13 in.
	flow := wantOrder[2:]
	widths := wantFlowWidths(strip.Bounds.W, 2, len(flow), len(flow)-1)
	if len(widths) != len(flow) {
		t.Fatalf("flow widths = %v, want %d entries", widths, len(flow))
	}
	x := strip.Bounds.X + wantPinnedEnd + chatTabPinnedDividerWidth
	for i, name := range flow {
		r := bounds[name]
		if r.X != x {
			t.Errorf("flow tab %q at x=%v, want x=%v", name, r.X, x)
		}
		if r.W != widths[i] {
			t.Errorf("flow tab %q width = %v, want %v from allocateTabWidths", name, r.W, widths[i])
		}
		x += r.W + chatTabGap
	}
	if got := bounds["Topic 18"].W; got != chatTabActiveMinWidth {
		t.Errorf("active flow tab Topic 18 width = %v, want the %d DIP active hold", got, chatTabActiveMinWidth)
	}

	// The pinned pills carry LobeHub's tabPinned surface, so an inactive
	// pill reads apart from a flow tab squeezed to the same icon width.
	pill := bounds["Topic 02"]
	flowTab := bounds[flow[0]]
	pillFace := img.RGBAAt(int(pill.X)+3, int(pill.Y+pill.H/2))
	flowFace := img.RGBAAt(int(flowTab.X)+3, int(flowTab.Y+flowTab.H/2))
	if samePixel(pillFace, flowFace) {
		t.Errorf("pinned pill surface %v equals a squeezed flow tab's %v, want the tabPinned surface apart", pillFace, flowFace)
	}

	// While the active tab is pinned none of the flow tabs is held: the
	// widths are allocateTabWidths' with no active index (LobeHub's
	// flowIds.indexOf(activeId) = -1), all near the same share, and the
	// active pill takes the accent look.
	f.tt.Key(ui.Cmd, ui.Key1)
	waitSelectedTab(t, f, "the pinned Topic 02 active on Cmd/Ctrl+1", "Topic 02")
	activeImg := f.tt.Image()
	activePill := activeImg.RGBAAt(int(pill.X)+3, int(pill.Y+pill.H/2))
	if !saturated(activePill) {
		t.Errorf("active pinned pill surface = %v, want the accent's selected look", activePill)
	}
	bounds = tabBounds(f.tt)
	widths = wantFlowWidths(strip.Bounds.W, 2, len(flow), -1)
	lo, hi := float32(1e9), float32(0)
	for i, name := range flow {
		if got := bounds[name].W; got != widths[i] {
			t.Errorf("flow tab %q width beside the active pinned tab = %v, want %v", name, got, widths[i])
		}
		lo, hi = min(lo, bounds[name].W), max(hi, bounds[name].W)
	}
	if lo == chatTabActiveMinWidth || hi >= chatTabActiveMinWidth {
		t.Errorf("flow widths beside the active pinned tab span %v..%v, want none held at %d DIP", lo, hi, chatTabActiveMinWidth)
	}
	if hi-lo > 1 {
		t.Errorf("flow widths beside the active pinned tab span %v..%v, want one shared width", lo, hi)
	}

	// Squeeze the strip to 960 DIP: the pinned pills stay 32 DIP at the
	// head, never shrinking or hiding, while the flow tabs overflow — the
	// overflow count and its list cover the unpinned tabs only.
	f.tt.Resize(960, 600)
	f.tt.Frame()
	var ov ui.AccessInfo
	eventually(t, f.tt, "the overflow control", func() bool {
		var found bool
		ov, found = overflowControl(f.tt)
		return found
	})
	strip, _ = tabStrip(f.tt)
	bounds = tabBounds(f.tt)
	for i, name := range []string{"Topic 02", "Topic 05"} {
		r := bounds[name]
		if r.W != chatTabPinnedWidth {
			t.Errorf("pinned tab %q width after the squeeze = %v, want the fixed %d DIP pill", name, r.W, chatTabPinnedWidth)
		}
		if want := strip.Bounds.X + float32(i)*(chatTabPinnedWidth+chatTabGap); r.X != want {
			t.Errorf("pinned tab %q at x=%v after the squeeze, want x=%v", name, r.X, want)
		}
	}
	div, ok = pinnedDivider(f.tt)
	if !ok {
		t.Errorf("pinned divider missing after the squeeze")
	} else if want := strip.Bounds.X + wantPinnedEnd + chatTabPinnedDividerMargin; div.X != want {
		t.Errorf("pinned divider at x=%v after the squeeze, want x=%v", div.X, want)
	}
	usable := strip.Bounds.W - wantPinnedEnd - chatTabPinnedDividerWidth - chatTabNewButtonWidth
	_, squeezed, hidden := allocateChatTabWidths(-1, len(flow), usable)
	if want := fmt.Sprintf("%d more tabs", hidden); ov.Name != want {
		t.Errorf("overflow control reads %q, want %q (flow tabs hidden only)", ov.Name, want)
	}
	if hidden == 0 {
		t.Fatalf("no flow tabs hidden at 960 DIPs; the scenario does not exercise the overflow")
	}
	visible := chatTabNames(f.tt)
	if len(visible) != 2+len(squeezed) {
		t.Errorf("visible tabs after the squeeze = %q, want the 2 pinned pills and %d flow tabs", visible, len(squeezed))
	}
	if len(visible) < 2 || visible[0] != "Topic 02" || visible[1] != "Topic 05" {
		t.Errorf("visible tabs after the squeeze = %q, want the pinned run first", visible)
	}
	flowVisible := map[string]bool{}
	for _, name := range visible {
		flowVisible[name] = true
	}
	for i, w := range squeezed {
		name := flow[i]
		if r := bounds[name]; r.W != w {
			t.Errorf("squeezed flow tab %q width = %v, want %v", name, r.W, w)
		}
	}
	// The overflow control's menu lists the hidden flow tabs in strip
	// order and never a pinned tab.
	if err := f.tt.Click(ov.Name); err != nil {
		t.Fatalf("click the overflow control: %v", err)
	}
	var menu []string
	for _, a := range f.tt.AccessAll() {
		if a.Role == ui.RoleMenuItem {
			menu = append(menu, a.Name)
		}
	}
	var wantHidden []string
	for _, name := range flow {
		if !flowVisible[name] {
			wantHidden = append(wantHidden, name)
		}
	}
	if len(menu) != hidden || len(menu) != len(wantHidden) {
		t.Errorf("overflow menu = %q (%d items), want the %d hidden flow tabs %q", menu, len(menu), hidden, wantHidden)
	}
	for i := range wantHidden {
		if i < len(menu) && menu[i] != wantHidden[i] {
			t.Errorf("overflow menu = %q, want %q", menu, wantHidden)
			break
		}
	}
	for _, name := range menu {
		if name == "Topic 02" || name == "Topic 05" {
			t.Errorf("overflow menu lists the pinned tab %q", name)
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabPinnedDividerOnlyWhilePinned checks the separator stands
// between the pinned run and the flow tabs only while any tab is pinned.
func TestShellChatTabPinnedDividerOnlyWhilePinned(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	waitTabs(t, f, "Alpha chat's tab", "Alpha chat")
	clickConversationRow(t, f.tt, "Beta chat")
	waitTabs(t, f, "Beta chat's tab", "Alpha chat", "Beta chat")
	if _, ok := pinnedDivider(f.tt); ok {
		t.Errorf("pinned divider shown with no pinned tab")
	}
	chooseTabMenu(t, f, "Alpha chat", "Pin tab")
	if _, ok := pinnedDivider(f.tt); !ok {
		t.Errorf("pinned divider missing with a pinned tab")
	}
	chooseTabMenu(t, f, "Alpha chat", "Unpin tab")
	if _, ok := pinnedDivider(f.tt); ok {
		t.Errorf("pinned divider still shown with no pinned tab")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabPinnedNewChatKeepsPin checks that a pinned New chat tab
// keeps its pinned state when the first send turns it into the created
// conversation's tab: the pinned state lives with the tab, as the tab
// itself does.
func TestShellChatTabPinnedNewChatKeepsPin(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the empty conversations", func() bool {
		return f.tt.HasExactText("No conversations yet")
	})
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	waitTabs(t, f, "the New chat tab", "New chat")
	chooseTabMenu(t, f, "New chat", "Pin tab")
	if r := tabBounds(f.tt)["New chat"]; r.W != chatTabPinnedWidth {
		t.Fatalf("pinned New chat tab width = %v, want %d DIP", r.W, chatTabPinnedWidth)
	}
	sendChatMessage(t, f, "Fresh question")
	eventually(t, f.tt, "the created conversation's reply and save", func() bool {
		return !f.sh.chatStreaming.Peek() && f.sh.chatSaveTopicId == "t-new-1"
	})
	waitTabs(t, f, "the New chat tab turned into the created conversation's tab", "Fresh question")
	waitSelectedTab(t, f, "the created conversation's tab active", "Fresh question")
	if r := tabBounds(f.tt)["Fresh question"]; r.W != chatTabPinnedWidth {
		t.Errorf("tab width after the New chat tab claimed a topic = %v, want its %d DIP pinned pill kept", r.W, chatTabPinnedWidth)
	}
	if got := f.sh.chatTabs.Peek(); len(got) != 1 || !got[0].pinned {
		t.Errorf("tabs after the claim = %+v, want the one pinned tab", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
