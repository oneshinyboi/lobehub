package shell

import (
	_ "embed"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// connectionLogoPNG is the LobeHub mascot — the product logo LobeMessage
// shows above the Connection drawer's title at 48 DIPs. It is the app's own
// icon artwork with its tile taken off, so the mascot stands on the drawer
// as it does in LobeHub.
//
//go:embed assets/logo-3d.png
var connectionLogoPNG []byte

var (
	connectionLogoOnce   sync.Once
	connectionLogoBitmap *ui.Bitmap
)

// connectionLogo returns the mascot's bitmap, decoded once: LobeMessage's
// ProductLogo.
func connectionLogo() *ui.Bitmap {
	connectionLogoOnce.Do(func() {
		if bmp, err := ui.DecodeBitmap(connectionLogoPNG); err == nil {
			connectionLogoBitmap = bmp
		}
	})
	return connectionLogoBitmap
}

// The Connection drawer's wording, as LobeHub's electron and
// desktop-onboarding (screen5) locales have it.
const (
	connectionDialogLabel = "Connection"
	connectionCloseLabel  = "Close"

	connectionSelfhostTitle = "Connected to your own server"
	connectionCloudTitle    = "Connected to LobeHub Cloud"
	connectionCloudDesc     = "Agents, groups, settings, and context are syncing across all your devices."
	connectionSyncPrefix    = "Syncing agents, groups, settings, and context with "
	connectionSignOutLabel  = "Sign out"
	connectionDoneLabel     = "Done"

	connectionEndpointLabel  = "Server URL"
	connectionSignInTitle    = "Sign in to sync across devices"
	connectionSignInDesc     = "Sign in to sync agents, groups, settings, and context across all devices."
	connectionCloudButton    = "Sign in to LobeHub Cloud"
	connectionSelfhostToggle = "Connect to your own LobeHub server instance"
	connectionEndpointHint   = "Enter your server URL (e.g., https://your-server.com)"
	connectionConnectButton  = "Connect to server"
	connectionOrLabel        = "OR"
	connectionSigningInLabel = "Signing in..."
	connectionCancelLabel    = "Cancel"
	connectionWaitingText    = "Browser opened, please sign in..."
	connectionVerifyingText  = "Verifying credentials..."
	connectionAnonymousName  = "Anonymous user"
)

// cloudIcon and logOutIcon are Lucide's cloud and log-out icons: the sign-in
// to LobeHub Cloud button's glyph and the Sign out button's.
var (
	cloudIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9"/></svg>`))
	logOutIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m16 17 5-5-5-5"/><path d="M21 12H9"/><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/></svg>`))
)

var (
	// connectionDrawer is LobeHub's Connection drawer: the full-window top
	// drawer the title bar's status icon opens, its background the window's.
	connectionDrawer = s.Of(
		s.Position(s.Absolute),
		s.Top(0),
		s.Left(0),
		s.Right(0),
		s.Bottom(0),
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Background(s.Palette.Background),
	)
	// connectionCloseButton is the drawer's close control: 32 DIPs square at
	// the top right, 46 DIPs down and 6 in from the window's edge, as
	// LobeHub's Drawer places its extra close button.
	connectionCloseButton = s.Of(
		s.Position(s.Absolute),
		s.Top(46),
		s.Right(6),
		s.Width(32),
		s.Height(32),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
	)
	// connectionCenter centres the drawer's panel in the window, 24 DIPs
	// padded, as LobeHub's Connection wraps LoginStep.
	connectionCenter = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(24),
	)
	// connectionContent is the 560 DIP-wide column the Connection panel sits
	// in.
	connectionContent = s.Of(
		s.Width(s.Fill),
		s.MaxWidth(560),
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
	)
	// connectionBody is one Connection panel: its blocks 32 DIPs apart.
	connectionBody = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Gap(32),
	)
	// connectionIntro is the mascot, the title and the line under it:
	// LobeMessage's 48 DIP logo and 24 DIP bold title, then the description.
	connectionIntro = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Start),
		s.Gap(8),
	)
	connectionTitleStyle = s.Of(
		s.FontSize(24),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
	)
	connectionDescStyle = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.Text),
	)
	// connectionAccountCard is the signed-in account's card: the avatar and
	// the names at its start, 12 DIPs padded, on the secondary fill, rounded
	// 8, 560 wide as the panel is.
	connectionAccountCard = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(12),
		s.Padding(12),
		s.Radius(8),
		s.Background(s.Palette.SurfaceHover),
	)
	connectionAccountMain = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(10),
	)
	connectionAccountNames = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Start),
	)
	connectionAccountNameStyle = s.Of(
		s.FontSize(14),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
	)
	connectionAccountHandleStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
	)
	// connectionActions is the signed-in panel's last row: Sign out at its
	// start and Done at its end, 32 DIPs below a 32 DIP gap.
	connectionActions = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.MarginTop(32),
	)
	// connectionGhostButton is a Connection action without a fill: 32 DIPs
	// high, 13 DIPs medium in the muted colour, 6 DIPs rounded, as LobeHub's
	// ghost buttons are.
	connectionGhostButton = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(6),
		s.Height(32),
		s.Padding(1, 14),
		s.Radius(6),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
	)
	// connectionPrimaryButton is a Connection action filled in the accent:
	// Done, as LobeHub's primary buttons are.
	connectionPrimaryButton = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(6),
		s.Height(32),
		s.Padding(1, 14),
		s.Radius(6),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.Background(s.Palette.Accent),
		s.TextColor(s.Palette.AccentText),
		s.Hover(s.Background(s.Palette.AccentHover)),
	)
	// connectionBlockPrimary is a signed-out view's main button, filling the
	// 560 DIP panel as LobeHub's large block buttons do.
	connectionBlockPrimary = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(6),
		s.Height(40),
		s.Padding(1, 16),
		s.Radius(6),
		s.Width(s.Fill),
		s.Cursor(s.CursorPointer),
		s.Background(s.Palette.Accent),
		s.TextColor(s.Palette.AccentText),
		s.Hover(s.Background(s.Palette.AccentHover)),
	)
	// connectionButtonText is a Connection button's label: 13 DIPs medium,
	// as LobeHub's buttons are.
	connectionButtonText = s.Of(
		s.FontSize(13),
		s.FontWeight(s.Medium),
	)
	// connectionMethods stacks the signed-out view's methods 16 DIPs apart.
	connectionMethods = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Gap(16),
	)
	// connectionSelfhostToggleStyle is the ghost button that reveals the
	// self-hosted server's URL field, centred in the panel.
	connectionSelfhostToggleStyle = s.Of(
		s.AlignSelf(s.Center),
		s.Height(32),
		s.Padding(1, 14),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
	)
	// connectionOrRow is the "OR" divider between the two methods: a 1 DIP
	// line each side of the word.
	connectionOrRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(12),
	)
	connectionOrLine = s.Of(
		s.Height(1),
		s.Grow(1),
		s.Background(s.Palette.Border),
	)
	connectionOrText = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
	)
	// connectionEndpointHintStyle is the self-hosted method's description
	// above its URL field.
	connectionEndpointHintStyle = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.TextMuted),
	)
	// connectionErrorStyle is the sign-in error under the methods.
	connectionErrorStyle = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.Danger),
	)
)

// connectionOverlayView draws the Connection drawer over the window while it
// is open: the title bar's status icon click.
func (sh *Shell) connectionOverlayView() {
	if sh.connectionOpen == nil {
		return
	}
	ui.Show(func() bool { return sh.connectionOpen.Get() }, func() {
		ui.Overlay(func() { sh.connectionDrawerView() })
	})
}

// connectionDrawerView is LobeHub's Connection drawer: a top drawer across
// the whole window — its close X 46 DIPs down at the right — with the
// Connection panel centred in it: the signed-in account, its Sign out and
// Done, or the sign-in methods while signed out. Escape closes it.
func (sh *Shell) connectionDrawerView() {
	panel := ui.Column().Style(connectionDrawer).Key("connection-drawer")
	panel.Role(ui.RoleDialog).Label(connectionDialogLabel)
	panel.OverlayShortcut(0, ui.KeyEscape, sh.closeConnection)
	panel.Children(func() {
		ui.Column().Style(connectionCenter).Key("connection-center").Children(func() {
			ui.Column().Style(connectionContent).Children(func() {
				ui.Show(func() bool { return sh.authPhase() == auth.SignedIn }, func() {
					sh.connectionAccountView()
				}, func() {
					sh.connectionSignInView()
				})
			})
		})
		sh.connectionCloseView()
	})
}

// connectionCloseView is the drawer's close X: 32 DIPs square at the top
// right, 46 DIPs down.
func (sh *Shell) connectionCloseView() {
	btn := ui.ButtonBase().
		Key("connection-close").
		Label(connectionCloseLabel).
		Style(connectionCloseButton)
	btn.OnClick(sh.closeConnection)
	btn.Children(func() {
		ui.Icon(xIcon).Style(s.Width(16), s.Height(16))
	})
}

// connectionIntro is the Connection panel's heading block: the mascot, the
// title and its description, each read as a binding so the lines follow the
// server and the profile.
func (sh *Shell) connectionIntro(title, desc func() string) {
	ui.Column().Style(connectionIntro).Key("connection-intro").Children(func() {
		ui.Image(connectionLogo()).Style(s.Width(48), s.Height(48)).Label("LobeHub")
		ui.Text(title).Key("connection-title").Style(connectionTitleStyle)
		ui.Text(desc).Key("connection-desc").Style(connectionDescStyle)
	})
}

// connectionHeading returns the signed-in panel's title: LobeHub Cloud's
// when the server is the cloud, the self-hosted server's otherwise.
func (sh *Shell) connectionHeading() string {
	if sh.connectionCloud() {
		return connectionCloudTitle
	}
	return connectionSelfhostTitle
}

// connectionSyncLine returns the line under the signed-in title: the cloud's
// syncing sentence, or the self-hosted one naming the server.
func (sh *Shell) connectionSyncLine() string {
	if sh.connectionCloud() {
		return connectionCloudDesc
	}
	server := ""
	if sh.serverURL != nil {
		server = strings.TrimRight(strings.TrimSpace(sh.serverURL.Get()), "/")
	}
	return connectionSyncPrefix + server + "."
}

// connectionCloud reports whether the signed-in server is LobeHub Cloud: the
// default server URL, as LobeHub's dataSyncConfig tells its cloud from a
// self-hosted server.
func (sh *Shell) connectionCloud() bool {
	if sh.serverURL == nil {
		return false
	}
	return strings.TrimRight(strings.TrimSpace(sh.serverURL.Get()), "/") == auth.DefaultServerURL
}

// connectionAccountView is the Connection drawer signed in: the connection's
// mascot and title, the syncing line, the account card with the user's
// avatar, name and handle, and Sign out and Done.
func (sh *Shell) connectionAccountView() {
	ui.Column().Style(connectionBody).Key("connection-body").Children(func() {
		sh.connectionIntro(sh.connectionHeading, sh.connectionSyncLine)
		ui.Row().Style(connectionAccountCard).Key("connection-account").Children(func() {
			ui.Row().Style(connectionAccountMain).Children(func() {
				sh.connectionAvatar()
				ui.Column().Style(connectionAccountNames).Children(func() {
					ui.Text(func() string { return sh.connectionAccountName() }).
						Key("connection-account-name").
						Style(connectionAccountNameStyle)
					ui.Show(func() bool { return sh.connectionAccountHandle() != "" }, func() {
						ui.Text(func() string { return sh.connectionAccountHandle() }).
							Key("connection-account-handle").
							Style(connectionAccountHandleStyle)
					})
				})
			})
		})
		ui.Row().Style(connectionActions).Key("connection-actions").Children(func() {
			sh.connectionActionButton("connection-sign-out", connectionSignOutLabel, logOutIcon, connectionGhostButton, sh.connectionSignOut)
			sh.connectionActionButton("connection-done", connectionDoneLabel, nil, connectionPrimaryButton, sh.closeConnection)
		})
	})
}

// connectionAvatar is the account card's avatar: the signed-in user's
// picture, or their initial, in a 36 DIP square as LobeHub's UserInfo shows
// it.
func (sh *Shell) connectionAvatar() {
	ui.Dynamic(func() { sh.profileAvatarView(36, true) })
}

// connectionAccountName returns the account card's name line: the user's
// full name, else their username, else LobeHub's anonymous name.
func (sh *Shell) connectionAccountName() string {
	if sh.profile == nil {
		return connectionAnonymousName
	}
	p := sh.profile.Get()
	for _, v := range []string{p.fullName, p.username} {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return connectionAnonymousName
}

// connectionAccountHandle returns the account card's second line, as
// LobeHub's displayUserName selector: the full name, else the username,
// else the email address; "" when the profile has none of them.
func (sh *Shell) connectionAccountHandle() string {
	if sh.profile == nil {
		return ""
	}
	return profileDisplayName(sh.profile.Get())
}

// connectionActionButton is one of the Connection panel's action buttons: an
// optional 14 DIP icon and the label.
func (sh *Shell) connectionActionButton(key, label string, icon *ui.SVG, style s.Attr, click func()) {
	btn := ui.ButtonBase().Key(key).Label(label).Style(style)
	btn.OnClick(click)
	btn.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(14), s.Height(14))
		}
		ui.Text(label).Style(connectionButtonText)
	})
}

// connectionSignInView is the Connection drawer signed out: LobeHub's
// LoginStep sign-in methods — Sign in to LobeHub Cloud, or the self-hosted
// server's URL — with the phase while a sign-in runs and an inline error
// when one failed.
func (sh *Shell) connectionSignInView() {
	ui.Column().Style(connectionBody).Key("connection-sign-in").Children(func() {
		sh.connectionIntro(func() string { return connectionSignInTitle }, func() string { return connectionSignInDesc })
		ui.Show(func() bool { return sh.authPhase() == auth.SignedOut }, func() {
			sh.connectionMethodsView()
		})
		ui.Show(func() bool { return sh.authPhase() == auth.Waiting }, func() {
			sh.connectionPhaseView(connectionWaitingText, sh.cancelSignIn)
		})
		ui.Show(func() bool { return sh.authPhase() == auth.Verifying }, func() {
			sh.connectionPhaseView(connectionVerifyingText, nil)
		})
		ui.Show(func() bool { return sh.authError != nil && sh.authError.Get() != "" }, func() {
			ui.Text(func() string { return sh.authError.Get() }).
				Key("connection-error").
				Style(connectionErrorStyle)
		})
	})
}

// connectionMethodsView is the signed-out view's methods: the cloud sign-in
// button and the ghost button that reveals the self-hosted server's URL
// field — the ghost button replaced by the "OR" divider, the field and
// Connect to server once chosen, as LoginStep swaps them.
func (sh *Shell) connectionMethodsView() {
	ui.Column().Style(connectionMethods).Key("connection-methods").Children(func() {
		sh.connectionActionButton("connection-sign-in-cloud", connectionCloudButton, cloudIcon, connectionBlockPrimary, sh.connectionSignInCloud)
		ui.Show(func() bool { return !sh.connectionEndpointShown() }, func() {
			sh.connectionSelfhostToggleView()
		})
		ui.Show(sh.connectionEndpointShown, func() {
			sh.connectionEndpointView()
		})
	})
}

// connectionEndpointShown reports, for a binding, whether the sign-in view
// shows the self-hosted server's URL field.
func (sh *Shell) connectionEndpointShown() bool {
	return sh.connectionShowEndpoint != nil && sh.connectionShowEndpoint.Get()
}

// connectionSelfhostToggleView is the ghost button labelled with the
// self-hosted method's description: clicking it reveals the server's URL
// field.
func (sh *Shell) connectionSelfhostToggleView() {
	btn := ui.ButtonBase().
		Key("connection-selfhost-toggle").
		Label(connectionSelfhostToggle).
		Style(connectionSelfhostToggleStyle)
	btn.OnClick(sh.connectionShowSelfhostEndpoint)
	btn.Children(func() {
		ui.Text(connectionSelfhostToggle).Style(s.FontSize(13))
	})
}

// connectionEndpointView is the revealed self-hosted method: the "OR"
// divider, its description, the server's URL field and Connect to server.
func (sh *Shell) connectionEndpointView() {
	ui.Column().Style(connectionMethods).Key("connection-endpoint").Children(func() {
		ui.Row().Style(connectionOrRow).Children(func() {
			ui.Box().Style(connectionOrLine)
			ui.Text(connectionOrLabel).Style(connectionOrText)
			ui.Box().Style(connectionOrLine)
		})
		ui.Text(connectionSelfhostToggle).Style(connectionEndpointHintStyle)
		field := ui.TextInput(sh.connectionEndpoint)
		field.Key("connection-endpoint-input")
		field.Label(connectionEndpointLabel)
		field.Placeholder(connectionEndpointHint)
		field.Style(s.Width(s.Fill))
		field.OnSubmit(sh.connectionConnectServer)
		sh.clockKey(field.Element)
		connect := ui.ButtonBase().
			Key("connection-connect").
			Label(connectionConnectButton).
			Style(connectionBlockPrimary)
		connect.Disabled(func() bool { return strings.TrimSpace(sh.connectionEndpoint.Get()) == "" })
		connect.OnClick(sh.connectionConnectServer)
		connect.Children(func() {
			ui.Text(connectionConnectButton).Style(connectionButtonText)
		})
	})
}

// connectionPhaseView is the sign-in view while a sign-in runs: the spinner
// and the phase's line, with Cancel while it can be cancelled.
func (sh *Shell) connectionPhaseView(text string, cancel func()) {
	ui.Column().Style(connectionMethods).Key("connection-phase").Children(func() {
		ui.Row().Style(statusRow).Children(func() {
			ui.Spinner().Label(connectionSigningInLabel)
			ui.Text(text).Style(statusText)
		})
		if cancel != nil {
			ui.Row().Style(actions).Children(func() {
				ui.Button(connectionCancelLabel).Key("connection-cancel").OnClick(cancel)
			})
		}
	})
}

// openConnection shows the Connection drawer: the status icon's click.
func (sh *Shell) openConnection() {
	if sh.connectionOpen != nil {
		sh.connectionOpen.Set(true)
	}
}

// closeConnection hides the Connection drawer and its self-hosted field: its
// close X, Done and Escape.
func (sh *Shell) closeConnection() {
	if sh.connectionOpen != nil {
		sh.connectionOpen.Set(false)
	}
	if sh.connectionShowEndpoint != nil {
		sh.connectionShowEndpoint.Set(false)
	}
}

// connectionShowSelfhostEndpoint reveals the self-hosted server's URL field
// in the drawer's sign-in view.
func (sh *Shell) connectionShowSelfhostEndpoint() {
	if sh.connectionShowEndpoint != nil {
		sh.connectionShowEndpoint.Set(true)
	}
}

// connectionSignInCloud signs in to LobeHub Cloud from the drawer.
func (sh *Shell) connectionSignInCloud() {
	if sh.authSvc == nil {
		return
	}
	_ = sh.authSvc.SignIn(auth.DefaultServerURL)
	sh.applyAuth(sh.authSvc.State())
}

// connectionConnectServer signs in to the self-hosted server in the drawer's
// URL field.
func (sh *Shell) connectionConnectServer() {
	if sh.authSvc == nil || sh.connectionEndpoint == nil {
		return
	}
	_ = sh.authSvc.SignIn(sh.connectionEndpoint.Peek())
	sh.applyAuth(sh.authSvc.State())
}

// connectionSignOut signs out from the Connection drawer: the drawer stays
// and shows its sign-in view, as LobeHub's does.
func (sh *Shell) connectionSignOut() {
	sh.signOut()
	if sh.connectionShowEndpoint != nil {
		sh.connectionShowEndpoint.Set(false)
	}
}
