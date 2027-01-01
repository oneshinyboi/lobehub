package shell

import (
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/catalogs"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
)

var (
	// contextWindowBadge is the composer's context-window indicator: the
	// percent ring and its text in a small row between the model chip and
	// Send/Stop.
	contextWindowBadge = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(4),
		s.Padding(2, 6),
		s.Radius(8),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	contextWindowRingStyle = s.Of(
		s.Width(14),
		s.Height(14),
		s.NoShrink(true),
	)
	contextWindowLabelStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.NoWrap(true),
	)
)

// contextWindowState is what the composer's context-window indicator shows:
// whether there is anything to show, the rounded percentage of the current
// model's context window the open conversation's latest reply used, and the
// token counts behind it.
type contextWindowState struct {
	shown   bool
	percent int
	used    float64
	limit   float64
}

// contextWindowPercent returns the rounded percentage of limit that used is,
// clamped to 0..100: usage.totalTokens / contextWindowTokens * 100.
func contextWindowPercent(used, limit float64) int {
	if limit <= 0 {
		return 0
	}
	percent := int(math.Round(used / limit * 100))
	switch {
	case percent < 0:
		return 0
	case percent > 100:
		return 100
	}
	return percent
}

// replyTokens returns the token total a reply's stats report: totalTokens
// when the server reported it, otherwise the sum of totalInputTokens and
// totalOutputTokens when it reported both; ok is false when no positive
// count was reported.
func replyTokens(st chat.Stats) (float64, bool) {
	if st.TotalTokens != nil {
		return *st.TotalTokens, *st.TotalTokens > 0
	}
	if st.TotalInputTokens != nil && st.TotalOutputTokens != nil {
		total := *st.TotalInputTokens + *st.TotalOutputTokens
		return total, total > 0
	}
	return 0, false
}

// statsFromHistory returns the reply stats a saved history message carries:
// its usage object's total, input and output token counts and its
// metadata's performance — tokens per second and time to first token. A
// stat the saved row does not carry stays nil.
func statsFromHistory(m history.Message) chat.Stats {
	var stats chat.Stats
	if m.Usage != nil {
		stats.TotalTokens = m.Usage.TotalTokens
		stats.TotalInputTokens = m.Usage.TotalInputTokens
		stats.TotalOutputTokens = m.Usage.TotalOutputTokens
	}
	if m.Performance != nil {
		stats.TPS = m.Performance.TPS
		stats.TTFT = m.Performance.TTFT
	}
	return stats
}

// latestReplyTokens returns the token total of the open conversation's latest
// assistant reply that reported usage, and whether there is one. It reads the
// chat signals, so it is called inside a binding.
func (sh *Shell) latestReplyTokens() (float64, bool) {
	if sh.chatMessages == nil {
		return 0, false
	}
	ms := sh.chatMessages.Get()
	for i := len(ms) - 1; i >= 0; i-- {
		m := ms[i]
		if m == nil || m.role != chat.RoleAssistant || m.stats == nil {
			continue
		}
		if total, ok := replyTokens(m.stats.Get()); ok {
			return total, true
		}
	}
	return 0, false
}

// chatContextLimit returns the context window in tokens of the open chat's
// current model, from its card in the embedded model catalog; 0 when the
// model card states no context window.
func (sh *Shell) chatContextLimit() float64 {
	choice := sh.chatModel()
	if !choice.configured() {
		return 0
	}
	card, ok := catalogs.LookupModel(choice.ProviderID, choice.ModelID)
	if !ok || card.ContextWindowTokens <= 0 {
		return 0
	}
	return float64(card.ContextWindowTokens)
}

// chatContextWindowState reads the signals the composer's context-window
// indicator follows: the context window of the open chat's current model and
// the usage total of the open conversation's latest assistant reply that
// reported one. It shows on every open chat whose current model card states
// a context window (LobeHub: keep the context ring visible at every usage
// level): with no reply usage yet — a new chat, a saved conversation whose
// replies reported none, a cleared chat — it shows the 0% ring, and once a
// reply reports usage it shows that reply's share. It is hidden (shown
// false) only while the current model is unconfigured or its card states no
// context window, so call it inside a binding.
func (sh *Shell) chatContextWindowState() contextWindowState {
	limit := sh.chatContextLimit()
	if limit <= 0 {
		return contextWindowState{}
	}
	used, _ := sh.latestReplyTokens()
	return contextWindowState{
		shown:   true,
		percent: contextWindowPercent(used, limit),
		used:    used,
		limit:   limit,
	}
}

// chatContextWindowLabel is the indicator's text: the rounded percentage of
// the current model's context window the open conversation's latest reply
// used, e.g. "12%".
func (sh *Shell) chatContextWindowLabel() string {
	return strconv.Itoa(sh.chatContextWindowState().percent) + "%"
}

// chatContextWindowTooltip is the indicator's tooltip: the reply's token
// total and the model's context window, e.g.
// "Context window: 15,360 / 128,000 tokens".
func (sh *Shell) chatContextWindowTooltip() string {
	st := sh.chatContextWindowState()
	return "Context window: " + formatTokens(st.used) + " / " + formatTokens(st.limit) + " tokens"
}

// formatTokens formats a token count as an integer with thousands
// separators: 128000 becomes "128,000".
func formatTokens(value float64) string {
	n := int64(math.Round(value))
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	digits := strconv.FormatInt(n, 10)
	var out strings.Builder
	out.WriteString(sign)
	for i := 0; i < len(digits); i++ {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out.WriteByte(',')
		}
		out.WriteByte(digits[i])
	}
	return out.String()
}

// contextWindowTone is the indicator ring's color by how full the context
// window is: the theme's text color below 70%, its warning color from 70% and
// its danger color from 90%, as LobeHub's TokenTag colors its ring.
func contextWindowTone(percent int) s.Color {
	switch {
	case percent >= 90:
		return s.Palette.Danger
	case percent >= 70:
		return s.Palette.Warning
	default:
		return s.Palette.Text
	}
}

// chatContextWindow is the composer action row's context-window indicator,
// between the model chip and Send/Stop: a small ring with the rounded
// percentage of the current model's context window the open conversation's
// latest reply used, and a hover/focus tooltip with the token counts. It
// shows on every chat whose current model card states a context window — at
// 0%, the ring's track alone, while the open conversation has no reply
// usage — and is absent only while the model's card states no context
// window (or the model is unconfigured).
func (sh *Shell) chatContextWindow() {
	ui.Show(func() bool { return sh.chatContextWindowState().shown }, func() {
		badge := ui.Row().
			Key("chat-context-window").
			Style(contextWindowBadge).
			Role(ui.RoleStatus).
			Label(func() string { return sh.chatContextWindowLabel() }).
			Focusable().
			Tooltip(func() string { return sh.chatContextWindowTooltip() })
		badge.Children(func() {
			sh.chatContextWindowRing()
			ui.Text(func() string { return sh.chatContextWindowLabel() }).Style(contextWindowLabelStyle)
		})
	})
}

// chatContextWindowRing is the indicator's ring: a small circular track
// filled to the used share of the model's context window, starting at the
// top and going clockwise.
func (sh *Shell) chatContextWindowRing() ui.Element {
	ring := ui.Box().Style(contextWindowRingStyle)
	percent := 0
	ring.Draw(func(p *ui.Painter, r ui.Rect) {
		radius := min(r.W, r.H) / 2
		width := min(max(radius*0.3, 1.5), 2.5)
		if radius <= width {
			return
		}
		rr := radius - width/2
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		p.StrokePath(new(ui.Path).Circle(cx, cy, rr), width, s.Palette.Border)
		if percent <= 0 {
			return
		}
		arc := new(ui.Path).Circle(cx, cy, rr).Trim(0, float32(percent)/100)
		p.Transform(ui.Rotation(-90).Around(cx, cy), func() {
			p.StrokePath(arc, width, contextWindowTone(percent))
		})
	})
	ui.Effect(func() {
		percent = sh.chatContextWindowState().percent
		ring.Repaint()
	})
	return ring
}
