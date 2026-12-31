package auth

import (
	"context"
	"errors"
)

// ErrSignedOut is returned when an access token is asked for while the app
// is signed out.
var ErrSignedOut = errors.New("not signed in")

// AccessToken returns a currently valid access token to call the LobeHub
// server's API with. A token within the refresh buffer is refreshed first
// through the same path the background refresh uses (RefreshIfNeeded); it
// returns an error when the app is signed out or the refresh fails. The
// token is never written to a file or a log.
func (s *Service) AccessToken(ctx context.Context) (string, error) {
	s.mu.Lock()
	if s.phase != SignedIn {
		s.mu.Unlock()
		return "", ErrSignedOut
	}
	tokens := s.tokens
	s.mu.Unlock()

	if s.expiringSoon(tokens, s.opts.Now()) {
		if err := s.RefreshIfNeeded(ctx); err != nil {
			return "", err
		}
		s.mu.Lock()
		signedIn := s.phase == SignedIn
		if signedIn {
			tokens = s.tokens
		}
		s.mu.Unlock()
		if !signedIn {
			return "", ErrSignedOut
		}
	}
	if tokens.AccessToken == "" {
		return "", ErrSignedOut
	}
	return tokens.AccessToken, nil
}
