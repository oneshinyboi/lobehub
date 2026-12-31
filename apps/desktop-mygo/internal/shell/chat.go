package shell

import (
	"context"
	"errors"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
)

var (
	agentRow = s.Of(
		s.Padding(6, 8),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	chatColumn = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Gap(8),
		s.Align(s.Stretch),
	)
	chatMessages = s.Of(
		s.Grow(1),
		s.MinHeight(0),
	)
	chatRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
	)
	chatField = s.Of(
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(16),
		s.Padding(10),
		s.Gap(8),
		s.Align(s.Stretch),
	)
	chatBubble = s.Of(
		s.Padding(8, 12),
		s.Radius(14),
		s.Background(s.Palette.Surface),
		s.MaxWidth(520),
	)
)

// chatMessage is one message of the open chat: the user's shown plain, the
// assistant's rendered as native Markdown that grows while the reply
// streams.
type chatMessage struct {
	id   int
	role chat.Role
	mine bool
	text *ui.Signal[string]
	done *ui.Signal[bool]
}

// initChat sets up the chat service and signals for a shell whose agents are
// listed through svc.
func (sh *Shell) initChat(svc *auth.Service) {
	if svc == nil {
		return
	}
	sh.chatSvc = chat.New(svc)
	sh.chatOpen = ui.NewSignal(false)
	sh.chatTitle = ui.NewSignal("")
	sh.chatMessages = ui.NewSignalFunc[[]*chatMessage](nil, nil)
	sh.chatInput = ui.NewSignal("")
	sh.chatTokens = ui.NewSignalFunc[[]string](nil, slices.Equal[[]string])
	sh.chatError = ui.NewSignal("")
	sh.chatStreaming = ui.NewSignal(false)
	sh.chatMD = markdown.Options{PreserveLineBreaks: true}
}

// headerLabel is the header's text: the agent's Title while its chat is
// open in the Agents section, and the selected section's label otherwise.
func (sh *Shell) headerLabel() string {
	sec := sh.current()
	if sec.ID == "agents" && sh.chatOpen != nil && sh.chatOpen.Get() {
		return sh.chatTitle.Get()
	}
	return sec.Label
}

// openChat opens a new in-memory conversation with a: a new topic, its
// message list empty, the composer cleared, and the header naming the
// agent's Title.
func (sh *Shell) openChat(a agents.Agent) {
	if sh.chatSvc == nil || sh.chatOpen == nil {
		return
	}
	sh.cancelChatStream()
	sh.chatAgent = chat.FromAgent(a)
	sh.chatTitle.Set(session.AgentTitle(a))
	sh.chatMessages.Set(nil)
	sh.chatInput.Set("")
	sh.chatTokens.Set(nil)
	sh.chatError.Set("")
	sh.chatStreaming.Set(false)
	sh.chatOpen.Set(true)
}

// closeChat closes the open chat, cancelling a reply in flight and clearing
// the conversation: back to the Agents list, or signed out.
func (sh *Shell) closeChat() {
	if sh.chatOpen == nil {
		return
	}
	sh.cancelChatStream()
	sh.chatAgent = chat.Agent{}
	sh.chatTitle.Set("")
	sh.chatMessages.Set(nil)
	sh.chatInput.Set("")
	sh.chatTokens.Set(nil)
	sh.chatError.Set("")
	sh.chatStreaming.Set(false)
	sh.chatOpen.Set(false)
}

// cancelChatStream stops a reply in flight and makes its updates stale.
func (sh *Shell) cancelChatStream() {
	sh.chatSeq++
	if sh.chatCancel != nil {
		sh.chatCancel()
		sh.chatCancel = nil
	}
}

// chatView is the Agents section with a chat open: the message list, the
// error line and the composer — a TextArea for the message, a TokenField for
// context chips and Send.
func (sh *Shell) chatView() {
	configured := sh.chatAgent.Configured()
	ui.Column().Style(chatColumn).Children(func() {
		ui.Row().Style(chatRow).Children(func() {
			ui.Button("Back to agents").Key("chat-back").OnClick(sh.closeChat)
		})
		ui.Column().Style(chatMessages).Children(func() {
			sh.chatList = ui.List(sh.chatMessages, func(m *chatMessage) int { return m.id }, func(m *chatMessage, _ ui.ListRow) {
				sh.chatMessageRow(m)
			}).RowStyle(s.Padding(8, 4)).Style(s.Grow(1)).Label("Messages").FollowEnd()
		})
		ui.Show(func() bool { return sh.chatError.Get() != "" }, func() {
			ui.Text(func() string { return sh.chatError.Get() }).Key("chat-error").Style(alertText)
		})
		ui.Column().Style(chatField).Children(func() {
			ta := ui.TextArea(sh.chatInput).Lines(1, 6).Placeholder("Message")
			ta.Style(s.MinHeight(0), s.Width(s.Fill))
			ta.OnSubmit(sh.chatSend)
			ta.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter && k.Mods == 0 {
					sh.chatSend()
					return true
				}
				return false
			})
			ta.Label("Message")
			ta.AutoFocus()
			ui.Row().Style(chatRow).Children(func() {
				ui.TokenField(sh.chatTokens, []string(nil)).Placeholder("Add context").Label("Context").Style(s.Width(280))
				ui.Spacer()
				ui.Show(!configured, func() {
					ui.Text("No model configured").Key("no-model").Style(alertText)
				})
				ui.PrimaryButton("Send").Key("chat-send").
					Disabled(func() bool {
						return !configured || sh.chatStreaming.Get() || strings.TrimSpace(sh.chatInput.Get()) == ""
					}).
					OnClick(sh.chatSend)
			})
		})
	})
}

// chatMessageRow renders one message: the user's plain in a bubble on the
// right, the assistant's as Markdown with ui/markdown streaming.
func (sh *Shell) chatMessageRow(m *chatMessage) {
	if m.mine {
		ui.Row().Style(s.Grow(1), s.Justify(s.End)).Children(func() {
			ui.Text(m.text).Selectable().Style(chatBubble)
		})
		return
	}
	ui.Column().Style(s.Grow(1), s.MaxWidth(760)).Children(func() {
		markdown.Stream(m.text, m.done, &sh.chatMD)
	})
}

// removeChatMessage takes target out of the message list.
func (sh *Shell) removeChatMessage(target *chatMessage) {
	sh.chatMessages.Update(func(ms []*chatMessage) []*chatMessage {
		out := make([]*chatMessage, 0, len(ms))
		for _, m := range ms {
			if m != target {
				out = append(out, m)
			}
		}
		return out
	})
}

// chatHistory returns every prior user and assistant message of the open
// conversation, in order, for the next request's messages.
func (sh *Shell) chatHistory() []chat.Message {
	ms := sh.chatMessages.Peek()
	out := make([]chat.Message, 0, len(ms))
	for _, m := range ms {
		out = append(out, chat.Message{Role: m.role, Content: m.text.Peek()})
	}
	return out
}

// chatSend sends the composer's message: it adds the user's message and an
// empty assistant message to the list, clears the composer, and streams the
// reply from the server into the assistant message. Send stays disabled
// while the reply streams. A failed request or stream shows an error line
// under the last message and re-enables Send.
func (sh *Shell) chatSend() {
	if sh.chatSvc == nil || sh.chatOpen == nil || !sh.chatOpen.Peek() {
		return
	}
	if sh.chatStreaming.Peek() || !sh.chatAgent.Configured() {
		return
	}
	text := strings.TrimSpace(sh.chatInput.Peek())
	if text == "" {
		return
	}
	history := sh.chatHistory()
	agent := sh.chatAgent
	c := sh.chatCtx
	if c == nil {
		return
	}

	sh.chatInput.Set("")
	sh.chatError.Set("")
	sh.chatNext++
	user := &chatMessage{
		id:   sh.chatNext,
		role: chat.RoleUser,
		mine: true,
		text: ui.NewSignal(text),
		done: ui.NewSignal(true),
	}
	sh.chatNext++
	reply := &chatMessage{
		id:   sh.chatNext,
		role: chat.RoleAssistant,
		text: ui.NewSignal(""),
		done: ui.NewSignal(false),
	}
	sh.chatMessages.Update(func(ms []*chatMessage) []*chatMessage { return append(ms, user, reply) })
	sh.chatStreaming.Set(true)
	if sh.chatList != nil && sh.chatList.Valid() {
		sh.chatList.ScrollToEnd()
	}

	ctx, cancel := context.WithCancel(context.Background())
	sh.chatCancel = cancel
	sh.chatSeq++
	seq := sh.chatSeq

	go func() {
		defer cancel()
		var content strings.Builder
		err := sh.chatSvc.Send(ctx, agent, history, text, func(delta string) {
			content.WriteString(delta)
			full := content.String()
			c.Post(func() {
				if seq != sh.chatSeq {
					return
				}
				reply.text.Set(full)
			})
		})
		empty := content.Len() == 0
		c.Post(func() {
			if seq != sh.chatSeq {
				return
			}
			if err != nil && !errors.Is(err, context.Canceled) {
				sh.chatError.Set(err.Error())
				if empty {
					// A request that failed before any text came leaves no
					// empty assistant message in the conversation.
					sh.removeChatMessage(reply)
				}
			}
			reply.done.Set(true)
			sh.chatStreaming.Set(false)
		})
	}()
}
