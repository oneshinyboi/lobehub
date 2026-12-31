package sessiontest

import (
	"encoding/json"
	"net/http"
)

// This file holds the stub's answers for the two topic mutations the
// conversation list calls: renaming (topic.updateTopic) and deleting
// (topic.removeTopic), with their failure, token and in-flight controls.

// FailUpdateTopic makes topic.updateTopic answer status with a tRPC error
// message; status 0 makes it succeed again.
func (s *Server) FailUpdateTopic(status int, message string) {
	s.mu.Lock()
	s.failUpdateTopic, s.failUpdateTopicMessage = status, message
	s.mu.Unlock()
}

// FailRemoveTopic makes topic.removeTopic answer status with a tRPC error
// message; status 0 makes it succeed again.
func (s *Server) FailRemoveTopic(status int, message string) {
	s.mu.Lock()
	s.failRemoveTopic, s.failRemoveTopicMessage = status, message
	s.mu.Unlock()
}

// RequireUpdateTopicToken makes topic.updateTopic answer 401 unless the
// request carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireUpdateTopicToken(token string) {
	s.mu.Lock()
	s.requireUpdateTopicToken = token
	s.mu.Unlock()
}

// RequireRemoveTopicToken makes topic.removeTopic answer 401 unless the
// request carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireRemoveTopicToken(token string) {
	s.mu.Lock()
	s.requireRemoveTopicToken = token
	s.mu.Unlock()
}

// HoldUpdateTopic makes topic.updateTopic wait to answer until
// ReleaseUpdateTopic is called, so a test can see a rename in flight.
func (s *Server) HoldUpdateTopic() {
	s.mu.Lock()
	s.updateTopicGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseUpdateTopic lets a held topic.updateTopic answer through.
func (s *Server) ReleaseUpdateTopic() {
	s.mu.Lock()
	gate := s.updateTopicGate
	s.updateTopicGate = nil
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// HoldRemoveTopic makes topic.removeTopic wait to answer until
// ReleaseRemoveTopic is called, so a test can see a delete in flight.
func (s *Server) HoldRemoveTopic() {
	s.mu.Lock()
	s.removeTopicGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseRemoveTopic lets a held topic.removeTopic answer through.
func (s *Server) ReleaseRemoveTopic() {
	s.mu.Lock()
	gate := s.removeTopicGate
	s.removeTopicGate = nil
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// Topics returns the conversations topic.getTopics answers with for
// agentId, as currently stored by the stub: after topic.updateTopic and
// topic.removeTopic the list reflects the mutations.
func (s *Server) Topics(agentId string) []Topic {
	s.mu.Lock()
	defer s.mu.Unlock()
	topics := s.topics[agentId]
	out := make([]Topic, len(topics))
	for i, topic := range topics {
		if topic.Title != nil {
			title := *topic.Title
			topic.Title = &title
		}
		out[i] = topic
	}
	return out
}

// serveUpdateTopic answers topic.updateTopic {id, value: {title}}: it sets
// the topic's title in the stored conversation list and answers the updated
// rows as a superjson array, as the server's update returns the rows it
// wrote. An id that matches no topic answers an empty array, as the server
// does for a row it may not write.
func (s *Server) serveUpdateTopic(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		Id    string `json:"id"`
		Value struct {
			Title *string `json:"title"`
		} `json:"value"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Id == "" || in.Value.Title == nil {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST", "topic.updateTopic expects {id, value: {title}}", "topic.updateTopic")
		return
	}
	title := *in.Value.Title
	s.mu.Lock()
	found := false
	for agentId, topics := range s.topics {
		for i := range topics {
			if topics[i].Id == in.Id {
				topics[i].Title = &title
				s.topics[agentId] = topics
				found = true
			}
		}
	}
	s.mu.Unlock()
	if !found {
		writeSuperJSONResult(w, []any{}, nil)
		return
	}
	writeSuperJSONResult(w, []map[string]any{{
		"id":        in.Id,
		"title":     title,
		"updatedAt": stamp,
	}}, map[string][]string{"0.updatedAt": {"Date"}})
}

// serveRemoveTopic answers topic.removeTopic {id}: it takes the topic out of
// the stored conversation list and answers superjson undefined, as the
// server's removeTopic returns nothing.
func (s *Server) serveRemoveTopic(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		Id          string `json:"id"`
		RemoveFiles *bool  `json:"removeFiles"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Id == "" {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST", "topic.removeTopic expects {id}", "topic.removeTopic")
		return
	}
	s.mu.Lock()
	for agentId, topics := range s.topics {
		kept := make([]Topic, 0, len(topics))
		for _, topic := range topics {
			if topic.Id != in.Id {
				kept = append(kept, topic)
			}
		}
		s.topics[agentId] = kept
	}
	s.mu.Unlock()
	writeSuperJSONUndefined(w)
}

// writeSuperJSONUndefined answers a tRPC mutation result of undefined — what
// a procedure that returns nothing sends: superjson's null payload with the
// undefined annotation.
func writeSuperJSONUndefined(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{"data": map[string]any{
			"json": nil,
			"meta": map[string]any{"values": []string{"undefined"}, "v": 1},
		}},
	})
}
