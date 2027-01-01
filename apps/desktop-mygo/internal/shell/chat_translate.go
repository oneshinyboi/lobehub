package shell

import (
	"context"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
)

// translateIcon is Lucide's languages icon, the glyph of each assistant
// message's Translate button.
var translateIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/></svg>`))

var (
	translationBlock = s.Of(
		s.Gap(2),
		s.Align(s.Stretch),
		s.Padding(6, 8),
		s.Radius(8),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface),
	)
	translationLabel = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
	)
	translationText = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.Text),
	)
)

// chatTranslation is one message's translation state for the open chat: the
// translated text kept in memory, whether its block shows under the
// message, and the error line of a failed request. It lives as long as the
// message row does, so a translation clears when the chat closes or another
// topic's messages load.
type chatTranslation struct {
	text *ui.Signal[string]
	open *ui.Signal[bool]
	err  *ui.Signal[string]
}

// newChatTranslation returns the fresh, untranslated state of a message.
func newChatTranslation() *chatTranslation {
	return &chatTranslation{
		text: ui.NewSignal(""),
		open: ui.NewSignal(false),
		err:  ui.NewSignal(""),
	}
}

// translationState returns m's translation state, giving m one when it has
// none (a message built outside the chat's constructors).
func (m *chatMessage) translationState() *chatTranslation {
	if m == nil {
		return nil
	}
	if m.translation == nil {
		m.translation = newChatTranslation()
	}
	return m.translation
}

// translationShown reports whether m shows its translation block, reading
// its signals for a binding.
func (m *chatMessage) translationShown() bool {
	if m == nil || m.translation == nil || m.translation.open == nil || m.translation.text == nil {
		return false
	}
	return m.translation.open.Get() && m.translation.text.Get() != ""
}

// translationError returns m's translation error line, reading its signal
// for a binding.
func (m *chatMessage) translationError() string {
	if m == nil || m.translation == nil || m.translation.err == nil {
		return ""
	}
	return m.translation.err.Get()
}

// translationText returns m's translated text, reading its signal for a
// binding.
func (m *chatMessage) translationText() string {
	if m == nil || m.translation == nil || m.translation.text == nil {
		return ""
	}
	return m.translation.text.Get()
}

// translateActionLabel is the Translate action's accessible name for m:
// "Hide translation" while its translation block shows, "Translate"
// otherwise.
func (sh *Shell) translateActionLabel(m *chatMessage) string {
	if m.translationShown() {
		return "Hide translation"
	}
	return "Translate"
}

// translateDisabled reports whether m's Translate action is disabled: while
// a translation request is in flight, or while the message has no text.
func (sh *Shell) translateDisabled(m *chatMessage) bool {
	if sh.chatTranslating != nil && sh.chatTranslating.Get() {
		return true
	}
	return m == nil || m.text == nil || strings.TrimSpace(m.text.Get()) == ""
}

// translateButton is one assistant message's Translate action in its action
// bar: a button named Translate — Hide translation while its block shows —
// disabled while a translation request is in flight or the message has no
// text. Clicking translates the message's answer text into English, shows
// the translation under the message, and hides or shows it again.
func (sh *Shell) translateButton(m *chatMessage) {
	if m == nil || m.role != chat.RoleAssistant {
		return
	}
	m.translationState()
	ui.ButtonBase().
		Key("chat-translate-" + strconv.Itoa(m.id)).
		Label(func() string { return sh.translateActionLabel(m) }).
		Style(chatIconButton).
		Disabled(func() bool { return sh.translateDisabled(m) }).
		OnClick(func() { sh.translateChatMessage(m) }).
		Children(func() {
			ui.Icon(translateIcon).Style(s.Width(14), s.Height(14))
		})
}

// chatTranslationBlock renders an assistant message's translation state
// under its action bar: the message-level error line with the server's
// message when a translation failed, and the labelled translation block
// (small text, separate from the message body) while it shows.
func (sh *Shell) chatTranslationBlock(m *chatMessage) {
	if m == nil || m.role != chat.RoleAssistant {
		return
	}
	ui.Show(func() bool { return m.translationError() != "" }, func() {
		ui.Text(func() string { return m.translationError() }).
			Key("chat-translation-error-" + strconv.Itoa(m.id)).
			Style(alertText)
	})
	ui.Show(func() bool { return m.translationShown() }, func() {
		ui.Column().Style(translationBlock).
			Key("chat-translation-" + strconv.Itoa(m.id)).
			Children(func() {
				ui.Text("Translation").Style(translationLabel)
				ui.Text(func() string { return m.translationText() }).Style(translationText)
			})
	})
}

// translateChatMessage is the Translate action: while the translation block
// shows it hides the block, keeping the translated text in memory; a
// message that already has its translation in memory shows it again; and a
// message not translated yet sends its answer text to POST
// /api/v1/chat/translate with to "en" and the open chat's current model and
// provider, through the chat service's auth tokens and its one 401 refresh
// and retry. A success shows the translated text in the block under the
// message and the action becomes Hide translation; a failure shows the
// message-level error line with the server's message, leaves the message
// as it was, and a later click retries.
func (sh *Shell) translateChatMessage(m *chatMessage) {
	if m == nil || m.role != chat.RoleAssistant {
		return
	}
	tr := m.translationState()
	if tr == nil {
		return
	}
	if tr.open.Peek() {
		tr.open.Set(false)
		return
	}
	if tr.text.Peek() != "" {
		tr.err.Set("")
		tr.open.Set(true)
		return
	}
	if sh.chatSvc == nil || sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatCtx == nil {
		return
	}
	if sh.chatTranslating != nil && sh.chatTranslating.Peek() {
		return
	}
	if m.text == nil {
		return
	}
	text := m.text.Peek()
	if strings.TrimSpace(text) == "" {
		return
	}
	choice := sh.chatModelPeek()
	c := sh.chatCtx
	svc := sh.chatSvc
	tr.err.Set("")
	sh.chatTranslateSeq++
	seq := sh.chatTranslateSeq
	if sh.chatTranslating != nil {
		sh.chatTranslating.Set(true)
	}
	go func() {
		translated, err := svc.Translate(context.Background(), choice.ModelID, choice.ProviderID, text, "en")
		c.Post(func() { sh.finishChatTranslate(m, seq, translated, err) })
	}()
}

// finishChatTranslate ends a translation request on the main thread: a
// success stores the translated text and opens its block, and a failure
// sets the message's error line with the server's message. An answer for a
// chat or conversation that changed meanwhile is dropped.
func (sh *Shell) finishChatTranslate(m *chatMessage, seq int, translated string, err error) {
	if seq != sh.chatTranslateSeq {
		return
	}
	if sh.chatTranslating != nil {
		sh.chatTranslating.Set(false)
	}
	tr := m.translationState()
	if tr == nil {
		return
	}
	if err != nil {
		tr.err.Set(err.Error())
		return
	}
	tr.err.Set("")
	tr.text.Set(translated)
	tr.open.Set(translated != "")
}

// resetChatTranslation clears the chat's translation state: no request in
// flight, and an answer still on its way is dropped. It runs when a chat
// opens or closes, when a conversation is selected or a new chat starts,
// and when another topic's messages load.
func (sh *Shell) resetChatTranslation() {
	if sh.chatTranslating == nil {
		return
	}
	sh.chatTranslateSeq++
	sh.chatTranslating.Set(false)
}
