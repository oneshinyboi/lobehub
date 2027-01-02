package shell

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
)

// The Home surface's texts, as LobeHub's home namespace writes them.
const (
	// homePlaceholder is the prompt field's placeholder.
	homePlaceholder = "Ask, create, or start a task"
	// homeEmptyTitle and homeEmptySubtitle head the starter suggestions.
	homeEmptyTitle    = "Start with an idea"
	homeEmptySubtitle = "Choose a starting point or write your own request."
	// homePromptLabel and homeSendLabel are the prompt field's and the Send
	// button's accessible names; homeAgentLabel names the Home agent
	// selector.
	homePromptLabel = "Prompt"
	homeSendLabel   = "Send"
	homeAgentLabel  = "Home agent"
)

// The Home surface's icons, from Lucide as the rest of the shell's are: the
// starter suggestions' FileText, ListTodo and Search, and the composer's
// ArrowUp.
var (
	fileTextIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 22a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h8a2.4 2.4 0 0 1 1.704.706l3.588 3.588A2.4 2.4 0 0 1 20 8v12a2 2 0 0 1-2 2z"/><path d="M14 2v5a1 1 0 0 0 1 1h5"/><path d="M10 9H8"/><path d="M16 13H8"/><path d="M16 17H8"/></svg>`))
	listTodoIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M13 5h8"/><path d="M13 12h8"/><path d="M13 19h8"/><path d="m3 17 2 2 4-4"/><rect width="6" height="6" x="3" y="4" rx="1"/></svg>`))
	searchIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m21 21-4.34-4.34"/><circle cx="11" cy="11" r="8"/></svg>`))
	arrowUpIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12 7-7 7 7"/><path d="M12 19V5"/></svg>`))
)

var (
	// homeScroll is the Home surface's scroll lane filling the Home
	// section's content area: as LobeHub's home scrolls, the page scrolls as
	// one when its block outgrows the window.
	homeScroll = s.Of(
		s.Grow(1),
		s.Width(s.Fill),
		s.MinHeight(0),
	)
	// homeRoot is the column in the scroll lane: its auto margins centre the
	// Home block vertically while the window has room, and give way to the
	// scroll when the block outgrows it, as LobeHub's home route centres the
	// minimal layout's block.
	homeRoot = s.Of(
		s.Width(s.Fill),
		s.MarginTop(s.AutoMargin),
		s.MarginBottom(s.AutoMargin),
		s.Align(s.Center),
	)
	// homeBlock is the Home surface's one column, on the measure LobeHub
	// gives the greeting and the composer.
	homeBlock = s.Of(
		s.Width(s.Fill),
		s.MaxWidth(760),
		s.Gap(16),
		s.Align(s.Stretch),
	)
	// homeHeaderStyle is the Home header: the agent selector over the
	// greeting heading.
	homeHeaderStyle = s.Of(
		s.Gap(8),
		s.Align(s.Start),
	)
	// homeGreetingStyle is the Home greeting heading: LobeHub's 22px
	// greeting line.
	homeGreetingStyle = s.Of(
		s.FontSize(22),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
	)
	// homeAgentButton is the Home agent selector's trigger: the agent's
	// avatar and title with a chevrons glyph.
	homeAgentButton = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Padding(2, 4),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// homeAgentNameStyle is the agent's title in the selector's trigger.
	homeAgentNameStyle = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	// homeAgentPanel is the selector's popup: the loaded agents as rows.
	homeAgentPanel = s.Of(
		s.MinWidth(220),
		s.Padding(2),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// homeAgentList is the popup's list of agents.
	homeAgentList = s.Of(
		s.MaxHeight(320),
		s.Overflow(s.Scroll),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// homeAgentRow is one agent in the selector's popup: its avatar and
	// title.
	homeAgentRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Padding(4, 8),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// homeAgentRowTitle is an agent row's title.
	homeAgentRowTitle = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	// homeField is the Home composer's rounded card: the prompt field above
	// the action row, LobeHub's home input in the middle of the page.
	homeField = s.Of(
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(20),
		s.Padding(12),
		s.Gap(8),
		s.Align(s.Stretch),
		s.Background(s.Palette.Surface),
	)
	// homePromptStyle is the prompt field inside the card: borderless on the
	// card's own surface, as LobeHub's home editor sits in its frame.
	homePromptStyle = s.Of(
		s.Width(s.Fill),
		s.BorderWidth(0),
		s.Background(s.Palette.Surface),
		s.Padding(2),
		s.Radius(0),
	)
	// homeActionRow is the composer's bottom row: the note at the start and
	// the round Send button at the end.
	homeActionRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
	)
	// homeNote is the muted note the composer shows before Send, e.g. that
	// the home agent has no model.
	homeNote = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)
	// homeSendButton is the composer's Send: a round button in the accent,
	// LobeHub's arrow-up send at the card's end.
	homeSendButton = s.Of(
		s.Width(32),
		s.Height(32),
		s.NoShrink(true),
		s.Radius(16),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(s.Palette.Accent),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.AccentHover)),
		s.Pressed(s.Background(s.Palette.AccentPressed)),
	)
	// homeStarters is the starter suggestions block under the composer.
	homeStarters = s.Of(
		s.Gap(12),
		s.Align(s.Stretch),
		s.Padding(8, 12),
	)
	// homeStartersHead is the block's heading and its line.
	homeStartersHead = s.Of(
		s.Gap(2),
		s.Align(s.Start),
	)
	// homeSectionLabel is the block's heading, as LobeHub's home type scale
	// sets a group heading.
	homeSectionLabel = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.TextMuted),
	)
	// homeSupportingText is the muted line under a block heading.
	homeSupportingText = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)
	// homeStarterList is the column of starter suggestion rows.
	homeStarterList = s.Of(
		s.Gap(1),
		s.Align(s.Stretch),
	)
	// homeStarterRowStyle is one starter suggestion: its icon, its title and
	// the line describing it, filling the block's width.
	homeStarterRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Start),
		s.Justify(s.Start),
		s.Gap(12),
		s.Width(s.Fill),
		s.Padding(9, 10),
		s.Radius(10),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// homeStarterIcon is a starter row's icon, muted like LobeHub's.
	homeStarterIcon = s.Of(
		s.Width(16),
		s.Height(16),
		s.NoShrink(true),
		s.TextColor(s.Palette.TextMuted),
	)
	// homeStarterText is a starter row's title and description.
	homeStarterText = s.Of(
		s.Gap(2),
		s.Align(s.Start),
		s.Grow(1),
	)
	// homeStarterTitle is a starter suggestion's title.
	homeStarterTitle = s.Of(
		s.FontSize(15),
		s.TextColor(s.Palette.Text),
		s.TextAlign(s.Start),
	)
	// homeStarterDescription is the line under a starter suggestion's title.
	homeStarterDescription = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
		s.TextAlign(s.Start),
	)
)

// homeStarter is one of the starter suggestions LobeHub's Home shows under
// the composer while the user has no recent topics: its title, the line
// describing it, the prompt clicking it puts in the composer, and its icon.
type homeStarter struct {
	key         string
	title       string
	description string
	prompt      string
	icon        *ui.SVG
}

// homeStartersList is LobeHub's three starter suggestions, in its order: Make
// a plan, Research a topic and Summarize something.
var homeStartersList = []homeStarter{
	{
		key:         "summarize",
		title:       "Summarize something",
		description: "Turn rough notes into a concise summary",
		prompt:      "Summarize the following material and extract the key decisions:",
		icon:        fileTextIcon,
	},
	{
		key:         "plan",
		title:       "Make a plan",
		description: "Break an outcome into clear next steps",
		prompt:      "Help me create a practical plan for:",
		icon:        listTodoIcon,
	},
	{
		key:         "research",
		title:       "Research a topic",
		description: "Explore a topic and organize the findings",
		prompt:      "Research this topic and give me a structured overview:",
		icon:        searchIcon,
	},
}

// initHome sets up the Home surface's state: the composer's prompt text, the
// Home agent the prompt goes to, the agent selector's popup, the user
// profile's display name for the greeting, and the composer element Edit-
// style focus returns to after a suggestion fills it. It runs once, from the
// shell's constructors.
func (sh *Shell) initHome() {
	sh.homeInput = ui.NewSignal("")
	sh.homeAgentID = ui.NewSignal("")
	sh.homeAgentOpen = ui.NewSignal(false)
	sh.userName = ui.NewSignal("")
}

// resetHomeState clears the Home surface's in-memory state — the prompt, the
// chosen agent and the open selector — as signing out does.
func (sh *Shell) resetHomeState() {
	if sh.homeInput != nil {
		sh.homeInput.Set("")
	}
	if sh.homeAgentID != nil {
		sh.homeAgentID.Set("")
	}
	if sh.homeAgentOpen != nil {
		sh.homeAgentOpen.Set(false)
	}
}

// homeGreetingKey returns which greeting the hour calls for, as LobeHub's
// getGreetingKey picks it: evening before 6, morning before 12, afternoon
// before 18 and evening after.
func homeGreetingKey(hour int) string {
	switch {
	case hour < 6:
		return "evening"
	case hour < 12:
		return "morning"
	case hour < 18:
		return "afternoon"
	default:
		return "evening"
	}
}

// homeGreetingText returns the Home heading for hour and name: LobeHub's
// "Good morning, {name}." for a user with a name, and "Good morning." for a
// guest or a user whose name is not known.
func homeGreetingText(hour int, name string) string {
	greeting := "Good " + homeGreetingKey(hour)
	if trimmed := strings.TrimSpace(name); trimmed != "" {
		return greeting + ", " + trimmed + "."
	}
	return greeting + "."
}

// homeGreeting returns the Home heading for a binding: the signed-in user's
// name when the profile answered one, and the guest greeting otherwise.
func (sh *Shell) homeGreeting() string {
	name := ""
	if sh.phase != nil && sh.phase.Get() == auth.SignedIn && sh.userName != nil {
		name = sh.userName.Get()
	}
	return homeGreetingText(time.Now().Hour(), name)
}

// homeGreetingPeek is homeGreeting for event handlers and tests, reading the
// signals without following them.
func (sh *Shell) homeGreetingPeek() string {
	name := ""
	if sh.phase != nil && sh.phase.Peek() == auth.SignedIn && sh.userName != nil {
		name = sh.userName.Peek()
	}
	return homeGreetingText(time.Now().Hour(), name)
}

// homeAgent returns the agent the Home prompt goes to, for a binding: the
// agent picked in the Home agent selector while the loaded list still holds
// it, else the first agent the server listed, as LobeHub's home addresses
// its inbox agent by default. It reports false while signed out and while no
// agent is loaded.
func (sh *Shell) homeAgent() (agents.Agent, bool) {
	if sh.phase == nil || sh.phase.Get() != auth.SignedIn || sh.agentList == nil {
		return agents.Agent{}, false
	}
	id := ""
	if sh.homeAgentID != nil {
		id = sh.homeAgentID.Get()
	}
	return pickHomeAgent(sh.agentList.Get(), id)
}

// homeAgentPeek is homeAgent for event handlers, reading the signals without
// following them.
func (sh *Shell) homeAgentPeek() (agents.Agent, bool) {
	if sh.phase == nil || sh.phase.Peek() != auth.SignedIn || sh.agentList == nil {
		return agents.Agent{}, false
	}
	id := ""
	if sh.homeAgentID != nil {
		id = sh.homeAgentID.Peek()
	}
	return pickHomeAgent(sh.agentList.Peek(), id)
}

// pickHomeAgent returns the agent of list with id, or the first agent of the
// list for an id the list does not carry.
func pickHomeAgent(list []agents.Agent, id string) (agents.Agent, bool) {
	if len(list) == 0 {
		return agents.Agent{}, false
	}
	if id != "" {
		for _, a := range list {
			if a.Id == id {
				return a, true
			}
		}
	}
	return list[0], true
}

// homeAgentTitle returns the name the Home surface shows for a: its Title,
// falling back to its Id.
func homeAgentTitle(a agents.Agent) string { return session.AgentTitle(a) }

// homeAgentConfigured reports whether a names the Provider and Model a chat
// request needs: an agent without either cannot chat, and the Home composer
// keeps its Send disabled.
func homeAgentConfigured(a agents.Agent) bool {
	return chat.FromAgent(a).Configured()
}

// homeHasAgent reports, for a binding, whether the Home agent selector shows:
// signed in with an agent loaded.
func (sh *Shell) homeHasAgent() bool {
	_, ok := sh.homeAgent()
	return ok
}

// homeCanSend reports, for a binding, whether the Home Send button is
// enabled: the prompt has text and a signed-in home agent with a model and
// provider will receive it.
func (sh *Shell) homeCanSend() bool {
	if sh.homeInput == nil || strings.TrimSpace(sh.homeInput.Get()) == "" {
		return false
	}
	a, ok := sh.homeAgent()
	return ok && homeAgentConfigured(a)
}

// homeCanSendPeek is homeCanSend for event handlers, reading the signals
// without following them.
func (sh *Shell) homeCanSendPeek() bool {
	if sh.homeInput == nil || strings.TrimSpace(sh.homeInput.Peek()) == "" {
		return false
	}
	a, ok := sh.homeAgentPeek()
	return ok && homeAgentConfigured(a)
}

// homeSection is the Home section's surface — LobeHub's home page: the
// greeting heading with the Home agent selector, the prompt composer that
// starts a chat with what is typed, and the starter suggestions under it.
func (sh *Shell) homeSection() {
	ui.ScrollView().Style(homeScroll).Key("home").Children(func() {
		ui.Column().Style(homeRoot).Children(func() {
			ui.Column().Style(homeBlock).Children(func() {
				sh.homeHeaderView()
				sh.homeComposerView()
				sh.homeStartersView()
			})
		})
	})
}

// homeHeaderView is the Home header: the Home agent selector while signed in
// with agents loaded, over the greeting heading.
func (sh *Shell) homeHeaderView() {
	ui.Column().Style(homeHeaderStyle).Children(func() {
		ui.Show(sh.homeHasAgent, func() {
			sh.homeAgentSelect()
		})
		ui.Text(func() string { return sh.homeGreeting() }).
			Key("home-greeting").
			Role(ui.RoleHeading).
			Level(1).
			Style(homeGreetingStyle)
	})
}

// homeAgentSelect is the Home agent selector: a button showing the home
// agent's avatar and title that opens the loaded agents to choose from, as
// LobeHub's Home agent switcher does.
func (sh *Shell) homeAgentSelect() {
	btn := ui.ButtonBase().Key("home-agent").Label(homeAgentLabel).Style(homeAgentButton)
	btn.OnClick(sh.toggleHomeAgentPicker)
	btn.Children(func() {
		ui.Dynamic(func() {
			a, ok := sh.homeAgent()
			if !ok {
				return
			}
			title := homeAgentTitle(a)
			sidebarAvatar(title, 24, false)
			ui.Text(title).Style(homeAgentNameStyle)
		})
		ui.Icon(chevronsUpDownIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
	})
	ui.Popover(btn, sh.homeAgentOpen, func(panel ui.Element) {
		panel.Key("home-agent-panel")
		panel.Style(homeAgentPanel)
		sh.homeAgentRows()
	}, ui.Placement{Side: ui.SideBottom, Offset: 4})
}

// homeAgentRows fills the Home agent selector's popup with the loaded agents:
// one row each, its avatar and title, choosing the Home agent the prompt
// goes to.
func (sh *Shell) homeAgentRows() {
	ui.Column().Style(homeAgentList).Role(ui.RoleList).Label("Agents").Children(func() {
		ui.For(sh.agentList, func(a agents.Agent) string { return a.Id }, func(a agents.Agent) {
			title := homeAgentTitle(a)
			row := ui.ButtonBase().Key("home-agent-" + a.Id).Label(title).Style(homeAgentRow)
			row.OnClick(func() { sh.pickHomeAgent(a) })
			row.Children(func() {
				sidebarAvatar(title, 22, false)
				ui.Text(title).Style(homeAgentRowTitle)
			})
		})
	})
}

// toggleHomeAgentPicker opens or closes the Home agent selector's popup.
func (sh *Shell) toggleHomeAgentPicker() {
	if sh.homeAgentOpen == nil {
		return
	}
	sh.homeAgentOpen.Set(!sh.homeAgentOpen.Peek())
}

// pickHomeAgent makes a the Home agent the prompt goes to and closes the
// selector's popup.
func (sh *Shell) pickHomeAgent(a agents.Agent) {
	if sh.homeAgentID != nil {
		sh.homeAgentID.Set(a.Id)
	}
	if sh.homeAgentOpen != nil {
		sh.homeAgentOpen.Set(false)
	}
}

// homeComposerView is the Home prompt composer: the prompt field and its round
// Send button in a rounded card, LobeHub's home input. Enter sends the
// prompt, Shift+Enter adds a newline and Cmd+Enter submits too; Send is
// disabled while the prompt is empty, while signed out, and when the home
// agent has no model to answer with — the note at the card's start says so.
func (sh *Shell) homeComposerView() {
	ui.OnCleanup(func() { sh.homeComposer = nil })
	col := ui.Column().Style(homeField).Key("home-composer")
	col.Children(func() {
		ta := ui.TextArea(sh.homeInput).Lines(1, 8).Placeholder(homePlaceholder)
		sh.clockKey(ta.Element)
		ta.Key("home-prompt")
		ta.Style(homePromptStyle)
		ta.Label(homePromptLabel)
		ta.OnSubmit(sh.homeSend)
		ta.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && k.Mods == 0 {
				sh.homeSend()
				return true
			}
			return false
		})
		ta.AutoFocus()
		sh.homeComposer = ta
		ui.Row().Style(homeActionRow).Children(func() {
			ui.Show(func() bool { return sh.homeAgentUnconfigured() }, func() {
				ui.Text(noModelLabel).Key("home-no-model").Style(homeNote)
			})
			ui.Spacer()
			sh.homeSendButtonView()
		})
	})
}

// homeAgentUnconfigured reports, for a binding, whether the composer notes
// that the home agent has no provider or model: its Send stays disabled.
func (sh *Shell) homeAgentUnconfigured() bool {
	a, ok := sh.homeAgent()
	return ok && !homeAgentConfigured(a)
}

// homeSendButtonView is the Home composer's Send: a round accent button with
// Lucide's arrow pointing up, enabled while the prompt can be sent.
func (sh *Shell) homeSendButtonView() {
	btn := ui.ButtonBase().Key("home-send").Label(homeSendLabel).Style(homeSendButton)
	btn.Disabled(func() bool { return !sh.homeCanSend() })
	btn.OnClick(sh.homeSend)
	btn.Children(func() {
		ui.Icon(arrowUpIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.AccentText))
	})
}

// homeStartersView is the Home surface's starter suggestions, what LobeHub
// shows under its composer while the user has no recent topics: the "Start
// with an idea" heading with its line, and the three starter suggestions,
// each filling the composer with its prompt.
func (sh *Shell) homeStartersView() {
	ui.Column().Style(homeStarters).Key("home-starters").Children(func() {
		ui.Column().Style(homeStartersHead).Children(func() {
			ui.Text(homeEmptyTitle).Style(homeSectionLabel)
			ui.Text(homeEmptySubtitle).Style(homeSupportingText)
		})
		ui.Column().Style(homeStarterList).Children(func() {
			for _, st := range homeStartersList {
				sh.homeStarterRowView(st)
			}
		})
	})
}

// homeStarterRowView is one starter suggestion: its icon, title and the line
// describing it, in a full-width button that puts its prompt in the composer
// and gives the composer the focus.
func (sh *Shell) homeStarterRowView(st homeStarter) {
	row := ui.ButtonBase().Key("home-starter-" + st.key).Label(st.title).Style(homeStarterRowStyle)
	row.OnClick(func() { sh.useHomeStarter(st) })
	row.Children(func() {
		ui.Icon(st.icon).Style(homeStarterIcon)
		ui.Column().Style(homeStarterText).Children(func() {
			ui.Text(st.title).Style(homeStarterTitle)
			ui.Text(st.description).Style(homeStarterDescription)
		})
	})
}

// useHomeStarter puts a starter suggestion's prompt in the Home composer and
// gives it the focus, as LobeHub's starter row fills its editor without
// sending.
func (sh *Shell) useHomeStarter(st homeStarter) {
	if sh.homeInput != nil {
		sh.homeInput.Set(st.prompt)
	}
	if sh.homeComposer != nil {
		sh.homeComposer.Focus()
	}
}

// homeSend is the Home composer's Send and Enter: the prompt opens the home
// agent's new chat in the Agents section the way the chat composer's Send
// does — the user message shows, the first send creates the conversation on
// the server, the reply streams into it and both messages save. The prompt
// leaves the composer once it is taken; a prompt with no agent to answer it
// (signed out, no agents loaded, an agent without a model) is kept in the
// field.
func (sh *Shell) homeSend() {
	if sh.chatSvc == nil || sh.chatOpen == nil || sh.selected == nil || !sh.homeCanSendPeek() {
		return
	}
	text := strings.TrimSpace(sh.homeInput.Peek())
	a, ok := sh.homeAgentPeek()
	if text == "" || !ok {
		return
	}
	if !sh.openAgentChat(a) {
		return
	}
	sh.homeInput.Set("")
	if sh.homeAgentOpen != nil {
		sh.homeAgentOpen.Set(false)
	}
	sh.homeSendPrompt(text)
	if sh.selected.Peek() != "agents" {
		sh.selected.Set("agents")
	}
}

// homeSendPrompt sends text as the open chat's next user message through the
// chat composer's path: the user's message joins the list with a generated
// client id, the first send's save creates the conversation and stores the
// user message, the reply streams into a fresh assistant message and saves
// when it completes, and the sent text joins the agent's input history.
func (sh *Shell) homeSendPrompt(text string) {
	if sh.chatSvc == nil || sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatCtx == nil {
		return
	}
	if sh.chatStreaming == nil || sh.chatStreaming.Peek() || !sh.chatModelPeek().configured() {
		return
	}
	sh.chatError.Set("")
	if sh.chatSaveErr != nil {
		sh.chatSaveErr.Set("")
	}
	sh.chatFailed = nil
	sh.recordInputHistory(text)
	sh.chatNext++
	user := &chatMessage{
		id:        sh.chatNext,
		role:      chat.RoleUser,
		mine:      true,
		createdAt: ui.Current().Now(),
		clientId:  history.NewMessageId(),
		save:      &messageSave{},
		saved:     ui.NewSignal(false),
		text:      ui.NewSignal(text),
		done:      ui.NewSignal(true),
	}
	prior := sh.chatHistory()
	sh.chatMessages.Update(func(ms []*chatMessage) []*chatMessage { return append(ms, user) })
	sh.startChatReply(prior, text, true)
}
