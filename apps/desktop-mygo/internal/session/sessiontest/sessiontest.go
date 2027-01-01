// Package sessiontest is an in-process LobeHub server for tests of the
// session, the shell and the app: it answers the workspace list and the
// agent list endpoints as the server does, the OIDC handoff and token
// endpoints for sign-in and refresh, and records the API requests it
// receives.
package sessiontest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"time"
)

// The tokens the token endpoint answers with: a code exchange gives
// AccessToken/RefreshToken, a refresh_token grant NewAccessToken/NewRefreshToken.
const (
	AccessToken     = "access-1"
	RefreshToken    = "refresh-1"
	NewAccessToken  = "access-2"
	NewRefreshToken = "refresh-2"
)

// stamp is the timestamp the answers carry.
const stamp = "2026-01-01T00:00:00Z"

// Workspace is a workspace the workspace list answers with.
type Workspace struct {
	Id   string
	Name string
}

// User is the signed-in user GET /api/v1/users/me answers with: the Home
// greeting shows its FullName, else Username, else Email when set, and the
// Profile page shows the four fields, the avatar and the interests
// (user.getUserState).
type User struct {
	FullName  string
	Username  string
	Email     string
	Avatar    string
	Interests []string
}

// Agent is an agent the agent list answers with; a nil field sends no
// value for it.
type Agent struct {
	Id          string
	Title       *string
	Description *string
	Avatar      *string
	Model       *string
	Provider    *string
	SystemRole  *string
	// ChatConfig is the agent's chatConfig object — its saved
	// reasoningEffort among the rest; nil sends none.
	ChatConfig map[string]any
}

// Topic is a conversation topic.getTopics and topic.searchTopics answer
// with; a nil Title sends null, Favorite marks it pinned to the top of the
// list, Model and Provider are the model pinned on the conversation (null
// when nil), Trigger is what started it — "channel", "webhook" and the
// like — null when empty, and UpdatedAt is its updatedAt timestamp (an RFC
// 3339 string; empty sends the stub's own stamp).
type Topic struct {
	Id        string
	Title     *string
	Favorite  bool
	Model     *string
	Provider  *string
	Trigger   string
	UpdatedAt string
	// ReasoningEffort is the conversation's reasoning-effort pin, sent as
	// metadata.reasoningConfig.reasoningEffort; empty sends no metadata.
	ReasoningEffort string
}

// ModelReasoning is the server's ModelReasoning object in a message's
// reasoning field: the reasoning text and the time it took in milliseconds.
type ModelReasoning struct {
	Content  string
	Duration int
}

// Message is a message message.getMessages answers with; a nil Content sends
// null. Reasoning sends the server's ModelReasoning object
// ({"content":"...","duration":...}); when it is nil, ReasoningText, when
// non-nil, sends a plain JSON string in the reasoning field instead (the
// legacy shape). Usage, when non-nil, is the ModelUsage object the message's
// usage field carries ({"totalTokens": ...}); a nil Usage sends no usage.
// Metadata, when non-nil, is the message's metadata object ({"performance":
// {"tps": ..., "ttft": ...}}); a nil Metadata sends none. CreatedAt is the
// message's createdAt timestamp (an RFC 3339 string); empty sends stamp, and
// NoCreatedAt leaves the field out altogether, for a row the server sent no
// time for.
// Files are the ids of the uploaded files the message carries;
// message.getMessages answers with them as the message's fileList, one
// ChatFileItem per id whose name FileName derives from the id.
type Message struct {
	Id            string
	Role          string
	Content       *string
	Reasoning     *ModelReasoning
	ReasoningText *string
	Usage         map[string]any
	Metadata      map[string]any
	CreatedAt     string
	NoCreatedAt   bool
	Files         []string
}

// ChatDelta is one delta of the chat route's reply: Content is an answer
// chunk and Reasoning is a reasoning chunk; either may be empty.
type ChatDelta struct {
	Content   string
	Reasoning string
}

// chatShape is the wire shape the chat route streams: the raw OpenAI-style
// choices-delta chunks of the walking skeleton, or LobeHub's own SSE
// protocol with event: reasoning / event: text JSON-string events.
type chatShape int

const (
	chatShapeChoices chatShape = iota
	chatShapeLobe
)

// Request is one API request the server received.
type Request struct {
	Method        string
	Path          string
	Query         string
	Authorization string
}

// ChatRequest is one request the chat route (`/webapi/chat/<provider>`)
// received.
type ChatRequest struct {
	Method        string
	Path          string
	ContentType   string
	Authorization string
	Body          []byte
}

// TRPCRequest is one lambda tRPC request the server received. Input is the
// superjson envelope's json payload: decoded from the input query parameter
// of a query, or from the request body of a mutation. Body is the raw
// request body of a mutation (nil for a query).
type TRPCRequest struct {
	Method        string
	Path          string
	Procedure     string
	Query         string
	Authorization string
	// OidcAuth is the Oidc-Auth header the request carried: the token the
	// server's lambda tRPC authenticates OIDC from.
	OidcAuth string
	Input    json.RawMessage
	Body     []byte
}

// Server is the LobeHub server of a test.
type Server struct {
	mu  sync.Mutex
	srv *httptest.Server

	workspaces []Workspace
	agents     []Agent

	// user is the answer of GET /api/v1/users/me; nil sends a user with no
	// name. failUserMe, when non-zero, is the HTTP status that endpoint
	// answers with failUserMeMessage.
	user              *User
	failUserMe        int
	failUserMeMessage string

	// failWorkspaces and failAgents, when non-zero, are the HTTP status the
	// endpoint answers with failWorkspacesMessage / failAgentsMessage.
	failWorkspaces        int
	failWorkspacesMessage string
	failAgents            int
	failAgentsMessage     string

	// requireToken, when set, makes the list endpoints answer 401 unless the
	// request carries Authorization: Bearer requireToken;
	// requireAgentsToken narrows that rule to the agent list, and
	// requireChatToken to the chat route.
	requireToken       string
	requireAgentsToken string
	requireChatToken   string

	// ready makes the handoff endpoint answer the payload; until it is true
	// it answers 404.
	ready        bool
	handoffCalls int

	// tokenFailStatus, when non-zero, is the HTTP status the token endpoint
	// answers with the OIDC error tokenFailCode / tokenFailDesc.
	tokenFailStatus int
	tokenFailCode   string
	tokenFailDesc   string

	// gate, when non-nil, holds every list answer until Release.
	gate chan struct{}

	// topics and messages are the answers of topic.getTopics (by agentId)
	// and message.getMessages (by topicId).
	topics   map[string][]Topic
	messages map[string][]Message

	// failTopics and failMessages, when non-zero, are the HTTP status the
	// matching tRPC procedure answers with the message.
	failTopics          int
	failTopicsMessage   string
	failMessages        int
	failMessagesMessage string

	// requireTopicsToken and requireMessagesToken, when set, make the
	// matching procedure answer 401 unless the request carries
	// Authorization: Bearer <token>.
	requireTopicsToken   string
	requireMessagesToken string

	// topicsGate, when non-nil, holds topic.getTopics answers until
	// ReleaseTopics; messagesGate, when non-nil, holds message.getMessages
	// answers until ReleaseMessages.
	topicsGate   chan struct{}
	messagesGate chan struct{}

	// failUpdateTopic and failRemoveTopic, when non-zero, are the HTTP
	// status the matching mutation answers with the message.
	failUpdateTopic        int
	failUpdateTopicMessage string
	failRemoveTopic        int
	failRemoveTopicMessage string

	// requireUpdateTopicToken and requireRemoveTopicToken, when set, make
	// the matching mutation answer 401 unless the request carries
	// Authorization: Bearer <token>.
	requireUpdateTopicToken string
	requireRemoveTopicToken string

	// updateTopicGate and removeTopicGate, when non-nil, hold the matching
	// mutation's answer until ReleaseUpdateTopic / ReleaseRemoveTopic.
	updateTopicGate chan struct{}
	removeTopicGate chan struct{}

	// save holds the save mutations' (topic.createTopic,
	// message.createMessage) controls, in save.go.
	save *saveControls

	// remove holds the message.removeMessage mutation's controls, in
	// remove.go.
	remove *removeControls

	// clear holds the message.removeMessagesByAssistant mutation's
	// controls, in clear.go.
	clear *clearControls

	// fork holds the topic.forkTopic mutation's controls, in fork.go.
	fork *forkControls

	// model holds the topic.updateTopicModel mutation's controls, in
	// topicmodel.go.
	model *modelControls

	// effort holds the reasoning-effort mutations' controls
	// (topic.updateTopicMetadata, agent.updateAgentConfig), in effort.go.
	effort *effortControls

	// translate holds the POST /api/v1/chat/translate route's controls, in
	// translate.go.
	translate *translateControls

	// files holds the POST /api/v1/files route's controls, in files.go.
	files *filesControls

	// docs holds the Docs lists' answers and controls — GET
	// /api/v1/knowledge-bases and GET /api/v1/documents — in docs.go.
	docs *docsControls

	// search holds the topic.searchTopics query's controls, in search.go.
	search *searchControls

	// recents holds the recent.getAll query's, the document mutations' and
	// topic.hasTopicFiles' rows and controls, in recents.go.
	recents *recentsControls

	// creds holds the market.creds.listForContext query's controls, in
	// creds.go.
	creds *credsControls

	// prof holds the Profile page's controls — the profile update and the
	// user state's interests — in profile.go.
	prof profileControls

	trpcRequests []TRPCRequest

	// chatStatus, when non-zero, makes the chat route answer it with
	// chatErrorBody instead of streaming chunks; chatDeltas are the deltas
	// streamed in chatShape's wire shape; chatStreamError, when non-empty,
	// ends the stream with an error event carrying it instead of the final
	// stop; chatGate, when non-nil, holds the chat answer after its first
	// delta (before any delta when chatHoldBefore is set, after the
	// LobeHub stats events when chatHoldAfterStats is set, or after the
	// first chatHoldAfterToolCalls tool_calls events when it is non-zero)
	// until ReleaseChat; chatStats are the usage and speed objects the
	// LobeHub stream reports; chatToolCalls are the tool call chunks its
	// tool_calls events carry; chatAborts counts chat requests whose
	// context the client cancelled while the stream was still being
	// written.
	chatStatus             int
	chatErrorBody          string
	chatDeltas             []ChatDelta
	chatShape              chatShape
	chatStreamError        string
	chatGate               chan struct{}
	chatHoldBefore         bool
	chatHoldAfterStats     bool
	chatHoldAfterToolCalls int
	chatDelay              time.Duration
	chatAborts             int
	chatStats              ChatStats
	chatToolCalls          []ChatToolCall

	requests     []Request
	chatRequests []ChatRequest
	tokenForms   []url.Values
}

// New starts a LobeHub server; call Close when done.
func New() *Server {
	s := &Server{}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Close stops the server.
func (s *Server) Close() { s.srv.Close() }

// URL is the server's URL, e.g. http://127.0.0.1:41234.
func (s *Server) URL() string { return s.srv.URL }

// Ready makes the handoff endpoint answer the current sign-in.
func (s *Server) Ready(ready bool) {
	s.mu.Lock()
	s.ready = ready
	s.mu.Unlock()
}

// SetWorkspaces sets the workspaces the workspace list answers with.
func (s *Server) SetWorkspaces(ws ...Workspace) {
	s.mu.Lock()
	s.workspaces = append([]Workspace(nil), ws...)
	s.mu.Unlock()
}

// SetAgents sets the agents the agent list answers with.
func (s *Server) SetAgents(as ...Agent) {
	s.mu.Lock()
	s.agents = append([]Agent(nil), as...)
	s.mu.Unlock()
}

// SetUser sets the user GET /api/v1/users/me answers with.
func (s *Server) SetUser(u User) {
	s.mu.Lock()
	s.user = &u
	s.mu.Unlock()
}

// FailUserMe makes GET /api/v1/users/me answer status with message; status 0
// makes it succeed again.
func (s *Server) FailUserMe(status int, message string) {
	s.mu.Lock()
	s.failUserMe, s.failUserMeMessage = status, message
	s.mu.Unlock()
}

// FailWorkspaces makes the workspace list answer status with message;
// status 0 makes it succeed again.
func (s *Server) FailWorkspaces(status int, message string) {
	s.mu.Lock()
	s.failWorkspaces, s.failWorkspacesMessage = status, message
	s.mu.Unlock()
}

// FailAgents makes the agent list answer status with message; status 0
// makes it succeed again.
func (s *Server) FailAgents(status int, message string) {
	s.mu.Lock()
	s.failAgents, s.failAgentsMessage = status, message
	s.mu.Unlock()
}

// RequireToken makes both list endpoints answer 401 unless the request
// carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireToken(token string) {
	s.mu.Lock()
	s.requireToken = token
	s.mu.Unlock()
}

// RequireAgentsToken makes the agent list answer 401 unless the request
// carries Authorization: Bearer token; "" makes it accept any token again.
func (s *Server) RequireAgentsToken(token string) {
	s.mu.Lock()
	s.requireAgentsToken = token
	s.mu.Unlock()
}

// RequireChatToken makes the chat route answer 401 unless the request
// carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireChatToken(token string) {
	s.mu.Lock()
	s.requireChatToken = token
	s.mu.Unlock()
}

// SetTopics sets the conversations topic.getTopics answers with for
// agentId, in order.
func (s *Server) SetTopics(agentId string, topics ...Topic) {
	s.mu.Lock()
	if s.topics == nil {
		s.topics = map[string][]Topic{}
	}
	s.topics[agentId] = append([]Topic(nil), topics...)
	s.mu.Unlock()
}

// SetMessages sets the messages message.getMessages answers with for
// topicId, in order.
func (s *Server) SetMessages(topicId string, messages ...Message) {
	s.mu.Lock()
	if s.messages == nil {
		s.messages = map[string][]Message{}
	}
	s.messages[topicId] = append([]Message(nil), messages...)
	s.mu.Unlock()
}

// FailTopics makes topic.getTopics answer status with a tRPC error message;
// status 0 makes it succeed again.
func (s *Server) FailTopics(status int, message string) {
	s.mu.Lock()
	s.failTopics, s.failTopicsMessage = status, message
	s.mu.Unlock()
}

// FailMessages makes message.getMessages answer status with a tRPC error
// message; status 0 makes it succeed again.
func (s *Server) FailMessages(status int, message string) {
	s.mu.Lock()
	s.failMessages, s.failMessagesMessage = status, message
	s.mu.Unlock()
}

// RequireTopicsToken makes topic.getTopics answer 401 unless the request
// carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireTopicsToken(token string) {
	s.mu.Lock()
	s.requireTopicsToken = token
	s.mu.Unlock()
}

// RequireMessagesToken makes message.getMessages answer 401 unless the
// request carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireMessagesToken(token string) {
	s.mu.Lock()
	s.requireMessagesToken = token
	s.mu.Unlock()
}

// HoldTopics makes topic.getTopics wait to answer until ReleaseTopics is
// called, so a test can see the loading state.
func (s *Server) HoldTopics() {
	s.mu.Lock()
	s.topicsGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseTopics lets held topic.getTopics answers through.
func (s *Server) ReleaseTopics() {
	s.mu.Lock()
	gate := s.topicsGate
	s.topicsGate = nil
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// TRPCRequests returns the lambda tRPC requests received, in order.
func (s *Server) TRPCRequests() []TRPCRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]TRPCRequest, len(s.trpcRequests))
	for i, r := range s.trpcRequests {
		r.Input = append(json.RawMessage(nil), r.Input...)
		out[i] = r
	}
	return out
}

// FailToken makes the token endpoint answer status with the OIDC error
// code and description; status 0 makes it succeed again.
func (s *Server) FailToken(status int, code, desc string) {
	s.mu.Lock()
	s.tokenFailStatus, s.tokenFailCode, s.tokenFailDesc = status, code, desc
	s.mu.Unlock()
}

// Hold makes the list endpoints wait to answer until Release is called, so
// a test can see the loading state.
func (s *Server) Hold() {
	s.mu.Lock()
	s.gate = make(chan struct{})
	s.mu.Unlock()
}

// Release lets the held list answers through.
func (s *Server) Release() {
	s.mu.Lock()
	gate := s.gate
	s.gate = nil
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// Requests returns the API requests received, in order.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// ChatRequests returns the chat requests received, in order.
func (s *Server) ChatRequests() []ChatRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ChatRequest, len(s.chatRequests))
	for i, r := range s.chatRequests {
		r.Body = append([]byte(nil), r.Body...)
		out[i] = r
	}
	return out
}

// SetChatChunks sets the text deltas the chat route streams in the raw
// OpenAI-style choices format, as SSE choices[0].delta.content chunks
// followed by data: [DONE].
func (s *Server) SetChatChunks(chunks ...string) {
	deltas := make([]ChatDelta, 0, len(chunks))
	for _, chunk := range chunks {
		deltas = append(deltas, ChatDelta{Content: chunk})
	}
	s.mu.Lock()
	s.chatDeltas = deltas
	s.chatShape = chatShapeChoices
	s.chatStatus, s.chatErrorBody, s.chatStreamError = 0, "", ""
	s.mu.Unlock()
}

// SetChatDeltas sets the deltas the chat route streams in the raw
// OpenAI-style choices format, in order: each carries an answer content
// chunk, a reasoning_content chunk or both, followed by data: [DONE].
func (s *Server) SetChatDeltas(deltas ...ChatDelta) {
	s.mu.Lock()
	s.chatDeltas = append([]ChatDelta(nil), deltas...)
	s.chatShape = chatShapeChoices
	s.chatStatus, s.chatErrorBody, s.chatStreamError = 0, "", ""
	s.mu.Unlock()
}

// SetLobeChatDeltas sets the deltas the chat route streams in LobeHub's own
// SSE protocol, in order: each delta's Reasoning is an event: reasoning
// JSON-string chunk and its Content an event: text JSON-string chunk, between
// the stream's message data event and its stop event.
func (s *Server) SetLobeChatDeltas(deltas ...ChatDelta) {
	s.mu.Lock()
	s.chatDeltas = append([]ChatDelta(nil), deltas...)
	s.chatShape = chatShapeLobe
	s.chatStatus, s.chatErrorBody, s.chatStreamError = 0, "", ""
	s.mu.Unlock()
}

// FailChatStream makes the chat route stream its configured deltas and then
// end with an error event carrying message instead of a normal finish, so a
// test can see what arrived before the stream failed.
func (s *Server) FailChatStream(message string) {
	s.mu.Lock()
	s.chatStreamError = message
	s.chatStatus, s.chatErrorBody = 0, ""
	s.mu.Unlock()
}

// FailChat makes the chat route answer status with body, a JSON error body;
// status 0 makes it stream again.
func (s *Server) FailChat(status int, body string) {
	s.mu.Lock()
	s.chatStatus, s.chatErrorBody = status, body
	s.chatStreamError = ""
	if status != 0 {
		s.chatDeltas = nil
	}
	s.mu.Unlock()
}

// SetChatDelay makes the chat route wait d between streamed chunks, so a
// test sees the reply grow over frames.
func (s *Server) SetChatDelay(d time.Duration) {
	s.mu.Lock()
	s.chatDelay = d
	s.mu.Unlock()
}

// HoldChat makes the chat route write its first chunk and then wait until
// ReleaseChat before sending the rest, so a test can see a reply mid-stream.
func (s *Server) HoldChat() {
	s.mu.Lock()
	s.chatGate = make(chan struct{})
	s.chatHoldBefore = false
	s.chatHoldAfterStats = false
	s.chatHoldAfterToolCalls = 0
	s.mu.Unlock()
}

// HoldChatBefore makes the chat route wait before writing any delta until
// ReleaseChat, so a test can stop a reply before any chunk arrives.
func (s *Server) HoldChatBefore() {
	s.mu.Lock()
	s.chatGate = make(chan struct{})
	s.chatHoldBefore = true
	s.chatHoldAfterStats = false
	s.chatHoldAfterToolCalls = 0
	s.mu.Unlock()
}

// ReleaseChat lets a held chat answer finish.
func (s *Server) ReleaseChat() {
	s.mu.Lock()
	gate := s.chatGate
	s.chatGate = nil
	s.chatHoldBefore = false
	s.chatHoldAfterStats = false
	s.chatHoldAfterToolCalls = 0
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// ChatAborts returns how many chat requests the client aborted: the request
// context was cancelled while the server was still streaming the answer.
func (s *Server) ChatAborts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.chatAborts
}

// TokenForms returns the forms posted to the token endpoint, in order.
func (s *Server) TokenForms() []url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]url.Values, len(s.tokenForms))
	for i, f := range s.tokenForms {
		out[i] = url.Values{}
		for k, v := range f {
			out[i][k] = append([]string(nil), v...)
		}
	}
	return out
}

// HandoffCalls returns how many handoff requests were made.
func (s *Server) HandoffCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.handoffCalls
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/oidc/handoff":
		s.serveHandoff(w, r)
	case r.URL.Path == "/oidc/token":
		s.serveToken(w, r)
	case r.URL.Path == "/api/v1/workspaces":
		s.serveList(w, r, false)
	case r.URL.Path == "/api/v1/agents":
		s.serveList(w, r, true)
	case r.URL.Path == "/api/v1/users/me":
		s.serveUserMe(w, r)
	case r.URL.Path == "/api/v1/users/me/profile":
		s.serveProfileUpdate(w, r)
	case r.URL.Path == "/api/v1/chat/translate":
		s.serveTranslate(w, r)
	case r.URL.Path == "/api/v1/files":
		s.serveFiles(w, r)
	case r.URL.Path == "/api/v1/knowledge-bases":
		s.serveKnowledgeBases(w, r)
	case r.URL.Path == "/api/v1/documents":
		s.serveDocuments(w, r)
	case strings.HasPrefix(r.URL.Path, "/trpc/lambda/"):
		s.serveTRPC(w, r)
	case strings.HasPrefix(r.URL.Path, "/webapi/chat/"):
		s.serveChat(w, r)
	default:
		http.NotFound(w, r)
	}
}

// decodeTRPCInput returns the json payload of the superjson envelope in a
// tRPC input query parameter.
func decodeTRPCInput(raw string) json.RawMessage {
	if raw == "" {
		return nil
	}
	var envelope struct {
		JSON json.RawMessage `json:"json"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		return nil
	}
	return envelope.JSON
}

// serveMessages answers message.getMessages for topicId with the messages
// array.
func (s *Server) serveMessages(w http.ResponseWriter, topicId string) {
	s.mu.Lock()
	list := append([]Message(nil), s.messages[topicId]...)
	s.mu.Unlock()
	items := make([]map[string]any, 0, len(list))
	values := map[string][]string{}
	for i, message := range list {
		content := any(nil)
		if message.Content != nil {
			content = *message.Content
		}
		reasoning := any(nil)
		switch {
		case message.Reasoning != nil:
			reasoning = map[string]any{
				"content":  message.Reasoning.Content,
				"duration": message.Reasoning.Duration,
			}
		case message.ReasoningText != nil:
			reasoning = *message.ReasoningText
		}
		createdAt := stamp
		if message.CreatedAt != "" {
			createdAt = message.CreatedAt
		}
		item := map[string]any{
			"id":        message.Id,
			"role":      message.Role,
			"content":   content,
			"reasoning": reasoning,
		}
		if !message.NoCreatedAt {
			item["createdAt"] = createdAt
			item["updatedAt"] = createdAt
		}
		if message.Usage != nil {
			item["usage"] = message.Usage
		}
		if message.Metadata != nil {
			item["metadata"] = message.Metadata
		}
		if len(message.Files) > 0 {
			fileList := make([]map[string]any, 0, len(message.Files))
			for _, id := range message.Files {
				fileList = append(fileList, fileItem(id))
			}
			item["fileList"] = fileList
		}
		items = append(items, item)
		if !message.NoCreatedAt {
			values[fmt.Sprintf("%d.createdAt", i)] = []string{"Date"}
			values[fmt.Sprintf("%d.updatedAt", i)] = []string{"Date"}
		}
	}
	writeSuperJSONResult(w, items, values)
}

// writeSuperJSONResult answers a tRPC query result with jsonValue and the
// superjson Date annotations for it.
func writeSuperJSONResult(w http.ResponseWriter, jsonValue any, values map[string][]string) {
	data := map[string]any{"json": jsonValue}
	if len(values) > 0 {
		data["meta"] = map[string]any{"values": values, "v": 1}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"result": map[string]any{"data": data},
	})
}

// writeTRPCError answers a tRPC error envelope with the HTTP status, the
// error code, message and procedure path.
func writeTRPCError(w http.ResponseWriter, status int, code, message, path string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"json": map[string]any{
				"message": message,
				"code":    -32000,
				"data": map[string]any{
					"code":       code,
					"httpStatus": status,
					"path":       path,
				},
			},
		},
	})
}

// trpcErrorCode maps an HTTP status to the tRPC error code for it.
func trpcErrorCode(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "BAD_REQUEST"
	case http.StatusUnauthorized:
		return "UNAUTHORIZED"
	case http.StatusForbidden:
		return "FORBIDDEN"
	case http.StatusNotFound:
		return "NOT_FOUND"
	default:
		return "INTERNAL_SERVER_ERROR"
	}
}

// serveChat answers POST /webapi/chat/<provider>: it records the request and
// streams the configured chunks (or answers the configured error).
func (s *Server) serveChat(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.chatRequests = append(s.chatRequests, ChatRequest{
		Method:        r.Method,
		Path:          r.URL.Path,
		ContentType:   r.Header.Get("Content-Type"),
		Authorization: r.Header.Get("Authorization"),
		Body:          body,
	})
	require := s.requireToken
	if s.requireChatToken != "" {
		require = s.requireChatToken
	}
	status, errBody := s.chatStatus, s.chatErrorBody
	deltas := append([]ChatDelta(nil), s.chatDeltas...)
	shape := s.chatShape
	streamError := s.chatStreamError
	gate := s.chatGate
	holdBefore := s.chatHoldBefore
	holdAfterStats := s.chatHoldAfterStats
	holdAfterToolCalls := s.chatHoldAfterToolCalls
	delay := s.chatDelay
	stats := ChatStats{Usage: cloneObject(s.chatStats.Usage), Speed: cloneObject(s.chatStats.Speed)}
	toolCalls := append([]ChatToolCall(nil), s.chatToolCalls...)
	s.mu.Unlock()

	if require != "" && r.Header.Get("Authorization") != "Bearer "+require {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "the access token was refused")
		return
	}
	if status != 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, errBody)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	flush := func() {
		if fl, ok := w.(http.Flusher); ok {
			fl.Flush()
		}
	}
	flush()
	var aborted bool
	if shape == chatShapeLobe {
		aborted = writeLobeChat(r.Context(), w, deltas, stats, toolCalls, streamError, gate, holdBefore, holdAfterStats, holdAfterToolCalls, delay, flush)
	} else {
		aborted = writeChoicesChat(r.Context(), w, deltas, streamError, gate, holdBefore, delay, flush)
	}
	if aborted {
		s.mu.Lock()
		s.chatAborts++
		s.mu.Unlock()
	}
}

// chatWait waits for gate (when given) to open or d to pass, reporting true
// when the request's context was cancelled first.
func chatWait(ctx context.Context, gate chan struct{}, d time.Duration) bool {
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return true
		}
	}
	if d > 0 {
		timer := time.NewTimer(d)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-ctx.Done():
			return true
		}
	}
	return false
}

// writeChoicesChat streams the reply in the raw OpenAI-style choices-delta
// wire shape, reporting true when the client cancelled the request while it
// was being written. With holdBefore the gate is waited on before the first
// delta, otherwise after the first.
func writeChoicesChat(ctx context.Context, w io.Writer, deltas []ChatDelta, streamError string, gate chan struct{}, holdBefore bool, delay time.Duration, flush func()) bool {
	if holdBefore && chatWait(ctx, gate, 0) {
		return true
	}
	for i, d := range deltas {
		if ctx.Err() != nil {
			return true
		}
		delta := map[string]any{}
		if d.Content != "" || d.Reasoning == "" {
			delta["content"] = d.Content
		}
		if d.Reasoning != "" {
			delta["reasoning_content"] = d.Reasoning
		}
		payload, _ := json.Marshal(map[string]any{
			"id":      "chat-1",
			"choices": []any{map[string]any{"index": 0, "delta": delta}},
		})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
		flush()
		if i == 0 && !holdBefore && chatWait(ctx, gate, 0) {
			return true
		}
		if delay > 0 && i < len(deltas)-1 && chatWait(ctx, nil, delay) {
			return true
		}
	}
	if len(deltas) == 0 && !holdBefore && chatWait(ctx, gate, 0) {
		return true
	}
	if ctx.Err() != nil {
		return true
	}
	if streamError != "" {
		payload, _ := json.Marshal(map[string]any{"message": streamError, "type": "ProviderBizError"})
		_, _ = fmt.Fprintf(w, "event: error\ndata: %s\n\n", payload)
		flush()
		return false
	}
	_, _ = io.WriteString(w, "data: [DONE]\n\n")
	flush()
	return false
}

// writeLobeChat streams the chat route's reply in LobeHub's own SSE
// protocol: an opening message data event, then an id/event/data event for
// each reasoning and text chunk in order, a `tool_calls` event for each
// configured tool call chunk, the configured usage and speed events, and
// finally the stop event (or the error event when the stream is set to
// fail). It reports true when the client cancelled the request while it
// was being written. With holdBefore the gate is waited on before any
// delta, with holdAfterStats after the stats events, with
// holdAfterToolCalls > 0 after that many tool_calls events, otherwise
// after the first delta.
func writeLobeChat(ctx context.Context, w io.Writer, deltas []ChatDelta, stats ChatStats, toolCalls []ChatToolCall, streamError string, gate chan struct{}, holdBefore, holdAfterStats bool, holdAfterToolCalls int, delay time.Duration, flush func()) bool {
	held := holdBefore || holdAfterStats || holdAfterToolCalls > 0
	if holdBefore && chatWait(ctx, gate, 0) {
		return true
	}
	writeLobeEvent(w, "data", map[string]any{"id": "chat-1", "role": "assistant", "type": "message"})
	for i, d := range deltas {
		if ctx.Err() != nil {
			return true
		}
		if d.Reasoning != "" {
			writeLobeEvent(w, "reasoning", d.Reasoning)
		}
		if d.Content != "" {
			writeLobeEvent(w, "text", d.Content)
		}
		flush()
		if i == 0 && !held && chatWait(ctx, gate, 0) {
			return true
		}
		if delay > 0 && i < len(deltas)-1 && chatWait(ctx, nil, delay) {
			return true
		}
	}
	if len(deltas) == 0 && !held && chatWait(ctx, gate, 0) {
		return true
	}
	for i, call := range toolCalls {
		if ctx.Err() != nil {
			return true
		}
		writeToolCallEvent(w, call)
		flush()
		if holdAfterToolCalls > 0 && i+1 == holdAfterToolCalls && chatWait(ctx, gate, 0) {
			return true
		}
		if delay > 0 && i < len(toolCalls)-1 && chatWait(ctx, nil, delay) {
			return true
		}
	}
	if holdAfterToolCalls > len(toolCalls) && chatWait(ctx, gate, 0) {
		return true
	}
	if ctx.Err() != nil {
		return true
	}
	if streamError != "" {
		writeLobeEvent(w, "error", map[string]any{"message": streamError, "type": "ProviderBizError"})
		flush()
		return false
	}
	if stats.Usage != nil {
		writeLobeEvent(w, "usage", stats.Usage)
	}
	if stats.Speed != nil {
		writeLobeEvent(w, "speed", stats.Speed)
	}
	if stats.Usage != nil || stats.Speed != nil {
		flush()
	}
	if holdAfterStats && chatWait(ctx, gate, 0) {
		return true
	}
	if ctx.Err() != nil {
		return true
	}
	writeLobeEvent(w, "stop", "message_stop")
	flush()
	return false
}

// writeLobeEvent writes one LobeHub SSE event: the id, event and JSON data
// lines the server's sseEncoderStage emits.
func writeLobeEvent(w io.Writer, event string, data any) {
	payload, _ := json.Marshal(data)
	_, _ = fmt.Fprintf(w, "id: chat-1\nevent: %s\ndata: %s\n\n", event, payload)
}

func (s *Server) serveHandoff(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.handoffCalls++
	ready := s.ready
	s.mu.Unlock()
	if !ready {
		http.Error(w, "not ready", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"data": map[string]any{"payload": map[string]any{
			"code":  "the-code",
			"state": r.URL.Query().Get("id"),
		}},
	})
}

func (s *Server) serveToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.tokenForms = append(s.tokenForms, r.PostForm)
	status, code, desc := s.tokenFailStatus, s.tokenFailCode, s.tokenFailDesc
	s.mu.Unlock()
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": code, "error_description": desc})
		return
	}
	access, refresh := AccessToken, RefreshToken
	if r.PostForm.Get("grant_type") == "refresh_token" {
		access, refresh = NewAccessToken, NewRefreshToken
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token":  access,
		"refresh_token": refresh,
		"expires_in":    3600,
	})
}

// serveList answers /api/v1/workspaces (agents false) and /api/v1/agents
// (agents true).
func (s *Server) serveList(w http.ResponseWriter, r *http.Request, agents bool) {
	s.mu.Lock()
	s.requests = append(s.requests, Request{
		Method:        r.Method,
		Path:          r.URL.Path,
		Query:         r.URL.RawQuery,
		Authorization: r.Header.Get("Authorization"),
	})
	gate := s.gate
	s.mu.Unlock()
	if gate != nil {
		<-gate
	}

	s.mu.Lock()
	require := s.requireToken
	fail, failMessage := s.failWorkspaces, s.failWorkspacesMessage
	workspaces := append([]Workspace(nil), s.workspaces...)
	list := append([]Agent(nil), s.agents...)
	if agents {
		if s.requireAgentsToken != "" {
			require = s.requireAgentsToken
		}
		fail, failMessage = s.failAgents, s.failAgentsMessage
	}
	s.mu.Unlock()

	if require != "" && r.Header.Get("Authorization") != "Bearer "+require {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "the access token was refused")
		return
	}
	if fail != 0 {
		writeAPIError(w, fail, "internal_error", failMessage)
		return
	}

	if !agents {
		items := make([]map[string]any, 0, len(workspaces))
		for _, ws := range workspaces {
			items = append(items, map[string]any{
				"id":        ws.Id,
				"name":      ws.Name,
				"slug":      ws.Id,
				"createdAt": stamp,
				"updatedAt": stamp,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"success":   true,
			"timestamp": stamp,
			"data": map[string]any{
				"items":      items,
				"hasMore":    false,
				"nextCursor": nil,
				"total":      len(items),
			},
		})
		return
	}

	items := make([]map[string]any, 0, len(list))
	for _, a := range list {
		items = append(items, agentJSON(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":   true,
		"timestamp": stamp,
		"data": map[string]any{
			"agents":     items,
			"hasMore":    false,
			"nextCursor": nil,
			"total":      len(items),
		},
	})
}

// serveUserMe answers GET /api/v1/users/me with the configured user, the
// profile the Home greeting reads its display name from. It is not counted
// among the list requests: the shell reads it beside the session's own load.
func (s *Server) serveUserMe(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	user := User{}
	if s.user != nil {
		user = *s.user
	}
	require := s.requireToken
	fail, failMessage := s.failUserMe, s.failUserMeMessage
	s.mu.Unlock()
	if require != "" && r.Header.Get("Authorization") != "Bearer "+require {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "the access token was refused")
		return
	}
	if fail != 0 {
		writeAPIError(w, fail, "internal_error", failMessage)
		return
	}
	optional := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":   true,
		"timestamp": stamp,
		"data": map[string]any{
			"id":          "user-1",
			"avatar":      optional(user.Avatar),
			"createdAt":   stamp,
			"email":       optional(user.Email),
			"firstName":   nil,
			"fullName":    optional(user.FullName),
			"isOnboarded": true,
			"lastName":    nil,
			"phone":       nil,
			"roles":       []any{},
			"updatedAt":   stamp,
			"username":    optional(user.Username),
		},
	})
}

func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"success":   false,
		"code":      code,
		"error":     message,
		"message":   message,
		"requestId": "req-1",
		"timestamp": stamp,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
