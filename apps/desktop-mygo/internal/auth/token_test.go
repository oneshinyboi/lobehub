package auth

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAccessTokenFresh checks that a signed-in service hands out its access
// token without calling the token endpoint while the token is fresh.
func TestAccessTokenFresh(t *testing.T) {
	h := newHarness(t)
	h.store.mu.Lock()
	h.store.tokens = Tokens{
		AccessToken:  "access-fresh",
		RefreshToken: "refresh-1",
		ExpiresAt:    h.clock.Now().Add(time.Hour),
	}
	h.store.stored = true
	h.store.mu.Unlock()
	h.svc.Load()

	token, err := h.svc.AccessToken(context.Background())
	if err != nil {
		t.Fatalf("AccessToken: %v", err)
	}
	if token != "access-fresh" {
		t.Errorf("token = %q, want access-fresh", token)
	}
	if _, calls := h.stub.calls(); calls != 0 {
		t.Errorf("token endpoint called %d times, want 0 for a fresh token", calls)
	}
}

// TestAccessTokenRefreshesWithinBuffer checks that a token within the
// refresh buffer is refreshed through the token endpoint before it is
// handed out, and the store updated.
func TestAccessTokenRefreshesWithinBuffer(t *testing.T) {
	h := newHarness(t)
	h.store.mu.Lock()
	h.store.tokens = Tokens{
		AccessToken:  "old-access",
		RefreshToken: "old-refresh",
		ExpiresAt:    h.clock.Now().Add(5 * time.Minute),
	}
	h.store.stored = true
	h.store.mu.Unlock()
	h.svc.Load()

	token, err := h.svc.AccessToken(context.Background())
	if err != nil {
		t.Fatalf("AccessToken: %v", err)
	}
	if token != "access-2" {
		t.Errorf("token = %q, want the refreshed access-2", token)
	}
	form := h.stub.lastTokenForm()
	if form == nil {
		t.Fatal("no token request")
	}
	if got := form.Get("grant_type"); got != "refresh_token" {
		t.Errorf("refresh grant_type = %q, want refresh_token", got)
	}
	if got := form.Get("refresh_token"); got != "old-refresh" {
		t.Errorf("refresh refresh_token = %q, want old-refresh", got)
	}
	tokens, ok := h.store.get()
	if !ok || tokens.AccessToken != "access-2" || tokens.RefreshToken != "refresh-2" {
		t.Errorf("stored tokens = %+v, %v; want access-2/refresh-2", tokens, ok)
	}
	if st := h.svc.State(); st.Phase != SignedIn || st.Error != "" {
		t.Errorf("state after refresh = %+v, want signed in without error", st)
	}

	// The refreshed token is fresh now: asking again refreshes nothing.
	if _, err := h.svc.AccessToken(context.Background()); err != nil {
		t.Fatalf("second AccessToken: %v", err)
	}
	if _, calls := h.stub.calls(); calls != 1 {
		t.Errorf("token endpoint called %d times, want 1", calls)
	}
}

// TestAccessTokenSignedOut checks that AccessToken errors with ErrSignedOut
// while the app is signed out.
func TestAccessTokenSignedOut(t *testing.T) {
	h := newHarness(t)
	h.svc.Load()

	token, err := h.svc.AccessToken(context.Background())
	if !errors.Is(err, ErrSignedOut) {
		t.Errorf("AccessToken error = %v, want ErrSignedOut", err)
	}
	if token != "" {
		t.Errorf("token = %q, want none while signed out", token)
	}
	if _, calls := h.stub.calls(); calls != 0 {
		t.Errorf("token endpoint called %d times, want 0", calls)
	}
}

// TestAccessTokenRefreshFailure checks the two refresh failures of the
// accessor: a transient failure returns an error while the app stays signed
// in with the inline error, and a non-retryable one returns an error and
// signs the app out with the session-expired message.
func TestAccessTokenRefreshFailure(t *testing.T) {
	t.Run("transient", func(t *testing.T) {
		h := newHarness(t)
		h.store.mu.Lock()
		h.store.tokens = Tokens{
			AccessToken:  "old-access",
			RefreshToken: "old-refresh",
			ExpiresAt:    h.clock.Now().Add(time.Minute),
		}
		h.store.stored = true
		h.store.mu.Unlock()
		h.stub.mu.Lock()
		h.stub.tokenStatus = http.StatusServiceUnavailable
		h.stub.tokenError = "temporarily_unavailable"
		h.stub.mu.Unlock()
		h.svc.Load()

		token, err := h.svc.AccessToken(context.Background())
		if err == nil {
			t.Fatal("AccessToken succeeded on an HTTP 503 refresh")
		}
		if token != "" {
			t.Errorf("token = %q, want none on a failed refresh", token)
		}
		st := h.svc.State()
		if st.Phase != SignedIn {
			t.Errorf("state = %+v, want still signed in after a transient failure", st)
		}
		if st.Error == "" {
			t.Error("no inline error after a failed refresh")
		}
	})

	t.Run("non-retryable", func(t *testing.T) {
		h := newHarness(t)
		h.store.mu.Lock()
		h.store.tokens = Tokens{
			AccessToken:  "old-access",
			RefreshToken: "old-refresh",
			ExpiresAt:    h.clock.Now().Add(time.Minute),
		}
		h.store.stored = true
		h.store.mu.Unlock()
		h.stub.mu.Lock()
		h.stub.tokenStatus = http.StatusBadRequest
		h.stub.tokenError = "invalid_grant"
		h.stub.mu.Unlock()
		h.svc.Load()

		token, err := h.svc.AccessToken(context.Background())
		if err == nil {
			t.Fatal("AccessToken succeeded on invalid_grant")
		}
		if token != "" {
			t.Errorf("token = %q, want none after invalid_grant", token)
		}
		st := h.svc.State()
		if st.Phase != SignedOut || !strings.Contains(st.Error, "expired") {
			t.Errorf("state = %+v, want signed out with the session-expired message", st)
		}
		if _, ok := h.store.get(); ok {
			t.Error("the tokens were kept after invalid_grant")
		}
	})
}

// TestAccessTokenNeverWrittenToFiles checks that handing out a token (and
// refreshing it) writes no token to config.json or any other file.
func TestAccessTokenNeverWrittenToFiles(t *testing.T) {
	h := newHarness(t)
	h.store.mu.Lock()
	h.store.tokens = Tokens{
		AccessToken:  "old-access",
		RefreshToken: "old-refresh",
		ExpiresAt:    h.clock.Now().Add(5 * time.Minute),
	}
	h.store.stored = true
	h.store.mu.Unlock()
	h.svc.Load()

	token, err := h.svc.AccessToken(context.Background())
	if err != nil {
		t.Fatalf("AccessToken: %v", err)
	}
	if token == "" {
		t.Fatal("AccessToken returned no token")
	}

	dir := filepath.Dir(h.cfgPath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read config dir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("the config directory is empty")
	}
	secrets := []string{"old-access", "old-refresh", "access-2", "refresh-2", token}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		for _, secret := range secrets {
			if strings.Contains(string(data), secret) {
				t.Errorf("file %s holds the token %q", e.Name(), secret)
			}
		}
	}
}
