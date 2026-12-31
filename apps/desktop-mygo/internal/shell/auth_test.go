package shell

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth/authtest"
)

// memStore is an in-memory auth.SecretStore for the shell tests; the real
// OS credential store is covered in package auth.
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

// authFixture is a shell wired to a real auth service, an in-process OIDC
// server, an in-memory token store and a temporary config directory.
type authFixture struct {
	stub    *authtest.Server
	store   *memStore
	svc     *auth.Service
	cfgPath string
	shell   *Shell
	tt      *ui.Tester
}

func newAuthFixture(t *testing.T) *authFixture {
	t.Helper()
	stub := authtest.NewServer()
	t.Cleanup(stub.Close)
	store := &memStore{}
	cfgPath := filepath.Join(t.TempDir(), auth.ConfigFileName)
	svc := auth.New(auth.Options{
		ConfigPath:   cfgPath,
		Store:        store,
		OpenExternal: stub.Open,
		Getenv:       func(string) string { return "" },
		PollInterval: 5 * time.Millisecond,
		PollTimeout:  5 * time.Second,
	})
	t.Cleanup(svc.Close)
	sh := NewWithAuth(svc)
	tt := ui.NewTester(sh.View, 1280, 800)
	t.Cleanup(tt.Close)
	return &authFixture{stub: stub, store: store, svc: svc, cfgPath: cfgPath, shell: sh, tt: tt}
}

// openSettings clicks the Settings section and checks the sign-in area.
func (f *authFixture) openSettings(t *testing.T) {
	t.Helper()
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
}

// typeServerURL replaces the server URL field's text, clicking its label to
// focus the field.
func (f *authFixture) typeServerURL(t *testing.T, value string) {
	t.Helper()
	if err := f.tt.Click("Server URL"); err != nil {
		t.Fatalf("focus Server URL: %v", err)
	}
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Type(value)
}

// eventually pumps the tester's frames until cond holds, failing after five
// seconds. The auth flow runs on its own goroutine and posts its state to
// the tester's main thread.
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

// TestShellSignedOutShowsServerURLAndSignIn checks the signed-out sign-in
// area in the Settings section: the server URL field with the default server
// and the Sign in button.
func TestShellSignedOutShowsServerURLAndSignIn(t *testing.T) {
	f := newAuthFixture(t)
	// The sign-in area belongs to Settings: other sections keep their
	// placeholder.
	if !f.tt.HasExactText("Chats placeholder") {
		t.Errorf("Chats placeholder missing; texts %q", f.tt.Texts())
	}
	f.openSettings(t)
	if !f.tt.HasExactText("Settings") {
		t.Errorf("Settings heading missing; texts %q", f.tt.Texts())
	}
	if !f.tt.HasText("Account") {
		t.Errorf("sign-in area title missing; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.Find("Server URL"); !ok {
		t.Errorf("server URL field missing; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.Find("Sign in"); !ok {
		t.Errorf("Sign in button missing; texts %q", f.tt.Texts())
	}
	if !f.tt.HasText(auth.DefaultServerURL) {
		t.Errorf("default server URL %q not in the field; texts %q", auth.DefaultServerURL, f.tt.Texts())
	}
	if f.tt.HasExactText("Settings placeholder") {
		t.Errorf("the placeholder is still shown next to the sign-in area; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSignInStates drives a sign-in through the shell: waiting with a
// Cancel button, then signed in with the server and Sign out, writing the
// config.json and the tokens to the store.
func TestShellSignInStates(t *testing.T) {
	f := newAuthFixture(t)
	f.openSettings(t)
	f.typeServerURL(t, f.stub.URL()+"/")
	if !f.tt.HasText(f.stub.URL()) {
		t.Fatalf("typed server URL not in the field; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}

	// Waiting: the phase text says the browser opened, with Cancel.
	if !f.tt.HasText("Browser opened") || !f.tt.HasText("waiting for authorization") {
		t.Errorf("waiting phase text missing; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.Find("Cancel"); !ok {
		t.Errorf("Cancel button missing while waiting; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Sign out") {
		t.Errorf("Sign out shown while waiting; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "handoff polling", func() bool { return f.stub.HandoffCalls() >= 1 })

	f.stub.Ready(true)
	eventually(t, f.tt, "signed in", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	if _, ok := f.tt.Find("Sign out"); !ok {
		t.Errorf("Sign out button missing when signed in; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.Find("Server URL"); ok {
		t.Errorf("server URL field still shown when signed in; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}

	tokens, ok := f.store.get()
	if !ok || tokens.AccessToken != "access-1" || tokens.RefreshToken != "refresh-1" {
		t.Errorf("stored tokens = %+v, %v; want access-1/refresh-1", tokens, ok)
	}
	cfg, err := auth.LoadConfig(f.cfgPath)
	if err != nil || cfg.ServerURL != f.stub.URL() {
		t.Errorf("config = %+v, %v; want the normalized server %s", cfg, err, f.stub.URL())
	}
	data, err := os.ReadFile(f.cfgPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if strings.Contains(string(data), "access-1") || strings.Contains(string(data), "refresh-1") {
		t.Errorf("config.json holds a token: %s", data)
	}

	// Sign out returns to the signed-out area, clears the tokens and keeps
	// the server URL.
	if err := f.tt.Click("Sign out"); err != nil {
		t.Fatalf("click Sign out: %v", err)
	}
	if f.tt.HasText("Signed in to ") {
		t.Errorf("still shows signed in after Sign out; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.Find("Sign in"); !ok {
		t.Errorf("Sign in button missing after Sign out; texts %q", f.tt.Texts())
	}
	if !f.tt.HasText(f.stub.URL()) {
		t.Errorf("server URL %q not kept after Sign out; texts %q", f.stub.URL(), f.tt.Texts())
	}
	if _, ok := f.store.get(); ok {
		t.Error("tokens kept after Sign out")
	}
	if cfg, err := auth.LoadConfig(f.cfgPath); err != nil || cfg.ServerURL != f.stub.URL() {
		t.Errorf("config after Sign out = %+v, %v; want the server URL kept", cfg, err)
	}
}

// TestShellCancelSignIn checks that Cancel while waiting returns to the
// signed-out area and stops polling.
func TestShellCancelSignIn(t *testing.T) {
	f := newAuthFixture(t)
	f.openSettings(t)
	f.typeServerURL(t, f.stub.URL())
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	if !f.tt.HasText("Browser opened") {
		t.Fatalf("waiting phase text missing; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "handoff polling", func() bool { return f.stub.HandoffCalls() >= 1 })
	if err := f.tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	if _, ok := f.tt.Find("Sign in"); !ok {
		t.Errorf("Sign in button missing after Cancel; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Browser opened") {
		t.Errorf("waiting text still shown after Cancel; texts %q", f.tt.Texts())
	}
	if f.svc.State().Error != "" {
		t.Errorf("error after Cancel = %q, want none", f.svc.State().Error)
	}
	before := f.stub.HandoffCalls()
	time.Sleep(40 * time.Millisecond)
	if after := f.stub.HandoffCalls(); after != before {
		t.Errorf("handoff polled %d more times after Cancel", after-before)
	}
	if _, ok := f.store.get(); ok {
		t.Error("tokens stored after Cancel")
	}
}

// TestShellVerifyingState checks the verifying phase: while the code
// exchange is in flight the shell shows the verifying text.
func TestShellVerifyingState(t *testing.T) {
	f := newAuthFixture(t)
	f.stub.Ready(true)
	f.stub.HoldToken()
	f.openSettings(t)
	f.typeServerURL(t, f.stub.URL())
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	eventually(t, f.tt, "the verifying phase", func() bool {
		return f.tt.HasText("Verifying sign-in")
	})
	if f.tt.HasText("Signed in to ") {
		t.Errorf("signed in while the token exchange is held; texts %q", f.tt.Texts())
	}
	f.stub.ReleaseToken()
	eventually(t, f.tt, "signed in", func() bool {
		return f.tt.HasText("Signed in to " + f.stub.URL())
	})
}

// TestShellSignInErrorRetry checks the inline error with Retry: a failed
// code exchange shows the error, and Retry signs in once the server works.
func TestShellSignInErrorRetry(t *testing.T) {
	f := newAuthFixture(t)
	f.stub.Ready(true)
	f.stub.FailToken(400, "invalid_grant", "code expired")
	f.openSettings(t)
	f.typeServerURL(t, f.stub.URL())
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	eventually(t, f.tt, "the inline sign-in error", func() bool {
		return f.tt.HasText("Sign-in failed") && f.tt.HasText("invalid_grant")
	})
	if _, ok := f.tt.Find("Retry"); !ok {
		t.Errorf("Retry button missing after an error; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.Find("Sign in"); !ok {
		t.Errorf("Sign in button missing after an error; texts %q", f.tt.Texts())
	}

	f.stub.FailToken(0, "", "")
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "signed in after Retry", func() bool {
		return f.tt.HasText("Signed in to " + f.stub.URL())
	})
	if _, ok := f.store.get(); !ok {
		t.Error("no tokens stored after Retry succeeded")
	}
}

// TestShellServerURLPersistence checks that the server URL the user signs in
// to is saved in config.json in the config directory, normalized, and that a
// new shell shows it again.
func TestShellServerURLPersistence(t *testing.T) {
	f := newAuthFixture(t)
	f.openSettings(t)
	raw := f.stub.URL() + "/"
	f.typeServerURL(t, raw)
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	if !f.tt.HasText("Browser opened") {
		t.Fatalf("waiting phase text missing; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	cfg, err := auth.LoadConfig(f.cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.ServerURL != f.stub.URL() {
		t.Fatalf("saved server URL = %q, want %q", cfg.ServerURL, f.stub.URL())
	}

	// A new app (service and shell) on the same config shows the saved URL.
	svc2 := auth.New(auth.Options{
		ConfigPath: f.cfgPath,
		Store:      &memStore{},
		Getenv:     func(string) string { return "" },
	})
	t.Cleanup(svc2.Close)
	if got := svc2.State().ServerURL; got != f.stub.URL() {
		t.Errorf("new service ServerURL = %q, want %q", got, f.stub.URL())
	}
	sh2 := NewWithAuth(svc2)
	tt2 := ui.NewTester(sh2.View, 1280, 800)
	t.Cleanup(tt2.Close)
	if err := tt2.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if !tt2.HasText(f.stub.URL()) {
		t.Errorf("new shell does not show the saved server URL %q; texts %q", f.stub.URL(), tt2.Texts())
	}
}

// TestShellStoredTokensMeanSignedIn checks that a shell built over stored
// tokens opens signed in, on the saved server.
func TestShellStoredTokensMeanSignedIn(t *testing.T) {
	stub := authtest.NewServer()
	t.Cleanup(stub.Close)
	store := &memStore{}
	if err := store.Save(auth.Tokens{AccessToken: "stored-a", RefreshToken: "stored-r", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, auth.ConfigFileName)
	if err := auth.SaveConfig(cfgPath, auth.Config{ServerURL: stub.URL()}); err != nil {
		t.Fatal(err)
	}
	svc := auth.New(auth.Options{ConfigPath: cfgPath, Store: store, Getenv: func(string) string { return "" }})
	t.Cleanup(svc.Close)
	svc.Load()
	sh := NewWithAuth(svc)
	tt := ui.NewTester(sh.View, 1280, 800)
	t.Cleanup(tt.Close)
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if !tt.HasText("Signed in to " + stub.URL()) {
		t.Errorf("not shown as signed in; texts %q", tt.Texts())
	}
	if _, ok := tt.Find("Sign out"); !ok {
		t.Errorf("Sign out button missing; texts %q", tt.Texts())
	}
}

// TestShellUntrackedWhileSwitching checks that the sign-in area reads its
// signals only inside bindings while the user switches sections.
func TestShellUntrackedWhileSwitching(t *testing.T) {
	f := newAuthFixture(t)
	for _, label := range []string{"Settings", "Chats", "Settings", "Agents"} {
		if err := f.tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		f.tt.Frame()
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
