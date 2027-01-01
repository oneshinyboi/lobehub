package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// branchButtons returns the accessible info of the window's Branch buttons,
// top to bottom.
func branchButtons(tt *ui.Tester) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == "Branch" {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b ui.AccessInfo) int {
		switch {
		case a.Bounds.Y < b.Bounds.Y:
			return -1
		case a.Bounds.Y > b.Bounds.Y:
			return 1
		}
		return 0
	})
	return out
}

// TestAppChatBranchesConversationFromMessage checks the app wiring of
// branching: an app signed in to the test server opens an agent, selects its
// saved conversation, clicks a message's Branch button and ends on the new
// conversation the server forked from that message — its messages loaded
// with message.getMessages while the source conversation stays as it was.
func TestAppChatBranchesConversationFromMessage(t *testing.T) {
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
	question, answer, later := "Old question", "Old answer", "Later answer"
	stub.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: &chatTitle})
	stub.SetMessages("t-1",
		sessiontest.Message{Id: "m-1", Role: "user", Content: &question},
		sessiontest.Message{Id: "m-2", Role: "assistant", Content: &answer},
		sessiontest.Message{Id: "m-3", Role: "assistant", Content: &later},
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
	eventually(t, tt, "the saved conversation's messages and Branch buttons", func() bool {
		msg, ok := tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && !msg.Disabled && tt.HasExactText("Old question") && tt.HasText("Old answer") &&
			len(branchButtons(tt)) == 3
	})

	// Branch from the second message (m-2): the fork holds the first two.
	bs := branchButtons(tt)
	tt.ClickAt(bs[1].Bounds.Center())
	eventually(t, tt, "the forked conversation opened", func() bool {
		reqs := stub.TRPCRequests()
		return len(reqs) == 6 && len(branchButtons(tt)) == 2 &&
			tt.HasExactText("Old question") && tt.HasText("Old answer") && !tt.HasText("Later answer")
	})
	procedures := make([]string, 0, 6)
	for _, req := range stub.TRPCRequests() {
		procedures = append(procedures, req.Procedure)
		if req.Authorization != "Bearer "+sessiontest.AccessToken {
			t.Errorf("%s Authorization = %q, want Bearer %s", req.Procedure, req.Authorization, sessiontest.AccessToken)
		}
		if req.OidcAuth != sessiontest.AccessToken {
			t.Errorf("%s Oidc-Auth = %q, want %s", req.Procedure, req.OidcAuth, sessiontest.AccessToken)
		}
	}
	want := []string{
		"recent.getAll",
		"topic.getTopics",
		"message.getMessages",
		"topic.forkTopic",
		"topic.getTopics",
		"message.getMessages",
	}
	if !slices.Equal(procedures, want) {
		t.Errorf("procedures = %q, want %q", procedures, want)
	}
	var forkInput map[string]any
	_ = json.Unmarshal(stub.TRPCRequests()[3].Input, &forkInput)
	if forkInput["id"] != "t-1" || forkInput["messageId"] != "m-2" || len(forkInput) != 2 {
		t.Errorf("topic.forkTopic input = %v, want {id: t-1, messageId: m-2}", forkInput)
	}
	var loadInput map[string]any
	_ = json.Unmarshal(stub.TRPCRequests()[5].Input, &loadInput)
	if loadInput["topicId"] != "t-fork-1" || loadInput["agentId"] != "agt-1" {
		t.Errorf("fork message load input = %v, want {topicId: t-fork-1, agentId: agt-1}", loadInput)
	}
	if stored := stub.Topics("agt-1"); len(stored) != 2 || stored[0].Id != "t-fork-1" || stored[1].Id != "t-1" {
		t.Errorf("server topics after the branch = %+v, want t-fork-1 and the source t-1", stored)
	}
	if source := stub.Messages("t-1"); len(source) != 3 {
		t.Errorf("source messages after the branch = %+v, want the three unchanged", source)
	}
	if msg, ok := tt.AccessByRole(ui.RoleTextField, "Message"); !ok || msg.Disabled {
		t.Errorf("Message composer after the branch = %+v (present %v), want present and enabled", msg, ok)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
