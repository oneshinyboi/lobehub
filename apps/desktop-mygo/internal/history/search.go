package history

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// TriggerChannel is the trigger of a conversation that is an agent's
// execution context for a Channel conversation: the web app's topic search
// drops those rows, and so does this one.
const TriggerChannel = "channel"

// searchTopicsFailed is the message every failed search carries: the
// conversations could not be searched.
const searchTopicsFailed = "Could not search conversations"

// searchTopicsRequest is the input of the lambda query topic.searchTopics:
// the agent whose conversations are searched and the keyword.
type searchTopicsRequest struct {
	AgentId  string `json:"agentId"`
	Keywords string `json:"keywords"`
}

// SearchTopics searches the conversations of the agent with agentId by
// keyword through the lambda query topic.searchTopics {agentId, keywords}
// and returns the conversations the server found, in server order, without
// the channel-trigger ones (LobeHub's TopicService.searchTopics drops them
// too). The call goes through the auth service's tokens and the tRPC
// client's one 401 refresh and retry, as loading the list does. A failure
// returns an error saying the conversations could not be searched.
func (m *Manager) SearchTopics(agentId, keywords string) ([]Topic, error) {
	if m == nil || !m.signedIn() {
		return nil, fmt.Errorf("%s: %w", searchTopicsFailed, auth.ErrSignedOut)
	}
	value, err := m.client().Call(m.ctx, "topic.searchTopics", searchTopicsRequest{
		AgentId:  agentId,
		Keywords: keywords,
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", searchTopicsFailed, err)
	}
	topics, err := parseSearchTopics(value)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", searchTopicsFailed, err)
	}
	return topics, nil
}

// parseSearchTopics decodes the superjson-decoded result of
// topic.searchTopics: the array of matching conversations, each shaped as a
// topic.getTopics row (id, title, favorite, model, provider, trigger,
// updatedAt). Channel-trigger conversations are dropped before the list is
// returned; every other trigger stays. Titles are kept as sent and order is
// kept as sent.
func parseSearchTopics(value any) ([]Topic, error) {
	items, ok := value.([]any)
	if !ok {
		return nil, errors.New("the server sent no search results")
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("could not read the search results: %w", err)
	}
	var rows []topicRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("unexpected search response: %w", err)
	}
	topics := make([]Topic, 0, len(rows))
	for _, row := range rows {
		topic := row.topic()
		if topic.Trigger == TriggerChannel {
			continue
		}
		topics = append(topics, topic)
	}
	return topics, nil
}
