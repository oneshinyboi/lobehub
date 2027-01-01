package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// TestAppChatShowsConversationsAndMessages checks the app wiring of the
// conversation history: an app signed in to the test server opens an agent,
// loads its topics, selects one and renders the topic's messages as Markdown.
func TestAppChatShowsConversationsAndMessages(t *testing.T) {
	userData := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, userData)

	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	title, model, provider := "Researcher", "gpt-4o", "openai"
	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	stub.SetAgents(sessiontest.Agent{
		Id:       "agt-1",
		Title:    &title,
		Model:    &model,
		Provider: &provider,
	})
	chatTitle := "First chat"
	assistant := "Saved **reply**"
	stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: &chatTitle})
	stub.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: &assistant})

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
	tt := ui.NewTester(a.Shell.View, DefaultWidth, DefaultHeight)
	t.Cleanup(tt.Close)
	if err := tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, tt, "the agents to load", func() bool { return tt.HasExactText("Researcher") })
	if err := tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	eventually(t, tt, "the conversations to load", func() bool { return tt.HasExactText("First chat") })
	if err := tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, tt, "the topic's message rendered as Markdown", func() bool {
		return tt.HasText("reply") && !tt.HasText("**reply**")
	})
	if msg, ok := tt.AccessByRole(ui.RoleTextField, "Message"); !ok || msg.Disabled {
		t.Errorf("Message composer in the selected conversation = %+v (present %v), want present and enabled", msg, ok)
	}
	if tt.HasText("start a new chat to write") {
		t.Errorf("a read-only note shown in the selected conversation; texts %q", tt.Texts())
	}
	reqs := stub.TRPCRequests()
	wantProcedures := []string{"recent.getAll", "topic.getTopics", "message.getMessages"}
	if len(reqs) != len(wantProcedures) {
		t.Fatalf("tRPC requests = %d, want %v", len(reqs), wantProcedures)
	}
	for i, want := range wantProcedures {
		if reqs[i].Procedure != want {
			t.Errorf("procedure %d = %q, want %q", i, reqs[i].Procedure, want)
		}
	}
	for _, req := range reqs {
		if req.Authorization != "Bearer "+sessiontest.AccessToken {
			t.Errorf("%s Authorization = %q, want Bearer %s", req.Procedure, req.Authorization, sessiontest.AccessToken)
		}
		if req.OidcAuth != sessiontest.AccessToken {
			t.Errorf("%s Oidc-Auth = %q, want %s", req.Procedure, req.OidcAuth, sessiontest.AccessToken)
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
