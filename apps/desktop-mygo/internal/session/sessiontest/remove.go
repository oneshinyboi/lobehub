package sessiontest

import (
	"encoding/json"
	"net/http"
)

// This file holds the stub's answer for the message removal mutation the
// chat calls when a saved message is deleted or edited away
// (message.removeMessage), with its failure, token and in-flight controls.

// removeControls holds the message.removeMessage controls; Server.mu
// protects them and Server.applyRemoveControls reads them under it.
type removeControls struct {
	failRemoveMessage        int
	failRemoveMessageMessage string

	requireRemoveMessageToken string

	removeMessageGate chan struct{}
}

// applyRemoveControls sets serveTRPC's token, failure and gate rules for
// message.removeMessage; it leaves every other procedure's untouched. The
// caller holds s.mu.
func (s *Server) applyRemoveControls(procedure string, require *string, fail *int, failMessage *string, gate *chan struct{}) {
	if procedure != "message.removeMessage" {
		return
	}
	if s.remove == nil {
		s.remove = &removeControls{}
	}
	*require = s.remove.requireRemoveMessageToken
	*fail = s.remove.failRemoveMessage
	*failMessage = s.remove.failRemoveMessageMessage
	*gate = s.remove.removeMessageGate
}

// FailRemoveMessage makes message.removeMessage answer status with a tRPC
// error message; status 0 makes it succeed again.
func (s *Server) FailRemoveMessage(status int, message string) {
	s.mu.Lock()
	if s.remove == nil {
		s.remove = &removeControls{}
	}
	s.remove.failRemoveMessage, s.remove.failRemoveMessageMessage = status, message
	s.mu.Unlock()
}

// RequireRemoveMessageToken makes message.removeMessage answer 401 unless
// the request carries Authorization: Bearer token; "" accepts any token
// again.
func (s *Server) RequireRemoveMessageToken(token string) {
	s.mu.Lock()
	if s.remove == nil {
		s.remove = &removeControls{}
	}
	s.remove.requireRemoveMessageToken = token
	s.mu.Unlock()
}

// HoldRemoveMessage makes message.removeMessage wait to answer until
// ReleaseRemoveMessage is called, so a test can see a removal in flight.
func (s *Server) HoldRemoveMessage() {
	s.mu.Lock()
	if s.remove == nil {
		s.remove = &removeControls{}
	}
	s.remove.removeMessageGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseRemoveMessage lets a held message.removeMessage answer through.
func (s *Server) ReleaseRemoveMessage() {
	s.mu.Lock()
	var gate chan struct{}
	if s.remove != nil {
		gate = s.remove.removeMessageGate
		s.remove.removeMessageGate = nil
	}
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// Messages returns the messages message.getMessages answers with for
// topicId, as currently stored by the stub: after message.createMessage a
// message is in the list and after message.removeMessage it is gone.
func (s *Server) Messages(topicId string) []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.messages[topicId]
	out := make([]Message, len(list))
	for i, message := range list {
		if message.Content != nil {
			content := *message.Content
			message.Content = &content
		}
		out[i] = message
	}
	return out
}

// serveRemove answers message.removeMessage {id} (true when procedure is
// one): it takes the message with that id out of the stored message list and
// answers {success: true}, as the server's mutation answers.
func (s *Server) serveRemove(w http.ResponseWriter, procedure string, input json.RawMessage) bool {
	if procedure != "message.removeMessage" {
		return false
	}
	var in struct {
		Id string `json:"id"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Id == "" {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST", "message.removeMessage expects {id}", "message.removeMessage")
		return true
	}
	s.mu.Lock()
	for topicId, messages := range s.messages {
		kept := make([]Message, 0, len(messages))
		for _, message := range messages {
			if message.Id != in.Id {
				kept = append(kept, message)
			}
		}
		s.messages[topicId] = kept
	}
	s.mu.Unlock()
	writeSuperJSONResult(w, map[string]any{"success": true}, nil)
	return true
}
