package history

import (
	"fmt"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// favoriteFailed is the message every failed pin or unpin carries: the
// conversation could not be updated.
const favoriteFailed = "Could not update conversation"

// FavoriteTopic pins or unpins the saved conversation topicId through the
// lambda mutation topic.updateTopic {id, value: {favorite}}: the server's
// conversation list then orders favourites first, by recent activity. On
// success the agent's conversations reload with topic.getTopics so the
// server's order applies, keeping the selected topic and its messages as
// they are. The call goes through the auth service's tokens and the tRPC
// client's one 401 refresh and retry, as loading does. A failure returns an
// error saying the conversation could not be updated and leaves the list as
// it was.
func (m *Manager) FavoriteTopic(agentId, topicId string, favorite bool) error {
	if m == nil || !m.signedIn() {
		return fmt.Errorf("%s: %w", favoriteFailed, auth.ErrSignedOut)
	}
	if _, err := m.client().Call(m.ctx, "topic.updateTopic", favoriteTopicRequest{
		Id:    topicId,
		Value: favoriteTopicRequestValue{Favorite: favorite},
	}); err != nil {
		return fmt.Errorf("%s: %w", favoriteFailed, err)
	}
	if !m.signedIn() {
		return nil
	}
	if _, err := m.refreshTopics(agentId); err != nil {
		return fmt.Errorf("%s: %w", favoriteFailed, err)
	}
	return nil
}
