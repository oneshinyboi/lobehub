package shell

import (
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The composer's contextual placeholder, as LobeHub's chat locale words it:
// the follow-up placeholder shown while a reply loads in an empty composer
// (followUpPlaceholder), and the send placeholder a new chat and an idle
// conversation show, which names the line-break key (sendPlaceholder +
// input.warpWithKey). LobeHub's alternate-send hint
// (followUpPlaceholderAlternate) has no place here: the native app offers no
// alternate send, and LobeHub's Placeholder shows the plain follow-up text
// when offersAlternateSend is false.
const (
	followUpPlaceholder        = "Follow up."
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

// placeholderModKey is the modifier key the composer's line-break shortcut
// uses: Cmd on macOS and Ctrl elsewhere, as LobeHub's Mod key reads.
func placeholderModKey() string {
	if runtime.GOOS == "darwin" {
		return placeholderModKeyDarwin
	}
	return placeholderModKeyElsewhere
}

// chatInputLoading reports, for a binding, whether a reply is loading in the
// open conversation — streaming its answer — which is LobeHub's
// isInputLoading for the conversation's composer.
func (sh *Shell) chatInputLoading() bool {
	return sh.chatStreaming != nil && sh.chatStreaming.Get()
}

// chatComposerEmpty reports, for a binding, whether the composer is empty as
// LobeHub's isInputEmpty counts it: the Message field holds nothing but
// spaces and no uploads are attached (the native composer has no context
// items).
func (sh *Shell) chatComposerEmpty() bool {
	if strings.TrimSpace(sh.chatInput.Get()) != "" {
		return false
	}
	if sh.chatUploadList == nil {
		return true
	}
	return len(sh.chatUploadList.Get()) == 0
}

// chatPlaceholderFollowUp reports, for a binding, whether the placeholder
// takes LobeHub's followUp variant:
// getConversationChatInputUiState's followUp = isInputLoading &&
// isInputEmpty — only while a reply loads and the composer is empty.
func (sh *Shell) chatPlaceholderFollowUp() bool {
	return sh.chatInputLoading() && sh.chatComposerEmpty()
}

// chatPlaceholderText is the composer's contextual placeholder as plain text,
// for the field's accessible placeholder:
//
//   - while a reply loads in the empty composer: LobeHub's "Follow up.";
//   - otherwise — a new chat or an idle conversation: LobeHub's
//     sendPlaceholder, "Ask, create, or start a task, Press Ctrl Enter to
//     insert a line break...".
//
// It reads the chat's signals, so it is called inside a binding.
func (sh *Shell) chatPlaceholderText() string {
	if sh.chatPlaceholderFollowUp() {
		return followUpPlaceholder
	}
	return sendPlaceholderPrefix + " " + placeholderModKey() + " " + placeholderEnterKey + " " + sendPlaceholderSuffix
}

// chatPlaceholderView draws the composer's contextual placeholder over the
// empty Message field: "Follow up." while a reply loads in the empty
// composer, and otherwise LobeHub's send placeholder with the line-break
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
				ui.Show(sh.chatPlaceholderFollowUp, func() {
					ui.Text(followUpPlaceholder).Style(chatPlaceholderTextStyle)
				})
				ui.Show(func() bool { return !sh.chatPlaceholderFollowUp() }, func() {
					sh.chatPlaceholderLine()
				})
			})
	})
}

// chatPlaceholderLine lays out the send placeholder's line: its text before
// the keys, the modifier key and Enter as key caps, then its text after them.
func (sh *Shell) chatPlaceholderLine() {
	ui.Text(sendPlaceholderPrefix).Style(chatPlaceholderTextStyle)
	sh.chatPlaceholderKey(placeholderModKey())
	sh.chatPlaceholderKey(placeholderEnterKey)
	ui.Text(sendPlaceholderSuffix).Style(chatPlaceholderTextStyle)
}

// chatPlaceholderKey draws one key of a placeholder's shortcut as a small
// key cap.
func (sh *Shell) chatPlaceholderKey(label string) {
	ui.Row().Style(chatPlaceholderKeyStyle).Children(func() {
		ui.Text(label).Style(chatPlaceholderKeyTextStyle)
	})
}
