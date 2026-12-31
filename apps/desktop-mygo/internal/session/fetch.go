package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/workspaces"
)

// snapshot is what one load reads from the server: the first workspace's
// name and the first page of agents, in server order.
type snapshot struct {
	workspaceName string
	agents        []agents.Agent
}

// errUnauthorized marks a 401 answer: the access token was refused.
var errUnauthorized = errors.New("unauthorized")

// unauthorizedError is a 401 answer for one of the lists. It matches
// errUnauthorized for errors.Is, so a load can tell it may refresh the
// token and retry once; its message is what a 401 that stays is shown as.
type unauthorizedError struct{ what string }

func (e *unauthorizedError) Error() string {
	return "Could not load " + e.what + ": HTTP 401 Unauthorized: the access token was refused"
}

// Unwrap makes errors.Is(err, errUnauthorized) hold.
func (e *unauthorizedError) Unwrap() error { return errUnauthorized }

// fetch requests the first page of workspaces and the agents with token
// through the generated REST clients, sending Authorization: Bearer <token>
// with each. A 401 answer is an *unauthorizedError, which matches
// errUnauthorized; any other failure is a *loadError. The first page is
// enough: hasMore and the cursors are ignored.
func (m *Manager) fetch(ctx context.Context, server, token string) (snapshot, error) {
	bearer := func(_ context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Bearer "+token)
		return nil
	}

	wsClient, err := workspaces.NewClientWithResponses(server,
		workspaces.WithHTTPClient(m.httpClient),
		workspaces.WithRequestEditorFn(bearer))
	if err != nil {
		return snapshot{}, &loadError{what: "workspaces", cause: err}
	}
	wsResp, err := wsClient.WorkspacesListWithResponse(ctx, nil)
	if err != nil {
		return snapshot{}, &loadError{what: "workspaces", cause: err}
	}
	switch {
	case wsResp.StatusCode() == http.StatusUnauthorized:
		return snapshot{}, &unauthorizedError{what: "workspaces"}
	case wsResp.StatusCode() != http.StatusOK || wsResp.JSON200 == nil:
		return snapshot{}, responseError("workspaces", wsResp.StatusCode(), wsResp.Body)
	}

	agClient, err := agents.NewClientWithResponses(server,
		agents.WithHTTPClient(m.httpClient),
		agents.WithRequestEditorFn(bearer))
	if err != nil {
		return snapshot{}, &loadError{what: "agents", cause: err}
	}
	agResp, err := agClient.AgentsListWithResponse(ctx, nil)
	if err != nil {
		return snapshot{}, &loadError{what: "agents", cause: err}
	}
	switch {
	case agResp.StatusCode() == http.StatusUnauthorized:
		return snapshot{}, &unauthorizedError{what: "agents"}
	case agResp.StatusCode() != http.StatusOK || agResp.JSON200 == nil:
		return snapshot{}, responseError("agents", agResp.StatusCode(), agResp.Body)
	}

	snap := snapshot{agents: agResp.JSON200.Data.Agents}
	if items := wsResp.JSON200.Data.Items; len(items) > 0 {
		snap.workspaceName = items[0].Name
	}
	return snap, nil
}

// loadError is a failed request of the workspace or agent list.
type loadError struct {
	// what is the list that could not be loaded: "workspaces" or "agents".
	what string
	// status is the HTTP status the server answered, or 0 when there was no
	// HTTP answer.
	status int
	// message is the server's message, when it sent one.
	message string
	// cause is the underlying failure of a request that got no answer, or a
	// 200 the client could not read.
	cause error
}

// Error says what could not be loaded and why.
func (e *loadError) Error() string {
	msg := "Could not load " + e.what
	if e.status != 0 {
		msg += fmt.Sprintf(": HTTP %d", e.status)
		if text := http.StatusText(e.status); text != "" {
			msg += " " + text
		}
		if e.message != "" {
			msg += ": " + e.message
		}
	}
	if e.cause != nil {
		msg += ": " + e.cause.Error()
	}
	return msg
}

// responseError builds the error for an answer that is not the 200 the
// client expected: the server's message when it sent one, with the HTTP
// status.
func responseError(what string, status int, body []byte) *loadError {
	if status == http.StatusOK {
		return &loadError{what: what, cause: errors.New("the server sent no data")}
	}
	e := &loadError{what: what, status: status}
	var env struct {
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(body, &env) == nil {
		switch {
		case strings.TrimSpace(env.Message) != "":
			e.message = strings.TrimSpace(env.Message)
		case strings.TrimSpace(env.Error) != "":
			e.message = strings.TrimSpace(env.Error)
		}
	}
	return e
}
