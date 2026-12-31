package shell

import (
	"context"
	"errors"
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
			if a.sh.hist != nil {
				a.sh.hist.LoadTopics(a.agentId)
			}
		})
	}
	if a.newUser || a.needTopic {
		if err := a.sh.hist.CreateMessage(history.CreateMessageParams{
			Id:       a.userId,
			Role:     history.RoleUser,
			Content:  a.userText,
			AgentId:  a.agentId,
			TopicId:  a.topicId,
			Model:    a.model,
			Provider: a.provider,
		}); err != nil {
			a.fail(err)
		} else {
			a.markSaved(a.userMsg, a.userId)
		}
	}
	return a.topicId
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
	if err := a.sh.hist.CreateMessage(history.CreateMessageParams{
		Id:       a.replyId,
		Role:     history.RoleAssistant,
		Content:  content,
		AgentId:  a.agentId,
		TopicId:  topicId,
		Model:    a.model,
		Provider: a.provider,
	}); err != nil {
		a.fail(err)
	} else {
		a.markSaved(a.reply, a.replyId)
	}
}

// markSaved records on the UI thread that the message was saved under id:
// the message now carries its server id, which Delete and Edit use to remove
// the saved copy.
func (a *chatSaveAttempt) markSaved(m *chatMessage, id string) {
	if m == nil || id == "" || a.c == nil {
		return
	}
	a.c.Post(func() {
		if a.live.ended() {
			return
		}
		m.serverId = id
	})
}

// removeSavedMessages removes the saved copies of the messages on the server
// through message.removeMessage {id}: one call for each message that has a
// server id (a message never saved sends nothing). The removal runs in the
// background; a failed call shows the chat's save error line without
// restoring the message or stopping the removals after it.
func (sh *Shell) removeSavedMessages(msgs ...*chatMessage) {
	var ids []string
	for _, m := range msgs {
		if m != nil && m.serverId != "" {
			ids = append(ids, m.serverId)
		}
	}
	if len(ids) == 0 || sh.hist == nil || sh.chatCtx == nil {
		return
	}
	c := sh.chatCtx
	live := sh.chatSaveLive
	go func() {
		for _, id := range ids {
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
