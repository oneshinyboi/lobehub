package sessiontest

import (
	"io"
	"net/http"
)

// This file holds the stub's answer for the chat translate route the
// assistant messages' Translate action calls: POST /api/v1/chat/translate,
// answering the REST envelope {success, data: {translatedText}}, with its
// failure, token and in-flight controls.

// TranslateRequest is one request the translate route
// (POST /api/v1/chat/translate) received.
type TranslateRequest struct {
	Method        string
	Path          string
	ContentType   string
	Authorization string
	Body          []byte
}

// translateControls holds the translate route's controls; Server.mu
// protects them and serveTranslate reads them under it.
type translateControls struct {
	translatedText    string
	failTranslate     int
	failMessage       string
	requireToken      string
	translateGate     chan struct{}
	translateRequests []TranslateRequest
}

// SetTranslatedText sets the translatedText the translate route answers
// with on success: the REST envelope {success: true, data: {translatedText}}.
func (s *Server) SetTranslatedText(text string) {
	s.mu.Lock()
	s.translateControls().translatedText = text
	s.mu.Unlock()
}

// FailTranslate makes the translate route answer status with a REST error
// envelope carrying message; status 0 makes it succeed again.
func (s *Server) FailTranslate(status int, message string) {
	s.mu.Lock()
	c := s.translateControls()
	c.failTranslate, c.failMessage = status, message
	s.mu.Unlock()
}

// RequireTranslateToken makes the translate route answer 401 unless the
// request carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireTranslateToken(token string) {
	s.mu.Lock()
	s.translateControls().requireToken = token
	s.mu.Unlock()
}

// HoldTranslate makes the translate route wait to answer until
// ReleaseTranslate is called, so a test can see a translation in flight.
func (s *Server) HoldTranslate() {
	s.mu.Lock()
	s.translateControls().translateGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseTranslate lets a held translate answer through.
func (s *Server) ReleaseTranslate() {
	s.mu.Lock()
	gate := s.translateControls().translateGate
	s.translateControls().translateGate = nil
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// TranslateRequests returns the translate requests received, in order.
func (s *Server) TranslateRequests() []TranslateRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.translate == nil {
		return nil
	}
	out := make([]TranslateRequest, len(s.translate.translateRequests))
	for i, r := range s.translate.translateRequests {
		r.Body = append([]byte(nil), r.Body...)
		out[i] = r
	}
	return out
}

// translateControls returns the translate route's controls, making them
// when they are missing; the caller holds s.mu.
func (s *Server) translateControls() *translateControls {
	if s.translate == nil {
		s.translate = &translateControls{}
	}
	return s.translate
}

// serveTranslate answers POST /api/v1/chat/translate: it records the
// request, waits while held, enforces the configured token, answers the
// configured failure, and otherwise the REST envelope
// {success: true, timestamp, data: {translatedText}}.
func (s *Server) serveTranslate(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	c := s.translateControls()
	c.translateRequests = append(c.translateRequests, TranslateRequest{
		Method:        r.Method,
		Path:          r.URL.Path,
		ContentType:   r.Header.Get("Content-Type"),
		Authorization: r.Header.Get("Authorization"),
		Body:          body,
	})
	require := c.requireToken
	fail, failMessage := c.failTranslate, c.failMessage
	text := c.translatedText
	gate := c.translateGate
	s.mu.Unlock()

	if gate != nil {
		select {
		case <-gate:
		case <-r.Context().Done():
			return
		}
	}
	if require != "" && r.Header.Get("Authorization") != "Bearer "+require {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "the access token was refused")
		return
	}
	if fail != 0 {
		writeAPIError(w, fail, "internal_error", failMessage)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":   true,
		"timestamp": stamp,
		"data": map[string]any{
			"translatedText": text,
		},
	})
}
