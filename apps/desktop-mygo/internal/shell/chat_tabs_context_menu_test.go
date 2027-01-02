package shell

import (
	"slices"
	"testing"
)

// tabMenuMultiLabels is the context menu a tab offers while the strip holds
// more than one tab: Pin tab, then the close group, then Reopen closed tab,
// with LobeHub's dividers between the groups.
var tabMenuMultiLabels = []string{
	"Pin tab", "-",
	"Close tab", "Close other tabs", "-",
	"Close tabs to the left", "Close tabs to the right", "-",
	"Reopen closed tab",
}

// tabMenuLoneLabels is the context menu of a lone tab: no close group,
// since a lone tab has nothing to close (LobeHub's isTabClosable).
var tabMenuLoneLabels = []string{"Pin tab", "-", "Reopen closed tab"}

// openTabMenu opens the tab's context menu by right-clicking it and returns
// the item labels shown ("-" for a separator) and whether each labelled
// item is enabled.
func openTabMenu(t *testing.T, f *sessionFixture, tab string) (labels []string, enabled map[string]bool) {
	t.Helper()
	if err := f.tt.RightClick(tab); err != nil {
		t.Fatalf("right-click %q: %v", tab, err)
	}
	labels = f.tt.Menu()
	if labels == nil {
		t.Fatalf("no context menu shown for %q; texts %q", tab, f.tt.Texts())
	}
	enabled = map[string]bool{}
	if m := f.tt.SystemMenu(); m != nil {
		for _, it := range m.Items {
			if it.Label != "" {
				enabled[it.Label] = it.Enabled
			}
		}
	}
	return labels, enabled
}

// wantTabMenu opens the tab's context menu, asserts it shows exactly labels
// and the given enabled state of each entry named, and closes it.
func wantTabMenu(t *testing.T, f *sessionFixture, tab string, labels []string, enabled map[string]bool) {
	t.Helper()
	got, gotEnabled := openTabMenu(t, f, tab)
	if !slices.Equal(got, labels) {
		t.Errorf("context menu of %q = %q, want %q", tab, got, labels)
	}
	for label, want := range enabled {
		has, ok := gotEnabled[label]
		if !ok {
			t.Errorf("context menu of %q has no %q entry", tab, label)
			continue
		}
		if has != want {
			t.Errorf("context menu entry %q of %q enabled = %v, want %v", label, tab, has, want)
		}
	}
	f.tt.CloseMenu()
}

// chooseTabMenu right-clicks the tab and chooses the named menu item.
func chooseTabMenu(t *testing.T, f *sessionFixture, tab, item string) {
	t.Helper()
	if err := f.tt.RightClick(tab); err != nil {
		t.Fatalf("right-click %q: %v", tab, err)
	}
	if err := f.tt.ChooseMenuItem(item); err != nil {
		t.Fatalf("choose %q on %q: %v", item, tab, err)
	}
	f.tt.Frame()
}

// TestShellChatTabContextMenuLoneTab checks a lone tab's right-click menu:
// Pin tab, then Reopen closed tab with no close group at all — Close tab,
// Close other tabs and the side closes are left out for a lone tab — with
// Reopen closed tab disabled while the window has closed nothing and enabled
// once a close was recorded. Pinning the lone tab turns the entry to Unpin
// tab and the tab into the 32 DIP pill.
func TestShellChatTabContextMenuLoneTab(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	const alpha = "Alpha chat · Researcher"
	waitTabs(t, f, "Alpha chat's lone tab", alpha)

	wantTabMenu(t, f, alpha, tabMenuLoneLabels, map[string]bool{
		"Pin tab":           true,
		"Reopen closed tab": false,
	})
	// A disabled entry cannot be chosen: nothing is reopened.
	if err := f.tt.RightClick(alpha); err != nil {
		t.Fatalf("right-click Alpha chat: %v", err)
	}
	if err := f.tt.ChooseMenuItem("Reopen closed tab"); err == nil {
		t.Errorf("chose the disabled Reopen closed tab entry")
	}
	f.tt.CloseMenu()
	waitTabs(t, f, "the lone tab stays", alpha)

	// Pin tab on the lone tab turns it into the 32 DIP pill and the entry
	// to Unpin tab.
	chooseTabMenu(t, f, alpha, "Pin tab")
	if r := tabBounds(f.tt)[alpha]; r.W != chatTabPinnedWidth {
		t.Errorf("pinned lone tab width = %v, want %d DIP", r.W, chatTabPinnedWidth)
	}
	wantTabMenu(t, f, alpha, []string{"Unpin tab", "-", "Reopen closed tab"}, map[string]bool{
		"Unpin tab":         true,
		"Reopen closed tab": false,
	})
	chooseTabMenu(t, f, alpha, "Unpin tab")
	if r := tabBounds(f.tt)[alpha]; r.W <= chatTabPinnedWidth {
		t.Errorf("unpinned lone tab width = %v, want the full tab width back", r.W)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabContextMenuEntries checks a multi-tab strip's right-click
// menu and its enable rules: LobeHub's tab.* labels in LobeHub's order,
// Close tabs to the left disabled on the first tab and Close tabs to the
// right disabled on the last, Close other tabs for a middle tab, Reopen
// closed tab disabled until the window's closed stack holds a close and
// enabled after Close tab, and a close through the menu recorded so the
// reopen puts the tab back.
func TestShellChatTabContextMenuEntries(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	const alpha, beta, gamma = "Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher"
	waitTabs(t, f, "Alpha chat's tab", alpha)
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	waitTabs(t, f, "Beta chat's tab", alpha, beta)
	openTopicInNewTab(t, f, "Researcher", "Gamma chat")
	waitTabs(t, f, "Gamma chat's tab", alpha, beta, gamma)
	waitSelectedTab(t, f, "Gamma chat active", gamma)
	eventually(t, f.tt, "Gamma chat's messages", func() bool { return f.tt.HasText("Gamma answer") })

	// The middle tab: every entry is enabled except Reopen closed tab —
	// the window has closed nothing yet.
	wantTabMenu(t, f, beta, tabMenuMultiLabels, map[string]bool{
		"Pin tab":                 true,
		"Close tab":               true,
		"Close other tabs":        true,
		"Close tabs to the left":  true,
		"Close tabs to the right": true,
		"Reopen closed tab":       false,
	})

	// Close tab closes the inactive Beta chat and records it: the active
	// Gamma chat stays, and Reopen closed tab turns enabled.
	chooseTabMenu(t, f, beta, "Close tab")
	waitTabs(t, f, "Beta chat closed from its menu", alpha, gamma)
	waitSelectedTab(t, f, "Gamma chat stays active", gamma)
	if !f.tt.HasText("Gamma answer") {
		t.Errorf("Gamma chat's messages lost after closing the inactive Beta chat")
	}
	// On the first tab nothing lies to its left; on the last nothing lies
	// to its right.
	wantTabMenu(t, f, alpha, tabMenuMultiLabels, map[string]bool{
		"Close tabs to the left":  false,
		"Close tabs to the right": true,
		"Close other tabs":        true,
		"Reopen closed tab":       true,
	})
	wantTabMenu(t, f, gamma, tabMenuMultiLabels, map[string]bool{
		"Close tabs to the left":  true,
		"Close tabs to the right": false,
		"Close other tabs":        true,
		"Reopen closed tab":       true,
	})

	// A disabled close entry cannot be chosen.
	if err := f.tt.RightClick(gamma); err != nil {
		t.Fatalf("right-click Gamma chat: %v", err)
	}
	if err := f.tt.ChooseMenuItem("Close tabs to the right"); err == nil {
		t.Errorf("chose the disabled Close tabs to the right entry on the last tab")
	}
	f.tt.CloseMenu()
	waitTabs(t, f, "the tabs stay after the refused entry", alpha, gamma)

	// Reopen closed tab from the menu brings Beta chat back at its old
	// place and makes it the active tab (the closed group's active tab is
	// none, so the last restored — Beta — takes focus).
	chooseTabMenu(t, f, gamma, "Reopen closed tab")
	waitTabs(t, f, "Beta chat restored at its place", alpha, beta, gamma)
	waitSelectedTab(t, f, "the reopened Beta chat active", beta)
	eventually(t, f.tt, "Beta chat's messages after the reopen", func() bool {
		return f.tt.HasText("Beta answer")
	})

	// Close down to a lone tab: the close group then leaves the menu and
	// Reopen closed tab stays, enabled.
	chooseTabMenu(t, f, alpha, "Close tab")
	waitTabs(t, f, "Alpha chat closed", beta, gamma)
	chooseTabMenu(t, f, gamma, "Close tab")
	waitTabs(t, f, "Gamma chat closed, Beta chat alone", beta)
	wantTabMenu(t, f, beta, tabMenuLoneLabels, map[string]bool{
		"Pin tab":           true,
		"Reopen closed tab": true,
	})
	chooseTabMenu(t, f, beta, "Reopen closed tab")
	waitTabs(t, f, "Gamma chat restored beside the lone tab", beta, gamma)
	waitSelectedTab(t, f, "the reopened Gamma chat active", gamma)
	eventually(t, f.tt, "Gamma chat's messages after the reopen", func() bool {
		return f.tt.HasText("Gamma answer")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabContextMenuPinnedRules checks the context menu's enable
// rules around pinned tabs, as LobeHub's buildTabContextMenuItems computes
// them: the bulk closes spare pinned tabs, so each is enabled only while it
// would reach an unpinned tab. With Beta and Gamma pinned and Alpha
// unpinned, closing other tabs on Alpha is disabled; with every other tab
// pinned it is disabled for a pinned tab too; closing left is disabled
// when only pinned tabs lie to the left, and closing right when only
// pinned tabs lie to the right.
func TestShellChatTabContextMenuPinnedRules(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	const alpha, beta, gamma = "Alpha chat · Researcher", "Beta chat · Researcher", "Gamma chat · Researcher"
	waitTabs(t, f, "Alpha chat's tab", alpha)
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	waitTabs(t, f, "Beta chat's tab", alpha, beta)
	openTopicInNewTab(t, f, "Researcher", "Gamma chat")
	waitTabs(t, f, "Gamma chat's tab", alpha, beta, gamma)
	waitSelectedTab(t, f, "Gamma chat active", gamma)
	eventually(t, f.tt, "Gamma chat's messages", func() bool { return f.tt.HasText("Gamma answer") })

	// Pin Beta then Gamma: the pinned run leads the strip in pin order.
	chooseTabMenu(t, f, beta, "Pin tab")
	waitTabs(t, f, "Beta chat pinned to the head", beta, alpha, gamma)
	chooseTabMenu(t, f, gamma, "Pin tab")
	waitTabs(t, f, "Gamma chat pinned at the end of the pinned run", beta, gamma, alpha)

	// The unpinned Alpha chat at the end: every close that would reach an
	// unpinned tab is disabled — the only other tabs are pinned, and the
	// pinned tabs to its left are spared.
	wantTabMenu(t, f, alpha, tabMenuMultiLabels, map[string]bool{
		"Pin tab":                 true,
		"Close tab":               true,
		"Close other tabs":        false,
		"Close tabs to the left":  false,
		"Close tabs to the right": false,
		"Reopen closed tab":       false,
	})

	// The pinned Beta chat at the head: Close tabs to the left disabled
	// (nothing lies left), Close other tabs and Close tabs to the right
	// enabled — they reach the unpinned Alpha chat — and the entry reads
	// Unpin tab.
	wantTabMenu(t, f, beta, []string{
		"Unpin tab", "-",
		"Close tab", "Close other tabs", "-",
		"Close tabs to the left", "Close tabs to the right", "-",
		"Reopen closed tab",
	}, map[string]bool{
		"Close other tabs":        true,
		"Close tabs to the left":  false,
		"Close tabs to the right": true,
	})

	// The pinned Gamma chat in the middle: tabs lie on both sides but only
	// the pinned one to the left is spared — Close tabs to the left is
	// disabled since no unpinned tab stands left of it — and Close tabs to
	// the right reaches the unpinned Alpha chat.
	wantTabMenu(t, f, gamma, []string{
		"Unpin tab", "-",
		"Close tab", "Close other tabs", "-",
		"Close tabs to the left", "Close tabs to the right", "-",
		"Reopen closed tab",
	}, map[string]bool{
		"Close other tabs":        true,
		"Close tabs to the left":  false,
		"Close tabs to the right": true,
	})

	// Add an unpinned Home tab after the pinned run and pin it: with three
	// pinned tabs ahead of Alpha chat, closing other tabs on Alpha would
	// reach no unpinned tab.
	if err := f.tt.Click(alpha); err != nil {
		t.Fatalf("click Alpha chat tab: %v", err)
	}
	waitSelectedTab(t, f, "Alpha chat active again", alpha)
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab: %v", err)
	}
	waitTabs(t, f, "Home after Alpha chat", beta, gamma, alpha, "Home")
	waitSelectedTab(t, f, "the Home tab active", "Home")
	chooseTabMenu(t, f, "Home", "Pin tab")
	waitTabs(t, f, "Home pinned to the end of the pinned run", beta, gamma, "Home", alpha)

	wantTabMenu(t, f, alpha, tabMenuMultiLabels, map[string]bool{
		"Close other tabs":       false,
		"Close tabs to the left": false,
	})

	// Pin Alpha chat too: every tab is pinned, so all the bulk closes are
	// disabled on every one of them, while Close tab stays offered.
	chooseTabMenu(t, f, alpha, "Pin tab")
	waitTabs(t, f, "all four tabs pinned", beta, gamma, "Home", alpha)
	wantTabMenu(t, f, alpha, []string{
		"Unpin tab", "-",
		"Close tab", "Close other tabs", "-",
		"Close tabs to the left", "Close tabs to the right", "-",
		"Reopen closed tab",
	}, map[string]bool{
		"Close tab":               true,
		"Close other tabs":        false,
		"Close tabs to the left":  false,
		"Close tabs to the right": false,
	})

	// Close other tabs on Beta chat: the Home tab is unpinned after the
	// pinned run closes, the pinned run survives, and the target takes
	// focus.
	chooseTabMenu(t, f, "Home", "Unpin tab")
	waitTabs(t, f, "Home unpinned after the pinned run", beta, gamma, alpha, "Home")
	chooseTabMenu(t, f, beta, "Close other tabs")
	waitTabs(t, f, "the pinned run survives the bulk close", beta, gamma, alpha)
	waitSelectedTab(t, f, "the target Beta chat active after its bulk close", beta)
	eventually(t, f.tt, "Beta chat's messages after the bulk close", func() bool {
		return f.tt.HasText("Beta answer")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabContextMenuWindowClosedStack checks the closed stack
// belongs to the window, as LobeHub's tab store keeps it: a close recorded
// in one tab's route is still on the stack after switching to another tab
// (another agent's conversation or a Home tab) — its Reopen closed tab is
// enabled there — and reopening brings the closed tab back at its old place
// and shows its route.
func TestShellChatTabContextMenuWindowClosedStack(t *testing.T) {
	f := tabsFixture(t, nil)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Alpha chat") })
	clickConversationRow(t, f.tt, "Alpha chat")
	const alpha, beta, delta = "Alpha chat · Researcher", "Beta chat · Researcher", "Delta chat · Writer"
	waitTabs(t, f, "Alpha chat's tab", alpha)
	openTopicInNewTab(t, f, "Researcher", "Beta chat")
	waitTabs(t, f, "Alpha and Beta chat tabs", alpha, beta)
	waitSelectedTab(t, f, "Beta chat active", beta)
	chooseTabMenu(t, f, alpha, "Close tab")
	waitTabs(t, f, "Alpha chat closed", beta)

	// Another agent's conversation keeps the window's closed stack: its
	// Reopen closed tab is offered enabled.
	openTopicInNewTab(t, f, "Writer", "Delta chat")
	waitTabs(t, f, "Beta chat and Delta chat tabs", beta, delta)
	waitSelectedTab(t, f, "Delta chat active", delta)
	wantTabMenu(t, f, delta, tabMenuMultiLabels, map[string]bool{
		"Reopen closed tab": true,
	})
	chooseTabMenu(t, f, delta, "Reopen closed tab")
	waitTabs(t, f, "Alpha chat restored at its old place", alpha, beta, delta)
	waitSelectedTab(t, f, "the reopened Alpha chat active", alpha)
	eventually(t, f.tt, "Alpha chat's messages after the reopen", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
