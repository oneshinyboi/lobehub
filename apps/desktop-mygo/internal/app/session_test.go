package app

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/shell"
)

// TestAppLoadsWorkspaceAndAgents checks that the app created by NewWith
// loads the workspace and the agents from the server when signed in, shows
// them in the shell, and clears them on Sign out.
func TestAppLoadsWorkspaceAndAgents(t *testing.T) {
	userData := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, userData)

	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	title := "Researcher"
	stub.SetWorkspaces(
		sessiontest.Workspace{Id: "ws-1", Name: "Acme"},
		sessiontest.Workspace{Id: "ws-2", Name: "Other"},
	)
	stub.SetAgents(
		sessiontest.Agent{Id: "agt-a", Title: &title},
		sessiontest.Agent{Id: "agt-b"},
	)

	store := &memStore{}
	if err := store.Save(auth.Tokens{
		AccessToken:  sessiontest.AccessToken,
		RefreshToken: sessiontest.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveConfig(filepath.Join(userData, auth.ConfigFileName), auth.Config{ServerURL: stub.URL()}); err != nil {
		t.Fatal(err)
	}

	a := NewWith(auth.Options{Store: store, Getenv: func(string) string { return "" }})
	t.Cleanup(a.Stop)
	if a.Session == nil {
		t.Fatal("app has no session manager")
	}
	if st := a.Auth.State(); st.Phase != auth.SignedIn {
		t.Fatalf("auth state = %+v, want signed in from the stored tokens", st)
	}

	tt := ui.NewTester(a.Shell.View, DefaultWidth, DefaultHeight)
	t.Cleanup(tt.Close)
	if err := tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, tt, "the agents to load", func() bool {
		return tt.HasExactText("Researcher") && tt.HasExactText("agt-b")
	})

	// The agents in server order, the first workspace's name in the sidebar:
	// the Agents directory's cards are the content area's card buttons, right
	// of the sidebar — an agent with no title shows "Untitled agent" there —
	// and the sidebar lists the agents in its own Agents group with its Id.
	var cards []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Bounds.X >= shell.SidebarWidth &&
			(a.Name == "Researcher" || a.Name == "Untitled agent") {
			cards = append(cards, a.Name)
		}
	}
	if !slices.Equal(cards, []string{"Researcher", "Untitled agent"}) {
		t.Errorf("agent cards %q, want Researcher then Untitled agent; texts %q", cards, tt.Texts())
	}
	if !tt.HasExactText("Acme") {
		t.Errorf("workspace name Acme not shown; texts %q", tt.Texts())
	}
	if tt.HasExactText("Other") {
		t.Errorf("second workspace shown; texts %q", tt.Texts())
	}

	// The session requested both lists with the stored access token.
	reqs := stub.Requests()
	if len(reqs) != 2 {
		t.Fatalf("requests = %+v, want the workspace list and the agent list", reqs)
	}
	wantPaths := []string{"/api/v1/workspaces", "/api/v1/agents"}
	for i, path := range wantPaths {
		if reqs[i].Path != path {
			t.Errorf("request %d path = %q, want %q", i, reqs[i].Path, path)
		}
		if reqs[i].Authorization != "Bearer "+sessiontest.AccessToken {
			t.Errorf("request %d Authorization = %q, want Bearer %s", i, reqs[i].Authorization, sessiontest.AccessToken)
		}
	}
	st := a.Session.State()
	if st.Status != session.Ready || st.WorkspaceName != "Acme" || len(st.Agents) != 2 {
		t.Errorf("session state = %+v, want ready with Acme and two agents", st)
	}

	// Signing out through the shell clears the workspace name and the agents
	// and returns the Agents section to its placeholder.
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if err := tt.Click("Sign out"); err != nil {
		t.Fatalf("click Sign out: %v", err)
	}
	eventually(t, tt, "signed out", func() bool {
		_, ok := tt.Find("Sign in")
		return ok && !tt.HasText("Signed in to ")
	})
	if tt.HasExactText("Acme") || tt.HasExactText("Researcher") || tt.HasExactText("agt-b") {
		t.Errorf("workspace or agents kept after Sign out; texts %q", tt.Texts())
	}
	if err := tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText("Agents placeholder") {
		t.Errorf("Agents placeholder missing after Sign out; texts %q", tt.Texts())
	}
	if st := a.Session.State(); st.Status != session.Idle || st.WorkspaceName != "" || len(st.Agents) != 0 {
		t.Errorf("session state after Sign out = %+v, want idle and empty", st)
	}
	if _, ok := store.get(); ok {
		t.Error("tokens kept after Sign out")
	}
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

// contentTexts returns the texts of the window's content area — right of the
// sidebar — in tree order.
func contentTexts(tt *ui.Tester) []string {
	var out []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleText && a.Bounds.X >= shell.SidebarWidth {
			out = append(out, a.Name)
		}
	}
	return out
}
