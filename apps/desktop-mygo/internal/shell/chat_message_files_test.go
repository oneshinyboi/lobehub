package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// chatFileNames returns the names of the message's attachments, in order.
func chatFileNames(files []chatFile) []string {
	if len(files) == 0 {
		return nil
	}
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.name)
	}
	return names
}

// attachmentRect returns the box of the text showing the attachment name
// name, failing when it is not shown.
func attachmentRect(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	box, ok := tt.Find(name)
	if !ok {
		t.Fatalf("attachment name %q not shown; texts %q", name, tt.Texts())
	}
	return box
}

// assertFilesUnder checks that the attachment names appear under the message
// text text in the Messages list, one line per name, in the order given: each
// box starts below the text's box and the boxes run top to bottom in order.
func assertFilesUnder(t *testing.T, tt *ui.Tester, text string, names ...string) {
	t.Helper()
	textBox, ok := tt.Find(text)
	if !ok {
		t.Fatalf("message text %q not shown; texts %q", text, tt.Texts())
	}
	var prevY float32
	for i, name := range names {
		if !inMessagesList(tt, name) {
			t.Errorf("attachment name %q is not in the Messages list; texts %q", name, tt.Texts())
		}
		box := attachmentRect(t, tt, name)
		if box.Y < textBox.Y+textBox.H-1 {
			t.Errorf("attachment %q at y=%.1f is not under the message text %q ending at y=%.1f",
				name, box.Y, text, textBox.Y+textBox.H)
		}
		if i > 0 && box.Y <= prevY {
			t.Errorf("attachment %q at y=%.1f is not below the attachment before it at y=%.1f (fileList order)",
				name, box.Y, prevY)
		}
		prevY = box.Y
	}
}

// filePlacement returns how far the attachment name name sits under the
// bottom of the message text text and how its right edge sits relative to the
// text's right edge.
func filePlacement(t *testing.T, tt *ui.Tester, text, name string) (dy, rightEdge float32) {
	t.Helper()
	textBox, ok := tt.Find(text)
	if !ok {
		t.Fatalf("message text %q not shown; texts %q", text, tt.Texts())
	}
	box := attachmentRect(t, tt, name)
	return box.Y - (textBox.Y + textBox.H), (box.X + box.W) - (textBox.X + textBox.W)
}

// TestShellChatLoadedUserMessageShowsFileListNamesUnderText checks that a
// saved message loaded from message.getMessages with a fileList shows its
// attachment names under its text, one per attachment, in fileList order; a
// message without a fileList keeps its place and shows no attachment line.
func TestShellChatLoadedUserMessageShowsFileListNamesUnderText(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.SetMessages("t-1",
			sessiontest.Message{
				Id:      "m-1",
				Role:    "user",
				Content: strptr("Old question"),
				Files:   []string{sessiontest.FileId("notes.txt"), sessiontest.FileId("report.pdf")},
			},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Old answer")},
			sessiontest.Message{Id: "m-3", Role: "user", Content: strptr("Plain question")},
		)
	})
	openSavedTopic(t, f)
	eventually(t, f.tt, "the attachment-free message", func() bool {
		return f.tt.HasExactText("Plain question")
	})

	assertFilesUnder(t, f.tt, "Old question", "notes.txt", "report.pdf")

	ms := f.sh.chatMessages.Peek()
	if len(ms) != 3 {
		t.Fatalf("messages = %d, want 3 (the seeded messages)", len(ms))
	}
	if got := chatFileNames(ms[0].files); !slices.Equal(got, []string{"notes.txt", "report.pdf"}) {
		t.Errorf("first message files = %v, want the fileList names in order", got)
	}
	if got := chatFileNames(ms[1].files); len(got) != 0 {
		t.Errorf("assistant message without fileList carries files %v, want none", got)
	}
	if got := chatFileNames(ms[2].files); len(got) != 0 {
		t.Errorf("user message without fileList carries files %v, want none", got)
	}

	// The message without fileList renders as before: its text shows, it has
	// no attachment line under it, and the action bars are unchanged (Copy on
	// every loaded message, no Edit or Delete on loaded history).
	plainBox, ok := f.tt.Find("Plain question")
	if !ok {
		t.Fatalf("Plain question not shown; texts %q", f.tt.Texts())
	}
	for _, name := range []string{"notes.txt", "report.pdf"} {
		if box := attachmentRect(t, f.tt, name); box.Y >= plainBox.Y {
			t.Errorf("attachment %q at y=%.1f is not above the attachment-free message at y=%.1f", name, box.Y, plainBox.Y)
		}
	}
	if got := len(buttonsNamed(f.tt, "Copy")); got != 3 {
		t.Errorf("Copy buttons = %d, want 3 (one per message)", got)
	}
	if got := len(messageButtonsNamed(f.tt, "Edit")); got != 0 {
		t.Errorf("Edit buttons = %d, want 0 (loaded messages never edit)", got)
	}
	if got := len(messageButtonsNamed(f.tt, "Delete")); got != 0 {
		t.Errorf("Delete buttons = %d, want 0 (loaded messages never delete)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatLoadedAssistantMessageShowsFileListNamesUnderText checks that
// an assistant message loaded with a fileList shows its attachment names
// under its answer, one per attachment, in fileList order, lined up with the
// answer's text.
func TestShellChatLoadedAssistantMessageShowsFileListNamesUnderText(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Old question")},
			sessiontest.Message{
				Id:      "m-2",
				Role:    "assistant",
				Content: strptr("Old answer"),
				Files:   []string{sessiontest.FileId("summary.pdf"), sessiontest.FileId("sources.txt")},
			},
		)
	})
	openSavedTopic(t, f)

	assertFilesUnder(t, f.tt, "Old answer", "summary.pdf", "sources.txt")
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 {
		t.Fatalf("messages = %d, want 2 (the seeded messages)", len(ms))
	}
	if got := chatFileNames(ms[1].files); !slices.Equal(got, []string{"summary.pdf", "sources.txt"}) {
		t.Errorf("assistant message files = %v, want the fileList names in order", got)
	}
	if !ms[1].fromHistory {
		t.Errorf("assistant message fromHistory = false, want a loaded history message")
	}

	// The names line up with the answer's text on its left edge.
	answerBox, ok := f.tt.Find("Old answer")
	if !ok {
		t.Fatalf("Old answer not shown; texts %q", f.tt.Texts())
	}
	nameBox := attachmentRect(t, f.tt, "summary.pdf")
	if diff := nameBox.X - answerBox.X; diff < -1 || diff > 1 {
		t.Errorf("attachment starts at x=%.1f, %.1f px from the answer text starting at x=%.1f", nameBox.X, diff, answerBox.X)
	}
	if got := len(messageButtonsNamed(f.tt, "Edit")); got != 0 {
		t.Errorf("Edit buttons = %d, want 0 (loaded messages never edit)", got)
	}
	if got := len(buttonsNamed(f.tt, "Copy")); got != 2 {
		t.Errorf("Copy buttons = %d, want 2 (one per message)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatSentFilesShowNamesAgainAfterTopicSwitch checks the whole goal:
// a message sent with uploaded files shows its attachment names under its
// text right after sending, and switching to another conversation and back
// reloads it through message.getMessages and shows the same names in the
// same place and order again, while the other conversation's messages carry
// none.
func TestShellChatSentFilesShowNamesAgainAfterTopicSwitch(t *testing.T) {
	f := draftFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("Got it.")
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	openConversation(t, f, "First chat")
	eventually(t, f.tt, "the saved message", func() bool {
		return f.tt.HasExactText("Old question")
	})

	picker := &uploadPicker{}
	useUploadPicker(f, picker)
	picker.set(
		uploadTempFile(t, "notes.txt", "notes content"),
		uploadTempFile(t, "report.pdf", "pdf content"),
	)
	chooseUpload(t, f)
	waitUploadedChip(t, f, "notes.txt")
	waitUploadedChip(t, f, "report.pdf")
	typeComposer(t, f, "Here are the files")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, f.tt, "the saved user message and the reply", func() bool {
		return len(f.sh.chatMessages.Peek()) == 3 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Got it.") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	waitForServerIds(t, f, 3)

	// Right after sending the attachment names are under the message's text.
	assertFilesUnder(t, f.tt, "Here are the files", "notes.txt", "report.pdf")
	sentDy, sentEdge := filePlacement(t, f.tt, "Here are the files", "notes.txt")

	// Switching to another conversation shows none of them there.
	openConversation(t, f, "Second chat")
	eventually(t, f.tt, "Second chat's messages without attachments", func() bool {
		return f.tt.HasExactText("Second question") && !f.tt.HasExactText("Here are the files")
	})
	for _, name := range []string{"notes.txt", "report.pdf"} {
		if f.tt.HasExactText(name) {
			t.Errorf("First chat's attachment %q shown in Second chat; texts %q", name, f.tt.Texts())
		}
	}

	// Switching back reloads First chat through message.getMessages: the
	// saved message comes back with its names under its text again, in the
	// same order and at the same place as right after sending.
	openConversation(t, f, "First chat")
	eventually(t, f.tt, "First chat's reloaded messages", func() bool {
		return len(f.sh.chatMessages.Peek()) == 3 && !f.tt.HasExactText("Loading messages…") &&
			f.tt.HasExactText("Old question") && f.tt.HasExactText("Here are the files") &&
			f.tt.HasText("Got it.")
	})
	assertFilesUnder(t, f.tt, "Here are the files", "notes.txt", "report.pdf")
	reloadedDy, reloadedEdge := filePlacement(t, f.tt, "Here are the files", "notes.txt")
	if diff := reloadedDy - sentDy; diff < -1 || diff > 1 {
		t.Errorf("reloaded attachment sits %.1f px under the text, %.1f px right after sending", reloadedDy, sentDy)
	}
	if diff := reloadedEdge - sentEdge; diff < -1 || diff > 1 {
		t.Errorf("reloaded attachment's right edge is %.1f px from the text's, %.1f px right after sending",
			reloadedEdge, sentEdge)
	}

	ms := f.sh.chatMessages.Peek()
	if !ms[1].fromHistory || ms[1].serverId == "" {
		t.Errorf("reloaded message = %+v, want a history message carrying its server id", ms[1])
	}
	if got := chatFileNames(ms[1].files); !slices.Equal(got, []string{"notes.txt", "report.pdf"}) {
		t.Errorf("reloaded message files = %v, want the fileList names in order", got)
	}
	if got := chatFileNames(ms[0].files); len(got) != 0 {
		t.Errorf("reloaded message without fileList carries files %v, want none", got)
	}
	if got := len(messageButtonsNamed(f.tt, "Edit")); got != 0 {
		t.Errorf("Edit buttons after the reload = %d, want 0 (loaded messages never edit)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatEditAndDeleteWithFilesStillWork checks that a message sent
// with attached files keeps Edit and Delete as before: Delete removes the
// message and its attachment names and removes its saved copy through
// message.removeMessage; Edit takes the message's text into the composer,
// drops it and the reply after it — with their names — and removes their
// saved copies.
func TestShellChatEditAndDeleteWithFilesStillWork(t *testing.T) {
	f := draftFixture(t, func(s *sessiontest.Server) {
		s.SetChatChunks("Got it.")
	})
	openChat(t, f, "Researcher")
	waitConversations(t, f, "First chat", "Second chat")
	openConversation(t, f, "First chat")
	eventually(t, f.tt, "the saved message", func() bool {
		return f.tt.HasExactText("Old question")
	})

	picker := &uploadPicker{}
	useUploadPicker(f, picker)
	picker.set(
		uploadTempFile(t, "notes.txt", "notes content"),
		uploadTempFile(t, "report.pdf", "pdf content"),
	)
	chooseUpload(t, f)
	waitUploadedChip(t, f, "notes.txt")
	waitUploadedChip(t, f, "report.pdf")
	typeComposer(t, f, "Here are the files")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, f.tt, "the saved user message and the reply", func() bool {
		return len(f.sh.chatMessages.Peek()) == 3 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Got it.") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 2
	})
	waitForServerIds(t, f, 3)
	assertFilesUnder(t, f.tt, "Here are the files", "notes.txt", "report.pdf")
	ids := createMessageIds(t, f.stub) // the sent user message carrying the files, then the reply

	// Delete the user message carrying the files: it leaves the list with
	// its names, and its saved copy is removed through message.removeMessage.
	if got := len(messageButtonsNamed(f.tt, "Delete")); got != 2 {
		t.Fatalf("Delete buttons = %d, want 2 (the sent user message and the reply); texts %q", got, f.tt.Texts())
	}
	clickMessageButtonNamed(t, f.tt, "Delete", 0)
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, []messageSnapshot{
		{chat.RoleUser, "Old question"},
		{chat.RoleAssistant, "Got it."},
	}) {
		t.Errorf("messages after deleting the message with files = %+v, want Old question and the reply", got)
	}
	if inMessagesList(f.tt, "Here are the files") {
		t.Errorf("the deleted message is still shown; texts %q", f.tt.Texts())
	}
	for _, name := range []string{"notes.txt", "report.pdf"} {
		if inMessagesList(f.tt, name) {
			t.Errorf("the deleted message's attachment %q is still shown; texts %q", name, f.tt.Texts())
		}
	}
	eventually(t, f.tt, "the removed message's saved copy", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 1 &&
			len(f.stub.Messages("t-1")) == 2
	})
	if got := removeMessageIds(t, f.stub); !slices.Equal(got, []string{ids[0]}) {
		t.Errorf("removal ids = %v, want [%s] (the message that carried the files)", got, ids[0])
	}
	if got := len(f.stub.Messages("t-1")); got != 2 {
		t.Errorf("stored messages after Delete = %d, want 2 (Old question and the reply)", got)
	}

	// A second send with a file, then Edit: the message and the reply after
	// it leave the list and their saved copies, its text fills the composer
	// and its attachment names go with the removed message.
	f.stub.SetChatChunks("Second reply")
	picker.set(uploadTempFile(t, "second.txt", "second file"))
	chooseUpload(t, f)
	waitUploadedChip(t, f, "second.txt")
	typeComposer(t, f, "Second files")
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send with second.txt: %v", err)
	}
	eventually(t, f.tt, "the second saved user message and reply", func() bool {
		return len(f.sh.chatMessages.Peek()) == 4 && !f.sh.chatStreaming.Peek() &&
			f.tt.HasText("Second reply") && len(trpcRequestsFor(f.stub, "message.createMessage")) == 4
	})
	waitForServerIds(t, f, 4)
	assertFilesUnder(t, f.tt, "Second files", "second.txt")
	ids = createMessageIds(t, f.stub) // Old question's remains m-1; these are the four saved messages
	if got := len(messageButtonsNamed(f.tt, "Edit")); got != 1 {
		t.Fatalf("Edit buttons = %d, want 1 (the second sent user message); texts %q", got, f.tt.Texts())
	}
	clickMessageButtonNamed(t, f.tt, "Edit", 0)
	if got := messageSnapshots(f.sh.chatMessages.Peek()); !slices.Equal(got, []messageSnapshot{
		{chat.RoleUser, "Old question"},
		{chat.RoleAssistant, "Got it."},
	}) {
		t.Errorf("messages after Edit = %+v, want Old question and the first reply", got)
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || field.Value != "Second files" {
		t.Errorf("composer after Edit = %q (present %v), want %q", field.Value, ok, "Second files")
	}
	if !f.tt.Focused("Message") {
		t.Errorf("the composer does not have the focus after Edit")
	}
	if inMessagesList(f.tt, "Second files") || inMessagesList(f.tt, "second.txt") {
		t.Errorf("the edited message or its attachment is still shown; texts %q", f.tt.Texts())
	}
	eventually(t, f.tt, "the edited message's and reply's removals", func() bool {
		return len(trpcRequestsFor(f.stub, "message.removeMessage")) == 3 &&
			len(f.stub.Messages("t-1")) == 2
	})
	if got := removeMessageIds(t, f.stub); !slices.Equal(got, []string{ids[0], ids[2], ids[3]}) {
		t.Errorf("removal ids = %v, want [%s %s %s] (the deleted message, then the edited message and its reply)",
			got, ids[0], ids[2], ids[3])
	}
	if got := len(f.stub.Messages("t-1")); got != 2 {
		t.Errorf("stored messages after Edit = %d, want 2 (Old question and the first reply)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
