package history

import (
	"fmt"
	"strings"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// clearFailed is the message every failed clear carries: the conversation's
// messages could not be removed from the server.
const clearFailed = "Could not clear conversation"

// removeMessagesByAssistantRequest is the input of the
// message.removeMessagesByAssistant mutation: the agent whose conversation is
// cleared and, when a saved conversation is open, that conversation's topic
// id. A new chat carries no topic id at all — the field is left out of the
// input, not sent as null.
type removeMessagesByAssistantRequest struct {
	AgentId string  `json:"agentId"`
	TopicId *string `json:"topicId,omitempty"`
}

// ClearConversation clears the conversation of the agent with agentId as
// LobeHub's clearMessage does: it removes the conversation's messages through
// the lambda mutation message.removeMessagesByAssistant {agentId, topicId?} —
// topicId is sent only when a saved conversation is open (a selected topic,
// or the topic a new chat's first send created); a new chat leaves it out —
// and, when one is open, removes the conversation itself with the lambda
// mutation topic.removeTopic {id}. Both calls go through the auth service's
// tokens and the tRPC client's one 401 refresh and retry, as loading does. A
// failure returns an error saying the conversation could not be cleared, with
// the server's answer, and stops before the later call. The caller reloads
// the agent's conversations with topic.getTopics afterwards (LoadTopics).
func (m *Manager) ClearConversation(agentId, topicId string) error {
	if m == nil || !m.signedIn() {
		return fmt.Errorf("%s: %w", clearFailed, auth.ErrSignedOut)
	}
	request := removeMessagesByAssistantRequest{AgentId: agentId}
	if trimmed := strings.TrimSpace(topicId); trimmed != "" {
		request.TopicId = &trimmed
	}
	if _, err := m.client().Call(m.ctx, "message.removeMessagesByAssistant", request); err != nil {
		return fmt.Errorf("%s: %w", clearFailed, err)
	}
	if request.TopicId != nil {
		if _, err := m.client().Call(m.ctx, "topic.removeTopic", removeTopicRequest{Id: *request.TopicId}); err != nil {
			return fmt.Errorf("%s: %w", clearFailed, err)
		}
	}
	return nil
}
