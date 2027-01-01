package shell

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The composer send area's labels, as LobeHub's chat locale words them:
// input.send, input.stop and input.running.
const (
	sendActionLabel       = "Send"
	stopActionLabel       = "Stop"
	runningIndicatorLabel = "Agent is running"
)

// The send area's sizes in DIPs, as LobeHub's SendArea draws them: Send and
// Stop are 32 DIP round buttons (a 16 DIP corner radius), the stop glyph is
// LobeHub's StopButton square at 0.34 of the button (rounded to 11), and the
// running indicator is the ICON_SIZE.sm spinner, 14 DIP (packages/const/src/
// iconSize.ts has sm: 14, xs: 12).
const (
	sendButtonSize  = 32
	sendButtonRound = sendButtonSize / 2
	stopGlyphSize   = 11
	runningIconSize = 14
)

var (
	// sendIcon is @lobehub/editor's SendIcon, the glyph of LobeHub's
	// SendButton: the 14x14 filled comet/arrow path in currentColor.
	sendIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="14" height="14" viewBox="0 0 14 14" fill="currentColor" fill-rule="evenodd"><path d="M.743 3.773c-.818-.555-.422-1.834.567-1.828l11.496.074a1 1 0 01.837 1.538l-6.189 9.689c-.532.833-1.822.47-1.842-.518L5.525 8.51a1 1 0 01.522-.9l1.263-.686a.808.808 0 00-.772-1.42l-1.263.686a1 1 0 01-1.039-.051L.743 3.773z"/></svg>`))
	// stopIcon is LobeHub's StopButton glyph: a 10x10 square with radius 2
	// in currentColor, drawn at 11 DIP inside the round button.
	stopIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="11" height="11" viewBox="0 0 10 10"><rect fill="currentColor" height="10" rx="2" width="10"/></svg>`))
	// loaderCircleIcon is Lucide's loader-circle icon, the spinning glyph of
	// the composer's running indicator (LobeHub's RunningIndicator).
	loaderCircleIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-6.219-8.56"/></svg>`))
	// sendButtonStyle is the look Send and Stop share: a round 32 DIP
	// primary button whose accent face and foreground come from
	// ui.PrimaryButton, with no padding so the glyph centers in the circle.
	sendButtonStyle = s.Of(
		s.Width(sendButtonSize),
		s.Height(sendButtonSize),
		s.Padding(0),
		s.Radius(sendButtonRound),
		s.Gap(0),
	)
	// runningIndicatorStyle boxes the running indicator's spinner at its
	// 14 DIP size, so the spinning glyph keeps the box fixed.
	runningIndicatorStyle = s.Of(
		s.Width(runningIconSize),
		s.Height(runningIconSize),
		s.NoShrink(true),
	)
)

// chatSendButton is the composer action row's Send control: LobeHub's
// SendButton as a 32 DIP round primary icon button, the @lobehub/editor
// SendIcon arrow centered in the circle, with no text label. Assistive
// technology names it and the tooltip reads "Send" (chat:input.send), and it
// keeps key chat-send. It stays disabled on the same rule as before — the
// composer disabled, no model configured or a blank prompt — and sends on
// click.
func (sh *Shell) chatSendButton() {
	btn := ui.PrimaryButton("").
		Key("chat-send").
		Label(sendActionLabel).
		Tooltip(sendActionLabel).
		Style(sendButtonStyle).
		Disabled(func() bool {
			return sh.chatComposerDisabled() || !sh.chatModel().configured() ||
				strings.TrimSpace(sh.chatInput.Get()) == ""
		}).
		OnClick(sh.chatSend)
	btn.Children(func() {
		ui.Icon(sendIcon).Style(s.Width(14), s.Height(14))
	})
}

// chatStopButton is the composer action row's Stop control while a reply
// streams: the same 32 DIP round primary button as Send, showing LobeHub's
// StopButton glyph, a rounded square in the button's foreground colour.
// Assistive technology names it and the tooltip reads "Stop" (chat:input.stop),
// and it keeps key chat-stop; clicking it stops the stream as before. Send is
// not shown beside Stop (LobeHub's send-while-generating queue is a separate
// setting).
func (sh *Shell) chatStopButton() {
	btn := ui.PrimaryButton("").
		Key("chat-stop").
		Label(stopActionLabel).
		Tooltip(stopActionLabel).
		Style(sendButtonStyle).
		OnClick(sh.stopChatStream)
	btn.Children(func() {
		ui.Icon(stopIcon).Style(s.Width(stopGlyphSize), s.Height(stopGlyphSize))
	})
}

// chatRunningIndicator is the small spinner at the head of the send area,
// immediately left of the model chip, shown while a reply generates:
// LobeHub's RunningIndicator, a spinning Lucide LoaderCircleIcon at 14 DIP
// (ICON_SIZE.sm) in the theme's muted (tertiary) text colour, named "Agent is running"
// (chat:input.running) with the same tooltip and the status role. It shows
// only while a reply streams: it goes as soon as the stream ends or is
// stopped and never shows while idle.
func (sh *Shell) chatRunningIndicator() {
	indicator := ui.Box().
		Key("chat-running-indicator").
		Role(ui.RoleStatus).
		Label(runningIndicatorLabel).
		Tooltip(runningIndicatorLabel).
		Style(runningIndicatorStyle)
	indicator.Children(func() {
		spin := ui.Loop(time.Second, ui.Linear)
		ui.Icon(loaderCircleIcon).Style(s.Dynamic(func() s.Attr {
			return s.Of(
				s.Width(runningIconSize),
				s.Height(runningIconSize),
				s.TextColor(s.Palette.TextMuted),
				s.Rotate(spin.Get()*360),
			)
		}))
	})
}
