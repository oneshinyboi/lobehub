package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"
)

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

// TestTypoWrapDelimited checks the wrapping in two different delimiters, as
// the TeX math pair: a selection is wrapped in place and stays selected, and
// an empty selection gets the pair at the caret with the caret between the
// delimiters.
func TestTypoWrapDelimited(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		start, end int
		wantText   string
		wantStart  int
		wantEnd    int
	}{
		{
			name: "math around a selection", text: "the value x^2 here", start: 10, end: 13,
			wantText: `the value \(x^2\) here`, wantStart: 12, wantEnd: 15,
		},
		{
			name: "math at the caret", text: "ab", start: 1, end: 1,
			wantText: `a\(\)b`, wantStart: 3, wantEnd: 3,
		},
		{
			name: "math at the caret of an empty text", text: "", start: 0, end: 0,
			wantText: `\(\)`, wantStart: 2, wantEnd: 2,
		},
		{
			name: "math over the whole text", text: "x+y", start: 0, end: 3,
			wantText: `\(x+y\)`, wantStart: 2, wantEnd: 5,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := typoWrapDelimited(tc.text, tc.start, tc.end, typoMathOpen, typoMathClose)
			if got.text != tc.wantText {
				t.Errorf("text = %q, want %q", got.text, tc.wantText)
			}
			if got.start != tc.wantStart || got.end != tc.wantEnd {
				t.Errorf("selection = %d..%d, want %d..%d", got.start, got.end, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

// TestTypoUnderline checks the Underline edit: a selection that is not
// underlined is wrapped in <ins> … </ins> (an empty selection getting the
// empty pair at its caret, the caret between the tags), and a selection that
// is underlined loses the mark on the selected text — the whole span's tags
// go when the whole text is selected, an empty pair at the caret goes, and a
// selection inside a longer span takes the mark off itself alone, the span
// split around it.
func TestTypoUnderline(t *testing.T) {
	cases := []struct {
		name       string
		text       string
		start, end int
		wantText   string
		wantStart  int
		wantEnd    int
	}{
		{
			name: "wraps a selection", text: "hello world", start: 6, end: 11,
			wantText: "hello <ins>world</ins>", wantStart: 11, wantEnd: 16,
		},
		{
			name: "empty pair at the caret", text: "hello", start: 2, end: 2,
			wantText: "he<ins></ins>llo", wantStart: 7, wantEnd: 7,
		},
		{
			name: "empty pair at the caret of an empty text", text: "", start: 0, end: 0,
			wantText: "<ins></ins>", wantStart: 5, wantEnd: 5,
		},
		{
			name: "takes the tags off a whole underlined word", text: "hello <ins>world</ins>", start: 11, end: 16,
			wantText: "hello world", wantStart: 6, wantEnd: 11,
		},
		{
			name: "takes an empty pair away at the caret", text: "he<ins></ins>llo", start: 7, end: 7,
			wantText: "hello", wantStart: 2, wantEnd: 2,
		},
		{
			name: "takes the mark off a selection inside a span, splitting it", text: "hello <ins>world</ins>", start: 13, end: 15,
			wantText: "hello <ins>wo</ins>rl<ins>d</ins>", wantStart: 19, wantEnd: 21,
		},
		{
			name: "takes the mark off at a caret inside a span, splitting it", text: "hello <ins>world</ins>", start: 13, end: 13,
			wantText: "hello <ins>wo</ins><ins>rld</ins>", wantStart: 19, wantEnd: 19,
		},
		{
			name: "takes the mark off a prefix of a span", text: "<ins>world</ins>", start: 5, end: 8,
			wantText: "wor<ins>ld</ins>", wantStart: 0, wantEnd: 3,
		},
		{
			name: "takes the mark off a suffix of a span", text: "<ins>world</ins>", start: 8, end: 10,
			wantText: "<ins>wor</ins>ld", wantStart: 14, wantEnd: 16,
		},
		{
			name: "wraps a second span of the same text", text: "a <ins>b</ins> c", start: 0, end: 1,
			wantText: "<ins>a</ins> <ins>b</ins> c", wantStart: 5, wantEnd: 6,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := typoUnderline(tc.text, tc.start, tc.end)
			if got.text != tc.wantText {
				t.Errorf("text = %q, want %q", got.text, tc.wantText)
			}
			if got.start != tc.wantStart || got.end != tc.wantEnd {
				t.Errorf("selection = %d..%d, want %d..%d", got.start, got.end, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

// TestTypoUnderlined checks when a selection counts as underlined: while an
// <ins> … </ins> span holds all of it, the caret of an empty selection
// between the tags included, and not when it lies outside the span or
// covers its tags.
func TestTypoUnderlined(t *testing.T) {
	const text = "hello <ins>world</ins>"
	cases := []struct {
		name       string
		text       string
		start, end int
		want       bool
	}{
		{name: "the underlined word selected", text: text, start: 11, end: 16, want: true},
		{name: "part of the underlined word", text: text, start: 13, end: 15, want: true},
		{name: "the caret inside the span", text: text, start: 13, end: 13, want: true},
		{name: "the caret between the tags of an empty pair", text: "he<ins></ins>llo", start: 7, end: 7, want: true},
		{name: "text outside the span", text: text, start: 0, end: 5, want: false},
		{name: "the caret outside the span", text: text, start: 5, end: 5, want: false},
		{name: "the caret after the span", text: text, start: 22, end: 22, want: false},
		{name: "a selection crossing the opening tag", text: text, start: 8, end: 13, want: false},
		{name: "a selection crossing the closing tag", text: text, start: 13, end: 18, want: false},
		{name: "the whole span, tags included", text: text, start: 6, end: 22, want: false},
		{name: "plain text", text: "hello world", start: 0, end: 11, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := typoUnderlined(tc.text, tc.start, tc.end); got != tc.want {
				t.Errorf("typoUnderlined(%q, %d, %d) = %v, want %v", tc.text, tc.start, tc.end, got, tc.want)
			}
		})
	}
}

// TestTypoUnderlineSpans checks the <ins> … </ins> pairs of a text: matched
// opening and closing tags as rune offsets, nested pairs innermost first, and
// a tag without its partner left as text.
func TestTypoUnderlineSpans(t *testing.T) {
	spansOf := func(s string) [][4]int {
		var out [][4]int
		for _, sp := range typoUnderlineSpans([]rune(s)) {
			out = append(out, [4]int{sp.openStart, sp.openEnd, sp.closeStart, sp.closeEnd})
		}
		return out
	}
	cases := []struct {
		text string
		want [][4]int
	}{
		{text: "hello world", want: nil},
		{text: "hello <ins>world</ins>", want: [][4]int{{6, 11, 16, 22}}},
		{text: "<ins>a</ins> and <ins>b</ins>", want: [][4]int{{0, 5, 6, 12}, {17, 22, 23, 29}}},
		{text: "<ins>a<ins>b</ins></ins>", want: [][4]int{{6, 11, 12, 18}, {0, 5, 18, 24}}},
		{text: "<ins>unclosed", want: nil},
		{text: "stray</ins> tag", want: nil},
		{text: "<ins></ins>", want: [][4]int{{0, 5, 5, 11}}},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			got := spansOf(tc.text)
			if len(got) != len(tc.want) {
				t.Fatalf("spans = %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("span %d = %v, want %v", i, got[i], tc.want[i])
				}
			}
		})
	}
}

// TestTypoMarksAreMarkdownTheAppReads checks the marks the toolbar writes are
// the Markdown the app's own renderer reads: the <ins> … </ins> pair around
// an underlined word comes out as the HTML tags the Markdown draws as
// underlined text, and the \( … \) pair around TeX comes out as inline math —
// where a single $ … $ pair stays plain text, so \( \) is the pair to write.
func TestTypoMarksAreMarkdownTheAppReads(t *testing.T) {
	paragraph := func(src string) []parser.Inline {
		d := parser.Parse(src)
		for i := 0; i < d.Len(); i++ {
			if d.Block(i).Kind == parser.Paragraph {
				return d.Inlines(i)
			}
		}
		t.Fatalf("no paragraph in Markdown %q", src)
		return nil
	}

	// Underline: the <ins> tags around the underlined text.
	wrapped := typoUnderline("hello world", 6, 11)
	var tags []string
	for _, n := range paragraph(wrapped.text) {
		if n.Kind == parser.HTML {
			tags = append(tags, n.Text)
		}
	}
	if !slices.Equal(tags, []string{"<ins>", "</ins>"}) {
		t.Errorf("Markdown of %q reads the tags %q, want the <ins> pair", wrapped.text, tags)
	}

	// TeX formula: the \( \) pair around the TeX reads as inline math.
	math := typoWrapDelimited("the value x^2 here", 10, 13, typoMathOpen, typoMathClose)
	var formulas []parser.Inline
	for _, n := range paragraph(math.text) {
		if n.Kind == parser.Math {
			formulas = append(formulas, n)
		}
	}
	if len(formulas) != 1 || formulas[0].Text != "x^2" || formulas[0].Display {
		t.Errorf("Markdown of %q reads the math %+v, want inline math %q", math.text, formulas, "x^2")
	}
	var plainMath bool
	for _, n := range paragraph(`the value $x^2$ here`) {
		if n.Kind == parser.Math {
			plainMath = true
		}
	}
	if plainMath {
		t.Errorf("Markdown reads $x^2$ as math; the toolbar writes the \\( \\) pair the Markdown renders")
	}
}
