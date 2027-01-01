package shell

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// uploadTempFile writes content to a file named name in a temporary
// directory and returns its path.
func uploadTempFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

// uploadPicker is a test file picker: it answers the shell's file picker
// with the paths set, or with nothing when none are set (a dismissed
// picker), and counts how many times it was asked.
type uploadPicker struct {
	mu    sync.Mutex
	paths []string
	calls int
}

// pick answers the shell's file picker.
func (p *uploadPicker) pick() ([]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	return append([]string(nil), p.paths...), nil
}

// set makes the picker answer the chosen file paths.
func (p *uploadPicker) set(paths ...string) {
	p.mu.Lock()
	p.paths = append([]string(nil), paths...)
	p.mu.Unlock()
}

// count returns how many times the picker was asked.
func (p *uploadPicker) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// useUploadPicker installs p as the shell's file picker.
func useUploadPicker(f *sessionFixture, p *uploadPicker) {
	f.sh.pickFiles = p.pick
}

// plusButton returns the composer action row's Plus button: the button
// named "Add files, tools, and more context…".
func plusButton(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	btn, ok := tt.AccessByRole(ui.RoleButton, plusActionLabel)
	if !ok {
		t.Fatalf("Plus button %q missing; texts %q", plusActionLabel, tt.Texts())
	}
	return btn
}

// openPlusMenu clicks the composer's Plus button and waits for its menu to
// show its first row, Attachments.
func openPlusMenu(t *testing.T, f *sessionFixture) {
	t.Helper()
	if err := f.tt.Click(plusActionLabel); err != nil {
		t.Fatalf("click Plus: %v", err)
	}
	eventually(t, f.tt, "the Plus menu", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, attachmentsActionLabel)
		return ok
	})
}

// openAttachmentsMenu opens the Plus menu's Attachments submenu and waits for
// its Upload file or image item.
func openAttachmentsMenu(t *testing.T, f *sessionFixture) {
	t.Helper()
	openPlusMenu(t, f)
	if err := f.tt.Click(attachmentsActionLabel); err != nil {
		t.Fatalf("click %q: %v", attachmentsActionLabel, err)
	}
	eventually(t, f.tt, "the Attachments submenu", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel)
		return ok
	})
}

// chooseUpload opens the Plus menu, its Attachments submenu and chooses
// Upload file or image.
func chooseUpload(t *testing.T, f *sessionFixture) {
	t.Helper()
	openAttachmentsMenu(t, f)
	if err := f.tt.Click(uploadActionLabel); err != nil {
		t.Fatalf("click %q: %v", uploadActionLabel, err)
	}
	f.tt.Frame()
}

// waitUploadedChip waits for the upload chip named name to show its Remove
// button: the upload finished.
func waitUploadedChip(t *testing.T, f *sessionFixture, name string) {
	t.Helper()
	eventually(t, f.tt, "the uploaded chip "+name, func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleButton, "Remove "+name)
		return ok
	})
}

// buttonsWithPrefix returns the accessible info of the buttons whose name
// starts with prefix, in tree order.
func buttonsWithPrefix(tt *ui.Tester, prefix string) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && strings.HasPrefix(a.Name, prefix) {
			out = append(out, a)
		}
	}
	return out
}

// sortedJSONKeys returns the keys of a JSON object, sorted.
func sortedJSONKeys(raw []byte) ([]string, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys, nil
}

// TestUploadDialogOptions checks the system file picker the Plus menu's
// Upload file or image item opens: several files at once, titled with the
// item's label.
func TestUploadDialogOptions(t *testing.T) {
	opts := uploadDialogOptions()
	if !opts.Multiple {
		t.Errorf("upload dialog options = %+v, want Multiple true (several files at once)", opts)
	}
	if opts.Title != uploadActionLabel {
		t.Errorf("upload dialog title = %q, want %q", opts.Title, uploadActionLabel)
	}
	if opts.Directory {
		t.Errorf("upload dialog options = %+v, want files rather than directories", opts)
	}
}

// TestShellChatPlusButtonInComposerActionRow checks the composer action
// row's Plus button: named "Add files, tools, and more context…", enabled in
// the ready composer, at the left end of the action row under the Message
// field, and present in a saved conversation's composer too.
func TestShellChatPlusButtonInComposerActionRow(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	plus := plusButton(t, f.tt)
	if plus.Name != plusActionLabel {
		t.Errorf("Plus button accessible name = %q, want %q", plus.Name, plusActionLabel)
	}
	if plus.Disabled {
		t.Errorf("Plus button disabled in a loaded conversation's ready composer: %+v", plus)
	}
	if got := len(buttonsNamed(f.tt, plusActionLabel)); got != 1 {
		t.Errorf("Plus buttons = %d, want 1", got)
	}
	// It sits at the left end of the composer action row: on Send's row,
	// left of Clear and the Model chip, under the Message field.
	send, ok := f.tt.AccessByRole(ui.RoleButton, "Send")
	if !ok {
		t.Fatalf("Send button missing; texts %q", f.tt.Texts())
	}
	if dy := plus.Bounds.Center().Y - send.Bounds.Center().Y; dy < -4 || dy > 4 {
		t.Errorf("Plus button center y=%.1f is not on Send's row center y=%.1f",
			plus.Bounds.Center().Y, send.Bounds.Center().Y)
	}
	clear, ok := clearButton(f.tt)
	if !ok {
		t.Fatalf("Clear button missing; texts %q", f.tt.Texts())
	}
	if plus.Bounds.X >= clear.Bounds.X {
		t.Errorf("Plus button at x=%.1f sits right of Clear at x=%.1f; want it at the action row's left end",
			plus.Bounds.X, clear.Bounds.X)
	}
	model := modelButton(t, f.tt)
	if plus.Bounds.X >= model.Bounds.X {
		t.Errorf("Plus button at x=%.1f sits right of the Model chip at x=%.1f; want it at the action row's left end",
			plus.Bounds.X, model.Bounds.X)
	}
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok || plus.Bounds.Y < msg.Bounds.Y+msg.Bounds.H {
		t.Errorf("Plus button at y=%.1f is not under the Message field ending at y=%.1f (present %v)",
			plus.Bounds.Y, msg.Bounds.Y+msg.Bounds.H, ok)
	}
	if delta := plus.Bounds.X - msg.Bounds.X; delta < -2 || delta > 8 {
		t.Errorf("Plus button at x=%.1f is not at the composer's left edge x=%.1f", plus.Bounds.X, msg.Bounds.X)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPlusMenuOpensAndCloses checks the Plus menu: closed before
// the button is clicked, opened beside the Plus button (above it, as the
// composer sits at the window's bottom edge) with its Attachments row and,
// inside the Attachments submenu, the Upload file or image item; closed by
// Escape and by a click outside, and closed when Upload is chosen — choosing
// it opens the file picker, and dismissing the picker changes nothing.
func TestShellChatPlusMenuOpensAndCloses(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	plus := plusButton(t, f.tt)
	if _, ok := f.tt.AccessByRole(ui.RoleButton, attachmentsActionLabel); ok {
		t.Errorf("Plus menu item shown before the Plus button is clicked; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel); ok {
		t.Errorf("Upload item shown before the Plus button is clicked; texts %q", f.tt.Texts())
	}

	if err := f.tt.Click(plusActionLabel); err != nil {
		t.Fatalf("click Plus: %v", err)
	}
	item, ok := f.tt.AccessByRole(ui.RoleButton, attachmentsActionLabel)
	if !ok {
		t.Fatalf("Plus menu item %q missing after clicking Plus; texts %q", attachmentsActionLabel, f.tt.Texts())
	}
	if item.Disabled {
		t.Errorf("Attachments item is disabled: %+v", item)
	}
	if item.Bounds.Y+item.Bounds.H > plus.Bounds.Y+1 {
		t.Errorf("Plus menu item at y=%.1f..%.1f is not above the Plus button starting at y=%.1f",
			item.Bounds.Y, item.Bounds.Y+item.Bounds.H, plus.Bounds.Y)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel); ok {
		t.Errorf("Upload item shown before the Attachments submenu opens; texts %q", f.tt.Texts())
	}

	// The Attachments submenu opens beside its row with the Upload file or
	// image item, enabled.
	if err := f.tt.Click(attachmentsActionLabel); err != nil {
		t.Fatalf("click %q: %v", attachmentsActionLabel, err)
	}
	upload, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel)
	if !ok {
		t.Fatalf("Upload item %q missing after opening Attachments; texts %q", uploadActionLabel, f.tt.Texts())
	}
	if upload.Disabled {
		t.Errorf("Upload file or image item is disabled: %+v", upload)
	}

	// Escape closes the submenu first, then the menu itself.
	f.tt.Key(0, ui.KeyEscape)
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel); ok {
		t.Errorf("Attachments submenu still open after Escape; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, attachmentsActionLabel); !ok {
		t.Errorf("Plus menu closed by the Escape that closed its submenu; texts %q", f.tt.Texts())
	}
	f.tt.Key(0, ui.KeyEscape)
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, attachmentsActionLabel); ok {
		t.Errorf("Plus menu still open after Escape; texts %q", f.tt.Texts())
	}

	// Clicking outside the menu closes it.
	if err := f.tt.Click(plusActionLabel); err != nil {
		t.Fatalf("click Plus again: %v", err)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, attachmentsActionLabel); !ok {
		t.Fatalf("Plus menu item missing after the second click; texts %q", f.tt.Texts())
	}
	f.tt.ClickAt(ui.Point{X: 1200, Y: 30})
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, attachmentsActionLabel); ok {
		t.Errorf("Plus menu still open after a click outside; texts %q", f.tt.Texts())
	}

	// Choosing Upload file or image closes the menu and opens the file
	// picker; dismissing the picker changes nothing.
	picker := &uploadPicker{}
	useUploadPicker(f, picker)
	chooseUpload(t, f)
	eventually(t, f.tt, "the file picker to be asked", func() bool { return picker.count() == 1 })
	if _, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel); ok {
		t.Errorf("Attachments submenu still open after choosing Upload file or image; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, attachmentsActionLabel); ok {
		t.Errorf("Plus menu still open after choosing Upload file or image; texts %q", f.tt.Texts())
	}
	f.tt.Frame()
	if f.tt.HasText("Uploading…") {
		t.Errorf("a chip shown after a dismissed picker; texts %q", f.tt.Texts())
	}
	if got := len(f.sh.chatUploadList.Peek()); got != 0 {
		t.Errorf("uploads after a dismissed picker = %d, want 0", got)
	}
	if got := len(f.stub.FilesRequests()); got != 0 {
		t.Errorf("files requests after a dismissed picker = %d, want 0", got)
	}
	if f.tt.HasText("Could not upload") || f.tt.HasText("Could not choose") {
		t.Errorf("an error line shown after a dismissed picker; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatUploadShowsChipThenRemove checks uploading files from the
// Plus menu: while an upload is in flight its chip above the Message field
// shows the file's name with "Uploading…" and no Remove button; each chosen
// file is uploaded with the generated files client (POST /api/v1/files,
// multipart body with the file under Bearer auth); once uploaded the chip
// shows the uploaded file's name with a Remove button named "Remove <name>"
// that drops it, leaving the other uploads.
func TestShellChatUploadShowsChipThenRemove(t *testing.T) {
	notes := uploadTempFile(t, "notes.txt", "hello notes")
	picture := uploadTempFile(t, "picture.png", "png-bytes")
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.HoldFiles()
	})
	t.Cleanup(f.stub.ReleaseFiles)
	openChat(t, f, "Researcher")
	picker := &uploadPicker{}
	useUploadPicker(f, picker)
	picker.set(notes, picture)

	chooseUpload(t, f)

	// Both files show uploading chips above the Message field.
	eventually(t, f.tt, "the uploading chips", func() bool {
		return exactTextCount(f.tt, "notes.txt") == 1 &&
			exactTextCount(f.tt, "picture.png") == 1 &&
			exactTextCount(f.tt, uploadInFlightText) == 2
	})
	if got := len(buttonsWithPrefix(f.tt, "Remove ")); got != 0 {
		t.Errorf("Remove buttons for uploads in flight = %d, want 0", got)
	}
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message field missing; texts %q", f.tt.Texts())
	}
	chipBox, ok := f.tt.Find("notes.txt")
	if !ok {
		t.Fatalf("no box for the notes.txt chip; texts %q", f.tt.Texts())
	}
	if chipBox.Y+chipBox.H > msg.Bounds.Y {
		t.Errorf("chip at y=%.1f..%.1f is not above the Message field starting at y=%.1f",
			chipBox.Y, chipBox.Y+chipBox.H, msg.Bounds.Y)
	}

	// Each chosen file went to POST /api/v1/files as multipart with the
	// file part, under the access token.
	eventually(t, f.tt, "the upload requests in flight", func() bool {
		return len(f.stub.FilesRequests()) == 2
	})
	reqs := f.stub.FilesRequests()
	if len(reqs) != 2 {
		t.Fatalf("files requests in flight = %d, want 2", len(reqs))
	}
	for i, req := range reqs {
		if req.Method != "POST" || req.Path != "/api/v1/files" {
			t.Errorf("upload %d = %s %s, want POST /api/v1/files", i, req.Method, req.Path)
		}
		if !strings.HasPrefix(req.ContentType, "multipart/form-data; boundary=") {
			t.Errorf("upload %d Content-Type = %q, want multipart/form-data with a boundary", i, req.ContentType)
		}
		if req.Authorization != "Bearer "+sessiontest.AccessToken {
			t.Errorf("upload %d Authorization = %q, want Bearer %s", i, req.Authorization, sessiontest.AccessToken)
		}
	}
	uploads := map[string]sessiontest.FilesRequest{}
	for _, req := range reqs {
		uploads[req.Name] = req
	}
	if req, ok := uploads["notes.txt"]; !ok || string(req.Content) != "hello notes" || req.Size != len("hello notes") {
		t.Errorf("notes.txt upload = %+v, want the chosen file's content", req)
	}
	if req, ok := uploads["picture.png"]; !ok || string(req.Content) != "png-bytes" {
		t.Errorf("picture.png upload = %+v, want the chosen file's content", req)
	}

	// Once the server answers, each chip shows the uploaded file's name
	// with its Remove button.
	f.stub.ReleaseFiles()
	for _, name := range []string{"notes.txt", "picture.png"} {
		waitUploadedChip(t, f, name)
	}
	if got := exactTextCount(f.tt, uploadInFlightText); got != 0 {
		t.Errorf("Uploading… texts after the uploads finished = %d, want 0; texts %q", got, f.tt.Texts())
	}
	if got := len(f.stub.FilesRequests()); got != 2 {
		t.Errorf("files requests after the uploads = %d, want 2", got)
	}

	// Removing a chip drops that upload and leaves the other.
	if err := f.tt.Click("Remove notes.txt"); err != nil {
		t.Fatalf("click Remove notes.txt: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove notes.txt"); ok {
		t.Errorf("Remove notes.txt still shown after clicking it")
	}
	if f.tt.HasExactText("notes.txt") {
		t.Errorf("notes.txt chip still shown after removing it; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove picture.png"); !ok {
		t.Errorf("picture.png chip lost when notes.txt was removed; texts %q", f.tt.Texts())
	}
	if got := len(f.sh.chatUploadList.Peek()); got != 1 {
		t.Errorf("uploads after removing one = %d, want 1", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatUploadFailureShowsErrorLine checks a failed upload: its chip
// leaves, the chat's upload error line names the file and the failure, and
// the uploads already made stay; a later successful upload clears the error
// line, and a file that cannot be read fails the same way.
func TestShellChatUploadFailureShowsErrorLine(t *testing.T) {
	good := uploadTempFile(t, "good.txt", "good")
	bad := uploadTempFile(t, "bad.txt", "bad")
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	openChat(t, f, "Researcher")
	picker := &uploadPicker{}
	useUploadPicker(f, picker)

	// One file uploaded first: its chip stays when a later upload fails.
	picker.set(good)
	chooseUpload(t, f)
	waitUploadedChip(t, f, "good.txt")

	// The server fails the next upload.
	f.stub.FailFiles(500, "the storage is down")
	picker.set(bad)
	chooseUpload(t, f)
	eventually(t, f.tt, "the upload error line", func() bool {
		return f.tt.HasText("Could not upload bad.txt")
	})
	for _, want := range []string{"Could not upload bad.txt", "HTTP 500", "the storage is down"} {
		if !f.tt.HasText(want) {
			t.Errorf("upload error line does not show %q; texts %q", want, f.tt.Texts())
		}
	}
	if f.tt.HasExactText("bad.txt") {
		t.Errorf("bad.txt chip still shown after its upload failed; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove bad.txt"); ok {
		t.Errorf("Remove bad.txt shown for a failed upload")
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove good.txt"); !ok {
		t.Errorf("good.txt chip lost when bad.txt failed; texts %q", f.tt.Texts())
	}
	if got := len(f.sh.chatUploadList.Peek()); got != 1 {
		t.Errorf("uploads after the failure = %d, want 1 (good.txt)", got)
	}
	if got := len(f.stub.FilesRequests()); got != 2 {
		t.Errorf("files requests = %d, want 2", got)
	}

	// A chosen file that cannot be read fails the same way.
	missing := filepath.Join(t.TempDir(), "missing.txt")
	picker.set(missing)
	chooseUpload(t, f)
	eventually(t, f.tt, "the upload error line for an unreadable file", func() bool {
		return f.tt.HasText("Could not upload missing.txt")
	})
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove missing.txt"); ok {
		t.Errorf("Remove missing.txt shown for a file that could not be read")
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove good.txt"); !ok {
		t.Errorf("good.txt chip lost when missing.txt failed; texts %q", f.tt.Texts())
	}

	// The server recovers: the next pick clears the error line and adds its
	// chip.
	f.stub.FailFiles(0, "")
	another := uploadTempFile(t, "another.txt", "another")
	picker.set(another)
	chooseUpload(t, f)
	waitUploadedChip(t, f, "another.txt")
	if f.tt.HasText("Could not upload") {
		t.Errorf("upload error line still shown after the next pick; texts %q", f.tt.Texts())
	}
	if got := len(f.sh.chatUploadList.Peek()); got != 2 {
		t.Errorf("uploads after the next pick = %d, want 2 (good.txt and another.txt)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatUpload401RefreshesAndRetries checks the 401 path of an
// upload: the files route refuses the stored token, the auth service
// refreshes it once, and the retried upload succeeds.
func TestShellChatUpload401RefreshesAndRetries(t *testing.T) {
	file := uploadTempFile(t, "report.txt", "report")
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.RequireFilesToken(sessiontest.NewAccessToken)
	})
	openChat(t, f, "Researcher")
	picker := &uploadPicker{}
	useUploadPicker(f, picker)
	picker.set(file)
	chooseUpload(t, f)
	waitUploadedChip(t, f, "report.txt")

	reqs := f.stub.FilesRequests()
	if len(reqs) != 2 {
		t.Fatalf("files requests = %d, want 2 (401 then retry)", len(reqs))
	}
	if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken ||
		reqs[1].Authorization != "Bearer "+sessiontest.NewAccessToken {
		t.Errorf("upload Authorization headers = %q then %q, want the stored then the refreshed token",
			reqs[0].Authorization, reqs[1].Authorization)
	}
	if forms := f.stub.TokenForms(); len(forms) != 1 {
		t.Errorf("token endpoint called %d times, want one refresh", len(forms))
	}
	if f.tt.HasText("Could not upload") {
		t.Errorf("upload error line shown after the refreshed upload succeeded; texts %q", f.tt.Texts())
	}
}

// TestShellChatUploadsBelongToTheirConversation checks that uploads belong
// to the conversation whose composer chose them like drafts: switching
// conversations and back restores each conversation's uploads, a new chat
// has its own, and nothing is written to drafts.json.
func TestShellChatUploadsBelongToTheirConversation(t *testing.T) {
	f := draftFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	picker := &uploadPicker{}
	useUploadPicker(f, picker)

	// A new chat's upload.
	picker.set(uploadTempFile(t, "new-chat.txt", "new chat file"))
	chooseUpload(t, f)
	waitUploadedChip(t, f, "new-chat.txt")

	// First chat's upload.
	openConversation(t, f, "First chat")
	if f.tt.HasExactText("new-chat.txt") {
		t.Errorf("the new chat's upload shown in First chat; texts %q", f.tt.Texts())
	}
	typeComposer(t, f, "a draft for First chat")
	picker.set(uploadTempFile(t, "first.txt", "first file"))
	chooseUpload(t, f)
	waitUploadedChip(t, f, "first.txt")

	// Second chat's upload.
	openConversation(t, f, "Second chat")
	if f.tt.HasExactText("first.txt") || f.tt.HasExactText("new-chat.txt") {
		t.Errorf("another conversation's upload shown in Second chat; texts %q", f.tt.Texts())
	}
	picker.set(uploadTempFile(t, "second.txt", "second file"))
	chooseUpload(t, f)
	waitUploadedChip(t, f, "second.txt")

	// Switching back restores each conversation's uploads.
	openConversation(t, f, "First chat")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove first.txt"); !ok {
		t.Errorf("First chat's upload not restored; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("second.txt") || f.tt.HasExactText("new-chat.txt") {
		t.Errorf("another conversation's upload shown in First chat; texts %q", f.tt.Texts())
	}
	openConversation(t, f, "Second chat")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove second.txt"); !ok {
		t.Errorf("Second chat's upload not restored; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove new-chat.txt"); !ok {
		t.Errorf("the new chat's upload not restored; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("first.txt") || f.tt.HasExactText("second.txt") {
		t.Errorf("another conversation's upload shown in the new chat; texts %q", f.tt.Texts())
	}

	// Uploads are in memory only: drafts.json holds the draft text and no
	// upload.
	data, err := os.ReadFile(f.sh.draftsPath)
	if err != nil {
		t.Fatalf("read drafts.json: %v", err)
	}
	if !strings.Contains(string(data), "a draft for First chat") {
		t.Errorf("drafts.json %s does not hold the draft text", data)
	}
	for _, name := range []string{"new-chat.txt", "first.txt", "second.txt"} {
		if strings.Contains(string(data), name) {
			t.Errorf("drafts.json %s mentions the upload %q; uploads stay in memory", data, name)
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatSendWithUploadsSavesFilesAndShowsNames checks sending a
// message with uploaded files: the user message saved through
// message.createMessage carries the uploaded files' ids in its files array,
// the sent message shows each attachment's file name under its text, the
// composer's chips are cleared by the send, the chat request body is
// unchanged, and another conversation's uploads stay.
func TestShellChatSendWithUploadsSavesFilesAndShowsNames(t *testing.T) {
	f := draftFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("Got it.")
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	picker := &uploadPicker{}
	useUploadPicker(f, picker)

	// Second chat gets its own upload, which First chat's send must leave.
	openConversation(t, f, "Second chat")
	picker.set(uploadTempFile(t, "second.txt", "second file"))
	chooseUpload(t, f)
	waitUploadedChip(t, f, "second.txt")

	// First chat uploads two files and sends them with a message.
	openConversation(t, f, "First chat")
	notes := uploadTempFile(t, "notes.txt", "notes content")
	report := uploadTempFile(t, "report.pdf", "pdf content")
	picker.set(notes, report)
	chooseUpload(t, f)
	waitUploadedChip(t, f, "notes.txt")
	waitUploadedChip(t, f, "report.pdf")
	typeComposer(t, f, "Here are the files")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, f.tt, "the saved user message and the reply", func() bool {
		return len(trpcRequestsFor(f.stub, "message.createMessage")) == 2 &&
			!f.sh.chatStreaming.Peek() && f.tt.HasText("Got it.")
	})

	// The user message saved through message.createMessage carries the
	// uploaded files' ids in its files array; the reply carries none.
	inputs := createMessageInputs(t, f.stub)
	if len(inputs) != 2 {
		t.Fatalf("message.createMessage inputs = %d, want 2 (the user message and the reply)", len(inputs))
	}
	userInput := inputs[0]
	if userInput["role"] != "user" || userInput["content"] != "Here are the files" {
		t.Fatalf("user message input = %v, want role user and the sent text", userInput)
	}
	files, ok := userInput["files"].([]any)
	if !ok {
		t.Fatalf("user message files = %v (%T), want an array of the uploaded file ids", userInput["files"], userInput["files"])
	}
	wantFiles := []any{
		sessiontest.FileId("notes.txt"),
		sessiontest.FileId("report.pdf"),
	}
	if !slices.Equal(files, wantFiles) {
		t.Errorf("user message files = %v, want %v", files, wantFiles)
	}
	if _, ok := inputs[1]["files"]; ok {
		t.Errorf("assistant message input carries files: %v", inputs[1]["files"])
	}

	// The sent user message shows each attachment's file name under its
	// text.
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message field missing; texts %q", f.tt.Texts())
	}
	textBox, ok := f.tt.Find("Here are the files")
	if !ok {
		t.Fatalf("no box for the sent text; texts %q", f.tt.Texts())
	}
	for _, name := range []string{"notes.txt", "report.pdf"} {
		box, ok := f.tt.Find(name)
		if !ok {
			t.Fatalf("attachment name %q not shown under the sent message; texts %q", name, f.tt.Texts())
		}
		if box.Y < textBox.Y+textBox.H-1 {
			t.Errorf("attachment name %q at y=%.1f is not under the message text ending at y=%.1f",
				name, box.Y, textBox.Y+textBox.H)
		}
		if box.Y+box.H > msg.Bounds.Y+msg.Bounds.H+40 {
			t.Errorf("attachment name %q at y=%.1f is not in the message bubble above the composer", name, box.Y)
		}
	}

	// The send cleared the composer's uploads.
	if got := len(f.sh.chatUploadList.Peek()); got != 0 {
		t.Errorf("uploads shown after Send = %d, want 0", got)
	}
	if got := len(buttonsWithPrefix(f.tt, "Remove ")); got != 0 {
		t.Errorf("upload chips after Send = %d, want 0; texts %q", got, f.tt.Texts())
	}

	// The chat stream request body is unchanged: no files in it, and the
	// user message in it carries only its role and content.
	calls := f.stub.ChatRequests()
	if len(calls) != 1 {
		t.Fatalf("chat requests = %d, want 1", len(calls))
	}
	keys, err := sortedJSONKeys(calls[0].Body)
	if err != nil {
		t.Fatalf("decode chat body %s: %v", calls[0].Body, err)
	}
	wantKeys := []string{"messages", "model", "provider", "stream", "temperature"}
	if !slices.Equal(keys, wantKeys) {
		t.Errorf("chat request body keys = %v, want %v (unchanged)", keys, wantKeys)
	}
	var body struct {
		Messages []json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(calls[0].Body, &body); err != nil {
		t.Fatalf("decode chat body %s: %v", calls[0].Body, err)
	}
	if len(body.Messages) == 0 {
		t.Fatalf("chat request carries no messages: %s", calls[0].Body)
	}
	sent, err := sortedJSONKeys(body.Messages[len(body.Messages)-1])
	if err != nil {
		t.Fatalf("decode the sent message %s: %v", body.Messages[len(body.Messages)-1], err)
	}
	if !slices.Equal(sent, []string{"content", "role"}) {
		t.Errorf("the sent message in the chat request has keys %v, want only role and content", sent)
	}

	// First chat's uploads are gone; Second chat's upload stayed.
	openConversation(t, f, "Second chat")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove second.txt"); !ok {
		t.Errorf("Second chat's upload lost after First chat's send; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("notes.txt") || f.tt.HasExactText("report.pdf") {
		t.Errorf("First chat's sent uploads shown in Second chat; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatUploadsClearedWithTheConversation checks clearing a
// conversation (F-078) clears that conversation's uploads while other
// conversations' uploads stay.
func TestShellChatUploadsClearedWithTheConversation(t *testing.T) {
	f := draftFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	picker := &uploadPicker{}
	useUploadPicker(f, picker)

	openConversation(t, f, "First chat")
	picker.set(uploadTempFile(t, "first.txt", "first file"))
	chooseUpload(t, f)
	waitUploadedChip(t, f, "first.txt")

	openConversation(t, f, "Second chat")
	picker.set(uploadTempFile(t, "second.txt", "second file"))
	chooseUpload(t, f)
	waitUploadedChip(t, f, "second.txt")

	// Clearing First chat clears its uploads.
	openConversation(t, f, "First chat")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove first.txt"); !ok {
		t.Fatalf("First chat's upload missing before clearing; texts %q", f.tt.Texts())
	}
	openClearDialog(t, f.tt)
	confirmClear(t, f.tt)
	waitCleared(t, f, "Researcher")

	if f.tt.HasExactText("first.txt") {
		t.Errorf("the cleared conversation's upload still shown; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove first.txt"); ok {
		t.Errorf("Remove first.txt still shown after Clear")
	}
	if got := len(f.sh.chatUploadList.Peek()); got != 0 {
		t.Errorf("uploads shown after Clear = %d, want 0", got)
	}

	// Other conversations' uploads stay: Second chat keeps its chip.
	waitConversations(t, f, "Second chat")
	if f.tt.HasExactText("First chat") {
		t.Errorf("First chat still listed after Clear; texts %q", f.tt.Texts())
	}
	openConversation(t, f, "Second chat")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove second.txt"); !ok {
		t.Errorf("Second chat's upload lost when First chat was cleared; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("first.txt") {
		t.Errorf("the cleared conversation's upload shown in Second chat; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatUploadsRestoredAcrossAgentSwitch checks that uploads belong
// to their conversation like drafts across closing and reopening the chat:
// opening another agent's chat shows none of the previous agent's uploads,
// and returning to the agent and its conversations restores their own
// uploads.
func TestShellChatUploadsRestoredAcrossAgentSwitch(t *testing.T) {
	f := draftFixture(t, nil)
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	picker := &uploadPicker{}
	useUploadPicker(f, picker)

	picker.set(uploadTempFile(t, "new-chat.txt", "new chat file"))
	chooseUpload(t, f)
	waitUploadedChip(t, f, "new-chat.txt")
	openConversation(t, f, "First chat")
	picker.set(uploadTempFile(t, "first.txt", "first file"))
	chooseUpload(t, f)
	waitUploadedChip(t, f, "first.txt")

	// Another agent's chat never shows Researcher's uploads.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents", func() bool {
		return f.tt.HasExactText("Researcher") && f.tt.HasExactText("Writer")
	})
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("open Writer: %v", err)
	}
	eventually(t, f.tt, "Writer's conversations", func() bool { return f.tt.HasExactText("Third chat") })
	if f.tt.HasExactText("first.txt") || f.tt.HasExactText("new-chat.txt") {
		t.Errorf("Researcher's uploads shown in Writer's chat; texts %q", f.tt.Texts())
	}
	picker.set(uploadTempFile(t, "third.txt", "third new chat file"))
	chooseUpload(t, f)
	waitUploadedChip(t, f, "third.txt")
	openConversation(t, f, "Third chat")
	picker.set(uploadTempFile(t, "third-chat.txt", "third chat file"))
	chooseUpload(t, f)
	waitUploadedChip(t, f, "third-chat.txt")

	// Reopening Researcher restores its active tab — First chat with its
	// upload — without Writer's; its new chat keeps its own upload.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents again: %v", err)
	}
	eventually(t, f.tt, "the agents", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("reopen Researcher: %v", err)
	}
	waitConversations(t, f, "First chat", "Second chat")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove first.txt"); !ok {
		t.Errorf("First chat's upload not restored on reopening Researcher; texts %q", f.tt.Texts())
	}
	for _, other := range []string{"new-chat.txt", "third.txt", "third-chat.txt"} {
		if f.tt.HasExactText(other) {
			t.Errorf("another conversation's upload %q shown in First chat; texts %q", other, f.tt.Texts())
		}
	}
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat after reopening Researcher: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove new-chat.txt"); !ok {
		t.Errorf("Researcher's new-chat upload not restored; texts %q", f.tt.Texts())
	}
	for _, other := range []string{"first.txt", "third.txt", "third-chat.txt"} {
		if f.tt.HasExactText(other) {
			t.Errorf("another conversation's upload %q shown in Researcher's new chat; texts %q", other, f.tt.Texts())
		}
	}
	openConversation(t, f, "First chat")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove first.txt"); !ok {
		t.Errorf("First chat's upload not restored; texts %q", f.tt.Texts())
	}

	// Writer's restored tab is its saved conversation with its upload;
	// its new chat keeps its own.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents a third time: %v", err)
	}
	eventually(t, f.tt, "the agents", func() bool { return f.tt.HasExactText("Writer") })
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("reopen Writer: %v", err)
	}
	eventually(t, f.tt, "Writer's conversations", func() bool { return f.tt.HasExactText("Third chat") })
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove third-chat.txt"); !ok {
		t.Errorf("Third chat's upload not restored on reopening Writer; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("third.txt") {
		t.Errorf("Writer's new-chat upload shown in Third chat; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat after reopening Writer: %v", err)
	}
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove third.txt"); !ok {
		t.Errorf("Writer's new-chat upload not restored; texts %q", f.tt.Texts())
	}
	openConversation(t, f, "Third chat")
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Remove third-chat.txt"); !ok {
		t.Errorf("Third chat's upload not restored; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("first.txt") || f.tt.HasExactText("new-chat.txt") {
		t.Errorf("Researcher's uploads shown in Writer's chat; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatUploadZeroState checks the composer with no files chosen and
// the Plus menu closed: the Plus button, Message field, Clear and Model chip
// and Send show as before, with no upload chip, no Remove button, no upload
// error line, no Plus menu and no upload request.
func TestShellChatUploadZeroState(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	openChat(t, f, "Researcher")

	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok {
		t.Errorf("Message field missing; texts %q", f.tt.Texts())
	}
	plus := plusButton(t, f.tt)
	if plus.Disabled {
		t.Errorf("Plus button disabled in the ready composer: %+v", plus)
	}
	if _, ok := clearButton(f.tt); !ok {
		t.Errorf("Clear button missing; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Model"); !ok {
		t.Errorf("Model chip missing; texts %q", f.tt.Texts())
	}
	send, ok := f.tt.AccessByRole(ui.RoleButton, "Send")
	if !ok {
		t.Fatalf("Send button missing; texts %q", f.tt.Texts())
	}
	if !send.Disabled {
		t.Errorf("Send enabled with an empty composer: %+v", send)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel); ok {
		t.Errorf("Plus menu shown with nothing clicked; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText(uploadActionLabel) {
		t.Errorf("Plus menu item shown with the menu closed; texts %q", f.tt.Texts())
	}
	if f.tt.HasText(uploadInFlightText) {
		t.Errorf("an upload chip shown with no files chosen; texts %q", f.tt.Texts())
	}
	if got := len(buttonsWithPrefix(f.tt, "Remove ")); got != 0 {
		t.Errorf("upload Remove buttons with no files chosen = %d, want 0", got)
	}
	if f.tt.HasText("Could not upload") {
		t.Errorf("upload error line shown with no files chosen; texts %q", f.tt.Texts())
	}
	if got := len(f.sh.chatUploadList.Peek()); got != 0 {
		t.Errorf("uploads shown with no files chosen = %d, want 0", got)
	}
	if got := len(f.sh.chatUploads); got != 0 {
		t.Errorf("conversations holding uploads with no files chosen = %d, want 0", got)
	}
	if got := len(f.stub.FilesRequests()); got != 0 {
		t.Errorf("files requests with no files chosen = %d, want 0", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatPlusDisabledWhileComposerDisabled checks that the Plus
// button is disabled while the composer is disabled — a selected
// conversation's messages loading — opens no menu when clicked, and is
// enabled again once the messages arrive.
func TestShellChatPlusDisabledWhileComposerDisabled(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.HoldMessages()
	})
	t.Cleanup(f.stub.ReleaseMessages)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the loading composer", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && msg.Disabled
	})
	plus := plusButton(t, f.tt)
	if !plus.Disabled {
		t.Errorf("Plus button = %+v, want disabled while the composer is disabled", plus)
	}
	_ = f.tt.Click(plusActionLabel)
	f.tt.Frame()
	if _, ok := f.tt.AccessByRole(ui.RoleButton, uploadActionLabel); ok {
		t.Errorf("Plus menu opened while the composer is disabled; texts %q", f.tt.Texts())
	}

	f.stub.ReleaseMessages()
	eventually(t, f.tt, "the enabled Plus button", func() bool {
		btn := plusButton(t, f.tt)
		return !btn.Disabled
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
