// Package history loads an agent's saved conversations (topics) and the
// messages of a selected topic from the LobeHub server over its lambda tRPC
// procedures: `topic.getTopics` with {agentId, pageSize: 50, current} and
// `message.getMessages` with {topicId, agentId} — each message's attachments
// come back in its fileList array (the file's id and name), read into
// Message.Files in that order. It searches an agent's
// conversations by keyword with `topic.searchTopics` {agentId, keywords}
// (search.go). It renames a conversation
// with `topic.updateTopic` {id, value: {title}}, pins and unpins one with
// `topic.updateTopic` {id, value: {favorite}} (favorite.go), pins a
// conversation's model with `topic.updateTopicModel` {id, model, provider}
// (model.go), pins a conversation's reasoning effort with
// `topic.updateTopicMetadata` {id, metadata: {reasoningConfig:
// {reasoningEffort}}} and saves an agent's default reasoning effort with
// `agent.updateAgentConfig` {agentId, value: {chatConfig: {reasoningEffort}}}
// (reasoning.go), deletes one with `topic.removeTopic` {id} and forks one
// from a message with `topic.forkTopic` {id, messageId} (branch.go). It
// creates a
// new conversation with `topic.createTopic` {title, agentId, model, provider} —
// answered with the new topic's id — and saves its messages with
// `message.createMessage` {id, role, content, agentId, topicId, model,
// provider, files}, removing saved messages with `message.removeMessage` {id}
// (save.go, remove.go).
//
// The manager holds loading, ready and error states for the conversation
// list and for the selected topic's messages, in server order. It follows
// the auth service: signing out clears the conversations and the loaded
// messages.
package history

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/trpc"
)

// Status is where loading the conversations or the selected topic's messages
// stands.
type Status string

const (
	// Idle is with nothing loading: signed out, or no agent open.
	Idle Status = ""
	// Loading is while the server request is in flight.
	Loading Status = "loading"
	// Ready is when the list or the messages were loaded.
	Ready Status = "ready"
	// Error is when the request failed; the matching Error says why.
	Error Status = "error"
)

// The roles of the messages a conversation history shows; other roles are
// ignored.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// TopicsPageSize is the page size the agent's conversations are requested
// with.
const TopicsPageSize = 50

// Untitled is the title shown for a topic whose title is empty.
const Untitled = "Untitled"

// Topic is one saved conversation of an agent.
type Topic struct {
	// Id identifies the topic in topic.getTopics and message.getMessages.
	Id string
	// Title is the topic's title; empty when the server sent none.
	Title string
	// Favorite reports whether the conversation is pinned to the top of
	// the list; false when the server sent none.
	Favorite bool
	// Model is the model pinned on the conversation (the one the user
	// picked for it); empty when the server sent none.
	Model string
	// Provider is the provider serving Model; empty when the server sent
	// none.
	Provider string
	// ReasoningEffort is the reasoning effort pinned on the conversation
	// (metadata.reasoningConfig.reasoningEffort of the topic pin, for the
	// model Model and Provider name); empty when the server sent none.
	ReasoningEffort string
	// Trigger is what started the conversation — "channel", "cron",
	// "webhook" and the like — empty when the server sent none. Search
	// results carrying the channel trigger are dropped (search.go).
	Trigger string
	// UpdatedAt is when the topic last changed; the zero time when the
	// server sent none.
	UpdatedAt time.Time
}

// TopicTitle returns the text to show for a topic title: the trimmed title,
// or "Untitled" when it is empty.
func TopicTitle(title string) string {
	if trimmed := strings.TrimSpace(title); trimmed != "" {
		return trimmed
	}
	return Untitled
}

// TopicLabel returns the text to show for t: its title, or "Untitled" when
// it is empty.
func TopicLabel(t Topic) string { return TopicTitle(t.Title) }

// File is one attachment of a saved message, as message.getMessages sends it
// in the message's fileList (a ChatFileItem): its id on the server and its
// name.
type File struct {
	// Id is the attachment's file id on the server.
	Id string
	// Name is the attachment's file name.
	Name string
}

// Message is one user or assistant message of a topic, in server order.
type Message struct {
	// Id identifies the message in message.getMessages.
	Id string
	// Role is RoleUser or RoleAssistant; other roles are left out.
	Role string
	// Content is the message's text.
	Content string
	// Reasoning is the reasoning the model streamed beside the message,
	// when the server stored one; empty when the message has none.
	Reasoning string
	// ReasoningDuration is how long the reasoning took in milliseconds, from
	// the ModelReasoning object's duration field; 0 when the server sent
	// none or its reasoning is the plain-string shape.
	ReasoningDuration int
	// Usage is the token usage the server recorded for the message, from
	// its usage field; nil when the message has none.
	Usage *Usage
	// Performance is the generation speed the server recorded for the
	// message, from its metadata's performance object; nil when the message
	// carries none.
	Performance *Performance
	// Files are the attachments the message carries, in the order
	// message.getMessages sent them in its fileList; empty when the
	// message has none.
	Files []File
	// CreatedAt is when the message was created; the zero time when the
	// server sent none.
	CreatedAt time.Time
}

// Usage is the token usage message.getMessages sends in a message's usage
// field (a ModelUsage object): the reply's total, input and output token
// counts. A field the server sent no number for is nil.
type Usage struct {
	// TotalTokens is the message's total token count.
	TotalTokens *float64
	// TotalInputTokens is the prompt's token count.
	TotalInputTokens *float64
	// TotalOutputTokens is the reply's output token count.
	TotalOutputTokens *float64
}

// Performance is the generation speed message.getMessages sends in a
// message's metadata.performance (a ModelPerformance object, with legacy
// rows carrying the two fields flat beside it): the reply's tokens per
// second and its time to the first token in milliseconds. A field the
// server sent no number for is nil.
type Performance struct {
	// TPS is the generation speed in tokens per second.
	TPS *float64
	// TTFT is the time to the first token in milliseconds.
	TTFT *float64
}

// State is what the shell shows of the open agent's history.
type State struct {
	// Topics are the agent's conversations in server order.
	Topics []Topic
	// TopicsTotal is how many conversations the agent has on the server
	// (topic.getTopics' total); Topics holds the ones loaded so far.
	TopicsTotal int
	// TopicsStatus is where loading the conversations stands.
	TopicsStatus Status
	// TopicsError is the message to show when TopicsStatus is Error.
	TopicsError string
	// SelectedTopicId is the selected topic, or "" for a new chat.
	SelectedTopicId string
	// SelectedTopicTitle is the selected topic's display title ("Untitled"
	// when empty), or "" for a new chat.
	SelectedTopicTitle string
	// Messages are the selected topic's user and assistant messages in
	// server order.
	Messages []Message
	// MessagesStatus is where loading the selected topic's messages stands.
	MessagesStatus Status
	// MessagesError is the message to show when MessagesStatus is Error.
	MessagesError string
}

// topicsRequest is the input of topic.getTopics: the agent whose
// conversations are listed, the page size and the 0-based page index (the
// server's offset is Current * PageSize).
type topicsRequest struct {
	AgentId  string `json:"agentId"`
	PageSize int    `json:"pageSize"`
	Current  int    `json:"current"`
}

// messagesRequest is the input of message.getMessages.
type messagesRequest struct {
	TopicId string `json:"topicId"`
	AgentId string `json:"agentId"`
}

// updateTopicRequest is the input of the topic.updateTopic mutation: the
// topic id and the value to write. A rename sends the title alone.
type updateTopicRequest struct {
	Id    string                  `json:"id"`
	Value updateTopicRequestValue `json:"value"`
}

// updateTopicRequestValue is the topic.updateTopic value: the fields of the
// topic the mutation writes, of which a rename sets the title.
type updateTopicRequestValue struct {
	Title string `json:"title"`
}

// favoriteTopicRequest is the input of the topic.updateTopic mutation that
// pins or unpins a conversation: the topic id and the value carrying only
// the favorite flag.
type favoriteTopicRequest struct {
	Id    string                    `json:"id"`
	Value favoriteTopicRequestValue `json:"value"`
}

// favoriteTopicRequestValue is the topic.updateTopic value a pin or unpin
// sends: the favorite flag alone.
type favoriteTopicRequestValue struct {
	Favorite bool `json:"favorite"`
}

// removeTopicRequest is the input of the topic.removeTopic mutation.
type removeTopicRequest struct {
	Id string `json:"id"`
}

// Manager loads an agent's conversations and a topic's messages from the
// server. It follows the auth service: signing out clears the conversations
// and the loaded messages.
type Manager struct {
	auth       *auth.Service
	httpClient *http.Client
	ctx        context.Context
	cancel     context.CancelFunc

	mu             sync.Mutex
	state          State
	closed         bool
	topicsSeq      int
	cancelTopics   context.CancelFunc
	messagesSeq    int
	cancelMessages context.CancelFunc
	listeners      map[int]func(State)
	nextListen     int
	unsubscribe    func()
}

// New returns a manager following svc, the auth service. Conversations are
// loaded when an agent's chat opens; signing out clears what was loaded.
func New(svc *auth.Service) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		ctx:        ctx,
		cancel:     cancel,
		listeners:  map[int]func(State){},
	}
	if svc == nil {
		return m
	}
	m.auth = svc
	m.unsubscribe = svc.Subscribe(func(st auth.State) { m.onAuth(st) })
	return m
}

// State returns the current history state.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.state
	if st.Topics != nil {
		st.Topics = append([]Topic(nil), st.Topics...)
	}
	if st.Messages != nil {
		st.Messages = append([]Message(nil), st.Messages...)
	}
	return st
}

// Subscribe calls fn with the new state after every change. Like the auth
// and session services' Subscribe, fn runs on the goroutine that made the
// change, so a UI posts it to its main thread. The returned function ends
// the subscription.
func (m *Manager) Subscribe(fn func(State)) (unsubscribe func()) {
	m.mu.Lock()
	id := m.nextListen
	m.nextListen++
	m.listeners[id] = fn
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.listeners, id)
		m.mu.Unlock()
	}
}

// Close stops the manager: it stops following the auth service and cancels
// loads in flight.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.topicsSeq++
	m.messagesSeq++
	cancelTopics := m.cancelTopics
	m.cancelTopics = nil
	cancelMessages := m.cancelMessages
	m.cancelMessages = nil
	unsub := m.unsubscribe
	m.unsubscribe = nil
	m.mu.Unlock()
	if cancelTopics != nil {
		cancelTopics()
	}
	if cancelMessages != nil {
		cancelMessages()
	}
	if unsub != nil {
		unsub()
	}
	m.cancel()
}

// onAuth follows the sign-in state: signing out clears the conversations and
// the loaded messages.
func (m *Manager) onAuth(st auth.State) {
	if st.Phase != auth.SignedIn {
		m.Clear()
	}
}

// Clear drops the conversations, the selected topic and its messages, back
// to idle: the open chat closed or the app signed out.
func (m *Manager) Clear() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.topicsSeq++
	m.messagesSeq++
	if m.cancelTopics != nil {
		m.cancelTopics()
		m.cancelTopics = nil
	}
	if m.cancelMessages != nil {
		m.cancelMessages()
		m.cancelMessages = nil
	}
	m.state = State{}
	m.mu.Unlock()
	m.notify()
}

// LoadTopics loads the conversations of the agent with agentId, replacing
// any conversations and any selected topic's messages from before. A load
// already in flight is superseded and its result dropped.
func (m *Manager) LoadTopics(agentId string) {
	if m == nil || m.auth == nil || m.auth.State().Phase != auth.SignedIn {
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if m.cancelTopics != nil {
		m.cancelTopics()
	}
	if m.cancelMessages != nil {
		m.cancelMessages()
		m.cancelMessages = nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelTopics = cancel
	m.topicsSeq++
	seq := m.topicsSeq
	m.messagesSeq++
	m.state = State{TopicsStatus: Loading}
	m.mu.Unlock()
	m.notify()
	go m.loadTopics(ctx, seq, agentId)
}

// LoadMessages loads the messages of topicId with message.getMessages,
// selecting that topic and replacing the messages shown before. A load
// already in flight is superseded and its result dropped.
func (m *Manager) LoadMessages(agentId, topicId, topicTitle string) {
	if m == nil || m.auth == nil || m.auth.State().Phase != auth.SignedIn {
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if m.cancelMessages != nil {
		m.cancelMessages()
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelMessages = cancel
	m.messagesSeq++
	seq := m.messagesSeq
	m.state.SelectedTopicId = topicId
	m.state.SelectedTopicTitle = TopicTitle(topicTitle)
	m.state.Messages = nil
	m.state.MessagesStatus = Loading
	m.state.MessagesError = ""
	m.mu.Unlock()
	m.notify()
	go m.loadMessages(ctx, seq, agentId, topicId)
}

// Reload re-reads the agent's conversations and, when a conversation is
// selected, that conversation's messages from the server, keeping the
// selected conversation: what the title bar's Reload control does in an
// open chat. Both loads run as loading them does — the list and the
// messages show loading while they run — and their answers replace the
// conversations and messages from before. A load already in flight is
// superseded and its result dropped.
func (m *Manager) Reload(agentId string) {
	if m == nil || m.auth == nil || m.auth.State().Phase != auth.SignedIn {
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if m.cancelTopics != nil {
		m.cancelTopics()
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelTopics = cancel
	m.topicsSeq++
	topicsSeq := m.topicsSeq
	m.state.Topics = nil
	m.state.TopicsTotal = 0
	m.state.TopicsStatus = Loading
	m.state.TopicsError = ""
	topicId := m.state.SelectedTopicId
	var messagesCtx context.Context
	messagesSeq := 0
	if topicId != "" {
		if m.cancelMessages != nil {
			m.cancelMessages()
		}
		var messagesCancel context.CancelFunc
		messagesCtx, messagesCancel = context.WithCancel(m.ctx)
		m.cancelMessages = messagesCancel
		m.messagesSeq++
		messagesSeq = m.messagesSeq
		m.state.Messages = nil
		m.state.MessagesStatus = Loading
		m.state.MessagesError = ""
	}
	m.mu.Unlock()
	m.notify()
	go m.loadTopics(ctx, topicsSeq, agentId)
	if topicId != "" {
		go m.loadMessages(messagesCtx, messagesSeq, agentId, topicId)
	}
}

// NewChat clears the selected topic and its messages: back to a new chat
// while the conversations stay loaded.
func (m *Manager) NewChat() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.messagesSeq++
	if m.cancelMessages != nil {
		m.cancelMessages()
		m.cancelMessages = nil
	}
	m.state.SelectedTopicId = ""
	m.state.SelectedTopicTitle = ""
	m.state.Messages = nil
	m.state.MessagesStatus = Idle
	m.state.MessagesError = ""
	m.mu.Unlock()
	m.notify()
}

// RenameTopic renames the saved conversation topicId to title through the
// lambda mutation topic.updateTopic {id, value: {title}}. The title is
// trimmed and sent as given; on success the conversation list shows the new
// title, and the selected conversation's title when topicId is selected. A
// failure returns an error and leaves the conversations as they were. The
// call goes through the auth service's tokens and the tRPC client's one 401
// refresh and retry, as loading does.
func (m *Manager) RenameTopic(topicId, title string) error {
	if m == nil || !m.signedIn() {
		return fmt.Errorf("Could not rename conversation: %w", auth.ErrSignedOut)
	}
	trimmed := strings.TrimSpace(title)
	if _, err := m.client().Call(m.ctx, "topic.updateTopic", updateTopicRequest{
		Id:    topicId,
		Value: updateTopicRequestValue{Title: trimmed},
	}); err != nil {
		return fmt.Errorf("Could not rename conversation: %w", err)
	}
	if !m.signedIn() {
		return nil
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	topics := append([]Topic(nil), m.state.Topics...)
	for i := range topics {
		if topics[i].Id == topicId {
			topics[i].Title = trimmed
		}
	}
	m.state.Topics = topics
	if m.state.SelectedTopicId == topicId {
		m.state.SelectedTopicTitle = TopicTitle(trimmed)
	}
	m.mu.Unlock()
	m.notify()
	return nil
}

// RemoveTopic deletes the saved conversation topicId through the lambda
// mutation topic.removeTopic {id}. On success the conversation leaves the
// list and TopicsTotal follows it down (never below the conversations still
// loaded, so a list showing all of them hides Show more); when it was the
// selected conversation the selection returns to a new chat (no selected
// topic and no messages). A failure returns an error and keeps the
// conversation. The call goes through the auth service's tokens and the tRPC
// client's one 401 refresh and retry, as loading does.
func (m *Manager) RemoveTopic(topicId string) error {
	if m == nil || !m.signedIn() {
		return fmt.Errorf("Could not delete conversation: %w", auth.ErrSignedOut)
	}
	if _, err := m.client().Call(m.ctx, "topic.removeTopic", removeTopicRequest{Id: topicId}); err != nil {
		return fmt.Errorf("Could not delete conversation: %w", err)
	}
	if !m.signedIn() {
		return nil
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	topics := make([]Topic, 0, len(m.state.Topics))
	removed := false
	for _, topic := range m.state.Topics {
		if topic.Id != topicId {
			topics = append(topics, topic)
			continue
		}
		removed = true
	}
	m.state.Topics = topics
	// The server's total counts one conversation fewer once a deleted one
	// leaves the list, and the list can never hold more than the total:
	// keep TopicsTotal at len(Topics) or above, so a column showing every
	// conversation it loaded hides Show more.
	if removed && m.state.TopicsTotal > len(topics) {
		m.state.TopicsTotal--
	}
	if m.state.TopicsTotal < len(topics) {
		m.state.TopicsTotal = len(topics)
	}
	if m.state.SelectedTopicId == topicId {
		m.messagesSeq++
		if m.cancelMessages != nil {
			m.cancelMessages()
			m.cancelMessages = nil
		}
		m.state.SelectedTopicId = ""
		m.state.SelectedTopicTitle = ""
		m.state.Messages = nil
		m.state.MessagesStatus = Idle
		m.state.MessagesError = ""
	}
	m.mu.Unlock()
	m.notify()
	return nil
}

// signedIn reports whether the manager's auth service is signed in.
func (m *Manager) signedIn() bool {
	return m.auth != nil && m.auth.State().Phase == auth.SignedIn
}

// client returns a tRPC client for the current server with the auth
// service's access token source.
func (m *Manager) client() *trpc.Client {
	return trpc.NewClient(
		m.auth.ServerURL(),
		trpc.WithHTTPClient(m.httpClient),
		trpc.WithTokenSource(m.auth),
	)
}

// loadTopics requests the agent's conversations and publishes them unless
// the load was superseded or the app signed out.
func (m *Manager) loadTopics(ctx context.Context, seq int, agentId string) {
	topics, total, err := m.fetchTopics(ctx, agentId, 0)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, auth.ErrSignedOut) {
			return
		}
		m.failTopics(seq, err)
		return
	}
	m.publishTopics(seq, topics, total)
}

// fetchTopics calls topic.getTopics with {agentId, pageSize: 50, current:
// page} and returns the page's conversations in server order and the
// server's total.
func (m *Manager) fetchTopics(ctx context.Context, agentId string, page int) ([]Topic, int, error) {
	value, err := m.client().Call(ctx, "topic.getTopics", topicsRequest{
		AgentId:  agentId,
		PageSize: TopicsPageSize,
		Current:  page,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("Could not load conversations: %w", err)
	}
	topics, total, err := parseTopics(value)
	if err != nil {
		return nil, 0, fmt.Errorf("Could not load conversations: %w", err)
	}
	return topics, total, nil
}

// publishTopics makes topics the loaded conversation list, unless the load
// was superseded or the manager closed.
func (m *Manager) publishTopics(seq int, topics []Topic, total int) {
	m.mu.Lock()
	if m.closed || m.topicsSeq != seq {
		m.mu.Unlock()
		return
	}
	m.state.Topics = topics
	m.state.TopicsTotal = total
	m.state.TopicsStatus = Ready
	m.state.TopicsError = ""
	m.mu.Unlock()
	m.notify()
}

// failTopics publishes a failed conversation load, unless it was superseded
// or the manager closed.
func (m *Manager) failTopics(seq int, err error) {
	m.mu.Lock()
	if m.closed || m.topicsSeq != seq {
		m.mu.Unlock()
		return
	}
	m.state.Topics = nil
	m.state.TopicsTotal = 0
	m.state.TopicsStatus = Error
	m.state.TopicsError = err.Error()
	m.mu.Unlock()
	m.notify()
}

// LoadMoreTopics loads the next page of the agent's conversations with
// topic.getTopics: the page index len(topics) / TopicsPageSize, pageSize
// 50. The page's conversations not already loaded — by id — are appended in
// server order and the server's total becomes TopicsTotal. The call goes
// through the auth service's tokens and the tRPC client's one 401 refresh
// and retry, as loading does. A failure returns an error saying the
// conversations could not be loaded and leaves the list as it was.
func (m *Manager) LoadMoreTopics(agentId string) error {
	if m == nil || !m.signedIn() {
		return fmt.Errorf("Could not load conversations: %w", auth.ErrSignedOut)
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return fmt.Errorf("Could not load conversations: the history is closed")
	}
	page := len(m.state.Topics) / TopicsPageSize
	seq := m.topicsSeq
	m.mu.Unlock()
	topics, total, err := m.fetchTopics(m.ctx, agentId, page)
	if err != nil {
		return err
	}
	m.mu.Lock()
	if m.closed || m.topicsSeq != seq {
		m.mu.Unlock()
		return nil
	}
	merged := append([]Topic(nil), m.state.Topics...)
	seen := make(map[string]bool, len(merged))
	for _, topic := range merged {
		seen[topic.Id] = true
	}
	for _, topic := range topics {
		if seen[topic.Id] {
			continue
		}
		seen[topic.Id] = true
		merged = append(merged, topic)
	}
	m.state.Topics = merged
	m.state.TopicsTotal = total
	m.mu.Unlock()
	m.notify()
	return nil
}

// loadMessages requests the selected topic's messages and publishes them
// unless the load was superseded or the app signed out.
func (m *Manager) loadMessages(ctx context.Context, seq int, agentId, topicId string) {
	messages, err := m.fetchMessages(ctx, agentId, topicId)
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, auth.ErrSignedOut) {
			return
		}
		m.failMessages(seq, err)
		return
	}
	m.publishMessages(seq, messages)
}

// fetchMessages calls message.getMessages with {topicId, agentId}.
func (m *Manager) fetchMessages(ctx context.Context, agentId, topicId string) ([]Message, error) {
	value, err := m.client().Call(ctx, "message.getMessages", messagesRequest{
		TopicId: topicId,
		AgentId: agentId,
	})
	if err != nil {
		return nil, fmt.Errorf("Could not load messages: %w", err)
	}
	messages, err := parseMessages(value)
	if err != nil {
		return nil, fmt.Errorf("Could not load messages: %w", err)
	}
	return messages, nil
}

// publishMessages makes messages the selected topic's messages, unless the
// load was superseded or the manager closed.
func (m *Manager) publishMessages(seq int, messages []Message) {
	m.mu.Lock()
	if m.closed || m.messagesSeq != seq {
		m.mu.Unlock()
		return
	}
	m.state.Messages = messages
	m.state.MessagesStatus = Ready
	m.state.MessagesError = ""
	m.mu.Unlock()
	m.notify()
}

// failMessages publishes a failed message load, unless it was superseded or
// the manager closed.
func (m *Manager) failMessages(seq int, err error) {
	m.mu.Lock()
	if m.closed || m.messagesSeq != seq {
		m.mu.Unlock()
		return
	}
	m.state.Messages = nil
	m.state.MessagesStatus = Error
	m.state.MessagesError = err.Error()
	m.mu.Unlock()
	m.notify()
}

// notify publishes the current state to the subscribers.
func (m *Manager) notify() {
	st := m.State()
	m.mu.Lock()
	fns := make([]func(State), 0, len(m.listeners))
	for _, fn := range m.listeners {
		fns = append(fns, fn)
	}
	m.mu.Unlock()
	for _, fn := range fns {
		fn(st)
	}
}

// parseTopics decodes the superjson-decoded result of topic.getTopics:
// {items: [{id, title, favorite, model, provider, updatedAt, ...}], total}.
// Titles are kept as sent (empty when the server sent none), a missing
// favorite is false, a missing model, provider or trigger is empty, and
// order is kept as sent.
func parseTopics(value any) ([]Topic, int, error) {
	if _, ok := value.(map[string]any); !ok {
		return nil, 0, errors.New("the server sent no conversation list")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, 0, fmt.Errorf("could not read the conversations: %w", err)
	}
	var payload struct {
		Items []topicRow `json:"items"`
		Total int        `json:"total"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, 0, fmt.Errorf("unexpected conversations response: %w", err)
	}
	topics := make([]Topic, 0, len(payload.Items))
	for _, row := range payload.Items {
		topics = append(topics, row.topic())
	}
	return topics, payload.Total, nil
}

// topicRow is one conversation as topic.getTopics and topic.searchTopics
// send it: the fields the app reads. Only id is required; a missing title,
// favorite, model, provider, trigger or updatedAt reads as its zero value.
type topicRow struct {
	Id        string          `json:"id"`
	Title     *string         `json:"title"`
	Favorite  *bool           `json:"favorite"`
	Model     *string         `json:"model"`
	Provider  *string         `json:"provider"`
	Trigger   *string         `json:"trigger"`
	UpdatedAt *time.Time      `json:"updatedAt"`
	Metadata  json.RawMessage `json:"metadata"`
}

// topic returns the row as the Topic the app shows.
func (r topicRow) topic() Topic {
	topic := Topic{Id: r.Id}
	if r.Title != nil {
		topic.Title = *r.Title
	}
	if r.Favorite != nil {
		topic.Favorite = *r.Favorite
	}
	if r.Model != nil {
		topic.Model = *r.Model
	}
	if r.Provider != nil {
		topic.Provider = *r.Provider
	}
	if r.Trigger != nil {
		topic.Trigger = *r.Trigger
	}
	if r.UpdatedAt != nil {
		topic.UpdatedAt = *r.UpdatedAt
	}
	topic.ReasoningEffort = topicReasoningEffort(r.Metadata)
	return topic
}

// topicReasoningEffort reads a topic row's metadata.reasoningConfig.
// reasoningEffort, "" when the metadata carries none.
func topicReasoningEffort(metadata json.RawMessage) string {
	if len(metadata) == 0 {
		return ""
	}
	var md struct {
		ReasoningConfig *struct {
			ReasoningEffort string `json:"reasoningEffort"`
		} `json:"reasoningConfig"`
	}
	if err := json.Unmarshal(metadata, &md); err != nil || md.ReasoningConfig == nil {
		return ""
	}
	return md.ReasoningConfig.ReasoningEffort
}

// fileRow is one attachment as message.getMessages sends it in a message's
// fileList (a ChatFileItem): the file's id and name. The other ChatFileItem
// fields — url, size, fileType, content, ... — are not read.
type fileRow struct {
	Id   string `json:"id"`
	Name string `json:"name"`
}

// parseMessages decodes the superjson-decoded result of message.getMessages:
// an array of messages with id, role, content, reasoning, usage, metadata,
// createdAt and fileList (its attachments, read into Message.Files in order).
// Only user and assistant messages are kept, in server order; a message
// without a fileList gets an empty list.
func parseMessages(value any) ([]Message, error) {
	items, ok := value.([]any)
	if !ok {
		return nil, errors.New("the server sent no message list")
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("could not read the messages: %w", err)
	}
	var payload []struct {
		Id        string          `json:"id"`
		Role      string          `json:"role"`
		Content   json.RawMessage `json:"content"`
		Reasoning json.RawMessage `json:"reasoning"`
		Usage     json.RawMessage `json:"usage"`
		Metadata  json.RawMessage `json:"metadata"`
		FileList  []fileRow       `json:"fileList"`
		CreatedAt *time.Time      `json:"createdAt"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("unexpected messages response: %w", err)
	}
	messages := make([]Message, 0, len(payload))
	for _, item := range payload {
		if item.Role != RoleUser && item.Role != RoleAssistant {
			continue
		}
		message := Message{Id: item.Id, Role: item.Role}
		if len(item.Content) > 0 {
			var content string
			if json.Unmarshal(item.Content, &content) == nil {
				message.Content = content
			}
		}
		if len(item.Reasoning) > 0 {
			message.Reasoning, message.ReasoningDuration = parseReasoning(item.Reasoning)
		}
		message.Usage = parseUsage(item.Usage)
		message.Performance = parsePerformance(item.Metadata)
		for _, row := range item.FileList {
			message.Files = append(message.Files, File{Id: row.Id, Name: row.Name})
		}
		if item.CreatedAt != nil {
			message.CreatedAt = *item.CreatedAt
		}
		messages = append(messages, message)
	}
	return messages, nil
}

// parseUsage reads the usage field of a message.getMessages row: a
// ModelUsage object whose totalTokens, totalInputTokens and
// totalOutputTokens are numbers. A missing, null or non-numeric field is
// left nil; a usage that is null, not an object or carries none of these
// numbers yields nil.
func parseUsage(raw json.RawMessage) *Usage {
	if len(raw) == 0 {
		return nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil
	}
	usage := &Usage{
		TotalTokens:       parseUsageNumber(object["totalTokens"]),
		TotalInputTokens:  parseUsageNumber(object["totalInputTokens"]),
		TotalOutputTokens: parseUsageNumber(object["totalOutputTokens"]),
	}
	if usage.TotalTokens == nil && usage.TotalInputTokens == nil && usage.TotalOutputTokens == nil {
		return nil
	}
	return usage
}

// parseUsageNumber reads one numeric field of a usage object; nil when the
// field is absent, null or not a number.
func parseUsageNumber(raw json.RawMessage) *float64 {
	if len(raw) == 0 {
		return nil
	}
	var n *float64
	if err := json.Unmarshal(raw, &n); err != nil {
		return nil
	}
	return n
}

// parseReasoning reads the reasoning field of a message.getMessages row: the
// server stores it as a ModelReasoning object ({"content":"...","duration":
// ...}) whose content is the reasoning text and whose duration is the time
// it took in milliseconds, and older payloads carry a plain JSON string;
// both shapes yield the reasoning text, and the object its duration (0 for
// a missing, non-numeric, negative or plain-string one).
func parseReasoning(raw json.RawMessage) (string, int) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text, 0
	}
	var object struct {
		Content  json.RawMessage `json:"content"`
		Duration json.RawMessage `json:"duration"`
	}
	if json.Unmarshal(raw, &object) != nil {
		return "", 0
	}
	duration := 0
	if ms := parseUsageNumber(object.Duration); ms != nil && *ms > 0 {
		duration = int(*ms)
	}
	if len(object.Content) == 0 {
		return "", 0
	}
	if json.Unmarshal(object.Content, &text) != nil {
		return "", 0
	}
	return text, duration
}

// parsePerformance reads the metadata object of a message.getMessages row
// for the reply's generation speed: its canonical performance object (a
// ModelPerformance with numeric tps and ttft), falling back to the
// deprecated flat tps and ttft beside it. Nil when the row carries neither.
func parsePerformance(raw json.RawMessage) *Performance {
	if len(raw) == 0 {
		return nil
	}
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal(raw, &metadata); err != nil || metadata == nil {
		return nil
	}
	var performance map[string]json.RawMessage
	if len(metadata["performance"]) > 0 {
		if json.Unmarshal(metadata["performance"], &performance) != nil {
			performance = nil
		}
	}
	field := func(name string) *float64 {
		if n := parseUsageNumber(performance[name]); n != nil {
			return n
		}
		return parseUsageNumber(metadata[name])
	}
	perf := &Performance{TPS: field("tps"), TTFT: field("ttft")}
	if perf.TPS == nil && perf.TTFT == nil {
		return nil
	}
	return perf
}
