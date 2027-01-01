package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
)

var (
	toolCallsBlock = s.Of(
		s.Gap(6),
		s.Align(s.Stretch),
		s.PaddingTop(4),
	)
	toolCallCard = s.Of(
		s.Gap(4),
		s.Align(s.Stretch),
		s.Padding(6, 8),
		s.Radius(8),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.Surface),
	)
	toolCallHeader = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(6),
		s.Align(s.Center),
	)
	toolCallLabel = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)
	toolCallName = s.Of(
		s.FontSize(13),
		s.Font("monospace"),
		s.TextColor(s.Palette.Text),
	)
	toolCallArguments = s.Of(
		s.FontSize(13),
		s.Font("monospace"),
		s.TextColor(s.Palette.Text),
	)
)

// chatToolCalls renders the tool calls an assistant message streamed, one
// card each, in the order the calls first appeared, between the answer and
// the action row: the cards stay after the reply completes, update as the
// arguments stream in, and a message without tool calls (a history message
// included) renders nothing here.
func (sh *Shell) chatToolCalls(m *chatMessage) {
	if m == nil || m.toolCalls == nil {
		return
	}
	ui.Show(func() bool { return len(m.toolCalls.Get()) > 0 }, func() {
		ui.Column().Style(toolCallsBlock).Children(func() {
			ui.For(m.toolCalls, func(c chat.ToolCall) int { return c.Index }, func(c chat.ToolCall) {
				sh.chatToolCallCard(c)
			})
		})
	})
}

// chatToolCallCard renders one tool call's card: a muted boxed block (the
// theme's surface with a border, radius and padding) whose header names the
// tool — "Tool call" and, once a chunk carried it, the function name in
// monospace; just "Tool call" while the name is missing — and whose body is
// the call's accumulated arguments in wrapped monospace text, growing as the
// arguments stream.
func (sh *Shell) chatToolCallCard(c chat.ToolCall) {
	ui.Column().Style(toolCallCard).Children(func() {
		ui.Row().Style(toolCallHeader).Children(func() {
			ui.Text("Tool call").Style(toolCallLabel)
			if c.Name != "" {
				ui.Text(c.Name).Style(toolCallName)
			}
		})
		if c.Arguments != "" {
			ui.Text(c.Arguments).Style(toolCallArguments)
		}
	})
}
