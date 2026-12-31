package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/egoist/mygo"
)

// The keys the tokens are kept under in the OS credential store. They are
// accounts of the app in the store's schema, as keytar names them.
const (
	KeyAccessToken  = "auth.access_token"
	KeyRefreshToken = "auth.refresh_token"
	KeyExpiresAt    = "auth.expires_at"
)

// Tokens is an OIDC token pair and, when the server sent an expiry, when the
// access token expires.
type Tokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
}

// SecretStore keeps the sign-in tokens. The app uses Secrets, the OS
// credential store through mygo.Secrets; tests use their own.
type SecretStore interface {
	// Load returns the stored tokens, or the zero value when none are stored.
	Load() (Tokens, error)
	// Save stores the tokens, replacing what was stored.
	Save(Tokens) error
	// Clear removes the stored tokens. Removing missing tokens is not an error.
	Clear() error
}

// Secrets keeps the tokens in the OS credential store through mygo.Secrets:
// the login keychain on macOS, the Secret Service on Linux and the Credential
// Manager on Windows. Tokens are never written to a file, a log or the
// config.
type Secrets struct{}

// Load reads the access and refresh tokens and the access token's expiry,
// all of which must be present for a stored session.
func (Secrets) Load() (Tokens, error) {
	access, err := mygo.Secrets.Get(KeyAccessToken)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return Tokens{}, nil
	}
	if err != nil {
		return Tokens{}, fmt.Errorf("access token: %w", err)
	}
	refresh, err := mygo.Secrets.Get(KeyRefreshToken)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return Tokens{}, nil
	}
	if err != nil {
		return Tokens{}, fmt.Errorf("refresh token: %w", err)
	}
	if len(access) == 0 || len(refresh) == 0 {
		return Tokens{}, nil
	}
	tokens := Tokens{AccessToken: string(access), RefreshToken: string(refresh)}
	if raw, err := mygo.Secrets.Get(KeyExpiresAt); err == nil {
		if secs, err := strconv.ParseInt(string(raw), 10, 64); err == nil {
			tokens.ExpiresAt = time.Unix(secs, 0).UTC()
		}
	}
	return tokens, nil
}

// Save stores the access and refresh tokens and the access token's expiry.
func (Secrets) Save(tokens Tokens) error {
	if err := mygo.Secrets.Set(KeyAccessToken, []byte(tokens.AccessToken)); err != nil {
		return fmt.Errorf("access token: %w", err)
	}
	if err := mygo.Secrets.Set(KeyRefreshToken, []byte(tokens.RefreshToken)); err != nil {
		_ = (Secrets{}).Clear()
		return fmt.Errorf("refresh token: %w", err)
	}
	if tokens.ExpiresAt.IsZero() {
		if err := mygo.Secrets.Delete(KeyExpiresAt); err != nil {
			return fmt.Errorf("expiry: %w", err)
		}
		return nil
	}
	expires := strconv.FormatInt(tokens.ExpiresAt.Unix(), 10)
	if err := mygo.Secrets.Set(KeyExpiresAt, []byte(expires)); err != nil {
		_ = (Secrets{}).Clear()
		return fmt.Errorf("expiry: %w", err)
	}
	return nil
}

// Clear deletes the stored tokens.
func (Secrets) Clear() error {
	var first error
	for _, key := range []string{KeyAccessToken, KeyRefreshToken, KeyExpiresAt} {
		if err := mygo.Secrets.Delete(key); err != nil && first == nil {
			first = err
		}
	}
	return first
}
