package sessiontest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// This file holds the stub's answer for the topic search the Conversations
// column runs when its search field submits: topic.searchTopics
// {agentId, keywords}, answered with the agent's conversations whose title
// holds the keyword, with its failure, token and in-flight controls.

// TopicSearch is the input of one topic.searchTopics request: the agent
// whose conversations were searched and the keyword.
type TopicSearch struct {
	AgentId  string
	Keywords string
}

// searchControls holds the topic.searchTopics query's controls; Server.mu
// protects them and Server.applySearchControls reads them under it.
type searchControls struct {
	failSearchTopics        int
	failSearchTopicsMessage string

	requireSearchTopicsToken string

	searchTopicsGate chan struct{}

	// last is the input of the last topic.searchTopics request received,
	// recorded by applySearchControls; searched reports whether one arrived.
	last     TopicSearch
	searched bool
}

// applySearchControls records the input of a topic.searchTopics request and
// sets serveTRPC's token, failure and gate rules for it; it leaves every
// other procedure's untouched. The caller holds s.mu.
func (s *Server) applySearchControls(procedure string, input json.RawMessage, require *string, fail *int, failMessage *string, gate *chan struct{}) {
	if procedure != "topic.searchTopics" {
		return
	}
	if s.search == nil {
		s.search = &searchControls{}
	}
	var in struct {
		AgentId  string `json:"agentId"`
		Keywords string `json:"keywords"`
	}
	_ = json.Unmarshal(input, &in)
	s.search.last = TopicSearch{AgentId: in.AgentId, Keywords: in.Keywords}
	s.search.searched = true
	*require = s.search.requireSearchTopicsToken
	*fail = s.search.failSearchTopics
	*failMessage = s.search.failSearchTopicsMessage
	*gate = s.search.searchTopicsGate
}

// FailSearchTopics makes topic.searchTopics answer status with a tRPC error
// message; status 0 makes it succeed again.
func (s *Server) FailSearchTopics(status int, message string) {
	s.mu.Lock()
	if s.search == nil {
		s.search = &searchControls{}
	}
	s.search.failSearchTopics, s.search.failSearchTopicsMessage = status, message
	s.mu.Unlock()
}

// RequireSearchTopicsToken makes topic.searchTopics answer 401 unless the
// request carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireSearchTopicsToken(token string) {
	s.mu.Lock()
	if s.search == nil {
		s.search = &searchControls{}
	}
	s.search.requireSearchTopicsToken = token
	s.mu.Unlock()
}

// HoldSearchTopics makes topic.searchTopics wait to answer until
// ReleaseSearchTopics is called, so a test can see a search in flight.
func (s *Server) HoldSearchTopics() {
	s.mu.Lock()
	if s.search == nil {
		s.search = &searchControls{}
	}
	s.search.searchTopicsGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseSearchTopics lets a held topic.searchTopics answer through.
func (s *Server) ReleaseSearchTopics() {
	s.mu.Lock()
	var gate chan struct{}
	if s.search != nil {
		gate = s.search.searchTopicsGate
		s.search.searchTopicsGate = nil
	}
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// LastTopicSearch returns the input of the last topic.searchTopics request
// the stub received — the agent's id and the keywords — and whether it
// received one.
func (s *Server) LastTopicSearch() (TopicSearch, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.search == nil || !s.search.searched {
		return TopicSearch{}, false
	}
	return s.search.last, true
}

// serveSearch answers topic.searchTopics when procedure is one, reporting
// true; other procedures are left to the caller. Its input is
// {agentId, keywords}.
func (s *Server) serveSearch(w http.ResponseWriter, procedure string, input json.RawMessage) bool {
	if procedure != "topic.searchTopics" {
		return false
	}
	var in struct {
		AgentId  string `json:"agentId"`
		Keywords string `json:"keywords"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST",
			"topic.searchTopics expects {agentId, keywords}", "topic.searchTopics")
		return true
	}
	s.serveSearchTopics(w, in.AgentId, in.Keywords)
	return true
}

// serveSearchTopics answers topic.searchTopics {agentId, keywords} with the
// stored conversations of agentId whose title holds keywords,
// case-insensitively, in stored order, as a superjson array shaped like
// topic.getTopics rows. An empty keyword matches nothing.
func (s *Server) serveSearchTopics(w http.ResponseWriter, agentId, keywords string) {
	s.mu.Lock()
	all := append([]Topic(nil), s.topics[agentId]...)
	s.mu.Unlock()
	keyword := strings.ToLower(strings.TrimSpace(keywords))
	items := make([]map[string]any, 0)
	values := map[string][]string{}
	for _, topic := range all {
		if keyword == "" || topic.Title == nil || !strings.Contains(strings.ToLower(*topic.Title), keyword) {
			continue
		}
		i := len(items)
		items = append(items, topicJSON(topic))
		values[fmt.Sprintf("%d.createdAt", i)] = []string{"Date"}
		values[fmt.Sprintf("%d.updatedAt", i)] = []string{"Date"}
	}
	writeSuperJSONResult(w, items, values)
}
