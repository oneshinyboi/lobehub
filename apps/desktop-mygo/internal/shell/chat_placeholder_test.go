package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// sendPlaceholderPlain is the composer's new-chat placeholder as plain text:
// LobeHub's sendPlaceholder without the agent-assignment hint the native app
// does not offer, with its line-break key as text.
const sendPlaceholderPlain = "Ask, create, or start a task, Press Ctrl Enter to insert a line break..."

// alternateFollowUpPlain is the composer's follow-up placeholder while a reply
// streams: LobeHub's followUpPlaceholderAlternate.queue with its key as text.
const alternateFollowUpPlain = "Follow up. Ctrl Enter to queue it instead"

// composerPlaceholder returns the Message field's accessible placeholder.
func composerPlaceholder(t *testing.T, f *sessionFixture) string {
	t.Helper()
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message field missing; texts %q", f.tt.Texts())
	}
	return msg.Placeholder
}

// placeholderKeyInField checks that the key cap named label shows inside the
// Message field's box, where the field's placeholder sits.
func placeholderKeyInField(t *testing.T, f *sessionFixture, label string) {
	t.Helper()
	key, ok := f.tt.Find(label)
	if !ok {
		t.Fatalf("placeholder key %q not shown; texts %q", label, f.tt.Texts())
	}
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message field missing; texts %q", f.tt.Texts())
	}
	if key.X < msg.Bounds.X || key.X+key.W > msg.Bounds.X+msg.Bounds.W ||
		key.Y < msg.Bounds.Y || key.Y+key.H > msg.Bounds.Y+msg.Bounds.H {
		t.Errorf("placeholder key %q at %.1f,%.1f %.1fx%.1f is outside the Message field %.1f,%.1f %.1fx%.1f",
			label, key.X, key.Y, key.W, key.H, msg.Bounds.X, msg.Bounds.Y, msg.Bounds.W, msg.Bounds.H)
	}
}

// newChatFixture opens a new chat on an agent with a configured model.
func newChatFixture(t *testing.T, configure func(*sessiontest.Server)) *sessionFixture {
	t.Helper()
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		if configure != nil {
			configure(s)
		}
	})
	openChat(t, f, "Researcher")
	return f
}

// TestShellChatComposerPlaceholderNewChat checks the composer's placeholder
// in a new chat: LobeHub's send placeholder "Ask, create, or start a task,
// Press Ctrl Enter to insert a line break...", with the line-break shortcut's
// keys drawn as key caps inside the empty Message field; typing hides it and
// clearing the field shows it again.
func TestShellChatComposerPlaceholderNewChat(t *testing.T) {
	f := newChatFixture(t, nil)

	if got := composerPlaceholder(t, f); got != sendPlaceholderPlain {
		t.Errorf("Message placeholder in a new chat = %q, want %q", got, sendPlaceholderPlain)
	}
	for _, part := range []string{"Ask, create, or start a task, Press", "to insert a line break..."} {
		if !f.tt.HasExactText(part) {
			t.Errorf("placeholder text %q not shown; texts %q", part, f.tt.Texts())
		}
	}
	placeholderKeyInField(t, f, "Ctrl")
	placeholderKeyInField(t, f, "Enter")

	// Typing hides the placeholder.
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type("Hello")
	f.tt.Frame()
	if f.tt.HasExactText("Ctrl") || f.tt.HasExactText("Enter") {
		t.Errorf("placeholder keys still shown with text in the field; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Ask, create, or start a task, Press") {
		t.Errorf("placeholder text still shown with text in the field; texts %q", f.tt.Texts())
	}

	// Clearing the field shows the placeholder again.
	f.sh.chatInput.Set("")
	f.tt.Frame()
	if !f.tt.HasExactText("Ctrl") || !f.tt.HasExactText("Enter") {
		t.Errorf("placeholder keys missing after clearing the field; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatComposerPlaceholderFollowUp checks the composer's placeholder
// in a conversation with messages: LobeHub's "Follow up.", without the
// alternate-send keys while no reply streams.
func TestShellChatComposerPlaceholderFollowUp(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	if got := composerPlaceholder(t, f); got != followUpPlaceholder {
		t.Errorf("Message placeholder in a conversation with messages = %q, want %q", got, followUpPlaceholder)
	}
	if !f.tt.HasExactText(followUpPlaceholder) {
		t.Errorf("follow-up placeholder %q not shown; texts %q", followUpPlaceholder, f.tt.Texts())
	}
	if f.tt.HasExactText("Ctrl") || f.tt.HasExactText("Enter") {
		t.Errorf("alternate-send keys shown while no reply streams; texts %q", f.tt.Texts())
	}
	if f.tt.HasExactText("Ask, create, or start a task, Press") {
		t.Errorf("new-chat placeholder shown in a conversation with messages; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatComposerPlaceholderWhileStreaming checks the composer's
// placeholder while a reply streams: the alternate send is offered, so it
// reads LobeHub's "Follow up. Ctrl Enter to queue it instead" with the keys as
// key caps, and falls back to "Follow up." once the reply finishes.
func TestShellChatComposerPlaceholderWhileStreaming(t *testing.T) {
	f := newChatFixture(t, func(s *sessiontest.Server) {
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "Working"})
		s.HoldChat()
	})
	t.Cleanup(f.stub.ReleaseChat)

	if got := composerPlaceholder(t, f); got != sendPlaceholderPlain {
		t.Fatalf("Message placeholder before the first message = %q, want %q", got, sendPlaceholderPlain)
	}
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the reply to stream", func() bool { return f.sh.chatStreaming.Peek() })
	eventually(t, f.tt, "the alternate-send placeholder", func() bool {
		return composerPlaceholder(t, f) == alternateFollowUpPlain
	})
	for _, part := range []string{"Follow up.", "to queue it instead"} {
		if !f.tt.HasExactText(part) {
			t.Errorf("alternate-send placeholder text %q not shown; texts %q", part, f.tt.Texts())
		}
	}
	placeholderKeyInField(t, f, "Ctrl")
	placeholderKeyInField(t, f, "Enter")

	// Once the reply finishes the alternate send is no longer offered: the
	// placeholder reads "Follow up." alone.
	f.stub.ReleaseChat()
	eventually(t, f.tt, "the stream to finish", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("Working")
	})
	eventually(t, f.tt, "the follow-up placeholder", func() bool {
		return composerPlaceholder(t, f) == followUpPlaceholder
	})
	if f.tt.HasExactText("Ctrl") || f.tt.HasExactText("Enter") {
		t.Errorf("alternate-send keys shown after the reply finished; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
