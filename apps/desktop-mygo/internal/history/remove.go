package history

import (
	"fmt"
	"strings"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// removeMessageRequest is the input of the message.removeMessage mutation:
// the id of the saved message to remove.
type removeMessageRequest struct {
	Id string `json:"id"`
}

// RemoveMessage removes the saved message id through the lambda mutation
// message.removeMessage {id}. The call goes through the auth service's tokens
// and the tRPC client's one 401 refresh and retry, as loading does. A failure
// returns an error saying the conversation could not be saved, with the
// server's answer; an empty id sends nothing.
func (m *Manager) RemoveMessage(id string) error {
	if m == nil || !m.signedIn() {
		return fmt.Errorf("%s: %w", saveFailed, auth.ErrSignedOut)
	}
	if strings.TrimSpace(id) == "" {
		return nil
	}
	if _, err := m.client().Call(m.ctx, "message.removeMessage", removeMessageRequest{Id: id}); err != nil {
		return fmt.Errorf("%s: %w", saveFailed, err)
	}
	return nil
}
