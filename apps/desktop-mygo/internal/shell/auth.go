package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

var (
	panel = s.Of(
		s.Gap(12),
		s.MaxWidth(480),
		s.Align(s.Stretch),
	)
	panelTitle = s.Of(
		s.FontSize(16),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
	)
	panelHint = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)
	alertText = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.Danger),
	)
	statusText = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.Text),
	)
	actions = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
	)
	statusRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
	)
)

// NewWithAuth returns a shell whose Settings section shows the sign-in area
// for svc: the server URL and Sign in when signed out, the phase while the
// browser sign-in runs, and the server with Sign out when signed in.
func NewWithAuth(svc *auth.Service) *Shell {
	sh := &Shell{selected: ui.NewSignal(DefaultID), authSvc: svc}
	sh.initChrome()
	sh.initSidebar()
	sh.initAgentSidebar()
	sh.initHome()
	sh.initAgents()
	sh.initSettings()
	sh.initDocs()
	sh.initChat(svc)
	sh.initChatTabs()
	if svc != nil {
		st := svc.State()
		sh.phase = ui.NewSignal(st.Phase)
		sh.serverURL = ui.NewSignal(st.ServerURL)
		sh.authError = ui.NewSignal(st.Error)
		sh.serverInput = ui.NewSignal(st.ServerURL)
	}
	sh.initTheme(svc)
	return sh
}

// bindAuth connects the view to the auth service: state changes are posted
// to the window's main thread, where the signals are written. It runs once,
// when the view is made; the view's context is kept for the user profile
// request the Home greeting's name comes from.
func (sh *Shell) bindAuth() {
	c := ui.Current()
	sh.profileCtx = c
	unsubscribe := sh.authSvc.Subscribe(func(auth.State) {
		c.Post(func() { sh.applyAuth(sh.authSvc.State()) })
	})
	ui.OnCleanup(unsubscribe)
	c.Post(func() { sh.applyAuth(sh.authSvc.State()) })
}

// applyAuth mirrors a service state into the view's signals. It runs on the
// main thread, from a handler or a posted callback.
func (sh *Shell) applyAuth(st auth.State) {
	prev := sh.phase.Peek()
	wasSignedIn := sh.profilePhase == auth.SignedIn
	sh.profilePhase = st.Phase
	sh.phase.Set(st.Phase)
	sh.serverURL.Set(st.ServerURL)
	sh.authError.Set(st.Error)
	// The Connection drawer's sign-in states follow the service: a waiting
	// sign-in counts its remaining time down and its end stops the count;
	// an error the drawer's own attempt met is kept for its Alert.
	if st.Phase == auth.Waiting && prev != auth.Waiting {
		sh.startSignInCountdown()
	}
	if st.Phase != auth.Waiting && st.Phase != auth.Verifying {
		sh.stopSignInCountdown()
	}
	if sh.connectionSignInMethod != nil && sh.connectionSignInMethod.Peek() != "" {
		switch {
		case st.Phase == auth.SignedOut && st.Error != "":
			if sh.connectionSignInError != nil {
				sh.connectionSignInError.Set(st.Error)
			}
		case st.Phase == auth.SignedIn:
			if sh.connectionSignInError != nil {
				sh.connectionSignInError.Set("")
			}
			sh.connectionSignInMethod.Set("")
		}
	}
	if sh.serverInput.Peek() == "" || st.Phase == auth.SignedIn {
		sh.serverInput.Set(st.ServerURL)
	}
	// Signing in reads the user's display name for the Home greeting;
	// signing out forgets it again.
	if st.Phase == auth.SignedIn && !wasSignedIn {
		sh.loadUserProfile()
	}
	if st.Phase != auth.SignedIn {
		sh.clearUserProfile()
	}
	// Signing out clears the open chat, every agent's model override, the
	// chats' composer uploads (in memory only), every agent's tabs, the
	// Home prompt and its chosen agent, the sidebar's starred agents and
	// Recents group state and the Agents directory's search text: no chat,
	// tab, group or search while signed out.
	// Signing in on the Docs surface (or the Docs lists still unloaded)
	// reads its lists; signing out clears them below.
	if st.Phase == auth.SignedIn {
		sh.maybeLoadDocs()
	}
	if st.Phase != auth.SignedIn {
		sh.clearChatModelChoices()
		sh.closeChat()
		sh.closeChatWorkingPanel()
		sh.resetBrowsers()
		sh.clearChatTabs()
		sh.resetChatUploads()
		sh.resetHomeState()
		sh.resetSidebarState()
		sh.resetAgentsState()
		sh.resetSettingsState()
		sh.resetDocsState()
	}
}

// signIn starts the sign-in with the server URL in the field.
func (sh *Shell) signIn() {
	if sh.authSvc == nil {
		return
	}
	_ = sh.authSvc.SignIn(sh.serverInput.Peek())
	sh.applyAuth(sh.authSvc.State())
}

// cancelSignIn stops a sign-in in progress.
func (sh *Shell) cancelSignIn() {
	if sh.authSvc == nil {
		return
	}
	sh.authSvc.Cancel()
	sh.applyAuth(sh.authSvc.State())
}

// signOut deletes the stored tokens and returns to signed out.
func (sh *Shell) signOut() {
	if sh.authSvc == nil {
		return
	}
	_ = sh.authSvc.SignOut()
	sh.applyAuth(sh.authSvc.State())
}

// retryRefresh retries the access token refresh after an inline error.
func (sh *Shell) retryRefresh() {
	if sh.authSvc == nil {
		return
	}
	sh.authSvc.RefreshNow()
	sh.applyAuth(sh.authSvc.State())
}

// authPanel is the Settings section's sign-in area.
func (sh *Shell) authPanel() {
	ui.Column().Style(panel).Children(func() {
		ui.Text("Account").Style(panelTitle)
		ui.Text("Sign in with your browser to use this LobeHub server on this computer.").Style(panelHint)

		ui.Show(func() bool { return sh.phase.Get() == auth.SignedOut }, func() {
			ui.Field("Server URL", func() {
				field := ui.TextInput(sh.serverInput).
					Placeholder(auth.DefaultServerURL).
					OnSubmit(sh.signIn).
					Key("server-url")
				sh.clockKey(field)
			}).Description("The LobeHub server to sign in to.").Error(sh.authError)
			ui.Row().Style(actions).Children(func() {
				ui.PrimaryButton("Sign in").Key("sign-in").OnClick(sh.signIn)
				ui.Show(func() bool { return sh.authError.Get() != "" }, func() {
					ui.Button("Retry").Key("retry").OnClick(sh.signIn)
				})
			})
		})

		ui.Show(func() bool { return sh.phase.Get() == auth.Waiting }, func() {
			ui.Row().Style(statusRow).Children(func() {
				ui.Spinner().Label("Waiting for authorization")
				ui.Text("Browser opened — waiting for authorization. Finish signing in in your browser.").Style(statusText)
			})
			ui.Row().Style(actions).Children(func() {
				ui.Button("Cancel").Key("cancel").OnClick(sh.cancelSignIn)
			})
		})

		ui.Show(func() bool { return sh.phase.Get() == auth.Verifying }, func() {
			ui.Row().Style(statusRow).Children(func() {
				ui.Spinner().Label("Verifying sign-in")
				ui.Text("Verifying sign-in…").Style(statusText)
			})
		})

		ui.Show(func() bool { return sh.phase.Get() == auth.SignedIn }, func() {
			ui.Text(func() string { return "Signed in to " + sh.serverURL.Get() }).Style(statusText)
			ui.Show(func() bool { return sh.authError.Get() != "" }, func() {
				ui.Text(func() string { return sh.authError.Get() }).Style(alertText)
			})
			ui.Row().Style(actions).Children(func() {
				ui.Button("Sign out").Key("sign-out").OnClick(sh.signOut)
				ui.Show(func() bool { return sh.authError.Get() != "" }, func() {
					ui.Button("Retry").Key("retry-refresh").OnClick(sh.retryRefresh)
				})
			})
		})
	})
}
