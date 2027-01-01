package sessiontest

import (
	"encoding/json"
	"net/http"
)

// This file holds the stub's answers for the reasoning-effort mutations the
// chat calls when an effort is picked: the saved conversation's pin
// (topic.updateTopicMetadata {id, metadata: {reasoningConfig:
// {reasoningEffort}}}) and the agent's default (agent.updateAgentConfig
// {agentId, value: {chatConfig: {reasoningEffort}}}), with their failure
// controls.

// effortControls holds the two mutations' failure controls; Server.mu
// protects them and Server.applyEffortControls reads them under it.
type effortControls struct {
	failUpdateTopicMetadata        int
	failUpdateTopicMetadataMessage string
	failUpdateAgentConfig          int
	failUpdateAgentConfigMessage   string
}

// applyEffortControls sets serveTRPC's failure rule for the two
// reasoning-effort mutations; it leaves every other procedure's untouched.
// The caller holds s.mu.
func (s *Server) applyEffortControls(procedure string, fail *int, failMessage *string) {
	if s.effort == nil {
		return
	}
	switch procedure {
	case "topic.updateTopicMetadata":
		*fail, *failMessage = s.effort.failUpdateTopicMetadata, s.effort.failUpdateTopicMetadataMessage
	case "agent.updateAgentConfig":
		*fail, *failMessage = s.effort.failUpdateAgentConfig, s.effort.failUpdateAgentConfigMessage
	}
}

// FailUpdateTopicMetadata makes topic.updateTopicMetadata answer status with
// a tRPC error message; status 0 makes it succeed again.
func (s *Server) FailUpdateTopicMetadata(status int, message string) {
	s.mu.Lock()
	if s.effort == nil {
		s.effort = &effortControls{}
	}
	s.effort.failUpdateTopicMetadata, s.effort.failUpdateTopicMetadataMessage = status, message
	s.mu.Unlock()
}

// FailUpdateAgentConfig makes agent.updateAgentConfig answer status with a
// tRPC error message; status 0 makes it succeed again.
func (s *Server) FailUpdateAgentConfig(status int, message string) {
	s.mu.Lock()
	if s.effort == nil {
		s.effort = &effortControls{}
	}
	s.effort.failUpdateAgentConfig, s.effort.failUpdateAgentConfigMessage = status, message
	s.mu.Unlock()
}

// agentJSON is one agent as GET /api/v1/agents and agent.updateAgentConfig
// send it: its id, title, description, avatar, model, provider, systemRole
// and, when set, its chatConfig.
func agentJSON(a Agent) map[string]any {
	item := map[string]any{
		"id":        a.Id,
		"createdAt": stamp,
		"updatedAt": stamp,
		"personal":  false,
		"plugins":   []any{},
		"title":     nil,
	}
	if a.Title != nil {
		item["title"] = *a.Title
	}
	if a.Description != nil {
		item["description"] = *a.Description
	}
	if a.Avatar != nil {
		item["avatar"] = *a.Avatar
	}
	if a.Model != nil {
		item["model"] = *a.Model
	}
	if a.Provider != nil {
		item["provider"] = *a.Provider
	}
	if a.SystemRole != nil {
		item["systemRole"] = *a.SystemRole
	}
	if a.ChatConfig != nil {
		item["chatConfig"] = a.ChatConfig
	}
	return item
}

// Agents returns the agents the agent list answers with, as currently stored
// by the stub: after agent.updateAgentConfig the list reflects the updated
// chatConfig.
func (s *Server) Agents() []Agent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Agent, len(s.agents))
	for i, a := range s.agents {
		a.ChatConfig = cloneMap(a.ChatConfig)
		out[i] = a
	}
	return out
}

// cloneMap copies a chatConfig map, nil for nil.
func cloneMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// serveUpdateTopicMetadata answers topic.updateTopicMetadata {id, metadata}:
// it writes the metadata's reasoning effort on the stored conversation and
// answers the updated row as a superjson array, as the server's
// updateTopicMetadata returns the rows it wrote. An id that matches no
// conversation answers an empty array.
func (s *Server) serveUpdateTopicMetadata(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		Id       string `json:"id"`
		Metadata struct {
			ReasoningConfig *struct {
				ReasoningEffort string `json:"reasoningEffort"`
			} `json:"reasoningConfig"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Id == "" ||
		in.Metadata.ReasoningConfig == nil || in.Metadata.ReasoningConfig.ReasoningEffort == "" {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST",
			"topic.updateTopicMetadata expects {id, metadata: {reasoningConfig: {reasoningEffort}}}",
			"topic.updateTopicMetadata")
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
			topics[i].ReasoningEffort = in.Metadata.ReasoningConfig.ReasoningEffort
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
	row := topicJSON(updated)
	writeSuperJSONResult(w, []map[string]any{row}, map[string][]string{"0.updatedAt": {"Date"}})
}

// serveUpdateAgentConfig answers agent.updateAgentConfig {agentId, value}:
// it merges the value's chatConfig into the stored agent's chatConfig and
// answers {agent, success: true}, as the server's updateAgentConfig does. An
// agentId that matches no agent answers NOT_FOUND.
func (s *Server) serveUpdateAgentConfig(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		AgentId string `json:"agentId"`
		Value   struct {
			ChatConfig map[string]any `json:"chatConfig"`
		} `json:"value"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.AgentId == "" {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST",
			"agent.updateAgentConfig expects {agentId, value}", "agent.updateAgentConfig")
		return
	}
	s.mu.Lock()
	found := false
	var updated Agent
	for i := range s.agents {
		if s.agents[i].Id != in.AgentId {
			continue
		}
		if s.agents[i].ChatConfig == nil {
			s.agents[i].ChatConfig = map[string]any{}
		}
		for k, v := range in.Value.ChatConfig {
			s.agents[i].ChatConfig[k] = v
		}
		updated = s.agents[i]
		found = true
	}
	s.mu.Unlock()
	if !found {
		writeTRPCError(w, http.StatusNotFound, "NOT_FOUND", "Agent not found", "agent.updateAgentConfig")
		return
	}
	writeSuperJSONResult(w, map[string]any{
		"agent":   agentJSON(updated),
		"success": true,
	}, nil)
}
