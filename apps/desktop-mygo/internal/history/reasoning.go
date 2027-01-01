package history

import (
	"fmt"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// reasoningUpdateFailed is the message every failed reasoning-effort save
// carries.
const reasoningUpdateFailed = "Could not update the reasoning effort"

// topicMetadataRequest is the input of the topic.updateTopicMetadata
// mutation: the conversation and the metadata fields to write; a reasoning
// effort pin writes metadata.reasoningConfig.reasoningEffort.
type topicMetadataRequest struct {
	Id       string                `json:"id"`
	Metadata topicMetadataRequestM `json:"metadata"`
}

// topicMetadataRequestM is the metadata topic.updateTopicMetadata writes.
type topicMetadataRequestM struct {
	ReasoningConfig *topicReasoningConfig `json:"reasoningConfig,omitempty"`
}

// topicReasoningConfig is the topic's reasoning pin: the effort the
// conversation's pinned model runs at.
type topicReasoningConfig struct {
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
}

// SetTopicReasoningEffort pins effort as the saved conversation topicId's
// reasoning effort through the lambda mutation topic.updateTopicMetadata
// {id, metadata: {reasoningConfig: {reasoningEffort}}}: the server stores the
// pin on the conversation's metadata, so reopening the conversation runs its
// pinned model at that effort again. The call goes through the auth service's
// tokens and the tRPC client's one 401 refresh and retry, as loading does. On
// success the loaded conversation carries the new effort; a failure returns
// an error saying the reasoning effort could not be updated and leaves the
// conversations as they were.
func (m *Manager) SetTopicReasoningEffort(topicId, effort string) error {
	if m == nil || !m.signedIn() {
		return fmt.Errorf("%s: %w", reasoningUpdateFailed, auth.ErrSignedOut)
	}
	if _, err := m.client().Call(m.ctx, "topic.updateTopicMetadata", topicMetadataRequest{
		Id: topicId,
		Metadata: topicMetadataRequestM{
			ReasoningConfig: &topicReasoningConfig{ReasoningEffort: effort},
		},
	}); err != nil {
		return fmt.Errorf("%s: %w", reasoningUpdateFailed, err)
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
			topics[i].ReasoningEffort = effort
		}
	}
	m.state.Topics = topics
	m.mu.Unlock()
	m.notify()
	return nil
}

// agentChatConfigRequest is the input of the agent.updateAgentConfig
// mutation: the agent and the config fields to write; a reasoning effort
// pick writes value.chatConfig.reasoningEffort.
type agentChatConfigRequest struct {
	AgentId string                  `json:"agentId"`
	Value   agentChatConfigRequestV `json:"value"`
}

// agentChatConfigRequestV is the agent config patch updateAgentConfig writes:
// the agent's chatConfig with its reasoning effort.
type agentChatConfigRequestV struct {
	ChatConfig *agentChatConfigPatch `json:"chatConfig,omitempty"`
}

// agentChatConfigPatch is the chatConfig patch: its reasoning effort.
type agentChatConfigPatch struct {
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
}

// SetAgentReasoningEffort saves effort as the agent agentId's default
// reasoning effort through the lambda mutation agent.updateAgentConfig
// {agentId, value: {chatConfig: {reasoningEffort}}}: the server stores it on
// the agent's chatConfig (deep-merged, so the rest of the config stays), so
// the agent's new chats run their model at that effort again. The call goes
// through the auth service's tokens and the tRPC client's one 401 refresh and
// retry, as loading does. A failure returns an error saying the reasoning
// effort could not be updated.
func (m *Manager) SetAgentReasoningEffort(agentId, effort string) error {
	if m == nil || !m.signedIn() {
		return fmt.Errorf("%s: %w", reasoningUpdateFailed, auth.ErrSignedOut)
	}
	if _, err := m.client().Call(m.ctx, "agent.updateAgentConfig", agentChatConfigRequest{
		AgentId: agentId,
		Value: agentChatConfigRequestV{
			ChatConfig: &agentChatConfigPatch{ReasoningEffort: effort},
		},
	}); err != nil {
		return fmt.Errorf("%s: %w", reasoningUpdateFailed, err)
	}
	return nil
}
