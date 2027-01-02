package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// workingPanelAt reports the working panel's accessible node when it renders.
func workingPanelAt(tt *ui.Tester) (ui.AccessInfo, bool) {
	return tt.AccessByRole(ui.RoleRegion, "Overview")
}

// messageColumnBounds is the message column's horizontal extent at a window
// width, from the chat split's layout: the content column (the window minus
// the 240 DIP sidebar) inside its 24 DIP padding — there is no conversations
// column, the agent's topics live in the sidebar; with the working panel
// open, the panel's 16 DIP gap and 340 DIP width come off the right. With the
// panel open the column is window - 644 DIP; with it hidden the chat takes
// the whole split.
func messageColumnBounds(w float32, panel bool) ui.Rect {
	left := float32(SidebarWidth) + contentPadding
	right := w - contentPadding
	if panel {
		right -= chatSplitGap + workingOverviewWidth
	}
	return ui.Rect{X: left, W: right - left}
}

// assertComposerInsideMessageColumn checks that the composer field, its
// controls, Send, the context-window indicator and the control bar sit
// inside the message column at a window width w, with the working panel
// shown or hidden: nothing of the message column or its composer is clipped
// by the column's bounds.
func assertComposerInsideMessageColumn(t *testing.T, tt *ui.Tester, w float32, panel bool) {
	t.Helper()
	col := messageColumnBounds(w, panel)
	inside := func(label string, b ui.Rect) {
		t.Helper()
		if b.X < col.X-0.5 || b.X+b.W > col.X+col.W+0.5 {
			t.Errorf("%s spans %.1f..%.1f, outside the message column %.1f..%.1f at a %.0f DIP window",
				label, b.X, b.X+b.W, col.X, col.X+col.W, w)
		}
	}
	for _, c := range []struct {
		role ui.AccessRole
		name string
	}{
		{ui.RoleTextField, "Message"},
		{ui.RoleButton, plusActionLabel},
		{ui.RoleButton, clearActionLabel},
		{ui.RoleButton, "Model"},
		{ui.RoleButton, "Send"},
		{ui.RoleGroup, "Control bar"},
		{ui.RoleButton, controlBarDeviceLabel},
		{ui.RoleButton, approvalModeAutoRunLabel},
	} {
		node, ok := tt.AccessByRole(c.role, c.name)
		if !ok {
			t.Fatalf("%q missing at a %.0f DIP window; texts %q", c.name, w, tt.Texts())
		}
		inside(c.name, node.Bounds)
	}
	ring, ok := contextWindowIndicator(tt)
	if !ok {
		t.Fatalf("context-window indicator missing at a %.0f DIP window; texts %q", w, tt.Texts())
	}
	inside("the context-window indicator", ring.Bounds)

	// The control bar spans the message column's full width: with the panel
	// shown it is the column the panel leaves, with the panel hidden the
	// whole split.
	bar, _ := tt.AccessByRole(ui.RoleGroup, "Control bar")
	if bar.Bounds.X != col.X || bar.Bounds.W != col.W {
		t.Errorf("control bar spans %.1f..%.1f at a %.0f DIP window, want the message column %.1f..%.1f",
			bar.Bounds.X, bar.Bounds.X+bar.Bounds.W, w, col.X, col.X+col.W)
	}
	if bar.UnclippedBounds != bar.Bounds {
		t.Errorf("control bar clipped at a %.0f DIP window: bounds %+v, laid out %+v", w, bar.Bounds, bar.UnclippedBounds)
	}
}

// assertNothingPastEdge checks no shown node's laid-out box passes the
// window's w DIP edge.
func assertNothingPastEdge(t *testing.T, tt *ui.Tester, w float32) {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Name == "" && a.Role == 0 {
			continue
		}
		if right := a.UnclippedBounds.X + a.UnclippedBounds.W; right > w+0.5 {
			t.Errorf("%v node %q ends at %.1f, past the %.0f DIP window edge", a.Role, a.Name, right, w)
		}
	}
}

// TestShellChatWorkingPanelFitsWindow checks that the right-hand working
// panel only renders while the message column keeps LobeHub's
// MIN_PANEL_WIDTH (300 DIP) beside it: the chat split is the message column,
// a 16 DIP gap and the 340 DIP panel inside the content column's 24 DIP
// padding (there is no conversations column — the agent's topics live in the
// sidebar), so with the panel open the message column is window - 644 DIP
// and the panel shows from a 944 DIP window up.
//
// At 1280 and 1256 DIP the panel renders, and at the 960 DIP window minimum
// the message column keeps more than MIN_PANEL_WIDTH; the composer, Send,
// context ring and control bar stay inside the message column's bounds. At
// the 944 DIP threshold the panel still renders and the column is exactly
// 300 DIP. At 943 and 900 DIP (below the threshold, and below the window's
// 960 DIP minimum) it is hidden even though the user opened it, the Overview
// toggle reads unchecked, the Working panel button is offered, the chat
// takes the whole split and nothing passes the window edge. The choice is
// kept, so widening back to 944 again brings the panel back by itself.
func TestShellChatWorkingPanelFitsWindow(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	// The default 1280 DIP test window leaves 620 DIP for the message
	// column: the toggle opens the panel, and the composer stays inside it.
	if err := f.tt.Click("Overview"); err != nil {
		t.Fatalf("click Overview: %v", err)
	}
	f.tt.Frame()
	if _, ok := workingPanelAt(f.tt); !ok {
		t.Fatalf("working panel missing at the 1280 DIP test window; texts %q", f.tt.Texts())
	}
	assertComposerInsideMessageColumn(t, f.tt, 1280, true)

	// 1256 DIP leaves 596 DIP for the message column: the panel stays and
	// the composer, Send, context ring and control bar stay inside it.
	f.tt.Resize(1256, 700)
	f.tt.Frame()
	panel, ok := workingPanelAt(f.tt)
	if !ok {
		t.Fatalf("working panel missing at a 1256 DIP window; texts %q", f.tt.Texts())
	}
	if panel.UnclippedBounds.W != workingOverviewWidth {
		t.Errorf("working panel width = %.1f, want %.1f", panel.UnclippedBounds.W, float32(workingOverviewWidth))
	}
	if right := panel.UnclippedBounds.X + panel.UnclippedBounds.W; right > 1256-float32(contentPadding)+0.5 {
		t.Errorf("working panel ends at %.1f, past the content column at a 1256 DIP window", right)
	}
	assertComposerInsideMessageColumn(t, f.tt, 1256, true)
	assertNothingPastEdge(t, f.tt, 1256)

	// 944 DIP is the exact threshold: the message column keeps 300 DIP.
	f.tt.Resize(944, 700)
	f.tt.Frame()
	if _, ok := workingPanelAt(f.tt); !ok {
		t.Fatalf("working panel missing at a 944 DIP window; texts %q", f.tt.Texts())
	}
	if col := messageColumnBounds(944, true); col.W != workingPanelMinMessageWidth {
		t.Fatalf("message column at 944 DIP = %.1f DIP, want MIN_PANEL_WIDTH %d", col.W, workingPanelMinMessageWidth)
	}
	assertComposerInsideMessageColumn(t, f.tt, 944, true)
	assertNothingPastEdge(t, f.tt, 944)

	// Below the threshold the panel is hidden even though the user opened
	// it: the Overview toggle reads unchecked, the Working panel button is
	// offered, the chat takes the whole split and nothing passes the edge.
	for _, w := range []float32{943, 900} {
		f.tt.Resize(w, 700)
		f.tt.Frame()
		if node, ok := workingPanelAt(f.tt); ok {
			t.Errorf("working panel shown at a %.0f DIP window: %+v", w, node)
		}
		if f.tt.HasExactText("Ready to work") {
			t.Errorf("working panel's empty state shown at a %.0f DIP window; texts %q", w, f.tt.Texts())
		}
		ov, ok := f.tt.AccessByRole(ui.RoleButton, "Overview")
		if !ok {
			t.Fatalf("Overview toggle missing at a %.0f DIP window; texts %q", w, f.tt.Texts())
		}
		if ov.Checked {
			t.Errorf("Overview toggle = %+v at a %.0f DIP window, want unchecked", ov, w)
		}
		if _, ok := f.tt.AccessByRole(ui.RoleButton, "Working panel"); !ok {
			t.Errorf("Working panel button missing at a %.0f DIP window; texts %q", w, f.tt.Texts())
		}
		// The chat takes the whole split: the control bar spans from the
		// content column's padding to the window's.
		assertComposerInsideMessageColumn(t, f.tt, w, false)
		col := messageColumnBounds(w, false)
		list, ok := f.tt.AccessByRole(ui.RoleList, "Messages")
		if !ok {
			t.Fatalf("Messages list missing at a %.0f DIP window; texts %q", w, f.tt.Texts())
		}
		if list.Bounds.X != col.X || list.Bounds.X+list.Bounds.W > col.X+col.W+0.5 {
			t.Errorf("Messages list spans %.1f..%.1f at a %.0f DIP window, want the message column %.1f..%.1f",
				list.Bounds.X, list.Bounds.X+list.Bounds.W, w, col.X, col.X+col.W)
		}
		assertNothingPastEdge(t, f.tt, w)
	}

	// The choice was remembered through the narrow windows: widening back to
	// 944 DIP brings the panel back by itself, with the toggle pressed
	// again and the Working panel button gone.
	f.tt.Resize(944, 700)
	f.tt.Frame()
	panel, ok = workingPanelAt(f.tt)
	if !ok {
		t.Fatalf("working panel did not come back at a 944 DIP window; texts %q", f.tt.Texts())
	}
	if panel.UnclippedBounds.W != workingOverviewWidth {
		t.Errorf("working panel width = %.1f, want %.1f", panel.UnclippedBounds.W, float32(workingOverviewWidth))
	}
	if ov, ok := f.tt.AccessByRole(ui.RoleButton, "Overview"); !ok || !ov.Checked {
		t.Errorf("Overview toggle = %+v (present %v) at a 944 DIP window with the panel back, want pressed", ov, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Working panel"); ok {
		t.Errorf("Working panel button shown at a 944 DIP window with the panel back; texts %q", f.tt.Texts())
	}
	assertComposerInsideMessageColumn(t, f.tt, 944, true)
	assertNothingPastEdge(t, f.tt, 944)

	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatWorkingPanelChosenAtNarrowWindow checks that a user's choice
// made while the window has no room for the working panel is kept: the
// Working panel button at a 900 DIP window does not render the panel there,
// widening to 944 DIP brings it up, and closing it from the header works as
// today.
func TestShellChatWorkingPanelChosenAtNarrowWindow(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)
	f.tt.Resize(900, 600)
	f.tt.Frame()

	if _, ok := workingPanelAt(f.tt); ok {
		t.Fatalf("working panel shown at a 900 DIP window before any click; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Working panel"); err != nil {
		t.Fatalf("click Working panel: %v", err)
	}
	f.tt.Frame()
	if node, ok := workingPanelAt(f.tt); ok {
		t.Errorf("working panel shown at a 900 DIP window after the Working panel button: %+v", node)
	}
	if f.tt.HasExactText("Ready to work") {
		t.Errorf("working panel's empty state shown at a 900 DIP window; texts %q", f.tt.Texts())
	}

	// Widening the window shows the panel the choice asked for.
	f.tt.Resize(944, 700)
	f.tt.Frame()
	if _, ok := workingPanelAt(f.tt); !ok {
		t.Fatalf("working panel missing after widening the window; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleHeading, "Overview"); !ok {
		t.Errorf("working panel's Overview heading missing after widening; texts %q", f.tt.Texts())
	}
	if ov, ok := f.tt.AccessByRole(ui.RoleButton, "Overview"); !ok || !ov.Checked {
		t.Errorf("Overview toggle = %+v (present %v) after widening, want pressed", ov, ok)
	}
	assertComposerInsideMessageColumn(t, f.tt, 944, true)

	// Closing it from the header works as today.
	if err := f.tt.Click("Overview"); err != nil {
		t.Fatalf("click Overview: %v", err)
	}
	f.tt.Frame()
	if node, ok := workingPanelAt(f.tt); ok {
		t.Errorf("working panel still shown after the Overview toggle closed it: %+v", node)
	}
	if ov, ok := f.tt.AccessByRole(ui.RoleButton, "Overview"); !ok || ov.Checked {
		t.Errorf("Overview toggle = %+v (present %v) after closing, want unchecked", ov, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Working panel"); !ok {
		t.Errorf("Working panel button missing after closing the panel; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
