package sessiontest

import (
	"encoding/json"
	"net/http"
)

// This file holds the stub's answer for the message-clearing mutation the
// composer's Clear action calls when its confirmation is acknowledged
// (message.removeMessagesByAssistant), with its failure, token and in-flight
// controls.

// clearControls holds the message.removeMessagesByAssistant controls;
// Server.mu protects them and Server.applyClearControls reads them under it.
type clearControls struct {
	failRemoveMessagesByAssistant        int
	failRemoveMessagesByAssistantMessage string

	requireRemoveMessagesByAssistantToken string

	removeMessagesByAssistantGate chan struct{}
}

// applyClearControls sets serveTRPC's token, failure and gate rules for
// message.removeMessagesByAssistant; it leaves every other procedure's
// untouched. The caller holds s.mu.
func (s *Server) applyClearControls(procedure string, require *string, fail *int, failMessage *string, gate *chan struct{}) {
	if procedure != "message.removeMessagesByAssistant" {
		return
	}
	if s.clear == nil {
		s.clear = &clearControls{}
	}
	*require = s.clear.requireRemoveMessagesByAssistantToken
	*fail = s.clear.failRemoveMessagesByAssistant
	*failMessage = s.clear.failRemoveMessagesByAssistantMessage
	*gate = s.clear.removeMessagesByAssistantGate
}

// FailRemoveMessagesByAssistant makes message.removeMessagesByAssistant
// answer status with a tRPC error message; status 0 makes it succeed again.
func (s *Server) FailRemoveMessagesByAssistant(status int, message string) {
	s.mu.Lock()
	if s.clear == nil {
		s.clear = &clearControls{}
	}
	s.clear.failRemoveMessagesByAssistant, s.clear.failRemoveMessagesByAssistantMessage = status, message
	s.mu.Unlock()
}

// RequireRemoveMessagesByAssistantToken makes message.removeMessagesByAssistant
// answer 401 unless the request carries Authorization: Bearer token; ""
// accepts any token again.
func (s *Server) RequireRemoveMessagesByAssistantToken(token string) {
	s.mu.Lock()
	if s.clear == nil {
		s.clear = &clearControls{}
	}
	s.clear.requireRemoveMessagesByAssistantToken = token
	s.mu.Unlock()
}

// HoldRemoveMessagesByAssistant makes message.removeMessagesByAssistant wait
// to answer until ReleaseRemoveMessagesByAssistant is called, so a test can
// see a clear in flight.
func (s *Server) HoldRemoveMessagesByAssistant() {
	s.mu.Lock()
	if s.clear == nil {
		s.clear = &clearControls{}
	}
	s.clear.removeMessagesByAssistantGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseRemoveMessagesByAssistant lets a held message.removeMessagesByAssistant
// answer through.
func (s *Server) ReleaseRemoveMessagesByAssistant() {
	s.mu.Lock()
	var gate chan struct{}
	if s.clear != nil {
		gate = s.clear.removeMessagesByAssistantGate
		s.clear.removeMessagesByAssistantGate = nil
	}
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// serveRemoveMessagesByAssistant answers message.removeMessagesByAssistant
// {agentId, topicId?} (true when procedure is it): with a topicId it drops
// that conversation's seeded messages, and without one it drops every seeded
// conversation of the agent — the messages message.getMessages answers for
// the agent's topics. It answers {success: true}, as the server's mutation
// answers.
func (s *Server) serveRemoveMessagesByAssistant(w http.ResponseWriter, procedure string, input json.RawMessage) bool {
	if procedure != "message.removeMessagesByAssistant" {
		return false
	}
	var in struct {
		AgentId string  `json:"agentId"`
		TopicId *string `json:"topicId"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.AgentId == "" {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST",
			"message.removeMessagesByAssistant expects {agentId, topicId?}", "message.removeMessagesByAssistant")
		return true
	}
	s.mu.Lock()
	if in.TopicId != nil && *in.TopicId != "" {
		delete(s.messages, *in.TopicId)
	} else {
		for _, topic := range s.topics[in.AgentId] {
			delete(s.messages, topic.Id)
		}
	}
	s.mu.Unlock()
	writeSuperJSONResult(w, map[string]any{"success": true}, nil)
	return true
}
