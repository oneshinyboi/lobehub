package shell

import (
	"encoding/json"
	"image"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// connectionDialog returns the Connection drawer's dialog: the RoleDialog
// named Connection, while it shows.
func connectionDialog(tt *ui.Tester) (ui.AccessInfo, bool) {
	return tt.AccessByRole(ui.RoleDialog, connectionDialogLabel)
}

// openConnectionDrawer clicks the status icon (named name) and waits for the
// Connection drawer.
func openConnectionDrawer(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	clickChromeButton(t, tt, name)
	eventually(t, tt, "the Connection drawer", func() bool {
		_, ok := connectionDialog(tt)
		return ok
	})
	eventually(t, tt, "ditto", func() bool {
		d, ok := connectionDialog(tt)
		return ok && d.Bounds.W > 0
	})
	d, _ := connectionDialog(tt)
	return d
}

// connectionTitleText returns the Connection drawer's typewriter heading as
// it reads now.
func connectionTitleText(tt *ui.Tester) string {
	for _, a := range tt.AccessAll() {
		if a.Name != "" && strings.HasPrefix(a.Name, "Connected to") ||
			a.Name == connectionSignInTitles[0] || a.Name == connectionSignInTitles[1] ||
			a.Name == connectionSignInTitles[2] ||
			a.Name == connectionSignInTitles[0][:20] {
			return a.Name
		}
	}
	return ""
}

// connectionTitle returns the typed heading's text from the access tree:
// the node inside the title row.
func connectionTitle(tt *ui.Tester) string {
	x, y, ok := connectionTitleRowBounds(tt)
	if !ok {
		return ""
	}
	for _, a := range tt.AccessAll() {
		if a.Name != "" && a.Bounds.X == x && a.Bounds.Y >= y-4 && a.Bounds.Y < y+44 {
			return a.Name
		}
	}
	return ""
}

// connectionContentX is the left edge of the drawer's 560 DIP panel: the
// mascot's left edge.
func connectionContentX(tt *ui.Tester) float32 {
	x, _, _ := connectionTitleRowBounds(tt)
	return x
}

// connectionTitleRowBounds returns the heading row's box: it sits below the
// mascot, 8 DIPs down, 40 DIPs high.
func connectionTitleRowBounds(tt *ui.Tester) (x, y float32, ok bool) {
	mascot, ok := tt.AccessByRole(ui.RoleImage, "LobeHub")
	if !ok {
		return 0, 0, false
	}
	return mascot.Bounds.X, mascot.Bounds.Y + mascot.Bounds.H + 8, true
}

// hasAccentPixel reports whether any pixel in r is the accent's blue: the
// LoadingDots pulse cursor drawn there.
func hasAccentPixel(img *image.RGBA, r ui.Rect) bool {
	b := img.Bounds()
	for y := int(r.Y); y < int(r.Y+r.H) && y < b.Max.Y; y++ {
		for x := int(r.X); x < int(r.X+r.W) && x < b.Max.X; x++ {
			if x < 0 || y < 0 {
				continue
			}
			c := img.RGBAAt(x, y)
			if int(c.B) > 140 && int(c.B)-int(c.R) > 60 {
				return true
			}
		}
	}
	return false
}

// TestShellConnectionDrawerSignedIn checks the Connection drawer signed in,
// as LobeHub's status icon opens it: the full-window top drawer with the
// close X at its top right, the mascot and the typewriter heading
// "Connected to your own server", the syncing line naming the server, the
// account card with the user's name, handle and ThemeButton, and Sign out and
// Done. Done, the close X and Escape dismiss it; Sign out closes it, as
// LobeHub's does, and forgets the drawer's state.
func TestShellConnectionDrawerSignedIn(t *testing.T) {
	f := tabsFixture(t, func(s *sessiontest.Server) {
		s.SetUser(sessiontest.User{FullName: "Diamond", Username: "diamond"})
	})
	eventually(t, f.tt, "the cloud sync status icon", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, statusCloudLabel)
		return ok
	})
	eventually(t, f.tt, "the profile to load", func() bool {
		return f.sh.profile.Peek().fullName == "Diamond"
	})

	d := openConnectionDrawer(t, f.tt, statusCloudLabel)
	bar := titleBarBounds(t, f.tt)
	if d.Bounds.X != 0 || d.Bounds.Y != 0 || d.Bounds.W != bar.W || d.Bounds.H != 800 {
		t.Errorf("Connection drawer at %+v, want the whole window 0,0,%v,800", d.Bounds, bar.W)
	}

	// The heading is LobeMessage's typewriter: a prefix of the sentence at
	// first, the whole sentence once its 64 ms a grapheme have run.
	if got := connectionTitle(f.tt); got == connectionSelfhostTitle || !strings.HasPrefix(connectionSelfhostTitle, got) {
		t.Errorf("typewriter heading shows %q right after opening, want a prefix of %q", got, connectionSelfhostTitle)
	}
	f.tt.Advance(2 * time.Second)
	if got := connectionTitle(f.tt); got != connectionSelfhostTitle {
		t.Errorf("typewriter heading = %q after 2s, want %q", got, connectionSelfhostTitle)
	}

	// The drawer's copy and content.
	for _, want := range []string{
		"LobeHub",
		connectionSelfhostTitle,
		connectionSyncPrefix + f.stub.URL() + ".",
		"Diamond",
		connectionSignOutLabel,
		connectionDoneLabel,
	} {
		if !f.tt.HasExactText(want) {
			t.Errorf("Connection drawer missing %q; texts %q", want, f.tt.Texts())
		}
	}
	if f.tt.HasExactText(connectionSignInTitles[0]) {
		t.Errorf("sign-in copy shown while signed in; texts %q", f.tt.Texts())
	}

	// The close X is 32 DIPs square, 46 down and 6 in from the right edge.
	closeBtn, ok := f.tt.AccessByRole(ui.RoleButton, connectionCloseLabel)
	if !ok {
		t.Fatalf("Connection drawer close button missing; texts %q", f.tt.Texts())
	}
	if closeBtn.Bounds.W != 32 || closeBtn.Bounds.H != 32 {
		t.Errorf("close button is %vx%v, want 32x32", closeBtn.Bounds.W, closeBtn.Bounds.H)
	}
	if closeBtn.Bounds.X != bar.W-6-32 || closeBtn.Bounds.Y != 46 {
		t.Errorf("close button at (%v, %v), want (%v, 46)", closeBtn.Bounds.X, closeBtn.Bounds.Y, bar.W-6-32)
	}

	// The account card ends with the ThemeButton: 28.8 DIPs square, at the
	// 560 DIP panel's end less its 12 DIP padding.
	theme, ok := f.tt.AccessByRole(ui.RoleButton, themeMenuLabel)
	if !ok {
		t.Fatalf("ThemeButton missing; texts %q", f.tt.Texts())
	}
	if math.Abs(float64(theme.Bounds.W-28.8)) > 0.01 || math.Abs(float64(theme.Bounds.H-28.8)) > 0.01 {
		t.Errorf("ThemeButton is %vx%v, want 28.8x28.8", theme.Bounds.W, theme.Bounds.H)
	}
	panelX := connectionContentX(f.tt)
	if theme.Bounds.X != panelX+560-12-28.8 {
		t.Errorf("ThemeButton at x=%v, want %v", theme.Bounds.X, panelX+560-12-28.8)
	}

	// The drawer does not change the screen: Home is still the section.
	if got := selectedItems(f.tt); !slices.Equal(got, []string{"Home"}) {
		t.Errorf("sidebar selection with the drawer open = %q, want [Home]", got)
	}

	// Done dismisses it.
	if err := f.tt.Click(connectionDoneLabel); err != nil {
		t.Fatalf("click Done: %v", err)
	}
	f.tt.Frame()
	if _, ok := connectionDialog(f.tt); ok {
		t.Errorf("Connection drawer still shown after Done; texts %q", f.tt.Texts())
	}

	// Escape dismisses it.
	openConnectionDrawer(t, f.tt, statusCloudLabel)
	f.tt.Key(0, ui.KeyEscape)
	f.tt.Frame()
	if _, ok := connectionDialog(f.tt); ok {
		t.Errorf("Connection drawer still shown after Escape; texts %q", f.tt.Texts())
	}

	// The close X dismisses it.
	openConnectionDrawer(t, f.tt, statusCloudLabel)
	if err := f.tt.Click(connectionCloseLabel); err != nil {
		t.Fatalf("click the drawer's close X: %v", err)
	}
	f.tt.Frame()
	if _, ok := connectionDialog(f.tt); ok {
		t.Errorf("Connection drawer still shown after its close X; texts %q", f.tt.Texts())
	}

	// Sign out signs out and closes the drawer, as LobeHub's does, forgetting
	// the drawer's state: the self-hosted field and its text.
	openConnectionDrawer(t, f.tt, statusCloudLabel)
	f.tt.Advance(2 * time.Second)
	if err := f.tt.Click(connectionSignOutLabel); err != nil {
		t.Fatalf("click Sign out: %v", err)
	}
	eventually(t, f.tt, "the signed-out status icon", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, statusLocalLabel)
		return ok
	})
	f.tt.Frame()
	if _, ok := connectionDialog(f.tt); ok {
		t.Errorf("Connection drawer still shown after Sign out; texts %q", f.tt.Texts())
	}
	if f.sh.connectionSignInMethod.Peek() != "" || f.sh.connectionSignInError.Peek() != "" ||
		f.sh.connectionShowEndpoint.Peek() || f.sh.connectionEndpoint.Peek() != "" {
		t.Errorf("drawer state kept after Sign out: method=%q error=%q endpoint=%v %q",
			f.sh.connectionSignInMethod.Peek(), f.sh.connectionSignInError.Peek(),
			f.sh.connectionShowEndpoint.Peek(), f.sh.connectionEndpoint.Peek())
	}
	if f.sh.authPhase() != auth.SignedOut {
		t.Errorf("phase after Sign out = %q, want signed out", f.sh.authPhase())
	}

	// Reopened signed out, the drawer shows the sign-in view and its heading
	// types the first of LobeMessage's three sentences.
	openConnectionDrawer(t, f.tt, statusLocalLabel)
	f.tt.Advance(2 * time.Second)
	if got := connectionTitle(f.tt); got != connectionSignInTitles[0] {
		t.Errorf("signed-out heading = %q after 2s, want %q", got, connectionSignInTitles[0])
	}
	if !f.tt.HasExactText(connectionCloudButton) {
		t.Errorf("Sign in to LobeHub Cloud missing; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.Find(connectionEndpointLabel); ok {
		t.Errorf("the server URL field shows again after Sign out; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellConnectionTypewriter checks LobeMessage's TypewriterEffect in the
// signed-out drawer: the three screen5 title sentences type a grapheme
// every 64 ms, hold 16 s, delete a grapheme every 32 ms, rest a second on
// the emptied line and go on to the next sentence, cycling; the LoadingDots
// pulse cursor shows while the text types and hides on the complete
// sentence.
func TestShellConnectionTypewriter(t *testing.T) {
	tt := newTester(t)
	clickChromeButton(t, tt, statusLocalLabel)
	tt.Frame()

	// At once: nothing typed, the cursor shows at the heading's start.
	x, rowY, ok := connectionTitleRowBounds(tt)
	if !ok {
		t.Fatalf("drawer heading missing; texts %q", tt.Texts())
	}
	cursorBand := ui.Rect{X: x, Y: rowY, W: 560, H: 40}
	if got := connectionTitle(tt); got != "" {
		t.Errorf("heading shows %q before its first grapheme", got)
	}
	if !hasAccentPixel(tt.Image(), cursorBand) {
		t.Errorf("the pulse cursor is not drawn while the heading is empty")
	}

	// The whole first sentence, its graphemes at 64 ms each: nothing
	// halfway through, the whole sentence once its typing time has run.
	tt.Advance(time.Second)
	if got := connectionTitle(tt); got == "" || got == connectionSignInTitles[0] || !strings.HasPrefix(connectionSignInTitles[0], got) {
		t.Errorf("heading halfway through typing = %q, want a proper prefix of %q", got, connectionSignInTitles[0])
	}
	tt.Advance(1100 * time.Millisecond)
	if got := connectionTitle(tt); got != connectionSignInTitles[0] {
		t.Errorf("heading after typing = %q, want %q", got, connectionSignInTitles[0])
	}
	// Complete sentence: the cursor hides.
	if hasAccentPixel(tt.Image(), cursorBand) {
		t.Errorf("the pulse cursor still shows on the complete sentence")
	}

	// The sentence holds 16 s: still complete and cursorless 15.6 s on.
	tt.Advance(15 * time.Second)
	tt.Advance(600 * time.Millisecond)
	if got := connectionTitle(tt); got != connectionSignInTitles[0] {
		t.Errorf("heading during the 16 s hold = %q, want %q", got, connectionSignInTitles[0])
	}
	if hasAccentPixel(tt.Image(), cursorBand) {
		t.Errorf("the pulse cursor shows during the hold")
	}

	// Then a grapheme deleted every 32 ms; the cursor shows again.
	tt.Advance(400 * time.Millisecond)
	deleting := connectionTitle(tt)
	if deleting == "" || deleting == connectionSignInTitles[0] || !strings.HasPrefix(connectionSignInTitles[0], deleting) {
		t.Errorf("heading while deleting = %q, want a proper prefix of %q", deleting, connectionSignInTitles[0])
	}
	if !hasAccentPixel(tt.Image(), cursorBand) {
		t.Errorf("the pulse cursor does not show while deleting")
	}

	// Emptied, a second on the blank line, then the second sentence types.
	tt.Advance(1200 * time.Millisecond)
	if got := connectionTitle(tt); got != "" {
		t.Errorf("heading after the sentence is deleted = %q, want empty", got)
	}
	tt.Advance(time.Second)
	if got := connectionTitle(tt); got == "" || !strings.HasPrefix(connectionSignInTitles[1], got) {
		t.Errorf("heading on the way to the second sentence = %q, want a prefix of %q", got, connectionSignInTitles[1])
	}
	tt.Advance(3 * time.Second)
	if got := connectionTitle(tt); got != connectionSignInTitles[1] {
		t.Errorf("second sentence = %q, want %q", got, connectionSignInTitles[1])
	}

	// And the third.
	tt.Advance(20 * time.Second)
	if got := connectionTitle(tt); got != connectionSignInTitles[2] {
		t.Errorf("third sentence = %q, want %q", got, connectionSignInTitles[2])
	}

	// The cycle wraps back to the first.
	tt.Advance(20 * time.Second)
	if got := connectionTitle(tt); got != connectionSignInTitles[0] {
		t.Errorf("wrapped sentence = %q, want %q", got, connectionSignInTitles[0])
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellConnectionThemeButton checks the account card's ThemeButton: the
// Automatic / Light / Dark menu opens to its right, a pick sets the theme
// choice, tells the app's appearance, saves appearance.json, and a shell
// started on the same user data directory applies it again.
func TestShellConnectionThemeButton(t *testing.T) {
	dir := t.TempDir()
	f := newSessionFixtureIn(t, dir, func(s *sessiontest.Server) {
		s.SetUser(sessiontest.User{FullName: "Diamond"})
	})
	var applied []string
	f.sh.themeApply = func(mode string) { applied = append(applied, mode) }
	eventually(t, f.tt, "the cloud sync status icon", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, statusCloudLabel)
		return ok
	})
	openConnectionDrawer(t, f.tt, statusCloudLabel)
	f.tt.Advance(2 * time.Second)

	if err := f.tt.Click(themeMenuLabel); err != nil {
		t.Fatalf("click the ThemeButton: %v", err)
	}
	f.tt.Frame()
	for _, want := range []string{themeAutoLabel, themeLightLabel, themeDarkLabel} {
		item, ok := f.tt.AccessByRole(ui.RoleMenuItem, want)
		if !ok {
			t.Fatalf("theme menu item %q missing; texts %q", want, f.tt.Texts())
		}
		if item.Bounds.H != 32 {
			t.Errorf("theme menu item %q is %v high, want 32", want, item.Bounds.H)
		}
	}

	if err := f.tt.Click(themeLightLabel); err != nil {
		t.Fatalf("pick Light: %v", err)
	}
	f.tt.Frame()
	if got := f.sh.themeMode.Peek(); got != themeModeLight {
		t.Errorf("themeMode = %q after picking Light, want %q", got, themeModeLight)
	}
	if !slices.Equal(applied, []string{themeModeLight}) {
		t.Errorf("applied themes = %q, want [light]", applied)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleMenuItem, themeDarkLabel); ok {
		t.Errorf("theme menu still open after a pick")
	}
	data, err := os.ReadFile(f.sh.themePath)
	if err != nil {
		t.Fatalf("appearance.json: %v", err)
	}
	var saved appearanceFile
	if err := json.Unmarshal(data, &saved); err != nil || saved.Theme != themeModeLight {
		t.Errorf("appearance.json = %q (%v), want theme light", data, err)
	}

	// Picking Dark saves it too.
	if err := f.tt.Click(themeMenuLabel); err != nil {
		t.Fatalf("reopen the ThemeButton menu: %v", err)
	}
	f.tt.Frame()
	if err := f.tt.Click(themeDarkLabel); err != nil {
		t.Fatalf("pick Dark: %v", err)
	}
	f.tt.Frame()
	if got := f.sh.themeMode.Peek(); got != themeModeDark {
		t.Errorf("themeMode = %q after picking Dark, want %q", got, themeModeDark)
	}

	// A shell on the same user data directory starts in the saved theme and
	// gives it to the app's appearance.
	savedShell := NewWithSession(f.svc, nil)
	if got := savedShell.themeMode.Peek(); got != themeModeDark {
		t.Errorf("a shell on the same user data directory starts in %q, want %q", got, themeModeDark)
	}
	var started []string
	savedShell.themeApply = func(mode string) { started = append(started, mode) }
	savedShell.ApplyTheme()
	if !slices.Equal(started, []string{themeModeDark}) {
		t.Errorf("ApplyTheme applied %q, want [dark]", started)
	}

	// Signed out, the drawer has no ThemeButton: the card is not there.
	tt := newTester(t)
	openConnectionDrawer(t, tt, statusLocalLabel)
	if _, ok := tt.AccessByRole(ui.RoleButton, themeMenuLabel); ok {
		t.Errorf("ThemeButton shown in the signed-out drawer")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellConnectionDrawerSignedOut checks the Connection drawer signed
// out: LobeMessage's sign-in copy and LoginStep's methods — Sign in to
// LobeHub Cloud and the ghost self-hosted method, swapped for the OR
// divider, the server URL field and Connect to server, disabled until a URL
// is typed.
func TestShellConnectionDrawerSignedOut(t *testing.T) {
	tt := newTester(t)

	d := openConnectionDrawer(t, tt, statusLocalLabel)
	if d.Bounds.W != 1280 || d.Bounds.H != 800 {
		t.Errorf("Connection drawer at %+v, want the whole window", d.Bounds)
	}
	tt.Advance(2 * time.Second)
	for _, want := range []string{
		"LobeHub",
		connectionSignInTitles[0],
		connectionSignInDesc,
		connectionCloudButton,
		connectionSelfhostToggle,
	} {
		if !tt.HasExactText(want) {
			t.Errorf("Connection drawer missing %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasExactText(connectionSelfhostTitle) || tt.HasExactText(connectionSignOutLabel) {
		t.Errorf("signed-in copy shown while signed out; texts %q", tt.Texts())
	}
	if _, ok := tt.Find(connectionEndpointLabel); ok {
		t.Errorf("the server URL field shows before the self-hosted method is chosen; texts %q", tt.Texts())
	}

	// The ghost self-hosted method is replaced by the OR divider, the URL
	// field and Connect to server, disabled until a URL is typed.
	if err := tt.Click(connectionSelfhostToggle); err != nil {
		t.Fatalf("click %q: %v", connectionSelfhostToggle, err)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, connectionSelfhostToggle); ok {
		t.Errorf("the self-hosted method's button still shows after revealing the field")
	}
	if !tt.HasExactText(connectionOrLabel) {
		t.Errorf("OR divider missing; texts %q", tt.Texts())
	}
	if _, ok := tt.Find(connectionEndpointLabel); !ok {
		t.Fatalf("server URL field missing; texts %q", tt.Texts())
	}
	connect := chromeDrawerButton(t, tt, connectionConnectButton)
	if !connect.Disabled {
		t.Errorf("Connect to server enabled with an empty field")
	}
	if err := tt.Click(connectionEndpointLabel); err != nil {
		t.Fatalf("focus the server URL field: %v", err)
	}
	tt.Type("https://lobehub.test")
	tt.Frame()
	if got := chromeDrawerButton(t, tt, connectionConnectButton); got.Disabled {
		t.Errorf("Connect to server still disabled with a URL typed")
	}

	// Escape closes it, and reopening does not show the revealed field.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if _, ok := connectionDialog(tt); ok {
		t.Errorf("Connection drawer still shown after Escape; texts %q", tt.Texts())
	}
	openConnectionDrawer(t, tt, statusLocalLabel)
	if _, ok := tt.Find(connectionEndpointLabel); ok {
		t.Errorf("the server URL field shows again on reopening; texts %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// chromeDrawerButton returns the button named name inside the Connection
// drawer.
func chromeDrawerButton(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	b, ok := tt.AccessByRole(ui.RoleButton, name)
	if !ok {
		t.Fatalf("no button %q in the Connection drawer; texts %q", name, tt.Texts())
	}
	return b
}

// startSelfhostConnect opens the drawer's self-hosted method against the
// auth fixture's server: the URL typed and Connect to server clicked.
func startSelfhostConnect(t *testing.T, f *authFixture, url string) {
	t.Helper()
	openConnectionDrawer(t, f.tt, statusLocalLabel)
	if err := f.tt.Click(connectionSelfhostToggle); err != nil {
		t.Fatalf("click the self-hosted method: %v", err)
	}
	f.tt.Frame()
	if err := f.tt.Click(connectionEndpointLabel); err != nil {
		t.Fatalf("focus the server URL field: %v", err)
	}
	f.tt.Type(url)
	f.tt.Frame()
	if err := f.tt.Click(connectionConnectButton); err != nil {
		t.Fatalf("click Connect to server: %v", err)
	}
	f.tt.Frame()
}

// TestShellConnectionDrawerSignIn drives a sign-in from the drawer's
// self-hosted method: the URL typed, Connect to server, the loading slot —
// disabled "Connecting...", "Waiting for authorization...", the remaining
// countdown ticking down, Cancel — then Verifying credentials... while the
// token is held, and the signed-in account view in the same drawer.
func TestShellConnectionDrawerSignIn(t *testing.T) {
	f := newAuthFixture(t)
	f.stub.HoldToken()
	startSelfhostConnect(t, f, f.stub.URL())

	// Loading: the disabled Connecting... button, the phase, Remaining: 120s
	// and Cancel.
	connecting := chromeDrawerButton(t, f.tt, connectionConnecting)
	if !connecting.Disabled {
		t.Errorf("Connecting... is not disabled")
	}
	if connecting.Bounds.H != 40 {
		t.Errorf("Connecting... is %v high, want 40", connecting.Bounds.H)
	}
	if !f.tt.HasExactText(connectionPhaseWaiting) {
		t.Errorf("waiting phase text missing; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Remaining: 120s") {
		t.Errorf("countdown missing; texts %q", f.tt.Texts())
	}
	cancel := chromeDrawerButton(t, f.tt, connectionCancelLabel)
	if cancel.Bounds.H != 24 {
		t.Errorf("Cancel is %v high, want 24", cancel.Bounds.H)
	}
	if cloud := chromeDrawerButton(t, f.tt, connectionCloudButton); cloud.Disabled {
		t.Errorf("the cloud sign-in button is disabled while a self-hosted sign-in runs")
	}
	if _, ok := f.tt.Find(connectionEndpointLabel); ok {
		t.Errorf("the server URL field still shows while connecting")
	}

	// The countdown ticks a second at a time.
	f.tt.Advance(3 * time.Second)
	if !f.tt.HasExactText("Remaining: 117s") {
		t.Errorf("countdown after 3s missing; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Remaining: 120s") {
		t.Errorf("countdown did not tick")
	}

	// The browser handoff answers: Verifying credentials..., the countdown
	// still running.
	eventually(t, f.tt, "handoff polling", func() bool { return f.stub.HandoffCalls() >= 1 })
	f.stub.Ready(true)
	eventually(t, f.tt, "the verifying phase", func() bool {
		return f.tt.HasExactText(connectionPhaseVerifying)
	})
	if f.shell.authPhase() != auth.Verifying {
		t.Errorf("phase = %q, want verifying", f.shell.authPhase())
	}

	// The token arrives: the same drawer shows the signed-in account view.
	f.stub.ReleaseToken()
	eventually(t, f.tt, "the signed-in account view", func() bool {
		return f.shell.authPhase() == auth.SignedIn
	})
	f.tt.Advance(2 * time.Second)
	if _, ok := connectionDialog(f.tt); !ok {
		t.Errorf("Connection drawer closed on sign in; texts %q", f.tt.Texts())
	}
	for _, want := range []string{
		connectionSelfhostTitle,
		connectionSyncPrefix + f.stub.URL() + ".",
		connectionSignOutLabel,
		connectionDoneLabel,
	} {
		if !f.tt.HasExactText(want) {
			t.Errorf("signed-in drawer missing %q; texts %q", want, f.tt.Texts())
		}
	}
	if f.tt.HasExactText(connectionPhaseWaiting) || f.tt.HasExactText("Remaining: 120s") {
		t.Errorf("loading slot shown after sign in; texts %q", f.tt.Texts())
	}
	if f.shell.signInRemaining.Peek() != 0 {
		t.Errorf("countdown still runs after sign in: %d", f.shell.signInRemaining.Peek())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellConnectionDrawerCancel checks LoginStep's Cancel in the loading
// slot: the sign-in stops, the countdown goes, and the self-hosted form
// shows again with the server URL kept.
func TestShellConnectionDrawerCancel(t *testing.T) {
	f := newAuthFixture(t)
	startSelfhostConnect(t, f, f.stub.URL())
	f.tt.Advance(3 * time.Second)

	if err := f.tt.Click(connectionCancelLabel); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	eventually(t, f.tt, "the self-hosted form again", func() bool {
		return f.tt.HasExactText(connectionConnectButton)
	})
	if f.shell.authPhase() != auth.SignedOut {
		t.Errorf("phase after Cancel = %q, want signed out", f.shell.authPhase())
	}
	if f.shell.signInRemaining.Peek() != 0 {
		t.Errorf("countdown still shows after Cancel: %d", f.shell.signInRemaining.Peek())
	}
	if f.tt.HasExactText(connectionPhaseWaiting) || f.tt.HasText("Remaining:") {
		t.Errorf("loading slot still shows after Cancel; texts %q", f.tt.Texts())
	}
	field, ok := f.tt.AccessByRole(ui.RoleTextField, connectionEndpointLabel)
	if !ok || field.Value != f.stub.URL() {
		t.Errorf("server URL field after Cancel = %+v, want %q kept", field, f.stub.URL())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellConnectionDrawerSignInError checks LoginStep's failure state: a
// failed sign-in shows the Alert — "Authorization failed" over the failure's
// message — and Try again, which clears the failure and returns to the
// self-hosted form with its URL kept.
func TestShellConnectionDrawerSignInError(t *testing.T) {
	f := newAuthFixture(t)
	f.stub.FailToken(400, "invalid_grant", "the code expired")
	f.stub.Ready(true)
	startSelfhostConnect(t, f, f.stub.URL())

	eventually(t, f.tt, "the failure Alert", func() bool {
		return f.tt.HasExactText(connectionFailedTitle)
	})
	alert, ok := f.tt.AccessByRole(ui.RoleAlert, "")
	if !ok {
		for _, a := range f.tt.AccessAll() {
			if a.Role == ui.RoleAlert {
				alert, ok = a, true
				break
			}
		}
	}
	if !ok {
		t.Errorf("no alert role for the failed sign-in; texts %q", f.tt.Texts())
	} else if alert.Bounds.W != 560 || alert.Bounds.H != 64 {
		t.Errorf("failure Alert at %+v, want 560x64", alert.Bounds)
	}
	if !f.tt.HasText("the code expired") && !f.tt.HasText("Sign-in failed") {
		t.Errorf("failure message missing; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText(connectionPhaseWaiting) || f.tt.HasText("Remaining:") {
		t.Errorf("loading slot still shows after the failure; texts %q", f.tt.Texts())
	}
	tryAgain := chromeDrawerButton(t, f.tt, connectionTryAgain)
	if tryAgain.Bounds.H != 28 {
		t.Errorf("Try again is %v high, want 28", tryAgain.Bounds.H)
	}

	// Try again: the Alert clears and the self-hosted form shows again with
	// the URL kept.
	if err := f.tt.Click(connectionTryAgain); err != nil {
		t.Fatalf("click Try again: %v", err)
	}
	f.tt.Frame()
	if f.tt.HasExactText(connectionFailedTitle) {
		t.Errorf("the failure Alert still shows after Try again; texts %q", f.tt.Texts())
	}
	field, ok := f.tt.AccessByRole(ui.RoleTextField, connectionEndpointLabel)
	if !ok || field.Value != f.stub.URL() {
		t.Errorf("server URL field after Try again = %+v, want %q kept", field, f.stub.URL())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, connectionConnectButton); !ok {
		t.Errorf("Connect to server missing after Try again; texts %q", f.tt.Texts())
	}
	if f.shell.connectionFailure() != "" {
		t.Errorf("failure kept after Try again: %q", f.shell.connectionFailure())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellConnectionFailureText checks LoginStep's failure message: the
// timeout line for a timeout, the failure's own message otherwise, and its
// default line when there is none.
func TestShellConnectionFailureText(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", connectionFailedDesc},
		{"Sign-in timed out. Try again.", connectionTimedOut},
		{"Sign-in failed: request timeout", connectionTimedOut},
		{"Sign-in failed: bad state", "Sign-in failed: bad state"},
	} {
		if got := connectionFailureText(tc.in); got != tc.want {
			t.Errorf("connectionFailureText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
