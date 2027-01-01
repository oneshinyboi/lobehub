package shell

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// typoEdit is what one formatting-toolbar command leaves of the Message
// field's text: the text the field then holds and the selection (rune
// offsets) it keeps.
type typoEdit struct {
	text       string
	start, end int
}

// typoLineSpan is one line of a text: the rune it starts at and the rune of
// its newline (the text's length for the last line), so the line's text is
// text[start:end] and the newline, when the line has one, is at end.
type typoLineSpan struct {
	start, end int
}

// typoLineSpans splits r into the Message field's lines.
func typoLineSpans(r []rune) []typoLineSpan {
	spans := make([]typoLineSpan, 0, 8)
	start := 0
	for i, c := range r {
		if c == '\n' {
			spans = append(spans, typoLineSpan{start: start, end: i})
			start = i + 1
		}
	}
	return append(spans, typoLineSpan{start: start, end: len(r)})
}

// typoClampSelection keeps a selection inside a text of n runes, its start
// before its end.
func typoClampSelection(n, start, end int) (int, int) {
	start = max(0, min(start, n))
	end = max(0, min(end, n))
	if start > end {
		start, end = end, start
	}
	return start, end
}

// typoLineAt returns the index of the line a rune position p belongs to: a
// position at a line's newline is that line's, and the text's end is the
// last line's.
func typoLineAt(spans []typoLineSpan, p int) int {
	for i, ln := range spans {
		if p >= ln.start && p <= ln.end {
			return i
		}
	}
	return len(spans) - 1
}

// typoTouchedLines returns the first and last line a selection touches: the
// line of its first rune through the line of its last rune, and the caret's
// line for an empty selection.
func typoTouchedLines(spans []typoLineSpan, start, end int) (first, last int) {
	first = typoLineAt(spans, start)
	if start == end {
		return first, first
	}
	last = typoLineAt(spans, end-1)
	if last < first {
		last = first
	}
	return first, last
}

// typoWrapInline wraps the selected text in marker, or with an empty
// selection puts the marker pair at the caret: a selection is wrapped in
// place and the wrapped text stays selected; the caret goes between the
// markers when nothing was selected.
func typoWrapInline(text string, selStart, selEnd int, marker string) typoEdit {
	return typoWrapDelimited(text, selStart, selEnd, marker, marker)
}

// typoWrapDelimited wraps the selected text between open and close, or with
// an empty selection puts the pair at the caret: a selection is wrapped in
// place and the wrapped text stays selected; the caret goes between the two
// when nothing was selected.
func typoWrapDelimited(text string, selStart, selEnd int, open, close string) typoEdit {
	r := []rune(text)
	selStart, selEnd = typoClampSelection(len(r), selStart, selEnd)
	openWidth := utf8.RuneCountInString(open)
	var b strings.Builder
	b.WriteString(string(r[:selStart]))
	b.WriteString(open)
	if selStart == selEnd {
		b.WriteString(close)
		b.WriteString(string(r[selStart:]))
		at := selStart + openWidth
		return typoEdit{text: b.String(), start: at, end: at}
	}
	b.WriteString(string(r[selStart:selEnd]))
	b.WriteString(close)
	b.WriteString(string(r[selEnd:]))
	return typoEdit{text: b.String(), start: selStart + openWidth, end: selEnd + openWidth}
}

// typoPrefixKind is one of the Typo bar's line prefixes.
type typoPrefixKind int

const (
	typoPrefixBullet typoPrefixKind = iota
	typoPrefixNumber
	typoPrefixTask
	typoPrefixQuote
)

// typoNumberedPrefix matches the prefix a numbered line carries: one or
// more digits, a full stop and a space, as "1. " or "10. ".
var typoNumberedPrefix = regexp.MustCompile(`^\d+\. `)

// typoAddedPrefix is the prefix kind gives the i-th line of a selection,
// counting from 0: "- " for bullets, "1. ", "2. ", … for numbered lines,
// "- [ ] " for task lines and "> " for blockquotes.
func typoAddedPrefix(kind typoPrefixKind, i int) string {
	switch kind {
	case typoPrefixNumber:
		return fmt.Sprintf("%d. ", i+1)
	case typoPrefixTask:
		return "- [ ] "
	case typoPrefixQuote:
		return "> "
	default:
		return "- "
	}
}

// typoExistingPrefix returns the prefix the line ln already carries for
// kind, "" for none: a numbered line's own number, as "3. ".
func typoExistingPrefix(r []rune, ln typoLineSpan, kind typoPrefixKind) string {
	line := string(r[ln.start:ln.end])
	if kind == typoPrefixNumber {
		return typoNumberedPrefix.FindString(line)
	}
	prefix := typoAddedPrefix(kind, 0)
	if strings.HasPrefix(line, prefix) {
		return prefix
	}
	return ""
}

// typoPrefixLines prefixes every line the selection touches (the caret's
// line for an empty selection) with the kind's prefix, numbering the lines
// from 1 when kind is typoPrefixNumber; a line that already carries that
// prefix keeps its one prefix rather than another. When every touched line
// already carries the prefix it is removed instead. The rest of the text
// stays unchanged and the selection stays over the text it covered.
func typoPrefixLines(text string, selStart, selEnd int, kind typoPrefixKind) typoEdit {
	r := []rune(text)
	selStart, selEnd = typoClampSelection(len(r), selStart, selEnd)
	spans := typoLineSpans(r)
	first, last := typoTouchedLines(spans, selStart, selEnd)
	count := last - first + 1

	existing := make([]string, count)
	all := true
	for i := 0; i < count; i++ {
		existing[i] = typoExistingPrefix(r, spans[first+i], kind)
		if existing[i] == "" {
			all = false
		}
	}
	added := make([]string, count)
	for i := 0; i < count; i++ {
		if !all {
			added[i] = typoAddedPrefix(kind, i)
		}
	}

	// Rebuild the text from the first touched line on, remembering where
	// each touched line begins in it so the selection can follow.
	lineStart := make([]int, count)
	delta := 0
	var b strings.Builder
	b.WriteString(string(r[:spans[first].start]))
	pos := spans[first].start
	for i := 0; i < count; i++ {
		ln := spans[first+i]
		lineStart[i] = pos
		body := r[ln.start+utf8.RuneCountInString(existing[i]) : ln.end]
		addedWidth := utf8.RuneCountInString(added[i])
		existingWidth := utf8.RuneCountInString(existing[i])
		b.WriteString(added[i])
		b.WriteString(string(body))
		pos += addedWidth + len(body)
		delta += addedWidth - existingWidth
		if ln.end < len(r) {
			b.WriteByte('\n')
			pos++
		}
	}
	lastEnd := spans[last].end
	if lastEnd < len(r) {
		b.WriteString(string(r[lastEnd+1:]))
	}

	mapPoint := func(p int) int {
		if p < spans[first].start {
			return p
		}
		if p > lastEnd {
			return p + delta
		}
		for i := 0; i < count; i++ {
			ln := spans[first+i]
			if p > ln.end {
				continue
			}
			rel := p - ln.start
			existingWidth := utf8.RuneCountInString(existing[i])
			if rel < existingWidth {
				return lineStart[i]
			}
			return lineStart[i] + utf8.RuneCountInString(added[i]) + (rel - existingWidth)
		}
		return p + delta
	}
	return typoEdit{text: b.String(), start: mapPoint(selStart), end: mapPoint(selEnd)}
}

// typoCodeFence opens and closes the fenced block the Code block button wraps
// lines in.
const typoCodeFence = "```"

// typoCodeBlock wraps the lines the selection touches in a fenced code
// block: a "```" line above them and a "```" line below them. With an empty
// selection the two fences are inserted and the caret stays on the line
// between them.
func typoCodeBlock(text string, selStart, selEnd int) typoEdit {
	r := []rune(text)
	selStart, selEnd = typoClampSelection(len(r), selStart, selEnd)
	spans := typoLineSpans(r)
	first, last := typoTouchedLines(spans, selStart, selEnd)
	start, end := spans[first].start, spans[last].end

	open := typoCodeFence + "\n"
	closing := "\n" + typoCodeFence
	openWidth := utf8.RuneCountInString(open)
	closeWidth := utf8.RuneCountInString(closing)

	var b strings.Builder
	b.WriteString(string(r[:start]))
	b.WriteString(open)
	b.WriteString(string(r[start:end]))
	b.WriteString(closing)
	b.WriteString(string(r[end:]))

	mapPoint := func(p int) int {
		switch {
		case p < start:
			return p
		case p <= end:
			return p + openWidth
		default:
			return p + openWidth + closeWidth
		}
	}
	return typoEdit{text: b.String(), start: mapPoint(selStart), end: mapPoint(selEnd)}
}

// The underline mark's tags: the <ins> … </ins> LobeHub's editor writes for
// its underline format, which the Markdown renders as underlined text.
const (
	typoUnderlineOpen  = "<ins>"
	typoUnderlineClose = "</ins>"
)

// The inline TeX math delimiters: \( … \), the inline math pair the Markdown
// reads — the app's own Markdown with its math extension, and LobeHub's,
// whose preprocessing turns it into the $ … $ that remark-math reads.
const (
	typoMathOpen  = `\(`
	typoMathClose = `\)`
)

// typoUnderlineSpan is one <ins> … </ins> pair of the Message field's text,
// as rune offsets: the underlined text is text[openEnd:closeStart].
type typoUnderlineSpan struct {
	openStart, openEnd, closeStart, closeEnd int
}

// runesHavePrefix reports whether r starts with tag.
func runesHavePrefix(r, tag []rune) bool {
	if len(r) < len(tag) {
		return false
	}
	for i, c := range tag {
		if r[i] != c {
			return false
		}
	}
	return true
}

// typoUnderlineSpans returns the <ins> … </ins> pairs of r: each opening
// <ins> with the </ins> that closes it, the inner pair first for nested
// ones, and a <ins> or </ins> without a partner left as text.
func typoUnderlineSpans(r []rune) []typoUnderlineSpan {
	open, close := []rune(typoUnderlineOpen), []rune(typoUnderlineClose)
	var spans []typoUnderlineSpan
	var opens []int
	for i := 0; i < len(r); {
		switch {
		case runesHavePrefix(r[i:], open):
			opens = append(opens, i)
			i += len(open)
		case len(opens) > 0 && runesHavePrefix(r[i:], close):
			at := opens[len(opens)-1]
			opens = opens[:len(opens)-1]
			spans = append(spans, typoUnderlineSpan{
				openStart:  at,
				openEnd:    at + len(open),
				closeStart: i,
				closeEnd:   i + len(close),
			})
			i += len(close)
		default:
			i++
		}
	}
	return spans
}

// typoEnclosingSpan returns the <ins> … </ins> span that holds the whole
// selection of r, if there is one: an empty selection's caret lies between
// the tags for one.
func typoEnclosingSpan(r []rune, selStart, selEnd int) (typoUnderlineSpan, bool) {
	for _, sp := range typoUnderlineSpans(r) {
		if sp.openEnd <= selStart && selEnd <= sp.closeStart {
			return sp, true
		}
	}
	return typoUnderlineSpan{}, false
}

// typoUnderlined reports whether the selection of text is underlined: an
// <ins> … </ins> span holds all of it, the caret of an empty selection
// between the tags of one included.
func typoUnderlined(text string, selStart, selEnd int) bool {
	r := []rune(text)
	selStart, selEnd = typoClampSelection(len(r), selStart, selEnd)
	_, ok := typoEnclosingSpan(r, selStart, selEnd)
	return ok
}

// typoUnderline toggles the underline of the selection, as the Underline
// button does: a selection that is not underlined is wrapped in <ins> …
// </ins> — an empty selection gets the empty pair at its caret with the
// caret between the tags, as the other inline marks do — and an underlined
// selection loses the mark on the selected text instead, the rest of the
// <ins> span staying underlined: a span whose whole text is selected drops
// its tags, an empty pair at the caret goes, and a selection inside a
// longer span splits it around the selection.
func typoUnderline(text string, selStart, selEnd int) typoEdit {
	r := []rune(text)
	selStart, selEnd = typoClampSelection(len(r), selStart, selEnd)
	span, ok := typoEnclosingSpan(r, selStart, selEnd)
	if !ok {
		return typoWrapDelimited(text, selStart, selEnd, typoUnderlineOpen, typoUnderlineClose)
	}
	var b strings.Builder
	at := 0
	write := func(s string) {
		b.WriteString(s)
		at += utf8.RuneCountInString(s)
	}
	write(string(r[:span.openStart]))
	if left := string(r[span.openEnd:selStart]); left != "" {
		write(typoUnderlineOpen + left + typoUnderlineClose)
	}
	start := at
	write(string(r[selStart:selEnd]))
	end := at
	if right := string(r[selEnd:span.closeStart]); right != "" {
		write(typoUnderlineOpen + right + typoUnderlineClose)
	}
	write(string(r[span.closeEnd:]))
	return typoEdit{text: b.String(), start: start, end: end}
}
