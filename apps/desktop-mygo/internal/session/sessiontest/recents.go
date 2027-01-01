package sessiontest

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// This file holds the stub's answers for the sidebar's Recents group and the
// All recents drawer: recent.getAll {limit, types}, and the row actions'
// writes — topic.hasTopicFiles {ids}, document.updateDocument {id, title} and
// document.deleteDocument {id} (topic.updateTopic and topic.removeTopic live
// in topics.go and keep the stored recent rows in step) — with their failure,
// token and in-flight controls.

// RecentItem is one row recent.getAll answers with: its id, its type
// ("topic", "document" or "task"), its title, the topic's agent id, its route
// path, its updatedAt timestamp (RFC 3339; empty sends the stub's own stamp)
// and whether a topic holds uploaded files (topic.hasTopicFiles). RoutePath
// derived when empty is /agent/<agentId>/<id> for a topic and
// /resource/page/<id> for a document.
type RecentItem struct {
	Id        string
	Type      string
	Title     string
	AgentId   string
	RoutePath string
	UpdatedAt string
	HasFiles  bool
}

// RecentGetAll is the input of one recent.getAll request: the row limit and
// the requested type set (a "sidebar" string or a JSON array of types).
type RecentGetAll struct {
	Limit int
	Types json.RawMessage
}

// recentsControls holds the recent queries' and document mutations' controls;
// Server.mu protects them and Server.applyRecentsControls reads them under
// it.
type recentsControls struct {
	items []RecentItem

	failRecents        int
	failRecentsMessage string

	requireRecentsToken string

	recentsGate chan struct{}

	failHasTopicFiles        int
	failHasTopicFilesMessage string

	failDocumentUpdate        int
	failDocumentUpdateMessage string

	failDocumentDelete        int
	failDocumentDeleteMessage string

	// lastGetAll is the input of the last recent.getAll request received and
	// getAllCalls how many arrived.
	lastGetAll  RecentGetAll
	getAllCalls int
}

// applyRecentsControls records the input of a recent.getAll request and sets
// serveTRPC's token, failure and gate rules for the procedures this file
// serves; it leaves every other procedure's untouched. The caller holds s.mu.
func (s *Server) applyRecentsControls(procedure string, input json.RawMessage, require *string, fail *int, failMessage *string, gate *chan struct{}) {
	if procedure == "" {
		return
	}
	if s.recents == nil {
		s.recents = &recentsControls{}
	}
	switch procedure {
	case "recent.getAll":
		var in struct {
			Limit int             `json:"limit"`
			Types json.RawMessage `json:"types"`
		}
		_ = json.Unmarshal(input, &in)
		s.recents.lastGetAll = RecentGetAll{Limit: in.Limit, Types: append(json.RawMessage(nil), in.Types...)}
		s.recents.getAllCalls++
		*require = s.recents.requireRecentsToken
		*fail = s.recents.failRecents
		*failMessage = s.recents.failRecentsMessage
		*gate = s.recents.recentsGate
	case "topic.hasTopicFiles":
		*fail = s.recents.failHasTopicFiles
		*failMessage = s.recents.failHasTopicFilesMessage
	case "document.updateDocument":
		*fail = s.recents.failDocumentUpdate
		*failMessage = s.recents.failDocumentUpdateMessage
	case "document.deleteDocument":
		*fail = s.recents.failDocumentDelete
		*failMessage = s.recents.failDocumentDeleteMessage
	}
}

// SetRecents sets the rows recent.getAll answers with, in order.
func (s *Server) SetRecents(items ...RecentItem) {
	s.mu.Lock()
	s.recents = s.recentsControls()
	s.recents.items = append([]RecentItem(nil), items...)
	s.mu.Unlock()
}

// recentsControls returns the recents controls, creating them if nil. The
// caller holds s.mu.
func (s *Server) recentsControls() *recentsControls {
	if s.recents == nil {
		s.recents = &recentsControls{}
	}
	return s.recents
}

// RecentItems returns the stored recent rows, in order.
func (s *Server) RecentItems() []RecentItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.recents == nil {
		return nil
	}
	return append([]RecentItem(nil), s.recents.items...)
}

// FailRecents makes recent.getAll answer status with a tRPC error message;
// status 0 makes it succeed again.
func (s *Server) FailRecents(status int, message string) {
	s.mu.Lock()
	c := s.recentsControls()
	c.failRecents, c.failRecentsMessage = status, message
	s.mu.Unlock()
}

// RequireRecentsToken makes recent.getAll answer 401 unless the request
// carries Oidc-Auth: token, as the server's lambda tRPC requires; "" accepts
// any token again.
func (s *Server) RequireRecentsToken(token string) {
	s.mu.Lock()
	c := s.recentsControls()
	c.requireRecentsToken = token
	s.mu.Unlock()
}

// HoldRecents makes recent.getAll wait to answer until ReleaseRecents is
// called, so a test can see the loading state.
func (s *Server) HoldRecents() {
	s.mu.Lock()
	c := s.recentsControls()
	c.recentsGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseRecents lets a held recent.getAll answer through.
func (s *Server) ReleaseRecents() {
	s.mu.Lock()
	var gate chan struct{}
	if s.recents != nil {
		gate = s.recents.recentsGate
		s.recents.recentsGate = nil
	}
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// LastRecentGetAll returns the input of the last recent.getAll request and
// how many requests arrived.
func (s *Server) LastRecentGetAll() (RecentGetAll, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.recents == nil {
		return RecentGetAll{}, 0
	}
	in := RecentGetAll{Limit: s.recents.lastGetAll.Limit, Types: append(json.RawMessage(nil), s.recents.lastGetAll.Types...)}
	return in, s.recents.getAllCalls
}

// RecentCount returns how many recent.getAll requests the stub received.
func (s *Server) RecentCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.recents == nil {
		return 0
	}
	return s.recents.getAllCalls
}

// FailHasTopicFiles makes topic.hasTopicFiles answer status with a tRPC error
// message; status 0 makes it succeed again.
func (s *Server) FailHasTopicFiles(status int, message string) {
	s.mu.Lock()
	c := s.recentsControls()
	c.failHasTopicFiles, c.failHasTopicFilesMessage = status, message
	s.mu.Unlock()
}

// FailDocumentUpdate makes document.updateDocument answer status with a tRPC
// error message; status 0 makes it succeed again.
func (s *Server) FailDocumentUpdate(status int, message string) {
	s.mu.Lock()
	c := s.recentsControls()
	c.failDocumentUpdate, c.failDocumentUpdateMessage = status, message
	s.mu.Unlock()
}

// FailDocumentDelete makes document.deleteDocument answer status with a tRPC
// error message; status 0 makes it succeed again.
func (s *Server) FailDocumentDelete(status int, message string) {
	s.mu.Lock()
	c := s.recentsControls()
	c.failDocumentDelete, c.failDocumentDeleteMessage = status, message
	s.mu.Unlock()
}

// recentRoutePath returns the route path of item: its own when set, else
// /agent/<agentId>/<id> for a topic and /resource/page/<id> for a document.
func recentRoutePath(item RecentItem) string {
	if item.RoutePath != "" {
		return item.RoutePath
	}
	if item.Type == "document" {
		return "/resource/page/" + item.Id
	}
	return "/agent/" + item.AgentId + "/" + item.Id
}

// updateRecentTopicTitleLocked rewrites the stored recent topic rows with id
// to title, keeping topic.updateTopic in step with recent.getAll. The caller
// holds s.mu.
func (s *Server) updateRecentTopicTitleLocked(id, title string) {
	if s.recents == nil {
		return
	}
	for i := range s.recents.items {
		if s.recents.items[i].Type == "topic" && s.recents.items[i].Id == id {
			s.recents.items[i].Title = title
		}
	}
}

// removeRecentTopicLocked drops the stored recent topic row with id, keeping
// topic.removeTopic in step with recent.getAll. The caller holds s.mu.
func (s *Server) removeRecentTopicLocked(id string) {
	if s.recents == nil {
		return
	}
	kept := make([]RecentItem, 0, len(s.recents.items))
	for _, item := range s.recents.items {
		if item.Type == "topic" && item.Id == id {
			continue
		}
		kept = append(kept, item)
	}
	s.recents.items = kept
}

// serveRecents answers the procedures this file owns when procedure is one,
// reporting true; every other procedure is left to the caller.
func (s *Server) serveRecents(w http.ResponseWriter, procedure string, input json.RawMessage) bool {
	switch procedure {
	case "recent.getAll":
		s.serveRecentGetAll(w, input)
		return true
	case "topic.hasTopicFiles":
		s.serveHasTopicFiles(w, input)
		return true
	case "document.updateDocument":
		s.serveDocumentUpdate(w, input)
		return true
	case "document.deleteDocument":
		s.serveDocumentDelete(w, input)
		return true
	}
	return false
}

// serveRecentGetAll answers recent.getAll {limit, types}: the stored rows of
// the requested type set — "sidebar" answers chats and pages only — in stored
// order, at most limit rows, with each row's shape as the server sends it.
func (s *Server) serveRecentGetAll(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		Limit int             `json:"limit"`
		Types json.RawMessage `json:"types"`
	}
	_ = json.Unmarshal(input, &in)
	types := recentTypeFilter(in.Types)
	s.mu.Lock()
	all := append([]RecentItem(nil), s.recentsControls().items...)
	s.mu.Unlock()
	limit := in.Limit
	if limit <= 0 {
		limit = 10
	}
	items := make([]map[string]any, 0, len(all))
	values := map[string][]string{}
	for _, item := range all {
		if !types[item.Type] {
			continue
		}
		if len(items) >= limit {
			break
		}
		i := len(items)
		updatedAt := stamp
		if item.UpdatedAt != "" {
			updatedAt = item.UpdatedAt
		}
		title := item.Title
		if title == "" {
			title = "Untitled"
		}
		agentId := any(nil)
		if item.AgentId != "" {
			agentId = item.AgentId
		}
		items = append(items, map[string]any{
			"agentId":              agentId,
			"description":          nil,
			"icon":                 item.Type,
			"id":                   item.Id,
			"lastAssistantMessage": nil,
			"routePath":            recentRoutePath(item),
			"slugTitle":            nil,
			"status":               nil,
			"taskIdentifier":       nil,
			"title":                title,
			"type":                 item.Type,
			"updatedAt":            updatedAt,
			"userId":               "user-1",
		})
		values[fmt.Sprintf("%d.updatedAt", i)] = []string{"Date"}
	}
	writeSuperJSONResult(w, items, values)
}

// recentTypeFilter reads the requested type set: "sidebar" keeps chats and
// pages; an array keeps the named types; an empty set keeps chats and pages.
func recentTypeFilter(raw json.RawMessage) map[string]bool {
	out := map[string]bool{}
	trimmed := string(raw)
	if trimmed == "" || trimmed == "null" {
		out["topic"], out["document"] = true, true
		return out
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		if single == "sidebar" {
			out["topic"], out["document"] = true, true
		}
		return out
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		for _, name := range list {
			out[name] = true
		}
		return out
	}
	out["topic"], out["document"] = true, true
	return out
}

// serveHasTopicFiles answers topic.hasTopicFiles {ids}: whether any of the
// ids is a stored recent topic marked as holding uploaded files.
func (s *Server) serveHasTopicFiles(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		Ids []string `json:"ids"`
	}
	if err := json.Unmarshal(input, &in); err != nil || len(in.Ids) == 0 {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST",
			"topic.hasTopicFiles expects {ids}", "topic.hasTopicFiles")
		return
	}
	s.mu.Lock()
	hasFiles := false
	if s.recents != nil {
		for _, item := range s.recents.items {
			if item.Type == "topic" && item.HasFiles {
				for _, id := range in.Ids {
					if item.Id == id {
						hasFiles = true
					}
				}
			}
		}
	}
	s.mu.Unlock()
	writeSuperJSONResult(w, map[string]any{
		"data":    map[string]any{"hasFiles": hasFiles},
		"success": true,
	}, nil)
}

// serveDocumentUpdate answers document.updateDocument {id, title}: it writes
// the title on the stored recent page row and answers the document the way
// the server's update does.
func (s *Server) serveDocumentUpdate(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		Id    string `json:"id"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Id == "" {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST",
			"document.updateDocument expects {id, title}", "document.updateDocument")
		return
	}
	s.mu.Lock()
	if s.recents != nil {
		for i := range s.recents.items {
			if s.recents.items[i].Type == "document" && s.recents.items[i].Id == in.Id && in.Title != "" {
				s.recents.items[i].Title = in.Title
			}
		}
	}
	if s.docs != nil && in.Title != "" {
		for i := range s.docs.documents {
			if s.docs.documents[i].Id == in.Id {
				s.docs.documents[i].Title = in.Title
			}
		}
	}
	s.mu.Unlock()
	writeSuperJSONResult(w, map[string]any{
		"id":        in.Id,
		"title":     in.Title,
		"updatedAt": stamp,
	}, map[string][]string{"updatedAt": {"Date"}})
}

// serveDocumentDelete answers document.deleteDocument {id}: it drops the
// stored recent page row and answers success.
func (s *Server) serveDocumentDelete(w http.ResponseWriter, input json.RawMessage) {
	var in struct {
		Id string `json:"id"`
	}
	if err := json.Unmarshal(input, &in); err != nil || in.Id == "" {
		writeTRPCError(w, http.StatusBadRequest, "BAD_REQUEST",
			"document.deleteDocument expects {id}", "document.deleteDocument")
		return
	}
	s.mu.Lock()
	if s.recents != nil {
		kept := make([]RecentItem, 0, len(s.recents.items))
		for _, item := range s.recents.items {
			if item.Type == "document" && item.Id == in.Id {
				continue
			}
			kept = append(kept, item)
		}
		s.recents.items = kept
	}
	if s.docs != nil {
		kept := make([]Document, 0, len(s.docs.documents))
		for _, doc := range s.docs.documents {
			if doc.Id != in.Id {
				kept = append(kept, doc)
			}
		}
		s.docs.documents = kept
	}
	s.mu.Unlock()
	writeSuperJSONResult(w, map[string]any{"success": true}, nil)
}
