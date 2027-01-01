package sessiontest

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// serveTRPC answers the lambda tRPC procedures the app calls: the agent's
// conversations (topic.getTopics), a keyword search of them
// (topic.searchTopics), a topic's messages (message.getMessages), the saved
// credentials the composer's Vault submenu lists
// (market.creds.listForContext), the sidebar Recents' rows and row writes
// (recent.getAll, topic.hasTopicFiles, document.updateDocument,
// document.deleteDocument — recents.go), and the topic mutations — renaming
// (topic.updateTopic), deleting (topic.removeTopic), model pinning
// (topic.updateTopicModel), forking (topic.forkTopic) and the save, remove
// and clear mutations (save.go, remove.go, clear.go, fork.go, topicmodel.go,
// search.go, creds.go) — with superjson results carrying Date annotations.
// Queries carry their superjson input in the `input` query parameter;
// mutations carry it in the POST body.
func (s *Server) serveTRPC(w http.ResponseWriter, r *http.Request) {
	procedure := strings.TrimPrefix(r.URL.Path, "/trpc/lambda/")
	body, _ := io.ReadAll(r.Body)
	input := decodeTRPCInput(r.URL.Query().Get("input"))
	if len(body) > 0 && r.Method == http.MethodPost {
		input = decodeTRPCInput(string(body))
	}
	s.mu.Lock()
	s.trpcRequests = append(s.trpcRequests, TRPCRequest{
		Method:        r.Method,
		Path:          r.URL.Path,
		Procedure:     procedure,
		Query:         r.URL.RawQuery,
		Authorization: r.Header.Get("Authorization"),
		OidcAuth:      r.Header.Get("Oidc-Auth"),
		Input:         append(json.RawMessage(nil), input...),
		Body:          append([]byte(nil), body...),
	})
	require := s.requireMessagesToken
	fail, failMessage := s.failMessages, s.failMessagesMessage
	var gate chan struct{}
	switch procedure {
	case "topic.getTopics":
		require = s.requireTopicsToken
		fail, failMessage = s.failTopics, s.failTopicsMessage
		gate = s.topicsGate
	case "message.getMessages":
		gate = s.messagesGate
	case "topic.updateTopic":
		require = s.requireUpdateTopicToken
		fail, failMessage = s.failUpdateTopic, s.failUpdateTopicMessage
		gate = s.updateTopicGate
	case "topic.removeTopic":
		require = s.requireRemoveTopicToken
		fail, failMessage = s.failRemoveTopic, s.failRemoveTopicMessage
		gate = s.removeTopicGate
	case "user.updateInterests":
		fail, failMessage = s.prof.failInterests, s.prof.failInterestsMessage
	}
	s.applySaveControls(procedure, &require, &fail, &failMessage, &gate)
	s.applyRemoveControls(procedure, &require, &fail, &failMessage, &gate)
	s.applyClearControls(procedure, &require, &fail, &failMessage, &gate)
	s.applyForkControls(procedure, &require, &fail, &failMessage, &gate)
	s.applyModelControls(procedure, &require, &fail, &failMessage, &gate)
	s.applyEffortControls(procedure, &fail, &failMessage)
	s.applySearchControls(procedure, input, &require, &fail, &failMessage, &gate)
	s.applyCredsControls(procedure, &fail, &failMessage, &gate)
	s.applyRecentsControls(procedure, input, &require, &fail, &failMessage, &gate)
	s.mu.Unlock()
	if gate != nil {
		<-gate
	}
	switch procedure {
	case "topic.getTopics", "message.getMessages", "topic.updateTopic", "topic.removeTopic",
		"topic.updateTopicModel", "topic.updateTopicMetadata", "topic.createTopic",
		"message.createMessage", "message.removeMessage", "message.removeMessagesByAssistant",
		"topic.forkTopic", "topic.searchTopics", "agent.updateAgentConfig",
		"market.creds.listForContext", "user.getUserState", "user.updateInterests",
		"recent.getAll", "topic.hasTopicFiles", "document.updateDocument", "document.deleteDocument":
	default:
		writeTRPCError(w, http.StatusNotFound, "NOT_FOUND", "no procedure "+procedure, procedure)
		return
	}
	// The server's lambda tRPC context authenticates OIDC from Oidc-Auth
	// (LOBE_CHAT_OIDC_AUTH_HEADER), not from Authorization: a request without
	// the token in that header is refused as unauthenticated, as the server's
	// x-auth-failure no_token does.
	if require != "" && r.Header.Get("Oidc-Auth") != require {
		writeTRPCError(w, http.StatusUnauthorized, "UNAUTHORIZED", "the access token was refused", procedure)
		return
	}
	if fail != 0 {
		writeTRPCError(w, fail, trpcErrorCode(fail), failMessage, procedure)
		return
	}
	switch procedure {
	case "user.getUserState":
		s.serveUserState(w)
		return
	case "user.updateInterests":
		s.serveUpdateInterests(w, input)
		return
	case "topic.updateTopic":
		s.serveUpdateTopic(w, input)
		return
	case "topic.removeTopic":
		s.serveRemoveTopic(w, input)
		return
	case "topic.updateTopicModel":
		s.serveUpdateTopicModel(w, input)
		return
	case "topic.updateTopicMetadata":
		s.serveUpdateTopicMetadata(w, input)
		return
	case "agent.updateAgentConfig":
		s.serveUpdateAgentConfig(w, input)
		return
	}
	if s.serveSave(w, procedure, input) {
		return
	}
	if s.serveRemove(w, procedure, input) {
		return
	}
	if s.serveRemoveMessagesByAssistant(w, procedure, input) {
		return
	}
	if s.serveFork(w, procedure, input) {
		return
	}
	if s.serveSearch(w, procedure, input) {
		return
	}
	if s.serveRecents(w, procedure, input) {
		return
	}
	if procedure == "market.creds.listForContext" {
		s.serveCreds(w)
		return
	}
	var in struct {
		AgentId  string `json:"agentId"`
		TopicId  string `json:"topicId"`
		PageSize int    `json:"pageSize"`
		Current  int    `json:"current"`
	}
	_ = json.Unmarshal(input, &in)
	if procedure == "topic.getTopics" {
		s.serveTopics(w, in.AgentId, in.Current, in.PageSize)
		return
	}
	s.serveMessages(w, in.TopicId)
}
