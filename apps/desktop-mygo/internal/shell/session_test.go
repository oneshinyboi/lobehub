package shell

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// sessionFixture is a shell wired to an auth service, a real session
// manager and an in-process LobeHub server.
type sessionFixture struct {
	stub  *sessiontest.Server
	store *memStore
	svc   *auth.Service
	sess  *session.Manager
	sh    *Shell
	tt    *ui.Tester
}

// freshTokens is a stored session whose access token is far from expiry.
func freshTokens() auth.Tokens {
	return auth.Tokens{
		AccessToken:  sessiontest.AccessToken,
		RefreshToken: sessiontest.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Hour),
	}
}

// newSessionFixture returns a shell signed in from stored tokens, its server
// a stub configured by configure (nil leaves it with empty lists).
func newSessionFixture(t *testing.T, configure func(*sessiontest.Server)) *sessionFixture {
	t.Helper()
	return newSessionFixtureIn(t, t.TempDir(), configure)
}

// newSessionFixtureIn returns a shell fixture on dir: config.json and
// drafts.json live there, so a second fixture on the same dir is a fresh
// start on the same user data directory.
func newSessionFixtureIn(t *testing.T, dir string, configure func(*sessiontest.Server)) *sessionFixture {
	t.Helper()
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	if configure != nil {
		configure(stub)
	}
	store := &memStore{}
	if err := store.Save(freshTokens()); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, auth.ConfigFileName)
	if err := auth.SaveConfig(cfgPath, auth.Config{ServerURL: stub.URL()}); err != nil {
		t.Fatal(err)
	}
	svc := auth.New(auth.Options{
		ConfigPath:   cfgPath,
		Store:        store,
		Getenv:       func(string) string { return "" },
		OpenExternal: func(string) error { return nil },
	})
	t.Cleanup(svc.Close)
	svc.Load()
	sess := session.New(svc)
	t.Cleanup(sess.Close)
	sh := NewWithSession(svc, sess)
	t.Cleanup(sh.Close)
	tt := ui.NewTester(sh.View, 1280, 800)
	t.Cleanup(tt.Close)
	return &sessionFixture{stub: stub, store: store, svc: svc, sess: sess, sh: sh, tt: tt}
}

// newSignInFixture returns a shell signed out, its server URL already the
// stub's, so a test can sign in through the Settings area.
func newSignInFixture(t *testing.T, configure func(*sessiontest.Server)) *sessionFixture {
	t.Helper()
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	if configure != nil {
		configure(stub)
	}
	stub.Ready(true)
	store := &memStore{}
	cfgPath := filepath.Join(t.TempDir(), auth.ConfigFileName)
	if err := auth.SaveConfig(cfgPath, auth.Config{ServerURL: stub.URL()}); err != nil {
		t.Fatal(err)
	}
	svc := auth.New(auth.Options{
		ConfigPath:   cfgPath,
		Store:        store,
		Getenv:       func(string) string { return "" },
		OpenExternal: func(string) error { return nil },
		PollInterval: 5 * time.Millisecond,
		PollTimeout:  5 * time.Second,
	})
	t.Cleanup(svc.Close)
	svc.Load()
	sess := session.New(svc)
	t.Cleanup(sess.Close)
	sh := NewWithSession(svc, sess)
	t.Cleanup(sh.Close)
	tt := ui.NewTester(sh.View, 1280, 800)
	t.Cleanup(tt.Close)
	return &sessionFixture{stub: stub, store: store, svc: svc, sess: sess, sh: sh, tt: tt}
}

// shown returns the texts among want in the order the window lists them.
func shown(texts, want []string) []string {
	wanted := map[string]bool{}
	for _, w := range want {
		wanted[w] = true
	}
	var out []string
	for _, text := range texts {
		if wanted[text] {
			out = append(out, text)
		}
	}
	return out
}

// requestCount returns how many API requests the stub received for path.
func requestCount(stub *sessiontest.Server, path string) int {
	n := 0
	for _, r := range stub.Requests() {
		if r.Path == path {
			n++
		}
	}
	return n
}

// TestShellAgentsLoading checks the Agents section while signed in and the
// load is in flight: LobeHub's loading skeleton with its list marked busy,
// no "Loading agents…" line and no placeholder, no workspace name yet. Once
// the server answers, the agents replace it.
func TestShellAgentsLoading(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		title := "Researcher"
		s.Hold()
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(sessiontest.Agent{Id: "agt-1", Title: &title})
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	f.tt.Frame()

	list := mustSkeletonBusy(t, f.tt)
	if got := len(readAgentSkeleton(f.tt, list)); got != agentSkeletonRows {
		t.Errorf("loading skeleton rows = %d, want %d", got, agentSkeletonRows)
	}
	if f.tt.HasExactText("Loading agents…") {
		t.Errorf("Loading agents… shown while loading; texts %q", f.tt.Texts())
	}
	for _, unwanted := range []string{"Agents placeholder", "No agents yet", "Researcher", "Acme"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q shown while loading; texts %q", unwanted, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("Retry"); ok {
		t.Errorf("Retry shown while loading; texts %q", f.tt.Texts())
	}

	f.stub.Release()
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Researcher") })
	if _, ok := agentSkeletonBusy(f.tt); ok {
		t.Errorf("loading skeleton still shown after the load; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Loading agents…") {
		t.Errorf("Loading agents… shown after the load; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Acme") {
		t.Errorf("workspace name missing after the load; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellAgentsReadyInServerOrder checks the loaded shell: the first
// workspace's name in the sidebar, and the agents in the Agents section in
// server order, each its Title, falling back to its Id.
func TestShellAgentsReadyInServerOrder(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		researcher, writer := "Researcher", "Writer"
		s.SetWorkspaces(
			sessiontest.Workspace{Id: "ws-1", Name: "Acme"},
			sessiontest.Workspace{Id: "ws-2", Name: "Other"},
		)
		s.SetAgents(
			sessiontest.Agent{Id: "agt-b", Title: &writer},
			sessiontest.Agent{Id: "agt-a", Title: &researcher},
			sessiontest.Agent{Id: "agt-c"},
		)
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents to load", func() bool {
		return f.tt.HasExactText("Researcher") && f.tt.HasExactText("agt-c")
	})

	// Server order, not sorted by title or Id; an agent with no title shows
	// "Untitled agent" on its card, while the sidebar still shows its Id.
	// The Agents directory's cards are the content area's card buttons, right
	// of the sidebar; the sidebar lists the same agents in its Agents group.
	wantCards := []string{"Writer", "Researcher", "Untitled agent"}
	if got := agentCardTitles(f.tt, wantCards...); !slices.Equal(got, wantCards) {
		t.Errorf("agent cards %q, want %q in server order; texts %q", got, wantCards, f.tt.Texts())
	}
	wantSidebar := []string{"Writer", "Researcher", "agt-c"}
	var sidebarRows []string
	for _, title := range wantSidebar {
		sidebarRows = append(sidebarRows, sidebarAgentRow(t, f.tt, title).Name)
	}
	if !slices.Equal(sidebarRows, wantSidebar) {
		t.Errorf("sidebar agent rows %q, want %q in server order", sidebarRows, wantSidebar)
	}
	for _, unwanted := range []string{"Loading agents…", "No agents yet", "Agents placeholder"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q shown with the agents listed; texts %q", unwanted, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("Retry"); ok {
		t.Errorf("Retry shown with the agents listed; texts %q", f.tt.Texts())
	}

	// The workspace shown is the first workspace's name, in the sidebar.
	if !f.tt.HasExactText("Acme") {
		t.Errorf("workspace name Acme not shown; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Other") {
		t.Errorf("second workspace shown; texts %q", f.tt.Texts())
	}
	wsBox, ok := f.tt.Find("Acme")
	if !ok {
		t.Fatalf("no box for the workspace name; texts %q", f.tt.Texts())
	}
	headingBox := headingBounds(t, f.tt, "Agents")
	if wsBox.X >= headingBox.X {
		t.Errorf("workspace name at x=%v is not left of the heading at x=%v", wsBox.X, headingBox.X)
	}
	// No token is ever shown.
	for _, text := range f.tt.Texts() {
		if strings.Contains(text, sessiontest.AccessToken) || strings.Contains(text, sessiontest.RefreshToken) {
			t.Errorf("the window shows a token: %q", text)
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellAgentsEmpty checks the empty states: "No agents yet" for an
// empty agent list and no workspace name for no workspaces.
func TestShellAgentsEmpty(t *testing.T) {
	f := newSessionFixture(t, nil)
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the empty state", func() bool { return f.tt.HasExactText("No agents yet") })

	for _, unwanted := range []string{"Loading agents…", "Agents placeholder"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q shown for the empty state; texts %q", unwanted, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("Retry"); ok {
		t.Errorf("Retry shown for the empty state; texts %q", f.tt.Texts())
	}
	// Nothing stands where a workspace name would: the title bar (its
	// NavigationBar, tab strip and right cluster), the sidebar (its header,
	// the sections, the Agents group's empty state and the footer) and the
	// directory's heading, search field and empty state.
	want := []string{
		"Back", "Forward", "Recent pages", "Chat tabs", "Agents", "New tab",
		"Currently using cloud sync", "Minimize window", "Maximize window", "Close window",
		"Sections", Brand, "Home", "Agents", "Library", "Settings",
		"Agents", "No agents yet", "Help", "Settings",
		"Agents", "Search agents", "No agents yet",
	}
	if got := f.tt.Texts(); !slices.Equal(got, want) {
		t.Errorf("texts %q, want %q (no workspace name in the sidebar)", got, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellAgentsErrorRetry checks the error state: the error message and
// Retry, and that Retry reloads both requests and shows the agents once the
// server recovers.
func TestShellAgentsErrorRetry(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		title := "Researcher"
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(sessiontest.Agent{Id: "agt-1", Title: &title})
		s.FailAgents(500, "the agent store is down")
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the error state", func() bool {
		return f.tt.HasText("Could not load agents")
	})

	for _, want := range []string{"Could not load agents", "HTTP 500", "the agent store is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("error message does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("Retry"); !ok {
		t.Errorf("Retry button missing on the error state; texts %q", f.tt.Texts())
	}
	for _, unwanted := range []string{"Loading agents…", "No agents yet", "Agents placeholder", "Acme"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q shown on the error state; texts %q", unwanted, f.tt.Texts())
		}
	}
	if got := requestCount(f.stub, "/api/v1/workspaces"); got != 1 {
		t.Errorf("workspace list requested %d times, want 1", got)
	}
	if got := requestCount(f.stub, "/api/v1/agents"); got != 1 {
		t.Errorf("agent list requested %d times, want 1", got)
	}

	// The server recovers; Retry reloads both requests.
	f.stub.FailAgents(0, "")
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the agents after Retry", func() bool { return f.tt.HasExactText("Researcher") })
	if !f.tt.HasExactText("Acme") {
		t.Errorf("workspace name missing after Retry; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Could not load agents") || f.tt.HasExactText("Loading agents…") {
		t.Errorf("error or loading text still shown after Retry; texts %q", f.tt.Texts())
	}
	if got := requestCount(f.stub, "/api/v1/workspaces"); got != 2 {
		t.Errorf("workspace list requested %d times, want 2 (Retry reloads it)", got)
	}
	if got := requestCount(f.stub, "/api/v1/agents"); got != 2 {
		t.Errorf("agent list requested %d times, want 2 (Retry reloads it)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellAgentsWorkspacesError checks that a failed workspace list is the
// error state too, with its message and Retry.
func TestShellAgentsWorkspacesError(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.FailWorkspaces(503, "workspaces are unavailable")
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the error state", func() bool {
		return f.tt.HasText("Could not load workspaces")
	})
	for _, want := range []string{"Could not load workspaces", "HTTP 503", "workspaces are unavailable"} {
		if !f.tt.HasText(want) {
			t.Errorf("error message does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("Retry"); !ok {
		t.Errorf("Retry button missing on the error state; texts %q", f.tt.Texts())
	}
}

// TestShellAgents401RefreshLoads checks the shell path of a 401: the list
// endpoints refuse the stored token, the session refreshes it once and
// retries, and the agents and workspace name show.
func TestShellAgents401RefreshLoads(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		title := "Researcher"
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(sessiontest.Agent{Id: "agt-1", Title: &title})
		s.RequireToken(sessiontest.NewAccessToken)
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents after the refresh", func() bool {
		return f.tt.HasExactText("Researcher") && f.tt.HasExactText("Acme")
	})
	if forms := f.stub.TokenForms(); len(forms) != 1 {
		t.Errorf("token endpoint called %d times, want one refresh", len(forms))
	}
	reqs := f.stub.Requests()
	if len(reqs) == 0 || reqs[len(reqs)-1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("requests = %+v, last not with the refreshed token", reqs)
	}
}

// TestShellFailedRefreshShowsSignedOutError checks that a 401 whose refresh
// fails non-retryably leaves the F-050 signed-out error state: the Settings
// area shows the expired-session error with Sign in and the server URL, and
// the Agents section is the placeholder again.
func TestShellFailedRefreshShowsSignedOutError(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.RequireToken(sessiontest.NewAccessToken)
		s.FailToken(400, "invalid_grant", "refresh token revoked")
	})
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	eventually(t, f.tt, "the signed-out error", func() bool {
		return f.tt.HasText("Your session has expired") && f.tt.HasText("invalid_grant")
	})
	if _, ok := f.tt.Find("Server URL"); !ok {
		t.Errorf("server URL field missing after the session expired; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.Find("Sign in"); !ok {
		t.Errorf("Sign in button missing after the session expired; texts %q", f.tt.Texts())
	}
	if f.tt.HasText("Signed in to ") {
		t.Errorf("still shown as signed in; texts %q", f.tt.Texts())
	}

	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	f.tt.Frame()
	if !f.tt.HasExactText("Agents placeholder") {
		t.Errorf("Agents placeholder missing after the session expired; texts %q", f.tt.Texts())
	}
	for _, unwanted := range []string{"Acme", "Loading agents…", "No agents yet"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q shown after the session expired; texts %q", unwanted, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("Retry"); ok {
		t.Errorf("session Retry shown on the placeholder; texts %q", f.tt.Texts())
	}
	if _, ok := f.store.get(); ok {
		t.Error("tokens kept after invalid_grant")
	}
}

// TestShellSignOutClearsAndSignInReloads checks that signing out through the
// Settings area clears the workspace name and the agents and leaves the
// F-050 signed-out UI and the Agents placeholder, and that signing in again
// loads them again.
func TestShellSignOutClearsAndSignInReloads(t *testing.T) {
	f := newSignInFixture(t, func(s *sessiontest.Server) {
		title := "Researcher"
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(sessiontest.Agent{Id: "agt-1", Title: &title})
	})
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if _, ok := f.tt.Find("Sign in"); !ok {
		t.Fatalf("Sign in button missing when signed out; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	eventually(t, f.tt, "signed in", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents after sign-in", func() bool {
		return f.tt.HasExactText("Researcher") && f.tt.HasExactText("Acme")
	})

	// Signing out clears the workspace name and the agents and brings the
	// sign-in UI back.
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if _, ok := f.tt.Find("Sign out"); !ok {
		t.Fatalf("Sign out button missing when signed in; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Sign out"); err != nil {
		t.Fatalf("click Sign out: %v", err)
	}
	eventually(t, f.tt, "signed out", func() bool {
		_, ok := f.tt.Find("Sign in")
		return ok && !f.tt.HasText("Signed in to ")
	})
	if f.tt.HasExactText("Acme") {
		t.Errorf("workspace name kept after Sign out; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Researcher") {
		t.Errorf("agent kept after Sign out; texts %q", f.tt.Texts())
	}
	if st := f.sess.State(); st.Status != session.Idle || st.WorkspaceName != "" || len(st.Agents) != 0 {
		t.Errorf("session state after Sign out = %+v, want idle and empty", st)
	}
	if _, ok := f.store.get(); ok {
		t.Error("tokens kept after Sign out")
	}

	// The Agents section is the placeholder again.
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	f.tt.Frame()
	if !f.tt.HasExactText("Agents placeholder") {
		t.Errorf("Agents placeholder missing after Sign out; texts %q", f.tt.Texts())
	}
	for _, unwanted := range []string{"Researcher", "Acme", "Loading agents…", "No agents yet"} {
		if f.tt.HasExactText(unwanted) {
			t.Errorf("%q shown after Sign out; texts %q", unwanted, f.tt.Texts())
		}
	}

	// Signing in again loads the workspace and the agents again.
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in again: %v", err)
	}
	eventually(t, f.tt, "signed in again", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents after signing in again", func() bool {
		return f.tt.HasExactText("Researcher") && f.tt.HasExactText("Acme")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
