package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// clearActionLabel is the Clear button's accessible name and the clear
// confirmation dialog's title: LobeHub's Clear action title
// (chat:clearCurrentMessages).
const clearActionLabel = "Clear current conversation messages"

// clearConfirmBody is the clear confirmation dialog's message: LobeHub's
// confirmClearCurrentMessages text.
const clearConfirmBody = "You are about to clear the current conversation messages. Once cleared, they cannot be retrieved. Please confirm your action."

var (
	// eraserIcon is Lucide's eraser icon, the glyph of the composer action
	// row's Clear button.
	eraserIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 21H8a2 2 0 0 1-1.42-.587l-3.994-3.999a2 2 0 0 1 0-2.828l10-10a2 2 0 0 1 2.829 0l5.999 6a2 2 0 0 1 0 2.828L12.834 21"/><path d="m5.082 11.09 8.828 8.828"/></svg>`))
	// clearDialogTitle is the clear confirmation dialog's title text.
	clearDialogTitle = s.Of(
		s.FontSize(16),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
	)
	// clearDialogBody is the clear confirmation dialog's warning text.
	clearDialogBody = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.TextMuted),
	)
	// clearDialogButtons is the dialog's row of OK and Cancel, aligned to
	// the end of the panel.
	clearDialogButtons = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Justify(s.End),
		s.Padding(8, 0, 0, 0),
	)
	// clearConfirmButton is OK's danger style: LobeHub's confirmModal with
	// okButtonProps danger, the destructive action in the Danger color.
	clearConfirmButton = s.Of(
		s.TextColor(s.Palette.Danger),
	)
)

// initChatClear sets up the chat's clear state: the confirmation dialog
// closed, no clear in flight and no clear error line.
func (sh *Shell) initChatClear() {
	sh.chatClearConfirm = ui.NewSignal(false)
	sh.chatClearing = ui.NewSignal(false)
	sh.chatClearErr = ui.NewSignal("")
	sh.chatClearSeq = 0
}

// resetChatClear closes the clear confirmation and clears the chat's clear
// state: no clear in flight, no error line, and a clear answer still on its
// way is dropped. It runs when a chat opens or closes, when a conversation is
// selected and when a new chat starts.
func (sh *Shell) resetChatClear() {
	if sh.chatClearConfirm == nil {
		return
	}
	sh.chatClearSeq++
	sh.chatClearConfirm.Set(false)
	if sh.chatClearing != nil {
		sh.chatClearing.Set(false)
	}
	if sh.chatClearErr != nil {
		sh.chatClearErr.Set("")
	}
}

// chatClearButton is the composer action row's Clear action: an eraser icon
// button (LobeHub's Clear) with the accessible name "Clear current
// conversation messages" and key chat-clear. It is disabled while a clear is
// in flight, while a reply streams and while the composer is disabled;
// clicking it opens the clear confirmation dialog.
func (sh *Shell) chatClearButton() {
	btn := ui.ButtonBase().
		Key("chat-clear").
		Label(clearActionLabel).
		Style(chatIconButton).
		OnClick(sh.startClearChat)
	btn.Disabled(func() bool {
		return (sh.chatClearing != nil && sh.chatClearing.Get()) ||
			(sh.chatStreaming != nil && sh.chatStreaming.Get()) ||
			sh.chatComposerDisabled()
	})
	btn.Children(func() {
		ui.Icon(eraserIcon).Style(s.Width(14), s.Height(14))
	})
}

// chatClearDialog is the Clear confirmation dialog: LobeHub's
// confirmClearCurrentMessages confirm — the title "Clear current conversation
// messages", the warning text, and OK (key chat-clear-confirm, danger style)
// and Cancel (key chat-clear-cancel). OK starts the clear; Cancel, Escape and
// a click outside the panel close the dialog and change nothing.
func (sh *Shell) chatClearDialog() {
	if sh.chatClearConfirm == nil {
		return
	}
	ui.Dialog(sh.chatClearConfirm, func(panel ui.Element) {
		panel.Label(clearActionLabel).Description(clearConfirmBody)
		ui.Text(clearActionLabel).Style(clearDialogTitle)
		ui.Text(clearConfirmBody).Style(clearDialogBody)
		ui.Row().Style(clearDialogButtons).Children(func() {
			ui.Button("Cancel").
				Key("chat-clear-cancel").
				OnClick(sh.cancelClearChat)
			ui.Button("OK").
				Key("chat-clear-confirm").
				Style(clearConfirmButton).
				OnClick(sh.confirmClearChat)
		})
	})
}

// clearErrorLine shows the chat's clear error line when a clear failed: the
// failure's message, saying the conversation could not be cleared.
func (sh *Shell) clearErrorLine() {
	ui.Show(func() bool { return sh.chatClearErr != nil && sh.chatClearErr.Get() != "" }, func() {
		ui.Text(func() string { return sh.chatClearErr.Get() }).Key("chat-clear-error").Style(alertText)
	})
}

// startClearChat opens the clear confirmation dialog: the Clear button's
// click. It does nothing while a clear is in flight, while a reply streams
// or while the composer is disabled — the Clear button is disabled then — or
// with no chat open.
func (sh *Shell) startClearChat() {
	if sh.chatClearConfirm == nil || sh.chatClearing == nil {
		return
	}
	if sh.chatOpen == nil || !sh.chatOpen.Peek() {
		return
	}
	if sh.chatClearing.Peek() || sh.chatComposerDisabledPeek() ||
		(sh.chatStreaming != nil && sh.chatStreaming.Peek()) {
		return
	}
	sh.chatClearConfirm.Set(true)
}

// cancelClearChat closes the clear confirmation without clearing anything:
// the dialog's Cancel, Escape or a press outside its panel.
func (sh *Shell) cancelClearChat() {
	if sh.chatClearConfirm == nil || !sh.chatClearConfirm.Peek() {
		return
	}
	if sh.chatClearing != nil && sh.chatClearing.Peek() {
		return
	}
	sh.chatClearConfirm.Set(false)
}

// confirmClearChat acknowledges the clear confirmation: the dialog closes and
// the clear runs in the background — message.removeMessagesByAssistant for the
// open conversation, topic.removeTopic for it when a saved conversation is
// open, and then the reload of the agent's conversations with topic.getTopics.
// The Clear button is disabled while the clear is in flight. A failure shows
// the chat's clear error line and leaves the message view and the selected
// conversation as they were.
func (sh *Shell) confirmClearChat() {
	if sh.chatClearConfirm == nil || sh.chatClearing == nil {
		return
	}
	sh.chatClearConfirm.Set(false)
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.hist == nil || sh.chatCtx == nil {
		return
	}
	if sh.chatClearing.Peek() || sh.chatComposerDisabledPeek() ||
		(sh.chatStreaming != nil && sh.chatStreaming.Peek()) {
		return
	}
	agentId := sh.chatAgentId
	if agentId == "" {
		return
	}
	topicId := sh.chatSaveTopicId
	c := sh.chatCtx
	if sh.chatClearErr != nil {
		sh.chatClearErr.Set("")
	}
	sh.chatClearing.Set(true)
	sh.chatClearSeq++
	seq := sh.chatClearSeq
	go func() {
		err := sh.hist.ClearConversation(agentId, topicId)
		c.Post(func() { sh.finishClearChat(seq, agentId, topicId, err) })
	}()
}

// finishClearChat ends a clear on the main thread: the Clear button is
// enabled again. A failure's message becomes the chat's clear error line and
// the message view and the selected conversation stay as they were. On
// success the cleared conversation's messages empty, its draft (F-076) goes
// and the chat returns to a new chat for the agent — no topic selected, the
// composer holding the new chat's draft (empty for a cleared new chat), the
// header naming the agent — while the agent's conversations reload with
// topic.getTopics so a removed conversation leaves the list; other
// conversations and their drafts stay. An answer for a chat or conversation
// that changed meanwhile is dropped.
func (sh *Shell) finishClearChat(seq int, agentId, topicId string, err error) {
	if sh.chatClearing == nil || seq != sh.chatClearSeq {
		return
	}
	sh.chatClearing.Set(false)
	if err != nil {
		if sh.chatClearErr != nil {
			sh.chatClearErr.Set(err.Error())
		}
		return
	}
	if sh.chatClearErr != nil {
		sh.chatClearErr.Set("")
	}
	if topicId != "" {
		sh.refreshRecents()
	}
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId != agentId || sh.hist == nil {
		return
	}
	sh.removeDraft(draftKey(agentId, topicId))
	sh.clearChatUploads(draftKey(agentId, topicId))
	if topicId != "" {
		sh.removeTopicSearchRow(topicId)
	}
	sh.dropClearedTopicTab(topicId)
	sh.cancelChatStream()
	sh.chatStreaming.Set(false)
	sh.chatError.Set("")
	sh.chatFailed = nil
	sh.chatHistoryMsgs = nil
	sh.chatMessages.Set(nil)
	sh.chatTopicId.Set("")
	sh.chatTitle.Set(sh.chatAgentTitle)
	sh.chatMessagesStatus.Set(history.Idle)
	sh.chatMessagesErr.Set("")
	sh.chatInput.Set("")
	sh.resetChatSave()
	sh.resetChatBranch()
	sh.resetChatTranslation()
	sh.resetChatTopicModel()
	sh.restoreComposerDraft(agentId, "")
	sh.hist.LoadTopics(agentId)
	sh.syncChatConversation()
}
