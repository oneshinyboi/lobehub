package shell

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

var chatField = s.Of(
	s.BorderWidth(1),
	s.BorderColor(s.Palette.Border),
	s.Radius(16),
	s.Padding(10),
	s.Gap(8),
	s.Align(s.Stretch),
)

var (
	// chatComposerStack is the composer with the control bar under it: the
	// bordered composer field over the thin control bar row, as LobeHub's
	// DesktopChatInput stacks the ControlBar below its ChatInput card.
	chatComposerStack = s.Of(
		s.Gap(4),
		s.Align(s.Stretch),
	)
	// chatComposerField is the Message field's box: the TextArea with the
	// contextual placeholder layered over it while the field is empty.
	chatComposerField = s.Of(
		s.Align(s.Stretch),
	)
)

// chatComposerDisabled reports, for a binding, whether the composer is
// disabled: while a selected conversation's messages are loading and after
// their load failed (until Retry succeeds).
func (sh *Shell) chatComposerDisabled() bool {
	if sh.chatMessagesStatus == nil {
		return false
	}
	status := sh.chatMessagesStatus.Get()
	return status == history.Loading || status == history.Error
}

// chatComposerDisabledPeek is chatComposerDisabled for event handlers,
// reading the status without subscribing.
func (sh *Shell) chatComposerDisabledPeek() bool {
	if sh.chatMessagesStatus == nil {
		return false
	}
	status := sh.chatMessagesStatus.Peek()
	return status == history.Loading || status == history.Error
}

// chatComposerView is the composer: the open conversation's upload chips and,
// while the Formatting tool switch is on, the formatting toolbar above a
// TextArea for the message, and an action row with the Plus menu at its left
// end, then the Clear action, the current model's chip and Send (or Stop while
// a reply streams); the contextual placeholder sits over the empty Message
// field and the control bar (chatControlBar) is the 28 DIP row under the
// bordered composer. It shows under a new chat and under a selected
// conversation's loaded messages; while those messages load or after their
// load failed the whole composer is disabled. Enter sends (while a reply
// streams it does not), and Cmd/Ctrl+Enter breaks the line at the caret, as
// LobeHub's composer with its default Enter-to-send preference does. ArrowUp
// on the empty field opens the input-history popup above the composer while
// the open agent has sent prompts.
func (sh *Shell) chatComposerView() {
	ui.OnCleanup(func() { sh.chatComposer = nil })
	stack := ui.Column().Style(chatComposerStack)
	var col ui.Element
	stack.Children(func() {
		col = ui.Column().Style(chatField)
		col.Disabled(func() bool { return sh.chatComposerDisabled() })
		col.Children(func() {
			sh.chatUploadChips()
			sh.chatTypoBarView()
			ui.Column().Style(chatComposerField).Children(func() {
				ta := ui.TextArea(sh.chatInput).Lines(1, 6)
				ta.Placeholder(func() string { return sh.chatPlaceholderText() })
				// The placeholder draws as chatPlaceholderView over the
				// field, its keys included; the field's own placeholder
				// stays for assistive technology, drawn transparent.
				ta.Style(
					s.MinHeight(0),
					s.Width(s.Fill),
					s.PlaceholderColor(s.RGBA(0, 0, 0, 0)),
				)
				ta.Disabled(func() bool { return sh.chatComposerDisabled() })
				ta.OnChange(sh.storeComposerDraft)
				ta.OnSubmit(sh.chatSend)
				ta.OnTextKey(func(k ui.TextKey) bool {
					if sh.chatInputHistoryKey(k) {
						return true
					}
					if k.Key != ui.KeyEnter {
						return false
					}
					switch {
					case k.Mods == 0:
						// Enter sends, as LobeHub's Enter-to-send
						// preference (useCmdEnterToSend false) does.
						sh.chatSend()
						return true
					case k.Mods == ui.Cmd:
						// Cmd/Ctrl+Enter breaks the line at the selection:
						// LobeHub's onPressEnter leaves the key to the
						// editor where Enter sends and the host offers no
						// alternate send, which the native app does not.
						// MyGo's own Cmd+Enter would submit instead.
						start, end := ta.TextSelection()
						ta.ReplaceText(start, end, "\n")
						return true
					}
					return false
				})
				ta.Label("Message")
				ta.AutoFocus()
				sh.chatComposer = ta
				sh.chatPlaceholderView()
			})
			ui.Row().Style(chatRow).Children(func() {
				sh.chatPlusButton()
				ui.Spacer()
				sh.chatClearButton()
				sh.chatModelChip()
				ui.Show(func() bool { return sh.chatStreaming.Get() }, func() {
					ui.PrimaryButton("Stop").Key("chat-stop").OnClick(sh.stopChatStream)
				}, func() {
					ui.PrimaryButton("Send").Key("chat-send").
						Disabled(func() bool {
							return sh.chatComposerDisabled() || !sh.chatModel().configured() ||
								strings.TrimSpace(sh.chatInput.Get()) == ""
						}).
						OnClick(sh.chatSend)
				})
			})
		})
		ui.Popover(col, sh.inputHistoryOpen, func(panel ui.Element) {
			sh.inputHistoryPopup(panel)
		}, ui.Placement{Side: ui.SideTop, Offset: 8, MatchWidth: true})
		sh.chatControlBar()
	})
}

// chatModelChip is the composer's model chip: a button in the action row,
// directly before Send/Stop, named "Model" and labelled with the current
// model's catalog display name (or "No model configured"). It is disabled
// while a reply streams, a model update is in flight or the composer is
// disabled, and clicking it opens the model picker popover.
func (sh *Shell) chatModelChip() {
	btn := ui.Button(func() string { return sh.modelChipLabel() }).Key("chat-model")
	btn.Label("Model")
	btn.Style(modelChipButton)
	btn.Disabled(func() bool {
		return (sh.chatStreaming != nil && sh.chatStreaming.Get()) ||
			(sh.chatModelBusy != nil && sh.chatModelBusy.Get()) ||
			sh.chatComposerDisabled()
	})
	btn.OnClick(sh.toggleModelPicker)
	ui.Popover(btn, sh.chatModelOpen, func(panel ui.Element) {
		panel.Style(modelPickerPanel)
		sh.modelPickerView()
	})
}
