package sessiontest

import (
	"encoding/json"
	"net/http"
)

// This file holds the stub's answer for the model pin mutation the chat
// calls when a model is picked in a saved conversation:
// topic.updateTopicModel {id, model, provider}, with its failure, token and
// in-flight controls.

// modelControls holds the topic.updateTopicModel controls; Server.mu
// protects them and Server.applyModelControls reads them under it.
type modelControls struct {
	failUpdateTopicModel        int
	failUpdateTopicModelMessage string

	requireUpdateTopicModelToken string

	updateTopicModelGate chan struct{}
}

// applyModelControls sets serveTRPC's token, failure and gate rules for
// topic.updateTopicModel; it leaves every other procedure's untouched. The
// caller holds s.mu.
func (s *Server) applyModelControls(procedure string, require *string, fail *int, failMessage *string, gate *chan struct{}) {
	if procedure != "topic.updateTopicModel" {
		return
	}
	if s.model == nil {
		s.model = &modelControls{}
	}
	*require = s.model.requireUpdateTopicModelToken
	*fail = s.model.failUpdateTopicModel
	*failMessage = s.model.failUpdateTopicModelMessage
	*gate = s.model.updateTopicModelGate
}

// FailUpdateTopicModel makes topic.updateTopicModel answer status with a
// tRPC error message; status 0 makes it succeed again.
func (s *Server) FailUpdateTopicModel(status int, message string) {
	s.mu.Lock()
	if s.model == nil {
		s.model = &modelControls{}
	}
	s.model.failUpdateTopicModel, s.model.failUpdateTopicModelMessage = status, message
	s.mu.Unlock()
}

// RequireUpdateTopicModelToken makes topic.updateTopicModel answer 401
// unless the request carries Authorization: Bearer token; "" accepts any
// token again.
func (s *Server) RequireUpdateTopicModelToken(token string) {
	s.mu.Lock()
	if s.model == nil {
		s.model = &modelControls{}
	}
	s.model.requireUpdateTopicModelToken = token
	s.mu.Unlock()
}

// HoldUpdateTopicModel makes topic.updateTopicModel wait to answer until
// ReleaseUpdateTopicModel is called, so a test can see a model update in
// flight.
func (s *Server) HoldUpdateTopicModel() {
	s.mu.Lock()
	if s.model == nil {
		s.model = &modelControls{}
	}
	s.model.updateTopicModelGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseUpdateTopicModel lets a held topic.updateTopicModel answer through.
func (s *Server) ReleaseUpdateTopicModel() {
	s.mu.Lock()
	var gate chan struct{}
	if s.model != nil {
		gate = s.model.updateTopicModelGate
		s.model.updateTopicModelGate = nil
	}
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// serveUpdateTopicModel answers topic.updateTopicModel {id, model, provider}:
// it writes the pinned model and provider on the stored conversation and
// answers the updated row as a superjson array, as the server's
// updateTopicModel returns the rows it wrote. An id that matches no topic
// answers an empty array, as the server does for a row it may not write.
func (s *Server) serveUpdateTopicModel(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		Id       string  `json:"id"`
		Model    *string `json:"model"`
		Provider *string `json:"provider"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Id == "" ||
		in.Model == nil || *in.Model == "" || in.Provider == nil || *in.Provider == "" {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST",
			"topic.updateTopicModel expects {id, model, provider}", "topic.updateTopicModel")
		return
	}
	s.mu.Lock()
	updated := Topic{}
	found := false
	for agentId, topics := range s.topics {
		for i := range topics {
			if topics[i].Id != in.Id {
				continue
			}
			model, provider := *in.Model, *in.Provider
			topics[i].Model = &model
			topics[i].Provider = &provider
			updated = topics[i]
			found = true
		}
		s.topics[agentId] = topics
	}
	s.mu.Unlock()
	if !found {
		writeSuperJSONResult(w, []any{}, nil)
		return
	}
	title := any(nil)
	if updated.Title != nil {
		title = *updated.Title
	}
	writeSuperJSONResult(w, []map[string]any{{
		"id":        updated.Id,
		"title":     title,
		"favorite":  updated.Favorite,
		"model":     strValue(updated.Model),
		"provider":  strValue(updated.Provider),
		"updatedAt": stamp,
	}}, map[string][]string{"0.updatedAt": {"Date"}})
}
