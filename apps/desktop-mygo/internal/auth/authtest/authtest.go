// Package authtest is an in-process OIDC server for tests of the sign-in
// flow: it captures the authorization URL the app opens, answers the handoff
// endpoint (404 until released) with the code and state, and answers the
// token endpoint, or fails it on request.
package authtest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
)

// Server is the OIDC server of a LobeHub server.
type Server struct {
	mu  sync.Mutex
	srv *httptest.Server

	// state is the state of the last authorization URL opened.
	state string
	// ready makes the handoff answer the payload; until it is true the
	// handoff answers 404.
	ready bool
	// badState, when set, is the state the handoff payload carries instead
	// of the authorization URL's.
	badState string
	// failure, when non-zero, is the HTTP status the token endpoint answers
	// with the OIDC error code and description.
	failure int
	errCode string
	errDesc string
	// incomplete makes the token endpoint omit the refresh token.
	incomplete bool

	authURLs []string
	handoffs []url.Values
	tokens   []url.Values

	// gate, when non-nil, holds every token reply until it is closed.
	gate chan struct{}
}

// NewServer starts an OIDC server; call Close when done.
func NewServer() *Server {
	s := &Server{}
	s.srv = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// Close stops the server.
func (s *Server) Close() { s.srv.Close() }

// URL is the server's URL, e.g. http://127.0.0.1:41234.
func (s *Server) URL() string { return s.srv.URL }

// Open captures an authorization URL as the browser would, recording its
// state for the handoff payload. Use it as the auth service's OpenExternal.
func (s *Server) Open(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.authURLs = append(s.authURLs, raw)
	s.state = u.Query().Get("state")
	s.mu.Unlock()
	return nil
}

// AuthURLs returns the authorization URLs opened, in order.
func (s *Server) AuthURLs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.authURLs...)
}

// Ready makes the handoff endpoint answer the current sign-in with the code
// and state; before it is called (or after ResetHandoff) it answers 404.
func (s *Server) Ready(ready bool) {
	s.mu.Lock()
	s.ready = ready
	s.mu.Unlock()
}

// BadState makes the handoff payload carry state instead of the sign-in's own.
func (s *Server) BadState(state string) {
	s.mu.Lock()
	s.badState = state
	s.mu.Unlock()
}

// FailToken makes the token endpoint answer status with the OIDC error code
// and description; status 0 makes it succeed.
func (s *Server) FailToken(status int, code, desc string) {
	s.mu.Lock()
	s.failure, s.errCode, s.errDesc = status, code, desc
	if status != 0 {
		s.incomplete = false
	}
	s.mu.Unlock()
}

// Incomplete makes a successful token reply omit the refresh token.
func (s *Server) Incomplete(on bool) {
	s.mu.Lock()
	s.incomplete = on
	if on {
		s.failure = 0
	}
	s.mu.Unlock()
}

// HoldToken makes the token endpoint wait to answer until ReleaseToken is
// called, so a test can see the verifying state.
func (s *Server) HoldToken() {
	s.mu.Lock()
	s.gate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseToken lets held token replies through.
func (s *Server) ReleaseToken() {
	s.mu.Lock()
	gate := s.gate
	s.gate = nil
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// HandoffCalls returns how many handoff requests were made.
func (s *Server) HandoffCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.handoffs)
}

// TokenForms returns the forms posted to the token endpoint, in order.
func (s *Server) TokenForms() []url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]url.Values, len(s.tokens))
	for i, f := range s.tokens {
		out[i] = url.Values{}
		for k, v := range f {
			out[i][k] = append([]string(nil), v...)
		}
	}
	return out
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/oidc/handoff":
		s.mu.Lock()
		defer s.mu.Unlock()
		s.handoffs = append(s.handoffs, r.URL.Query())
		if !s.ready {
			http.Error(w, "not ready", http.StatusNotFound)
			return
		}
		state := s.state
		if s.badState != "" {
			state = s.badState
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data":    map[string]any{"payload": map[string]any{"code": "the-code", "state": state}},
		})
	case "/oidc/token":
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		gate := s.gate
		s.mu.Unlock()
		if gate != nil {
			<-gate
		}
		s.mu.Lock()
		s.tokens = append(s.tokens, r.PostForm)
		failure, code, desc, incomplete := s.failure, s.errCode, s.errDesc, s.incomplete
		access, refresh := "access-1", "refresh-1"
		if r.PostForm.Get("grant_type") == "refresh_token" {
			access, refresh = "access-2", "refresh-2"
		}
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if failure != 0 {
			w.WriteHeader(failure)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "error_description": desc})
			return
		}
		body := map[string]any{
			"access_token":  access,
			"refresh_token": refresh,
			"expires_in":    3600,
		}
		if incomplete {
			delete(body, "refresh_token")
		}
		_ = json.NewEncoder(w).Encode(body)
	}
}
