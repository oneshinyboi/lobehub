package shell

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// topicMenuPopup returns the accessible info of the open ⋯ topic menu's
// dropdown.
func topicMenuPopup(tt *ui.Tester) (ui.AccessInfo, bool) {
	return tt.AccessByRole(ui.RolePopup, "")
}

// topicMenuActions returns the ⋯ topic menu's action rows, top to bottom.
func topicMenuActions(tt *ui.Tester) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleMenuItem {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, byPosition)
	return out
}

// topicMenuActionNames returns the names of the ⋯ topic menu's action rows,
// top to bottom.
func topicMenuActionNames(tt *ui.Tester) []string {
	var names []string
	for _, a := range topicMenuActions(tt) {
		names = append(names, a.Name)
	}
	return names
}

// openTopicMenu clicks the chat header's ⋯ topic menu button and returns the
// menu's dropdown, failing when it does not open.
func openTopicMenu(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	clickButtonNamed(t, tt, "More actions", 0)
	tt.Frame()
	popup, ok := topicMenuPopup(tt)
	if !ok {
		t.Fatalf("topic menu missing after clicking More actions; texts %q", tt.Texts())
	}
	return popup
}

// clickTopicMenuAction clicks the ⋯ topic menu's action named name.
func clickTopicMenuAction(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for _, a := range topicMenuActions(tt) {
		if a.Name != name {
			continue
		}
		if a.Bounds.Empty() {
			t.Fatalf("topic menu action %q has no visible bounds: %+v", name, a)
		}
		tt.ClickAt(a.Bounds.Center())
		tt.Frame()
		return
	}
	t.Fatalf("topic menu action %q missing; actions %q", name, topicMenuActionNames(tt))
}

// insideBox reports whether b's centre lies inside outer.
func insideBox(b, outer ui.Rect) bool {
	c := b.Center()
	return c.X >= outer.X && c.X <= outer.X+outer.W && c.Y >= outer.Y && c.Y <= outer.Y+outer.H
}

// popupText reports whether the open ⋯ topic menu's dropdown shows the text
// s — a text or an item named s inside the popup, not one of the same words
// elsewhere in the window (the conversation list, the chat header).
func popupText(tt *ui.Tester, s string) bool {
	popup, ok := topicMenuPopup(tt)
	if !ok {
		return false
	}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleText && a.Name == s && insideBox(a.Bounds, popup.Bounds) {
			return true
		}
	}
	return false
}

// popupTextBox returns the box of the text s shown inside the open ⋯ topic
// menu's dropdown.
func popupTextBox(tt *ui.Tester, s string) (ui.Rect, bool) {
	popup, ok := topicMenuPopup(tt)
	if !ok {
		return ui.Rect{}, false
	}
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleText && a.Name == s && insideBox(a.Bounds, popup.Bounds) {
			return a.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// hoverTooltip rests the pointer on the control labeled name and reports
// whether a tooltip reading want shows beside it.
func hoverTooltip(t *testing.T, tt *ui.Tester, name, want string) bool {
	t.Helper()
	if err := tt.Hover(name); err != nil {
		t.Fatalf("hover %q: %v", name, err)
	}
	tt.Advance(time.Second)
	_, ok := tt.AccessByRole(ui.RoleTooltip, want)
	return ok
}

// popupNamed reports whether the open ⋯ topic menu's dropdown shows the item
// named s: a menu item or text named s inside the popup.
func popupNamed(tt *ui.Tester, s string) bool {
	popup, ok := topicMenuPopup(tt)
	if !ok {
		return false
	}
	for _, a := range tt.AccessAll() {
		if (a.Role == ui.RoleText || a.Role == ui.RoleMenuItem) && a.Name == s && insideBox(a.Bounds, popup.Bounds) {
			return true
		}
	}
	return false
}

// topicUpdatedLine is the ⋯ menu's second line for a topic updated at when:
// the author and LobeHub's "Updated at <time>" as its topic menu words it.
func topicUpdatedLine(author, when string) string {
	at, err := time.Parse(time.RFC3339, when)
	if err != nil {
		return author + " Updated at <bad timestamp " + when + ">"
	}
	return author + " Updated at " + at.In(time.Local).Format("01/02/2006, 03:04 PM")
}

// TestTopicUpdatedAtLabel checks LobeHub's "Updated at <time>" wording around
// the date its topic menu formats: the two-digit month, day and year and the
// two-digit hour and minute in the local zone, no label for the zero time.
func TestTopicUpdatedAtLabel(t *testing.T) {
	at := time.Date(2026, 5, 27, 0, 15, 0, 0, time.Local)
	if got, want := topicUpdatedAtLabel(at), "Updated at 05/27/2026, 12:15 AM"; got != want {
		t.Errorf("topicUpdatedAtLabel = %q, want %q", got, want)
	}
	afternoon := time.Date(2026, 12, 31, 13, 5, 0, 0, time.Local)
	if got, want := topicUpdatedAtLabel(afternoon), "Updated at 12/31/2026, 01:05 PM"; got != want {
		t.Errorf("topicUpdatedAtLabel = %q, want %q", got, want)
	}
	if got := topicUpdatedAtLabel(time.Time{}); got != "" {
		t.Errorf("topicUpdatedAtLabel of the zero time = %q, want empty", got)
	}
}

// TestShellChatTopicHeaderControls checks the open chat's header controls:
// the working panel's Overview toggle — accessible name and tooltip
// "Overview" — and Working panel button — named and tooltipped "Working
// panel" — show in every open chat, while the ⋯ topic menu button shows once
// the chat has a conversation on the server: beside the title, right of it,
// with the two working panel controls at the header row's right end. Closing
// the chat takes the controls away.
func TestShellChatTopicHeaderControls(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
		s.SetMessages("t-2", sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Other answer")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})

	// A new chat has no conversation on the server yet: no ⋯ topic menu. The
	// working panel's controls are there, named as LobeHub names them, each
	// with its name as its tooltip.
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "More actions"); ok {
		t.Errorf("⋯ topic menu button shown in a new chat without a topic; texts %q", f.tt.Texts())
	}
	overview, ok := f.tt.AccessByRole(ui.RoleButton, "Overview")
	if !ok {
		t.Fatalf("Overview toggle missing; texts %q", f.tt.Texts())
	}
	if overview.Checked {
		t.Errorf("Overview toggle pressed before the working panel opens")
	}
	panelBtn, ok := f.tt.AccessByRole(ui.RoleButton, "Working panel")
	if !ok {
		t.Fatalf("Working panel button missing; texts %q", f.tt.Texts())
	}
	for _, name := range []string{"Overview", "Working panel"} {
		if !hoverTooltip(t, f.tt, name, name) {
			t.Errorf("hovering %q shows no tooltip reading %q; texts %q", name, name, f.tt.Texts())
		}
	}
	// The pointer leaves the header again before the conversation is chosen.
	f.tt.MoveTo(ui.Point{X: 1, Y: 1})
	f.tt.Frame()

	// Selecting the saved conversation puts the ⋯ topic menu button in the
	// header beside the conversation's title.
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the selected conversation", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "First chat" && f.tt.HasText("Saved answer")
	})
	heading, ok := f.tt.AccessByRole(ui.RoleHeading, "First chat")
	if !ok {
		t.Fatalf("chat header heading missing; texts %q", f.tt.Texts())
	}
	menu, ok := f.tt.AccessByRole(ui.RoleButton, "More actions")
	if !ok {
		t.Fatalf("⋯ topic menu button missing in an open conversation; texts %q", f.tt.Texts())
	}
	if menu.Bounds.X < heading.Bounds.X+heading.Bounds.W {
		t.Errorf("⋯ topic menu button at x=%.1f is not right of the heading (ends %.1f)",
			menu.Bounds.X, heading.Bounds.X+heading.Bounds.W)
	}
	overview, _ = f.tt.AccessByRole(ui.RoleButton, "Overview")
	panelBtn, _ = f.tt.AccessByRole(ui.RoleButton, "Working panel")
	if overview.Bounds.X <= menu.Bounds.X {
		t.Errorf("Overview toggle at x=%.1f is not right of the topic menu button at x=%.1f",
			overview.Bounds.X, menu.Bounds.X)
	}
	if panelBtn.Bounds.X <= overview.Bounds.X {
		t.Errorf("Working panel button at x=%.1f is not right of the Overview toggle at x=%.1f",
			panelBtn.Bounds.X, overview.Bounds.X)
	}
	list, ok := f.tt.AccessByRole(ui.RoleList, "Messages")
	if !ok {
		t.Fatalf("Messages list missing; texts %q", f.tt.Texts())
	}
	if overview.Bounds.Y >= list.Bounds.Y {
		t.Errorf("the header controls at y=%.1f are not above the Messages list at y=%.1f",
			overview.Bounds.Y, list.Bounds.Y)
	}

	// Closing the chat takes the controls away again.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents list", func() bool {
		return !f.tt.HasExactText("Topics") && f.tt.HasExactText("Researcher")
	})
	for _, name := range []string{"More actions", "Overview", "Working panel"} {
		if _, ok := f.tt.AccessByRole(ui.RoleButton, name); ok {
			t.Errorf("%q control shown after the chat closed; texts %q", name, f.tt.Texts())
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicMenuShowsTopicInfoAndActions checks the ⋯ topic menu's
// dropdown: its header is the open topic's information — its title over the
// author's name and LobeHub's "Updated at <time>" — and its actions are
// LobeHub's, in LobeHub's order: Pin (Unpin once pinned), Smart rename,
// Rename, Copy topic ID and the danger Delete, split by dividers; the items
// LobeHub shows only for a workspace, a working directory, the desktop window
// functions, the bug report lab, document history or the wide-screen switch
// are not there.
func TestShellChatTopicMenuShowsTopicInfoAndActions(t *testing.T) {
	const updated = "2026-05-27T00:15:00Z"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetUser(sessiontest.User{FullName: "Miao Miao"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat"), UpdatedAt: updated})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the selected conversation", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "First chat" && f.tt.HasText("Saved answer")
	})

	if _, ok := topicMenuPopup(f.tt); ok {
		t.Errorf("topic menu shown before the ⋯ button is clicked")
	}
	popup := openTopicMenu(t, f.tt)
	if popup.Bounds.W < 240 {
		t.Errorf("topic menu panel width = %.1f, want at least LobeHub's 240", popup.Bounds.W)
	}

	// The header: the topic's title, then the author and when it last changed.
	wantLine := topicUpdatedLine("Miao Miao", updated)
	titleBox, ok := popupTextBox(f.tt, "First chat")
	if !ok {
		t.Errorf("topic menu header missing the topic's title; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "the topic information's author and updated time", func() bool {
		return popupText(f.tt, wantLine)
	})
	if lineBox, ok := popupTextBox(f.tt, wantLine); ok {
		if lineBox.Y <= titleBox.Y {
			t.Errorf("the updated line at y=%.1f is not below the title at y=%.1f", lineBox.Y, titleBox.Y)
		}
	} else {
		t.Errorf("topic menu header missing the updated line %q; texts %q", wantLine, f.tt.Texts())
	}

	// The actions, in LobeHub's order.
	wantActions := []string{"Pin", "Smart rename", "Rename", "Copy topic ID", "Delete"}
	if got := topicMenuActionNames(f.tt); !slices.Equal(got, wantActions) {
		t.Errorf("topic menu actions = %q, want %q", got, wantActions)
	}
	for _, a := range topicMenuActions(f.tt) {
		if !insideBox(a.Bounds, popup.Bounds) {
			t.Errorf("topic menu action %q at %+v is outside the menu panel %+v", a.Name, a.Bounds, popup.Bounds)
		}
		if a.Disabled {
			t.Errorf("topic menu action %q is disabled: %+v", a.Name, a)
		}
	}
	// The items LobeHub leaves to a workspace, a working directory, the desktop
	// window, the bug report lab, document history or the wide-screen switch
	// are not in the menu.
	for _, name := range []string{"Share", "Copy working directory", "Open in a new window", "Report bug", "Full width"} {
		if popupNamed(f.tt, name) {
			t.Errorf("topic menu shows %q, which LobeHub shows only with workspace, working directory, desktop window, bug report lab or wide-screen layout", name)
		}
	}
	// LobeHub's dividers split the menu's groups: under the header, between
	// Pin and the rename pair, under the rename pair, and above Delete.
	var dividers int
	for _, a := range f.tt.AccessAll() {
		if a.Role == ui.RoleSeparator && insideBox(a.Bounds, popup.Bounds) {
			dividers++
		}
	}
	if dividers != 4 {
		t.Errorf("topic menu dividers = %d, want 4 (as LobeHub's menu)", dividers)
	}

	// Clicking the ⋯ button again closes the menu.
	clickButtonNamed(t, f.tt, "More actions", 0)
	f.tt.Frame()
	if _, ok := topicMenuPopup(f.tt); ok {
		t.Errorf("topic menu still open after clicking the ⋯ button again; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicMenuPinToggles checks the ⋯ topic menu's Pin and Unpin:
// Pin sends topic.updateTopic {id, value: {favorite: true}} with the Bearer
// token and reloads the conversations through topic.getTopics, its item then
// reads Unpin; Unpin sends favorite: false and the item reads Pin again.
func TestShellChatTopicMenuPinToggles(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	openTopicMenu(t, f.tt)
	clickTopicMenuAction(t, f.tt, "Pin")
	if _, ok := topicMenuPopup(f.tt); ok {
		t.Errorf("topic menu still open after Pin; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "the pin request and the reloaded list", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.updateTopic")) == 1 &&
			len(trpcRequestsFor(f.stub, "topic.getTopics")) == 2 &&
			f.sh.chatTopicBusy.Peek() == ""
	})
	reqs := trpcRequestsFor(f.stub, "topic.updateTopic")
	req := reqs[0]
	if req.Method != "POST" || req.Path != "/trpc/lambda/topic.updateTopic" {
		t.Errorf("pin request = %s %s, want POST /trpc/lambda/topic.updateTopic", req.Method, req.Path)
	}
	if req.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("pin Authorization = %q, want Bearer %s", req.Authorization, sessiontest.AccessToken)
	}
	input := trpcInput(t, req.Input)
	if input["id"] != "t-1" {
		t.Errorf("pin input id = %v, want t-1", input["id"])
	}
	value, ok := input["value"].(map[string]any)
	if !ok {
		t.Fatalf("pin input value = %v, want an object with favorite", input["value"])
	}
	if favorite, isBool := value["favorite"].(bool); !isBool || !favorite {
		t.Errorf("pin input value.favorite = %v, want true", value["favorite"])
	}
	if len(value) != 1 {
		t.Errorf("pin input value = %v, want only favorite", value)
	}

	// The menu's Pin item reads Unpin once the conversation is pinned.
	openTopicMenu(t, f.tt)
	if got := topicMenuActionNames(f.tt); len(got) == 0 || got[0] != "Unpin" {
		t.Errorf("topic menu's first action after pinning = %q, want Unpin", got)
	}
	clickTopicMenuAction(t, f.tt, "Unpin")
	eventually(t, f.tt, "the unpin request and the reloaded list", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.updateTopic")) == 2 &&
			len(trpcRequestsFor(f.stub, "topic.getTopics")) == 3 &&
			f.sh.chatTopicBusy.Peek() == ""
	})
	input = trpcInput(t, trpcRequestsFor(f.stub, "topic.updateTopic")[1].Input)
	value, _ = input["value"].(map[string]any)
	if favorite, isBool := value["favorite"].(bool); !isBool || favorite {
		t.Errorf("unpin input value.favorite = %v, want false", value["favorite"])
	}
	openTopicMenu(t, f.tt)
	if got := topicMenuActionNames(f.tt); len(got) == 0 || got[0] != "Pin" {
		t.Errorf("topic menu's first action after unpinning = %q, want Pin", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicMenuRenameOpensFlow checks the ⋯ topic menu's Rename: it
// closes the menu and opens the Conversations column's existing rename flow —
// the focused inline editor holding the conversation's title. Saving sends
// topic.updateTopic {id, value: {title}} and the conversation, the chat header
// and the menu's own information show the new title.
func TestShellChatTopicMenuRenameOpensFlow(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	openTopicMenu(t, f.tt)
	clickTopicMenuAction(t, f.tt, "Rename")
	if _, ok := topicMenuPopup(f.tt); ok {
		t.Errorf("topic menu still open after Rename; texts %q", f.tt.Texts())
	}
	field, ok := renameField(f.tt)
	if !ok {
		t.Fatalf("the rename field missing after the menu's Rename; texts %q", f.tt.Texts())
	}
	if field.Value != "First chat" {
		t.Errorf("rename field value = %q, want the conversation's title %q", field.Value, "First chat")
	}
	if !f.tt.Focused("Conversation title") {
		t.Errorf("the rename field does not have the focus after the menu's Rename")
	}
	replaceFieldText(f.tt, "Renamed chat")
	f.tt.Key(0, ui.KeyEnter)
	eventually(t, f.tt, "the renamed conversation and header", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Renamed chat" && f.tt.HasExactText("Renamed chat")
	})
	reqs := trpcRequestsFor(f.stub, "topic.updateTopic")
	if len(reqs) != 1 {
		t.Fatalf("topic.updateTopic requests = %d, want 1", len(reqs))
	}
	input := trpcInput(t, reqs[0].Input)
	if input["id"] != "t-1" {
		t.Errorf("rename input id = %v, want t-1", input["id"])
	}
	value, ok := input["value"].(map[string]any)
	if !ok || value["title"] != "Renamed chat" {
		t.Errorf("rename input value = %v, want {title: Renamed chat}", input["value"])
	}
	if len(value) != 1 {
		t.Errorf("rename input value = %v, want only title", value)
	}

	// The menu's header follows the renamed conversation.
	openTopicMenu(t, f.tt)
	if !popupText(f.tt, "Renamed chat") {
		t.Errorf("topic menu header did not follow the rename; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicMenuCopyTopicId checks the ⋯ topic menu's Copy topic ID:
// it closes the menu, copies the conversation's id to the clipboard and shows
// LobeHub's success toast "Topic ID copied".
func TestShellChatTopicMenuCopyTopicId(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	openTopicMenu(t, f.tt)
	clickTopicMenuAction(t, f.tt, "Copy topic ID")
	if _, ok := topicMenuPopup(f.tt); ok {
		t.Errorf("topic menu still open after Copy topic ID; texts %q", f.tt.Texts())
	}
	if got := f.tt.Clipboard(); got != "t-1" {
		t.Errorf("clipboard after Copy topic ID = %q, want the conversation's id %q", got, "t-1")
	}
	eventually(t, f.tt, "the copy success toast", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleStatus, "Topic ID copied")
		return ok
	})
	if !f.tt.HasExactText("Topic ID copied") {
		t.Errorf("the copy toast does not read %q; texts %q", "Topic ID copied", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicMenuDeleteUsesConfirmation checks the ⋯ topic menu's
// danger Delete: it closes the menu and turns to the Conversations column's
// existing delete confirmation — Confirm and Cancel on the conversation's row
// — sending nothing until Confirm, which sends topic.removeTopic {id} and
// leaves the chat on a new conversation with the deleted topic gone and no ⋯
// menu to show.
func TestShellChatTopicMenuDeleteUsesConfirmation(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat")},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat")},
		)
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the selected conversation", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "First chat" && f.tt.HasText("Saved answer")
	})

	openTopicMenu(t, f.tt)
	clickTopicMenuAction(t, f.tt, "Delete")
	if _, ok := topicMenuPopup(f.tt); ok {
		t.Errorf("topic menu still open after Delete; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Confirm"); !ok {
		t.Fatalf("Confirm button missing after the menu's Delete; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Cancel"); !ok {
		t.Fatalf("Cancel button missing after the menu's Delete; texts %q", f.tt.Texts())
	}
	if got := len(trpcRequestsFor(f.stub, "topic.removeTopic")); got != 0 {
		t.Errorf("topic.removeTopic requests before Confirm = %d, want 0", got)
	}

	if err := f.tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	eventually(t, f.tt, "the deleted conversation", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.removeTopic")) == 1 &&
			!f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	reqs := trpcRequestsFor(f.stub, "topic.removeTopic")
	if reqs[0].Method != "POST" || reqs[0].Path != "/trpc/lambda/topic.removeTopic" {
		t.Errorf("delete request = %s %s, want POST /trpc/lambda/topic.removeTopic", reqs[0].Method, reqs[0].Path)
	}
	input := trpcInput(t, reqs[0].Input)
	if input["id"] != "t-1" {
		t.Errorf("delete input id = %v, want t-1", input["id"])
	}
	if len(input) != 1 {
		t.Errorf("delete input = %v, want only id", input)
	}
	// The chat returns to a new conversation: the deleted topic's messages
	// go, the agent's title heads the chat, and a new chat has no ⋯ menu.
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "Researcher" {
		t.Errorf("headings after the delete = %q, want [Researcher]", hs)
	}
	if f.tt.HasText("Saved answer") {
		t.Errorf("the deleted conversation's messages still show; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "More actions"); ok {
		t.Errorf("⋯ topic menu button still shown after the conversation was deleted; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicMenuFollowsConversation checks that the ⋯ topic menu
// follows the open conversation: selecting another conversation closes the
// menu and opening it again shows the new conversation's title and updated
// time, not the old ones.
func TestShellChatTopicMenuFollowsConversation(t *testing.T) {
	const firstAt = "2026-05-27T00:15:00Z"
	const secondAt = "2026-06-01T12:30:00Z"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetUser(sessiontest.User{FullName: "Miao Miao"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1",
			sessiontest.Topic{Id: "t-1", Title: strptr("First chat"), UpdatedAt: firstAt},
			sessiontest.Topic{Id: "t-2", Title: strptr("Second chat"), UpdatedAt: secondAt},
		)
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
		s.SetMessages("t-2", sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Other answer")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool {
		return f.tt.HasExactText("First chat") && f.tt.HasExactText("Second chat")
	})
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the first conversation's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "First chat" && f.tt.HasText("Saved answer")
	})
	openTopicMenu(t, f.tt)
	wantFirst := topicUpdatedLine("Miao Miao", firstAt)
	eventually(t, f.tt, "the first conversation's topic information", func() bool {
		return popupText(f.tt, "First chat") && popupText(f.tt, wantFirst)
	})

	// Selecting the other conversation closes the menu.
	if err := f.tt.Click("Second chat"); err != nil {
		t.Fatalf("click Second chat: %v", err)
	}
	eventually(t, f.tt, "the second conversation's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Second chat" && f.tt.HasText("Other answer")
	})
	if _, ok := topicMenuPopup(f.tt); ok {
		t.Errorf("topic menu stayed open across the conversation switch; texts %q", f.tt.Texts())
	}

	// The menu opened now describes the second conversation.
	openTopicMenu(t, f.tt)
	wantSecond := topicUpdatedLine("Miao Miao", secondAt)
	eventually(t, f.tt, "the second conversation's topic information", func() bool {
		return popupText(f.tt, "Second chat") && popupText(f.tt, wantSecond)
	})
	if popupText(f.tt, "First chat") {
		t.Errorf("topic menu still shows the first conversation's title; texts %q", f.tt.Texts())
	}
	if popupText(f.tt, wantFirst) {
		t.Errorf("topic menu still shows the first conversation's updated time; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatWorkingPanelOverviewToggle checks the header's Overview
// toggle: it opens the right-hand working panel beside the message column —
// the "Overview" heading over LobeHub's empty state, "Ready to work" and its
// line about workspace activity and outputs — presses while the panel shows,
// and closes it again, the chat column taking its full width back.
func TestShellChatWorkingPanelOverviewToggle(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	list, ok := f.tt.AccessByRole(ui.RoleList, "Messages")
	if !ok {
		t.Fatalf("Messages list missing; texts %q", f.tt.Texts())
	}
	fullWidth := list.Bounds.W
	if fullWidth <= 0 {
		t.Fatalf("Messages list width = %.1f, want a laid out list", fullWidth)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleRegion, "Overview"); ok {
		t.Errorf("working panel shown before the Overview toggle is clicked")
	}

	if err := f.tt.Click("Overview"); err != nil {
		t.Fatalf("click Overview: %v", err)
	}
	f.tt.Frame()
	panel, ok := f.tt.AccessByRole(ui.RoleRegion, "Overview")
	if !ok {
		t.Fatalf("working panel missing after the Overview toggle; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleHeading, "Overview"); !ok {
		t.Errorf("working panel's Overview heading missing; texts %q", f.tt.Texts())
	}
	if len(headings(f.tt)) != 2 || headings(f.tt)[0] != "First chat" || headings(f.tt)[1] != "Overview" {
		t.Errorf("headings with the working panel open = %q, want [First chat Overview]", headings(f.tt))
	}
	if !f.tt.HasExactText("Ready to work") {
		t.Errorf("working panel's empty state title missing; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Workspace activity and outputs will appear here as the agent works.") {
		t.Errorf("working panel's empty state description missing; texts %q", f.tt.Texts())
	}
	// The panel is a right-hand column beside the message column, the width
	// LobeHub's Overview card has.
	if panel.Bounds.W != workingOverviewWidth {
		t.Errorf("working panel width = %.1f, want %.1f (LobeHub's OVERVIEW_PANEL_WIDTH)",
			panel.Bounds.W, float32(workingOverviewWidth))
	}
	list, _ = f.tt.AccessByRole(ui.RoleList, "Messages")
	if panel.Bounds.X <= list.Bounds.X {
		t.Errorf("working panel at x=%.1f is not right of the Messages list at x=%.1f",
			panel.Bounds.X, list.Bounds.X)
	}
	if list.Bounds.X+list.Bounds.W > panel.Bounds.X {
		t.Errorf("the Messages list ends at %.1f, past the working panel at %.1f",
			list.Bounds.X+list.Bounds.W, panel.Bounds.X)
	}
	if list.Bounds.W >= fullWidth {
		t.Errorf("Messages list width = %.1f with the panel open, want narrower than %.1f",
			list.Bounds.W, fullWidth)
	}
	// The toggle is pressed while the panel shows, and LobeHub's Working
	// panel button is hidden while its right panel is open.
	if ov, ok := f.tt.AccessByRole(ui.RoleButton, "Overview"); !ok || !ov.Checked {
		t.Errorf("Overview toggle = %+v (present %v) with the panel open, want pressed", ov, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Working panel"); ok {
		t.Errorf("Working panel button shown while the working panel is open; texts %q", f.tt.Texts())
	}

	// The toggle closes it again: the heading, its empty state and the panel
	// go, and the chat column takes its full width back.
	if err := f.tt.Click("Overview"); err != nil {
		t.Fatalf("click Overview again: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleRegion, "Overview"); ok {
		t.Errorf("working panel still shown after the second Overview click; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Ready to work") {
		t.Errorf("working panel's empty state still shown after closing the panel; texts %q", f.tt.Texts())
	}
	if hs := headings(f.tt); len(hs) != 1 || hs[0] != "First chat" {
		t.Errorf("headings after closing the working panel = %q, want [First chat]", hs)
	}
	list, _ = f.tt.AccessByRole(ui.RoleList, "Messages")
	if list.Bounds.W != fullWidth {
		t.Errorf("Messages list width = %.1f after closing the panel, want the full width %.1f",
			list.Bounds.W, fullWidth)
	}
	if ov, ok := f.tt.AccessByRole(ui.RoleButton, "Overview"); !ok || ov.Checked {
		t.Errorf("Overview toggle = %+v (present %v) after closing the panel, want not pressed", ov, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Working panel"); !ok {
		t.Errorf("Working panel button missing after the panel closed; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatWorkingPanelButtonOpensPanel checks the header's Working
// panel button and the panel's close control: the button opens the right-hand
// working panel in its Overview view and hides while the panel shows; the
// panel's close control collapses it again and the button comes back.
func TestShellChatWorkingPanelButtonOpensPanel(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	panelBtn, ok := f.tt.AccessByRole(ui.RoleButton, "Working panel")
	if !ok {
		t.Fatalf("Working panel button missing; texts %q", f.tt.Texts())
	}
	if panelBtn.Disabled {
		t.Errorf("Working panel button is disabled: %+v", panelBtn)
	}
	if err := f.tt.Click("Working panel"); err != nil {
		t.Fatalf("click Working panel: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleRegion, "Overview"); !ok {
		t.Fatalf("working panel missing after the Working panel button; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleHeading, "Overview"); !ok {
		t.Errorf("working panel's Overview heading missing; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("Ready to work") ||
		!f.tt.HasExactText("Workspace activity and outputs will appear here as the agent works.") {
		t.Errorf("working panel's empty state missing after the Working panel button; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Working panel"); ok {
		t.Errorf("Working panel button shown while the working panel is open; texts %q", f.tt.Texts())
	}
	if ov, ok := f.tt.AccessByRole(ui.RoleButton, "Overview"); !ok || !ov.Checked {
		t.Errorf("Overview toggle = %+v (present %v) with the panel open, want pressed", ov, ok)
	}

	closeBtn, ok := f.tt.AccessByRole(ui.RoleButton, "Close panel")
	if !ok {
		t.Fatalf("close control missing on the working panel; texts %q", f.tt.Texts())
	}
	if closeBtn.Disabled {
		t.Errorf("close control is disabled: %+v", closeBtn)
	}
	if !hoverTooltip(t, f.tt, "Close panel", "Close panel") {
		t.Errorf("hovering the working panel's close control shows no tooltip reading %q; texts %q",
			"Close panel", f.tt.Texts())
	}
	f.tt.MoveTo(ui.Point{X: 1, Y: 1})
	f.tt.Frame()
	if err := f.tt.Click("Close panel"); err != nil {
		t.Fatalf("click Close panel: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleRegion, "Overview"); ok {
		t.Errorf("working panel still shown after its close control; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Ready to work") {
		t.Errorf("working panel's empty state still shown after its close control; texts %q", f.tt.Texts())
	}
	if ov, ok := f.tt.AccessByRole(ui.RoleButton, "Overview"); !ok || ov.Checked {
		t.Errorf("Overview toggle = %+v (present %v) after its close control, want not pressed", ov, ok)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Working panel"); !ok {
		t.Errorf("Working panel button missing after the panel closed; texts %q", f.tt.Texts())
	}

	// The working panel is a window-level choice, as LobeHub's
	// showRightPanel is: leaving the chat and opening it again keeps the
	// panel as it was left.
	if err := f.tt.Click("Overview"); err != nil {
		t.Fatalf("click Overview: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleRegion, "Overview"); !ok {
		t.Fatalf("working panel missing after the Overview toggle; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents list", func() bool {
		return !f.tt.HasExactText("Topics") && f.tt.HasExactText("Researcher")
	})
	openSavedTopic(t, f)
	if _, ok := f.tt.AccessByRole(ui.RoleRegion, "Overview"); !ok {
		t.Errorf("working panel closed with the chat; the window's panel stays open; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTopicMenuAfterFirstSendShowsNewTopic checks that a new chat's
// first send, which creates the conversation on the server, brings the ⋯
// topic menu into the header for it: the menu describes the conversation just
// created — its title from the sent text and the server's updated stamp — and
// its actions act on that conversation's id.
func TestShellChatTopicMenuAfterFirstSendShowsNewTopic(t *testing.T) {
	const first = "The quick brown fox jumps over the lazy dog and keeps on running far"
	wantTitle := history.TitleFromText(first)
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetUser(sessiontest.User{FullName: "Miao Miao"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("Saved reply.")
	})
	openChat(t, f, "Researcher")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "More actions"); ok {
		t.Fatalf("⋯ topic menu button shown before the new chat has a conversation; texts %q", f.tt.Texts())
	}
	sendChatMessage(t, f, first)
	eventually(t, f.tt, "the new conversation and its ⋯ topic menu button", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "More actions")
		return ok && !f.sh.chatStreaming.Peek() && f.tt.HasExactText(wantTitle)
	})

	openTopicMenu(t, f.tt)
	if !popupText(f.tt, wantTitle) {
		t.Errorf("topic menu header missing the new conversation's title %q; texts %q", wantTitle, f.tt.Texts())
	}
	wantLine := topicUpdatedLine("Miao Miao", "2026-01-01T00:00:00Z")
	eventually(t, f.tt, "the new conversation's author and updated time", func() bool {
		return popupText(f.tt, wantLine)
	})
	if got := topicMenuActionNames(f.tt); len(got) == 0 || got[0] != "Pin" {
		t.Errorf("topic menu actions for the new conversation = %q, want Pin first", got)
	}
	// Pin acts on the conversation the first send created.
	clickTopicMenuAction(t, f.tt, "Pin")
	eventually(t, f.tt, "the pin request for the new conversation", func() bool {
		return len(trpcRequestsFor(f.stub, "topic.updateTopic")) == 1 && f.sh.chatTopicBusy.Peek() == ""
	})
	input := trpcInput(t, trpcRequestsFor(f.stub, "topic.updateTopic")[0].Input)
	if input["id"] != "t-new-1" {
		t.Errorf("pin input id = %v, want the new conversation's id t-new-1", input["id"])
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
