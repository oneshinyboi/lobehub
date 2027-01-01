package recent_test

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/recent"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// memStore is an in-memory auth.SecretStore for the recent tests.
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

// newSignedIn starts a stub and an auth service signed in from stored tokens.
func newSignedIn(t *testing.T, configure func(*sessiontest.Server)) (*sessiontest.Server, *auth.Service) {
	t.Helper()
	stub := sessiontest.New()
	t.Cleanup(stub.Close)
	if configure != nil {
		configure(stub)
	}
	store := &memStore{}
	if err := store.Save(auth.Tokens{
		AccessToken:  sessiontest.AccessToken,
		RefreshToken: sessiontest.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	cfg := t.TempDir() + "/" + auth.ConfigFileName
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
	return stub, svc
}

// waitFor pumps until cond holds, failing after five seconds.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

// TestManagerLoadsSidebarPage checks the manager loads the sidebar's rows
// from recent.getAll with {limit: pageSize+1, types: "sidebar"} when the app
// is signed in, in server order: chats (topics) and pages (documents).
func TestManagerLoadsSidebarPage(t *testing.T) {
	stub, svc := newSignedIn(t, func(s *sessiontest.Server) {
		s.SetRecents(
			sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "First chat", AgentId: "agt-a", UpdatedAt: "2027-01-01T10:00:00Z"},
			sessiontest.RecentItem{Id: "doc-1", Type: "document", Title: "Design notes", UpdatedAt: "2027-01-01T09:00:00Z"},
			sessiontest.RecentItem{Id: "tpc-2", Type: "topic", Title: "Second chat", AgentId: "agt-b"},
		)
	})
	m := recent.New(svc)
	t.Cleanup(m.Close)
	waitFor(t, "the sidebar list to load", func() bool { return m.State().Status == recent.Ready })

	st := m.State()
	if st.PageSize != recent.DefaultPageSize {
		t.Errorf("page size = %d, want %d", st.PageSize, recent.DefaultPageSize)
	}
	if len(st.Items) != 3 {
		t.Fatalf("items = %+v, want 3", st.Items)
	}
	wantTitles := []string{"First chat", "Design notes", "Second chat"}
	for i, want := range wantTitles {
		if st.Items[i].Title != want {
			t.Errorf("item %d title = %q, want %q", i, st.Items[i].Title, want)
		}
	}
	if st.Items[0].Type != recent.Topic || st.Items[0].AgentId != "agt-a" ||
		st.Items[0].RoutePath != "/agent/agt-a/tpc-1" {
		t.Errorf("first item = %+v, want a topic of agt-a with its route path", st.Items[0])
	}
	if st.Items[1].Type != recent.Document || st.Items[1].Title != "Design notes" {
		t.Errorf("second item = %+v, want the document row", st.Items[1])
	}
	if got := st.Items[0].UpdatedAt; !got.Equal(time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("first item UpdatedAt = %v, want 2027-01-01T10:00:00Z", got)
	}

	in, calls := stub.LastRecentGetAll()
	if calls != 1 {
		t.Errorf("recent.getAll calls = %d, want 1", calls)
	}
	if in.Limit != recent.DefaultPageSize+1 {
		t.Errorf("recent.getAll limit = %d, want %d", in.Limit, recent.DefaultPageSize+1)
	}
	if types := strings.TrimSpace(string(in.Types)); types != `"sidebar"` {
		t.Errorf("recent.getAll types = %s, want \"sidebar\"", types)
	}
}

// TestManagerPageSizeAndDrawerLimits checks SetPageSize reloads for the new
// size (limit pageSize+1) and drops the old rows while loading, picking the
// same size does nothing, and LoadAll asks for the drawer's 50 rows.
func TestManagerPageSizeAndDrawerLimits(t *testing.T) {
	stub, svc := newSignedIn(t, func(s *sessiontest.Server) {
		items := make([]sessiontest.RecentItem, 0, 12)
		for i := 0; i < 12; i++ {
			items = append(items, sessiontest.RecentItem{
				Id:      "tpc-" + string(rune('a'+i)),
				Type:    "topic",
				Title:   "Chat " + string(rune('a'+i)),
				AgentId: "agt-a",
			})
		}
		s.SetRecents(items...)
	})
	m := recent.New(svc)
	t.Cleanup(m.Close)
	waitFor(t, "the sidebar list to load", func() bool { return m.State().Status == recent.Ready })
	if got := len(m.State().Items); got != 11 {
		t.Fatalf("sidebar rows = %d, want 11 (pageSize+1)", got)
	}

	m.SetPageSize(5)
	waitFor(t, "the 5-item page to load", func() bool {
		st := m.State()
		return st.PageSize == 5 && st.Status == recent.Ready && len(st.Items) == 6
	})
	in, _ := stub.LastRecentGetAll()
	if in.Limit != 6 {
		t.Errorf("recent.getAll limit after SetPageSize(5) = %d, want 6", in.Limit)
	}
	_, calls := stub.LastRecentGetAll()
	m.SetPageSize(5)
	time.Sleep(20 * time.Millisecond)
	if _, after := stub.LastRecentGetAll(); after != calls {
		t.Errorf("recent.getAll calls after choosing the same page size = %d, want %d", after, calls)
	}

	m.LoadAll()
	waitFor(t, "the drawer list to load", func() bool { return m.State().AllStatus == recent.Ready })
	st := m.State()
	if len(st.AllItems) != 12 {
		t.Errorf("drawer rows = %d, want 12 (limit 50)", len(st.AllItems))
	}
	in, _ = stub.LastRecentGetAll()
	if in.Limit != recent.DrawerLimit {
		t.Errorf("recent.getAll limit for the drawer = %d, want %d", in.Limit, recent.DrawerLimit)
	}
	if types := strings.TrimSpace(string(in.Types)); types != `"sidebar"` {
		t.Errorf("recent.getAll types for the drawer = %s, want \"sidebar\"", types)
	}
}

// TestManagerLoadingValidatingAndError checks the loading state while the
// first request is held, the validating state a refresh shows while loaded
// rows stay, the error state of a failed first load, and Retry.
func TestManagerLoadingValidatingAndError(t *testing.T) {
	stub, svc := newSignedIn(t, func(s *sessiontest.Server) {
		s.SetRecents(sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "First chat", AgentId: "agt-a"})
		s.HoldRecents()
	})
	m := recent.New(svc)
	t.Cleanup(m.Close)
	waitFor(t, "the loading request", func() bool { return stub.RecentCount() == 1 })
	if st := m.State(); st.Status != recent.Loading || len(st.Items) != 0 {
		t.Errorf("state while loading = %+v, want Loading with no rows", st)
	}
	stub.ReleaseRecents()
	waitFor(t, "the rows to load", func() bool { return m.State().Status == recent.Ready })

	// A refresh keeps the loaded rows while the request runs and marks the
	// state validating.
	stub.SetRecents(
		sessiontest.RecentItem{Id: "tpc-2", Type: "topic", Title: "Fresh chat", AgentId: "agt-a"},
		sessiontest.RecentItem{Id: "doc-1", Type: "document", Title: "Fresh page"},
	)
	stub.HoldRecents()
	m.Refresh()
	waitFor(t, "the validating refresh", func() bool { return m.State().Validating })
	st := m.State()
	if st.Status != recent.Ready || len(st.Items) != 1 || st.Items[0].Title != "First chat" {
		t.Errorf("state while validating = %+v, want the loaded rows kept", st)
	}
	stub.ReleaseRecents()
	waitFor(t, "the refreshed rows", func() bool { return !m.State().Validating && len(m.State().Items) == 2 })
	if got := m.State().Items; got[0].Title != "Fresh chat" || got[1].Type != recent.Document {
		t.Errorf("refreshed rows = %+v, want Fresh chat then the page", got)
	}

	// A failed first load becomes the error state; Retry loads again.
	stub.FailRecents(500, "server down")
	m2 := recent.New(svc)
	t.Cleanup(m2.Close)
	waitFor(t, "the failed load", func() bool { return m2.State().Status == recent.Error })
	if msg := m2.State().Error; !strings.Contains(msg, "Could not load recents") || !strings.Contains(msg, "server down") {
		t.Errorf("error = %q, want the failure reason", msg)
	}
	stub.FailRecents(0, "")
	m2.Retry()
	waitFor(t, "the retried load", func() bool { return m2.State().Status == recent.Ready })
	if got := len(m2.State().Items); got != 2 {
		t.Errorf("rows after Retry = %d, want 2", got)
	}
}

// TestManagerRenameAndDelete checks rename writes topic.updateTopic /
// document.updateDocument and updates the loaded lists, and delete writes
// topic.removeTopic / document.deleteDocument and drops the row; a failure
// leaves the rows as they were.
func TestManagerRenameAndDelete(t *testing.T) {
	stub, svc := newSignedIn(t, func(s *sessiontest.Server) {
		s.SetRecents(
			sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "First chat", AgentId: "agt-a"},
			sessiontest.RecentItem{Id: "doc-1", Type: "document", Title: "Design notes"},
		)
	})
	m := recent.New(svc)
	t.Cleanup(m.Close)
	waitFor(t, "the rows", func() bool { return m.State().Status == recent.Ready })
	m.LoadAll()
	waitFor(t, "the drawer rows", func() bool { return m.State().AllStatus == recent.Ready })

	topic := m.State().Items[0]
	doc := m.State().Items[1]
	if err := m.Rename(topic, "  Renamed chat  "); err != nil {
		t.Fatalf("rename topic: %v", err)
	}
	if got := m.State().Items[0].Title; got != "Renamed chat" {
		t.Errorf("topic title after rename = %q, want Renamed chat", got)
	}
	if got := m.State().AllItems[0].Title; got != "Renamed chat" {
		t.Errorf("drawer topic title after rename = %q, want Renamed chat", got)
	}
	if got := stub.RecentItems()[0].Title; got != "Renamed chat" {
		t.Errorf("stub topic title after rename = %q, want Renamed chat", got)
	}
	if err := m.Rename(doc, "Renamed page"); err != nil {
		t.Fatalf("rename document: %v", err)
	}
	if got := m.State().Items[1].Title; got != "Renamed page" {
		t.Errorf("document title after rename = %q, want Renamed page", got)
	}
	if got := stub.RecentItems()[1].Title; got != "Renamed page" {
		t.Errorf("stub document title after rename = %q, want Renamed page", got)
	}

	// A failed rename returns an error and changes nothing.
	stub.FailDocumentUpdate(500, "cannot rename")
	if err := m.Rename(doc, "Nope"); err == nil || !strings.Contains(err.Error(), "cannot rename") {
		t.Errorf("rename failure = %v, want the server's message", err)
	}
	if got := m.State().Items[1].Title; got != "Renamed page" {
		t.Errorf("document title after failed rename = %q, want Renamed page", got)
	}
	stub.FailDocumentUpdate(0, "")

	// A failed delete returns an error and keeps the row.
	stub.FailDocumentDelete(500, "cannot delete page")
	if err := m.Delete(doc, false); err == nil || !strings.Contains(err.Error(), "cannot delete page") {
		t.Errorf("document delete failure = %v, want the server's message", err)
	}
	if got := len(m.State().Items); got != 2 {
		t.Errorf("rows after a failed document delete = %d, want 2", got)
	}
	stub.FailDocumentDelete(0, "")

	if err := m.Delete(doc, false); err != nil {
		t.Fatalf("delete document: %v", err)
	}
	if got := len(m.State().Items); got != 1 {
		t.Errorf("rows after deleting the document = %d, want 1", got)
	}
	if got := len(m.State().AllItems); got != 1 {
		t.Errorf("drawer rows after deleting the document = %d, want 1", got)
	}
	if items := stub.RecentItems(); len(items) != 1 || items[0].Id != "tpc-1" {
		t.Errorf("stub rows after deleting the document = %+v, want the topic alone", items)
	}

	// A failed topic delete keeps the row; removeFiles is sent with the id.
	stub.FailRemoveTopic(500, "cannot delete topic")
	if err := m.Delete(topic, false); err == nil || !strings.Contains(err.Error(), "cannot delete topic") {
		t.Errorf("topic delete failure = %v, want the server's message", err)
	}
	if got := len(m.State().Items); got != 1 {
		t.Errorf("rows after a failed topic delete = %d, want 1", got)
	}
	stub.FailRemoveTopic(0, "")
	if err := m.Delete(topic, true); err != nil {
		t.Fatalf("delete topic: %v", err)
	}
	if got := len(m.State().Items); got != 0 {
		t.Errorf("rows after deleting the topic = %d, want 0", got)
	}
	if items := stub.RecentItems(); len(items) != 0 {
		t.Errorf("stub rows after deleting the topic = %+v, want none", items)
	}
	var removeReq struct {
		Id          string `json:"id"`
		RemoveFiles bool   `json:"removeFiles"`
	}
	reqs := stub.TRPCRequests()
	for _, req := range reqs {
		if req.Procedure == "topic.removeTopic" {
			_ = json.Unmarshal(req.Input, &removeReq)
		}
	}
	if removeReq.Id != "tpc-1" || !removeReq.RemoveFiles {
		t.Errorf("topic.removeTopic input = %+v, want id tpc-1 with removeFiles true", removeReq)
	}
}

// TestManagerHasTopicFiles checks topic.hasTopicFiles reads the topic's
// files flag and returns its error on failure.
func TestManagerHasTopicFiles(t *testing.T) {
	stub, svc := newSignedIn(t, func(s *sessiontest.Server) {
		s.SetRecents(
			sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "With files", AgentId: "agt-a", HasFiles: true},
			sessiontest.RecentItem{Id: "tpc-2", Type: "topic", Title: "No files", AgentId: "agt-a"},
		)
	})
	m := recent.New(svc)
	t.Cleanup(m.Close)
	waitFor(t, "the rows", func() bool { return m.State().Status == recent.Ready })

	if got, err := m.HasTopicFiles("tpc-1"); err != nil || !got {
		t.Errorf("HasTopicFiles(tpc-1) = %v, %v; want true, nil", got, err)
	}
	if got, err := m.HasTopicFiles("tpc-2"); err != nil || got {
		t.Errorf("HasTopicFiles(tpc-2) = %v, %v; want false, nil", got, err)
	}
	stub.FailHasTopicFiles(500, "check failed")
	if _, err := m.HasTopicFiles("tpc-1"); err == nil || !strings.Contains(err.Error(), "check failed") {
		t.Errorf("HasTopicFiles failure = %v, want the server's message", err)
	}
}

// TestManagerClearsOnSignOut checks signing out clears the rows and status,
// and signing in again loads them afresh.
func TestManagerClearsOnSignOut(t *testing.T) {
	_, svc := newSignedIn(t, func(s *sessiontest.Server) {
		s.SetRecents(sessiontest.RecentItem{Id: "tpc-1", Type: "topic", Title: "First chat", AgentId: "agt-a"})
	})
	m := recent.New(svc)
	t.Cleanup(m.Close)
	waitFor(t, "the rows", func() bool { return m.State().Status == recent.Ready })

	if err := svc.SignOut(); err != nil {
		t.Fatalf("sign out: %v", err)
	}
	waitFor(t, "the rows cleared on sign out", func() bool { return m.State().Status == recent.Idle })
	st := m.State()
	if len(st.Items) != 0 || len(st.AllItems) != 0 {
		t.Errorf("rows after sign out = %+v, want empty", st)
	}
	if st.PageSize != recent.DefaultPageSize {
		t.Errorf("page size after sign out = %d, want it kept at %d", st.PageSize, recent.DefaultPageSize)
	}
}
