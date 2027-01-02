package shell

import (
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
)

// NewWithSession returns a shell whose Settings section shows the sign-in
// area for svc and whose sidebar and Agents section show the workspace and
// the agents sess holds. The shell follows sess's state as it follows svc's.
func NewWithSession(svc *auth.Service, sess *session.Manager) *Shell {
	sh := NewWithAuth(svc)
	if svc == nil || sess == nil {
		return sh
	}
	st := sess.State()
	sh.sess = sess
	sh.workspaceName = ui.NewSignal(st.WorkspaceName)
	sh.agentList = ui.NewSignalFunc(st.Agents, nil)
	sh.sessionStatus = ui.NewSignal(st.Status)
	sh.sessionError = ui.NewSignal(st.Error)
	return sh
}

// bindSession connects the view to the session manager: state changes are
// posted to the window's main thread, where the signals are written. It
// runs once, when the view is made.
func (sh *Shell) bindSession() {
	c := ui.Current()
	unsubscribe := sh.sess.Subscribe(func(session.State) {
		c.Post(func() { sh.applySession(sh.sess.State()) })
	})
	ui.OnCleanup(unsubscribe)
	c.Post(func() { sh.applySession(sh.sess.State()) })
}

// applySession mirrors a session state into the view's signals. It runs on
// the main thread, from a handler or a posted callback.
func (sh *Shell) applySession(st session.State) {
	sh.workspaceName.Set(st.WorkspaceName)
	sh.agentList.Set(st.Agents)
	sh.sessionStatus.Set(st.Status)
	sh.sessionError.Set(st.Error)
	sh.syncTabTitles()
	// The view history's chat entries can be shown while their agent is in
	// the list: the title bar's Back and Forward follow the agents loaded.
	sh.syncChrome()
	// A workspace the session just learned about adds the Docs surface's
	// Shared docs list.
	sh.maybeLoadDocs()
}

// retrySession reloads the workspace and the agents from the server: the
// Retry button after a failed load.
func (sh *Shell) retrySession() {
	if sh.sess == nil {
		return
	}
	sh.sess.Retry()
	sh.applySession(sh.sess.State())
}
