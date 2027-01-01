package sessiontest

import (
	"net/http"
	"strings"
)

// This file holds the stub's answers for the Docs surface's two lists:
// GET /api/v1/knowledge-bases (the REST KnowledgeBasesList) and
// GET /api/v1/documents (the REST DocumentsList), with their failure and
// in-flight controls.

// KnowledgeBase is a knowledge base GET /api/v1/knowledge-bases answers
// with. Visibility defaults to "public", AccessType to "owner", and an empty
// UpdatedAt or CreatedAt sends the stub's stamp.
type KnowledgeBase struct {
	Id          string
	Name        string
	Description string
	Avatar      string
	Visibility  string
	AccessType  string
	UpdatedAt   string
	CreatedAt   string
}

// Document is a document GET /api/v1/documents answers with. Creator puts it
// in one DocumentsList creator filter: "self" (the default, and the empty
// value) for the caller's own documents, "others" for what teammates shared.
// FileType defaults to "custom/document", SourceType to "api", Source "document",
// Visibility to "public", the timestamps to the stub's stamp and UserId to
// "user-1".
type Document struct {
	Id          string
	Title       string
	Creator     string
	FileType    string
	SourceType  string
	Source      string
	Visibility  string
	UserId      string
	CreatedAt   string
	UpdatedAt   string
	WorkspaceId string
}

// docsControls holds the Docs lists' answers and controls; Server.mu
// protects them and the serve functions read them under it.
type docsControls struct {
	knowledgeBases            []KnowledgeBase
	documents                 []Document
	failKnowledgeBases        int
	failKnowledgeBasesMessage string
	failDocuments             int
	failDocumentsMessage      string
	requireToken              string
	gate                      chan struct{}
}

// docsControls returns the Docs lists' controls, making them when they are
// missing; the caller holds s.mu.
func (s *Server) docsControls() *docsControls {
	if s.docs == nil {
		s.docs = &docsControls{}
	}
	return s.docs
}

// SetKnowledgeBases sets the knowledge bases GET /api/v1/knowledge-bases
// answers with, in order.
func (s *Server) SetKnowledgeBases(kbs ...KnowledgeBase) {
	s.mu.Lock()
	s.docsControls().knowledgeBases = append([]KnowledgeBase(nil), kbs...)
	s.mu.Unlock()
}

// SetDocuments sets the documents GET /api/v1/documents answers with, in
// order.
func (s *Server) SetDocuments(docs ...Document) {
	s.mu.Lock()
	s.docsControls().documents = append([]Document(nil), docs...)
	s.mu.Unlock()
}

// FailKnowledgeBases makes the knowledge base list answer status with a REST
// error envelope carrying message; status 0 makes it succeed again.
func (s *Server) FailKnowledgeBases(status int, message string) {
	s.mu.Lock()
	c := s.docsControls()
	c.failKnowledgeBases, c.failKnowledgeBasesMessage = status, message
	s.mu.Unlock()
}

// FailDocuments makes the document list answer status with a REST error
// envelope carrying message; status 0 makes it succeed again.
func (s *Server) FailDocuments(status int, message string) {
	s.mu.Lock()
	c := s.docsControls()
	c.failDocuments, c.failDocumentsMessage = status, message
	s.mu.Unlock()
}

// RequireDocsToken makes both Docs lists answer 401 unless the request
// carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireDocsToken(token string) {
	s.mu.Lock()
	s.docsControls().requireToken = token
	s.mu.Unlock()
}

// HoldDocs makes both Docs lists wait to answer until ReleaseDocs is called,
// so a test can see the lists loading.
func (s *Server) HoldDocs() {
	s.mu.Lock()
	s.docsControls().gate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseDocs lets held Docs list answers through.
func (s *Server) ReleaseDocs() {
	s.mu.Lock()
	var gate chan struct{}
	if s.docs != nil {
		gate = s.docs.gate
		s.docs.gate = nil
	}
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// serveKnowledgeBases answers GET /api/v1/knowledge-bases with the seeded
// knowledge bases, as the REST list envelope carries them.
func (s *Server) serveKnowledgeBases(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests = append(s.requests, Request{
		Method:        r.Method,
		Path:          r.URL.Path,
		Query:         r.URL.RawQuery,
		Authorization: r.Header.Get("Authorization"),
	})
	gate := s.docsControls().gate
	s.mu.Unlock()
	if gate != nil {
		<-gate
	}

	s.mu.Lock()
	c := s.docsControls()
	require := c.requireToken
	fail, failMessage := c.failKnowledgeBases, c.failKnowledgeBasesMessage
	kbs := append([]KnowledgeBase(nil), c.knowledgeBases...)
	s.mu.Unlock()

	if require != "" && r.Header.Get("Authorization") != "Bearer "+require {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "the access token was refused")
		return
	}
	if fail != 0 {
		writeAPIError(w, fail, "internal_error", failMessage)
		return
	}

	items := make([]map[string]any, 0, len(kbs))
	for _, kb := range kbs {
		visibility := kb.Visibility
		if visibility == "" {
			visibility = "public"
		}
		accessType := kb.AccessType
		if accessType == "" {
			accessType = "owner"
		}
		stamped := stampOf(kb.CreatedAt)
		updated := stampOf(kb.UpdatedAt)
		items = append(items, map[string]any{
			"id":          kb.Id,
			"name":        kb.Name,
			"description": optionalText(kb.Description),
			"avatar":      optionalText(kb.Avatar),
			"createdAt":   stamped,
			"updatedAt":   updated,
			"visibility":  visibility,
			"accessType":  accessType,
			"isPublic":    nil,
			"settings":    nil,
			"type":        nil,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":   true,
		"timestamp": stamp,
		"data": map[string]any{
			"knowledgeBases": items,
			"hasMore":        false,
			"nextCursor":     nil,
			"total":          len(items),
		},
	})
}

// serveDocuments answers GET /api/v1/documents with the seeded documents the
// request's creator filter keeps (self: the caller's own, others: what
// teammates shared), as the REST list envelope carries its summaries.
func (s *Server) serveDocuments(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests = append(s.requests, Request{
		Method:        r.Method,
		Path:          r.URL.Path,
		Query:         r.URL.RawQuery,
		Authorization: r.Header.Get("Authorization"),
	})
	gate := s.docsControls().gate
	s.mu.Unlock()
	if gate != nil {
		<-gate
	}

	s.mu.Lock()
	c := s.docsControls()
	require := c.requireToken
	fail, failMessage := c.failDocuments, c.failDocumentsMessage
	docs := append([]Document(nil), c.documents...)
	s.mu.Unlock()

	if require != "" && r.Header.Get("Authorization") != "Bearer "+require {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "the access token was refused")
		return
	}
	if fail != 0 {
		writeAPIError(w, fail, "internal_error", failMessage)
		return
	}

	creator := r.URL.Query().Get("creator")
	items := make([]map[string]any, 0, len(docs))
	for _, doc := range docs {
		if !documentMatchesCreator(doc, creator) {
			continue
		}
		fileType := doc.FileType
		if fileType == "" {
			fileType = "custom/document"
		}
		sourceType := doc.SourceType
		if sourceType == "" {
			sourceType = "api"
		}
		source := doc.Source
		if source == "" {
			source = "document"
		}
		visibility := doc.Visibility
		if visibility == "" {
			visibility = "public"
		}
		userId := doc.UserId
		if userId == "" {
			userId = "user-1"
		}
		item := map[string]any{
			"id":             doc.Id,
			"title":          optionalText(doc.Title),
			"filename":       nil,
			"fileId":         nil,
			"fileType":       fileType,
			"source":         source,
			"sourceType":     sourceType,
			"metadata":       nil,
			"parentId":       nil,
			"slug":           nil,
			"totalCharCount": 0,
			"totalLineCount": 0,
			"userId":         userId,
			"visibility":     visibility,
			"workspaceId":    optionalText(doc.WorkspaceId),
			"createdAt":      stampOf(doc.CreatedAt),
			"updatedAt":      stampOf(doc.UpdatedAt),
		}
		items = append(items, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":   true,
		"timestamp": stamp,
		"data": map[string]any{
			"items":      items,
			"hasMore":    false,
			"nextCursor": nil,
			"total":      len(items),
		},
	})
}

// documentMatchesCreator reports whether doc is one of the documents a
// DocumentsList creator filter keeps: "self" the caller's own, "others" the
// documents teammates created; an empty creator keeps every document.
func documentMatchesCreator(doc Document, creator string) bool {
	shared := doc.Creator == "others"
	switch strings.TrimSpace(creator) {
	case "self":
		return !shared
	case "others":
		return shared
	default:
		return true
	}
}

// stampOf returns t when it is set, else the stub's stamp.
func stampOf(t string) string {
	if t == "" {
		return stamp
	}
	return t
}

// optionalText returns s, or nil for an empty string: an absent field.
func optionalText(s string) any {
	if s == "" {
		return nil
	}
	return s
}
