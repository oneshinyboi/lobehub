package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// popups returns every popup open now, in the order assistive technology
// reads them.
func popups(tt *ui.Tester) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RolePopup {
			out = append(out, a)
		}
	}
	return out
}

// TestShellChatPlusAttachmentsSubmenu checks the Plus menu's attachments
// group: the Attachments row opens its submenu beside the menu with the
// existing Upload file or image item, the submenu closes from its row again,
// opening the Vault submenu closes it, and choosing an item of the menu —
// Goal here — closes the menu and its submenu together.
func TestShellChatPlusAttachmentsSubmenu(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	openPlusMenu(t, f)
	main, ok := f.tt.AccessByRole(ui.RolePopup, "")
	if !ok {
		t.Fatalf("Plus menu popup missing; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel); ok {
		t.Errorf("Upload item shown before the Attachments submenu opens; texts %q", f.tt.Texts())
	}

	// The Attachments row opens its submenu beside the menu.
	if err := f.tt.Click(attachmentsActionLabel); err != nil {
		t.Fatalf("click %q: %v", attachmentsActionLabel, err)
	}
	f.tt.Frame()
	upload, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel)
	if !ok {
		t.Fatalf("Upload item %q missing in the Attachments submenu; texts %q", uploadActionLabel, f.tt.Texts())
	}
	pops := popups(f.tt)
	if len(pops) != 2 {
		t.Fatalf("popups with the Attachments submenu open = %d, want 2 (the menu and its submenu); %+v", len(pops), pops)
	}
	main, sub := pops[0], pops[1]
	if upload.ParentID != sub.ID {
		t.Errorf("Upload item parent = %d, want the Attachments submenu %d", upload.ParentID, sub.ID)
	}
	if sub.Bounds.X < main.Bounds.X+main.Bounds.W-1 {
		t.Errorf("Attachments submenu at x=%.1f is not beside the menu ending at x=%.1f",
			sub.Bounds.X, main.Bounds.X+main.Bounds.W)
	}

	// Clicking the Attachments row again closes its submenu.
	if err := f.tt.Click(attachmentsActionLabel); err != nil {
		t.Fatalf("click %q again: %v", attachmentsActionLabel, err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel); ok {
		t.Errorf("Attachments submenu still open after clicking its row again; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, attachmentsActionLabel); !ok {
		t.Errorf("Plus menu closed with its submenu; texts %q", f.tt.Texts())
	}

	// Opening the Vault submenu closes the Attachments submenu.
	if err := f.tt.Click(attachmentsActionLabel); err != nil {
		t.Fatalf("click %q again: %v", attachmentsActionLabel, err)
	}
	f.tt.Frame()
	if err := f.tt.Click(vaultActionLabel); err != nil {
		t.Fatalf("click %q: %v", vaultActionLabel, err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the Vault submenu", func() bool {
		return f.tt.HasExactText(vaultEmptyLabel) || f.tt.HasExactText(vaultLoadingLabel)
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel); ok {
		t.Errorf("Attachments submenu still open with the Vault submenu open; texts %q", f.tt.Texts())
	}

	// Choosing Goal closes the menu and the Vault submenu together, and puts
	// /goal at the head of the message as before.
	if err := f.tt.Click(goalActionLabel); err != nil {
		t.Fatalf("click %q: %v", goalActionLabel, err)
	}
	f.tt.Frame()
	if got := popups(f.tt); len(got) != 0 {
		t.Errorf("popups still shown after choosing Goal = %d, want 0; %+v", len(got), got)
	}
	if got := composerValue(t, f); got != goalMarker {
		t.Errorf("Message after choosing Goal = %q, want %q", got, goalMarker)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPlusToolsSkillsParamsOpenWorkingPanel checks the Plus menu's
// Tools, Skills and Advanced parameters rows: each closes the menu and opens
// the right-hand working panel beside the conversation, the native hand-off
// of LobeHub's openWorkingSidebar for its tools, skills and params tabs.
func TestShellChatPlusToolsSkillsParamsOpenWorkingPanel(t *testing.T) {
	for _, label := range []string{toolsActionLabel, skillsActionLabel, paramsActionLabel} {
		t.Run(label, func(t *testing.T) {
			f := savedTopicFixture(t, nil)
			openSavedTopic(t, f)
			if _, ok := f.tt.AccessByRole(ui.RoleRegion, "Overview"); ok {
				t.Fatalf("working panel shown before %q is chosen", label)
			}

			openPlusMenu(t, f)
			if err := f.tt.Click(label); err != nil {
				t.Fatalf("click %q: %v", label, err)
			}
			f.tt.Frame()
			if _, ok := f.tt.AccessByRole(ui.RoleButton, label); ok {
				t.Errorf("Plus menu still open after choosing %q; texts %q", label, f.tt.Texts())
			}
			if _, ok := f.tt.AccessByRole(ui.RoleRegion, "Overview"); !ok {
				t.Errorf("working panel missing after choosing %q; texts %q", label, f.tt.Texts())
			}
			if u := f.tt.Untracked(); len(u) > 0 {
				t.Errorf("signals read once, outside any binding, at %v", u)
			}
		})
	}
}

// vaultFixture returns a saved-conversation fixture whose account has the
// credentials set.
func vaultFixture(t *testing.T, creds ...sessiontest.Cred) *sessionFixture {
	t.Helper()
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.SetCreds(creds...)
	})
	openSavedTopic(t, f)
	return f
}

// openVault opens the Plus menu and its Vault submenu, waiting for the
// credentials request the submenu makes.
func openVault(t *testing.T, f *sessionFixture) {
	t.Helper()
	openPlusMenu(t, f)
	if err := f.tt.Click(vaultActionLabel); err != nil {
		t.Fatalf("click %q: %v", vaultActionLabel, err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the Vault submenu's credentials request", func() bool {
		return len(trpcRequestsFor(f.stub, "market.creds.listForContext")) >= 1
	})
}

// TestShellChatPlusVaultSubmenuCredentials checks the Vault submenu with
// credentials the signed-in account returns: market.creds.listForContext is
// asked once the submenu opens, each credential shows its name and the
// workspace or member that shares it, and picking a credential closes the
// menu and gives the Message field the focus.
func TestShellChatPlusVaultSubmenuCredentials(t *testing.T) {
	f := vaultFixture(t,
		sessiontest.Cred{Key: "openai-key", Name: "OpenAI Key"},
		sessiontest.Cred{Key: "gh-token", Name: "GitHub", OwnerType: "organization"},
		sessiontest.Cred{Key: "ms-cred", Name: "MS Graph", OwnerDisplayName: "Ada"},
	)

	openVault(t, f)
	eventually(t, f.tt, "the Vault submenu's credentials", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleListItem, "OpenAI Key")
		return ok
	})
	for _, want := range []string{"OpenAI Key", "GitHub", "MS Graph", vaultWorkspaceLabel, "Shared by Ada"} {
		if !f.tt.HasExactText(want) {
			t.Errorf("Vault submenu does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if _, ok := f.tt.AccessByRole(ui.RoleListItem, "GitHub"); !ok {
		t.Errorf("credential row %q missing; texts %q", "GitHub", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleListItem, "MS Graph"); !ok {
		t.Errorf("credential row %q missing; texts %q", "MS Graph", f.tt.Texts())
	}

	// Picking a credential closes the menu and focuses the Message field.
	if err := f.tt.Click("OpenAI Key"); err != nil {
		t.Fatalf("click the OpenAI Key credential: %v", err)
	}
	f.tt.Frame()
	if got := popups(f.tt); len(got) != 0 {
		t.Errorf("popups still shown after picking a credential = %d, want 0; %+v", len(got), got)
	}
	if !f.tt.Focused("Message") {
		t.Errorf("Message field does not have the focus after picking a credential; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPlusVaultSubmenuEmpty checks the Vault submenu when the
// account has no saved credentials: LobeHub's "No saved credentials yet" line
// shows in place of the list.
func TestShellChatPlusVaultSubmenuEmpty(t *testing.T) {
	f := vaultFixture(t)
	openVault(t, f)
	eventually(t, f.tt, "the Vault submenu's empty line", func() bool {
		return f.tt.HasExactText(vaultEmptyLabel)
	})
	if got := len(trpcRequestsFor(f.stub, "market.creds.listForContext")); got != 1 {
		t.Errorf("market.creds.listForContext requests = %d, want 1", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPlusVaultSubmenuLoading checks the Vault submenu while the
// account's credentials still load: LobeHub's "Loading…" line shows, and the
// credentials replace it once the answer arrives.
func TestShellChatPlusVaultSubmenuLoading(t *testing.T) {
	f := vaultFixture(t, sessiontest.Cred{Key: "k", Name: "Key"})
	f.stub.HoldCreds()
	t.Cleanup(f.stub.ReleaseCreds)
	openVault(t, f)
	eventually(t, f.tt, "the Vault submenu loading line", func() bool {
		return f.tt.HasExactText(vaultLoadingLabel)
	})
	if _, ok := f.tt.AccessByRole(ui.RoleListItem, "Key"); ok {
		t.Errorf("credential listed while the credentials still load; texts %q", f.tt.Texts())
	}

	f.stub.ReleaseCreds()
	eventually(t, f.tt, "the Vault submenu's credentials", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleListItem, "Key")
		return ok
	})
	if f.tt.HasExactText(vaultLoadingLabel) {
		t.Errorf("loading line still shown after the credentials arrived; texts %q", f.tt.Texts())
	}
}

// TestShellChatPlusVaultSubmenuRetry checks a failed credentials load in the
// Vault submenu: LobeHub's "Couldn’t load credentials. Retry" row shows, and
// choosing it asks the server again and lists the credentials it returns.
func TestShellChatPlusVaultSubmenuRetry(t *testing.T) {
	f := vaultFixture(t, sessiontest.Cred{Key: "k", Name: "Key"})
	f.stub.FailCreds(500, "boom")
	openVault(t, f)
	eventually(t, f.tt, "the Vault submenu's failed load row", func() bool {
		return f.tt.HasExactText(vaultLoadFailedLabel)
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, vaultLoadFailedLabel); !ok {
		t.Errorf("retry row %q missing; texts %q", vaultLoadFailedLabel, f.tt.Texts())
	}

	f.stub.FailCreds(0, "")
	if err := f.tt.Click(vaultLoadFailedLabel); err != nil {
		t.Fatalf("click the retry row: %v", err)
	}
	f.tt.Frame()
	eventually(t, f.tt, "the Vault submenu's credentials after the retry", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleListItem, "Key")
		return ok
	})
	if got := len(trpcRequestsFor(f.stub, "market.creds.listForContext")); got != 2 {
		t.Errorf("market.creds.listForContext requests = %d, want 2 (the first and the retry)", got)
	}
	if f.tt.HasExactText(vaultLoadFailedLabel) {
		t.Errorf("failed load row still shown after the retry succeeded; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
