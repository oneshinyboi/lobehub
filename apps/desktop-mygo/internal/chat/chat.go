// Package chat sends a message to the LobeHub server's chat route
// (`POST <server>/webapi/chat/<provider>`) and reads the reply stream as it
// comes: it posts the agent's SystemRole, the prior conversation and the new
// user message with the agent's Model and Provider — and, when the model has
// a reasoning-effort control, its resolved reasoning parameters
// (reasoning_effort and thinking) — and calls the caller for every text
// chunk the assistant sends.
package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// Role is the role of a message in a chat request.
type Role string

// The roles of the messages a chat request sends.
const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one message of a chat request body.
type Message struct {
	Role    Role   `json:"role"`
	Content string `json:"content"`
}

// Agent is what a chat request needs of an agent: its Provider and Model
// and, when set, the SystemRole that leads the messages, plus the
// reasoning parameters the model runs at.
type Agent struct {
	Provider   string
	Model      string
	SystemRole string
	// ReasoningEffort is the effort level the request sends as
	// reasoning_effort — the user's pick when the model offers it, else the
	// model card's default; empty when the model has no reasoning-effort
	// control or runs with thinking disabled at the none level.
	ReasoningEffort string
	// Thinking is the request's thinking type — "enabled" alongside an
	// effort, or "disabled" at the none level, for a model whose effort
	// control also switches thinking (controlsThinking); empty sends none.
	Thinking string
}

// FromAgent returns the chat configuration of a: its Provider and Model
// (empty when the server sent none) and its SystemRole.
func FromAgent(a agents.Agent) Agent {
	return Agent{
		Provider:   stringValue(a.Provider),
		Model:      stringValue(a.Model),
		SystemRole: stringValue(a.SystemRole),
	}
}

func stringValue(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// Configured reports whether a names both a Provider and a Model, the two
// fields a chat request needs. An agent without either cannot chat.
func (a Agent) Configured() bool {
	return strings.TrimSpace(a.Provider) != "" && strings.TrimSpace(a.Model) != ""
}

// request is the JSON body of a chat request: the model and provider, the
// messages, and the model's reasoning parameters when it has them — the
// effort as reasoning_effort and, for a model whose effort switches thinking
// too, a thinking object, as LobeHub's chat payload carries them.
type request struct {
	Model           string    `json:"model"`
	Provider        string    `json:"provider"`
	Messages        []Message `json:"messages"`
	Temperature     int       `json:"temperature"`
	Stream          bool      `json:"stream"`
	ReasoningEffort string    `json:"reasoning_effort,omitempty"`
	Thinking        *thinking `json:"thinking,omitempty"`
}

// thinking is the request's thinking object: its type, "enabled" or
// "disabled".
type thinking struct {
	Type string `json:"type"`
}

// newRequest builds the request body for agent's messages: the model and
// provider, the messages, and the reasoning parameters agent carries.
func newRequest(agent Agent, messages []Message) request {
	req := request{
		Model:       agent.Model,
		Provider:    agent.Provider,
		Messages:    messages,
		Temperature: 1,
		Stream:      true,
	}
	if agent.ReasoningEffort != "" {
		req.ReasoningEffort = agent.ReasoningEffort
	}
	if agent.Thinking != "" {
		req.Thinking = &thinking{Type: agent.Thinking}
	}
	return req
}

// messages builds the request's messages: the agent's SystemRole when it is
// non-empty, then every prior user and assistant message of the
// conversation, then the new user message.
func messages(agent Agent, history []Message, userText string) []Message {
	out := make([]Message, 0, len(history)+2)
	if strings.TrimSpace(agent.SystemRole) != "" {
		out = append(out, Message{Role: RoleSystem, Content: agent.SystemRole})
	}
	for _, m := range history {
		if m.Role != RoleUser && m.Role != RoleAssistant {
			continue
		}
		out = append(out, m)
	}
	return append(out, Message{Role: RoleUser, Content: userText})
}

// Error is a failed chat request or a failed reply stream. Status is the
// HTTP status when the server answered; ErrorType and Message are what its
// error body said; Cause is the failure that got no answer, when there was
// one.
type Error struct {
	Status    int
	ErrorType string
	Message   string
	Cause     error
}

// Error says what failed, with the HTTP status, the server's error type and
// message, and the transport failure when there was no answer.
func (e *Error) Error() string {
	msg := "Could not send the message"
	if e.Status != 0 {
		msg += fmt.Sprintf(": HTTP %d", e.Status)
		if text := http.StatusText(e.Status); text != "" {
			msg += " " + text
		}
	}
	if e.ErrorType != "" {
		msg += ": " + e.ErrorType
	}
	if e.Message != "" {
		msg += ": " + e.Message
	}
	if e.Cause != nil {
		msg += ": " + e.Cause.Error()
	}
	return msg
}

// Unwrap makes errors.Is and errors.As see the transport failure.
func (e *Error) Unwrap() error { return e.Cause }

// Service sends chat messages for the signed-in user. The server URL and
// the access token come from the auth service: the token is never written to
// a file or a log, and a 401 answer refreshes it once through the auth
// service and retries the request.
type Service struct {
	auth       *auth.Service
	httpClient *http.Client
}

// New returns a chat service sending through svc.
func New(svc *auth.Service) *Service {
	return &Service{auth: svc, httpClient: &http.Client{}}
}

// Send posts the new user message to `<server>/webapi/chat/<provider>` with
// the agent's Provider and Model, its SystemRole, the prior conversation and
// the new message, and calls onText with every text delta of the reply as it
// streams in. Reasoning deltas are left out; SendStream reads both. A 401
// answer refreshes the access token once through the auth service and
// retries the request.
func (s *Service) Send(ctx context.Context, agent Agent, history []Message, userText string, onText func(string)) error {
	return s.SendStream(ctx, agent, history, userText, onText, nil)
}

// SendStream is Send with its own callback for the model's reasoning:
// onText receives every `choices[0].delta.content` delta and onReasoning
// every `choices[0].delta.reasoning_content` delta, each in order and
// separate from the other. Either callback may be nil. A stream error ends
// the call with the deltas already received delivered to the callbacks.
func (s *Service) SendStream(ctx context.Context, agent Agent, history []Message, userText string, onText, onReasoning func(string)) error {
	_, err := s.SendStreamStats(ctx, agent, history, userText, onText, onReasoning, nil)
	return err
}

// SendStreamStats is SendStream that also collects the token usage and
// speed the LobeHub stream's `usage` and `speed` events report for the
// reply: onStats (when not nil) is called with the stats collected so far
// after each event that changes them, and the returned Stats holds the
// values collected when the call ends, also after a stream error or a
// cancelled context. A malformed payload is ignored; a raw choices-delta
// stream without these events carries none. A 401 answer refreshes the
// access token once through the auth service and retries the request.
func (s *Service) SendStreamStats(ctx context.Context, agent Agent, history []Message, userText string, onText, onReasoning func(string), onStats func(Stats)) (Stats, error) {
	return s.SendStreamTools(ctx, agent, history, userText, onText, onReasoning, onStats, nil)
}

// SendStreamTools is SendStreamStats that also reports the tool calls the
// reply streams: the LobeHub stream's `tool_calls` events carry
// StreamToolCallChunkData chunks whose index identifies one call, whose
// function.name names the tool (sent once, first) and whose
// function.arguments is a piece of the arguments string that appends to the
// call's. onToolCalls (when not nil) is called with the calls accumulated so
// far, in first-appearance order, after each event that changes them — the
// call's name set and its arguments appended — and a malformed payload or
// element is ignored. A raw choices-delta stream without the event carries
// no calls. A 401 answer refreshes the access token once through the auth
// service and retries the request.
func (s *Service) SendStreamTools(ctx context.Context, agent Agent, history []Message, userText string, onText, onReasoning func(string), onStats func(Stats), onToolCalls func([]ToolCall)) (Stats, error) {
	if !agent.Configured() {
		return Stats{}, &Error{Message: "no model configured"}
	}
	if s == nil || s.auth == nil {
		return Stats{}, auth.ErrSignedOut
	}
	var stats Stats
	err := s.attempt(ctx, agent, history, userText, onText, onReasoning, &stats, onStats, onToolCalls)
	var chatErr *Error
	if err != nil && errors.As(err, &chatErr) && chatErr.Status == http.StatusUnauthorized && ctx.Err() == nil {
		if rerr := s.auth.Refresh(ctx); rerr != nil {
			return stats, rerr
		}
		stats = Stats{}
		err = s.attempt(ctx, agent, history, userText, onText, onReasoning, &stats, onStats, onToolCalls)
	}
	return stats, err
}

// attempt gets a currently valid access token and requests the chat route
// with it, streaming the reply's answer to onText, its reasoning to
// onReasoning, its tool calls to onToolCalls and collecting its usage and
// speed into stats.
func (s *Service) attempt(ctx context.Context, agent Agent, history []Message, userText string, onText, onReasoning func(string), stats *Stats, onStats func(Stats), onToolCalls func([]ToolCall)) error {
	token, err := s.auth.AccessToken(ctx)
	if err != nil {
		return err
	}
	body, err := json.Marshal(newRequest(agent, messages(agent, history, userText)))
	if err != nil {
		return &Error{Cause: err}
	}
	endpoint := strings.TrimRight(s.auth.ServerURL(), "/") + "/webapi/chat/" + url.PathEscape(agent.Provider)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return &Error{Cause: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return &Error{Cause: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return responseError(resp)
	}
	return readStream(ctx, resp.Body, onText, onReasoning, stats, onStats, onToolCalls)
}

// responseError builds the error for a non-2xx answer: the HTTP status and
// what the server's JSON error body said (error.message / errorType, or a
// plain message), with a short excerpt when the body is not the expected
// envelope.
func responseError(resp *http.Response) *Error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	e := &Error{Status: resp.StatusCode}
	parseErrorBody(body, e)
	return e
}

// errorEnvelope is the error body the chat route answers with: errorType
// beside either an error object (message), a message, or a body object.
type errorEnvelope struct {
	ErrorType string          `json:"errorType"`
	Error     json.RawMessage `json:"error"`
	Message   string          `json:"message"`
	Body      json.RawMessage `json:"body"`
}

// parseErrorBody reads the server's error body into e: the error type and
// message from error.message / errorType (also body.error.message,
// body.message or a plain message string), or an excerpt of a body that is
// not JSON.
func parseErrorBody(body []byte, e *Error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return
	}
	var plain string
	if json.Unmarshal(body, &plain) == nil {
		if e.Message == "" {
			e.Message = strings.TrimSpace(plain)
		}
		return
	}
	var env errorEnvelope
	if json.Unmarshal(body, &env) == nil {
		if e.ErrorType == "" {
			e.ErrorType = strings.TrimSpace(env.ErrorType)
		}
		if e.Message == "" {
			e.Message = messageOf(env.Error)
		}
		if e.Message == "" {
			e.Message = strings.TrimSpace(env.Message)
		}
		if e.Message == "" {
			e.Message = messageOf(env.Body)
		}
		if e.ErrorType == "" {
			e.ErrorType = errorTypeOf(env.Error)
		}
		if e.ErrorType == "" {
			e.ErrorType = errorTypeOf(env.Body)
		}
		if e.Message == "" && e.ErrorType == "" {
			e.Message = excerpt(body)
		}
		return
	}
	if e.Message == "" {
		e.Message = excerpt(body)
	}
}

// messageOf reads the message of an error value: a string, or an object
// with message or error.message.
func messageOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var obj struct {
		Message string          `json:"message"`
		Error   json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		if msg := strings.TrimSpace(obj.Message); msg != "" {
			return msg
		}
		return messageOf(obj.Error)
	}
	return ""
}

// errorTypeOf reads an errorType (or type) field of an error value.
func errorTypeOf(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var obj struct {
		ErrorType string `json:"errorType"`
		Type      string `json:"type"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		if t := strings.TrimSpace(obj.ErrorType); t != "" {
			return t
		}
		return strings.TrimSpace(obj.Type)
	}
	return ""
}

// excerpt returns a short single-line excerpt of a body that is not the
// expected JSON: at most 200 runes.
func excerpt(body []byte) string {
	text := strings.Join(strings.Fields(string(body)), " ")
	runes := []rune(text)
	if len(runes) > 200 {
		text = string(runes[:200]) + "…"
	}
	return text
}
