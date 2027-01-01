package history

import (
	"fmt"
	"strings"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// branchFailed is the message every failed branch carries: the conversation
// could not be forked into a new conversation.
const branchFailed = "Could not branch the conversation"

// forkTopicRequest is the input of the topic.forkTopic mutation: the saved
// conversation to fork and the message the copied prefix ends at.
type forkTopicRequest struct {
	Id        string `json:"id"`
	MessageId string `json:"messageId"`
}

// BranchTopic forks the saved conversation topicId up to messageId through
// the lambda mutation topic.forkTopic {id, messageId}: the server copies the
// conversation prefix (first message → messageId) into a brand-new
// conversation, leaving the source as it was, and answers the new topic's
// id. The mutation goes through the auth service's tokens and the tRPC
// client's one 401 refresh and retry, as loading does. On success the
// agent's conversations reload with topic.getTopics and the new topic is
// returned from the reloaded list (just its id when the list did not carry
// it). A failed fork returns an error saying the conversation could not be
// branched, with the server's answer, and leaves the conversations, the
// selection and the messages as they were.
func (m *Manager) BranchTopic(agentId, topicId, messageId string) (Topic, error) {
	if m == nil || !m.signedIn() {
		return Topic{}, fmt.Errorf("%s: %w", branchFailed, auth.ErrSignedOut)
	}
	value, err := m.client().Call(m.ctx, "topic.forkTopic", forkTopicRequest{
		Id:        topicId,
		MessageId: messageId,
	})
	if err != nil {
		return Topic{}, fmt.Errorf("%s: %w", branchFailed, err)
	}
	id, ok := value.(string)
	if !ok || strings.TrimSpace(id) == "" {
		return Topic{}, fmt.Errorf("%s: the server sent no conversation id", branchFailed)
	}
	topic := Topic{Id: id}
	topics, err := m.reloadTopics(agentId)
	if err != nil {
		return topic, nil
	}
	for _, t := range topics {
		if t.Id == id {
			return t, nil
		}
	}
	return topic, nil
}

// reloadTopics loads the agent's conversations with topic.getTopics and
// publishes them as the loaded list, keeping the selected topic and its
// messages as they are. A topic load already in flight is superseded and its
// result dropped. It returns the loaded conversations; a failure publishes
// the topics error state and returns the error.
func (m *Manager) reloadTopics(agentId string) ([]Topic, error) {
	topics, _, err := m.reloadTopicsKeeping(agentId, false)
	return topics, err
}

// refreshTopics reloads the agent's conversations like reloadTopics,
// keeping the selected topic and its messages, but leaves the list as it
// was when the load fails: the error is the caller's to show.
func (m *Manager) refreshTopics(agentId string) ([]Topic, error) {
	topics, _, err := m.reloadTopicsKeeping(agentId, true)
	return topics, err
}

// reloadTopicsKeeping loads the agent's first page of conversations with
// topic.getTopics and publishes it as the loaded list with the server's
// total, keeping the selected topic and its messages as they are. A topic
// load already in flight is superseded and its result dropped. With
// keepOnFailure, a failed load leaves the list as it was instead of
// publishing the topics error state.
func (m *Manager) reloadTopicsKeeping(agentId string, keepOnFailure bool) ([]Topic, int, error) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, 0, fmt.Errorf("Could not load conversations: the history is closed")
	}
	if m.cancelTopics != nil {
		m.cancelTopics()
		m.cancelTopics = nil
	}
	m.topicsSeq++
	seq := m.topicsSeq
	m.mu.Unlock()
	topics, total, err := m.fetchTopics(m.ctx, agentId, 0)
	if err != nil {
		if !keepOnFailure {
			m.failTopics(seq, err)
		}
		return nil, 0, err
	}
	m.mu.Lock()
	if m.closed || m.topicsSeq != seq {
		m.mu.Unlock()
		return topics, total, nil
	}
	m.state.Topics = topics
	m.state.TopicsTotal = total
	m.state.TopicsStatus = Ready
	m.state.TopicsError = ""
	m.mu.Unlock()
	m.notify()
	return topics, total, nil
}
