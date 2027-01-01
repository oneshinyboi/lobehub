package shell

import (
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// testerEpoch is the clock a new ui.Tester starts at (ui.NewTester's default
// Now), before its frames move it on.
var testerEpoch = time.Unix(1_000_000, 0)

// messagesAccess returns the accessible info of the elements inside the
// Messages list: the message rows and what they show.
func messagesAccess(tt *ui.Tester) []ui.AccessInfo {
	list, ok := tt.AccessByRole(ui.RoleList, "Messages")
	if !ok {
		return nil
	}
	var out []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Bounds.X >= list.Bounds.X && a.Bounds.Y >= list.Bounds.Y && a.Bounds.Y <= list.Bounds.Y+list.Bounds.H {
			out = append(out, a)
		}
	}
	return out
}

// messagesText returns the text nodes of the Messages list showing s, top to
// bottom then left to right.
func messagesText(tt *ui.Tester, s string) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, a := range messagesAccess(tt) {
		if a.Role == ui.RoleText && a.Name == s {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, byPosition)
	return out
}

// TestActivityTime checks the message time wording against LobeHub's
// formatActivityTime: relative within 24 hours with dayjs's thresholds and
// wording, the date after that — "Apr 29" within the same year, "Apr 29,
// 2025" in another — and the full local timestamp as the tooltip.
func TestActivityTime(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.Local)
	cases := []struct {
		name string
		at   time.Time
		text string
	}{
		{name: "just now", at: now.Add(-10 * time.Second), text: "a few seconds ago"},
		{name: "under a minute", at: now.Add(-60 * time.Second), text: "a minute ago"},
		{name: "a minute and a half", at: now.Add(-90 * time.Second), text: "2 minutes ago"},
		{name: "minutes", at: now.Add(-5 * time.Minute), text: "5 minutes ago"},
		{name: "about an hour", at: now.Add(-70 * time.Minute), text: "an hour ago"},
		{name: "hours", at: now.Add(-3 * time.Hour), text: "3 hours ago"},
		{name: "almost a day", at: now.Add(-23 * time.Hour), text: "a day ago"},
		{name: "same year date", at: time.Date(2026, 4, 29, 9, 0, 0, 0, time.Local), text: "Apr 29"},
		{name: "other year date", at: time.Date(2025, 4, 29, 9, 0, 0, 0, time.Local), text: "Apr 29, 2025"},
		{name: "ahead", at: now.Add(5 * time.Minute), text: "in 5 minutes"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			text, title := activityTime(tc.at, now)
			if text != tc.text {
				t.Errorf("activityTime text = %q, want %q", text, tc.text)
			}
			if want := tc.at.Format("2006-01-02 15:04:05"); title != want {
				t.Errorf("activityTime title = %q, want %q", title, want)
			}
		})
	}
	if text, title := activityTime(time.Time{}, now); text != "" || title != "" {
		t.Errorf("activityTime of the zero time = %q / %q, want both empty", text, title)
	}
}

// TestShellChatMessageHeaders checks the header row above each message: the
// assistant's messages show the agent's circular avatar, its display name
// and the message's time on the left; the user's own show the signed-in
// user's name and the message's time on the right. The time is LobeHub's
// activity time — "a few seconds ago" for a message just sent — with the
// full local timestamp of the message as its tooltip, and every header row
// sits above the message's body.
func TestShellChatMessageHeaders(t *testing.T) {
	picked := "agent-avatar:cat:red"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetUser(sessiontest.User{FullName: "Diamond"})
		agent := chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful.")
		agent.Avatar = &picked
		s.SetAgents(agent)
		s.SetLobeChatDeltas(sessiontest.ChatDelta{Content: "The **answer**."})
	})
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the reply to finish", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("The answer.")
	})
	list, ok := f.tt.AccessByRole(ui.RoleList, "Messages")
	if !ok {
		t.Fatalf("Messages list missing; texts %q", f.tt.Texts())
	}

	// The assistant header: the agent's name and the time on the left of the
	// message column, above the answer.
	names := messagesText(f.tt, "Researcher")
	if len(names) != 1 {
		t.Fatalf("agent name texts in the Messages list = %d, want 1; access %+v", len(names), messagesAccess(f.tt))
	}
	name := names[0]
	if name.Bounds.X > list.Bounds.X+list.Bounds.W/2 {
		t.Errorf("assistant name at x=%.1f is not on the left of the Messages list %+v", name.Bounds.X, list.Bounds)
	}
	answers := messagesText(f.tt, "The answer.")
	if len(answers) != 1 {
		t.Fatalf("answer texts in the Messages list = %d, want 1; texts %q", len(answers), f.tt.Texts())
	}
	if name.Bounds.Y >= answers[0].Bounds.Y {
		t.Errorf("assistant name y=%.1f is not above its answer y=%.1f", name.Bounds.Y, answers[0].Bounds.Y)
	}

	// The user header: the signed-in user's name and the time on the right,
	// above the user's bubble.
	users := messagesText(f.tt, "Diamond")
	if len(users) != 1 {
		t.Fatalf("user name texts in the Messages list = %d, want 1; access %+v", len(users), messagesAccess(f.tt))
	}
	user := users[0]
	if user.Bounds.X <= list.Bounds.X+list.Bounds.W/2 {
		t.Errorf("user name at x=%.1f is not on the right of the Messages list %+v", user.Bounds.X, list.Bounds)
	}
	hellos := messagesText(f.tt, "Hello")
	var bubble ui.AccessInfo
	for _, h := range hellos {
		if h.Bounds.X > list.Bounds.X+list.Bounds.W/2 {
			bubble = h
		}
	}
	if bubble.Name == "" {
		t.Fatalf("user message text not found on the right; access %+v", messagesAccess(f.tt))
	}
	if user.Bounds.Y >= bubble.Bounds.Y {
		t.Errorf("user name y=%.1f is not above the user's message y=%.1f", user.Bounds.Y, bubble.Bounds.Y)
	}

	// Both headers carry the message's time, "a few seconds ago" for the
	// messages just sent, each after its name on the row, with the full
	// local timestamp of the message as its tooltip.
	times := messagesText(f.tt, "a few seconds ago")
	if len(times) != 2 {
		t.Fatalf("message time texts = %d, want 2 (the user's and the assistant's); access %+v", len(times), messagesAccess(f.tt))
	}
	ms := f.sh.chatMessages.Peek()
	if len(ms) != 2 {
		t.Fatalf("messages = %d, want 2", len(ms))
	}
	for i, m := range ms {
		if got, want := times[i].Description, m.createdAt.In(time.Local).Format("2006-01-02 15:04:05"); got != want {
			t.Errorf("message %d time tooltip = %q, want the message's full timestamp %q", i, got, want)
		}
	}
	if times[0].Bounds.X <= user.Bounds.X {
		t.Errorf("user time x=%.1f is not right of the user name x=%.1f", times[0].Bounds.X, user.Bounds.X)
	}
	if times[1].Bounds.X <= name.Bounds.X {
		t.Errorf("assistant time x=%.1f is not right of the assistant name x=%.1f", times[1].Bounds.X, name.Bounds.X)
	}

	// The agent's circular avatar leads the assistant header: a 24 DIP circle
	// 8 DIP left of the name, filled with the agent's colour.
	img := f.tt.Image()
	cx := int(name.Bounds.X - 8 - 20)
	cy := int(name.Bounds.Y + name.Bounds.H/2)
	if px := img.RGBAAt(cx, cy); !saturated(px) {
		t.Errorf("avatar pixel at (%d, %d) = %v, want the agent's colour", cx, cy, px)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatHistoryMessageTime checks that messages loaded from a saved
// topic show the time their server row recorded (createdAt) in their header
// — relative while within a day, the date after — with the full timestamp as
// the tooltip, and that a row the server sent no time for shows none.
func TestShellChatHistoryMessageTime(t *testing.T) {
	threeHoursAgo := testerEpoch.Add(-3 * time.Hour)
	threeDaysAgo := testerEpoch.Add(-72 * time.Hour)
	const hoursText = "3 hours ago"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetUser(sessiontest.User{FullName: "Diamond"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Saved question"), CreatedAt: threeHoursAgo.Format(time.RFC3339)},
			sessiontest.Message{Id: "m-2", Role: "assistant", Content: strptr("Saved answer"), CreatedAt: threeHoursAgo.Format(time.RFC3339)},
			sessiontest.Message{Id: "m-3", Role: "assistant", Content: strptr("Older answer"), CreatedAt: threeDaysAgo.Format(time.RFC3339)},
			sessiontest.Message{Id: "m-4", Role: "assistant", Content: strptr("Timeless answer"), NoCreatedAt: true},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the saved messages", func() bool {
		return f.tt.HasText("Saved question") && f.tt.HasText("Timeless answer")
	})

	// The two messages three hours old read "3 hours ago"; the three-day-old
	// one its date. Every time text carries its message's full timestamp as
	// its tooltip; the message with no created time shows none.
	dateText := threeDaysAgo.In(time.Local).Format("Jan 2")
	if got := len(messagesText(f.tt, hoursText)); got != 2 {
		t.Errorf("messages reading %q = %d, want 2 (the user's and the assistant's); access %+v", hoursText, got, messagesAccess(f.tt))
	}
	if got := len(messagesText(f.tt, dateText)); got != 1 {
		t.Errorf("messages reading %q = %d, want 1; access %+v", dateText, got, messagesAccess(f.tt))
	}
	gotTimes := map[string]string{}
	for _, a := range messagesAccess(f.tt) {
		if a.Role == ui.RoleText && a.Description != "" {
			gotTimes[a.Name] = a.Description
		}
	}
	wantTimes := map[string]string{
		hoursText: threeHoursAgo.In(time.Local).Format("2006-01-02 15:04:05"),
		dateText:  threeDaysAgo.In(time.Local).Format("2006-01-02 15:04:05"),
	}
	if !reflect.DeepEqual(gotTimes, wantTimes) {
		t.Errorf("message time texts and their tooltips = %v, want %v", gotTimes, wantTimes)
	}
	// Every saved message keeps its header name: the user's and the three
	// assistant replies', the timeless one included.
	if got := len(messagesText(f.tt, "Diamond")); got != 1 {
		t.Errorf("user name texts = %d, want 1", got)
	}
	if got := len(messagesText(f.tt, "Researcher")); got != 3 {
		t.Errorf("assistant name texts = %d, want 3 (one per reply)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatReasoningDurationHeader checks LobeHub's Thinking header over
// a streamed reply: while the model reasons the row reads "Thinking"; once
// the reasoning is done it reads "Deeply thought (in N seconds)" with the
// time the reasoning took, measured on the view's clock from the first
// reasoning chunk to the answer.
func TestShellChatReasoningDurationHeader(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(
			sessiontest.ChatDelta{Reasoning: "Let me think. "},
			sessiontest.ChatDelta{Content: "The answer."},
		)
		s.HoldChat()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Explain")

	// While the reasoning streams the header reads "Thinking".
	eventually(t, f.tt, "the reasoning streaming", func() bool {
		return f.tt.HasText("Let me think.") && f.tt.HasExactText("Thinking")
	})
	if rows := thinkingButtons(f.tt); len(rows) != 1 || rows[0].Name != thinkingInProgress {
		t.Fatalf("Thinking row while reasoning = %+v, want one row reading %q", rows, thinkingInProgress)
	}

	// Five seconds pass before the reasoning ends: the header then shows its
	// duration in LobeHub's wording.
	f.tt.Advance(5 * time.Second)
	f.stub.ReleaseChat()
	eventually(t, f.tt, "the reply to finish", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("The answer.")
	})
	rows := thinkingButtons(f.tt)
	if len(rows) != 1 {
		t.Fatalf("Thinking rows after the reply = %d, want 1; texts %q", len(rows), f.tt.Texts())
	}
	name := rows[0].Name
	if !strings.HasPrefix(name, thinkingDone+" (in ") || !strings.HasSuffix(name, " seconds)") {
		t.Fatalf("Thinking header after the reasoning = %q, want LobeHub's %q wording", name, "Deeply thought (in N seconds)")
	}
	seconds, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimPrefix(name, thinkingDone+" (in "), " seconds)"), 64)
	if err != nil || seconds < 5 || seconds >= 5.5 {
		t.Errorf("Thinking header = %q, want the ~5 seconds the reasoning took", name)
	}
	if !f.tt.HasExactText(name) {
		t.Errorf("Thinking header text %q not drawn; texts %q", name, f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatReasoningHeaderDoneAsAnswerStarts checks that the Thinking
// header switches to its done wording as soon as the answer starts streaming,
// before the reply itself completes.
func TestShellChatReasoningHeaderDoneAsAnswerStarts(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetLobeChatDeltas(
			sessiontest.ChatDelta{Reasoning: "A thought."},
			sessiontest.ChatDelta{Content: "The answer."},
		)
		s.HoldChatAfterStats()
	})
	t.Cleanup(f.stub.ReleaseChat)
	openChat(t, f, "Researcher")
	sendChatMessage(t, f, "Explain")
	eventually(t, f.tt, "the answer streaming before the reply ends", func() bool {
		return f.sh.chatStreaming.Peek() && f.tt.HasText("The answer.")
	})
	rows := thinkingButtons(f.tt)
	if len(rows) != 1 || !strings.HasPrefix(rows[0].Name, thinkingDone) {
		t.Errorf("Thinking header while the answer streams = %+v, want LobeHub's %q wording", rows, thinkingDone)
	}
	f.stub.ReleaseChat()
	eventually(t, f.tt, "the reply to finish", func() bool {
		return !f.sh.chatStreaming.Peek()
	})
	if rows := thinkingButtons(f.tt); len(rows) != 1 {
		t.Errorf("Thinking rows after the reply = %+v, want 1", rows)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatHistoryReplyStatsLine checks that a saved reply shows its
// stats line — the usage the server recorded and the generation speed from
// its metadata — under its actions row, as a streamed reply does, and that a
// saved reply with no stats shows none.
func TestShellChatHistoryReplyStatsLine(t *testing.T) {
	const want = "120 tokens · 42.4 tok/s · TTFT 1.25s"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1",
			sessiontest.Message{Id: "m-1", Role: "user", Content: strptr("Saved question")},
			sessiontest.Message{
				Id: "m-2", Role: "assistant", Content: strptr("Saved answer"),
				Usage:    map[string]any{"totalTokens": 120, "totalInputTokens": 70, "totalOutputTokens": 50},
				Metadata: map[string]any{"performance": map[string]any{"tps": 42.36, "ttft": 1250}},
			},
			sessiontest.Message{Id: "m-3", Role: "assistant", Content: strptr("No stats answer")},
		)
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the saved reply's stats line", func() bool {
		return f.tt.HasExactText(want) && f.tt.HasText("No stats answer")
	})
	if got := chatStatsTexts(f.tt); len(got) != 1 || got[0] != want {
		t.Errorf("stats texts = %q, want [%q] (only the reply that carries stats)", got, want)
	}
	statsBox, ok := f.tt.Find(want)
	if !ok {
		t.Fatalf("stats line %q not found; texts %q", want, f.tt.Texts())
	}
	copies := buttonsNamed(f.tt, "Copy")
	if len(copies) != 3 {
		t.Fatalf("Copy buttons = %d, want 3 (the user's and the two replies'); texts %q", len(copies), f.tt.Texts())
	}
	slices.SortFunc(copies, byPosition)
	if statsBox.Y <= copies[1].Bounds.Y {
		t.Errorf("stats line y=%.1f is not under the reply's actions row y=%.1f", statsBox.Y, copies[1].Bounds.Y)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
