package sessiontest

import (
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
)

// This file holds the stub's answer for the files route the composer's Plus
// upload calls: POST /api/v1/files, answering the REST envelope
// {success, data: {file: {id, name, size, url, fileType}}}, with its
// failure, token and in-flight controls.

// FilesRequest is one request the files route (POST /api/v1/files) received:
// the multipart "file" part's name, size and content, and the request's
// headers.
type FilesRequest struct {
	Method        string
	Path          string
	ContentType   string
	Authorization string
	Name          string
	Size          int
	Content       []byte
}

// filesControls holds the files route's controls; Server.mu protects them
// and serveFiles reads them under it.
type filesControls struct {
	failFiles     int
	failMessage   string
	requireToken  string
	filesGate     chan struct{}
	filesRequests []FilesRequest
}

// fileIdPrefix starts every file id the files route answers with.
const fileIdPrefix = "file-"

// FileId returns the id the files route gives the uploaded file of name: the
// id is derived from the uploaded name — "file-" followed by it.
func FileId(name string) string { return fileIdPrefix + name }

// FileName returns the name of the uploaded file with id: the name FileId
// built it from, or id itself when it carries no "file-" prefix.
func FileName(id string) string { return strings.TrimPrefix(id, fileIdPrefix) }

// fileItem returns the ChatFileItem message.getMessages answers with in a
// message's fileList for the file id: its id, the name FileName derives from
// it, its media type, a zero size and the stub's content path.
func fileItem(id string) map[string]any {
	name := FileName(id)
	return map[string]any{
		"id":       id,
		"name":     name,
		"size":     0,
		"url":      "/api/v1/files/" + id + "/content",
		"fileType": fileTypeOf(name),
	}
}

// FailFiles makes the files route answer status with a REST error envelope
// carrying message; status 0 makes it succeed again.
func (s *Server) FailFiles(status int, message string) {
	s.mu.Lock()
	c := s.filesControls()
	c.failFiles, c.failMessage = status, message
	s.mu.Unlock()
}

// RequireFilesToken makes the files route answer 401 unless the request
// carries Authorization: Bearer token; "" accepts any token again.
func (s *Server) RequireFilesToken(token string) {
	s.mu.Lock()
	s.filesControls().requireToken = token
	s.mu.Unlock()
}

// HoldFiles makes the files route wait to answer until ReleaseFiles is
// called, so a test can see an upload in flight.
func (s *Server) HoldFiles() {
	s.mu.Lock()
	s.filesControls().filesGate = make(chan struct{})
	s.mu.Unlock()
}

// ReleaseFiles lets held files answers through.
func (s *Server) ReleaseFiles() {
	s.mu.Lock()
	gate := s.filesControls().filesGate
	s.filesControls().filesGate = nil
	s.mu.Unlock()
	if gate != nil {
		close(gate)
	}
}

// FilesRequests returns the files uploads received, in order.
func (s *Server) FilesRequests() []FilesRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.files == nil {
		return nil
	}
	out := make([]FilesRequest, len(s.files.filesRequests))
	for i, r := range s.files.filesRequests {
		r.Content = append([]byte(nil), r.Content...)
		out[i] = r
	}
	return out
}

// filesControls returns the files route's controls, making them when they are
// missing; the caller holds s.mu.
func (s *Server) filesControls() *filesControls {
	if s.files == nil {
		s.files = &filesControls{}
	}
	return s.files
}

// fileTypeOf returns the media type the files route reports for name: the
// type of its extension, "application/octet-stream" when it has none the
// system knows.
func fileTypeOf(name string) string {
	if ext := filepath.Ext(name); ext != "" {
		if t := mime.TypeByExtension(ext); t != "" {
			if mediaType, _, err := mime.ParseMediaType(t); err == nil && mediaType != "" {
				return mediaType
			}
		}
	}
	return "application/octet-stream"
}

// serveFiles answers POST /api/v1/files: it reads the multipart "file" part
// and records the request, waits while held, enforces the configured token,
// answers the configured failure, and otherwise the REST envelope
// {success: true, timestamp, data: {file: {id, name, size, url, fileType}}}
// whose file id is derived from the uploaded name.
func (s *Server) serveFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	record := FilesRequest{
		Method:        r.Method,
		Path:          r.URL.Path,
		ContentType:   r.Header.Get("Content-Type"),
		Authorization: r.Header.Get("Authorization"),
	}
	if err := r.ParseMultipartForm(32 << 20); err == nil {
		if file, header, err := r.FormFile("file"); err == nil {
			record.Name = header.Filename
			content, _ := io.ReadAll(file)
			_ = file.Close()
			record.Content = content
			record.Size = len(content)
		}
	}
	s.mu.Lock()
	c := s.filesControls()
	c.filesRequests = append(c.filesRequests, record)
	require := c.requireToken
	fail, failMessage := c.failFiles, c.failMessage
	gate := c.filesGate
	s.mu.Unlock()

	if gate != nil {
		select {
		case <-gate:
		case <-r.Context().Done():
			return
		}
	}
	if require != "" && r.Header.Get("Authorization") != "Bearer "+require {
		writeAPIError(w, http.StatusUnauthorized, "unauthorized", "the access token was refused")
		return
	}
	if fail != 0 {
		writeAPIError(w, fail, "internal_error", failMessage)
		return
	}
	if record.Name == "" {
		writeAPIError(w, http.StatusBadRequest, "bad_request", "POST /api/v1/files expects a multipart file part named file")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":   true,
		"timestamp": stamp,
		"data": map[string]any{
			"file": map[string]any{
				"id":         FileId(record.Name),
				"name":       record.Name,
				"size":       record.Size,
				"url":        "/api/v1/files/" + FileId(record.Name) + "/content",
				"fileType":   fileTypeOf(record.Name),
				"createdAt":  stamp,
				"updatedAt":  stamp,
				"visibility": "private",
			},
		},
	})
}
