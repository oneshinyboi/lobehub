package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// controlBar returns the composer's control bar: the group element named
// "Control bar" under the composer field.
func controlBar(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	bar, ok := tt.AccessByRole(ui.RoleGroup, "Control bar")
	if !ok {
		t.Fatalf("control bar missing; texts %q", tt.Texts())
	}
	return bar
}

// TestShellChatControlBarUnderComposer checks the control bar LobeHub puts
// under the composer: a 28 DIP row under the bordered composer field, with the
// execution device chip reading "This computer" at its start and the approval
// mode control reading "Auto approve" at its end, the approval control
// carrying LobeHub's "Approval mode" tooltip. The saved topic has no reply
// usage, so the context-window indicator ends the bar at 0%, right of the
// approval control.
func TestShellChatControlBarUnderComposer(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	bar := controlBar(t, f.tt)
	if bar.Bounds.H != 28 {
		t.Errorf("control bar height = %.1f, want LobeHub's 28 DIP row", bar.Bounds.H)
	}
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message field missing; texts %q", f.tt.Texts())
	}
	send, ok := f.tt.AccessByRole(ui.RoleButton, "Send")
	if !ok {
		t.Fatalf("Send button missing; texts %q", f.tt.Texts())
	}
	if bar.Bounds.Y < msg.Bounds.Y+msg.Bounds.H {
		t.Errorf("control bar at y=%.1f is not under the Message field ending at y=%.1f",
			bar.Bounds.Y, msg.Bounds.Y+msg.Bounds.H)
	}
	if bar.Bounds.Y < send.Bounds.Y+send.Bounds.H {
		t.Errorf("control bar at y=%.1f is not under the composer action row ending at y=%.1f",
			bar.Bounds.Y, send.Bounds.Y+send.Bounds.H)
	}

	device, ok := f.tt.AccessByRole(ui.RoleButton, controlBarDeviceLabel)
	if !ok {
		t.Fatalf("device chip %q missing; texts %q", controlBarDeviceLabel, f.tt.Texts())
	}
	if device.Disabled {
		t.Errorf("device chip is disabled: %+v", device)
	}
	if device.ParentID != bar.ID {
		t.Errorf("device chip parent = %d, want the control bar %d", device.ParentID, bar.ID)
	}
	if device.Bounds.X > bar.Bounds.X+bar.Bounds.W/2 {
		t.Errorf("device chip at x=%.1f is not at the bar's start (bar %.1f..%.1f)",
			device.Bounds.X, bar.Bounds.X, bar.Bounds.X+bar.Bounds.W)
	}

	approval, ok := f.tt.AccessByRole(ui.RoleButton, approvalModeAutoRunLabel)
	if !ok {
		t.Fatalf("approval-mode control %q missing; texts %q", approvalModeAutoRunLabel, f.tt.Texts())
	}
	if approval.Disabled {
		t.Errorf("approval-mode control is disabled: %+v", approval)
	}
	if approval.ParentID != bar.ID {
		t.Errorf("approval-mode control parent = %d, want the control bar %d", approval.ParentID, bar.ID)
	}
	if approval.Description != approvalModeTooltip {
		t.Errorf("approval-mode control description = %q, want LobeHub's tooltip %q",
			approval.Description, approvalModeTooltip)
	}
	if approval.Bounds.X < device.Bounds.X {
		t.Errorf("approval-mode control at x=%.1f is left of the device chip at x=%.1f; want it at the bar's end",
			approval.Bounds.X, device.Bounds.X)
	}
	if approval.Bounds.X < bar.Bounds.X+bar.Bounds.W/2 {
		t.Errorf("approval-mode control at x=%.1f is not at the bar's end (bar %.1f..%.1f)",
			approval.Bounds.X, bar.Bounds.X, bar.Bounds.X+bar.Bounds.W)
	}
	indicator, ok := contextWindowIndicator(f.tt)
	if !ok {
		t.Fatalf("context-window indicator missing from the control bar; texts %q", f.tt.Texts())
	}
	if indicator.Name != "0%" {
		t.Errorf("context-window indicator = %q, want 0%% without reply usage", indicator.Name)
	}
	if indicator.ParentID != bar.ID {
		t.Errorf("context-window indicator parent = %d, want the control bar %d", indicator.ParentID, bar.ID)
	}
	if indicator.Bounds.X < approval.Bounds.X+approval.Bounds.W {
		t.Errorf("context-window indicator at x=%.1f is not right of the approval-mode control ending at %.1f",
			indicator.Bounds.X, approval.Bounds.X+approval.Bounds.W)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatControlBarDeviceMenu checks the control bar's device chip: it
// opens the device menu, which lists the app's one execution device, this
// computer, as a chosen menu item; picking it closes the menu again.
func TestShellChatControlBarDeviceMenu(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	device, ok := f.tt.AccessByRole(ui.RoleButton, controlBarDeviceLabel)
	if !ok {
		t.Fatalf("device chip %q missing; texts %q", controlBarDeviceLabel, f.tt.Texts())
	}
	if device.HasPopup != ui.PopupMenu {
		t.Errorf("device chip HasPopup = %v, want a menu popup", device.HasPopup)
	}
	if err := f.tt.Click(controlBarDeviceLabel); err != nil {
		t.Fatalf("click the device chip: %v", err)
	}
	f.tt.Frame()
	row, ok := f.tt.AccessByRole(ui.RoleMenuItem, controlBarDeviceLabel)
	if !ok {
		t.Fatalf("device menu row %q missing; texts %q", controlBarDeviceLabel, f.tt.Texts())
	}
	if err := f.tt.Click(controlBarDeviceLabel); err != nil {
		t.Fatalf("click the device menu row: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleMenuItem, controlBarDeviceLabel); ok {
		t.Errorf("device menu still open after picking this computer; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, controlBarDeviceLabel); !ok {
		t.Errorf("device chip missing after the device menu closed: %+v", row)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatControlBarApprovalModes checks the approval-mode control: its
// dropdown lists LobeHub's three approval modes with their descriptions — Auto
// approve, Allow list and Manual — and picking one makes it the control's
// text and closes the dropdown.
func TestShellChatControlBarApprovalModes(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	openApprovalMenu := func(current string) {
		t.Helper()
		if err := f.tt.Click(current); err != nil {
			t.Fatalf("click the approval control (%s): %v", current, err)
		}
		f.tt.Frame()
		eventually(t, f.tt, "the approval-mode dropdown", func() bool {
			_, ok := f.tt.AccessByRole(ui.RoleMenuItem, approvalModeAutoRunLabel)
			return ok
		})
	}

	openApprovalMenu(approvalModeAutoRunLabel)
	for _, option := range chatApprovalModeOptions {
		item, ok := f.tt.AccessByRole(ui.RoleMenuItem, option.label)
		if !ok {
			t.Fatalf("approval mode %q missing from the dropdown; texts %q", option.label, f.tt.Texts())
		}
		if item.Disabled {
			t.Errorf("approval mode %q is disabled: %+v", option.label, item)
		}
		if !f.tt.HasExactText(option.desc) {
			t.Errorf("description %q of approval mode %q missing; texts %q", option.desc, option.label, f.tt.Texts())
		}
	}
	wantLabels := []string{"Auto approve", "Allow list", "Manual"}
	for i, label := range wantLabels {
		if chatApprovalModeOptions[i].label != label {
			t.Errorf("approval mode %d = %q, want LobeHub's order Auto approve, Allow list, Manual", i, chatApprovalModeOptions[i].label)
		}
	}

	// Picking Manual makes it the control's text and closes the dropdown.
	if err := f.tt.Click(approvalModeManualLabel); err != nil {
		t.Fatalf("click %q: %v", approvalModeManualLabel, err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleMenuItem, approvalModeManualLabel); ok {
		t.Errorf("approval-mode dropdown still open after picking Manual; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, approvalModeManualLabel); !ok {
		t.Errorf("approval control does not read %q after picking it; texts %q", approvalModeManualLabel, f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, approvalModeAutoRunLabel); ok {
		t.Errorf("approval control still reads %q after picking Manual", approvalModeAutoRunLabel)
	}

	// Picking another mode changes the control again.
	openApprovalMenu(approvalModeManualLabel)
	if err := f.tt.Click(approvalModeAllowListLabel); err != nil {
		t.Fatalf("click %q: %v", approvalModeAllowListLabel, err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, approvalModeAllowListLabel); !ok {
		t.Errorf("approval control does not read %q after picking it; texts %q", approvalModeAllowListLabel, f.tt.Texts())
	}
	openApprovalMenu(approvalModeAllowListLabel)
	if err := f.tt.Click(approvalModeAutoRunLabel); err != nil {
		t.Fatalf("click %q: %v", approvalModeAutoRunLabel, err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, approvalModeAutoRunLabel); !ok {
		t.Errorf("approval control does not read %q after picking it back; texts %q", approvalModeAutoRunLabel, f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
