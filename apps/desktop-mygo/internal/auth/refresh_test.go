package auth

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLoadStoredTokensMeansSignedIn checks that tokens already in the
// credential store make the app signed in on start, with the saved server
// URL.
func TestLoadStoredTokensMeansSignedIn(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, ConfigFileName)
	if err := SaveConfig(cfgPath, Config{ServerURL: "https://chat.example.com/"}); err != nil {
		t.Fatal(err)
	}
	store := &memStore{}
	if err := store.Save(Tokens{AccessToken: "a", RefreshToken: "r"}); err != nil {
		t.Fatal(err)
	}
	svc := New(Options{ConfigPath: cfgPath, Store: store, Getenv: func(string) string { return "" }})
	defer svc.Close()
	if st := svc.State(); st.Phase != SignedOut || st.ServerURL != "https://chat.example.com" {
		t.Errorf("before Load: %+v, want signed out on the saved server", st)
	}
	svc.Load()
	st := svc.State()
	if st.Phase != SignedIn || st.ServerURL != "https://chat.example.com" || st.Error != "" {
		t.Errorf("after Load: %+v, want signed in on https://chat.example.com", st)
	}
}

// TestRefreshNearExpiry checks that an access token within ten minutes of
// expiry is refreshed with grant_type=refresh_token, and the store updated.
func TestRefreshNearExpiry(t *testing.T) {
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
	if st := h.svc.State(); st.Phase != SignedIn {
		t.Fatalf("state = %+v, want signed in", st)
	}
	if err := h.svc.RefreshIfNeeded(context.Background()); err != nil {
		t.Fatalf("RefreshIfNeeded: %v", err)
	}
	form := h.stub.lastTokenForm()
	if form == nil {
		t.Fatal("no token request")
	}
	want := map[string]string{
		"client_id":     "lobehub-desktop",
		"grant_type":    "refresh_token",
		"refresh_token": "old-refresh",
	}
	for key, val := range want {
		if got := form.Get(key); got != val {
			t.Errorf("refresh form %s = %q, want %q", key, got, val)
		}
	}
	tokens, ok := h.store.get()
	if !ok {
		t.Fatal("tokens removed from the store")
	}
	if tokens.AccessToken != "access-2" || tokens.RefreshToken != "refresh-2" {
		t.Errorf("stored tokens = %q/%q, want access-2/refresh-2", tokens.AccessToken, tokens.RefreshToken)
	}
	if wantExpiry := h.clock.Now().Add(time.Hour); !tokens.ExpiresAt.Equal(wantExpiry) {
		t.Errorf("ExpiresAt = %v, want %v", tokens.ExpiresAt, wantExpiry)
	}
	if st := h.svc.State(); st.Phase != SignedIn || st.Error != "" {
		t.Errorf("state after refresh = %+v, want signed in without error", st)
	}
}

// TestRefreshNotNeeded checks that a fresh token, or one without an expiry,
// is not refreshed.
func TestRefreshNotNeeded(t *testing.T) {
	for _, expiresAt := range []time.Time{{}, newFakeClock().Now().Add(11 * time.Minute)} {
		h := newHarness(t)
		h.store.mu.Lock()
		h.store.tokens = Tokens{AccessToken: "old", RefreshToken: "old-refresh", ExpiresAt: expiresAt}
		h.store.stored = true
		h.store.mu.Unlock()
		h.svc.Load()
		if err := h.svc.RefreshIfNeeded(context.Background()); err != nil {
			t.Fatalf("RefreshIfNeeded: %v", err)
		}
		if _, token := h.stub.calls(); token != 0 {
			t.Errorf("expiry %v: token endpoint called %d times, want 0", expiresAt, token)
		}
		if tokens, _ := h.store.get(); tokens.AccessToken != "old" {
			t.Errorf("expiry %v: tokens changed to %+v", expiresAt, tokens)
		}
	}
}

// TestRefreshNonRetryableSignsOut checks that a non-retryable refresh failure
// (invalid_grant) deletes the tokens and returns to signed out.
func TestRefreshNonRetryableSignsOut(t *testing.T) {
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

	err := h.svc.RefreshIfNeeded(context.Background())
	if err == nil {
		t.Fatal("RefreshIfNeeded succeeded on invalid_grant")
	}
	st := h.svc.State()
	if st.Phase != SignedOut {
		t.Errorf("state = %+v, want signed out", st)
	}
	if !strings.Contains(st.Error, "expired") {
		t.Errorf("error = %q, want the session-expired message", st.Error)
	}
	if _, ok := h.store.get(); ok {
		t.Error("the tokens were kept after invalid_grant")
	}
}

// TestRefreshMissingTokensSignsOut checks that a refresh reply without a
// refresh token is treated as non-retryable too.
func TestRefreshMissingTokensSignsOut(t *testing.T) {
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
	h.stub.incomplete = true
	h.stub.mu.Unlock()
	h.svc.Load()

	if err := h.svc.RefreshIfNeeded(context.Background()); err == nil {
		t.Fatal("RefreshIfNeeded succeeded with missing tokens")
	}
	st := h.svc.State()
	if st.Phase != SignedOut {
		t.Errorf("state = %+v, want signed out", st)
	}
	if _, ok := h.store.get(); ok {
		t.Error("the tokens were kept after a missing-token reply")
	}
}

// TestRefreshRetryableKeepsTokens checks that a transient refresh failure
// keeps the session and shows the error inline, and that a later refresh
// succeeds and clears it.
func TestRefreshRetryableKeepsTokens(t *testing.T) {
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

	if err := h.svc.RefreshIfNeeded(context.Background()); err == nil {
		t.Fatal("RefreshIfNeeded succeeded on HTTP 503")
	}
	st := h.svc.State()
	if st.Phase != SignedIn {
		t.Errorf("state = %+v, want still signed in after a transient error", st)
	}
	if st.Error == "" {
		t.Error("no inline error after a failed refresh")
	}
	if tokens, ok := h.store.get(); !ok || tokens.AccessToken != "old-access" {
		t.Errorf("tokens = %+v, %v; want the stored old tokens kept", tokens, ok)
	}

	h.stub.mu.Lock()
	h.stub.tokenStatus = 0
	h.stub.mu.Unlock()
	if err := h.svc.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	st = h.svc.State()
	if st.Phase != SignedIn || st.Error != "" {
		t.Errorf("state after retry = %+v, want signed in without error", st)
	}
	if tokens, _ := h.store.get(); tokens.AccessToken != "access-2" {
		t.Errorf("tokens = %+v, want access-2 after the retry", tokens)
	}
}

// TestSignOutKeepsServerURL checks that Sign out clears the tokens and keeps
// the server URL in the config.
func TestSignOutKeepsServerURL(t *testing.T) {
	h := newHarness(t)
	h.store.mu.Lock()
	h.store.tokens = Tokens{AccessToken: "a", RefreshToken: "r"}
	h.store.stored = true
	h.store.mu.Unlock()
	h.svc.Load()
	if st := h.svc.State(); st.Phase != SignedIn {
		t.Fatalf("state = %+v, want signed in", st)
	}
	if err := h.svc.SignOut(); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	st := h.svc.State()
	if st.Phase != SignedOut || st.Error != "" {
		t.Errorf("state = %+v, want signed out without error", st)
	}
	if st.ServerURL != h.stub.srv.URL {
		t.Errorf("ServerURL after sign out = %q, want %q kept", st.ServerURL, h.stub.srv.URL)
	}
	if _, ok := h.store.get(); ok {
		t.Error("tokens kept after sign out")
	}
	cfg, err := LoadConfig(h.cfgPath)
	if err != nil || cfg.ServerURL != h.stub.srv.URL {
		t.Errorf("config after sign out = %+v, %v; want the server URL kept", cfg, err)
	}
}
