package sessiontest

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// This file holds the stub's answer for the fork mutation the chat calls
// when a message's Branch action runs: copying the conversation prefix up to
// a message into a brand-new topic (topic.forkTopic), with its failure, token
// and in-flight controls.

// forkControls holds the topic.forkTopic controls; Server.mu protects them
// and Server.applyForkControls reads them under it.
type forkControls struct {
	failForkTopic        int
	failForkTopicMessage string

	requireForkTopicToken string

	forkTopicGate chan struct{}

	// nextTopicId and nextMessageId number the topics and messages the forks
	// create.
	nextTopicId   int
	nextMessageId int
}

// applyForkControls sets serveTRPC's token, failure and gate rules for
// topic.forkTopic; it leaves every other procedure's untouched. The caller
// holds s.mu.
func (s *Server) applyForkControls(procedure string, require *string, fail *int, failMessage *string, gate *chan struct{}) {
	if procedure != "topic.forkTopic" {
		return
	}
	if s.fork == nil {
		s.fork = &forkControls{}
	}
	*require = s.fork.requireForkTopicToken
	*fail = s.fork.failForkTopic
	*failMessage = s.fork.failForkTopicMessage
	*gate = s.fork.forkTopicGate
}

// FailForkTopic makes topic.forkTopic answer status with a tRPC error
// message; status 0 makes it succeed again.
func (s *Server) FailForkTopic(status int, message string) {
	s.mu.Lock()
	if s.fork == nil {
		s.fork = &forkControls{}
	}
	s.fork.failForkTopic, s.fork.failForkTopicMessage = status, message
	s.mu.Unlock()
}

// RequireForkTopicToken makes topic.forkTopic answer 401 unless the request
// carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireForkTopicToken(token string) {
	s.mu.Lock()
	if s.fork == nil {
		s.fork = &forkControls{}
	}
	s.fork.requireForkTopicToken = token
	s.mu.Unlock()
}

// HoldForkTopic makes topic.forkTopic wait to answer until ReleaseForkTopic
// is called, so a test can see a branch request in flight.
func (s *Server) HoldForkTopic() {
	s.mu.Lock()
	if s.fork == nil {
		s.fork = &forkControls{}
	}
	s.fork.forkTopicGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseForkTopic lets a held topic.forkTopic answer through.
func (s *Server) ReleaseForkTopic() {
	s.mu.Lock()
	var gate chan struct{}
	if s.fork != nil {
		gate = s.fork.forkTopicGate
		s.fork.forkTopicGate = nil
	}
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// serveFork answers topic.forkTopic {id, messageId, newTitle?} (true when
// procedure is one): like the server, it copies the conversation prefix —
// the messages of the source topic up to and including messageId — into a
// brand-new topic with new message ids, answering the new topic's id as a
// bare superjson string. The source topic and its messages stay as they
// were.
func (s *Server) serveFork(w http.ResponseWriter, procedure string, input json.RawMessage) bool {
	if procedure != "topic.forkTopic" {
		return false
	}
	var in struct {
		Id        string  `json:"id"`
		MessageId string  `json:"messageId"`
		NewTitle  *string `json:"newTitle"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Id == "" || in.MessageId == "" {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST", "topic.forkTopic expects {id, messageId}", "topic.forkTopic")
		return true
	}
	s.mu.Lock()
	if s.fork == nil {
		s.fork = &forkControls{}
	}
	if s.messages == nil {
		s.messages = map[string][]Message{}
	}
	agentId, source, found := "", Topic{}, false
	for agent, topics := range s.topics {
		for _, topic := range topics {
			if topic.Id == in.Id {
				agentId, source, found = agent, topic, true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		s.mu.Unlock()
		writeTRPCError(w, http.StatusNotFound, "NOT_FOUND", "Topic with id "+in.Id+" not found", "topic.forkTopic")
		return true
	}
	sourceMessages := s.messages[in.Id]
	upTo := -1
	for i, message := range sourceMessages {
		if message.Id == in.MessageId {
			upTo = i
			break
		}
	}
	if upTo < 0 {
		s.mu.Unlock()
		writeTRPCError(w, http.StatusNotFound, "NOT_FOUND", "Message with id "+in.MessageId+" not found in topic "+in.Id, "topic.forkTopic")
		return true
	}
	s.fork.nextTopicId++
	newId := fmt.Sprintf("t-fork-%d", s.fork.nextTopicId)
	var title *string
	switch {
	case in.NewTitle != nil:
		value := *in.NewTitle
		title = &value
	case source.Title != nil:
		value := *source.Title
		title = &value
	}
	copied := make([]Message, 0, upTo+1)
	for _, message := range sourceMessages[:upTo+1] {
		s.fork.nextMessageId++
		duplicate := message
		duplicate.Id = fmt.Sprintf("m-fork-%d", s.fork.nextMessageId)
		if message.Content != nil {
			content := *message.Content
			duplicate.Content = &content
		}
		copied = append(copied, duplicate)
	}
	s.messages[newId] = copied
	topics := s.topics[agentId]
	// The server lists the newest conversation first.
	s.topics[agentId] = append([]Topic{{Id: newId, Title: title}}, append([]Topic(nil), topics...)...)
	s.mu.Unlock()
	writeSuperJSONResult(w, newId, nil)
	return true
}
