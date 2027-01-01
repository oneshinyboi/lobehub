package shell

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The composer's contextual placeholder, as LobeHub's chat locale words it:
// the follow-up placeholder of a conversation with messages
// (followUpPlaceholder), its alternate-send hint — the opposite follow-up
// behaviour the other send key gives (followUpPlaceholderAlternate.queue) —
// and the send placeholder of a new chat, which names the line-break key
// (sendPlaceholder + input.warpWithKey).
const (
	followUpPlaceholder        = "Follow up."
	followUpAlternatePrefix    = "Follow up."
	followUpAlternateSuffix    = "to queue it instead"
	sendPlaceholderPrefix      = "Ask, create, or start a task, Press"
	sendPlaceholderSuffix      = "to insert a line break..."
	placeholderEnterKey        = "Enter"
	placeholderModKeyDarwin    = "Cmd"
	placeholderModKeyElsewhere = "Ctrl"
)

var (
	// chatPlaceholderStyle is the composer's contextual placeholder, layered
	// over the empty Message field: the TextArea's own placeholder is drawn
	// transparent, and this row puts the placeholder's text and its keys in
	// its place, at the text area's content origin (its 1 DIP border and its
	// 6 by 10 padding). The pointer goes through it to the field below.
	chatPlaceholderStyle = s.Of(
		s.Position(s.Absolute),
		s.Top(7),
		s.Left(11),
		s.Right(11),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(4),
		s.Wrap(true),
	)
	// chatPlaceholderTextStyle is the placeholder's text: muted, as LobeHub
	// draws a placeholder.
	chatPlaceholderTextStyle = s.Of(
		s.TextColor(s.Palette.TextMuted),
		s.NoWrap(true),
	)
	// chatPlaceholderKeyStyle is one key of the shortcut the placeholder
	// names, drawn as a small key cap.
	chatPlaceholderKeyStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Padding(1, 4),
		s.Radius(4),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface),
	)
	// chatPlaceholderKeyTextStyle is a key cap's label.
	chatPlaceholderKeyTextStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.NoWrap(true),
	)
)

// placeholderModKey is the modifier key the composer's alternate send uses:
// Cmd on macOS and Ctrl elsewhere, as LobeHub's Mod key reads.
func placeholderModKey() string {
	if runtime.GOOS == "darwin" {
		return placeholderModKeyDarwin
	}
	return placeholderModKeyElsewhere
}

// chatHasMessages reports, for a binding, whether the open conversation has
// messages: a conversation with messages asks for a follow-up, a new chat for
// the first message.
func (sh *Shell) chatHasMessages() bool {
	if sh.chatMessages == nil {
		return false
	}
	return len(sh.chatMessages.Get()) > 0
}

// chatPlaceholderAltSend reports, for a binding, whether the alternate send
// is offered: a reply streams in the open conversation, so the next message
// could go the other way behind it, as LobeHub offers while a run is going
// with Cmd/Ctrl+Enter sending the opposite follow-up behavior.
func (sh *Shell) chatPlaceholderAltSend() bool {
	return sh.chatStreaming != nil && sh.chatStreaming.Get()
}

// chatPlaceholderText is the composer's contextual placeholder as plain text,
// for the field's accessible placeholder:
//
//   - a new chat: LobeHub's sendPlaceholder — "Ask, create, or start a task,
//     Press Ctrl Enter to insert a line break...";
//   - a conversation with messages: "Follow up.", and while a reply streams
//     the alternate-send hint "Follow up. Ctrl Enter to queue it instead".
//
// It reads the chat's signals, so it is called inside a binding.
func (sh *Shell) chatPlaceholderText() string {
	if !sh.chatHasMessages() {
		return chatPlaceholderPlain(sendPlaceholderPrefix, sendPlaceholderSuffix)
	}
	if sh.chatPlaceholderAltSend() {
		return chatPlaceholderPlain(followUpAlternatePrefix, followUpAlternateSuffix)
	}
	return followUpPlaceholder
}

// chatPlaceholderPlain joins one placeholder line's text around the modifier
// key and Enter: "<prefix> Ctrl Enter <suffix>".
func chatPlaceholderPlain(prefix, suffix string) string {
	return prefix + " " + placeholderModKey() + " " + placeholderEnterKey + " " + suffix
}

// chatPlaceholderView draws the composer's contextual placeholder over the
// empty Message field: LobeHub's send placeholder for a new chat, "Follow up."
// for a conversation with messages, and "Follow up. Ctrl Enter to queue it
// instead" while a reply streams and the alternate send is offered — the
// shortcut's keys drawn as key caps. With text in the field nothing shows.
func (sh *Shell) chatPlaceholderView() {
	ui.Show(func() bool { return sh.chatInput.Get() == "" }, func() {
		// The row is the field's visual placeholder only: assistive
		// technology reads the field's own Placeholder, which says the same
		// text, so the row stays out of the access tree.
		ui.Row().
			Key("chat-placeholder").
			Style(chatPlaceholderStyle).
			AccessHidden(true).
			PassThrough(true).
			Children(func() {
				ui.Show(func() bool { return !sh.chatHasMessages() }, func() {
					sh.chatPlaceholderLine(sendPlaceholderPrefix, sendPlaceholderSuffix)
				})
				ui.Show(func() bool {
					return sh.chatHasMessages() && !sh.chatPlaceholderAltSend()
				}, func() {
					ui.Text(followUpPlaceholder).Style(chatPlaceholderTextStyle)
				})
				ui.Show(func() bool {
					return sh.chatHasMessages() && sh.chatPlaceholderAltSend()
				}, func() {
					sh.chatPlaceholderLine(followUpAlternatePrefix, followUpAlternateSuffix)
				})
			})
	})
}

// chatPlaceholderLine lays out one placeholder line that names the
// alternate-send shortcut: its text before the keys, the modifier key and
// Enter as key caps, then its text after them.
func (sh *Shell) chatPlaceholderLine(prefix, suffix string) {
	ui.Text(prefix).Style(chatPlaceholderTextStyle)
	sh.chatPlaceholderKey(placeholderModKey())
	sh.chatPlaceholderKey(placeholderEnterKey)
	ui.Text(suffix).Style(chatPlaceholderTextStyle)
}

// chatPlaceholderKey draws one key of a placeholder's shortcut as a small
// key cap.
func (sh *Shell) chatPlaceholderKey(label string) {
	ui.Row().Style(chatPlaceholderKeyStyle).Children(func() {
		ui.Text(label).Style(chatPlaceholderKeyTextStyle)
	})
}
