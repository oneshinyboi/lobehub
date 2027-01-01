package shell

import (
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// The Thinking row's wording, as LobeHub's components locale words it:
// Thinking.thought carries the reasoning's duration in seconds, and
// Thinking.thoughtWithDuration is the same line without one. The row reads
// "Thinking" while the model still reasons.
const (
	thinkingInProgress       = "Thinking"
	thinkingDone             = "Deeply thought"
	thinkingDoneWithDuration = "Deeply thought (in %s seconds)"
)

var (
	// chatHeaderRow is a message's header row above its body: the assistant's
	// avatar, name and time from the left, the user's name and time from the
	// right, 8 DIP apart and centred, as LobeHub's ChatItem header row is.
	chatHeaderRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.PaddingBottom(2),
	)
	// chatHeaderAvatar is the header's circular avatar: 24 DIP across, the
	// compact header avatar size of LobeHub's density tokens, filled with
	// the agent's colour.
	chatHeaderAvatar = s.Of(
		s.Width(24),
		s.Height(24),
		s.NoShrink(true),
		s.Radius(12),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	// chatHeaderInitial is the avatar's first letter, white on the agent's
	// colour.
	chatHeaderInitial = s.Of(
		s.FontSize(11),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Hex("#ffffff")),
	)
	// chatHeaderName is the header's name: the agent's title on an assistant
	// message, the signed-in user's name on the user's own.
	chatHeaderName = s.Of(
		s.FontSize(14),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	// chatHeaderTime is the header's activity time: smaller and muted, after
	// the name, the full timestamp on its tooltip.
	chatHeaderTime = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.NoWrap(true),
	)
)

// thinkingState is where a message's reasoning stands, as its Thinking
// header words it: whether the reasoning is over and, once it is, how long
// it took in milliseconds (0 when no duration was measured).
type thinkingState struct {
	done bool
	ms   int
}

// chatMessageRow renders one message: its header row — the assistant's
// avatar, name and time on the left, the user's name and time on the right —
// then the user's text plain in a bubble on the right or the assistant's as
// Markdown with ui/markdown streaming, the message's attachment names under
// its text when it carries any, its Thinking block above the answer when it
// carries reasoning, one tool-call card per call it streamed between the
// answer and the action bar, and the message's action bar under them.
func (sh *Shell) chatMessageRow(m *chatMessage) {
	if m.mine {
		ui.Column().Style(s.Grow(1), s.Align(s.End), s.Gap(2)).Children(func() {
			sh.chatMessageHeader(m)
			ui.Text(m.text).Selectable().Style(chatBubble)
			sh.chatMessageFilesUnder(m)
			sh.chatMessageActions(m)
		})
		return
	}
	ui.Column().Style(s.Grow(1), s.MaxWidth(760)).Children(func() {
		sh.chatMessageHeader(m)
		sh.chatThinkingBlock(m)
		markdown.Stream(m.text, m.done, &sh.chatMD)
		sh.chatMessageFilesUnder(m)
		sh.chatToolCalls(m)
		sh.chatMessageActions(m)
		sh.chatTranslationBlock(m)
		sh.chatReplyStats(m)
	})
}

// chatMessageHeader renders the header row above a message: for the
// assistant's messages the agent's circular avatar, its display name and the
// message's time, all on the left; for the user's own the signed-in user's
// name and the time, on the right. A message the server sent no time for
// shows none; a user name not loaded yet shows none either.
func (sh *Shell) chatMessageHeader(m *chatMessage) {
	if m == nil {
		return
	}
	if m.mine {
		ui.Row().Style(chatHeaderRow).Children(func() {
			sh.chatUserName()
			sh.chatMessageTime(m)
		})
		return
	}
	ui.Row().Style(chatHeaderRow).Children(func() {
		sh.chatAgentAvatar()
		ui.Text(sh.chatAgentTitle).Style(chatHeaderName)
		sh.chatMessageTime(m)
	})
}

// chatAgentAvatar is the assistant message header's circular avatar: the
// agent's first letter on the colour its Agents card avatar wears — the
// same avatar the card and the sidebar draw. Assistive technology skips it:
// the header's name already names the agent.
func (sh *Shell) chatAgentAvatar() {
	title := sh.chatAgentTitle
	fill := agentAvatarFill(sh.chatAgentInfo, agentCardTitle(sh.chatAgentInfo))
	box := ui.Box().Style(s.Of(chatHeaderAvatar, s.Background(fill)))
	box.AccessHidden(true)
	box.Children(func() {
		ui.Text(avatarInitial(title)).Style(chatHeaderInitial)
	})
}

// chatUserName shows the signed-in user's display name — the one GET
// /api/v1/users/me gave, which the Home greeting uses too — in a user
// message's header, and nothing while it is not known.
func (sh *Shell) chatUserName() {
	if sh.userName == nil {
		return
	}
	ui.Show(func() bool { return strings.TrimSpace(sh.userName.Get()) != "" }, func() {
		ui.Text(sh.userName).Style(chatHeaderName)
	})
}

// chatMessageTime shows the message's time in its header: LobeHub's activity
// time — the span from now while it is within a day, the date after — with
// the full timestamp as its tooltip. A message without a time shows none.
func (sh *Shell) chatMessageTime(m *chatMessage) {
	if m.createdAt.IsZero() {
		return
	}
	text, title := activityTime(m.createdAt, ui.Current().Now())
	if text == "" {
		return
	}
	ui.Text(text).Style(chatHeaderTime).Tooltip(title)
}

// activityTime formats t as LobeHub's formatActivityTime (@lobechat/utils/time)
// formats a message's time: the span from now as dayjs's from() words it
// ("a few seconds ago", "5 minutes ago", "an hour ago", ...) while it is
// less than a day away, and the date after that — "Apr 29" within the same
// year, "Apr 29, 2025" in another. title is the full local timestamp
// (YYYY-MM-DD HH:mm:ss), the tooltip of the time text. Both are "" for the
// zero time.
func activityTime(t, now time.Time) (text, title string) {
	if t.IsZero() {
		return "", ""
	}
	local, cur := t.In(time.Local), now.In(time.Local)
	title = local.Format("2006-01-02 15:04:05")
	if span := cur.Sub(local); span > -24*time.Hour && span < 24*time.Hour {
		return relativeSpan(local, cur), title
	}
	if local.Year() == cur.Year() {
		return local.Format("Jan 2"), title
	}
	return local.Format("Jan 2, 2006"), title
}

// relativeSpan words the span from now to t as dayjs's from() with the
// English relativeTime locale words it, at the same thresholds: "a few
// seconds" to 44 seconds, "a minute" to 89 seconds, "N minutes" to 44
// minutes, "an hour" to 89 minutes, "N hours" to 21 hours and "a day" to 35
// hours. A span behind now reads "... ago", one ahead "in ...". It is called
// for spans under a day, where the last band reached is "a day".
func relativeSpan(t, now time.Time) string {
	// r is t's distance from now in seconds, positive ahead of now, as
	// dayjs's diff(now) is.
	r := t.Sub(now).Seconds()
	round := func(unit float64) int { return int(math.Round(math.Abs(r) / unit)) }
	var phrase string
	switch {
	case round(1) <= 44:
		phrase = "a few seconds"
	case round(1) <= 89:
		phrase = "a minute"
	case round(60) <= 44:
		phrase = pluralSpan(round(60), "minute", "a")
	case round(60) <= 89:
		phrase = "an hour"
	case round(3600) <= 21:
		phrase = pluralSpan(round(3600), "hour", "an")
	case round(3600) <= 35:
		phrase = "a day"
	default:
		phrase = pluralSpan(round(86400), "day", "a")
	}
	if r > 0 {
		return "in " + phrase
	}
	return phrase + " ago"
}

// pluralSpan words n units of unit as dayjs's relative time does: one unit
// is "a minute" / "an hour" / "a day" (the article given), more is "N
// minutes" and the like.
func pluralSpan(n int, unit, article string) string {
	if n <= 1 {
		return article + " " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}

// chatReplyStats renders the muted stats line under an assistant message's
// actions row: the reply's total tokens, generation speed and time to first
// token as the server reported them — for a streamed reply once it is done,
// and for a saved reply from its usage and performance. A reply that streams
// still, and one with no stat to show, renders nothing here.
func (sh *Shell) chatReplyStats(m *chatMessage) {
	if m == nil || m.stats == nil || m.done == nil {
		return
	}
	ui.Show(func() bool { return m.done.Get() && m.stats.Get().Line() != "" }, func() {
		ui.Text(func() string { return m.stats.Get().Line() }).
			Key("stats-" + strconv.Itoa(m.id)).
			Style(chatStatsLine)
	})
}

// chatThinkingBlock renders the collapsible Thinking block of an assistant
// message that carries reasoning: a muted row with a chevron and the
// reasoning's header — "Thinking" while the model reasons, LobeHub's
// "Deeply thought (in N seconds)" (or "Deeply thought" without a duration)
// once the reasoning is done — and while expanded the plain reasoning text
// above the answer. The block is expanded while the reasoning streams and
// collapses when the reply is done; clicking the row or pressing Enter or
// Space on it toggles it. A message without reasoning renders nothing here.
func (sh *Shell) chatThinkingBlock(m *chatMessage) {
	if m == nil || m.reasoning == nil || m.thinkingOpen == nil {
		return
	}
	ui.Show(func() bool { return strings.TrimSpace(m.reasoning.Get()) != "" }, func() {
		ui.Column().Style(thinkingBlock).Children(func() {
			ui.ButtonBase().
				Key("thinking-" + strconv.Itoa(m.id)).
				Label(func() string { return thinkingHeader(m) }).
				Expanded(func() bool { return m.thinkingOpen.Get() }).
				Style(thinkingRow).
				OnClick(func() { m.thinkingOpen.Set(!m.thinkingOpen.Peek()) }).
				Children(func() {
					ui.Show(func() bool { return m.thinkingOpen.Get() }, func() {
						ui.Icon(chevronDownIcon).Style(thinkingChevron)
					}, func() {
						ui.Icon(chevronRightIcon).Style(thinkingChevron)
					})
					ui.Text(func() string { return thinkingHeader(m) }).Style(thinkingLabel)
				})
			ui.Show(func() bool { return m.thinkingOpen.Get() }, func() {
				ui.Text(m.reasoning).Style(thinkingText)
			})
		})
	})
}

// thinkingHeader returns the wording of m's Thinking row: "Thinking" while
// the model is still reasoning, and LobeHub's Thinking.thought with the
// reasoning's duration in seconds to one decimal — "Deeply thought (in 1.5
// seconds)" — once it is done, or Thinking.thoughtWithDuration ("Deeply
// thought") when no duration was measured. It reads m's signals, so it is
// called inside a binding.
func thinkingHeader(m *chatMessage) string {
	if m == nil || m.thinking == nil {
		return thinkingInProgress
	}
	st := m.thinking.Get()
	switch {
	case !st.done:
		return thinkingInProgress
	case st.ms <= 0:
		return thinkingDone
	}
	seconds := strconv.FormatFloat(float64(st.ms)/1000, 'f', 1, 64)
	return strings.Replace(thinkingDoneWithDuration, "%s", seconds, 1)
}

// startThinking marks m's reasoning as started at the view's current time:
// the first reasoning chunk of a reply fixes the moment its duration is
// measured from. Later chunks leave it; a message without reasoning state
// is left alone.
func startThinking(m *chatMessage) {
	if m == nil || m.thinking == nil || !m.thinkingStart.IsZero() {
		return
	}
	m.thinkingStart = ui.Current().Now()
}

// endThinking records that m's reasoning is over: the Thinking header
// switches to its done wording, with the duration from the first reasoning
// chunk to now in milliseconds when there was one. It is a no-op once the
// reasoning ended, and on a message without reasoning state.
func endThinking(m *chatMessage) {
	if m == nil || m.thinking == nil {
		return
	}
	if m.thinking.Peek().done {
		return
	}
	ms := 0
	if !m.thinkingStart.IsZero() {
		if d := int(ui.Current().Now().Sub(m.thinkingStart).Milliseconds()); d > 0 {
			ms = d
		}
	}
	m.thinking.Set(thinkingState{done: true, ms: ms})
}
