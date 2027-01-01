package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
)

var (
	workspaceText = s.Of(
		s.Padding(0, 8, 12, 8),
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
	)
	agentsList = s.Of(
		s.Gap(8),
		s.Align(s.Stretch),
	)
	agentTitle = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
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
	// The view history's chat entries can be shown while their agent is in
	// the list: the title bar's Back and Forward follow the agents loaded.
	sh.syncChrome()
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

// agentsSection is the Agents section while signed in: "Loading agents…"
// while loading, the agents in server order, "No agents yet" for an empty
// list, and the error message with Retry when the load failed.
func (sh *Shell) agentsSection() {
	ui.Show(func() bool { return sh.chatOpen != nil && sh.chatOpen.Get() }, func() {
		sh.chatView()
	}, func() {
		sh.agentsListSection()
	})
}

// agentsListSection is the Agents section with no chat open: the loading,
// empty, error and agent list states.
func (sh *Shell) agentsListSection() {
	ui.Show(func() bool { return sh.sessionStatus.Get() == session.Loading }, func() {
		ui.Text("Loading agents…").Key("agents-loading").Style(placeholder)
	})
	ui.Show(func() bool { return sh.sessionStatus.Get() == session.Ready }, func() {
		ui.Show(func() bool { return len(sh.agentList.Get()) == 0 }, func() {
			ui.Text("No agents yet").Key("agents-empty").Style(placeholder)
		}, func() {
			ui.Column().Style(agentsList).Children(func() {
				ui.For(sh.agentList, func(a agents.Agent) string { return a.Id }, func(a agents.Agent) {
					ui.Row().Style(agentRow).OnClick(func() { sh.openChat(a) }).Children(func() {
						ui.Text(session.AgentTitle(a)).Style(agentTitle)
					})
				})
			})
		})
	})
	ui.Show(func() bool { return sh.sessionStatus.Get() == session.Error }, func() {
		ui.Text(func() string { return sh.sessionError.Get() }).Style(alertText)
		ui.Button("Retry").Key("retry-session").OnClick(sh.retrySession)
	})
}
