package shell

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// branchIcon is Lucide's git-branch icon, the glyph of each saved message's
// Branch button.
var branchIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><line x1="6" x2="6" y1="3" y2="15"/><circle cx="18" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><path d="M18 9a9 9 0 0 1-9 9"/></svg>`))

// branchErrorLine shows the chat's branch error line when a branch failed:
// the failed fork's message, saying the conversation could not be branched.
func (sh *Shell) branchErrorLine() {
	ui.Show(func() bool { return sh.chatBranchErr != nil && sh.chatBranchErr.Get() != "" }, func() {
		ui.Text(func() string { return sh.chatBranchErr.Get() }).Key("chat-branch-error").Style(alertText)
	})
}

// branchButton is one message's Branch action in its action bar: a button
// named Branch, shown only while sh.canBranch(m) holds and disabled while a
// branch request is in flight.
func (sh *Shell) branchButton(m *chatMessage) {
	ui.Show(func() bool { return sh.canBranch(m) }, func() {
		ui.ButtonBase().
			Key("branch-" + strconv.Itoa(m.id)).
			Label("Branch").
			Style(chatIconButton).
			Disabled(func() bool { return sh.chatBranching != nil && sh.chatBranching.Get() }).
			OnClick(func() { sh.branchChatMessage(m) }).
			Children(func() {
				ui.Icon(branchIcon).Style(s.Width(14), s.Height(14))
			})
	})
}

// canBranch reports whether m shows the Branch action: a message with a
// server id in a persisted conversation — a selected saved topic, or a new
// chat whose first save created its topic. A message with no server id (an
// unpersisted new chat, a save still pending or failed) shows none. It reads
// m's saved signal and the selected topic's signal so a row's Branch action
// appears when the message is saved or the conversation is selected.
func (sh *Shell) canBranch(m *chatMessage) bool {
	if m == nil {
		return false
	}
	if m.saved != nil {
		_ = m.saved.Get()
	}
	selected := ""
	if sh.chatTopicId != nil {
		selected = sh.chatTopicId.Get()
	}
	if m.serverId == "" {
		return false
	}
	return selected != "" || sh.chatSaveTopicId != ""
}

// resetChatBranch clears the chat's branch state: no request in flight, no
// branch error line. A branch answer still on its way is dropped. It runs
// when a chat opens or closes, when a conversation is selected or a new chat
// starts.
func (sh *Shell) resetChatBranch() {
	if sh.chatBranching == nil {
		return
	}
	sh.chatBranchSeq++
	sh.chatBranching.Set(false)
	if sh.chatBranchErr != nil {
		sh.chatBranchErr.Set("")
	}
}

// branchChatMessage branches the conversation at m: it calls topic.forkTopic
// {id: the open conversation's topic id, messageId: m's server id} through
// the history manager, which reloads the agent's conversations and returns
// the new topic; the new topic is then selected and its messages load with
// message.getMessages, the composer staying writable for it (its sends save
// into the new topic), while the original conversation stays as it was.
// Every Branch button is disabled while the request is in flight. A failure
// shows the branch error line in the chat and changes nothing.
func (sh *Shell) branchChatMessage(m *chatMessage) {
	if sh.chatSvc == nil || sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.hist == nil {
		return
	}
	if sh.chatBranching == nil || sh.chatBranching.Peek() {
		return
	}
	if m == nil || m.serverId == "" || !sh.canBranch(m) {
		return
	}
	topicId := sh.chatSaveTopicId
	if topicId == "" {
		return
	}
	c := sh.chatCtx
	if c == nil {
		return
	}
	agentId := sh.chatAgentId
	messageId := m.serverId
	sh.chatBranchErr.Set("")
	sh.chatBranching.Set(true)
	sh.chatBranchSeq++
	seq := sh.chatBranchSeq
	go func() {
		topic, err := sh.hist.BranchTopic(agentId, topicId, messageId)
		c.Post(func() { sh.finishBranch(seq, topic, err) })
	}()
}

// finishBranch ends a branch request on the main thread: a failed fork sets
// the chat's branch error line and keeps the current conversation as it was;
// a successful one opens the new topic, loading its messages and leaving the
// composer writable for it. An answer for a chat or conversation that
// changed meanwhile is dropped.
func (sh *Shell) finishBranch(seq int, topic history.Topic, err error) {
	if sh.chatBranching == nil || seq != sh.chatBranchSeq {
		return
	}
	if err != nil {
		sh.chatBranching.Set(false)
		if sh.chatBranchErr != nil {
			sh.chatBranchErr.Set(err.Error())
		}
		return
	}
	if sh.chatBranchErr != nil {
		sh.chatBranchErr.Set("")
	}
	sh.selectTopic(topic)
	if sh.chatBranching != nil {
		sh.chatBranching.Set(false)
	}
}
