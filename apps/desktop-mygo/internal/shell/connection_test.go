package shell

import (
	"slices"
	"testing"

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
	d, _ := connectionDialog(tt)
	return d
}

// TestShellConnectionDrawerSignedIn checks the Connection drawer signed in,
// as LobeHub's status icon opens it: the full-window top drawer with the
// close X at its top right, the mascot and "Connected to your own server",
// the syncing line naming the server, the account card with the user's name
// and handle, and Sign out and Done. Done, the close X and Escape dismiss
// it; Sign out leaves it showing the sign-in view.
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
	if f.tt.HasExactText(connectionSignInTitle) {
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

	// Sign out leaves the drawer open on its sign-in view.
	openConnectionDrawer(t, f.tt, statusCloudLabel)
	if err := f.tt.Click(connectionSignOutLabel); err != nil {
		t.Fatalf("click Sign out: %v", err)
	}
	eventually(t, f.tt, "the sign-in view after Sign out", func() bool {
		return f.tt.HasExactText(connectionSignInTitle)
	})
	if _, ok := connectionDialog(f.tt); !ok {
		t.Errorf("Connection drawer closed on Sign out; texts %q", f.tt.Texts())
	}
	if f.sh.authPhase() != auth.SignedOut {
		t.Errorf("phase after Sign out = %q, want signed out", f.sh.authPhase())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellConnectionDrawerSignedOut checks the Connection drawer signed
// out: LobeHub's LoginStep sign-in copy — "Sign in to sync across devices",
// its description, "Sign in to LobeHub Cloud" and the ghost self-hosted
// method that reveals the server URL field and Connect to server.
func TestShellConnectionDrawerSignedOut(t *testing.T) {
	tt := newTester(t)

	d := openConnectionDrawer(t, tt, statusLocalLabel)
	if d.Bounds.W != 1280 || d.Bounds.H != 800 {
		t.Errorf("Connection drawer at %+v, want the whole window", d.Bounds)
	}
	for _, want := range []string{
		"LobeHub",
		connectionSignInTitle,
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

// TestShellConnectionDrawerSignIn drives a sign-in from the drawer's
// self-hosted method: the server URL typed, Connect to server, the waiting
// phase with Cancel, then the signed-in account view in the same drawer.
func TestShellConnectionDrawerSignIn(t *testing.T) {
	f := newAuthFixture(t)
	openConnectionDrawer(t, f.tt, statusLocalLabel)

	if err := f.tt.Click(connectionSelfhostToggle); err != nil {
		t.Fatalf("click the self-hosted method: %v", err)
	}
	f.tt.Frame()
	if err := f.tt.Click(connectionEndpointLabel); err != nil {
		t.Fatalf("focus the server URL field: %v", err)
	}
	f.tt.Type(f.stub.URL())
	f.tt.Frame()
	if err := f.tt.Click(connectionConnectButton); err != nil {
		t.Fatalf("click Connect to server: %v", err)
	}
	f.tt.Frame()

	// Waiting: the drawer says the browser opened, with Cancel.
	if !f.tt.HasText(connectionWaitingText) {
		t.Errorf("waiting phase text missing; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, connectionCancelLabel); !ok {
		t.Errorf("Cancel missing while waiting; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "handoff polling", func() bool { return f.stub.HandoffCalls() >= 1 })
	f.stub.Ready(true)

	// Signed in: the same drawer shows the account view.
	eventually(t, f.tt, "the signed-in account view", func() bool {
		return f.tt.HasExactText(connectionSelfhostTitle)
	})
	if _, ok := connectionDialog(f.tt); !ok {
		t.Errorf("Connection drawer closed on sign in; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText(connectionSyncPrefix + f.stub.URL() + ".") {
		t.Errorf("syncing line missing; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, connectionSignOutLabel); !ok {
		t.Errorf("Sign out missing; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
