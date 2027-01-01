package shell

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// newSettingsFixture returns a shell signed in to the test server with the
// given user, the Settings section open on its settings surface.
func newSettingsFixture(t *testing.T, user sessiontest.User) *sessionFixture {
	t.Helper()
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetUser(user)
	})
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	f.tt.Frame()
	return f
}

// settingsRowNames returns the names of the settings sidebar's rows — the
// tree items right of the shell's sidebar — in order.
func settingsRowNames(tt *ui.Tester) []string {
	var out []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTreeItem && a.UnclippedBounds.X >= SidebarWidth {
			out = append(out, a.Name)
		}
	}
	return out
}

// settingsRow returns the settings sidebar's row named name.
func settingsRow(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTreeItem, name)
	if !ok {
		t.Fatalf("settings row %q missing; texts %q", name, tt.Texts())
	}
	return info
}

// profileField returns the profile form field named name.
func profileField(t *testing.T, tt *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleTextField, name)
	if !ok {
		t.Fatalf("profile field %q missing; texts %q", name, tt.Texts())
	}
	return info
}

// fillProfileField replaces the text of the profile form field named name.
func fillProfileField(t *testing.T, tt *ui.Tester, name, text string) {
	t.Helper()
	info := profileField(t, tt, name)
	if info.Disabled {
		t.Fatalf("profile field %q is disabled", name)
	}
	if err := tt.Click(name); err != nil {
		t.Fatalf("focus %q: %v", name, err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(text)
}

// waitForProfile waits until the Profile page shows cond of the signed-in
// user's profile, failing after five seconds.
func waitForProfile(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	eventually(t, tt, what, cond)
}

// allSettingsRows are LobeHub's setting rows, in settings sidebar order.
var allSettingsRows = []string{
	"My account", "Appearance", "Conversation", "Hotkeys", "Notifications", "Memory",
	"Provider", "Service model", "Skills", "Tools", "Labels",
	"Devices", "Subscription accounts", "Environments & vault",
	"MCP servers", "Automations", "Webhooks",
	"Analytics", "Storage", "Trash", "API keys",
	"Proxy", "System tools", "Diagnostics & debugging", "OAuth apps", "Labs", "About",
}

// TestShellSettingsSidebarGroupsAndRows checks the signed-in Settings
// surface: the settings sidebar with its search field at the top, the
// category titles and LobeHub's setting rows, the Profile row active, and
// the Profile page as the content pane.
func TestShellSettingsSidebarGroupsAndRows(t *testing.T) {
	f := newSettingsFixture(t, sessiontest.User{Email: "diamond@example.com"})
	if _, ok := f.tt.AccessByRole(ui.RoleTree, "Settings"); !ok {
		t.Fatalf("settings sidebar missing; access %+v", f.tt.AccessAll())
	}
	search, ok := f.tt.AccessByRole(ui.RoleTextField, "Search settings")
	if !ok || search.Placeholder != settingsSearchPlaceholder {
		t.Errorf("settings search field = %+v (present %v), want placeholder %q", search, ok, settingsSearchPlaceholder)
	}
	for _, title := range []string{
		settingsGroupAccount, settingsGroupAgent, settingsGroupRuntime,
		settingsGroupConnection, settingsGroupData, settingsGroupSystem,
	} {
		if !f.tt.HasExactText(title) {
			t.Errorf("settings group title %q missing; texts %q", title, f.tt.Texts())
		}
	}
	if got := settingsRowNames(f.tt); !slices.Equal(got, allSettingsRows) {
		t.Errorf("settings sidebar rows = %q, want %q", got, allSettingsRows)
	}
	// The active row is the Profile row: it is selected, the others are not.
	profile := settingsRow(t, f.tt, "My account")
	if !profile.Selected {
		t.Errorf("My account row is not selected: %+v", profile)
	}
	for _, name := range allSettingsRows[1:] {
		if info := settingsRow(t, f.tt, name); info.Selected {
			t.Errorf("row %q is selected while the Profile tab shows: %+v", name, info)
		}
	}
	// The content pane shows the Profile tab: the "My account" heading and
	// the "Account" group card.
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "My account" {
		t.Errorf("headings = %q, want [My account]", hs)
	}
	if !f.tt.HasExactText("Account") {
		t.Errorf("Account group card title missing; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSettingsSwitchesTabs checks that clicking a setting row shows that
// tab's page and marks the row active: a tab without a page yet shows its
// heading alone, and the Profile tab returns to the Profile page.
func TestShellSettingsSwitchesTabs(t *testing.T) {
	f := newSettingsFixture(t, sessiontest.User{FullName: "Diamond", Email: "diamond@example.com"})
	eventually(t, f.tt, "the signed-in user's name in the settings sidebar", func() bool {
		return f.tt.HasExactText("Diamond")
	})
	if err := f.tt.Click("Appearance"); err != nil {
		t.Fatalf("click Appearance: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Appearance" {
		t.Errorf("headings after choosing Appearance = %q, want [Appearance]", hs)
	}
	if info := settingsRow(t, f.tt, "Appearance"); !info.Selected {
		t.Errorf("Appearance row is not selected after choosing it: %+v", info)
	}
	if info := settingsRow(t, f.tt, "Diamond"); info.Selected {
		t.Errorf("Profile row still selected after choosing Appearance: %+v", info)
	}
	if f.tt.HasExactText("Fullname") || f.tt.HasExactText("Email address") {
		t.Errorf("the Profile page is still shown under Appearance; texts %q", f.tt.Texts())
	}

	// The Profile row's avatar and name return to the Profile page.
	if err := f.tt.Click("Diamond"); err != nil {
		t.Fatalf("click the Profile row: %v", err)
	}
	f.tt.Frame()
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "My account" {
		t.Errorf("headings after choosing the Profile row = %q, want [My account]", hs)
	}
	for _, want := range []string{"Avatar", "Fullname", "Username", "Interests", "Email address"} {
		if !f.tt.HasExactText(want) {
			t.Errorf("Profile row %q missing after returning; texts %q", want, f.tt.Texts())
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSettingsSearchFiltersRows checks the settings sidebar's search
// field: typing filters the setting rows by their label, case-insensitively,
// a search matching nothing says so, and clearing restores every row.
func TestShellSettingsSearchFiltersRows(t *testing.T) {
	f := newSettingsFixture(t, sessiontest.User{FullName: "Diamond"})
	// The Profile row takes the user's name once the profile loaded.
	eventually(t, f.tt, "the profile row's name", func() bool {
		return f.tt.HasExactText("Diamond")
	})
	if err := f.tt.Click("Search settings"); err != nil {
		t.Fatalf("focus the settings search: %v", err)
	}
	f.tt.Type("MEMORY")
	f.tt.Frame()
	if got := settingsRowNames(f.tt); !slices.Equal(got, []string{"Memory"}) {
		t.Errorf("rows after searching MEMORY = %q, want [Memory]", got)
	}
	for _, hidden := range []string{settingsGroupAgent, settingsGroupRuntime, settingsGroupData, settingsGroupSystem} {
		if f.tt.HasExactText(hidden) {
			t.Errorf("group title %q kept by the search; texts %q", hidden, f.tt.Texts())
		}
	}

	if err := f.tt.Click("Search settings"); err != nil {
		t.Fatalf("focus the settings search again: %v", err)
	}
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Type("zzz")
	f.tt.Frame()
	if got := settingsRowNames(f.tt); len(got) != 0 {
		t.Errorf("rows after searching zzz = %q, want none", got)
	}
	if want := `No settings found for "zzz"`; !f.tt.HasExactText(want) {
		t.Errorf("no-match line %q missing; texts %q", want, f.tt.Texts())
	}

	// Clearing the field brings every row back.
	if err := f.tt.Click("Clear"); err != nil {
		t.Fatalf("clear the settings search: %v", err)
	}
	f.tt.Frame()
	wantAll := append([]string{"Diamond"}, allSettingsRows[1:]...)
	if got := settingsRowNames(f.tt); !slices.Equal(got, wantAll) {
		t.Errorf("rows after clearing = %q, want %q", got, wantAll)
	}
	if f.tt.HasExactText(`No settings found for "zzz"`) {
		t.Errorf("no-match line kept after clearing; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSettingsProfilePage checks the Profile page: the avatar, the
// signed-in user's full name and username in their fields, the interests (an
// area chip on, a custom tag chip, the Other fields chip) and the email
// address with its Update email action — all loaded from the server when
// Settings opens.
func TestShellSettingsProfilePage(t *testing.T) {
	f := newSettingsFixture(t, sessiontest.User{
		FullName:  "Diamond",
		Username:  "diamond",
		Email:     "diamond@example.com",
		Interests: []string{"coding", "Custom tag"},
	})
	waitForProfile(t, f.tt, "the profile values", func() bool {
		return f.tt.HasExactText("diamond@example.com") && f.tt.HasExactText("Custom tag")
	})
	for _, label := range []string{"Avatar", "Fullname", "Username", "Interests", "Email address"} {
		if !f.tt.HasExactText(label) {
			t.Errorf("Profile row %q missing; texts %q", label, f.tt.Texts())
		}
	}
	if got := profileField(t, f.tt, "Fullname").Value; got != "Diamond" {
		t.Errorf("Fullname field = %q, want Diamond", got)
	}
	if got := profileField(t, f.tt, "Username").Value; got != "diamond" {
		t.Errorf("Username field = %q, want diamond", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleImage, "Diamond"); !ok {
		t.Errorf("the avatar picture missing; access %+v", f.tt.AccessAll())
	}
	// The area chip for coding is on and the other areas are off; the custom
	// tag shows as a chip of its own.
	coding, ok := f.tt.AccessByRole(ui.RoleButton, "Programming & development")
	if !ok || !coding.Checked {
		t.Errorf("coding area chip = %+v (present %v), want checked", coding, ok)
	}
	design, ok := f.tt.AccessByRole(ui.RoleButton, "Design & creativity")
	if !ok || design.Checked {
		t.Errorf("design area chip = %+v (present %v), want unchecked", design, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Custom tag"); !ok {
		t.Errorf("custom interest chip missing; access %+v", f.tt.AccessAll())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Other fields"); !ok {
		t.Errorf("Other fields chip missing; access %+v", f.tt.AccessAll())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Update email"); !ok {
		t.Errorf("Update email action missing; access %+v", f.tt.AccessAll())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSettingsFullNameSave checks the Fullname row: a new full name is
// saved on Enter — and on leaving the field — with PATCH
// /api/v1/users/me/profile {fullName}, and the answer replaces the name the
// page and the sidebar show.
func TestShellSettingsFullNameSave(t *testing.T) {
	f := newSettingsFixture(t, sessiontest.User{FullName: "Diamond", Username: "diamond"})
	waitForProfile(t, f.tt, "the loaded full name", func() bool {
		return profileField(t, f.tt, "Fullname").Value == "Diamond"
	})
	fillProfileField(t, f.tt, "Fullname", "Ada Lovelace")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the full name save", func() bool { return len(f.stub.ProfileUpdates()) == 1 })
	updates := f.stub.ProfileUpdates()
	if updates[0].FullName == nil || *updates[0].FullName != "Ada Lovelace" {
		t.Errorf("profile update = %+v, want fullName Ada Lovelace", updates[0])
	}
	if updates[0].Username != nil {
		t.Errorf("profile update carried username %q, want only the full name", *updates[0].Username)
	}
	if got := updates[0].Authorization; got != "Bearer "+sessiontest.AccessToken {
		t.Errorf("profile update Authorization = %q, want the bearer token", got)
	}
	eventually(t, f.tt, "the saved full name", func() bool {
		return profileField(t, f.tt, "Fullname").Value == "Ada Lovelace" && f.tt.HasExactText("Ada Lovelace")
	})

	// Leaving the field saves it too: Tab moves the focus on.
	fillProfileField(t, f.tt, "Fullname", "Grace Hopper")
	f.tt.Key(0, ui.KeyTab)
	eventually(t, f.tt, "the full name save on leaving the field", func() bool {
		return len(f.stub.ProfileUpdates()) == 2
	})
	if got := f.stub.ProfileUpdates()[1].FullName; got == nil || *got != "Grace Hopper" {
		t.Errorf("second profile update = %+v, want fullName Grace Hopper", f.stub.ProfileUpdates()[1])
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSettingsUsernameSaveAndValidation checks the Username row: an
// invalid username shows LobeHub's rule error and sends nothing, a username
// over 64 characters shows the length error, a username another user holds
// shows the duplicate error, and a valid username is saved with PATCH
// /api/v1/users/me/profile {username}.
func TestShellSettingsUsernameSaveAndValidation(t *testing.T) {
	f := newSettingsFixture(t, sessiontest.User{FullName: "Diamond", Username: "diamond"})
	f.stub.SetTakenUsername("taken_name")
	waitForProfile(t, f.tt, "the loaded username", func() bool {
		return profileField(t, f.tt, "Username").Value == "diamond"
	})

	fillProfileField(t, f.tt, "Username", "bad name!")
	eventually(t, f.tt, "the username rule error", func() bool {
		return f.tt.HasExactText(profileUsernameRule)
	})
	f.tt.Key(0, ui.KeyEnter)
	f.tt.Frame()
	if got := len(f.stub.ProfileUpdates()); got != 0 {
		t.Fatalf("profile updates with an invalid username = %d, want none", got)
	}

	// A cleared field is required: saving it shows LobeHub's error and sends
	// nothing.
	fillProfileField(t, f.tt, "Username", "")
	f.tt.Key(0, ui.KeyEnter)
	f.tt.Frame()
	if !f.tt.HasExactText(profileUsernameRequired) {
		t.Errorf("username required error %q missing; texts %q", profileUsernameRequired, f.tt.Texts())
	}
	if got := len(f.stub.ProfileUpdates()); got != 0 {
		t.Fatalf("profile updates with an empty username = %d, want none", got)
	}

	fillProfileField(t, f.tt, "Username", strings.Repeat("a", 65))
	f.tt.Key(0, ui.KeyEnter)
	f.tt.Frame()
	if !f.tt.HasExactText(profileUsernameTooLong) {
		t.Errorf("username length error %q missing; texts %q", profileUsernameTooLong, f.tt.Texts())
	}
	if got := len(f.stub.ProfileUpdates()); got != 0 {
		t.Fatalf("profile updates with an over-long username = %d, want none", got)
	}

	fillProfileField(t, f.tt, "Username", "taken_name")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the taken username error", func() bool {
		return f.tt.HasExactText(profileUsernameDuplicate)
	})

	fillProfileField(t, f.tt, "Username", "ada_lovelace")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the username save", func() bool { return len(f.stub.ProfileUpdates()) == 2 })
	updates := f.stub.ProfileUpdates()
	if first := updates[0].Username; first == nil || *first != "taken_name" {
		t.Errorf("first profile update = %+v, want the refused username taken_name", updates[0])
	}
	update := updates[1]
	if update.Username == nil || *update.Username != "ada_lovelace" {
		t.Errorf("profile update = %+v, want username ada_lovelace", update)
	}
	eventually(t, f.tt, "the saved username", func() bool {
		return profileField(t, f.tt, "Username").Value == "ada_lovelace" &&
			!f.tt.HasExactText(profileUsernameDuplicate)
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSettingsInterestsChange checks the Interests row: clicking an
// area chip turns it on and saves the interests with user.updateInterests,
// the custom-interest field adds a tag when Enter is pressed, and clicking a
// tag removes it.
func TestShellSettingsInterestsChange(t *testing.T) {
	f := newSettingsFixture(t, sessiontest.User{
		FullName:  "Diamond",
		Email:     "diamond@example.com",
		Interests: []string{"coding"},
	})
	waitForProfile(t, f.tt, "the loaded interests", func() bool {
		chip, ok := f.tt.AccessByRole(ui.RoleButton, "Programming & development")
		return ok && chip.Checked
	})

	// Turning an area on saves the interest list.
	if err := f.tt.Click("Design & creativity"); err != nil {
		t.Fatalf("click Design & creativity: %v", err)
	}
	eventually(t, f.tt, "the interests save", func() bool {
		return len(interestsUpdates(f.stub)) == 1
	})
	if got, want := interestsUpdates(f.stub)[0], []string{"coding", "design"}; !slices.Equal(got, want) {
		t.Errorf("user.updateInterests = %q, want %q", got, want)
	}
	if chip, _ := f.tt.AccessByRole(ui.RoleButton, "Design & creativity"); !chip.Checked {
		t.Errorf("Design & creativity chip not checked after choosing it: %+v", chip)
	}

	// "Other fields" opens the custom-interest field; Enter saves the tag.
	if err := f.tt.Click("Other fields"); err != nil {
		t.Fatalf("click Other fields: %v", err)
	}
	field, ok := f.tt.AccessByRole(ui.RoleTextField, interestPlaceholder)
	if !ok {
		t.Fatalf("custom interest field missing; texts %q", f.tt.Texts())
	}
	if field.Placeholder != interestPlaceholder {
		t.Errorf("custom interest placeholder = %q, want %q", field.Placeholder, interestPlaceholder)
	}
	if err := f.tt.Click(interestPlaceholder); err != nil {
		t.Fatalf("focus the custom interest field: %v", err)
	}
	f.tt.Type("Robotics")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the custom interest save", func() bool {
		return len(interestsUpdates(f.stub)) == 2
	})
	if got, want := interestsUpdates(f.stub)[1], []string{"coding", "design", "Robotics"}; !slices.Equal(got, want) {
		t.Errorf("user.updateInterests = %q, want %q", got, want)
	}
	eventually(t, f.tt, "the custom interest chip", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Robotics")
		return ok
	})

	// Clicking the tag removes it again.
	if err := f.tt.Click("Robotics"); err != nil {
		t.Fatalf("click the Robotics tag: %v", err)
	}
	eventually(t, f.tt, "the interest removal", func() bool {
		return len(interestsUpdates(f.stub)) == 3
	})
	if got, want := interestsUpdates(f.stub)[2], []string{"coding", "design"}; !slices.Equal(got, want) {
		t.Errorf("user.updateInterests = %q, want %q", got, want)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSettingsEmailChange checks the Email row: Update email opens the
// change-email field with its Save and Cancel, Cancel closes it, an invalid
// address shows LobeHub's error, and a valid new address is posted to the
// server's change-email endpoint.
func TestShellSettingsEmailChange(t *testing.T) {
	f := newSettingsFixture(t, sessiontest.User{FullName: "Diamond", Email: "diamond@example.com"})
	waitForProfile(t, f.tt, "the email address", func() bool {
		return f.tt.HasExactText("diamond@example.com")
	})

	if err := f.tt.Click("Update email"); err != nil {
		t.Fatalf("click Update email: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, profileEmailPlaceholder); !ok {
		t.Fatalf("change-email field missing; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Save"); !ok {
		t.Errorf("Save button missing while changing the email; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Cancel"); err != nil {
		t.Fatalf("click Cancel: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, profileEmailPlaceholder); ok {
		t.Errorf("change-email field still shown after Cancel; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("diamond@example.com") {
		t.Errorf("email address gone after Cancel; texts %q", f.tt.Texts())
	}

	if err := f.tt.Click("Update email"); err != nil {
		t.Fatalf("click Update email again: %v", err)
	}
	f.tt.Frame()
	if err := f.tt.Click(profileEmailPlaceholder); err != nil {
		t.Fatalf("focus the change-email field: %v", err)
	}
	f.tt.Type("not-an-email")
	if err := f.tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}
	f.tt.Frame()
	if !f.tt.HasExactText(profileEmailInvalid) {
		t.Errorf("invalid-address error %q missing; texts %q", profileEmailInvalid, f.tt.Texts())
	}
	if got := len(f.stub.EmailChanges()); got != 0 {
		t.Fatalf("change-email requests with an invalid address = %d, want none", got)
	}

	if err := f.tt.Click(profileEmailPlaceholder); err != nil {
		t.Fatalf("focus the change-email field again: %v", err)
	}
	f.tt.Key(ui.Cmd, ui.KeyA)
	f.tt.Type("new@example.com")
	if err := f.tt.Click("Save"); err != nil {
		t.Fatalf("click Save with a valid address: %v", err)
	}
	eventually(t, f.tt, "the change-email request", func() bool {
		return len(f.stub.EmailChanges()) == 1
	})
	change := f.stub.EmailChanges()[0]
	if change.NewEmail != "new@example.com" || change.CallbackURL != "/settings/profile" {
		t.Errorf("change-email request = %+v, want new@example.com with /settings/profile", change)
	}
	if change.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("change-email Authorization = %q, want the bearer token", change.Authorization)
	}
	eventually(t, f.tt, "the verification notice", func() bool {
		return f.tt.HasExactText(profileEmailSuccess)
	})
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, profileEmailPlaceholder); ok {
		t.Errorf("change-email field still shown after saving; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellSettingsSignedOutKeepsAccountPanel checks that signed out the
// Settings section keeps today's account panel — the server URL and Sign in,
// with no Profile page — and that signing in there loads the profile and
// shows the settings sidebar with its Account group.
func TestShellSettingsSignedOutKeepsAccountPanel(t *testing.T) {
	f := newSignInFixture(t, func(s *sessiontest.Server) {
		s.SetUser(sessiontest.User{FullName: "Diamond", Username: "diamond", Email: "diamond@example.com"})
	})
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTree, "Settings"); ok {
		t.Errorf("settings sidebar shown while signed out; access %+v", f.tt.AccessAll())
	}
	if _, ok := f.tt.Find("Server URL"); !ok {
		t.Errorf("server URL field missing while signed out; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.Find("Sign in"); !ok {
		t.Errorf("Sign in button missing while signed out; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Fullname") || f.tt.HasExactText("Interests") {
		t.Errorf("the Profile page is shown while signed out; texts %q", f.tt.Texts())
	}

	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	eventually(t, f.tt, "the settings sidebar after signing in", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTree, "Settings")
		return ok
	})
	if !f.tt.HasExactText(settingsGroupAccount) || !f.tt.HasExactText(settingsGroupAgent) {
		t.Errorf("the settings groups missing after signing in; texts %q", f.tt.Texts())
	}
	waitForProfile(t, f.tt, "the profile loaded after signing in", func() bool {
		return f.tt.HasExactText("diamond@example.com") && f.tt.HasExactText("Fullname")
	})
	if got := profileField(t, f.tt, "Username").Value; got != "diamond" {
		t.Errorf("Username field after signing in = %q, want diamond", got)
	}
	if !f.tt.HasText("Signed in to " + f.stub.URL()) {
		t.Errorf("signed-in server line missing; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.Find("Sign out"); !ok {
		t.Errorf("Sign out button missing; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// interestsUpdates returns the interest lists the user.updateInterests
// mutation received, in order.
func interestsUpdates(stub *sessiontest.Server) [][]string {
	var out [][]string
	for _, r := range stub.TRPCRequests() {
		if r.Procedure != "user.updateInterests" {
			continue
		}
		var list []string
		if err := json.Unmarshal(r.Input, &list); err != nil {
			continue
		}
		out = append(out, list)
	}
	return out
}
