// Package session loads the workspace and the agents of the signed-in user
// from the LobeHub server: the workspace name and the agent list the shell
// shows, with loading, ready and error states. It follows the auth service:
// it loads when the app becomes signed in, clears the loaded data when it
// signs out, and reloads on Retry.
package session

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// Status is where the load of the workspace and the agents stands.
type Status string

const (
	// Idle is signed out: no workspace and no agents are held.
	Idle Status = ""
	// Loading is while the workspace and the agents are requested.
	Loading Status = "loading"
	// Ready is when the workspace and the agents were loaded.
	Ready Status = "ready"
	// Error is when the load failed; Error says why.
	Error Status = "error"
)

// State is what the shell shows of the session.
type State struct {
	// WorkspaceName is the first workspace's name; empty when the server
	// listed none.
	WorkspaceName string
	// Agents are the agents the server listed, in server order.
	Agents []agents.Agent
	// Status is where loading the workspace and the agents stands.
	Status Status
	// Error is the message to show when Status is Error.
	Error string
}

// AgentTitle returns the name to show for a: its Title, falling back to its
// Id when the server sent no title.
func AgentTitle(a agents.Agent) string {
	if a.Title != nil && strings.TrimSpace(*a.Title) != "" {
		return *a.Title
	}
	return a.Id
}

// Manager holds the session state and loads it from the server. It follows
// the auth service: loading when the app becomes signed in and clearing the
// loaded data when it signs out.
type Manager struct {
	auth       *auth.Service
	httpClient *http.Client
	ctx        context.Context
	cancel     context.CancelFunc

	mu          sync.Mutex
	state       State
	signedIn    bool
	closed      bool
	seq         int
	cancelLoad  context.CancelFunc
	listeners   map[int]func(State)
	nextListen  int
	unsubscribe func()
}

// New returns a manager following svc, the auth service. When svc is signed
// in already the workspace and the agents are loaded at once; later sign-ins
// and sign-outs reach the manager through svc's state.
func New(svc *auth.Service) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		httpClient: &http.Client{Timeout: 30 * time.Second},
		ctx:        ctx,
		cancel:     cancel,
		listeners:  map[int]func(State){},
	}
	if svc == nil {
		return m
	}
	m.auth = svc
	m.signedIn = svc.State().Phase == auth.SignedIn
	m.unsubscribe = svc.Subscribe(func(st auth.State) { m.onAuth(st) })
	if m.signedIn {
		m.startLoad()
	}
	return m
}

// State returns the current session state.
func (m *Manager) State() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.state
	if st.Agents != nil {
		st.Agents = append([]agents.Agent(nil), st.Agents...)
	}
	return st
}

// Subscribe calls fn with the new state after every change. Like the auth
// service's Subscribe, fn runs on the goroutine that made the change, so a
// UI posts it to its main thread. The returned function ends the
// subscription.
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

// Retry reloads the workspace and the agents from the server: what the Retry
// button calls after a failed load.
func (m *Manager) Retry() { m.startLoad() }

// Close stops the manager: it stops following the auth service and cancels a
// load in flight.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.seq++
	cancelLoad := m.cancelLoad
	m.cancelLoad = nil
	unsub := m.unsubscribe
	m.unsubscribe = nil
	m.mu.Unlock()
	if cancelLoad != nil {
		cancelLoad()
	}
	if unsub != nil {
		unsub()
	}
	m.cancel()
}

// onAuth follows the sign-in state: it loads when the app becomes signed
// in, and clears the loaded data when it signs out. It runs on the goroutine
// that changed the auth state.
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
		m.startLoad()
	case !signedIn && was:
		m.clear()
	}
}

// startLoad moves to loading and fetches the workspace and the agents in the
// background. A load already in flight is superseded and its result dropped.
func (m *Manager) startLoad() {
	if m.auth == nil || m.auth.State().Phase != auth.SignedIn {
		return
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if m.cancelLoad != nil {
		m.cancelLoad()
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancelLoad = cancel
	m.seq++
	seq := m.seq
	m.state = State{Status: Loading}
	m.mu.Unlock()
	m.notify()
	go m.load(ctx, seq)
}

// clear drops the loaded workspace and agents, back to idle: signed out.
func (m *Manager) clear() {
	m.mu.Lock()
	m.seq++
	if m.cancelLoad != nil {
		m.cancelLoad()
		m.cancelLoad = nil
	}
	m.state = State{}
	m.mu.Unlock()
	m.notify()
}

// load fetches the workspace and the agents. A 401 answer refreshes the
// access token once through the auth service and retries the requests; a
// failed refresh is reported like any other failure, and a refresh that
// expires the session signs the app out through the auth service, which
// clears the session.
func (m *Manager) load(ctx context.Context, seq int) {
	snap, err := m.attempt(ctx)
	if err != nil && ctx.Err() == nil && errors.Is(err, errUnauthorized) {
		if rerr := m.auth.Refresh(ctx); rerr != nil {
			m.fail(seq, rerr)
			return
		}
		snap, err = m.attempt(ctx)
	}
	if err != nil {
		m.fail(seq, err)
		return
	}
	m.done(seq, snap)
}

// attempt gets a currently valid access token and requests the workspace
// list and the agents with it.
func (m *Manager) attempt(ctx context.Context) (snapshot, error) {
	token, err := m.auth.AccessToken(ctx)
	if err != nil {
		return snapshot{}, err
	}
	return m.fetch(ctx, m.auth.ServerURL(), token)
}

// done publishes a loaded snapshot, unless the load was superseded or the
// manager closed.
func (m *Manager) done(seq int, snap snapshot) {
	m.mu.Lock()
	if m.closed || m.seq != seq {
		m.mu.Unlock()
		return
	}
	m.state = State{WorkspaceName: snap.workspaceName, Agents: snap.agents, Status: Ready}
	m.mu.Unlock()
	m.notify()
}

// fail publishes the load's error, unless the load was superseded. A
// signed-out auth state is not an error of the session: signing out clears
// it.
func (m *Manager) fail(seq int, err error) {
	if errors.Is(err, auth.ErrSignedOut) {
		return
	}
	msg := err.Error()
	m.mu.Lock()
	if m.closed || m.seq != seq {
		m.mu.Unlock()
		return
	}
	m.state = State{Status: Error, Error: msg}
	m.mu.Unlock()
	m.notify()
}

// notify publishes the current state to the subscribers.
func (m *Manager) notify() {
	st := m.State()
	m.mu.Lock()
	fns := make([]func(State), 0, len(m.listeners))
	for _, fn := range m.listeners {
		fns = append(fns, fn)
	}
	m.mu.Unlock()
	for _, fn := range fns {
		fn(st)
	}
}
