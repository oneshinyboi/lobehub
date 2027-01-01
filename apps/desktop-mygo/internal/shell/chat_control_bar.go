package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The control bar's texts, as LobeHub's setting and chat locales word them:
// the device chip's label for this machine (setting:devices.thisComputer), the
// approval-mode control's tooltip (chat:tool.intervention.approvalMode) and
// its three modes with their descriptions (chat:tool.intervention.mode.*).
const (
	controlBarDeviceLabel = "This computer"
	approvalModeTooltip   = "Approval mode"

	approvalModeAutoRunLabel   = "Auto approve"
	approvalModeAutoRunDesc    = "Automatically approve all tool executions"
	approvalModeAllowListLabel = "Allow list"
	approvalModeAllowListDesc  = "Only automatically execute approved tools"
	approvalModeManualLabel    = "Manual"
	approvalModeManualDesc     = "Asks before each invocation, except actions you chose not to be asked about again"
)

// approvalMode is the control bar's approval mode: LobeHub's user-selectable
// tool-intervention approval modes (the headless one is for backend runs and
// is not offered).
type approvalMode string

const (
	approvalAutoRun   approvalMode = "auto-run"
	approvalAllowList approvalMode = "allow-list"
	approvalManual    approvalMode = "manual"
)

var (
	// monitorIcon is Lucide's monitor icon, the glyph of the control bar's
	// device chip (LobeHub's local execution target icon).
	monitorIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="20" height="14" x="2" y="3" rx="2"/><line x1="8" x2="16" y1="21" y2="21"/><line x1="12" x2="12" y1="17" y2="21"/></svg>`))
	// zapIcon is Lucide's zap icon, the glyph of the Auto approve mode row.
	zapIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15.914 4a1.5 1.5 0 0 0-2.474-1.561l-9 9A1.5 1.5 0 0 0 5.5 14h4.002a.5.5 0 0 1 .471.666L8.086 20a1.5 1.5 0 0 0 2.475 1.56l9-9A1.5 1.5 0 0 0 18.5 10h-3.997a.5.5 0 0 1-.472-.667z"/></svg>`))
	// listChecksIcon is Lucide's list-checks icon, the glyph of the Allow
	// list mode row.
	listChecksIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M13 5h8"/><path d="M13 12h8"/><path d="M13 19h8"/><path d="m3 17 2 2 4-4"/><path d="m3 7 2 2 4-4"/></svg>`))
	// handIcon is Lucide's hand icon, the glyph of the Manual mode row.
	handIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 11V6a2 2 0 0 0-2-2 2 2 0 0 0-2 2"/><path d="M14 10V4a2 2 0 0 0-2-2 2 2 0 0 0-2 2v2"/><path d="M10 10.5V6a2 2 0 0 0-2-2 2 2 0 0 0-2 2v8"/><path d="M18 8a2 2 0 1 1 4 0v6a8 8 0 0 1-8 8h-2c-2.8 0-4.5-.86-5.99-2.34l-3.6-3.6a2 2 0 0 1 2.83-2.82L7 15"/></svg>`))

	// chatControlBarStyle is the thin row under the composer, LobeHub's 28
	// DIP ControlBar: the execution device chip at the start, the approval
	// mode and the context-window indicator at the end.
	chatControlBarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Height(28),
		s.Align(s.Center),
		s.Gap(4),
		s.Padding(0, 4),
	)
	// chatControlBarChip is one control of the bar — the device chip and the
	// approval-mode button: a small ghost button with a glyph, its text and
	// a chevron.
	chatControlBarChip = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(4),
		s.Padding(2, 6),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// chatControlBarChipText is a control bar chip's text: small and muted,
	// as LobeHub draws the control bar's buttons.
	chatControlBarChipText = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.NoWrap(true),
	)
	// chatControlBarMenu is the look of the bar's dropdowns (the device list
	// and the approval modes): one row per option.
	chatControlBarMenu = s.Of(
		s.MinWidth(220),
		s.Padding(2),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// chatControlBarMenuRow is one option row of the bar's dropdowns: its
	// glyph, its text and, when it is the chosen option, a trailing tick.
	chatControlBarMenuRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Padding(4, 8),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// approvalModeRowText is an approval-mode row's column: the mode's name
	// over its description.
	approvalModeRowText = s.Of(
		s.Grow(1),
		s.Gap(1),
		s.Align(s.Start),
	)
	// approvalModeRowTitle is an approval-mode row's name.
	approvalModeRowTitle = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.Text),
	)
	// approvalModeRowDesc is an approval-mode row's description: smaller and
	// muted, wrapping over as many lines as it takes.
	approvalModeRowDesc = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
	)
)

// initChatControlBar sets up the control bar's state: the approval mode
// auto-run — its control reads "Auto approve", LobeHub's autoRun mode — and
// both of the bar's dropdowns closed. The signed-in user's own intervention
// settings are not read yet: the native app has no settings sync.
func (sh *Shell) initChatControlBar() {
	sh.chatApprovalMode = ui.NewSignal(approvalAutoRun)
	sh.chatApprovalOpen = ui.NewSignal(false)
	sh.chatDeviceOpen = ui.NewSignal(false)
}

// chatApprovalModeOption is one approval mode as the bar's dropdown lists it:
// its value, its name, its description and its glyph.
type chatApprovalModeOption struct {
	mode  approvalMode
	label string
	desc  string
	icon  *ui.SVG
}

// chatApprovalModeOptions are the approval modes the bar's dropdown offers, in
// LobeHub's order: Auto approve, Allow list, Manual.
var chatApprovalModeOptions = []chatApprovalModeOption{
	{mode: approvalAutoRun, label: approvalModeAutoRunLabel, desc: approvalModeAutoRunDesc, icon: zapIcon},
	{mode: approvalAllowList, label: approvalModeAllowListLabel, desc: approvalModeAllowListDesc, icon: listChecksIcon},
	{mode: approvalManual, label: approvalModeManualLabel, desc: approvalModeManualDesc, icon: handIcon},
}

// chatApprovalModeLabel is the approval-mode control's text: the label of the
// mode chosen now ("Auto approve" at start).
func (sh *Shell) chatApprovalModeLabel() string {
	mode := approvalAutoRun
	if sh.chatApprovalMode != nil {
		mode = sh.chatApprovalMode.Get()
	}
	for _, option := range chatApprovalModeOptions {
		if option.mode == mode {
			return option.label
		}
	}
	return approvalModeAutoRunLabel
}

// chatControlBar is the thin 28 DIP row under the composer, LobeHub's
// ControlBar: at its start the execution device chip ("This computer", which
// opens the device menu) and at its end the tool approval-mode control
// (reading the chosen mode, "Auto approve" at start, opening the three modes)
// and the context-window indicator. LobeHub's working-directory, branch and
// credit controls are left out: the native app has no working directory and
// no subscription credits.
func (sh *Shell) chatControlBar() {
	ui.Row().
		Key("chat-control-bar").
		Role(ui.RoleGroup).
		Label("Control bar").
		Style(chatControlBarStyle).
		Children(func() {
			sh.chatDeviceChip()
			ui.Spacer()
			sh.chatApprovalModeControl()
			sh.chatContextWindow()
		})
}

// chatDeviceChip is the control bar's execution device chip at the bar's
// start: a small ghost button named "This computer" with the monitor glyph
// and a chevron, opening the device menu (key chat-device-menu) beside it.
// LobeHub's device switcher lists this machine, working directories and cloud
// sandboxes; the native app runs on this computer alone and has no
// working-directory chooser yet, so its menu lists this computer as the
// chosen device.
func (sh *Shell) chatDeviceChip() {
	if sh.chatDeviceOpen == nil {
		return
	}
	btn := ui.ButtonBase().
		Key("chat-control-device").
		Label(controlBarDeviceLabel).
		HasPopup(ui.PopupMenu).
		Style(chatControlBarChip).
		OnClick(sh.toggleChatDeviceMenu)
	btn.Children(func() {
		ui.Icon(monitorIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
		ui.Text(controlBarDeviceLabel).Style(chatControlBarChipText)
		ui.Icon(chevronDownIcon).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
	})
	ui.Popover(btn, sh.chatDeviceOpen, func(panel ui.Element) {
		panel.Key("chat-device-menu")
		panel.Style(chatControlBarMenu)
		sh.chatDeviceMenuItems()
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 4})
}

// toggleChatDeviceMenu opens or closes the device menu: the device chip's
// click.
func (sh *Shell) toggleChatDeviceMenu() {
	if sh.chatDeviceOpen == nil {
		return
	}
	sh.chatDeviceOpen.Set(!sh.chatDeviceOpen.Peek())
}

// chatDeviceMenuItems fills the device menu: the one execution device the
// native app has, this computer, as the chosen row with a tick (a menu item
// named "This computer"); picking it closes the menu.
func (sh *Shell) chatDeviceMenuItems() {
	row := ui.ButtonBase().
		Key("chat-device-this-computer").
		Label(controlBarDeviceLabel).
		Role(ui.RoleMenuItem).
		Style(chatControlBarMenuRow).
		OnClick(func() {
			if sh.chatDeviceOpen != nil {
				sh.chatDeviceOpen.Set(false)
			}
		})
	row.Children(func() {
		ui.Icon(monitorIcon).Style(s.Width(14), s.Height(14))
		ui.Text(controlBarDeviceLabel).Style(s.FontSize(13))
		ui.Spacer()
		ui.Icon(checkIcon).Style(s.Width(14), s.Height(14))
	})
}

// chatApprovalModeControl is the control bar's approval-mode control at the
// bar's end, before the context-window indicator: a ghost button reading the
// chosen mode's label ("Auto approve" at start) with a chevron and the
// "Approval mode" tooltip, opening the dropdown of LobeHub's approval modes
// (key chat-approval-menu).
func (sh *Shell) chatApprovalModeControl() {
	if sh.chatApprovalOpen == nil {
		return
	}
	btn := ui.ButtonBase().
		Key("chat-control-approval").
		Label(func() string { return sh.chatApprovalModeLabel() }).
		Tooltip(approvalModeTooltip).
		HasPopup(ui.PopupMenu).
		Style(chatControlBarChip).
		OnClick(sh.toggleChatApprovalMenu)
	btn.Children(func() {
		ui.Text(func() string { return sh.chatApprovalModeLabel() }).Style(chatControlBarChipText)
		ui.Icon(chevronDownIcon).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
	})
	ui.Popover(btn, sh.chatApprovalOpen, func(panel ui.Element) {
		panel.Key("chat-approval-menu")
		panel.Style(chatControlBarMenu)
		sh.chatApprovalMenuItems()
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 4})
}

// toggleChatApprovalMenu opens or closes the approval-mode dropdown: the
// approval control's click.
func (sh *Shell) toggleChatApprovalMenu() {
	if sh.chatApprovalOpen == nil {
		return
	}
	sh.chatApprovalOpen.Set(!sh.chatApprovalOpen.Peek())
}

// chatApprovalMenuItems fills the approval-mode dropdown: one menu item per
// mode — Auto approve, Allow list, Manual — with its glyph, its name, its
// description and a tick on the chosen one. Choosing a mode makes it the
// bar's mode and closes the dropdown.
func (sh *Shell) chatApprovalMenuItems() {
	for _, option := range chatApprovalModeOptions {
		sh.chatApprovalMenuItem(option)
	}
}

// chatApprovalMenuItem adds one approval mode's row to the dropdown.
func (sh *Shell) chatApprovalMenuItem(option chatApprovalModeOption) {
	row := ui.ButtonBase().
		Key("chat-approval-" + string(option.mode)).
		Label(option.label).
		Role(ui.RoleMenuItem).
		Style(chatControlBarMenuRow).
		OnClick(func() { sh.pickChatApprovalMode(option.mode) })
	row.Children(func() {
		ui.Icon(option.icon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
		ui.Column().Style(approvalModeRowText).Children(func() {
			ui.Text(option.label).Style(approvalModeRowTitle)
			ui.Text(option.desc).Style(approvalModeRowDesc)
		})
		ui.Show(func() bool {
			return sh.chatApprovalMode != nil && sh.chatApprovalMode.Get() == option.mode
		}, func() {
			ui.Icon(checkIcon).Style(s.Width(14), s.Height(14))
		})
	})
}

// pickChatApprovalMode makes mode the control bar's approval mode and closes
// the dropdown: a mode row's click.
func (sh *Shell) pickChatApprovalMode(mode approvalMode) {
	if sh.chatApprovalMode != nil {
		sh.chatApprovalMode.Set(mode)
	}
	if sh.chatApprovalOpen != nil {
		sh.chatApprovalOpen.Set(false)
	}
}
