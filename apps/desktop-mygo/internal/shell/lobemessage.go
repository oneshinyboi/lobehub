package shell

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// LobeMessage's TypewriterEffect settings (LobeMessage.tsx): a grapheme every
// 64 ms typed, 16 s on the complete sentence, a grapheme every 32 ms deleted,
// and 1 s on the emptied line before the next sentence types.
const (
	lobeTypeSpeed   = 64 * time.Millisecond
	lobeDeleteSpeed = 32 * time.Millisecond
	lobeTypePause   = 16 * time.Second
	lobeDeletePause = time.Second
	// lobePulsePeriod is the LoadingDots pulse cursor's cycle and
	// lobePulseStep how often its dot is painted while the cycle runs.
	lobePulsePeriod = 1200 * time.Millisecond
	lobePulseStep   = 40 * time.Millisecond
)

// lobeMessage is LobeMessage's TypewriterEffect heading: it types each of its
// sentences a grapheme at a time, holds the complete sentence, deletes it and
// goes on to the next, cycling; the LoadingDots pulse cursor shows after the
// text while it types and deletes and hides, as hideCursorWhileTyping
// "afterTyping" hides it, on the complete held sentence.
type lobeMessage struct {
	ctx       *ui.Context
	sentences []string
	index     int
	shown     int
	deleting  bool
	holding   bool
	pause     bool
	cancel    func()
	stopped   bool

	// text is the graphemes shown now and cursor whether the cursor shows.
	text   *ui.Signal[string]
	cursor *ui.Signal[bool]
}

// newLobeMessage starts typing sentences in the window ctx belongs to: the
// first grapheme comes a typing step in. Its ticks stop when the component
// that made it goes.
func newLobeMessage(ctx *ui.Context, sentences []string) *lobeMessage {
	m := &lobeMessage{
		ctx:       ctx,
		sentences: sentences,
		text:      ui.NewSignal(""),
		cursor:    ui.NewSignal(true),
	}
	ui.OnCleanup(m.stop)
	m.schedule(lobeTypeSpeed)
	return m
}

// schedule runs step after d, replacing the tick still pending if any.
func (m *lobeMessage) schedule(d time.Duration) {
	if m.stopped {
		return
	}
	m.cancel = m.ctx.After(d, m.step)
}

// stop ends the typing for good.
func (m *lobeMessage) stop() {
	m.stopped = true
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
}

// step is one tick of the typewriter: the next grapheme, the pause after the
// complete sentence, a grapheme deleted, or the emptied line ready for the
// next sentence.
func (m *lobeMessage) step() {
	m.cancel = nil
	if m.stopped || len(m.sentences) == 0 {
		return
	}
	m.pause = false
	cur := []rune(m.sentences[m.index])
	switch {
	case m.holding:
		// The complete sentence's hold is over: deleting starts.
		m.holding = false
		m.deleting = true
		m.publish()
		m.schedule(lobeDeleteSpeed)
	case m.deleting && m.shown == 0:
		m.deleting = false
		m.index = (m.index + 1) % len(m.sentences)
		m.pause = true
		m.publish()
		m.schedule(lobeDeletePause)
	case m.deleting:
		m.shown--
		m.publish()
		m.schedule(lobeDeleteSpeed)
	case m.shown < len(cur):
		m.shown++
		m.publish()
		m.schedule(lobeTypeSpeed)
	default:
		// The sentence is complete: it holds for its pause, the cursor
		// hidden, and deletes after it.
		m.holding = true
		m.schedule(lobeTypePause)
	}
}

// publish shows the graphemes typed and whether the cursor is on: the cursor
// hides on the complete sentence, as LobeMessage's LoadingDots cursor does
// while the sentence is held.
func (m *lobeMessage) publish() {
	cur := []rune(m.sentences[m.index])
	if text := string(cur[:m.shown]); m.text.Peek() != text {
		m.text.Set(text)
	}
	cursor := !(m.shown == len(cur) && !m.deleting)
	if m.cursor.Peek() != cursor {
		m.cursor.Set(cursor)
	}
}

// lobeCursor paints the LoadingDots pulse cursor: one 24 DIP dot in the
// accent, pulsing over its 1.2 s cycle between .3 and 1 opacity and .8 and
// 1.3 scale, ease-in-out.
func lobeCursor(p *ui.Painter, r ui.Rect) {
	period := int64(lobePulsePeriod)
	rem := p.Now().UnixNano() % period
	if rem < 0 {
		rem += period
	}
	u := 2 * float32(rem) / float32(period)
	if u > 1 {
		u = 2 - u
	}
	e := u * u * (3 - 2*u)
	d := 24 * (0.8 + 0.5*e)
	opacity := 0.3 + 0.7*e
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.Fill(ui.Rect{X: cx - d/2, Y: cy - d/2, W: d, H: d}, p.Theme().Accent.Alpha(opacity), d/2)
	p.RepaintAfter(lobePulseStep)
}
