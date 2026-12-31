package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth/authtest"
)

// memStore is an in-memory auth.SecretStore for the app tests; the real OS
// credential store is covered in package auth.
type memStore struct {
	mu     sync.Mutex
	tokens auth.Tokens
	stored bool
}

func (m *memStore) Load() (auth.Tokens, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.stored {
		return auth.Tokens{}, nil
	}
	return m.tokens, nil
}

func (m *memStore) Save(t auth.Tokens) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens, m.stored = t, true
	return nil
}

func (m *memStore) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens, m.stored = auth.Tokens{}, false
	return nil
}

func (m *memStore) get() (auth.Tokens, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tokens, m.stored
}

// eventually pumps the tester's frames until cond holds, failing after five
// seconds.
func eventually(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		tt.Frame()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; texts %q", what, tt.Texts())
		}
		time.Sleep(time.Millisecond)
	}
}

// TestAppSignInWiring checks the app's sign-in end to end through the shell:
// the default server when the user has no config, signing in against an
// in-process OIDC server, config.json written under the temp user data
// directory with the normalized server URL and no token, tokens in the
// store, a second app signed in on start, and Sign out clearing the tokens
// while keeping the server URL.
func TestAppSignInWiring(t *testing.T) {
	userData := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, userData)

	stub := authtest.NewServer()
	t.Cleanup(stub.Close)
	store := &memStore{}
	opts := auth.Options{
		Store:        store,
		OpenExternal: stub.Open,
		Getenv:       func(string) string { return "" },
		PollInterval: 5 * time.Millisecond,
		PollTimeout:  5 * time.Second,
	}

	a := NewWith(opts)
	t.Cleanup(a.Stop)
	if st := a.Auth.State(); st.Phase != auth.SignedOut || st.ServerURL != auth.DefaultServerURL {
		t.Fatalf("fresh app state = %+v, want signed out on %s", st, auth.DefaultServerURL)
	}
	tt := ui.NewTester(a.Shell.View, DefaultWidth, DefaultHeight)
	t.Cleanup(tt.Close)
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if !tt.HasText(auth.DefaultServerURL) {
		t.Errorf("default server URL not in the field; texts %q", tt.Texts())
	}

	if err := tt.Click("Server URL"); err != nil {
		t.Fatalf("focus Server URL: %v", err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(stub.URL() + "/")
	if err := tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	if !tt.HasText("Browser opened") {
		t.Fatalf("waiting phase text missing; texts %q", tt.Texts())
	}
	eventually(t, tt, "handoff polling", func() bool { return stub.HandoffCalls() >= 1 })

	stub.Ready(true)
	eventually(t, tt, "signed in", func() bool { return tt.HasText("Signed in to " + stub.URL()) })

	// config.json is in the user data directory, with the normalized server
	// URL and no token.
	cfgPath := filepath.Join(userData, auth.ConfigFileName)
	cfg, err := auth.LoadConfig(cfgPath)
	if err != nil || cfg.ServerURL != stub.URL() {
		t.Fatalf("config at %s = %+v, %v; want %s", cfgPath, cfg, err, stub.URL())
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if strings.Contains(string(data), "access-1") || strings.Contains(string(data), "refresh-1") {
		t.Errorf("config.json holds a token: %s", data)
	}
	if tokens, ok := store.get(); !ok || tokens.AccessToken != "access-1" || tokens.RefreshToken != "refresh-1" {
		t.Errorf("store = %+v, %v; want access-1/refresh-1", tokens, ok)
	}

	// A second app from the same user data directory and store starts
	// signed in on the saved server.
	a2 := NewWith(opts)
	t.Cleanup(a2.Stop)
	if st := a2.Auth.State(); st.Phase != auth.SignedIn || st.ServerURL != stub.URL() {
		t.Fatalf("second app state = %+v, want signed in on %s", st, stub.URL())
	}
	tt2 := ui.NewTester(a2.Shell.View, DefaultWidth, DefaultHeight)
	t.Cleanup(tt2.Close)
	if err := tt2.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if !tt2.HasText("Signed in to " + stub.URL()) {
		t.Errorf("second app not shown signed in; texts %q", tt2.Texts())
	}

	// Sign out clears the tokens and keeps the server URL in config.json.
	if err := tt2.Click("Sign out"); err != nil {
		t.Fatalf("click Sign out: %v", err)
	}
	if _, ok := store.get(); ok {
		t.Error("tokens kept after Sign out")
	}
	if cfg, err := auth.LoadConfig(cfgPath); err != nil || cfg.ServerURL != stub.URL() {
		t.Errorf("config after Sign out = %+v, %v; want the server URL kept", cfg, err)
	}
	if st := a2.Auth.State(); st.Phase != auth.SignedOut || st.ServerURL != stub.URL() {
		t.Errorf("state after Sign out = %+v, want signed out on %s", st, stub.URL())
	}
	if !tt2.HasText(stub.URL()) {
		t.Errorf("signed-out shell lost the server URL; texts %q", tt2.Texts())
	}

	// A third app starts signed out but on the saved server.
	a3 := NewWith(opts)
	t.Cleanup(a3.Stop)
	if st := a3.Auth.State(); st.Phase != auth.SignedOut || st.ServerURL != stub.URL() {
		t.Errorf("third app state = %+v, want signed out on the saved server %s", st, stub.URL())
	}
}

// TestAppStartRefreshesNearExpiry checks that Start refreshes a stored
// access token that is within ten minutes of expiry.
func TestAppStartRefreshesNearExpiry(t *testing.T) {
	userData := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, userData)

	stub := authtest.NewServer()
	t.Cleanup(stub.Close)
	store := &memStore{}
	if err := store.Save(auth.Tokens{
		AccessToken:  "old-access",
		RefreshToken: "old-refresh",
		ExpiresAt:    time.Now().Add(5 * time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveConfig(filepath.Join(userData, auth.ConfigFileName), auth.Config{ServerURL: stub.URL()}); err != nil {
		t.Fatal(err)
	}
	a := NewWith(auth.Options{
		Store:        store,
		OpenExternal: stub.Open,
		Getenv:       func(string) string { return "" },
	})
	t.Cleanup(a.Stop)
	if st := a.Auth.State(); st.Phase != auth.SignedIn {
		t.Fatalf("state = %+v, want signed in from the stored tokens", st)
	}
	a.Start()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if tokens, ok := store.get(); ok && tokens.AccessToken == "access-2" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Start did not refresh the near-expiry token; store %+v", store.tokens)
		}
		time.Sleep(time.Millisecond)
	}
	forms := stub.TokenForms()
	if len(forms) != 1 || forms[0].Get("grant_type") != "refresh_token" {
		t.Errorf("token forms = %v, want one refresh_token grant", forms)
	}
}
