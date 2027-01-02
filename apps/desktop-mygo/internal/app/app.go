// Package app assembles the LobeHub native desktop app: its sign-in service,
// its main window and the shell it shows.
package app

import (
	"context"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/shell"
)

// The main window's title, default size and minimum size, in DIPs.
const (
	Title         = "LobeHub"
	DefaultWidth  = 1280
	DefaultHeight = 800
	MinWidth      = 960
	MinHeight     = 600
)

// App is the app's state: the sign-in service, the session of the signed-in
// user and the shell showing them.
type App struct {
	Auth    *auth.Service
	Session *session.Manager
	Shell   *shell.Shell

	cancel context.CancelFunc
}

// New returns the app as a user starts it: the sign-in service reads
// config.json from the LobeHub user data directory and the stored session
// tokens from the OS credential store (stored tokens mean signed in), the
// session loads the workspace and the agents when signed in, and the shell
// shows that state.
func New() *App {
	return NewWith(auth.Options{})
}

// NewWith returns the app with the given sign-in options (for tests). A
// ConfigPath left empty is config.json under mygo.App.Path(PathUserData).
func NewWith(opts auth.Options) *App {
	if opts.ConfigPath == "" {
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			opts.ConfigPath = filepath.Join(dir, auth.ConfigFileName)
		}
	}
	svc := auth.New(opts)
	svc.Load()
	sess := session.New(svc)
	return &App{Auth: svc, Session: sess, Shell: shell.NewWithSession(svc, sess)}
}

// ApplyTheme gives the saved theme choice to the app's appearance: the main
// thread calls it as the app starts, before the window opens, so the window
// draws in the saved theme.
func (a *App) ApplyTheme() {
	if a.Shell != nil {
		a.Shell.ApplyTheme()
	}
}

// Start begins the app's background work: refreshing the access token when
// it is near expiry, and checking it while the app runs.
func (a *App) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.Auth.Start(ctx)
}

// Stop ends the app's background work.
func (a *App) Stop() {
	if a.cancel != nil {
		a.cancel()
	}
	if a.Shell != nil {
		a.Shell.Close()
	}
	if a.Session != nil {
		a.Session.Close()
	}
	a.Auth.Close()
}

// MainWindow returns the options of the LobeHub main window, showing a new
// app.
func MainWindow() mygo.WindowOptions {
	return WindowOptions(New().Shell)
}

// WindowOptions returns the options of the main window showing sh: one
// native window titled LobeHub, 1280x800 by default and no smaller than
// 960x600, with no web page. The window is frameless under its own title
// bar, as LobeHub's Electron window on Linux is: the shell draws the 38 DIP
// title bar row (its tab strip, NavigationBar and WinControl) and the
// window keeps its shadow, rounded corners and resizing edges.
func WindowOptions(sh *shell.Shell) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title:             Title,
		Width:             DefaultWidth,
		Height:            DefaultHeight,
		MinWidth:          MinWidth,
		MinHeight:         MinHeight,
		Content:           ui.View(sh.View),
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		TitleBarHeight:    shell.TitleBarHeight,
	}
}
