package history

import (
	"fmt"
	"strings"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// TitleRunes is the most runes a conversation's title taken from the first
// user message keeps.
const TitleRunes = 50

// saveFailed is the message every failed save carries: the conversation or
// one of its messages could not be written to the server.
const saveFailed = "Could not save the conversation"

// TitleFromText returns the title of a conversation created from a user's
// first message: the text's whitespace collapsed to single spaces and
// trimmed, cut to its first TitleRunes runes; "Untitled" when the text has
// nothing but whitespace.
func TitleFromText(text string) string {
	collapsed := strings.Join(strings.Fields(text), " ")
	if collapsed == "" {
		return Untitled
	}
	runes := []rune(collapsed)
	if len(runes) > TitleRunes {
		runes = runes[:TitleRunes]
	}
	return string(runes)
}

// createTopicRequest is the input of the topic.createTopic mutation: the
// title the new conversation is listed under, the agent it belongs to and
// the model and provider the chat runs on.
type createTopicRequest struct {
	Title    string `json:"title"`
	AgentId  string `json:"agentId,omitempty"`
	Model    string `json:"model,omitempty"`
	Provider string `json:"provider,omitempty"`
}

// CreateMessageParams is one message saved into a conversation through the
// message.createMessage mutation: its role (RoleUser or RoleAssistant), its
// text, the agent and topic it belongs to and the model and provider that
// served it.
type CreateMessageParams struct {
	Role     string
	Content  string
	AgentId  string
	TopicId  string
	Model    string
	Provider string
}

// createMessageRequest is the input of the message.createMessage mutation.
type createMessageRequest struct {
	Role     string `json:"role"`
	Content  string `json:"content"`
	AgentId  string `json:"agentId,omitempty"`
	TopicId  string `json:"topicId,omitempty"`
	Model    string `json:"model,omitempty"`
	Provider string `json:"provider,omitempty"`
}

// CreateTopic creates a new conversation on the server through the lambda
// mutation topic.createTopic {title, agentId, model, provider} and returns
// the new topic's id, which the mutation answers as a bare string. The call
// goes through the auth service's tokens and the tRPC client's one 401
// refresh and retry, as loading does. A failure returns an error saying the
// conversation could not be saved, with the server's answer.
func (m *Manager) CreateTopic(agentId, title, model, provider string) (string, error) {
	if m == nil || !m.signedIn() {
		return "", fmt.Errorf("%s: %w", saveFailed, auth.ErrSignedOut)
	}
	value, err := m.client().Call(m.ctx, "topic.createTopic", createTopicRequest{
		Title:    title,
		AgentId:  agentId,
		Model:    model,
		Provider: provider,
	})
	if err != nil {
		return "", fmt.Errorf("%s: %w", saveFailed, err)
	}
	id, ok := value.(string)
	if !ok || strings.TrimSpace(id) == "" {
		return "", fmt.Errorf("%s: the server sent no conversation id", saveFailed)
	}
	return id, nil
}

// CreateMessage saves one message of a conversation through the lambda
// mutation message.createMessage {role, content, agentId, topicId, model,
// provider}. The call goes through the auth service's tokens and the tRPC
// client's one 401 refresh and retry, as loading does. A failure returns an
// error saying the conversation could not be saved, with the server's
// answer.
func (m *Manager) CreateMessage(msg CreateMessageParams) error {
	if m == nil || !m.signedIn() {
		return fmt.Errorf("%s: %w", saveFailed, auth.ErrSignedOut)
	}
	if _, err := m.client().Call(m.ctx, "message.createMessage", createMessageRequest{
		Role:     msg.Role,
		Content:  msg.Content,
		AgentId:  msg.AgentId,
		TopicId:  msg.TopicId,
		Model:    msg.Model,
		Provider: msg.Provider,
	}); err != nil {
		return fmt.Errorf("%s: %w", saveFailed, err)
	}
	return nil
}
