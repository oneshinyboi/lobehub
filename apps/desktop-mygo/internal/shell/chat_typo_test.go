package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// toolbarLabels are the formatting toolbar's buttons' accessible names, in
// the order the bar shows them: LobeHub's editor typobar labels without the
// other rich-text-only items (link, image, table and undo/redo).
var toolbarLabels = []string{
	typoBoldLabel, typoItalicLabel, typoUnderlineLabel, typoStrikeLabel,
	typoBulletedLabel, typoNumberedLabel, typoTaskLabel,
	typoQuoteLabel, typoMathLabel, typoCodeLabel, typoCodeBlockLabel,
}

// toolbarButtons returns the formatting toolbar's buttons in tree order.
func toolbarButtons(tt *ui.Tester) []ui.AccessInfo {
	var out []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && slices.Contains(toolbarLabels, a.Name) {
			out = append(out, a)
		}
	}
	return out
}

// typoToggleRow opens the Plus menu and returns its Formatting tool row.
func typoToggleRow(t *testing.T, f *sessionFixture) ui.AccessInfo {
	t.Helper()
	openPlusMenu(t, f)
	row, ok := f.tt.AccessByRole(ui.RoleSwitch, typoActionLabel)
	if !ok {
		t.Fatalf("Formatting tool row %q missing with the Plus menu open; texts %q", typoActionLabel, f.tt.Texts())
	}
	return row
}

// toggleFormattingTool opens the Plus menu and chooses its Formatting tool
// row, as a user would.
func toggleFormattingTool(t *testing.T, f *sessionFixture) {
	t.Helper()
	openPlusMenu(t, f)
	if err := f.tt.Click(typoActionLabel); err != nil {
		t.Fatalf("click %q: %v", typoActionLabel, err)
	}
	f.tt.Frame()
}

// typoFixture opens the saved conversation with the composer's formatting
// toolbar already switched on: the tests of the toolbar's buttons start
// from there.
func typoFixture(t *testing.T) *sessionFixture {
	t.Helper()
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)
	toggleFormattingTool(t, f)
	return f
}

// selectComposer sets the Message field's selection to the runes [start, end).
func selectComposer(t *testing.T, f *sessionFixture, start, end int) {
	t.Helper()
	if f.sh.chatComposer == nil {
		t.Fatalf("Message field's text area missing")
	}
	f.sh.chatComposer.SetTextSelection(start, end)
	f.tt.Frame()
}

// messageField returns the Message field's accessible info.
func messageField(t *testing.T, f *sessionFixture) ui.AccessInfo {
	t.Helper()
	msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
	if !ok {
		t.Fatalf("Message field missing; texts %q", f.tt.Texts())
	}
	return msg
}

// clickToolbar clicks the formatting toolbar's button named label.
func clickToolbar(t *testing.T, f *sessionFixture, label string) {
	t.Helper()
	if err := f.tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	f.tt.Frame()
}

// toolbarButton returns the formatting toolbar's button named label.
func toolbarButton(t *testing.T, f *sessionFixture, label string) ui.AccessInfo {
	t.Helper()
	for _, b := range toolbarButtons(f.tt) {
		if b.Name == label {
			return b
		}
	}
	t.Fatalf("toolbar button %q missing; texts %q", label, f.tt.Texts())
	return ui.AccessInfo{}
}

// TestShellChatTypoBarOffByDefault checks the composer before the Formatting
// tool is switched on: the Plus menu offers the Formatting tool row after
// its Goal item, unchecked, and no formatting toolbar shows.
func TestShellChatTypoBarOffByDefault(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	if got := toolbarButtons(f.tt); len(got) != 0 {
		t.Errorf("toolbar buttons before the Formatting tool is on = %d, want none; %+v", len(got), got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleToolbar, ""); ok {
		t.Errorf("the formatting toolbar shows before the Formatting tool is switched on; texts %q", f.tt.Texts())
	}
	row := typoToggleRow(t, f)
	if row.Checked {
		t.Errorf("Formatting tool row is checked before the toolbar is turned on: %+v", row)
	}
	if row.Disabled {
		t.Errorf("Formatting tool row is disabled: %+v", row)
	}
	if got := messageField(t, f).Value; got != "" {
		t.Errorf("Message field = %q, want empty", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTypoBarSwitchesOnAndOff checks the Formatting tool row: it
// turns the formatting toolbar on, closing the menu, and the toolbar shows
// its buttons above the Message field in the given order, ready to click;
// reopening the menu the row reads checked, and choosing it again turns the
// toolbar off.
func TestShellChatTypoBarSwitchesOnAndOff(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)

	toggleFormattingTool(t, f)
	if _, ok := f.tt.AccessByRole(ui.RolePopup, ""); ok {
		t.Errorf("Plus menu still open after choosing Formatting tool; texts %q", f.tt.Texts())
	}
	buttons := toolbarButtons(f.tt)
	var names []string
	for _, b := range buttons {
		names = append(names, b.Name)
	}
	if !slices.Equal(names, toolbarLabels) {
		t.Fatalf("toolbar buttons = %q, want %q in order", names, toolbarLabels)
	}
	msg := messageField(t, f)
	for _, b := range buttons {
		if b.Disabled {
			t.Errorf("toolbar button %q is disabled: %+v", b.Name, b)
		}
		if b.Bounds.Y+b.Bounds.H > msg.Bounds.Y+1 {
			t.Errorf("toolbar button %q at y=%.1f..%.1f is not above the Message field at y=%.1f",
				b.Name, b.Bounds.Y, b.Bounds.Y+b.Bounds.H, msg.Bounds.Y)
		}
	}

	row := typoToggleRow(t, f)
	if !row.Checked {
		t.Errorf("Formatting tool row is not checked while the toolbar shows: %+v", row)
	}
	f.tt.Key(0, ui.KeyEscape)
	f.tt.Frame()

	toggleFormattingTool(t, f)
	if got := toolbarButtons(f.tt); len(got) != 0 {
		t.Errorf("toolbar buttons after turning Formatting tool off = %d, want 0; %+v", len(got), got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleToolbar, ""); ok {
		t.Errorf("the formatting toolbar still shows after Formatting tool is turned off; texts %q", f.tt.Texts())
	}
	row = typoToggleRow(t, f)
	if row.Checked {
		t.Errorf("Formatting tool row is still checked after the toolbar is turned off: %+v", row)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTypoBarWrapsSelection checks Bold, Italic, Strikethrough and
// Inline code on a selection: the selected text is wrapped in place in the
// Message field and stays selected afterwards, with the focus back in the
// field.
func TestShellChatTypoBarWrapsSelection(t *testing.T) {
	cases := []struct {
		name   string
		button string
		text   string
		start  int
		end    int
		want   string
		selS   int
		selE   int
	}{
		{
			name: "bold", button: typoBoldLabel, text: "hello world", start: 6, end: 11,
			want: "hello **world**", selS: 8, selE: 13,
		},
		{
			name: "italic", button: typoItalicLabel, text: "hello world", start: 0, end: 5,
			want: "*hello* world", selS: 1, selE: 6,
		},
		{
			name: "strikethrough", button: typoStrikeLabel, text: "hello world", start: 6, end: 11,
			want: "hello ~~world~~", selS: 8, selE: 13,
		},
		{
			name: "inline code", button: typoCodeLabel, text: "run now", start: 4, end: 7,
			want: "run `now`", selS: 5, selE: 8,
		},
		{
			name: "bold over a word after an earlier mark", button: typoBoldLabel, text: "héllo wörld", start: 6, end: 11,
			want: "héllo **wörld**", selS: 8, selE: 13,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := typoFixture(t)
			typeComposer(t, f, tc.text)
			selectComposer(t, f, tc.start, tc.end)
			if got := messageField(t, f); got.Value != tc.text {
				t.Fatalf("Message before %s = %q, want %q", tc.name, got.Value, tc.text)
			}

			clickToolbar(t, f, tc.button)

			msg := messageField(t, f)
			if msg.Value != tc.want {
				t.Errorf("Message after %s = %q, want %q", tc.name, msg.Value, tc.want)
			}
			if msg.SelStart != tc.selS || msg.SelEnd != tc.selE {
				t.Errorf("selection after %s = %d..%d, want %d..%d (the wrapped text stays selected)",
					tc.name, msg.SelStart, msg.SelEnd, tc.selS, tc.selE)
			}
			if !f.tt.Focused("Message") {
				t.Errorf("Message field does not have the focus after %s", tc.name)
			}
			if u := f.tt.Untracked(); len(u) > 0 {
				t.Errorf("signals read once, outside any binding, at %v", u)
			}
		})
	}
}

// TestShellChatTypoBarWrapsAtCaret checks Bold, Italic, Strikethrough and
// Inline code with an empty selection: the marker pair is inserted at the
// caret and the caret stays between the markers.
func TestShellChatTypoBarWrapsAtCaret(t *testing.T) {
	cases := []struct {
		name   string
		button string
		text   string
		caret  int
		want   string
		at     int
	}{
		{name: "bold at the end", button: typoBoldLabel, text: "hello", caret: 5, want: "hello****", at: 7},
		{name: "italic mid-word", button: typoItalicLabel, text: "hello", caret: 2, want: "he**llo", at: 3},
		{name: "strikethrough on an empty field", button: typoStrikeLabel, text: "", caret: 0, want: "~~~~", at: 2},
		{name: "inline code mid-text", button: typoCodeLabel, text: "ab", caret: 1, want: "a``b", at: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := typoFixture(t)
			if tc.text != "" {
				typeComposer(t, f, tc.text)
			}
			selectComposer(t, f, tc.caret, tc.caret)

			clickToolbar(t, f, tc.button)

			msg := messageField(t, f)
			if msg.Value != tc.want {
				t.Errorf("Message after %s = %q, want %q", tc.name, msg.Value, tc.want)
			}
			if msg.SelStart != tc.at || msg.SelEnd != tc.at {
				t.Errorf("caret after %s = %d..%d, want %d between the markers",
					tc.name, msg.SelStart, msg.SelEnd, tc.at)
			}
		})
	}
}

// TestShellChatTypoBarPrefixesLines checks Bulleted list, Numbered list,
// Task list and Blockquote: every line the selection touches gets the prefix,
// numbered lines counting up from 1, and the lines outside the selection stay
// unchanged.
func TestShellChatTypoBarPrefixesLines(t *testing.T) {
	cases := []struct {
		name   string
		button string
		text   string
		start  int
		end    int
		want   string
	}{
		{
			name: "bulleted list", button: typoBulletedLabel, text: "one\ntwo\nthree", start: 0, end: 7,
			want: "- one\n- two\nthree",
		},
		{
			name: "numbered list", button: typoNumberedLabel, text: "one\ntwo\nthree", start: 0, end: 7,
			want: "1. one\n2. two\nthree",
		},
		{
			name: "task list", button: typoTaskLabel, text: "one\ntwo", start: 0, end: 7,
			want: "- [ ] one\n- [ ] two",
		},
		{
			name: "blockquote", button: typoQuoteLabel, text: "one\ntwo", start: 0, end: 7,
			want: "> one\n> two",
		},
		{
			name: "numbered list on one line", button: typoNumberedLabel,
			text: "a\nb\nc\nd", start: 4, end: 5,
			want: "a\nb\n1. c\nd",
		},
		{
			name: "bulleted list from a mid-line selection", button: typoBulletedLabel,
			text: "one\ntwo\nthree", start: 5, end: 6,
			want: "one\n- two\nthree",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := typoFixture(t)
			typeComposer(t, f, tc.text)
			selectComposer(t, f, tc.start, tc.end)

			clickToolbar(t, f, tc.button)

			msg := messageField(t, f)
			if msg.Value != tc.want {
				t.Errorf("Message after %s = %q, want %q", tc.name, msg.Value, tc.want)
			}
		})
	}
}

// TestShellChatTypoBarPrefixesCaretLine checks a line prefix with an empty
// selection: the caret's line is the line prefixed and the caret stays at the
// same text.
func TestShellChatTypoBarPrefixesCaretLine(t *testing.T) {
	f := typoFixture(t)
	typeComposer(t, f, "one\ntwo\nthree")
	selectComposer(t, f, 5, 5)

	clickToolbar(t, f, typoBulletedLabel)

	msg := messageField(t, f)
	if want := "one\n- two\nthree"; msg.Value != want {
		t.Errorf("Message after Bulleted list on the caret's line = %q, want %q", msg.Value, want)
	}
	if msg.SelStart != 7 || msg.SelEnd != 7 {
		t.Errorf("caret after Bulleted list = %d..%d, want 7 (before the w of two)",
			msg.SelStart, msg.SelEnd)
	}
}

// TestShellChatTypoBarRemovesLinePrefixes checks that a list button whose
// prefix every touched line already carries removes the prefix instead, each
// on a selection over prefixed lines.
func TestShellChatTypoBarRemovesLinePrefixes(t *testing.T) {
	cases := []struct {
		name   string
		button string
		text   string
		start  int
		end    int
		want   string
	}{
		{
			name: "bulleted list", button: typoBulletedLabel, text: "- one\n- two\nthree", start: 0, end: 11,
			want: "one\ntwo\nthree",
		},
		{
			name: "numbered list", button: typoNumberedLabel, text: "1. one\n2. two", start: 0, end: 13,
			want: "one\ntwo",
		},
		{
			name: "numbered list with its own numbers", button: typoNumberedLabel, text: "7. one\n8. two", start: 0, end: 13,
			want: "one\ntwo",
		},
		{
			name: "task list", button: typoTaskLabel, text: "- [ ] one\n- [ ] two", start: 0, end: 19,
			want: "one\ntwo",
		},
		{
			name: "blockquote", button: typoQuoteLabel, text: "> one\n> two", start: 0, end: 11,
			want: "one\ntwo",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := typoFixture(t)
			typeComposer(t, f, tc.text)
			selectComposer(t, f, tc.start, tc.end)

			clickToolbar(t, f, tc.button)

			if got := messageField(t, f).Value; got != tc.want {
				t.Errorf("Message after %s on prefixed lines = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

// TestShellChatTypoBarCodeBlock checks Code block: the lines the selection
// touches go between a "```" line above and a "```" line below; with an
// empty selection the two fences are inserted with the caret on the line
// between them.
func TestShellChatTypoBarCodeBlock(t *testing.T) {
	t.Run("selected lines", func(t *testing.T) {
		f := typoFixture(t)
		typeComposer(t, f, "alpha\nbeta")
		selectComposer(t, f, 0, 10)

		clickToolbar(t, f, typoCodeBlockLabel)

		msg := messageField(t, f)
		if want := "```\nalpha\nbeta\n```"; msg.Value != want {
			t.Errorf("Message after Code block = %q, want %q", msg.Value, want)
		}
		if msg.SelStart != 4 || msg.SelEnd != 14 {
			t.Errorf("selection after Code block = %d..%d, want 4..14 (the block's text)",
				msg.SelStart, msg.SelEnd)
		}
	})
	t.Run("caret at the end of a line", func(t *testing.T) {
		f := typoFixture(t)
		typeComposer(t, f, "code")
		selectComposer(t, f, 4, 4)

		clickToolbar(t, f, typoCodeBlockLabel)

		msg := messageField(t, f)
		if want := "```\ncode\n```"; msg.Value != want {
			t.Errorf("Message after Code block = %q, want %q", msg.Value, want)
		}
		if msg.SelStart != 8 || msg.SelEnd != 8 {
			t.Errorf("caret after Code block = %d..%d, want 8 (on the line between the fences)",
				msg.SelStart, msg.SelEnd)
		}
	})
	t.Run("empty field", func(t *testing.T) {
		f := typoFixture(t)

		clickToolbar(t, f, typoCodeBlockLabel)

		msg := messageField(t, f)
		if want := "```\n\n```"; msg.Value != want {
			t.Errorf("Message after Code block on an empty field = %q, want %q", msg.Value, want)
		}
		if msg.SelStart != 4 || msg.SelEnd != 4 {
			t.Errorf("caret after Code block = %d..%d, want 4 (on the line between the fences)",
				msg.SelStart, msg.SelEnd)
		}
	})
}

// TestShellChatTypoBarDraftFollowsTheEdit checks that text the toolbar edits
// is the conversation's draft as typed text is: the draft holds the
// formatted text and the saved conversation shows its [Draft] hint.
func TestShellChatTypoBarDraftFollowsTheEdit(t *testing.T) {
	f := typoFixture(t)
	typeComposer(t, f, "ship it")
	selectComposer(t, f, 0, 7)

	clickToolbar(t, f, typoBoldLabel)

	if got := messageField(t, f).Value; got != "**ship it**" {
		t.Fatalf("Message after Bold = %q, want %q", got, "**ship it**")
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-1")); got != "**ship it**" {
		t.Errorf("draft after Bold = %q, want %q", got, "**ship it**")
	}
	if n := draftHintCount(f.tt); n != 1 {
		t.Errorf("[Draft] hints after Bold = %d, want 1; texts %q", n, f.tt.Texts())
	}
}

// TestShellChatTypoBarToggleKeepsTheMessage checks that switching the
// formatting toolbar on and off again changes neither the Message field's
// text nor the conversation's draft, and leaves the composer as it was.
func TestShellChatTypoBarToggleKeepsTheMessage(t *testing.T) {
	f := savedTopicFixture(t, nil)
	openSavedTopic(t, f)
	typeComposer(t, f, "keep this text")

	toggleFormattingTool(t, f)
	toggleFormattingTool(t, f)

	if got := messageField(t, f).Value; got != "keep this text" {
		t.Errorf("Message after toggling the toolbar on and off = %q, want %q", got, "keep this text")
	}
	if got := f.sh.draftText(draftKey("agt-1", "t-1")); got != "keep this text" {
		t.Errorf("draft after toggling the toolbar = %q, want %q", got, "keep this text")
	}
	if got := toolbarButtons(f.tt); len(got) != 0 {
		t.Errorf("toolbar buttons after toggling the toolbar off = %d, want 0; %+v", len(got), got)
	}
}

// TestShellChatTypoBarDisabledWhileLoadingMessages checks that the toolbar's
// buttons take no edit while the composer is disabled — a selected
// conversation's messages loading — and are enabled once the messages
// arrive.
func TestShellChatTypoBarDisabledWhileLoadingMessages(t *testing.T) {
	f := savedTopicFixture(t, func(s *sessiontest.Server) {
		s.HoldMessages()
	})
	t.Cleanup(f.stub.ReleaseMessages)
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	toggleFormattingTool(t, f)
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the loading state with a disabled composer", func() bool {
		msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message")
		return ok && msg.Disabled && f.tt.HasText("Loading messages…")
	})
	buttons := toolbarButtons(f.tt)
	if len(buttons) != len(toolbarLabels) {
		t.Fatalf("toolbar buttons while the messages load = %d, want %d; %+v", len(buttons), len(toolbarLabels), buttons)
	}
	for _, b := range buttons {
		if !b.Disabled {
			t.Errorf("toolbar button %q is enabled while the composer is disabled: %+v", b.Name, b)
		}
	}

	f.stub.ReleaseMessages()
	eventually(t, f.tt, "the toolbar's buttons enabled with the composer", func() bool {
		bs := toolbarButtons(f.tt)
		if len(bs) != len(toolbarLabels) {
			return false
		}
		for _, b := range bs {
			if b.Disabled {
				return false
			}
		}
		return true
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTypoBarUnderlineTogglesTheSelection checks Underline on a
// selection: the selected text is wrapped in <ins> … </ins> in place and
// stays selected, the button showing its active state while the selection is
// underlined; clicking Underline again takes the underline off the selection
// and the active state goes.
func TestShellChatTypoBarUnderlineTogglesTheSelection(t *testing.T) {
	f := typoFixture(t)
	typeComposer(t, f, "hello world")
	selectComposer(t, f, 6, 11)
	if b := toolbarButton(t, f, typoUnderlineLabel); b.Checked {
		t.Fatalf("Underline button is active before any underline: %+v", b)
	}

	clickToolbar(t, f, typoUnderlineLabel)

	msg := messageField(t, f)
	if want := "hello <ins>world</ins>"; msg.Value != want {
		t.Fatalf("Message after Underline = %q, want %q", msg.Value, want)
	}
	if msg.SelStart != 11 || msg.SelEnd != 16 {
		t.Errorf("selection after Underline = %d..%d, want 11..16 (the underlined text stays selected)",
			msg.SelStart, msg.SelEnd)
	}
	if !f.tt.Focused("Message") {
		t.Errorf("Message field does not have the focus after Underline")
	}
	if b := toolbarButton(t, f, typoUnderlineLabel); !b.Checked {
		t.Errorf("Underline button is not active while the selection is underlined: %+v", b)
	}

	clickToolbar(t, f, typoUnderlineLabel)

	msg = messageField(t, f)
	if want := "hello world"; msg.Value != want {
		t.Errorf("Message after Underline again = %q, want %q", msg.Value, want)
	}
	if msg.SelStart != 6 || msg.SelEnd != 11 {
		t.Errorf("selection after Underline again = %d..%d, want 6..11", msg.SelStart, msg.SelEnd)
	}
	if b := toolbarButton(t, f, typoUnderlineLabel); b.Checked {
		t.Errorf("Underline button is still active after the underline was taken off: %+v", b)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTypoBarUnderlineAtCaret checks Underline with an empty
// selection: the empty <ins></ins> pair goes in at the caret with the caret
// between the tags and the button active; clicking Underline again takes the
// pair away and the active state goes.
func TestShellChatTypoBarUnderlineAtCaret(t *testing.T) {
	f := typoFixture(t)
	typeComposer(t, f, "hello")
	selectComposer(t, f, 2, 2)

	clickToolbar(t, f, typoUnderlineLabel)

	msg := messageField(t, f)
	if want := "he<ins></ins>llo"; msg.Value != want {
		t.Fatalf("Message after Underline at the caret = %q, want %q", msg.Value, want)
	}
	if msg.SelStart != 7 || msg.SelEnd != 7 {
		t.Errorf("caret after Underline = %d..%d, want 7 (between the tags)", msg.SelStart, msg.SelEnd)
	}
	if b := toolbarButton(t, f, typoUnderlineLabel); !b.Checked {
		t.Errorf("Underline button is not active with the caret between <ins> and </ins>: %+v", b)
	}

	clickToolbar(t, f, typoUnderlineLabel)

	msg = messageField(t, f)
	if want := "hello"; msg.Value != want {
		t.Errorf("Message after Underline again = %q, want %q", msg.Value, want)
	}
	if msg.SelStart != 2 || msg.SelEnd != 2 {
		t.Errorf("caret after Underline again = %d..%d, want 2", msg.SelStart, msg.SelEnd)
	}
	if b := toolbarButton(t, f, typoUnderlineLabel); b.Checked {
		t.Errorf("Underline button is still active after the pair was taken off: %+v", b)
	}
}

// TestShellChatTypoBarUnderlineFollowsTheSelection checks the Underline
// button's active state follows the Message field's selection: active while
// the selection — or the caret — lies inside an <ins> … </ins> span of the
// text, and not when it lies outside it.
func TestShellChatTypoBarUnderlineFollowsTheSelection(t *testing.T) {
	f := typoFixture(t)
	typeComposer(t, f, "hello <ins>world</ins>")

	selectComposer(t, f, 11, 16)
	if b := toolbarButton(t, f, typoUnderlineLabel); !b.Checked {
		t.Errorf("Underline button is not active with the underlined word selected: %+v", b)
	}

	selectComposer(t, f, 0, 5)
	if b := toolbarButton(t, f, typoUnderlineLabel); b.Checked {
		t.Errorf("Underline button is active with text outside the span selected: %+v", b)
	}

	selectComposer(t, f, 13, 13)
	if b := toolbarButton(t, f, typoUnderlineLabel); !b.Checked {
		t.Errorf("Underline button is not active with the caret inside the span: %+v", b)
	}
}

// TestShellChatTypoBarMath checks TeX formula: the selected text is wrapped
// in the inline math delimiters \( and \) in place and stays selected, and
// with an empty selection the pair is inserted at the caret with the caret
// between the two.
func TestShellChatTypoBarMath(t *testing.T) {
	cases := []struct {
		name               string
		text               string
		start, end         int
		want               string
		wantStart, wantEnd int
	}{
		{
			name: "around a selection", text: "the value x^2 here", start: 10, end: 13,
			want: `the value \(x^2\) here`, wantStart: 12, wantEnd: 15,
		},
		{
			name: "at the caret in the middle", text: "ab", start: 1, end: 1,
			want: `a\(\)b`, wantStart: 3, wantEnd: 3,
		},
		{
			name: "at the caret on an empty field", text: "", start: 0, end: 0,
			want: `\(\)`, wantStart: 2, wantEnd: 2,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := typoFixture(t)
			if tc.text != "" {
				typeComposer(t, f, tc.text)
			}
			selectComposer(t, f, tc.start, tc.end)

			clickToolbar(t, f, typoMathLabel)

			msg := messageField(t, f)
			if msg.Value != tc.want {
				t.Errorf("Message after TeX formula = %q, want %q", msg.Value, tc.want)
			}
			if msg.SelStart != tc.wantStart || msg.SelEnd != tc.wantEnd {
				t.Errorf("selection after TeX formula = %d..%d, want %d..%d",
					msg.SelStart, msg.SelEnd, tc.wantStart, tc.wantEnd)
			}
			if !f.tt.Focused("Message") {
				t.Errorf("Message field does not have the focus after TeX formula")
			}
			if u := f.tt.Untracked(); len(u) > 0 {
				t.Errorf("signals read once, outside any binding, at %v", u)
			}
		})
	}
}

// TestShellChatTypoBarTooltips checks the two new buttons' tooltips:
// Underline's names its label and the keys of its hotkey, as LobeHub's Typo
// bar tooltip does, and TeX formula's is its label.
func TestShellChatTypoBarTooltips(t *testing.T) {
	f := typoFixture(t)

	under := typoUnderlineLabel + " " + placeholderModKey() + " U"
	if !hoverTooltip(t, f.tt, typoUnderlineLabel, under) {
		t.Errorf("Underline tooltip = %q, want %q", tooltipTexts(f.tt), under)
	}
	if !hoverTooltip(t, f.tt, typoMathLabel, typoMathLabel) {
		t.Errorf("TeX formula tooltip missing; tooltips %q", tooltipTexts(f.tt))
	}
}

// tooltipTexts returns the names of the tooltips the window shows.
func tooltipTexts(tt *ui.Tester) []string {
	var out []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTooltip {
			out = append(out, a.Name)
		}
	}
	return out
}
