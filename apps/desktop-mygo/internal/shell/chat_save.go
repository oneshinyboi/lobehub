package shell

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

// chatSaveLive is the shared slot between a reply's streaming goroutine and
// the UI thread: whether the in-memory chat the reply belongs to is still the
// chat the shell shows. Opening, closing, clearing or replacing the chat ends
// it, and a save's late result for an ended chat is dropped.
type chatSaveLive struct {
	mu   sync.Mutex
	dead bool
}

// kill ends the chat the slot stands for.
func (c *chatSaveLive) kill() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.dead = true
	c.mu.Unlock()
}

// ended reports whether the chat the slot stands for is no longer shown.
func (c *chatSaveLive) ended() bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dead
}

// resetChatSave forgets the open chat's server conversation and its save
// error: the chat is opening, closing, back to a new chat or replaced by a
// saved topic (which then records its own topic id). Saves in flight for the
// old chat no longer touch the shell.
func (sh *Shell) resetChatSave() {
	if sh.chatSaveLive != nil {
		sh.chatSaveLive.kill()
	}
	sh.chatSaveLive = &chatSaveLive{}
	sh.chatSaveTopicId = ""
	if sh.chatSaveErr != nil {
		sh.chatSaveErr.Set("")
	}
}

// messageSave is the handshake between a message's pending save and its
// removal. Delete and Edit tombstone the message on the UI thread; the save
// checks the mark before it sends message.createMessage — a message already
// removed is never created on the server — and a save that was already in
// flight when the mark was made removes the copy it stored through
// message.removeMessage once it returns.
type messageSave struct {
	mu      sync.Mutex
	removed bool
}

// canSave reports whether the message is still in the chat: a pending save
// checks it before sending message.createMessage.
func (s *messageSave) canSave() bool {
	if s == nil {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.removed
}

// wasRemoved reports whether the message was removed while its save was in
// flight.
func (s *messageSave) wasRemoved() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.removed
}

// markRemoved tombstones the message: its pending save sends no
// message.createMessage, or removes the copy it stores once the save
// returns.
func (s *messageSave) markRemoved() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.removed = true
	s.mu.Unlock()
}

// chatSaveAttempt is what one reply attempt saves on the server: the
// conversation (topic) it belongs to — a selected saved topic or the one the
// first send of a new chat created — the user message it adds when it adds
// one and the assistant reply when it completes. An attempt with no
// conversation yet creates it from the user text; a failed creation saves
// nothing and leaves the next attempt to try again.
type chatSaveAttempt struct {
	sh       *Shell
	c        *ui.Context
	live     *chatSaveLive
	agentId  string
	model    string
	provider string
	userText string
	// topicId is the server topic the attempt saves to; "" when the chat has
	// none yet and the attempt must create it.
	topicId string
	// needTopic is whether the chat had no server topic when the attempt
	// began: the topic is created from userText and the user message saved.
	needTopic bool
	// newUser is whether the attempt adds a user message to the conversation
	// (Send and Edit); Retry and Regenerate only add a reply.
	newUser bool
	// userId and replyId are the client-generated ids the attempt's saves
	// pass to message.createMessage, which stores the messages under them;
	// userMsg and reply are the in-memory messages a successful save marks
	// with those server ids.
	userId  string
	replyId string
	userMsg *chatMessage
	reply   *chatMessage
}

// newChatSaveAttempt starts the save of one reply attempt: it captures the
// open chat's conversation, agent and model on the UI thread. userMsg is the
// user message the attempt may save and reply the assistant message the
// reply is saved as; each was created with its client-generated id.
func (sh *Shell) newChatSaveAttempt(c *ui.Context, agent chat.Agent, userText string, newUser bool, userMsg, reply *chatMessage) *chatSaveAttempt {
	return &chatSaveAttempt{
		sh:        sh,
		c:         c,
		live:      sh.chatSaveLive,
		agentId:   sh.chatAgentId,
		model:     agent.Model,
		provider:  agent.Provider,
		userText:  userText,
		topicId:   sh.chatSaveTopicId,
		needTopic: sh.chatSaveTopicId == "",
		newUser:   newUser,
		userId:    messageClientId(userMsg),
		replyId:   messageClientId(reply),
		userMsg:   userMsg,
		reply:     reply,
	}
}

// messageClientId returns m's client-generated id, or "" when m is nil.
func messageClientId(m *chatMessage) string {
	if m == nil {
		return ""
	}
	return m.clientId
}

// saveUser saves the attempt's user side: it creates the chat's conversation
// on the first send (topic.createTopic with the title from userText, the
// agent's id and the model and provider), asks the Conversations list to
// reload so the new conversation appears, and saves the user message
// (message.createMessage {role: user}) when the attempt adds one or the
// conversation was just created. It returns the topic id the reply is saved
// to, or "" when the conversation could not be created — then nothing of
// this attempt is saved.
func (a *chatSaveAttempt) saveUser() string {
	if a.sh == nil || a.sh.hist == nil {
		return ""
	}
	if a.topicId == "" {
		id, err := a.sh.hist.CreateTopic(a.agentId, history.TitleFromText(a.userText), a.model, a.provider)
		if err != nil {
			a.fail(err)
			return ""
		}
		a.topicId = id
		a.c.Post(func() {
			if a.live.ended() {
				return
			}
			a.sh.chatSaveTopicId = id
			a.sh.claimChatTab(id, a.userText)
			a.sh.syncChatConversation()
			if a.sh.hist != nil {
				a.sh.hist.LoadTopics(a.agentId)
			}
			a.sh.refreshRecents()
		})
	}
	if a.newUser || a.needTopic {
		a.saveMessage(a.userMsg, history.CreateMessageParams{
			Id:       a.userId,
			Role:     history.RoleUser,
			Content:  a.userText,
			AgentId:  a.agentId,
			TopicId:  a.topicId,
			Model:    a.model,
			Provider: a.provider,
			Files:    chatFileIds(a.userMsg),
		})
	}
	return a.topicId
}

// chatFileIds returns the ids of the files attached to m, in order: the
// message.createMessage input's files array. A message without files, or
// whose files have no id yet, sends no files.
func chatFileIds(m *chatMessage) []string {
	if m == nil || len(m.files) == 0 {
		return nil
	}
	ids := make([]string, 0, len(m.files))
	for _, f := range m.files {
		if strings.TrimSpace(f.id) != "" {
			ids = append(ids, f.id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	return ids
}

// saveReply saves the assistant reply into the attempt's topic once it
// completed or was stopped with partial content: the reply's content text,
// skipped when empty and when the stream failed with an error. A reply with
// no conversation (a failed topic creation) saves nothing.
func (a *chatSaveAttempt) saveReply(topicId, content string, err error) {
	if a.sh == nil || a.sh.hist == nil || topicId == "" || content == "" || a.live.ended() {
		return
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		return
	}
	a.saveMessage(a.reply, history.CreateMessageParams{
		Id:       a.replyId,
		Role:     history.RoleAssistant,
		Content:  content,
		AgentId:  a.agentId,
		TopicId:  topicId,
		Model:    a.model,
		Provider: a.provider,
	})
}

// saveMessage stores one message of the attempt under its client-generated
// id through message.createMessage, coordinated with its removal: a message
// Delete or Edit removed before the save went out is not created on the
// server, and a message removed while its save was in flight has the copy
// the save stored removed through message.removeMessage.
func (a *chatSaveAttempt) saveMessage(m *chatMessage, msg history.CreateMessageParams) {
	var pending *messageSave
	if m != nil {
		pending = m.save
	}
	if !pending.canSave() {
		return
	}
	if err := a.sh.hist.CreateMessage(msg); err != nil {
		if !pending.wasRemoved() {
			a.fail(err)
		}
		return
	}
	a.markSaved(m, msg.Id)
}

// markSaved records on the UI thread that the message was saved under id:
// the message now carries its server id, which Delete and Edit use to remove
// the saved copy. A message Delete or Edit removed while its save was in
// flight has the copy the save stored removed instead.
func (a *chatSaveAttempt) markSaved(m *chatMessage, id string) {
	if m == nil || id == "" || a.c == nil {
		return
	}
	a.c.Post(func() {
		if m.save.wasRemoved() {
			a.sh.removeSavedIdsOn(a.live, id)
			return
		}
		if a.live.ended() {
			return
		}
		m.serverId = id
		if m.saved != nil {
			m.saved.Set(true)
		}
	})
}

// removeSavedMessages removes the messages from the chat's saved copies on
// the server: each is tombstoned so its pending save neither stores it nor
// leaves a copy behind, and each that already has a server id is removed
// through message.removeMessage {id}. A message never saved sends nothing.
func (sh *Shell) removeSavedMessages(msgs ...*chatMessage) {
	var ids []string
	for _, m := range msgs {
		if m == nil {
			continue
		}
		m.save.markRemoved()
		if m.serverId != "" {
			ids = append(ids, m.serverId)
		}
	}
	sh.removeSavedIds(ids...)
}

// removeSavedIds removes the saved copies with the given server ids through
// message.removeMessage {id} for the open chat.
func (sh *Shell) removeSavedIds(ids ...string) {
	sh.removeSavedIdsOn(sh.chatSaveLive, ids...)
}

// removeSavedIdsOn removes the saved copies with the given server ids through
// message.removeMessage {id}, one call for each id, in the background. live
// is the chat the removal belongs to: a failed call shows that chat's save
// error line without restoring the message or stopping the removals after
// it.
func (sh *Shell) removeSavedIdsOn(live *chatSaveLive, ids ...string) {
	var saved []string
	for _, id := range ids {
		if id != "" {
			saved = append(saved, id)
		}
	}
	if len(saved) == 0 || sh.hist == nil || sh.chatCtx == nil {
		return
	}
	c := sh.chatCtx
	go func() {
		for _, id := range saved {
			if err := sh.hist.RemoveMessage(id); err != nil {
				c.Post(func() {
					if live.ended() || sh.chatSaveErr == nil {
						return
					}
					sh.chatSaveErr.Set(err.Error())
				})
			}
		}
	}()
}

// fail shows a failed save as the chat's error line, unless the chat it
// belongs to is no longer shown.
func (a *chatSaveAttempt) fail(err error) {
	if err == nil {
		return
	}
	a.c.Post(func() {
		if a.live.ended() || a.sh == nil || a.sh.chatSaveErr == nil {
			return
		}
		a.sh.chatSaveErr.Set(err.Error())
	})
}
