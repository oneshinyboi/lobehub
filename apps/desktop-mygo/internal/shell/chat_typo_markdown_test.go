package shell

import "testing"

// TestTypoWrapInline checks the inline marks' edit: a selection is wrapped
// in the marker pair in place and the wrapped text stays selected; an empty
// selection gets the pair at the caret with the caret between markers.
func TestTypoWrapInline(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		start, end int
		marker     string
		wantText   string
		wantStart  int
		wantEnd    int
	}{
		{
			name: "bold around a word", text: "hello world", start: 6, end: 11, marker: "**",
			wantText: "hello **world**", wantStart: 8, wantEnd: 13,
		},
		{
			name: "italic around the start", text: "hello world", start: 0, end: 5, marker: "*",
			wantText: "*hello* world", wantStart: 1, wantEnd: 6,
		},
		{
			name: "strikethrough around the whole text", text: "hello", start: 0, end: 5, marker: "~~",
			wantText: "~~hello~~", wantStart: 2, wantEnd: 7,
		},
		{
			name: "inline code around a word", text: "run now", start: 4, end: 7, marker: "`",
			wantText: "run `now`", wantStart: 5, wantEnd: 8,
		},
		{
			name: "bold over runes beyond ASCII", text: "héllo wörld", start: 6, end: 11, marker: "**",
			wantText: "héllo **wörld**", wantStart: 8, wantEnd: 13,
		},
		{
			name: "bold across lines", text: "one\ntwo", start: 0, end: 7, marker: "**",
			wantText: "**one\ntwo**", wantStart: 2, wantEnd: 9,
		},
		{
			name: "empty selection at the start", text: "hello", start: 0, end: 0, marker: "**",
			wantText: "****hello", wantStart: 2, wantEnd: 2,
		},
		{
			name: "empty selection in the middle", text: "hello", start: 2, end: 2, marker: "*",
			wantText: "he**llo", wantStart: 3, wantEnd: 3,
		},
		{
			name: "empty selection at the end", text: "hello", start: 5, end: 5, marker: "~~",
			wantText: "hello~~~~", wantStart: 7, wantEnd: 7,
		},
		{
			name: "empty selection on an empty text", text: "", start: 0, end: 0, marker: "`",
			wantText: "``", wantStart: 1, wantEnd: 1,
		},
		{
			name: "selection past the end is kept inside", text: "hi", start: 0, end: 99, marker: "**",
			wantText: "**hi**", wantStart: 2, wantEnd: 4,
		},
		{
			name: "reversed selection is taken in order", text: "hello", start: 4, end: 1, marker: "**",
			wantText: "h**ell**o", wantStart: 3, wantEnd: 6,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := typoWrapInline(tc.text, tc.start, tc.end, tc.marker)
			if got.text != tc.wantText {
				t.Errorf("text = %q, want %q", got.text, tc.wantText)
			}
			if got.start != tc.wantStart || got.end != tc.wantEnd {
				t.Errorf("selection = %d..%d, want %d..%d", got.start, got.end, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

// TestTypoPrefixLines checks the list and blockquote prefixes: every line
// the selection touches is prefixed (numbered lines counting up from 1), or
// the prefix is removed when every touched line carries it already, and the
// rest of the text stays as it was.
func TestTypoPrefixLines(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		start, end int
		kind       typoPrefixKind
		wantText   string
		wantStart  int
		wantEnd    int
	}{
		{
			name: "bullets over two of three lines", text: "one\ntwo\nthree", start: 0, end: 7, kind: typoPrefixBullet,
			wantText: "- one\n- two\nthree", wantStart: 2, wantEnd: 11,
		},
		{
			name: "bullets over a line from mid-line", text: "one\ntwo\nthree", start: 5, end: 6, kind: typoPrefixBullet,
			wantText: "one\n- two\nthree", wantStart: 7, wantEnd: 8,
		},
		{
			name: "numbers counting up", text: "one\ntwo\nthree", start: 0, end: 7, kind: typoPrefixNumber,
			wantText: "1. one\n2. two\nthree", wantStart: 3, wantEnd: 13,
		},
		{
			name: "number on one line", text: "a\nb\nc\nd", start: 4, end: 5, kind: typoPrefixNumber,
			wantText: "a\nb\n1. c\nd", wantStart: 7, wantEnd: 8,
		},
		{
			name: "tasks", text: "one\ntwo", start: 0, end: 7, kind: typoPrefixTask,
			wantText: "- [ ] one\n- [ ] two", wantStart: 6, wantEnd: 19,
		},
		{
			name: "blockquote", text: "one\ntwo", start: 0, end: 7, kind: typoPrefixQuote,
			wantText: "> one\n> two", wantStart: 2, wantEnd: 11,
		},
		{
			name: "empty selection at the caret's line", text: "one\ntwo\nthree", start: 5, end: 5, kind: typoPrefixBullet,
			wantText: "one\n- two\nthree", wantStart: 7, wantEnd: 7,
		},
		{
			name: "empty selection at a line's end", text: "one\ntwo", start: 3, end: 3, kind: typoPrefixQuote,
			wantText: "> one\ntwo", wantStart: 5, wantEnd: 5,
		},
		{
			name: "empty selection on the empty line after a newline", text: "one\n", start: 4, end: 4, kind: typoPrefixBullet,
			wantText: "one\n- ", wantStart: 6, wantEnd: 6,
		},
		{
			name: "selection ending at a line's start leaves the next line alone", text: "one\ntwo", start: 0, end: 4, kind: typoPrefixBullet,
			wantText: "- one\ntwo", wantStart: 2, wantEnd: 6,
		},
		{
			name: "an empty line in the selection is prefixed too", text: "one\n\ntwo", start: 0, end: 8, kind: typoPrefixBullet,
			wantText: "- one\n- \n- two", wantStart: 2, wantEnd: 14,
		},
		{
			name: "mixed prefixed lines keep one prefix each", text: "- one\ntwo", start: 0, end: 9, kind: typoPrefixBullet,
			wantText: "- one\n- two", wantStart: 0, wantEnd: 11,
		},
		{
			name: "bullets removed when every line has one", text: "- one\n- two\nthree", start: 0, end: 11, kind: typoPrefixBullet,
			wantText: "one\ntwo\nthree", wantStart: 0, wantEnd: 7,
		},
		{
			name: "numbers removed when every line is numbered", text: "1. one\n2. two", start: 0, end: 13, kind: typoPrefixNumber,
			wantText: "one\ntwo", wantStart: 0, wantEnd: 7,
		},
		{
			name: "numbers removed whatever their number", text: "7. one\n8. two", start: 0, end: 13, kind: typoPrefixNumber,
			wantText: "one\ntwo", wantStart: 0, wantEnd: 7,
		},
		{
			name: "tasks removed when every line has one", text: "- [ ] one\n- [ ] two", start: 0, end: 19, kind: typoPrefixTask,
			wantText: "one\ntwo", wantStart: 0, wantEnd: 7,
		},
		{
			name: "blockquote removed when every line has one", text: "> one\n> two", start: 0, end: 11, kind: typoPrefixQuote,
			wantText: "one\ntwo", wantStart: 0, wantEnd: 7,
		},
		{
			name: "a caret inside a removed prefix stays on its line", text: "- one\n- two", start: 1, end: 1, kind: typoPrefixBullet,
			wantText: "one\n- two", wantStart: 0, wantEnd: 0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := typoPrefixLines(tc.text, tc.start, tc.end, tc.kind)
			if got.text != tc.wantText {
				t.Errorf("text = %q, want %q", got.text, tc.wantText)
			}
			if got.start != tc.wantStart || got.end != tc.wantEnd {
				t.Errorf("selection = %d..%d, want %d..%d", got.start, got.end, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

// TestTypoCodeBlock checks Code block: the lines the selection touches go
// between a "```" line above and a "```" line below; with an empty selection
// the two fences are inserted with the caret on the line between them.
func TestTypoCodeBlock(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		start, end int
		wantText   string
		wantStart  int
		wantEnd    int
	}{
		{
			name: "two lines selected", text: "alpha\nbeta", start: 0, end: 10,
			wantText: "```\nalpha\nbeta\n```", wantStart: 4, wantEnd: 14,
		},
		{
			name: "one line in the middle", text: "a\nb\nc", start: 2, end: 3,
			wantText: "a\n```\nb\n```\nc", wantStart: 6, wantEnd: 7,
		},
		{
			name: "the last line without a newline", text: "a\nb", start: 2, end: 3,
			wantText: "a\n```\nb\n```", wantStart: 6, wantEnd: 7,
		},
		{
			name: "caret inside a line", text: "code", start: 4, end: 4,
			wantText: "```\ncode\n```", wantStart: 8, wantEnd: 8,
		},
		{
			name: "caret on an empty text", text: "", start: 0, end: 0,
			wantText: "```\n\n```", wantStart: 4, wantEnd: 4,
		},
		{
			name: "caret on the empty line after a newline", text: "a\n", start: 2, end: 2,
			wantText: "a\n```\n\n```", wantStart: 6, wantEnd: 6,
		},
		{
			name: "selection covering the opening of two lines", text: "one\ntwo", start: 0, end: 4,
			wantText: "```\none\n```\ntwo", wantStart: 4, wantEnd: 12,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := typoCodeBlock(tc.text, tc.start, tc.end)
			if got.text != tc.wantText {
				t.Errorf("text = %q, want %q", got.text, tc.wantText)
			}
			if got.start != tc.wantStart || got.end != tc.wantEnd {
				t.Errorf("selection = %d..%d, want %d..%d", got.start, got.end, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

// TestTypoTouchedLines checks the lines a selection is taken to touch: a
// position at a line's newline belongs to that line, a selection's last rune
// picks its line, and an empty selection is the caret's line.
func TestTypoTouchedLines(t *testing.T) {
	// "one\ntwo" — lines [0,3) and [4,7).
	spans := typoLineSpans([]rune("one\ntwo"))
	cases := []struct {
		start, end int
		first      int
		last       int
	}{
		{0, 0, 0, 0},
		{3, 3, 0, 0},
		{4, 4, 1, 1},
		{7, 7, 1, 1},
		{0, 1, 0, 0},
		{0, 4, 0, 0},
		{0, 5, 0, 1},
		{3, 4, 0, 0},
		{4, 7, 1, 1},
	}
	for _, tc := range cases {
		first, last := typoTouchedLines(spans, tc.start, tc.end)
		if first != tc.first || last != tc.last {
			t.Errorf("selection %d..%d touches lines %d..%d, want %d..%d",
				tc.start, tc.end, first, last, tc.first, tc.last)
		}
	}
}
