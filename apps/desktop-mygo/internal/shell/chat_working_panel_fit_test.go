package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// workingPanelAt reports the working panel's accessible node when it renders.
func workingPanelAt(tt *ui.Tester) (ui.AccessInfo, bool) {
	return tt.AccessByRole(ui.RoleRegion, "Overview")
}

// TestShellChatWorkingPanelFitsWindow checks that the right-hand working
// panel only renders while the content column can hold it beside LobeHub's
// CONVERSATION_KEEP_WIDTH: at a 960 DIP window (W = 720 DIP, 720 - 340 = 380
// < 420) the panel hides and the chat takes the full width with nothing
// trailing past the window edge, while the header still offers the Working
// panel control with the Overview toggle unchecked; the user's choice is
// kept, so widening the window to the 1000 DIP threshold (W = 760 DIP,
// 760 - 340 = 420) brings the panel back by itself and 999 DIP hides it
// again.
func TestShellChatWorkingPanelFitsWindow(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	// The default 1280 DIP test window leaves room: the toggle opens the
	// panel.
	if err := f.tt.Click("Overview"); err != nil {
		t.Fatalf("click Overview: %v", err)
	}
	f.tt.Frame()
	if _, ok := workingPanelAt(f.tt); !ok {
		t.Fatalf("working panel missing at the 1280 DIP test window; texts %q", f.tt.Texts())
	}

	// A 960 DIP window has no room for the panel: it goes, the chat takes
	// the full width, nothing trails past the window edge, the Overview
	// toggle reads unchecked and the Working panel button is offered.
	f.tt.Resize(960, 600)
	f.tt.Frame()
	if node, ok := workingPanelAt(f.tt); ok {
		t.Errorf("working panel shown at a 960 DIP window: %+v", node)
	}
	if f.tt.HasExactText("Ready to work") {
		t.Errorf("working panel's empty state shown at a 960 DIP window; texts %q", f.tt.Texts())
	}
	ov, ok := f.tt.AccessByRole(ui.RoleButton, "Overview")
	if !ok {
		t.Fatalf("Overview toggle missing at a 960 DIP window; texts %q", f.tt.Texts())
	}
	if ov.Checked {
		t.Errorf("Overview toggle = %+v at a 960 DIP window, want unchecked", ov)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Working panel"); !ok {
		t.Errorf("Working panel button missing at a 960 DIP window; texts %q", f.tt.Texts())
	}
	// The chat stays inside the window: the Messages list and every shown
	// node's laid-out box end at or before the window's 960 DIP edge.
	list, ok := f.tt.AccessByRole(ui.RoleList, "Messages")
	if !ok {
		t.Fatalf("Messages list missing at a 960 DIP window; texts %q", f.tt.Texts())
	}
	if right := list.Bounds.X + list.Bounds.W; right > 960 {
		t.Errorf("Messages list ends at %.1f, past the 960 DIP window edge", right)
	}
	for _, a := range f.tt.AccessAll() {
		if a.Name == "" && a.Role == 0 {
			continue
		}
		if right := a.UnclippedBounds.X + a.UnclippedBounds.W; right > 960.5 {
			t.Errorf("%v node %q ends at %.1f, past the 960 DIP window edge", a.Role, a.Name, right)
		}
	}

	// The user's choice was remembered: widening to 1000 DIP (the exact
	// threshold: W = 760, 760 - 340 = 420) brings the panel back by itself,
	// inside the window, with the toggle pressed again and the Working panel
	// button gone.
	f.tt.Resize(1000, 600)
	f.tt.Frame()
	panel, ok := workingPanelAt(f.tt)
	if !ok {
		t.Fatalf("working panel did not come back at a 1000 DIP window; texts %q", f.tt.Texts())
	}
	if panelUnclipped := panel.UnclippedBounds; panelUnclipped.W != workingOverviewWidth {
		t.Errorf("working panel width = %.1f, want %.1f", panelUnclipped.W, float32(workingOverviewWidth))
	}
	if right := panel.UnclippedBounds.X + panel.UnclippedBounds.W; right > 1000 {
		t.Errorf("working panel ends at %.1f, past the 1000 DIP window edge", right)
	}
	for _, a := range f.tt.AccessAll() {
		if a.Name == "" && a.Role == 0 {
			continue
		}
		if right := a.UnclippedBounds.X + a.UnclippedBounds.W; right > 1000.5 {
			t.Errorf("%v node %q ends at %.1f, past the 1000 DIP window edge", a.Role, a.Name, right)
		}
	}
	if ov, ok := f.tt.AccessByRole(ui.RoleButton, "Overview"); !ok || !ov.Checked {
		t.Errorf("Overview toggle = %+v (present %v) at a 1000 DIP window with the panel back, want pressed", ov, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Working panel"); ok {
		t.Errorf("Working panel button shown at a 1000 DIP window with the panel back; texts %q", f.tt.Texts())
	}

	// At a roomy window the panel sits inside the window edge.
	f.tt.Resize(1280, 800)
	f.tt.Frame()
	panel, ok = workingPanelAt(f.tt)
	if !ok {
		t.Fatalf("working panel missing again at a 1280 DIP window; texts %q", f.tt.Texts())
	}
	if right := panel.UnclippedBounds.X + panel.UnclippedBounds.W; right > 1280 {
		t.Errorf("working panel ends at %.1f, past the 1280 DIP window edge", right)
	}
	for _, a := range f.tt.AccessAll() {
		if a.Name == "" && a.Role == 0 {
			continue
		}
		if right := a.UnclippedBounds.X + a.UnclippedBounds.W; right > 1280.5 {
			t.Errorf("%v node %q ends at %.1f, past the 1280 DIP window edge", a.Role, a.Name, right)
		}
	}

	// One DIP below the threshold hides it again.
	f.tt.Resize(999, 600)
	f.tt.Frame()
	if node, ok := workingPanelAt(f.tt); ok {
		t.Errorf("working panel shown at a 999 DIP window: %+v", node)
	}
	if ov, ok := f.tt.AccessByRole(ui.RoleButton, "Overview"); !ok || ov.Checked {
		t.Errorf("Overview toggle = %+v (present %v) at a 999 DIP window, want unchecked", ov, ok)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatWorkingPanelChosenAtNarrowWindow checks that a user's choice
// made while the window has no room for the working panel is kept: the
// Working panel button at a 960 DIP window does not render the panel there,
// and widening to a roomy window brings it up; closing it there works as
// today.
func TestShellChatWorkingPanelChosenAtNarrowWindow(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)
	f.tt.Resize(960, 600)
	f.tt.Frame()

	if _, ok := workingPanelAt(f.tt); ok {
		t.Fatalf("working panel shown at a 960 DIP window before any click; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Working panel"); err != nil {
		t.Fatalf("click Working panel: %v", err)
	}
	f.tt.Frame()
	if node, ok := workingPanelAt(f.tt); ok {
		t.Errorf("working panel shown at a 960 DIP window after the Working panel button: %+v", node)
	}
	if f.tt.HasExactText("Ready to work") {
		t.Errorf("working panel's empty state shown at a 960 DIP window; texts %q", f.tt.Texts())
	}

	// Widening the window shows the panel the choice asked for.
	f.tt.Resize(1280, 800)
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
