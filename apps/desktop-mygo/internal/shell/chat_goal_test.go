package shell

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// chooseGoal opens the Plus menu and chooses its Goal item.
func chooseGoal(t *testing.T, f *sessionFixture) {
	t.Helper()
	openPlusMenu(t, f)
	if err := f.tt.Click(goalActionLabel); err != nil {
		t.Fatalf("click %q: %v", goalActionLabel, err)
	}
	f.tt.Frame()
}

// TestShellChatPlusGoalMenuItem checks the Plus menu's goal group: closed
// before the Plus button is clicked, then inside the menu LobeHub's full
// conversation menu in its order — Attachments, Tools, Skills, Vault, Goal,
// the Formatting tool switch and Advanced parameters — each item enabled, the
// three dividers between the groups (attachments | tools · skills · vault |
// goal | formatting · params) and the Goal item after the tools, skills and
// vault rows; and choosing Upload file or image from the Attachments submenu
// still opens the file picker.
func TestShellChatPlusGoalMenuItem(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	if _, ok := f.tt.AccessByRole(ui.RolePopup, ""); ok {
		t.Errorf("Plus menu shown before the Plus button is clicked")
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, goalActionLabel); ok {
		t.Errorf("Goal item shown before the Plus button is clicked; texts %q", f.tt.Texts())
	}

	openPlusMenu(t, f)
	popup, ok := f.tt.AccessByRole(ui.RolePopup, "")
	if !ok {
		t.Fatalf("Plus menu popup missing after clicking Plus; texts %q", f.tt.Texts())
	}
	byName := map[string]ui.AccessInfo{}
	for _, label := range []string{
		attachmentsActionLabel, toolsActionLabel, skillsActionLabel,
		vaultActionLabel, goalActionLabel, paramsActionLabel,
	} {
		item, ok := f.tt.AccessByRole(ui.RoleButton, label)
		if !ok {
			t.Fatalf("Plus menu item %q missing; texts %q", label, f.tt.Texts())
		}
		if item.Disabled {
			t.Errorf("Plus menu item %q is disabled: %+v", label, item)
		}
		if item.ParentID != popup.ID {
			t.Errorf("Plus menu item %q parent = %d, want the popup %d", label, item.ParentID, popup.ID)
		}
		byName[label] = item
	}
	typo, ok := f.tt.AccessByRole(ui.RoleSwitch, typoActionLabel)
	if !ok {
		t.Fatalf("Formatting tool row %q missing; texts %q", typoActionLabel, f.tt.Texts())
	}
	if typo.Disabled {
		t.Errorf("Formatting tool row is disabled: %+v", typo)
	}
	if typo.Checked {
		t.Errorf("Formatting tool row is checked before the toolbar is turned on: %+v", typo)
	}
	if typo.ParentID != popup.ID {
		t.Errorf("Formatting tool row parent = %d, want the popup %d", typo.ParentID, popup.ID)
	}

	// The menu items keep LobeHub's order, top to bottom: Attachments, Tools,
	// Skills, Vault, Goal, Formatting tool, Advanced parameters.
	order := []string{
		attachmentsActionLabel, toolsActionLabel, skillsActionLabel,
		vaultActionLabel, goalActionLabel, typoActionLabel, paramsActionLabel,
	}
	itemOf := map[string]ui.AccessInfo{typoActionLabel: typo}
	for label, item := range byName {
		itemOf[label] = item
	}
	for i := 1; i < len(order); i++ {
		above, below := itemOf[order[i-1]], itemOf[order[i]]
		if below.Bounds.Y < above.Bounds.Y {
			t.Errorf("Plus menu item %q at y=%.1f is not below %q at y=%.1f; want LobeHub's order",
				order[i], below.Bounds.Y, order[i-1], above.Bounds.Y)
		}
	}

	// Three dividers join the four groups: after Attachments, after Vault and
	// after Goal.
	var separators []ui.AccessInfo
	for _, a := range f.tt.AccessAll() {
		if a.ParentID == popup.ID && a.Role == ui.RoleSeparator {
			separators = append(separators, a)
		}
	}
	if len(separators) != 3 {
		t.Errorf("Plus menu separators = %d, want 3 dividers: after Attachments, after Vault and after Goal",
			len(separators))
	} else {
		slices.SortFunc(separators, func(a, b ui.AccessInfo) int {
			switch {
			case a.Bounds.Y < b.Bounds.Y:
				return -1
			case a.Bounds.Y > b.Bounds.Y:
				return 1
			}
			return 0
		})
		between := [][2]string{
			{attachmentsActionLabel, toolsActionLabel},
			{vaultActionLabel, goalActionLabel},
			{goalActionLabel, typoActionLabel},
		}
		for i, pair := range between {
			sep := separators[i]
			above, below := itemOf[pair[0]], itemOf[pair[1]]
			if sep.Bounds.Y < above.Bounds.Y+above.Bounds.H-1 {
				t.Errorf("divider %d at y=%.1f is not after %q ending at y=%.1f",
					i+1, sep.Bounds.Y, pair[0], above.Bounds.Y+above.Bounds.H)
			}
			if sep.Bounds.Y+sep.Bounds.H > below.Bounds.Y+1 {
				t.Errorf("divider %d ending at y=%.1f is not before %q starting at y=%.1f",
					i+1, sep.Bounds.Y+sep.Bounds.H, pair[1], below.Bounds.Y)
			}
		}
	}

	// Choosing Upload file or image from the Attachments submenu still
	// behaves as before: the menu closes and the file picker is asked.
	picker := &uploadPicker{}
	useUploadPicker(f, picker)
	if err := f.tt.Click(attachmentsActionLabel); err != nil {
		t.Fatalf("click %q: %v", attachmentsActionLabel, err)
	}
	eventually(t, f.tt, "the Attachments submenu", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel)
		return ok
	})
	if err := f.tt.Click(uploadActionLabel); err != nil {
		t.Fatalf("click %q: %v", uploadActionLabel, err)
	}
	eventually(t, f.tt, "the file picker to be asked", func() bool { return picker.count() == 1 })
	if _, ok := f.tt.AccessByRole(ui.RolePopup, ""); ok {
		t.Errorf("Plus menu still open after choosing Upload file or image")
	}
	if got := composerValue(t, f); got != "" {
		t.Errorf("Message after choosing Upload file or image = %q, want it unchanged", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPlusGoalOnEmptyComposer checks choosing Goal on an empty
// composer: the menu closes, the Message field holds "/goal " with the caret
// at its end and the focus, Send is enabled, and typing goes on after the
// marker as normal text.
func TestShellChatPlusGoalOnEmptyComposer(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)
	if got := composerValue(t, f); got != "" {
		t.Fatalf("Message before choosing Goal = %q, want empty", got)
	}

	chooseGoal(t, f)

	if _, ok := f.tt.AccessByRole(ui.RolePopup, ""); ok {
		t.Errorf("Plus menu still open after choosing Goal; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, goalActionLabel); ok {
		t.Errorf("Goal item still shown after choosing it; texts %q", f.tt.Texts())
	}
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message field missing; texts %q", f.tt.Texts())
	}
	if msg.Value != goalMarker {
		t.Errorf("Message after choosing Goal = %q, want %q", msg.Value, goalMarker)
	}
	if msg.SelStart != len(goalMarker) || msg.SelEnd != len(goalMarker) {
		t.Errorf("Message selection after choosing Goal = %d..%d, want %d..%d behind the marker",
			msg.SelStart, msg.SelEnd, len(goalMarker), len(goalMarker))
	}
	if !f.tt.Focused("Message") {
		t.Errorf("Message field does not have the focus after choosing Goal; texts %q", f.tt.Texts())
	}
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || send.Disabled {
		t.Errorf("Send after choosing Goal = %+v (present %v), want enabled", send, ok)
	}

	f.tt.Type("ship the release")
	f.tt.Frame()
	if got := composerValue(t, f); got != "/goal ship the release" {
		t.Errorf("Message after typing behind the marker = %q, want %q", got, "/goal ship the release")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPlusGoalPrependsToExistingText checks choosing Goal on a
// composer holding text: the menu closes, "/goal " goes at the head of the
// message in front of the existing text (still at the end of what the user
// typed), and the field takes the focus so typing goes on as usual.
func TestShellChatPlusGoalPrependsToExistingText(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)
	typeComposer(t, f, "Prepare the launch")
	if got := composerValue(t, f); got != "Prepare the launch" {
		t.Fatalf("Message before choosing Goal = %q, want %q", got, "Prepare the launch")
	}

	chooseGoal(t, f)

	if _, ok := f.tt.AccessByRole(ui.RolePopup, ""); ok {
		t.Errorf("Plus menu still open after choosing Goal; texts %q", f.tt.Texts())
	}
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message field missing; texts %q", f.tt.Texts())
	}
	if msg.Value != "/goal Prepare the launch" {
		t.Errorf("Message after choosing Goal = %q, want %q", msg.Value, "/goal Prepare the launch")
	}
	if !f.tt.Focused("Message") {
		t.Errorf("Message field does not have the focus after choosing Goal; texts %q", f.tt.Texts())
	}

	f.tt.Type(" today")
	f.tt.Frame()
	if got := composerValue(t, f); got != "/goal Prepare the launch today" {
		t.Errorf("Message after typing on = %q, want %q", got, "/goal Prepare the launch today")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPlusGoalSendPostsPrefixedText checks sending a message made
// with the Goal item: the chat request and the saved user message carry the
// text with its /goal prefix, the sent bubble shows it, and the composer
// clears as usual.
func TestShellChatPlusGoalSendPostsPrefixedText(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Goal received.")
	})
	openChat(t, f, "Researcher")
	chooseGoal(t, f)
	f.tt.Type("ship the release")
	f.tt.Frame()
	const want = "/goal ship the release"
	if got := composerValue(t, f); got != want {
		t.Fatalf("Message before Send = %q, want %q", got, want)
	}

	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, f.tt, "the saved user message and the reply", func() bool {
		return len(trpcRequestsFor(f.stub, "message.createMessage")) == 2 &&
			!f.sh.chatStreaming.Peek() && f.tt.HasText("Goal received.")
	})

	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 2 {
		t.Fatalf("message.createMessage inputs = %d, want 2 (the user message and the reply)", len(inputs))
	}
	if inputs[0]["role"] != "user" || inputs[0]["content"] != want {
		t.Errorf("user message input = %v, want role user and content %q", inputs[0], want)
	}
	calls := f.stub.ChatRequests()
	if len(calls) != 1 {
		t.Fatalf("chat requests = %d, want 1", len(calls))
	}
	var body sentBody
	if err := json.Unmarshal(calls[0].Body, &body); err != nil {
		t.Fatalf("decode chat body %s: %v", calls[0].Body, err)
	}
	if len(body.Messages) == 0 || body.Messages[len(body.Messages)-1].Content != want {
		t.Errorf("chat request messages = %+v, want the last one carrying %q", body.Messages, want)
	}
	if !f.tt.HasExactText(want) {
		t.Errorf("the sent message %q not shown; texts %q", want, f.tt.Texts())
	}
	if got := composerValue(t, f); got != "" {
		t.Errorf("Message after Send = %q, want empty", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPlusGoalMenuDismissalChangesNothing checks that dismissing
// the menu — Escape or a click outside — changes neither the composer text
// nor anything else: no /goal marker is added and the menu stays closed.
func TestShellChatPlusGoalMenuDismissalChangesNothing(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)
	typeComposer(t, f, "existing draft")

	// Escape closes the menu and leaves the composer as it was.
	openPlusMenu(t, f)
	if _, ok := f.tt.AccessByRole(ui.RoleButton, goalActionLabel); !ok {
		t.Fatalf("Goal item missing with the Plus menu open; texts %q", f.tt.Texts())
	}
	f.tt.Key(0, ui.KeyEscape)
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RolePopup, ""); ok {
		t.Errorf("Plus menu still open after Escape; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, goalActionLabel); ok {
		t.Errorf("Goal item still shown after Escape")
	}
	if got := composerValue(t, f); got != "existing draft" {
		t.Errorf("Message after dismissing the menu with Escape = %q, want %q", got, "existing draft")
	}

	// A click outside closes the menu and leaves the composer as it was.
	if err := f.tt.Click(plusActionLabel); err != nil {
		t.Fatalf("click Plus again: %v", err)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, goalActionLabel); !ok {
		t.Fatalf("Goal item missing after reopening the Plus menu; texts %q", f.tt.Texts())
	}
	f.tt.ClickAt(ui.Point{X: 1200, Y: 30})
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RolePopup, ""); ok {
		t.Errorf("Plus menu still open after a click outside; texts %q", f.tt.Texts())
	}
	if got := composerValue(t, f); got != "existing draft" {
		t.Errorf("Message after dismissing the menu outside = %q, want %q", got, "existing draft")
	}
	if got := len(f.sh.chatUploadList.Peek()); got != 0 {
		t.Errorf("uploads after dismissing the menu = %d, want 0", got)
	}
	if got := len(f.stub.FilesRequests()); got != 0 {
		t.Errorf("files requests after dismissing the menu = %d, want 0", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
