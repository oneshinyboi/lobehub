package shell

import (
	_ "embed"
	"strconv"
	"strings"
	"sync"
	"time"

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
	connectionSigningOut    = "Signing out..."
	connectionDoneLabel     = "Done"

	connectionEndpointLabel  = "Server URL"
	connectionSignInDesc     = "Sign in to sync agents, groups, settings, and context across all devices."
	connectionCloudButton    = "Sign in to LobeHub Cloud"
	connectionSelfhostToggle = "Connect to your own LobeHub server instance"
	connectionEndpointHint   = "Enter your server URL (e.g., https://your-server.com)"
	connectionConnectButton  = "Connect to server"
	connectionOrLabel        = "OR"
	connectionSigningInLabel = "Signing in..."
	connectionConnecting     = "Connecting..."
	connectionCancelLabel    = "Cancel"
	connectionTryAgain       = "Try again"
	connectionAnonymousName  = "Anonymous user"

	// LoginStep's sign-in phases (screen5.auth.phase.*) and remaining time.
	connectionPhaseBrowserOpened = "Browser opened, please sign in..."
	connectionPhaseWaiting       = "Waiting for authorization..."
	connectionPhaseVerifying     = "Verifying credentials..."

	// LoginStep's failure Alert (authResult.failed.*) and its timeout line
	// (screen5.errors.timedOut).
	connectionFailedTitle = "Authorization failed"
	connectionFailedDesc  = "Please try again or switch to a different sign-in method"
	connectionTimedOut    = "Authorization timed out, please try again"

	// connectionMethodCloud and connectionMethodSelfhost name the sign-in
	// methods the drawer's buttons start, as LoginStep's LoginMethod has them.
	connectionMethodCloud    = "cloud"
	connectionMethodSelfhost = "selfhost"
)

// connectionSignInTitles are the three sentences LobeMessage's typewriter
// cycles in the signed-out drawer (screen5.title, title2, title3).
var connectionSignInTitles = []string{
	"Sign in to sync across devices",
	"Keep your data synchronized everywhere",
	"Your data stays in your control",
}

// cloudIcon, logOutIcon and serverIcon are Lucide's cloud, log-out and
// server icons: the sign-in to LobeHub Cloud button's and its loading and
// error buttons' glyph, the Sign out button's, and the self-hosted method's
// field, loading and error glyph.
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
	// connectionIntro is LobeMessage's block: the 48 DIP mascot, the
	// typewriter heading with its pulse cursor, and the line under them.
	connectionIntro = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Start),
	)
	// connectionTitleRow is the heading's row, 8 DIPs below the mascot: 40
	// DIPs high, as LobeHub's h1 is with its 30 DIP line and its cursor.
	connectionTitleRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Height(40),
		s.MarginTop(8),
	)
	connectionTitleStyle = s.Of(
		s.FontSize(24),
		s.FontWeight(s.Bold),
		s.LineHeight(30.0/24.0),
		s.TextColor(s.Palette.Text),
	)
	// connectionCursorBox is the LoadingDots pulse cursor's room: the 24 DIP
	// dot inside 4 DIPs of padding, 32 DIPs square.
	connectionCursorBox = s.Of(
		s.Width(32),
		s.Height(32),
		s.NoShrink(true),
	)
	connectionDescStyle = s.Of(
		s.FontSize(14),
		s.LineHeight(22.0/14.0),
		s.MarginTop(12),
		s.TextColor(s.Palette.Text),
	)
	// connectionAccountCard is the signed-in account's card: the avatar and
	// the names at its start, the ThemeButton at its end, 12 DIPs padded, on
	// the secondary fill, rounded 8, 560 wide as the panel is.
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
	// 560 DIP panel as LobeHub's large block buttons do: 40 DIPs high.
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
	// connectionRetryButton is the self-hosted method's Try again button: a
	// primary button of the default size, 28 DIPs high, stretched to the
	// panel as LoginStep's is.
	connectionRetryButton = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(6),
		s.Height(28),
		s.Padding(1, 14),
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
	// connectionMethods is LoginStep's method column under the heading: its
	// slots 16 DIPs apart.
	connectionMethods = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Gap(16),
	)
	// connectionSlotColumn is one method's slot: an Alert and its button, or
	// the self-hosted form, 16 DIPs apart.
	connectionSlotColumn = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Gap(16),
	)
	// connectionSlotTight is a sign-in in progress: the loading button, the
	// phase line and the remaining row, 8 DIPs apart.
	connectionSlotTight = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Gap(8),
	)
	// connectionPhaseRow is the loading slot's last row: Remaining: Ns at
	// the start and Cancel at the end.
	connectionPhaseRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	)
	// connectionSecondaryText is LoginStep's phase and remaining text: 14
	// DIPs in the description colour.
	connectionSecondaryText = s.Of(
		s.FontSize(14),
		s.LineHeight(22.0/14.0),
		s.TextColor(s.Palette.TextMuted),
	)
	// connectionSmallGhost is the small ghost Cancel button: 24 DIPs high.
	connectionSmallGhost = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Height(24),
		s.Padding(1, 8),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// connectionAlert is LobeHub's Alert: the warning triangle beside the
	// title and the message, 12 by 14 DIPs padded, rounded 8, on the light
	// secondary fill.
	connectionAlert = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Start),
		s.Gap(10),
		s.Padding(12, 14),
		s.Radius(8),
		s.Width(s.Fill),
		s.Background(s.Palette.Surface),
	)
	connectionAlertIcon = s.Of(
		s.Width(18),
		s.Height(18),
		s.NoShrink(true),
		s.TextColor(s.Palette.TextMuted),
	)
	connectionAlertText = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Start),
		s.Grow(1),
	)
	connectionAlertTitle = s.Of(
		s.FontSize(14),
		s.FontWeight(s.Medium),
		s.LineHeight(20.0/14.0),
		s.TextColor(s.Palette.Text),
	)
	connectionAlertDesc = s.Of(
		s.FontSize(13),
		s.LineHeight(20.0/13.0),
		s.TextColor(s.Palette.TextMuted),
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
	// line each side of the word, 16 DIPs clear above and below on top of
	// the column's 16.
	connectionOrRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(12),
		s.MarginTop(16),
		s.MarginBottom(16),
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
		s.LineHeight(22.0/14.0),
		s.TextColor(s.Palette.TextMuted),
	)
	// connectionThemeButtonStyle is the account card's ThemeButton: 28.8 DIPs
	// square — LobeHub's ActionIcon at size 16 — rounded 4, in the secondary
	// text colour.
	connectionThemeButtonStyle = s.Of(
		s.Width(28.8),
		s.Height(28.8),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(4),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfacePressed), s.TextColor(s.Palette.Text)),
	)
	// connectionThemeMenuPanel is the ThemeButton's menu list: 140 DIPs wide,
	// 4 DIPs padded, as LobeHub's DropdownMenu panels are.
	connectionThemeMenuPanel = s.Of(
		s.Width(140),
		s.Padding(4),
		s.Gap(0),
		s.Align(s.Stretch),
	)
	// connectionThemeMenuItem is one theme choice: its glyph and label, 32
	// DIPs high, rounded 6.
	connectionThemeMenuItem = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Height(32),
		s.Padding(6, 12),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	connectionThemeMenuItemText = s.Of(
		s.FontSize(14),
	)
)

// The slot states a sign-in method shows: its buttons (idle), a sign-in in
// progress (loading) or its failure (error).
const (
	connectionSlotIdle    = "idle"
	connectionSlotLoading = "loading"
	connectionSlotError   = "error"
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
// Connection panel centred in it: the signed-in account, its Sign out, Done
// and ThemeButton, or the sign-in methods while signed out. Escape closes it.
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

// connectionIntro is LobeMessage: the mascot over the typewriter heading —
// its sentences typed and deleted on a loop, the LoadingDots pulse cursor
// after the text — and the description under it.
func (sh *Shell) connectionIntro(sentences []string, desc func() string) {
	msg := newLobeMessage(ui.Current(), sentences)
	ui.Column().Style(connectionIntro).Key("connection-intro").Children(func() {
		ui.Image(connectionLogo()).Style(s.Width(48), s.Height(48)).Label("LobeHub")
		ui.Row().Style(connectionTitleRow).Key("connection-title-row").Children(func() {
			ui.Text(func() string { return msg.text.Get() }).Key("connection-title").Style(connectionTitleStyle)
			ui.Show(func() bool { return msg.cursor.Get() }, func() {
				ui.Box().Key("connection-cursor").Style(connectionCursorBox).Draw(lobeCursor)
			})
		})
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
// self-hosted server. It reads the server as it is, for the heading picked
// when the panel is made.
func (sh *Shell) connectionCloud() bool {
	if sh.serverURL == nil {
		return false
	}
	return strings.TrimRight(strings.TrimSpace(sh.serverURL.Peek()), "/") == auth.DefaultServerURL
}

// connectionAccountView is the Connection drawer signed in: the connection's
// mascot and typewriter title, the syncing line, the account card with the
// user's avatar, name and handle and the ThemeButton, and Sign out and Done.
func (sh *Shell) connectionAccountView() {
	ui.Column().Style(connectionBody).Key("connection-body").Children(func() {
		sh.connectionIntro([]string{sh.connectionHeading()}, sh.connectionSyncLine)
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
			sh.connectionThemeButton()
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

// connectionSignInView is the Connection drawer signed out: LobeMessage over
// the three sign-in sentences, then LoginStep's methods — Sign in to LobeHub
// Cloud, the self-hosted server's URL field — each showing its sign-in in
// progress (the loading button, phase, remaining time and Cancel) or its
// failure (the Alert and Try again).
func (sh *Shell) connectionSignInView() {
	ui.Column().Style(connectionBody).Key("connection-sign-in").Children(func() {
		sh.connectionIntro(connectionSignInTitles, func() string { return connectionSignInDesc })
		ui.Column().Style(connectionMethods).Key("connection-methods").Children(func() {
			ui.Show(func() bool { return sh.connectionSlotState(connectionMethodCloud) == connectionSlotError }, func() {
				sh.connectionCloudErrorView()
			})
			ui.Show(func() bool { return sh.connectionSlotState(connectionMethodCloud) == connectionSlotLoading }, func() {
				sh.connectionLoadingView(true)
			})
			ui.Show(func() bool { return sh.connectionSlotState(connectionMethodCloud) == connectionSlotIdle }, func() {
				sh.connectionActionButton("connection-sign-in-cloud", connectionCloudButton, cloudIcon, connectionBlockPrimary, sh.connectionSignInCloud)
			})
			ui.Show(func() bool { return !sh.connectionEndpointShown() }, func() {
				sh.connectionSelfhostToggleView()
			}, func() {
				sh.connectionOrView()
				ui.Show(func() bool { return sh.connectionSlotState(connectionMethodSelfhost) == connectionSlotError }, func() {
					sh.connectionSelfhostErrorView()
				})
				ui.Show(func() bool { return sh.connectionSlotState(connectionMethodSelfhost) == connectionSlotLoading }, func() {
					sh.connectionLoadingView(false)
				})
				ui.Show(func() bool { return sh.connectionSlotState(connectionMethodSelfhost) == connectionSlotIdle }, func() {
					sh.connectionEndpointFormView()
				})
			})
		})
	})
}

// connectionEndpointShown reports, for a binding, whether the sign-in view
// shows the self-hosted server's URL field.
func (sh *Shell) connectionEndpointShown() bool {
	return sh.connectionShowEndpoint != nil && sh.connectionShowEndpoint.Get()
}

// connectionMethod is the method the drawer's last attempt used: "" for none.
func (sh *Shell) connectionMethod() string {
	if sh.connectionSignInMethod == nil {
		return ""
	}
	return sh.connectionSignInMethod.Get()
}

// connectionFailure is the drawer's failed sign-in message: "" for none.
func (sh *Shell) connectionFailure() string {
	if sh.connectionSignInError == nil {
		return ""
	}
	return sh.connectionSignInError.Get()
}

// connectionSlotState returns what method's slot shows now: error when its
// attempt failed, loading while its sign-in runs, idle otherwise.
func (sh *Shell) connectionSlotState(method string) string {
	if sh.connectionMethod() != method {
		return connectionSlotIdle
	}
	if sh.connectionFailure() != "" {
		return connectionSlotError
	}
	if p := sh.authPhase(); p == auth.Waiting || p == auth.Verifying {
		return connectionSlotLoading
	}
	return connectionSlotIdle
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

// connectionOrView is LoginStep's "OR" divider between the cloud method and
// the self-hosted one.
func (sh *Shell) connectionOrView() {
	ui.Row().Style(connectionOrRow).Key("connection-or").Children(func() {
		ui.Box().Style(connectionOrLine)
		ui.Text(connectionOrLabel).Style(connectionOrText)
		ui.Box().Style(connectionOrLine)
	})
}

// connectionEndpointFormView is the self-hosted method's form: its
// description, the server URL field and Connect to server, disabled while
// the field is empty.
func (sh *Shell) connectionEndpointFormView() {
	ui.Column().Style(connectionSlotColumn).Key("connection-endpoint").Children(func() {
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

// connectionLoadingView is LoginStep's sign-in in progress: the disabled
// primary button with its spinner — Signing in... for the cloud, Connecting...
// for a server — the phase line under it, and the remaining time of the wait
// with Cancel.
func (sh *Shell) connectionLoadingView(cloud bool) {
	label, key := connectionConnecting, "connection-connecting"
	if cloud {
		label, key = connectionSigningInLabel, "connection-signing-in"
	}
	ui.Column().Style(connectionSlotTight).Key("connection-loading").Children(func() {
		btn := ui.ButtonBase().Key(key).Label(label).Style(connectionBlockPrimary)
		btn.Disabled(true)
		btn.Children(func() {
			ui.Spinner().Style(s.Width(14), s.Height(14))
			ui.Text(label).Style(connectionButtonText)
		})
		ui.Text(func() string { return connectionPhaseText(sh.authPhase()) }).
			Key("connection-phase-text").
			Style(connectionSecondaryText)
		ui.Row().Style(connectionPhaseRow).Children(func() {
			ui.Show(func() bool { return sh.signInRemaining != nil && sh.signInRemaining.Get() > 0 }, func() {
				ui.Text(func() string { return connectionRemainingText(sh.signInRemaining.Get()) }).
					Key("connection-remaining").
					Style(connectionSecondaryText)
			}, func() {
				ui.Box()
			})
			sh.connectionCancelView()
		})
	})
}

// connectionCancelView is the loading slot's small ghost Cancel button.
func (sh *Shell) connectionCancelView() {
	btn := ui.ButtonBase().
		Key("connection-cancel").
		Label(connectionCancelLabel).
		Style(connectionSmallGhost)
	btn.OnClick(sh.connectionCancelSignIn)
	btn.Children(func() {
		ui.Text(connectionCancelLabel).Style(connectionButtonText)
	})
}

// connectionCloudErrorView is LoginStep's cloud failure: the Alert and the
// block primary Try again button with the cloud's glyph.
func (sh *Shell) connectionCloudErrorView() {
	ui.Column().Style(connectionSlotColumn).Key("connection-cloud-error").Children(func() {
		sh.connectionAlertView()
		sh.connectionActionButton("connection-try-again-cloud", connectionTryAgain, cloudIcon, connectionBlockPrimary, sh.connectionRetrySignIn)
	})
}

// connectionSelfhostErrorView is LoginStep's self-hosted failure: the Alert
// and the primary Try again button with the server's glyph.
func (sh *Shell) connectionSelfhostErrorView() {
	ui.Column().Style(connectionSlotColumn).Key("connection-selfhost-error").Children(func() {
		sh.connectionAlertView()
		sh.connectionActionButton("connection-try-again", connectionTryAgain, serverIcon, connectionRetryButton, sh.connectionRetrySignIn)
	})
}

// connectionAlertView is LobeHub's Alert: the warning triangle beside the
// Authorization failed title and the failure's message.
func (sh *Shell) connectionAlertView() {
	ui.Row().Style(connectionAlert).Key("connection-alert").Role(ui.RoleAlert).Children(func() {
		ui.Icon(alertTriangleIcon).Style(connectionAlertIcon)
		ui.Column().Style(connectionAlertText).Children(func() {
			ui.Text(connectionFailedTitle).Style(connectionAlertTitle)
			ui.Text(func() string { return connectionFailureText(sh.connectionFailure()) }).Style(connectionAlertDesc)
		})
	})
}

// connectionPhaseText is a sign-in's phase line: Verifying credentials...
// while the tokens are checked, Waiting for authorization... while the
// browser's page is awaited.
func connectionPhaseText(p auth.Phase) string {
	if p == auth.Verifying {
		return connectionPhaseVerifying
	}
	return connectionPhaseWaiting
}

// connectionRemainingText is the loading slot's remaining time line.
func connectionRemainingText(seconds int) string {
	return "Remaining: " + strconv.Itoa(seconds) + "s"
}

// connectionFailureText is the failure Alert's description: LoginStep's
// timeout line when the failure timed out, the failure's own message
// otherwise, and its default line when there is none.
func connectionFailureText(message string) string {
	msg := strings.TrimSpace(message)
	switch {
	case msg == "":
		return connectionFailedDesc
	case strings.Contains(strings.ToLower(msg), "timed out"), strings.Contains(strings.ToLower(msg), "timeout"):
		return connectionTimedOut
	}
	return msg
}

// openConnection shows the Connection drawer, fresh: the status icon's click.
func (sh *Shell) openConnection() {
	if sh.connectionOpen == nil {
		return
	}
	if sh.connectionSignInError != nil {
		sh.connectionSignInError.Set("")
	}
	if sh.connectionSignInMethod != nil {
		sh.connectionSignInMethod.Set("")
	}
	sh.connectionOpen.Set(true)
}

// closeConnection hides the Connection drawer and forgets what its LoginStep
// held — the self-hosted field and its text, the failure, any countdown — as
// LobeHub unmounts the drawer: its close X, Done and Escape.
func (sh *Shell) closeConnection() {
	if sh.connectionOpen != nil {
		sh.connectionOpen.Set(false)
	}
	if sh.connectionShowEndpoint != nil {
		sh.connectionShowEndpoint.Set(false)
	}
	if sh.connectionEndpoint != nil {
		sh.connectionEndpoint.Set("")
	}
	if sh.connectionSignInError != nil {
		sh.connectionSignInError.Set("")
	}
	if sh.connectionSignInMethod != nil {
		sh.connectionSignInMethod.Set("")
	}
	sh.stopSignInCountdown()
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
	sh.connectionSignInError.Set("")
	sh.connectionSignInMethod.Set(connectionMethodCloud)
	_ = sh.authSvc.SignIn(auth.DefaultServerURL)
	sh.applyAuth(sh.authSvc.State())
}

// connectionConnectServer signs in to the self-hosted server in the drawer's
// URL field.
func (sh *Shell) connectionConnectServer() {
	if sh.authSvc == nil || sh.connectionEndpoint == nil {
		return
	}
	sh.connectionSignInError.Set("")
	sh.connectionSignInMethod.Set(connectionMethodSelfhost)
	_ = sh.authSvc.SignIn(sh.connectionEndpoint.Peek())
	sh.applyAuth(sh.authSvc.State())
}

// connectionCancelSignIn is LoginStep's Cancel: the sign-in stops and its
// method shows its form again.
func (sh *Shell) connectionCancelSignIn() {
	sh.cancelSignIn()
	if sh.connectionSignInMethod != nil {
		sh.connectionSignInMethod.Set("")
	}
	if sh.connectionSignInError != nil {
		sh.connectionSignInError.Set("")
	}
	sh.stopSignInCountdown()
}

// connectionRetrySignIn is LoginStep's Try again: the failure clears and its
// method shows its form again, the server URL kept as it was.
func (sh *Shell) connectionRetrySignIn() {
	if sh.connectionSignInError != nil {
		sh.connectionSignInError.Set("")
	}
	if sh.connectionSignInMethod != nil {
		sh.connectionSignInMethod.Set("")
	}
}

// connectionSignOut signs out from the drawer and closes it, forgetting its
// server URL, as LobeHub's Sign out leaves the drawer for the sign-in screen.
func (sh *Shell) connectionSignOut() {
	sh.signOut()
	sh.closeConnection()
}

// startSignInCountdown begins the loading slot's "Remaining: Ns": the
// seconds left of the sign-in wait, auth.PollTimeout long, a second at a
// time.
func (sh *Shell) startSignInCountdown() {
	if sh.signInRemaining == nil {
		return
	}
	if sh.signInCancel != nil {
		sh.signInCancel()
		sh.signInCancel = nil
	}
	ctx := sh.zoomCtx
	if ctx == nil {
		return
	}
	sh.signInRemaining.Set(int((auth.PollTimeout + time.Second - 1) / time.Second))
	var tick func()
	tick = func() {
		left := sh.signInRemaining.Peek() - 1
		if left <= 0 {
			sh.signInRemaining.Set(0)
			return
		}
		sh.signInRemaining.Set(left)
		sh.signInCancel = ctx.After(time.Second, tick)
	}
	sh.signInCancel = ctx.After(time.Second, tick)
}

// stopSignInCountdown stops the countdown, hiding it.
func (sh *Shell) stopSignInCountdown() {
	if sh.signInCancel != nil {
		sh.signInCancel()
		sh.signInCancel = nil
	}
	if sh.signInRemaining != nil && sh.signInRemaining.Peek() != 0 {
		sh.signInRemaining.Set(0)
	}
}
