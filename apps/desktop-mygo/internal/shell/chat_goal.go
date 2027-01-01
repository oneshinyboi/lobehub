package shell

import (
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// goalActionLabel is the Plus menu's Goal item: LobeHub's goal label
// (editor:slash.goal).
const goalActionLabel = "Goal"

// goalMarker is the goal prefix the Plus menu's Goal item puts at the head of
// the message: LobeHub's editor keeps the goal as an ActionTag chip whose
// markdown writes back as "/goal ", and the native composer's plain text
// carries the same literal prefix (the runtime accepts it as the message's
// leading /goal command).
const goalMarker = "/goal "

var (
	// goalTargetIcon is Lucide's target icon, the glyph of the Plus menu's
	// Goal item.
	goalTargetIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><circle cx="12" cy="12" r="6"/><circle cx="12" cy="12" r="2"/></svg>`))
)

// chatPlusGoalItem adds the Plus menu's goal group after the attachments
// group: a divider (key chat-plus-divider), then the Goal item (key
// chat-plus-goal) with its target icon and its "Goal" label. Choosing it
// closes the menu and puts "/goal " at the head of the message.
func (sh *Shell) chatPlusGoalItem() {
	ui.Divider().Key("chat-plus-divider")
	item := ui.ButtonBase().
		Key("chat-plus-goal").
		Label(goalActionLabel).
		Style(chatPlusItem).
		OnClick(sh.insertGoalMarker)
	item.Children(func() {
		ui.Icon(goalTargetIcon).Style(s.Width(14), s.Height(14))
		ui.Text(goalActionLabel)
	})
}

// insertGoalMarker is the Plus menu's Goal item: it closes the menu, prepends
// "/goal " to the composer's text and focuses the Message field. The text is
// edited through the field so the caret lands right behind the marker on an
// empty composer — typing goes on as normal text — and stays where the user
// left it inside their own text when there was some; the field's change also
// stores the conversation's draft as usual. Choosing it on a disabled composer
// changes nothing.
func (sh *Shell) insertGoalMarker() {
	if sh.chatPlusOpen != nil {
		sh.chatPlusOpen.Set(false)
	}
	if sh.chatComposerDisabledPeek() {
		return
	}
	if sh.chatComposer != nil {
		start, end := sh.chatComposer.TextSelection()
		shift := utf8.RuneCountInString(goalMarker)
		sh.chatComposer.ReplaceText(0, 0, goalMarker)
		sh.chatComposer.SetTextSelection(start+shift, end+shift)
		sh.chatComposer.Focus()
		return
	}
	if sh.chatInput != nil {
		sh.chatInput.Set(goalMarker + sh.chatInput.Peek())
		sh.storeComposerDraft()
	}
}
