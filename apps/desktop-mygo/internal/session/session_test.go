package session

import (
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// memStore is an in-memory auth.SecretStore for the session tests.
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

// freshTokens is a stored session whose access token is far from expiry.
func freshTokens() auth.Tokens {
	return auth.Tokens{
		AccessToken:  sessiontest.AccessToken,
		RefreshToken: sessiontest.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Hour),
	}
}

// newSignedIn wires an auth service signed in from stored tokens to stub.
func newSignedIn(t *testing.T, stub *sessiontest.Server, tokens auth.Tokens) (*auth.Service, *memStore) {
	t.Helper()
	store := &memStore{}
	if err := store.Save(tokens); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), auth.ConfigFileName)
	if err := auth.SaveConfig(cfg, auth.Config{ServerURL: stub.URL()}); err != nil {
		t.Fatal(err)
	}
	svc := auth.New(auth.Options{
		ConfigPath:   cfg,
		Store:        store,
		Getenv:       func(string) string { return "" },
		OpenExternal: func(string) error { return nil },
	})
	t.Cleanup(svc.Close)
	svc.Load()
	return svc, store
}

// newManager returns a manager following svc, closed when the test ends.
func newManager(t *testing.T, svc *auth.Service) *Manager {
	t.Helper()
	m := New(svc)
	t.Cleanup(m.Close)
	return m
}

// waitForSession waits until the manager's state matches ok.
func waitForSession(t *testing.T, m *Manager, what string, ok func(State) bool) State {
	t.Helper()
	if st := m.State(); ok(st) {
		return st
	}
	events := make(chan State, 64)
	unsub := m.Subscribe(func(st State) {
		select {
		case events <- st:
		default:
		}
	})
	defer unsub()
	if st := m.State(); ok(st) {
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
			t.Fatalf("timed out waiting for %s; state %+v", what, m.State())
			return State{}
		}
	}
}

// waitForAuth waits until the auth service's state matches ok.
func waitForAuth(t *testing.T, svc *auth.Service, what string, ok func(auth.State) bool) auth.State {
	t.Helper()
	if st := svc.State(); ok(st) {
		return st
	}
	events := make(chan auth.State, 64)
	unsub := svc.Subscribe(func(st auth.State) {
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
			t.Fatalf("timed out waiting for %s; auth state %+v", what, svc.State())
			return auth.State{}
		}
	}
}

// TestLoadRequestsWorkspacesAndAgents checks the requests the load makes:
// GET <server>/api/v1/workspaces then GET <server>/api/v1/agents, first page
// only, each with Authorization: Bearer <access token>; and that both 200
// answers are parsed: the first workspace's Name and the agents in server
// order.
func TestLoadRequestsWorkspacesAndAgents(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	researcher, writer := "Researcher", "Writer"
	stub.SetWorkspaces(
		sessiontest.Workspace{Id: "ws-1", Name: "Acme"},
		sessiontest.Workspace{Id: "ws-2", Name: "Other"},
	)
	stub.SetAgents(
		sessiontest.Agent{Id: "agt-2", Title: &researcher},
		sessiontest.Agent{Id: "agt-1", Title: &writer},
		sessiontest.Agent{Id: "agt-3"},
	)
	svc, _ := newSignedIn(t, stub, freshTokens())
	m := newManager(t, svc)

	st := waitForSession(t, m, "the loaded session", func(st State) bool { return st.Status == Ready })
	if st.WorkspaceName != "Acme" {
		t.Errorf("WorkspaceName = %q, want the first workspace's name Acme", st.WorkspaceName)
	}
	if st.Error != "" {
		t.Errorf("Error = %q, want none", st.Error)
	}
	if len(st.Agents) != 3 {
		t.Fatalf("Agents = %v, want 3 in server order", st.Agents)
	}
	wantIDs := []string{"agt-2", "agt-1", "agt-3"}
	for i, id := range wantIDs {
		if st.Agents[i].Id != id {
			t.Errorf("Agents[%d].Id = %q, want %q (server order)", i, st.Agents[i].Id, id)
		}
	}
	if got := AgentTitle(st.Agents[0]); got != "Researcher" {
		t.Errorf("AgentTitle(Agents[0]) = %q, want Researcher", got)
	}
	if got := AgentTitle(st.Agents[2]); got != "agt-3" {
		t.Errorf("AgentTitle(Agents[2]) = %q, want the Id agt-3 fallback", got)
	}

	reqs := stub.Requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %+v, want the workspace list and the agent list", reqs)
	}
	want := []string{"/api/v1/workspaces", "/api/v1/agents"}
	for i, path := range want {
		r := reqs[i]
		if r.Method != http.MethodGet {
			t.Errorf("request %d method = %q, want GET", i, r.Method)
		}
		if r.Path != path {
			t.Errorf("request %d path = %q, want %q", i, r.Path, path)
		}
		if r.Query != "" {
			t.Errorf("request %d query = %q, want none (first page)", i, r.Query)
		}
		if r.Authorization != "Bearer "+sessiontest.AccessToken {
			t.Errorf("request %d Authorization = %q, want Bearer %s", i, r.Authorization, sessiontest.AccessToken)
		}
	}
	if forms := stub.TokenForms(); len(forms) != 0 {
		t.Errorf("token endpoint called %d times, want 0 for a fresh token", len(forms))
	}
}

// TestLoadEmptyLists checks that a server listing no workspaces and no
// agents gives an empty workspace name and an empty agent list, ready.
func TestLoadEmptyLists(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	svc, _ := newSignedIn(t, stub, freshTokens())
	m := newManager(t, svc)

	st := waitForSession(t, m, "the loaded empty session", func(st State) bool { return st.Status == Ready })
	if st.WorkspaceName != "" {
		t.Errorf("WorkspaceName = %q, want empty for no workspaces", st.WorkspaceName)
	}
	if len(st.Agents) != 0 {
		t.Errorf("Agents = %v, want none", st.Agents)
	}
	if st.Error != "" {
		t.Errorf("Error = %q, want none", st.Error)
	}
	if reqs := stub.Requests(); len(reqs) != 2 {
		t.Errorf("requests = %+v, want both lists requested", reqs)
	}
}

// TestLoad401RefreshesAndRetries checks that a 401 answer refreshes the
// access token once through the auth service and retries: the list endpoints
// refuse the stored token, accept the refreshed one, and the session loads.
func TestLoad401RefreshesAndRetries(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	title := "Researcher"
	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	stub.SetAgents(sessiontest.Agent{Id: "agt-1", Title: &title})
	stub.RequireToken(sessiontest.NewAccessToken)
	svc, store := newSignedIn(t, stub, freshTokens())
	m := newManager(t, svc)

	st := waitForSession(t, m, "the retried session", func(st State) bool { return st.Status == Ready })
	if st.WorkspaceName != "Acme" || len(st.Agents) != 1 || st.Agents[0].Id != "agt-1" {
		t.Errorf("state = %+v, want Acme with agt-1", st)
	}

	forms := stub.TokenForms()
	if len(forms) != 1 {
		t.Fatalf("token endpoint called %d times, want exactly one refresh", len(forms))
	}
	if got := forms[0].Get("grant_type"); got != "refresh_token" {
		t.Errorf("grant_type = %q, want refresh_token", got)
	}
	if got := forms[0].Get("refresh_token"); got != sessiontest.RefreshToken {
		t.Errorf("refresh_token = %q, want %s", got, sessiontest.RefreshToken)
	}

	reqs := stub.Requests()
	if len(reqs) != 3 {
		t.Fatalf("requests = %+v, want 3", reqs)
	}
	want := []struct{ path, auth string }{
		{"/api/v1/workspaces", "Bearer " + sessiontest.AccessToken},
		{"/api/v1/workspaces", "Bearer " + sessiontest.NewAccessToken},
		{"/api/v1/agents", "Bearer " + sessiontest.NewAccessToken},
	}
	for i, w := range want {
		if reqs[i].Path != w.path || reqs[i].Authorization != w.auth {
			t.Errorf("request %d = %+v, want %s with %q", i, reqs[i], w.path, w.auth)
		}
	}
	tokens, ok := store.get()
	if !ok || tokens.AccessToken != sessiontest.NewAccessToken || tokens.RefreshToken != sessiontest.NewRefreshToken {
		t.Errorf("stored tokens = %+v, %v; want the refreshed pair", tokens, ok)
	}
}

// TestLoad401OnAgentsRefreshesAndRetriesBoth checks that a 401 on the second
// request refreshes the token once and retries both requests.
func TestLoad401OnAgentsRefreshesAndRetriesBoth(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	title := "Writer"
	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	stub.SetAgents(sessiontest.Agent{Id: "agt-1", Title: &title})
	stub.RequireAgentsToken(sessiontest.NewAccessToken)
	svc, _ := newSignedIn(t, stub, freshTokens())
	m := newManager(t, svc)

	st := waitForSession(t, m, "the retried session", func(st State) bool { return st.Status == Ready })
	if st.WorkspaceName != "Acme" || len(st.Agents) != 1 {
		t.Errorf("state = %+v, want Acme with one agent", st)
	}
	if forms := stub.TokenForms(); len(forms) != 1 {
		t.Errorf("token endpoint called %d times, want one refresh", len(forms))
	}
	reqs := stub.Requests()
	want := []struct{ path, auth string }{
		{"/api/v1/workspaces", "Bearer " + sessiontest.AccessToken},
		{"/api/v1/agents", "Bearer " + sessiontest.AccessToken},
		{"/api/v1/workspaces", "Bearer " + sessiontest.NewAccessToken},
		{"/api/v1/agents", "Bearer " + sessiontest.NewAccessToken},
	}
	if len(reqs) != len(want) {
		t.Fatalf("requests = %+v, want %d", reqs, len(want))
	}
	for i, w := range want {
		if reqs[i].Path != w.path || reqs[i].Authorization != w.auth {
			t.Errorf("request %d = %+v, want %s with %q", i, reqs[i], w.path, w.auth)
		}
	}
}

// TestLoad401RetriesOnceThenErrors checks that a second 401 after the one
// refresh is an error: one refresh, one retry, then the error message.
func TestLoad401RetriesOnceThenErrors(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	stub.RequireToken("some-other-token")
	svc, _ := newSignedIn(t, stub, freshTokens())
	m := newManager(t, svc)

	st := waitForSession(t, m, "the session error", func(st State) bool { return st.Status == Error })
	if !strings.Contains(st.Error, "Could not load workspaces") || !strings.Contains(st.Error, "401") {
		t.Errorf("Error = %q, want the workspaces 401 message", st.Error)
	}
	if st.WorkspaceName != "" || len(st.Agents) != 0 {
		t.Errorf("state = %+v, want no loaded data on error", st)
	}
	if forms := stub.TokenForms(); len(forms) != 1 {
		t.Errorf("token endpoint called %d times, want one refresh only", len(forms))
	}
	reqs := stub.Requests()
	if len(reqs) != 2 {
		t.Errorf("requests = %+v, want 2 (one retry only)", reqs)
	}
}

// TestLoadFailureMessages checks the error state for a failed workspace list
// and a failed agent list: the error names what could not be loaded, the
// HTTP status and the server's message.
func TestLoadFailureMessages(t *testing.T) {
	t.Run("workspaces", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		stub.FailWorkspaces(http.StatusInternalServerError, "the workspace store is down")
		svc, _ := newSignedIn(t, stub, freshTokens())
		m := newManager(t, svc)

		st := waitForSession(t, m, "the workspaces error", func(st State) bool { return st.Status == Error })
		for _, want := range []string{"Could not load workspaces", "HTTP 500", "the workspace store is down"} {
			if !strings.Contains(st.Error, want) {
				t.Errorf("Error = %q, want it to contain %q", st.Error, want)
			}
		}
		if reqs := stub.Requests(); len(reqs) != 1 || reqs[0].Path != "/api/v1/workspaces" {
			t.Errorf("requests = %+v, want only the workspace list", reqs)
		}
		if forms := stub.TokenForms(); len(forms) != 0 {
			t.Errorf("token endpoint called %d times, want 0 on a plain 500", len(forms))
		}
	})

	t.Run("agents", func(t *testing.T) {
		stub := sessiontest.New()
		t.Cleanup(stub.Close)
		stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		stub.FailAgents(http.StatusForbidden, "not allowed to list agents")
		svc, _ := newSignedIn(t, stub, freshTokens())
		m := newManager(t, svc)

		st := waitForSession(t, m, "the agents error", func(st State) bool { return st.Status == Error })
		for _, want := range []string{"Could not load agents", "HTTP 403", "not allowed to list agents"} {
			if !strings.Contains(st.Error, want) {
				t.Errorf("Error = %q, want it to contain %q", st.Error, want)
			}
		}
		if st.WorkspaceName != "" {
			t.Errorf("WorkspaceName = %q, want none on an error", st.WorkspaceName)
		}
	})
}

// TestRetryReloadsBothRequests checks that Retry after a failure goes back
// to loading and reloads both requests, and the session becomes ready.
func TestRetryReloadsBothRequests(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	title := "Researcher"
	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	stub.SetAgents(sessiontest.Agent{Id: "agt-1", Title: &title})
	stub.FailAgents(http.StatusInternalServerError, "down")
	svc, _ := newSignedIn(t, stub, freshTokens())
	m := newManager(t, svc)

	waitForSession(t, m, "the agents error", func(st State) bool { return st.Status == Error })
	if reqs := stub.Requests(); len(reqs) != 2 {
		t.Fatalf("requests = %+v, want workspaces and agents", reqs)
	}

	stub.FailAgents(0, "")
	events := make(chan State, 16)
	unsub := m.Subscribe(func(st State) {
		select {
		case events <- st:
		default:
		}
	})
	defer unsub()
	m.Retry()
	if st := m.State(); st.Status != Loading {
		t.Errorf("state right after Retry = %+v, want loading", st)
	}
	st := waitForSession(t, m, "the retried session", func(st State) bool { return st.Status == Ready })
	if st.WorkspaceName != "Acme" || len(st.Agents) != 1 || st.Agents[0].Id != "agt-1" {
		t.Errorf("state after Retry = %+v, want Acme with agt-1", st)
	}

	reqs := stub.Requests()
	counts := map[string]int{}
	for _, r := range reqs {
		counts[r.Path]++
	}
	if len(reqs) != 4 || counts["/api/v1/workspaces"] != 2 || counts["/api/v1/agents"] != 2 {
		t.Errorf("requests = %+v, want both lists requested twice", reqs)
	}
	first := <-events
	if first.Status != Loading {
		t.Errorf("first state published by Retry = %+v, want loading", first)
	}
}

// TestLoadClearsOnSignOutAndLoadsOnSignIn checks that signing out clears the
// workspace and the agents, and that becoming signed in again loads them.
func TestLoadClearsOnSignOutAndLoadsOnSignIn(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	title := "Researcher"
	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	stub.SetAgents(sessiontest.Agent{Id: "agt-1", Title: &title})
	svc, store := newSignedIn(t, stub, freshTokens())
	m := newManager(t, svc)
	waitForSession(t, m, "the loaded session", func(st State) bool { return st.Status == Ready })

	if err := svc.SignOut(); err != nil {
		t.Fatalf("SignOut: %v", err)
	}
	st := m.State()
	if st.Status != Idle || st.WorkspaceName != "" || len(st.Agents) != 0 || st.Error != "" {
		t.Errorf("state after SignOut = %+v, want idle and empty", st)
	}

	if err := store.Save(freshTokens()); err != nil {
		t.Fatal(err)
	}
	svc.Load()
	st = waitForSession(t, m, "the reloaded session", func(st State) bool { return st.Status == Ready })
	if st.WorkspaceName != "Acme" || len(st.Agents) != 1 || st.Agents[0].Id != "agt-1" {
		t.Errorf("state after signing in again = %+v, want Acme with agt-1", st)
	}
	if got := len(stub.Requests()); got != 4 {
		t.Errorf("requests = %d, want 4 (both lists on each load)", got)
	}
}

// TestSignedOutDoesNotLoadUntilSignedIn checks that a signed-out app makes
// no requests (Retry included) and that becoming signed in loads the
// session.
func TestSignedOutDoesNotLoadUntilSignedIn(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	store := &memStore{}
	cfg := filepath.Join(t.TempDir(), auth.ConfigFileName)
	if err := auth.SaveConfig(cfg, auth.Config{ServerURL: stub.URL()}); err != nil {
		t.Fatal(err)
	}
	svc := auth.New(auth.Options{
		ConfigPath:   cfg,
		Store:        store,
		Getenv:       func(string) string { return "" },
		OpenExternal: func(string) error { return nil },
	})
	t.Cleanup(svc.Close)
	svc.Load()
	if st := svc.State(); st.Phase != auth.SignedOut {
		t.Fatalf("auth state = %+v, want signed out", st)
	}
	m := newManager(t, svc)
	if st := m.State(); st.Status != Idle || st.WorkspaceName != "" || len(st.Agents) != 0 {
		t.Errorf("state while signed out = %+v, want idle and empty", st)
	}
	m.Retry()
	if st := m.State(); st.Status != Idle {
		t.Errorf("state after Retry while signed out = %+v, want idle", st)
	}
	time.Sleep(20 * time.Millisecond)
	if reqs := stub.Requests(); len(reqs) != 0 {
		t.Errorf("requests before sign-in = %+v, want none", reqs)
	}

	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	if err := store.Save(freshTokens()); err != nil {
		t.Fatal(err)
	}
	svc.Load()
	st := waitForSession(t, m, "the loaded session", func(st State) bool { return st.Status == Ready })
	if st.WorkspaceName != "Acme" {
		t.Errorf("WorkspaceName = %q, want Acme", st.WorkspaceName)
	}
}

// TestNearExpiryTokenRefreshedBeforeRequests checks that a stored access
// token within the refresh buffer is refreshed before the list requests, so
// they go out with the fresh token and no 401.
func TestNearExpiryTokenRefreshedBeforeRequests(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	stub.RequireToken(sessiontest.NewAccessToken)
	near := auth.Tokens{
		AccessToken:  sessiontest.AccessToken,
		RefreshToken: sessiontest.RefreshToken,
		ExpiresAt:    time.Now().Add(5 * time.Minute),
	}
	svc, _ := newSignedIn(t, stub, near)
	m := newManager(t, svc)

	st := waitForSession(t, m, "the loaded session", func(st State) bool { return st.Status == Ready })
	if st.WorkspaceName != "Acme" {
		t.Errorf("WorkspaceName = %q, want Acme", st.WorkspaceName)
	}
	if forms := stub.TokenForms(); len(forms) != 1 {
		t.Errorf("token endpoint called %d times, want 1 (refreshed before any 401)", len(forms))
	}
	reqs := stub.Requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %+v, want the workspace list and the agent list", reqs)
	}
	for _, r := range reqs {
		if r.Authorization != "Bearer "+sessiontest.NewAccessToken {
			t.Errorf("request %s Authorization = %q, want the refreshed token", r.Path, r.Authorization)
		}
	}
}

// TestRefreshOn401NonRetryableSignsOut checks that a 401 whose refresh fails
// non-retryably leaves the F-050 signed-out error state: auth signed out
// with the session-expired message and no tokens, and the session cleared.
func TestRefreshOn401NonRetryableSignsOut(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	stub.RequireToken(sessiontest.NewAccessToken)
	stub.FailToken(http.StatusBadRequest, "invalid_grant", "refresh token revoked")
	svc, store := newSignedIn(t, stub, freshTokens())
	m := newManager(t, svc)

	st := waitForAuth(t, svc, "signed out", func(st auth.State) bool { return st.Phase == auth.SignedOut })
	if !strings.Contains(st.Error, "expired") {
		t.Errorf("auth error = %q, want the session-expired message", st.Error)
	}
	waitForSession(t, m, "the cleared session", func(st State) bool { return st.Status == Idle })
	if got := m.State(); got.WorkspaceName != "" || len(got.Agents) != 0 || got.Error != "" {
		t.Errorf("session state = %+v, want cleared after the failed refresh", got)
	}
	if _, ok := store.get(); ok {
		t.Error("tokens kept after invalid_grant")
	}
	if forms := stub.TokenForms(); len(forms) != 1 {
		t.Errorf("token endpoint called %d times, want 1", len(forms))
	}
}

// TestRefreshOn401TransientShowsErrorAndRetry checks that a transient
// refresh failure after a 401 leaves the app signed in with the session in
// the error state, and that Retry loads it once the token endpoint
// recovers.
func TestRefreshOn401TransientShowsErrorAndRetry(t *testing.T) {
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	title := "Researcher"
	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	stub.SetAgents(sessiontest.Agent{Id: "agt-1", Title: &title})
	stub.RequireToken(sessiontest.NewAccessToken)
	stub.FailToken(http.StatusServiceUnavailable, "temporarily_unavailable", "try later")
	svc, _ := newSignedIn(t, stub, freshTokens())
	m := newManager(t, svc)

	st := waitForSession(t, m, "the session error", func(st State) bool { return st.Status == Error })
	if !strings.Contains(st.Error, "Token refresh failed") || !strings.Contains(st.Error, "503") {
		t.Errorf("Error = %q, want the token refresh failure", st.Error)
	}
	if ast := svc.State(); ast.Phase != auth.SignedIn {
		t.Errorf("auth state = %+v, want still signed in after a transient refresh failure", ast)
	}

	stub.FailToken(0, "", "")
	m.Retry()
	st = waitForSession(t, m, "the retried session", func(st State) bool { return st.Status == Ready })
	if st.WorkspaceName != "Acme" || len(st.Agents) != 1 || st.Agents[0].Id != "agt-1" {
		t.Errorf("state after Retry = %+v, want Acme with agt-1", st)
	}
}

// TestTransportFailureShowsError checks that an unreachable server gives the
// error state with the failure message.
func TestTransportFailureShowsError(t *testing.T) {
	stub := sessiontest.New()
	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	svc, _ := newSignedIn(t, stub, freshTokens())
	// Close the server before the load's requests can reach it.
	stub.Close()
	m := newManager(t, svc)

	st := waitForSession(t, m, "the transport error", func(st State) bool { return st.Status == Error })
	if !strings.Contains(st.Error, "Could not load workspaces") {
		t.Errorf("Error = %q, want the workspaces failure message", st.Error)
	}
}

// TestAgentTitle checks the title shown for an agent: its Title, falling
// back to its Id when the server sent no usable title.
func TestAgentTitle(t *testing.T) {
	title, empty, blank := "Researcher", "", "  "
	cases := []struct {
		name  string
		agent agents.Agent
		want  string
	}{
		{"title", agents.Agent{Id: "agt-1", Title: &title}, "Researcher"},
		{"no title", agents.Agent{Id: "agt-2"}, "agt-2"},
		{"empty title", agents.Agent{Id: "agt-3", Title: &empty}, "agt-3"},
		{"blank title", agents.Agent{Id: "agt-4", Title: &blank}, "agt-4"},
	}
	for _, c := range cases {
		if got := AgentTitle(c.agent); got != c.want {
			t.Errorf("%s: AgentTitle = %q, want %q", c.name, got, c.want)
		}
	}
}
