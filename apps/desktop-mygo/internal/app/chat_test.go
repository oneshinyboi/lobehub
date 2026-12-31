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

// TestAppChatStreamsReply checks the app wiring of the chat: an app signed in
// to the test server opens an agent from the Agents list, sends a message and
// streams the reply as native Markdown through its chat service.
func TestAppChatStreamsReply(t *testing.T) {
	userData := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, userData)

	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	title, model, provider, systemRole := "Researcher", "gpt-4o", "openai", "You are helpful."
	stub.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
	stub.SetAgents(sessiontest.Agent{
		Id:         "agt-1",
		Title:      &title,
		Model:      &model,
		Provider:   &provider,
		SystemRole: &systemRole,
	})
	stub.SetChatChunks("Hello **there**")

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
	tt.Frame()
	if err := tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	tt.Type("Hello")
	if err := tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, tt, "the streamed reply as Markdown", func() bool {
		return tt.HasText("there") && !tt.HasText("**there**")
	})

	calls := stub.ChatRequests()
	if len(calls) != 1 {
		t.Fatalf("chat requests = %d, want 1", len(calls))
	}
	if calls[0].Path != "/webapi/chat/openai" {
		t.Errorf("chat path = %q, want /webapi/chat/openai", calls[0].Path)
	}
	if calls[0].Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("Authorization = %q, want Bearer %s", calls[0].Authorization, sessiontest.AccessToken)
	}
	if !tt.HasExactText("Hello") {
		t.Errorf("user message missing; texts %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
