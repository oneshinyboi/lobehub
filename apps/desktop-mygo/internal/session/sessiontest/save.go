package sessiontest

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// This file holds the stub's answers for the save mutations a new chat calls:
// creating its conversation (topic.createTopic) and saving a message of it
// (message.createMessage), with their failure, token and in-flight controls.

// saveControls holds the save mutations' failure, token and in-flight
// controls; Server.applySaveControls reads them under Server.mu.
type saveControls struct {
	failCreateTopic          int
	failCreateTopicMessage   string
	failCreateMessage        int
	failCreateMessageMessage string

	requireCreateTopicToken   string
	requireCreateMessageToken string

	createTopicGate   chan struct{}
	createMessageGate chan struct{}

	// nextTopicId and nextMessageId number the conversations and messages the
	// save mutations create.
	nextTopicId   int
	nextMessageId int
}

// applySaveControls sets serveTRPC's token, failure and gate rules for a save
// mutation; it leaves every other procedure's untouched. The caller holds
// s.mu.
func (s *Server) applySaveControls(procedure string, require *string, fail *int, failMessage *string, gate *chan struct{}) {
	if s.save == nil {
		s.save = &saveControls{}
	}
	switch procedure {
	case "topic.createTopic":
		*require, *fail, *failMessage, *gate = s.save.requireCreateTopicToken, s.save.failCreateTopic, s.save.failCreateTopicMessage, s.save.createTopicGate
	case "message.createMessage":
		*require, *fail, *failMessage, *gate = s.save.requireCreateMessageToken, s.save.failCreateMessage, s.save.failCreateMessageMessage, s.save.createMessageGate
	}
}

// FailCreateTopic makes topic.createTopic answer status with a tRPC error
// message; status 0 makes it succeed again.
func (s *Server) FailCreateTopic(status int, message string) {
	s.mu.Lock()
	if s.save == nil {
		s.save = &saveControls{}
	}
	s.save.failCreateTopic, s.save.failCreateTopicMessage = status, message
	s.mu.Unlock()
}

// FailCreateMessage makes message.createMessage answer status with a tRPC
// error message; status 0 makes it succeed again.
func (s *Server) FailCreateMessage(status int, message string) {
	s.mu.Lock()
	if s.save == nil {
		s.save = &saveControls{}
	}
	s.save.failCreateMessage, s.save.failCreateMessageMessage = status, message
	s.mu.Unlock()
}

// RequireCreateTopicToken makes topic.createTopic answer 401 unless the
// request carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireCreateTopicToken(token string) {
	s.mu.Lock()
	if s.save == nil {
		s.save = &saveControls{}
	}
	s.save.requireCreateTopicToken = token
	s.mu.Unlock()
}

// RequireCreateMessageToken makes message.createMessage answer 401 unless the
// request carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireCreateMessageToken(token string) {
	s.mu.Lock()
	if s.save == nil {
		s.save = &saveControls{}
	}
	s.save.requireCreateMessageToken = token
	s.mu.Unlock()
}

// HoldCreateTopic makes topic.createTopic wait to answer until
// ReleaseCreateTopic is called, so a test can see a conversation being
// created.
func (s *Server) HoldCreateTopic() {
	s.mu.Lock()
	if s.save == nil {
		s.save = &saveControls{}
	}
	s.save.createTopicGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseCreateTopic lets a held topic.createTopic answer through.
func (s *Server) ReleaseCreateTopic() {
	s.mu.Lock()
	var gate chan struct{}
	if s.save != nil {
		gate = s.save.createTopicGate
		s.save.createTopicGate = nil
	}
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// HoldCreateMessage makes message.createMessage wait to answer until
// ReleaseCreateMessage is called, so a test can see a message being saved.
func (s *Server) HoldCreateMessage() {
	s.mu.Lock()
	if s.save == nil {
		s.save = &saveControls{}
	}
	s.save.createMessageGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseCreateMessage lets a held message.createMessage answer through.
func (s *Server) ReleaseCreateMessage() {
	s.mu.Lock()
	var gate chan struct{}
	if s.save != nil {
		gate = s.save.createMessageGate
		s.save.createMessageGate = nil
	}
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// serveSave answers a save mutation: topic.createTopic or message.createMessage
// (true when procedure is one of them).
func (s *Server) serveSave(w http.ResponseWriter, procedure string, input json.RawMessage) bool {
	switch procedure {
	case "topic.createTopic":
		s.serveCreateTopic(w, input)
		return true
	case "message.createMessage":
		s.serveCreateMessage(w, input)
		return true
	}
	return false
}

// serveCreateTopic answers topic.createTopic {title, agentId, model,
// provider}: it stores a new conversation for the agent — first in the list
// topic.getTopics answers with, pinned to the model and provider it was
// created for — and answers the new id as a superjson string, as the server
// answers the created topic's id.
func (s *Server) serveCreateTopic(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		Title    string `json:"title"`
		AgentId  string `json:"agentId"`
		Model    string `json:"model"`
		Provider string `json:"provider"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Title == "" {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST", "topic.createTopic expects {title, agentId}", "topic.createTopic")
		return
	}
	s.mu.Lock()
	if s.save == nil {
		s.save = &saveControls{}
	}
	if s.topics == nil {
		s.topics = map[string][]Topic{}
	}
	if s.messages == nil {
		s.messages = map[string][]Message{}
	}
	s.save.nextTopicId++
	id := fmt.Sprintf("t-new-%d", s.save.nextTopicId)
	title := in.Title
	topic := Topic{Id: id, Title: &title}
	if in.Model != "" {
		model := in.Model
		topic.Model = &model
	}
	if in.Provider != "" {
		provider := in.Provider
		topic.Provider = &provider
	}
	s.topics[in.AgentId] = append([]Topic{topic}, s.topics[in.AgentId]...)
	s.messages[id] = nil
	s.mu.Unlock()
	writeSuperJSONResult(w, id, nil)
}

// serveCreateMessage answers message.createMessage {id, role, content,
// agentId, topicId, model, provider, files}: it stores the message in its
// topic's message list — which message.getMessages later answers with —
// under the client-supplied id (or a fresh m-new-N when none was sent), with
// the ids of the files it carries, and answers the created message.
func (s *Server) serveCreateMessage(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		Id       string   `json:"id"`
		Role     string   `json:"role"`
		Content  *string  `json:"content"`
		AgentId  string   `json:"agentId"`
		TopicId  string   `json:"topicId"`
		Model    string   `json:"model"`
		Provider string   `json:"provider"`
		Files    []string `json:"files"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Role == "" || in.Content == nil || in.TopicId == "" {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST", "message.createMessage expects {role, content, topicId}", "message.createMessage")
		return
	}
	s.mu.Lock()
	if s.save == nil {
		s.save = &saveControls{}
	}
	if s.messages == nil {
		s.messages = map[string][]Message{}
	}
	s.save.nextMessageId++
	id := in.Id
	if id == "" {
		id = fmt.Sprintf("m-new-%d", s.save.nextMessageId)
	}
	content := *in.Content
	s.messages[in.TopicId] = append(s.messages[in.TopicId], Message{Id: id, Role: in.Role, Content: &content, Files: append([]string(nil), in.Files...)})
	s.mu.Unlock()
	created := map[string]any{
		"id":       id,
		"role":     in.Role,
		"content":  content,
		"topicId":  in.TopicId,
		"agentId":  in.AgentId,
		"model":    in.Model,
		"provider": in.Provider,
	}
	if len(in.Files) > 0 {
		created["files"] = append([]string(nil), in.Files...)
	}
	writeSuperJSONResult(w, created, nil)
}
