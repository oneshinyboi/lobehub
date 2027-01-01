package history

import (
	"fmt"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// modelUpdateFailed is the message every failed model update carries: the
// conversation's pinned model could not be stored.
const modelUpdateFailed = "Could not update the model"

// topicModelRequest is the input of the topic.updateTopicModel mutation: the
// conversation and the model and provider pinned on it.
type topicModelRequest struct {
	Id       string `json:"id"`
	Model    string `json:"model"`
	Provider string `json:"provider"`
}

// SetTopicModel pins model and provider on the saved conversation topicId
// through the lambda mutation topic.updateTopicModel {id, model, provider}:
// the server stores the conversation's model, so reopening the conversation
// shows and sends with it again. The call goes through the auth service's
// tokens and the tRPC client's one 401 refresh and retry, as loading does.
// On success the loaded conversation carries the new model and provider; a
// failure returns an error saying the model could not be updated and leaves
// the conversations as they were.
func (m *Manager) SetTopicModel(topicId, model, provider string) error {
	if m == nil || !m.signedIn() {
		return fmt.Errorf("%s: %w", modelUpdateFailed, auth.ErrSignedOut)
	}
	if _, err := m.client().Call(m.ctx, "topic.updateTopicModel", topicModelRequest{
		Id:       topicId,
		Model:    model,
		Provider: provider,
	}); err != nil {
		return fmt.Errorf("%s: %w", modelUpdateFailed, err)
	}
	if !m.signedIn() {
		return nil
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	topics := append([]Topic(nil), m.state.Topics...)
	for i := range topics {
		if topics[i].Id == topicId {
			topics[i].Model = model
			topics[i].Provider = provider
			// The server's updateModelPin drops the old model's reasoning
			// pin when the model changes, so the conversation keeps none.
			topics[i].ReasoningEffort = ""
		}
	}
	m.state.Topics = topics
	m.mu.Unlock()
	m.notify()
	return nil
}
