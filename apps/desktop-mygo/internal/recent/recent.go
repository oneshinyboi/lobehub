// Package recent loads the signed-in user's recent chats and pages from the
// LobeHub server for the sidebar's Recents group and the All recents drawer,
// and performs the row actions' writes against the owning topic or document.
//
// The rows come from the lambda tRPC query recent.getAll with
// {limit, types: "sidebar"}: the server answers the account's newest topics
// and pages together, newest first (LobeHub's sidebar Recents). The sidebar
// asks for pageSize + 1 rows so it knows whether a More row is needed; the
// drawer asks for 50. Renaming a row writes the owning entity
// (topic.updateTopic for a topic, document.updateDocument for a page),
// deleting a topic checks for uploaded files (topic.hasTopicFiles) and removes
// it (topic.removeTopic with removeFiles) and deleting a page removes it
// (document.deleteDocument).
//
// The manager follows the auth service: signing in loads the list, signing
// out clears it.
package recent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/trpc"
)

// DefaultPageSize is the most rows the sidebar's Recents group lists, as
// LobeHub's default recent page size (systemStatus.recentPageSize).
const DefaultPageSize = 10

// DrawerLimit is the number of rows the All recents drawer requests, as
// LobeHub's ALL_RECENTS_LIMIT.
const DrawerLimit = 50

// Kind is the kind of entity a recent row is: a chat conversation (topic) or
// a page (document). LobeHub's sidebar Recents lists only those two; the
// server's task rows are left out.
type Kind string

const (
	// Topic is a chat conversation (a topic row).
	Topic Kind = "topic"
	// Document is a page (a document row).
	Document Kind = "document"
	// Task is a task row: recent.getAll may answer it for other type sets,
	// but the sidebar never lists one (LobeHub's row returns null for it).
	Task Kind = "task"
)

// Item is one row of the recent list.
type Item struct {
	// Id identifies the topic or document on the server.
	Id string
	// Type is the row's kind: Topic for a chat, Document for a page.
	Type Kind
	// Title is the text the row shows.
	Title string
	// AgentId is the topic's agent (empty for a document, or for a group
	// chat's topic whose agentId the server leaves null).
	AgentId string
	// RoutePath is the server's path for the row: /agent/<agentId>/<topicId>
	// or /resource/page/<documentId>.
	RoutePath string
	// UpdatedAt is when the row last changed; the zero time when the server
	// sent none.
	UpdatedAt time.Time
}

// Status is where the list's load stands.
type Status string

const (
	// Idle is signed out: no rows are held.
	Idle Status = ""
	// Loading is while the first (or a fresh page-size) load is in flight
	// with no rows to show yet.
	Loading Status = "loading"
	// Ready is when the rows were loaded.
	Ready Status = "ready"
	// Error is when the first load failed; Error says why.
	Error Status = "error"
)

// State is what the shell shows of the recent lists.
type State struct {
	// PageSize is the sidebar's page size (the most rows it lists).
	PageSize int
	// Items are the sidebar's rows in server order (at most PageSize + 1:
	// the extra row tells the sidebar to show its More row).
	Items []Item
	// Status is where the sidebar list's load stands.
	Status Status
	// Error is the message to show when Status is Error.
	Error string
	// Validating reports whether a refresh of the sidebar list is in flight
	// while loaded rows stay on screen.
	Validating bool

	// AllItems are the All recents drawer's rows in server order.
	AllItems []Item
	// AllStatus is where the drawer list's load stands.
	AllStatus Status
	// AllError is the message to show when AllStatus is Error.
	AllError string
	// AllValidating reports whether a refresh of the drawer list is in
	// flight while loaded rows stay on screen.
	AllValidating bool
}

// getAllRequest is the input of recent.getAll: the most rows to answer and
// the type set — "sidebar" the server narrows to chats and pages.
type getAllRequest struct {
	Limit int    `json:"limit"`
	Types string `json:"types"`
}

// renameTopicRequest is the input of topic.updateTopic for a rename: the
// topic id and the value carrying the new title.
type renameTopicRequest struct {
	Id    string               `json:"id"`
	Value renameTopicValueBody `json:"value"`
}

// renameTopicValueBody is the topic value a rename writes.
type renameTopicValueBody struct {
	Title string `json:"title"`
}

// renameDocumentRequest is the input of document.updateDocument for a
// rename: the document id and the new title.
type renameDocumentRequest struct {
	Id    string `json:"id"`
	Title string `json:"title"`
}

// removeTopicRequest is the input of topic.removeTopic: the topic id and
// whether the topic's uploaded files go with it.
type removeTopicRequest struct {
	Id          string `json:"id"`
	RemoveFiles bool   `json:"removeFiles"`
}

// deleteDocumentRequest is the input of document.deleteDocument: the
// document id.
type deleteDocumentRequest struct {
	Id string `json:"id"`
}

// hasTopicFilesRequest is the input of topic.hasTopicFiles: the topic ids to
// check for uploaded files.
type hasTopicFilesRequest struct {
	Ids []string `json:"ids"`
}

// Manager holds the recent lists and loads them from the server. It follows
// the auth service: loading when the app becomes signed in and clearing the
// rows when it signs out.
type Manager struct {
	auth       *auth.Service
	httpClient *http.Client
	ctx        context.Context
	cancel     context.CancelFunc

	mu            sync.Mutex
	state         State
	signedIn      bool
	closed        bool
	sidebarSeq    int
	cancelSidebar context.CancelFunc
	allSeq        int
	cancelAll     context.CancelFunc
	listeners     map[int]func(State)
	nextListen    int
	unsubscribe   func()
}

// New returns a manager following svc, the auth service. When svc is signed
// in already the sidebar list is loaded at once; later sign-ins and sign-outs
// reach the manager through svc's state.
func New(svc *auth.Service) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		ctx:        ctx,
		cancel:     cancel,
		state:      State{PageSize: DefaultPageSize},
		listeners:  map[int]func(State){},
	}
	if svc == nil {
		return m
	}
	m.auth = svc
	m.signedIn = svc.State().Phase == auth.SignedIn
	m.unsubscribe = svc.Subscribe(func(st auth.State) { m.onAuth(st) })
	if m.signedIn {
		m.loadSidebar(true)
	}
	return m
}

// State returns the current recent state.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.state
	if st.Items != nil {
		st.Items = append([]Item(nil), st.Items...)
	}
	if st.AllItems != nil {
		st.AllItems = append([]Item(nil), st.AllItems...)
	}
	return st
}

// Subscribe calls fn with the new state after every change. Like the auth
// and session services' Subscribe, fn runs on the goroutine that made the
// change, so a UI posts it to its main thread. The returned function ends
// the subscription.
func (m *Manager) Subscribe(fn func(State)) (unsubscribe func()) {
	m.mu.Lock()
	id := m.nextListen
	m.nextListen++
	m.listeners[id] = fn
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.listeners, id)
		m.mu.Unlock()
	}
}

// Close stops the manager: it stops following the auth service and cancels
// loads in flight.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.sidebarSeq++
	m.allSeq++
	cancelSidebar := m.cancelSidebar
	m.cancelSidebar = nil
	cancelAll := m.cancelAll
	m.cancelAll = nil
	unsub := m.unsubscribe
	m.unsubscribe = nil
	m.mu.Unlock()
	if cancelSidebar != nil {
		cancelSidebar()
	}
	if cancelAll != nil {
		cancelAll()
	}
	if unsub != nil {
		unsub()
	}
	m.cancel()
}

// onAuth follows the sign-in state: it loads the sidebar list when the app
// becomes signed in, and clears the rows when it signs out. It runs on the
// goroutine that changed the auth state.
func (m *Manager) onAuth(st auth.State) {
	signedIn := st.Phase == auth.SignedIn
	m.mu.Lock()
	was, closed := m.signedIn, m.closed
	m.signedIn = signedIn
	m.mu.Unlock()
	if closed {
		return
	}
	switch {
	case signedIn && !was:
		m.loadSidebar(true)
	case !signedIn && was:
		m.Clear()
	}
}

// Clear drops the loaded rows and the drawer's list, back to idle: signing
// out.
func (m *Manager) Clear() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.sidebarSeq++
	m.allSeq++
	if m.cancelSidebar != nil {
		m.cancelSidebar()
		m.cancelSidebar = nil
	}
	if m.cancelAll != nil {
		m.cancelAll()
		m.cancelAll = nil
	}
	pageSize := m.state.PageSize
	m.state = State{PageSize: pageSize}
	m.mu.Unlock()
	m.notify()
}

// Refresh revalidates the sidebar list, keeping the loaded rows on screen
// with Validating set while the request runs. A failed refresh of loaded
// rows leaves them as they were; a failed first load becomes Status Error.
// It is a no-op while signed out.
func (m *Manager) Refresh() { m.loadSidebar(false) }

// Retry reloads the sidebar list after a failed first load: the error line's
// Retry button. It shows the loading state again while the request runs.
func (m *Manager) Retry() { m.loadSidebar(false) }

// SetPageSize changes the sidebar's page size and loads the list again for
// the new size: a different page size is a different query, so the old rows
// are dropped and the loading state shows until the new answer lands, as
// LobeHub's replica query key does. Picking the current size changes nothing.
func (m *Manager) SetPageSize(size int) {
	if size <= 0 {
		return
	}
	m.mu.Lock()
	if m.closed || m.state.PageSize == size {
		m.mu.Unlock()
		return
	}
	m.state.PageSize = size
	m.mu.Unlock()
	m.loadSidebar(true)
}

// loadSidebar starts a load of the sidebar list (limit pageSize + 1). A fresh
// load clears the rows and shows the loading state; a revalidate keeps them
// and sets Validating while the request runs. A load already in flight is
// superseded and its answer dropped.
func (m *Manager) loadSidebar(fresh bool) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if m.cancelSidebar != nil {
		m.cancelSidebar()
		m.cancelSidebar = nil
	}
	m.sidebarSeq++
	seq := m.sidebarSeq
	signedIn := m.signedIn
	limit := m.state.PageSize + 1
	if signedIn {
		ctx, cancel := context.WithCancel(m.ctx)
		m.cancelSidebar = cancel
		if fresh {
			m.state.Items = nil
			m.state.Status = Loading
			m.state.Error = ""
			m.state.Validating = false
		} else {
			if m.state.Status == Ready {
				m.state.Validating = true
			} else {
				m.state.Status = Loading
				m.state.Error = ""
			}
		}
		m.mu.Unlock()
		m.notify()
		go m.fetchSidebar(ctx, seq, limit)
		return
	}
	m.mu.Unlock()
}

// fetchSidebar calls recent.getAll for the sidebar and publishes its answer
// unless the load was superseded, the app signed out or the manager closed.
func (m *Manager) fetchSidebar(ctx context.Context, seq, limit int) {
	items, err := m.fetch(ctx, limit)
	m.mu.Lock()
	if m.closed || m.sidebarSeq != seq {
		m.mu.Unlock()
		return
	}
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, auth.ErrSignedOut) {
			m.mu.Unlock()
			return
		}
		if m.state.Status != Ready {
			m.state.Items = nil
			m.state.Status = Error
			m.state.Error = err.Error()
		}
		m.state.Validating = false
		m.mu.Unlock()
		m.notify()
		return
	}
	m.state.Items = items
	m.state.Status = Ready
	m.state.Error = ""
	m.state.Validating = false
	m.mu.Unlock()
	m.notify()
}

// LoadAll starts a load of the All recents drawer's list (the 50 newest
// rows). Loaded rows stay while the request runs and AllValidating is set; a
// first load shows the loading state. A load already in flight is superseded
// and its answer dropped. It is a no-op while signed out.
func (m *Manager) LoadAll() {
	m.mu.Lock()
	if m.closed || !m.signedIn {
		m.mu.Unlock()
		return
	}
	if m.cancelAll != nil {
		m.cancelAll()
		m.cancelAll = nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelAll = cancel
	m.allSeq++
	seq := m.allSeq
	if m.state.AllStatus == Ready {
		m.state.AllValidating = true
	} else {
		m.state.AllItems = nil
		m.state.AllStatus = Loading
		m.state.AllError = ""
	}
	m.mu.Unlock()
	m.notify()
	go m.fetchAll(ctx, seq)
}

// fetchAll calls recent.getAll for the drawer's limit and publishes its
// answer unless the load was superseded, the app signed out or the manager
// closed.
func (m *Manager) fetchAll(ctx context.Context, seq int) {
	items, err := m.fetch(ctx, DrawerLimit)
	m.mu.Lock()
	if m.closed || m.allSeq != seq {
		m.mu.Unlock()
		return
	}
	if err != nil {
		if ctx.Err() != nil || errors.Is(err, auth.ErrSignedOut) {
			m.mu.Unlock()
			return
		}
		if m.state.AllStatus != Ready {
			m.state.AllItems = nil
			m.state.AllStatus = Error
			m.state.AllError = err.Error()
		}
		m.state.AllValidating = false
		m.mu.Unlock()
		m.notify()
		return
	}
	m.state.AllItems = items
	m.state.AllStatus = Ready
	m.state.AllError = ""
	m.state.AllValidating = false
	m.mu.Unlock()
	m.notify()
}

// fetch calls recent.getAll with {limit, types: "sidebar"} and parses its
// rows.
func (m *Manager) fetch(ctx context.Context, limit int) ([]Item, error) {
	if m.auth == nil {
		return nil, fmt.Errorf("Could not load recents: %w", auth.ErrSignedOut)
	}
	value, err := m.client().Call(ctx, "recent.getAll", getAllRequest{Limit: limit, Types: "sidebar"})
	if err != nil {
		return nil, fmt.Errorf("Could not load recents: %w", err)
	}
	items, err := parseItems(value)
	if err != nil {
		return nil, fmt.Errorf("Could not load recents: %w", err)
	}
	return items, nil
}

// parseItems reads the recent.getAll result array into rows: each row's id,
// type, title, agentId, routePath and updatedAt. Task rows are left out (the
// sidebar never lists them) and a row without an id is skipped.
func parseItems(value any) ([]Item, error) {
	array, ok := value.([]any)
	if !ok {
		if value == nil {
			return nil, nil
		}
		return nil, fmt.Errorf("recent.getAll returned %T, want an array", value)
	}
	items := make([]Item, 0, len(array))
	for _, entry := range array {
		fields, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		item := Item{
			Id:        stringField(fields, "id"),
			Type:      Kind(stringField(fields, "type")),
			Title:     stringField(fields, "title"),
			AgentId:   stringField(fields, "agentId"),
			RoutePath: stringField(fields, "routePath"),
		}
		if item.Type == Task || item.Id == "" {
			continue
		}
		if item.Title == "" {
			item.Title = "Untitled"
		}
		if updated, ok := fields["updatedAt"].(time.Time); ok {
			item.UpdatedAt = updated
		}
		items = append(items, item)
	}
	return items, nil
}

// stringField returns the string value of key in fields, or "" when the key
// is absent or not a string (a null agentId, say).
func stringField(fields map[string]any, key string) string {
	if value, ok := fields[key].(string); ok {
		return value
	}
	return ""
}

// Rename writes the new title to the row's entity — topic.updateTopic
// {id, value: {title}} for a chat, document.updateDocument {id, title} for a
// page — and updates the loaded rows on success. The title is trimmed; a
// failure returns an error and leaves the rows as they were. The call goes
// through the auth service's tokens and the tRPC client's one 401 refresh
// and retry, as loading does.
func (m *Manager) Rename(item Item, title string) error {
	if m == nil || !m.signedInNow() {
		return fmt.Errorf("Could not rename: %w", auth.ErrSignedOut)
	}
	trimmed := strings.TrimSpace(title)
	switch item.Type {
	case Topic:
		if _, err := m.client().Call(m.ctx, "topic.updateTopic", renameTopicRequest{
			Id:    item.Id,
			Value: renameTopicValueBody{Title: trimmed},
		}); err != nil {
			return fmt.Errorf("Could not rename: %w", err)
		}
	case Document:
		if _, err := m.client().Call(m.ctx, "document.updateDocument", renameDocumentRequest{
			Id:    item.Id,
			Title: trimmed,
		}); err != nil {
			return fmt.Errorf("Could not rename: %w", err)
		}
	default:
		return fmt.Errorf("Could not rename: unsupported recent type %q", item.Type)
	}
	m.applyRename(item, trimmed)
	return nil
}

// applyRename shows the new title on the renamed row in both loaded lists.
func (m *Manager) applyRename(item Item, title string) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	rename := func(list []Item) []Item {
		next := append([]Item(nil), list...)
		for i := range next {
			if next[i].Type == item.Type && next[i].Id == item.Id {
				next[i].Title = title
			}
		}
		return next
	}
	if m.state.Items != nil {
		m.state.Items = rename(m.state.Items)
	}
	if m.state.AllItems != nil {
		m.state.AllItems = rename(m.state.AllItems)
	}
	m.mu.Unlock()
	m.notify()
}

// Delete removes the row's entity — topic.removeTopic {id, removeFiles} for a
// chat, document.deleteDocument {id} for a page — and drops the row from the
// loaded lists on success. A failure returns an error and keeps the row.
func (m *Manager) Delete(item Item, removeFiles bool) error {
	if m == nil || !m.signedInNow() {
		return fmt.Errorf("Could not delete: %w", auth.ErrSignedOut)
	}
	switch item.Type {
	case Topic:
		if _, err := m.client().Call(m.ctx, "topic.removeTopic", removeTopicRequest{
			Id:          item.Id,
			RemoveFiles: removeFiles,
		}); err != nil {
			return fmt.Errorf("Could not delete: %w", err)
		}
	case Document:
		if _, err := m.client().Call(m.ctx, "document.deleteDocument", deleteDocumentRequest{Id: item.Id}); err != nil {
			return fmt.Errorf("Could not delete: %w", err)
		}
	default:
		return fmt.Errorf("Could not delete: unsupported recent type %q", item.Type)
	}
	m.applyDelete(item)
	return nil
}

// applyDelete drops the deleted row from both loaded lists.
func (m *Manager) applyDelete(item Item) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	drop := func(list []Item) []Item {
		next := make([]Item, 0, len(list))
		for _, it := range list {
			if it.Type == item.Type && it.Id == item.Id {
				continue
			}
			next = append(next, it)
		}
		return next
	}
	if m.state.Items != nil {
		m.state.Items = drop(m.state.Items)
	}
	if m.state.AllItems != nil {
		m.state.AllItems = drop(m.state.AllItems)
	}
	m.mu.Unlock()
	m.notify()
}

// HasTopicFiles asks the server whether the topic holds uploaded files
// (topic.hasTopicFiles {ids: [id]}): the delete confirmation shows its "also
// delete files" checkbox only then, as LobeHub does.
func (m *Manager) HasTopicFiles(id string) (bool, error) {
	if m == nil || !m.signedInNow() {
		return false, fmt.Errorf("Could not check topic files: %w", auth.ErrSignedOut)
	}
	value, err := m.client().Call(m.ctx, "topic.hasTopicFiles", hasTopicFilesRequest{Ids: []string{id}})
	if err != nil {
		return false, fmt.Errorf("Could not check topic files: %w", err)
	}
	fields, _ := value.(map[string]any)
	data, _ := fields["data"].(map[string]any)
	hasFiles, _ := data["hasFiles"].(bool)
	return hasFiles, nil
}

// signedInNow reports whether the auth service is signed in now.
func (m *Manager) signedInNow() bool {
	return m.auth != nil && m.auth.State().Phase == auth.SignedIn
}

// client returns a tRPC client for the current server with the auth
// service's access token source.
func (m *Manager) client() *trpc.Client {
	return trpc.NewClient(
		m.auth.ServerURL(),
		trpc.WithHTTPClient(m.httpClient),
		trpc.WithTokenSource(m.auth),
	)
}

// notify calls every listener with the current state, outside the lock.
func (m *Manager) notify() {
	m.mu.Lock()
	listeners := make([]func(State), 0, len(m.listeners))
	for _, fn := range m.listeners {
		listeners = append(listeners, fn)
	}
	state := m.state
	if state.Items != nil {
		state.Items = append([]Item(nil), state.Items...)
	}
	if state.AllItems != nil {
		state.AllItems = append([]Item(nil), state.AllItems...)
	}
	m.mu.Unlock()
	for _, fn := range listeners {
		fn(state)
	}
}
