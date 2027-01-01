package sessiontest

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// This file holds the stub's answers for the conversations list: reading it
// with topic.getTopics (paged, with each conversation's favorite flag) and
// the two topic mutations it calls: updating — renaming (topic.updateTopic
// {title}) and pinning (topic.updateTopic {favorite}) — and deleting
// (topic.removeTopic), with their failure, token and in-flight controls.

// strValue returns the string p points at, or nil when p is nil: a
// conversation row's optional text field as the server sends it.
func strValue(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

// serveTopics answers topic.getTopics for agentId: the page of pageSize
// conversations at the 0-based page index current, as {items, total}, where
// total counts all the agent's conversations and each item carries its
// favorite flag, its pinned model and provider and its trigger. A pageSize
// of 0 or less answers every conversation.
func (s *Server) serveTopics(w http.ResponseWriter, agentId string, current, pageSize int) {
	s.mu.Lock()
	all := append([]Topic(nil), s.topics[agentId]...)
	s.mu.Unlock()
	total := len(all)
	if current < 0 {
		current = 0
	}
	if pageSize <= 0 {
		pageSize = total
	}
	start := current * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	page := all[start:end]
	items := make([]map[string]any, 0, len(page))
	values := map[string][]string{}
	for i, topic := range page {
		items = append(items, topicJSON(topic))
		values[fmt.Sprintf("items.%d.createdAt", i)] = []string{"Date"}
		values[fmt.Sprintf("items.%d.updatedAt", i)] = []string{"Date"}
	}
	writeSuperJSONResult(w, map[string]any{"items": items, "total": total}, values)
}

// topicJSON is one conversation as topic.getTopics and topic.searchTopics
// send it: its id, title, favorite flag, pinned model and provider, trigger
// and timestamps. An empty title, model, provider or trigger is null.
func topicJSON(topic Topic) map[string]any {
	title := any(nil)
	if topic.Title != nil {
		title = *topic.Title
	}
	trigger := any(nil)
	if topic.Trigger != "" {
		trigger = topic.Trigger
	}
	updatedAt := stamp
	if topic.UpdatedAt != "" {
		updatedAt = topic.UpdatedAt
	}
	row := map[string]any{
		"id":        topic.Id,
		"title":     title,
		"favorite":  topic.Favorite,
		"model":     strValue(topic.Model),
		"provider":  strValue(topic.Provider),
		"trigger":   trigger,
		"createdAt": stamp,
		"updatedAt": updatedAt,
	}
	if topic.ReasoningEffort != "" {
		row["metadata"] = map[string]any{
			"reasoningConfig": map[string]any{"reasoningEffort": topic.ReasoningEffort},
		}
	}
	return row
}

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
// agentId, as currently stored by the stub: after topic.updateTopic,
// topic.updateTopicModel and topic.removeTopic the list reflects the
// mutations, favourites first after a pin or unpin.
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
		if topic.Model != nil {
			model := *topic.Model
			topic.Model = &model
		}
		if topic.Provider != nil {
			provider := *topic.Provider
			topic.Provider = &provider
		}
		out[i] = topic
	}
	return out
}

// serveUpdateTopic answers topic.updateTopic {id, value: {title}} and
// {id, value: {favorite}}: it writes the fields the value carries on the
// stored conversation and answers the updated row as a superjson array, as
// the server's update returns the rows it wrote. A favorite change reorders
// the stored list so favourites stay first, as the server's list does. An
// id that matches no topic answers an empty array, as the server does for a
// row it may not write.
func (s *Server) serveUpdateTopic(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		Id    string `json:"id"`
		Value struct {
			Favorite *bool   `json:"favorite"`
			Title    *string `json:"title"`
		} `json:"value"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Id == "" ||
		(in.Value.Title == nil && in.Value.Favorite == nil) {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST",
			"topic.updateTopic expects {id, value: {title}} or {id, value: {favorite}}", "topic.updateTopic")
		return
	}
	s.mu.Lock()
	updated := Topic{}
	found := false
	for agentId, topics := range s.topics {
		changed := false
		for i := range topics {
			if topics[i].Id != in.Id {
				continue
			}
			if in.Value.Title != nil {
				title := *in.Value.Title
				topics[i].Title = &title
			}
			if in.Value.Favorite != nil {
				topics[i].Favorite = *in.Value.Favorite
			}
			updated = topics[i]
			found, changed = true, true
		}
		if changed {
			s.topics[agentId] = favoritesFirst(topics)
		}
	}
	if in.Value.Title != nil {
		s.updateRecentTopicTitleLocked(in.Id, *in.Value.Title)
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

// favoritesFirst returns topics with the favourites ahead of the rest,
// keeping the relative order of each group, as the server's conversation
// list orders them.
func favoritesFirst(topics []Topic) []Topic {
	out := make([]Topic, 0, len(topics))
	for _, topic := range topics {
		if topic.Favorite {
			out = append(out, topic)
		}
	}
	for _, topic := range topics {
		if !topic.Favorite {
			out = append(out, topic)
		}
	}
	return out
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
	s.removeRecentTopicLocked(in.Id)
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
