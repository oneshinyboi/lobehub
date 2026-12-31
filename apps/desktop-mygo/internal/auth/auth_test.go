package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/apptest"
)

// TestMain runs the tests on MyGo's fake desktop, so the storage tests use
// MyGo's fake credential store instead of the user's keychain.
func TestMain(m *testing.M) {
	os.Exit(apptest.Run(m))
}

// memStore is an in-memory SecretStore for the flow tests.
type memStore struct {
	mu       sync.Mutex
	tokens   Tokens
	stored   bool
	saves    int
	clears   int
	loadErr  error
	saveErr  error
	clearErr error
}

func (m *memStore) Load() (Tokens, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.loadErr != nil {
		return Tokens{}, m.loadErr
	}
	if !m.stored {
		return Tokens{}, nil
	}
	return m.tokens, nil
}

func (m *memStore) Save(t Tokens) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.saveErr != nil {
		return m.saveErr
	}
	m.tokens, m.stored, m.saves = t, true, m.saves+1
	return nil
}

func (m *memStore) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clears++
	if m.clearErr != nil {
		return m.clearErr
	}
	m.tokens, m.stored = Tokens{}, false
	return nil
}

func (m *memStore) get() (Tokens, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tokens, m.stored
}

// fakeClock is a deterministic clock whose Sleep advances time at once.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	sleeps []time.Duration
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Unix(1_700_000_000, 0).UTC()}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.sleeps = append(c.sleeps, d)
	c.mu.Unlock()
	return nil
}

func (c *fakeClock) sleepList() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.sleeps...)
}

// oidcStub is an OIDC server: /oidc/handoff and /oidc/token as the LobeHub
// server answers them.
type oidcStub struct {
	mu sync.Mutex

	openURLs []string
	state    string
	code     string

	handoff404s    int
	handoffDown    int
	badState       string
	handoffCalls   int
	handoffQueries []url.Values

	tokenStatus  int
	tokenError   string
	tokenErrDesc string
	incomplete   bool
	tokenCalls   []url.Values

	access, refresh               string
	refreshAccess, refreshRefresh string

	srv *httptest.Server
}

func newOIDCStub(t *testing.T) *oidcStub {
	t.Helper()
	o := &oidcStub{
		code:   "the-code",
		access: "access-1", refresh: "refresh-1",
		refreshAccess: "access-2", refreshRefresh: "refresh-2",
	}
	o.srv = httptest.NewServer(http.HandlerFunc(o.serve))
	t.Cleanup(o.srv.Close)
	return o
}

func (o *oidcStub) open(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	o.mu.Lock()
	o.openURLs = append(o.openURLs, raw)
	o.state = u.Query().Get("state")
	o.mu.Unlock()
	return nil
}

func (o *oidcStub) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/oidc/handoff":
		o.mu.Lock()
		defer o.mu.Unlock()
		o.handoffCalls++
		o.handoffQueries = append(o.handoffQueries, r.URL.Query())
		if o.handoffDown != 0 {
			status := o.handoffDown
			o.handoffDown = 0
			http.Error(w, "handoff failed", status)
			return
		}
		if o.handoff404s > 0 {
			o.handoff404s--
			http.Error(w, "not ready", http.StatusNotFound)
			return
		}
		state := o.state
		if o.badState != "" {
			state = o.badState
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"data":    map[string]any{"payload": map[string]any{"code": o.code, "state": state}},
		})
	case "/oidc/token":
		if err := r.ParseForm(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		o.mu.Lock()
		o.tokenCalls = append(o.tokenCalls, r.PostForm)
		status, code, desc := o.tokenStatus, o.tokenError, o.tokenErrDesc
		incomplete := o.incomplete
		access, refresh := o.access, o.refresh
		if r.PostForm.Get("grant_type") == "refresh_token" {
			access, refresh = o.refreshAccess, o.refreshRefresh
		}
		o.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if status != 0 {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "error_description": desc})
			return
		}
		body := map[string]any{"access_token": access, "refresh_token": refresh, "expires_in": 3600}
		if incomplete {
			delete(body, "refresh_token")
		}
		_ = json.NewEncoder(w).Encode(body)
	default:
		http.NotFound(w, r)
	}
}

func (o *oidcStub) calls() (handoff, token int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.handoffCalls, len(o.tokenCalls)
}

func (o *oidcStub) lastTokenForm() url.Values {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.tokenCalls) == 0 {
		return nil
	}
	return o.tokenCalls[len(o.tokenCalls)-1]
}

func (o *oidcStub) lastOpenURL() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.openURLs) == 0 {
		return ""
	}
	return o.openURLs[len(o.openURLs)-1]
}

// harness wires a service to a stub OIDC server, an in-memory store and a
// fake clock.
type harness struct {
	stub    *oidcStub
	store   *memStore
	clock   *fakeClock
	svc     *Service
	cfgPath string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	stub := newOIDCStub(t)
	store := &memStore{}
	clock := newFakeClock()
	cfg := filepath.Join(t.TempDir(), ConfigFileName)
	if err := SaveConfig(cfg, Config{ServerURL: stub.srv.URL}); err != nil {
		t.Fatal(err)
	}
	svc := New(Options{
		ConfigPath:   cfg,
		Store:        store,
		OpenExternal: stub.open,
		Getenv:       func(string) string { return "" },
		Now:          clock.Now,
		Sleep:        clock.Sleep,
	})
	t.Cleanup(svc.Close)
	return &harness{stub: stub, store: store, clock: clock, svc: svc, cfgPath: cfg}
}

// waitForState waits until the service's state matches ok.
func waitForState(t *testing.T, svc *Service, what string, ok func(State) bool) State {
	t.Helper()
	if st := svc.State(); ok(st) {
		return st
	}
	events := make(chan State, 64)
	unsub := svc.Subscribe(func(st State) {
		select {
		case events <- st:
		default:
		}
	})
	defer unsub()
	if st := svc.State(); ok(st) {
		return st
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case st := <-events:
			if ok(st) {
				return st
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %s; state %+v", what, svc.State())
			return State{}
		}
	}
}

// phaseRecorder records the phases the service publishes.
type phaseRecorder struct {
	mu     sync.Mutex
	phases []Phase
}

func (r *phaseRecorder) record(st State) {
	r.mu.Lock()
	r.phases = append(r.phases, st.Phase)
	r.mu.Unlock()
}

func (r *phaseRecorder) snapshot() []Phase {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Phase(nil), r.phases...)
}

// TestSignInFlow runs a whole sign-in against the stub server: the
// authorization URL's parameters, the PKCE S256 challenge of the verifier
// sent to the token endpoint, the 404-then-ready polling, the code exchange,
// and the tokens in the store.
func TestSignInFlow(t *testing.T) {
	h := newHarness(t)
	h.stub.mu.Lock()
	h.stub.handoff404s = 2
	h.stub.mu.Unlock()

	rec := &phaseRecorder{}
	unsub := h.svc.Subscribe(rec.record)
	defer unsub()

	if err := h.svc.SignIn(h.stub.srv.URL + "/"); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	st := waitForState(t, h.svc, "signed in", func(st State) bool { return st.Phase == SignedIn })
	if st.Error != "" {
		t.Errorf("signed in with error %q", st.Error)
	}
	if st.ServerURL != h.stub.srv.URL {
		t.Errorf("ServerURL = %q, want %q", st.ServerURL, h.stub.srv.URL)
	}
	waitFor(t, "the signed-in phase to be recorded", func() bool {
		for _, p := range rec.snapshot() {
			if p == SignedIn {
				return true
			}
		}
		return false
	})
	phases := rec.snapshot()
	if !seenInOrder(phases, Waiting, Verifying, SignedIn) {
		t.Errorf("phases %v, want Waiting, Verifying, SignedIn in order", phases)
	}

	// The authorization URL: <server>/oidc/auth with the Electron AuthCtr's
	// query parameters.
	raw := h.stub.lastOpenURL()
	if raw == "" {
		t.Fatal("the authorization URL was not opened")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("parse authorization URL %q: %v", raw, err)
	}
	if u.Scheme+"://"+u.Host+u.Path != h.stub.srv.URL+"/oidc/auth" {
		t.Errorf("authorization URL = %q, want %s/oidc/auth", raw, h.stub.srv.URL)
	}
	q := u.Query()
	want := map[string]string{
		"client_id":             "lobehub-desktop",
		"redirect_uri":          h.stub.srv.URL + "/oidc/callback/desktop",
		"response_type":         "code",
		"scope":                 "profile email offline_access",
		"prompt":                "consent",
		"resource":              "urn:lobehub:chat",
		"code_challenge_method": "S256",
	}
	for key, val := range want {
		if got := q.Get(key); got != val {
			t.Errorf("authorization URL %s = %q, want %q", key, got, val)
		}
	}
	state := q.Get("state")
	if len(state) != 32 {
		t.Errorf("state = %q, want 32 hex characters (16 bytes)", state)
	}
	if _, err := hex.DecodeString(state); err != nil {
		t.Errorf("state %q is not hex: %v", state, err)
	}
	challenge := q.Get("code_challenge")
	if challenge == "" {
		t.Error("authorization URL has no code_challenge")
	}
	if !strings.Contains(raw, "scope=profile%20email%20offline_access") {
		t.Errorf("scope is not encoded with %%20: %q", raw)
	}

	// The handoff: polled with our state and client=desktop, twice 404 and
	// then the payload.
	h.stub.mu.Lock()
	queries := append([]url.Values(nil), h.stub.handoffQueries...)
	calls := h.stub.handoffCalls
	h.stub.mu.Unlock()
	if calls != 3 {
		t.Errorf("handoff calls = %d, want 3 (two 404s, then ready)", calls)
	}
	for i, q := range queries {
		if q.Get("id") != state {
			t.Errorf("handoff call %d id = %q, want the state %q", i+1, q.Get("id"), state)
		}
		if q.Get("client") != "desktop" {
			t.Errorf("handoff call %d client = %q, want desktop", i+1, q.Get("client"))
		}
	}
	for _, d := range h.clock.sleepList() {
		if d != PollInterval {
			t.Errorf("poll slept %v, want %v", d, PollInterval)
		}
	}

	// The token exchange: form encoded, with the PKCE verifier whose
	// S256 challenge is the challenge of the authorization URL.
	form := h.stub.lastTokenForm()
	if form == nil {
		t.Fatal("no token request")
	}
	checks := map[string]string{
		"client_id":    "lobehub-desktop",
		"code":         h.stub.code,
		"grant_type":   "authorization_code",
		"redirect_uri": h.stub.srv.URL + "/oidc/callback/desktop",
	}
	for key, val := range checks {
		if got := form.Get(key); got != val {
			t.Errorf("token form %s = %q, want %q", key, got, val)
		}
	}
	verifier := form.Get("code_verifier")
	if len(verifier) != 43 {
		t.Errorf("code_verifier %q has %d characters, want 43 (32 base64url bytes)", verifier, len(verifier))
	}
	sum := sha256.Sum256([]byte(verifier))
	if want := base64.RawURLEncoding.EncodeToString(sum[:]); challenge != want {
		t.Errorf("code_challenge = %q, want base64url(SHA-256(verifier)) = %q", challenge, want)
	}

	// The tokens were stored with the expiry from expires_in.
	tokens, ok := h.store.get()
	if !ok {
		t.Fatal("no tokens stored")
	}
	if tokens.AccessToken != "access-1" || tokens.RefreshToken != "refresh-1" {
		t.Errorf("stored tokens = %q/%q, want access-1/refresh-1", tokens.AccessToken, tokens.RefreshToken)
	}
	if wantExpiry := h.clock.Now().Add(time.Hour); !tokens.ExpiresAt.Equal(wantExpiry) {
		t.Errorf("ExpiresAt = %v, want %v (now + expires_in)", tokens.ExpiresAt, wantExpiry)
	}

	// The server URL is persisted, normalized, and no token is in the file.
	cfg, err := LoadConfig(h.cfgPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.ServerURL != h.stub.srv.URL {
		t.Errorf("saved server URL = %q, want %q", cfg.ServerURL, h.stub.srv.URL)
	}
	data, err := os.ReadFile(h.cfgPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if strings.Contains(string(data), "access-1") || strings.Contains(string(data), "refresh-1") {
		t.Errorf("config.json holds a token: %s", data)
	}
}

// seenInOrder reports whether phases contains the given phases in that order.
func seenInOrder(phases []Phase, want ...Phase) bool {
	i := 0
	for _, p := range phases {
		if i < len(want) && p == want[i] {
			i++
		}
	}
	return i == len(want)
}

// waitFor polls until ok holds, failing after five seconds.
func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if ok() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// TestSignInRejectsStateMismatch checks that a handoff state that is not the
// one the app generated fails the sign-in and exchanges nothing.
func TestSignInRejectsStateMismatch(t *testing.T) {
	h := newHarness(t)
	h.stub.mu.Lock()
	h.stub.badState = "00000000000000000000000000000000"
	h.stub.mu.Unlock()

	if err := h.svc.SignIn(h.stub.srv.URL); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	st := waitForState(t, h.svc, "the state mismatch error", func(st State) bool {
		return st.Phase == SignedOut && st.Error != ""
	})
	if !strings.Contains(strings.ToLower(st.Error), "state") {
		t.Errorf("error = %q, want a state mismatch message", st.Error)
	}
	handoff, token := h.stub.calls()
	if handoff != 1 || token != 0 {
		t.Errorf("handoff calls = %d, token calls = %d; want 1 and 0", handoff, token)
	}
	if _, ok := h.store.get(); ok {
		t.Error("tokens were stored after a state mismatch")
	}
}

// TestSignInHandoffErrorAborts checks that a handoff error other than 404
// stops the flow at once.
func TestSignInHandoffErrorAborts(t *testing.T) {
	h := newHarness(t)
	h.stub.mu.Lock()
	h.stub.handoffDown = http.StatusInternalServerError
	h.stub.mu.Unlock()

	if err := h.svc.SignIn(h.stub.srv.URL); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	st := waitForState(t, h.svc, "the handoff error", func(st State) bool {
		return st.Phase == SignedOut && st.Error != ""
	})
	if !strings.Contains(st.Error, "HTTP 500") {
		t.Errorf("error = %q, want HTTP 500", st.Error)
	}
	handoff, token := h.stub.calls()
	if handoff != 1 || token != 0 {
		t.Errorf("handoff calls = %d, token calls = %d; want 1 and 0 (abort, no retry)", handoff, token)
	}
	if sleeps := h.clock.sleepList(); len(sleeps) != 1 {
		t.Errorf("slept %d times, want 1 (no polling after an error)", len(sleeps))
	}
}

// TestSignInTimeout checks that polling gives up after two minutes: every 3
// seconds, forty polls and the timeout on the 41st wait.
func TestSignInTimeout(t *testing.T) {
	h := newHarness(t)
	h.stub.mu.Lock()
	h.stub.handoff404s = 1 << 30
	h.stub.mu.Unlock()

	start := h.clock.Now()
	if err := h.svc.SignIn(h.stub.srv.URL); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	st := waitForState(t, h.svc, "the timeout", func(st State) bool {
		return st.Phase == SignedOut && strings.Contains(st.Error, "timed out")
	})
	if !strings.Contains(st.Error, "timed out") {
		t.Errorf("error = %q, want a timeout", st.Error)
	}
	sleeps := h.clock.sleepList()
	for _, d := range sleeps {
		if d != PollInterval {
			t.Errorf("poll slept %v, want %v", d, PollInterval)
		}
	}
	if len(sleeps) != 41 {
		t.Errorf("slept %d times, want 41 (3s intervals up to 2 minutes)", len(sleeps))
	}
	if elapsed := h.clock.Now().Sub(start); elapsed <= PollTimeout {
		t.Errorf("timed out after %v, want more than %v", elapsed, PollTimeout)
	}
	handoff, token := h.stub.calls()
	if handoff != 40 {
		t.Errorf("handoff calls = %d, want 40", handoff)
	}
	if token != 0 {
		t.Errorf("token calls = %d, want 0", token)
	}
	if _, ok := h.store.get(); ok {
		t.Error("tokens were stored after a timeout")
	}
}

// TestSignInCodeExchangeFailure checks that a failed code exchange leaves the
// user signed out with the server's OIDC error inline.
func TestSignInCodeExchangeFailure(t *testing.T) {
	h := newHarness(t)
	h.stub.mu.Lock()
	h.stub.tokenStatus = http.StatusBadRequest
	h.stub.tokenError = "invalid_grant"
	h.stub.tokenErrDesc = "code expired"
	h.stub.mu.Unlock()

	if err := h.svc.SignIn(h.stub.srv.URL); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	st := waitForState(t, h.svc, "the exchange failure", func(st State) bool {
		return st.Phase == SignedOut && st.Error != ""
	})
	if !strings.Contains(st.Error, "invalid_grant") {
		t.Errorf("error = %q, want the OIDC invalid_grant error", st.Error)
	}
	if _, ok := h.store.get(); ok {
		t.Error("tokens were stored after a failed exchange")
	}
}

// TestSignInInvalidServerURL checks that a bad URL is refused inline before
// anything is saved, opened or polled.
func TestSignInInvalidServerURL(t *testing.T) {
	h := newHarness(t)
	if err := h.svc.SignIn("ftp://example.com"); err == nil {
		t.Fatal("SignIn of ftp:// succeeded")
	}
	st := h.svc.State()
	if st.Phase != SignedOut || st.Error == "" {
		t.Errorf("state = %+v, want signed out with an error", st)
	}
	if len(h.stub.openURLs) != 0 {
		t.Error("the browser was opened for an invalid server URL")
	}
	cfg, err := LoadConfig(h.cfgPath)
	if err != nil || cfg.ServerURL != h.stub.srv.URL {
		t.Errorf("config after an invalid server URL = %+v, %v; want the previous server kept", cfg, err)
	}
}

// TestSignInBrowserOpenFailure checks that failing to open the browser is
// shown inline and starts no polling.
func TestSignInBrowserOpenFailure(t *testing.T) {
	stub := newOIDCStub(t)
	store := &memStore{}
	svc := New(Options{
		ConfigPath:   filepath.Join(t.TempDir(), ConfigFileName),
		Store:        store,
		OpenExternal: func(string) error { return errors.New("no browser") },
		Getenv:       func(string) string { return "" },
		Now:          newFakeClock().Now,
		Sleep:        newFakeClock().Sleep,
	})
	defer svc.Close()
	if err := svc.SignIn(stub.srv.URL); err == nil {
		t.Fatal("SignIn succeeded without a browser")
	}
	st := svc.State()
	if st.Phase != SignedOut || !strings.Contains(st.Error, "no browser") {
		t.Errorf("state = %+v, want signed out with the browser error", st)
	}
	handoff, token := stub.calls()
	if handoff != 0 || token != 0 {
		t.Errorf("handoff = %d, token = %d; want no requests", handoff, token)
	}
}

// TestAuthURLFileHook checks the dev/test hook: with LOBEHUB_DESKTOP_AUTH_URL_FILE
// set the URL is written there (mode 0600, atomically) and no browser opens.
func TestAuthURLFileHook(t *testing.T) {
	stub := newOIDCStub(t)
	store := &memStore{}
	dir := t.TempDir()
	urlFile := filepath.Join(dir, "auth-url")
	opened := false
	svc := New(Options{
		ConfigPath: filepath.Join(dir, ConfigFileName),
		Store:      store,
		OpenExternal: func(string) error {
			opened = true
			return nil
		},
		Getenv: func(name string) string {
			if name == AuthURLFileEnv {
				return urlFile
			}
			return ""
		},
		Now:   newFakeClock().Now,
		Sleep: newFakeClock().Sleep,
	})
	defer svc.Close()

	if err := svc.SignIn(stub.srv.URL); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	if opened {
		t.Error("the browser was opened although the URL file hook is set")
	}
	data, err := os.ReadFile(urlFile)
	if err != nil {
		t.Fatalf("read auth URL file: %v", err)
	}
	info, err := os.Stat(urlFile)
	if err != nil {
		t.Fatalf("stat auth URL file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("auth URL file mode = %o, want 600", perm)
	}
	raw := string(data)
	u, err := url.Parse(raw)
	if err != nil || u.Path != "/oidc/auth" {
		t.Fatalf("auth URL file holds %q", raw)
	}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".tmp") {
				t.Errorf("a temporary file was left behind: %s", e.Name())
			}
		}
	}
	// The sign-in goes on polling with the state from the file.
	stub.mu.Lock()
	stub.state = u.Query().Get("state")
	stub.mu.Unlock()
	waitForState(t, svc, "signed in", func(st State) bool { return st.Phase == SignedIn })
	if tokens, ok := store.get(); !ok || tokens.AccessToken != "access-1" {
		t.Errorf("stored tokens = %+v, %v; want access-1", tokens, ok)
	}
}

// TestCancelSignIn checks that Cancel stops polling and returns to signed
// out without an error.
func TestCancelSignIn(t *testing.T) {
	stub := newOIDCStub(t)
	stub.mu.Lock()
	stub.handoff404s = 1 << 30
	stub.mu.Unlock()
	svc := New(Options{
		ConfigPath:   filepath.Join(t.TempDir(), ConfigFileName),
		Store:        &memStore{},
		OpenExternal: stub.open,
		Getenv:       func(string) string { return "" },
		PollInterval: 5 * time.Millisecond,
		PollTimeout:  10 * time.Second,
	})
	defer svc.Close()
	if err := svc.SignIn(stub.srv.URL); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	waitFor(t, "the first handoff poll", func() bool {
		h, _ := stub.calls()
		return h >= 1
	})
	if st := svc.State(); st.Phase != Waiting {
		t.Fatalf("state while waiting = %+v", st)
	}
	svc.Cancel()
	st := svc.State()
	if st.Phase != SignedOut || st.Error != "" {
		t.Errorf("state after Cancel = %+v, want signed out without error", st)
	}
	before, _ := stub.calls()
	time.Sleep(40 * time.Millisecond)
	after, token := stub.calls()
	if after != before {
		t.Errorf("handoff polled %d more times after Cancel", after-before)
	}
	if token != 0 {
		t.Errorf("token endpoint called %d times after Cancel", token)
	}
}
