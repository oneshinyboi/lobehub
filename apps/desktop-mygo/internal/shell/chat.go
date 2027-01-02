package shell

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
)

// chatSplitGap is the gap between the message column and the right-hand
// working panel.
const chatSplitGap = 16

var (
	// agentRow is a conversation row of the agent sidebar's topic list: the
	// 36 DIP row of LobeHub's NavItem, its title and actions beside each
	// other with its [Draft] hint before the title.
	agentRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.MinHeight(topicRowHeight),
		s.Padding(0, 4),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// agentTitle is a conversation row's title: one line, cut with an
	// ellipsis where the row is narrower.
	agentTitle = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	chatColumn = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Gap(8),
		s.Align(s.Stretch),
	)
	chatSplit = s.Of(
		s.Direction(s.Horizontal),
		s.Grow(1),
		s.MinHeight(0),
		s.Gap(chatSplitGap),
		s.Align(s.Stretch),
	)
	// chatMain is the message column beside the right-hand working panel. It
	// takes the room the panel leaves and may narrow below its content's
	// width (MinWidth 0) so the row never overflows the window when the
	// working panel shows.
	chatMain = s.Of(
		s.Grow(1),
		s.MinWidth(0),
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
	chatBubble = s.Of(
		s.Padding(8, 12),
		s.Radius(14),
		s.Background(s.Palette.Surface),
		s.MaxWidth(520),
	)
	chatActions = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(4),
		s.Align(s.Center),
	)
	chatIconButton = s.Of(
		s.Padding(4),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	chatRegenerateButton = s.Of(
		s.Padding(3, 8),
		s.Radius(6),
	)
	thinkingBlock = s.Of(
		s.Gap(4),
		s.Align(s.Stretch),
		s.PaddingBottom(4),
	)
	thinkingRow = s.Of(
		s.Padding(2, 4),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Gap(6),
	)
	thinkingLabel = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)
	thinkingText = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
		s.PaddingLeft(20),
	)
	thinkingChevron = s.Of(
		s.Width(14),
		s.Height(14),
	)
	chatStatsLine = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)
)

// copyIcon is Lucide's copy icon, the glyph of each message's Copy button.
var copyIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/></svg>`))

// pencilIcon is Lucide's pencil icon, the glyph of each user message's Edit
// button.
var pencilIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z"/><path d="m15 5 4 4"/></svg>`))

// trashIcon is Lucide's trash icon, the glyph of each message's Delete
// button.
var trashIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10 11v6"/><path d="M14 11v6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M3 6h18"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/></svg>`))

// chevronRightIcon and chevronDownIcon are Lucide's chevron-right and
// chevron-down icons, the Thinking row's chevron when collapsed and when
// expanded.
var (
	chevronRightIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m9 18 6-6-6-6"/></svg>`))
	chevronDownIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`))
)

// chatFailedAttempt is the send that last failed, kept so Retry can re-send
// the same attempt — its history and user text, through the F-052 path — and
// discard the partial assistant reply the failed stream left, when there was
// one.
type chatFailedAttempt struct {
	history  []chat.Message
	userText string
	partial  *chatMessage
}

// chatMessage is one message of the open chat: the user's shown plain, the
// assistant's rendered as native Markdown that grows while the reply
// streams, with a header row above it — the assistant's avatar, name and
// time, or the user's name and time — its reasoning in a collapsible
// Thinking block above the answer, its tool calls as one card each between
// the answer and the actions, and, once the reply is done, its stats line
// under the actions.
type chatMessage struct {
	id   int
	role chat.Role
	mine bool
	// createdAt is when the message was created: the server's createdAt for
	// a saved message, and the view's clock when the message was sent or its
	// reply started; the zero time when unknown. The header shows it as
	// LobeHub's activity time.
	createdAt time.Time
	// fromHistory marks a message loaded from a saved topic: loaded
	// history is never edited, deleted or regenerated.
	fromHistory bool
	// clientId is the id generated when the message is created and sent
	// with its message.createMessage save; serverId is the id the saved
	// message has on the server once the save succeeded (a history
	// message's id from message.getMessages). Delete and Edit remove the
	// saved copy when serverId is set, and tombstone the message through
	// save so a pending save neither stores it nor leaves a copy behind.
	clientId string
	serverId string
	// saved reports whether the message has a server id, so its Branch
	// action appears once a save stores the message.
	saved *ui.Signal[bool]
	// save coordinates the message's pending save with its removal: nil
	// for a history message, which has no pending save.
	save *messageSave
	// text is the message's answer text.
	text *ui.Signal[string]
	// files are the attachments the message carries, in the order they
	// were chosen or message.getMessages sent them in its fileList: their
	// names show under the message's text and a sent user message's ids
	// are saved in the message's files array.
	files []chatFile
	// reasoning is the reasoning the model streamed with the message, in
	// plain text; empty when the message has none.
	reasoning *ui.Signal[string]
	// thinking is where the message's reasoning stands — still running, or
	// done after the milliseconds it took (0 when no duration was measured)
	// — for the Thinking header's wording; a saved message starts done
	// with the duration its ModelReasoning recorded.
	thinking *ui.Signal[thinkingState]
	// thinkingStart is when the first reasoning chunk arrived, on the view's
	// clock: the zero time until then.
	thinkingStart time.Time
	// thinkingOpen is whether the Thinking block shows the reasoning text:
	// expanded while the reasoning streams, collapsed when the reply is
	// done, and toggled by the row.
	thinkingOpen *ui.Signal[bool]
	done         *ui.Signal[bool]
	// toolCalls are the tool calls the reply streamed, in the order they
	// first appeared: its cards show each call's name and accumulated
	// arguments. A history message keeps none.
	toolCalls *ui.Signal[[]chat.ToolCall]
	// toolCallsNow holds the latest tool calls snapshot the stream
	// reported, shared with the streaming goroutine so Stop keeps the cards
	// received before it.
	toolCallsNow *chatToolCallsNow
	// stats is the token usage and speed the server reported for the reply,
	// or the usage and performance message.getMessages recorded for a saved
	// one; its muted line shows under the actions once the reply is done,
	// and the context-window indicator reads the token total of the latest.
	stats *ui.Signal[chat.Stats]
	// statsNow holds the latest stats snapshot the stream reported, shared
	// with the streaming goroutine so Stop keeps what arrived before it.
	statsNow *chatStatsNow
	// translation is the message's translation state: the translated text
	// kept in memory for the open chat, whether its block shows under the
	// message, and the error line of a failed request.
	translation *chatTranslation
}

// chatToolCallsNow is the shared slot between a reply's streaming goroutine
// and the UI thread: the goroutine records each tool calls snapshot as the
// tool_calls events arrive, and Stop reads the latest one on the UI thread.
type chatToolCallsNow struct {
	mu    sync.Mutex
	calls []chat.ToolCall
}

// set records calls as the latest tool calls snapshot.
func (c *chatToolCallsNow) set(calls []chat.ToolCall) {
	c.mu.Lock()
	c.calls = append([]chat.ToolCall(nil), calls...)
	c.mu.Unlock()
}

// get returns the latest tool calls snapshot.
func (c *chatToolCallsNow) get() []chat.ToolCall {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]chat.ToolCall(nil), c.calls...)
}

// chatStatsNow is the shared slot between a reply's streaming goroutine and
// the UI thread: the goroutine records each stats snapshot as the usage and
// speed events arrive, and Stop reads the latest one on the UI thread.
type chatStatsNow struct {
	mu    sync.Mutex
	stats chat.Stats
}

// set records s as the latest stats snapshot.
func (c *chatStatsNow) set(s chat.Stats) {
	c.mu.Lock()
	c.stats = s
	c.mu.Unlock()
}

// get returns the latest stats snapshot.
func (c *chatStatsNow) get() chat.Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stats
}

// initChat sets up the chat service, the conversation history and the
// signals for a shell whose agents are listed through svc.
func (sh *Shell) initChat(svc *auth.Service) {
	if svc == nil {
		return
	}
	sh.chatSvc = chat.New(svc)
	sh.hist = history.New(svc)
	sh.chatOpen = ui.NewSignal(false)
	sh.chatAgentID = ui.NewSignal("")
	sh.chatTitle = ui.NewSignal("")
	sh.chatMessages = ui.NewSignalFunc[[]*chatMessage](nil, nil)
	sh.chatInput = ui.NewSignal("")
	sh.chatError = ui.NewSignal("")
	sh.chatFailed = nil
	sh.chatStreaming = ui.NewSignal(false)
	sh.chatTopics = ui.NewSignalFunc[[]history.Topic](nil, nil)
	sh.chatTopicsStatus = ui.NewSignal(history.Idle)
	sh.chatTopicsError = ui.NewSignal("")
	sh.chatTopicsTotal = ui.NewSignal(0)
	sh.chatTopicId = ui.NewSignal("")
	sh.chatRouteTopic = ui.NewSignal("")
	sh.chatConversation = ui.NewSignal("")
	sh.chatMessagesStatus = ui.NewSignal(history.Idle)
	sh.chatMessagesErr = ui.NewSignal("")
	sh.chatTopicEdit = ui.NewSignal("")
	sh.chatTopicDraft = ui.NewSignal("")
	sh.chatTopicConfirm = ui.NewSignal("")
	sh.chatTopicBusy = ui.NewSignal("")
	sh.chatTopicActionErr = ui.NewSignal("")
	sh.chatTopicsMore = ui.NewSignal(false)
	sh.chatTopicSearch = ui.NewSignal("")
	sh.chatTopicSearchFor = ""
	sh.chatTopicSearchStatus = ui.NewSignal(history.Idle)
	sh.chatTopicSearchErr = ui.NewSignal("")
	sh.chatTopicSearchTopics = ui.NewSignalFunc[[]history.Topic](nil, nil)
	sh.chatTopicSearchSeq = 0
	sh.chatModelOverride = ui.NewSignal(modelChoice{})
	sh.chatModelChoices = map[string]modelChoice{}
	sh.chatModelOpen = ui.NewSignal(false)
	sh.chatModelQuery = ui.NewSignal("")
	sh.chatModelRail = ui.NewSignal("")
	sh.chatEffortByAgent = ui.NewSignalFunc[map[string]string](nil, nil)
	sh.chatEffortByTopic = ui.NewSignalFunc[map[string]string](nil, nil)
	sh.chatEffortSlider = ui.NewSignal(0.0)
	sh.chatTopicModel = ui.NewSignal(modelChoice{})
	sh.chatModelBusy = ui.NewSignal(false)
	sh.chatModelErr = ui.NewSignal("")
	sh.chatSaveErr = ui.NewSignal("")
	sh.chatSaveLive = &chatSaveLive{}
	sh.chatBranching = ui.NewSignal(false)
	sh.chatBranchErr = ui.NewSignal("")
	sh.chatBranchSeq = 0
	sh.chatTranslating = ui.NewSignal(false)
	sh.chatTranslateSeq = 0
	sh.chatMD = markdown.Options{PreserveLineBreaks: true}
	sh.initDrafts(svc)
	sh.initInputHistory(svc)
	sh.initChatClear()
	sh.initChatUpload()
	sh.initChatTypoBar()
	sh.initChatTopicHeader()
	sh.initChatPlusMenu()
	sh.initChatVault()
	sh.initChatControlBar()
	sh.initRecents(svc)
	sh.initTitlebarPages(svc)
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

// openChat opens the agent a's chat on his new-chat route: the agent's
// conversations load from the server for the list, the message list starts
// empty with the F-052 composer holding the agent's new-chat draft, the
// header names the agent's Title, and the active tab's route follows the
// open chat (agents, a.Id, "") through the view watch — as opening an agent
// navigates to /agent/:aid in LobeHub.
func (sh *Shell) openChat(a agents.Agent) {
	sh.openAgentChat(a)
}

// openAgentChat opens the agent a's chat on its new-chat route — its state
// reset, its conversations loading and the composer holding its new-chat
// draft; the active tab's route follows the open chat through the view
// watch. It reports whether the shell has a chat to open.
func (sh *Shell) openAgentChat(a agents.Agent) bool {
	if sh.chatSvc == nil || sh.chatOpen == nil {
		return false
	}
	sh.closeAgentSwitch()
	sh.storeComposerDraft()
	sh.saveActiveNewChatState()
	sh.cancelChatStream()
	sh.chatAgent = chat.FromAgent(a)
	sh.chatAgentId = a.Id
	sh.chatAgentID.Set(a.Id)
	sh.chatAgentTitle = session.AgentTitle(a)
	sh.chatAgentInfo = a
	sh.chatTitle.Set(sh.chatAgentTitle)
	sh.chatMessages.Set(nil)
	sh.chatHistoryMsgs = nil
	sh.restoreComposerDraft(a.Id, "")
	sh.chatError.Set("")
	sh.chatFailed = nil
	sh.chatStreaming.Set(false)
	sh.chatTopics.Set(nil)
	sh.chatTopicsStatus.Set(history.Loading)
	sh.chatTopicsError.Set("")
	sh.chatTopicsTotal.Set(0)
	sh.chatTopicId.Set("")
	sh.chatMessagesStatus.Set(history.Idle)
	sh.chatMessagesErr.Set("")
	sh.resetChatTopicHeader()
	sh.resetTopicActions()
	sh.resetTopicSearch()
	sh.resetChatSave()
	sh.resetChatBranch()
	sh.resetChatTranslation()
	sh.resetChatClear()
	sh.chatModelOverride.Set(sh.chatModelChoices[a.Id])
	sh.resetModelPicker()
	sh.resetChatTopicModel()
	sh.seedAgentEffort(a)
	sh.chatOpen.Set(true)
	if sh.hist != nil {
		sh.hist.LoadTopics(a.Id)
	}
	sh.syncChatConversation()
	return true
}

// closeChat closes the open chat, saving the composer's draft under the
// conversation it belongs to, cancelling a reply in flight and clearing
// the conversation and its history: back to the Agents list, or signed out.
func (sh *Shell) closeChat() {
	if sh.chatOpen == nil {
		return
	}
	sh.closeAgentSwitch()
	sh.storeComposerDraft()
	sh.saveActiveNewChatState()
	sh.cancelChatStream()
	sh.chatAgent = chat.Agent{}
	sh.chatAgentId = ""
	sh.chatAgentID.Set("")
	sh.chatAgentTitle = ""
	sh.chatAgentInfo = agents.Agent{}
	sh.chatTitle.Set("")
	sh.chatMessages.Set(nil)
	sh.chatHistoryMsgs = nil
	sh.chatInput.Set("")
	sh.chatError.Set("")
	sh.chatFailed = nil
	sh.chatStreaming.Set(false)
	sh.chatOpen.Set(false)
	if sh.chatTopics != nil {
		sh.chatTopics.Set(nil)
		sh.chatTopicsStatus.Set(history.Idle)
		sh.chatTopicsError.Set("")
		sh.chatTopicsTotal.Set(0)
		sh.chatTopicId.Set("")
		sh.chatMessagesStatus.Set(history.Idle)
		sh.chatMessagesErr.Set("")
	}
	sh.resetChatTopicHeader()
	sh.resetTopicActions()
	sh.resetTopicSearch()
	sh.resetChatSave()
	sh.resetChatBranch()
	sh.resetChatTranslation()
	sh.resetChatClear()
	sh.closeChatPlusMenu()
	sh.resetChatVault()
	if sh.chatModelOverride != nil {
		sh.chatModelOverride.Set(modelChoice{})
	}
	sh.resetModelPicker()
	sh.resetChatTopicModel()
	if sh.hist != nil {
		sh.hist.Clear()
	}
	sh.syncChatConversation()
}

// bindHistory connects the view to the conversation history manager: state
// changes are posted to the window's main thread, where the signals are
// written. It runs once, when the view is made.
func (sh *Shell) bindHistory() {
	c := ui.Current()
	unsubscribe := sh.hist.Subscribe(func(history.State) {
		c.Post(func() { sh.applyHistory(sh.hist.State()) })
	})
	ui.OnCleanup(unsubscribe)
	c.Post(func() { sh.applyHistory(sh.hist.State()) })
}

// applyHistory mirrors a history state into the view's signals. It runs on
// the main thread, from a posted callback.
func (sh *Shell) applyHistory(st history.State) {
	prevTopicId := ""
	if sh.chatTopicId != nil {
		prevTopicId = sh.chatTopicId.Peek()
	}
	sh.chatTopics.Set(st.Topics)
	for _, t := range st.Topics {
		sh.rememberTopicTitle(t.Id, t.Title)
	}
	sh.chatTopicsStatus.Set(st.TopicsStatus)
	sh.chatTopicsError.Set(st.TopicsError)
	sh.chatTopicsTotal.Set(st.TopicsTotal)
	sh.chatTopicId.Set(st.SelectedTopicId)
	sh.chatMessagesStatus.Set(st.MessagesStatus)
	sh.chatMessagesErr.Set(st.MessagesError)
	if st.SelectedTopicId != "" {
		sh.chatTitle.Set(history.TopicTitle(st.SelectedTopicTitle))
	} else if sh.chatOpen != nil && sh.chatOpen.Peek() {
		sh.chatTitle.Set(sh.chatAgentTitle)
	}
	// The selected conversation leaving the history (deleted from the
	// list, or signing out) returns the chat to a new conversation: a
	// reply in flight and the last error or failed attempt end, the
	// deleted conversation's draft goes, the open agent's new-chat draft
	// fills the composer, and the chat's saves start fresh instead of
	// writing into the old topic.
	if prevTopicId != "" && st.SelectedTopicId == "" {
		sh.cancelChatStream()
		sh.chatStreaming.Set(false)
		sh.chatError.Set("")
		sh.chatFailed = nil
		sh.removeDraft(draftKey(sh.chatAgentId, prevTopicId))
		sh.clearChatUploads(draftKey(sh.chatAgentId, prevTopicId))
		sh.chatInput.Set("")
		sh.resetChatSave()
		sh.resetChatBranch()
		sh.resetChatTranslation()
		sh.resetChatClear()
		sh.resetChatModel()
		sh.restoreComposerDraft(sh.chatAgentId, "")
	}
	sh.applyTopicModel(st)
	sh.applyTopicEffort(st)
	if !sameHistoryMessages(st.Messages, sh.chatHistoryMsgs) {
		sh.setHistoryMessages(st.Messages)
	}
	sh.syncTabTitles()
	sh.syncChatConversation()
}

// setHistoryMessages replaces the message list with the selected topic's
// messages: the user's plain, the assistant's as Markdown with its saved
// reasoning in the Thinking block, in server order.
func (sh *Shell) setHistoryMessages(messages []history.Message) {
	sh.resetChatTranslation()
	sh.chatHistoryMsgs = append([]history.Message(nil), messages...)
	if len(messages) == 0 {
		sh.chatMessages.Set(nil)
		return
	}
	rendered := make([]*chatMessage, 0, len(messages))
	for _, m := range messages {
		sh.chatNext++
		rendered = append(rendered, &chatMessage{
			id:           sh.chatNext,
			role:         chat.Role(m.Role),
			mine:         m.Role == history.RoleUser,
			createdAt:    m.CreatedAt,
			fromHistory:  true,
			serverId:     m.Id,
			saved:        ui.NewSignal(m.Id != ""),
			text:         ui.NewSignal(m.Content),
			files:        chatFilesFromHistory(m.Files),
			reasoning:    ui.NewSignal(m.Reasoning),
			thinking:     ui.NewSignal(thinkingState{done: true, ms: m.ReasoningDuration}),
			thinkingOpen: ui.NewSignal(false),
			done:         ui.NewSignal(true),
			stats:        ui.NewSignal(statsFromHistory(m)),
			translation:  newChatTranslation(),
		})
	}
	sh.chatMessages.Set(rendered)
}

// selectTopic opens the selected conversation: the composer's text is
// saved as the draft of the conversation being left and the selected
// conversation's draft takes its place, its messages replace the message
// list while the normal composer stays under them (disabled until they
// load), the header shows its title (or "Untitled"), and the conversation's
// saves go into its topic id — sends never create a new topic.
func (sh *Shell) selectTopic(t history.Topic) {
	if sh.hist == nil || sh.chatAgentId == "" {
		return
	}
	sh.storeComposerDraft()
	sh.saveActiveNewChatState()
	sh.cancelChatStream()
	sh.chatError.Set("")
	sh.chatFailed = nil
	sh.chatStreaming.Set(false)
	sh.chatHistoryMsgs = nil
	sh.chatMessages.Set(nil)
	sh.chatTopicId.Set(t.Id)
	if strings.TrimSpace(t.Title) != "" {
		sh.rememberTopicTitle(t.Id, t.Title)
	}
	sh.chatTitle.Set(history.TopicLabel(t))
	sh.chatMessagesStatus.Set(history.Loading)
	sh.chatMessagesErr.Set("")
	sh.resetChatSave()
	sh.resetChatBranch()
	sh.resetChatTranslation()
	sh.resetChatClear()
	sh.resetChatTopicHeader()
	sh.chatSaveTopicId = t.Id
	sh.restoreComposerDraft(sh.chatAgentId, t.Id)
	sh.bindChatTopicModel(t)
	sh.hist.LoadMessages(sh.chatAgentId, t.Id, t.Title)
	sh.syncChatConversation()
}

// newChat navigates the active tab to the open agent's new-chat route (as
// LobeHub's Start new topic / New chat control navigates to /agent/:aid):
// the F-052 composer holds the agent's new-chat draft, the message list is
// empty and the agent's loaded conversations stay. The active tab's route,
// and so the strip's active tab, follows the view watch.
func (sh *Shell) newChat() {
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatAgentId == "" {
		return
	}
	if sh.chatOpenTopicIdPeek() == "" {
		return
	}
	sh.showNewChatView(sh.chatAgentId)
}

// retryTopics reloads the open agent's conversations: the Retry button after
// a failed load.
func (sh *Shell) retryTopics() {
	if sh.hist == nil || sh.chatAgentId == "" {
		return
	}
	sh.hist.LoadTopics(sh.chatAgentId)
}

// retryMessages reloads the selected topic's messages: the Retry button
// after a failed load.
func (sh *Shell) retryMessages() {
	if sh.hist == nil || sh.chatAgentId == "" {
		return
	}
	st := sh.hist.State()
	if st.SelectedTopicId == "" {
		return
	}
	sh.hist.LoadMessages(sh.chatAgentId, st.SelectedTopicId, st.SelectedTopicTitle)
}

// cancelChatStream stops a reply in flight and makes its updates stale.
func (sh *Shell) cancelChatStream() {
	sh.chatSeq++
	if sh.chatCancel != nil {
		sh.chatCancel()
		sh.chatCancel = nil
	}
}

// stopChatStream stops the reply in flight: it cancels the request's context
// and keeps the partial assistant message received so far (its answer,
// reasoning and the tool call cards it streamed) in the list with its normal
// actions, showing no error line. A reply stopped before any delta leaves no
// empty assistant row, keeping the user message. Stop is only offered while
// a reply streams.
func (sh *Shell) stopChatStream() {
	if sh.chatSvc == nil || sh.chatStreaming == nil || !sh.chatStreaming.Peek() {
		return
	}
	var reply *chatMessage
	if ms := sh.chatMessages.Peek(); len(ms) > 0 {
		if last := ms[len(ms)-1]; last.role == chat.RoleAssistant && (last.done == nil || !last.done.Peek()) {
			reply = last
		}
	}
	sh.cancelChatStream()
	sh.chatFailed = nil
	sh.chatError.Set("")
	sh.chatStreaming.Set(false)
	if reply == nil {
		return
	}
	if reply.thinkingOpen != nil {
		reply.thinkingOpen.Set(false)
	}
	endThinking(reply)
	if reply.stats != nil && reply.statsNow != nil {
		reply.stats.Set(reply.statsNow.get())
	}
	if reply.toolCalls != nil && reply.toolCallsNow != nil {
		reply.toolCalls.Set(reply.toolCallsNow.get())
	}
	if reply.done != nil {
		reply.done.Set(true)
	}
	text, reasoning := "", ""
	if reply.text != nil {
		text = reply.text.Peek()
	}
	if reply.reasoning != nil {
		reasoning = reply.reasoning.Peek()
	}
	statsLine := ""
	if reply.stats != nil {
		statsLine = reply.stats.Peek().Line()
	}
	toolCalls := 0
	if reply.toolCalls != nil {
		toolCalls = len(reply.toolCalls.Peek())
	}
	if text == "" && reasoning == "" && statsLine == "" && toolCalls == 0 {
		// Stopped before any delta arrived: no empty assistant row stays.
		sh.removeChatMessage(reply)
	}
}

// retryChatSend re-sends the attempt that failed: the same history and user
// text through the F-052 path, discarding a partial assistant reply the
// failed stream left first. The error line goes and the reply streams into a
// fresh assistant row; Retry is disabled while a reply streams.
func (sh *Shell) retryChatSend() {
	if sh.chatSvc == nil || sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatCtx == nil {
		return
	}
	if sh.chatStreaming == nil || sh.chatStreaming.Peek() || !sh.chatModelPeek().configured() {
		return
	}
	failed := sh.chatFailed
	if failed == nil {
		return
	}
	sh.chatFailed = nil
	if failed.partial != nil {
		sh.removeChatMessage(failed.partial)
	}
	sh.startChatReply(failed.history, failed.userText, false)
}

// chatView is the Agents section with a chat open: the message column and
// the right-hand working panel, the message list, the error lines, the F-052
// composer (disabled while a selected conversation's messages load or after
// their load failed) and, for a selected conversation, the New chat control.
// The agent's conversations are not a column of their own here: the nav panel
// is the agent's sidebar (agentSidebarView), which lists the agent's topics.
// The tab strip is not drawn here: it lives in the window's title bar
// (titleBarView), above the conversation header the content column draws over
// this view.
func (sh *Shell) chatView() {
	ui.Column().Style(chatColumn).Children(func() {
		ui.Row().Style(chatRow).Children(func() {
			ui.Button("Back to agents").Key("chat-back").OnClick(sh.closeChat)
		})
		ui.Row().Style(chatSplit).Children(func() {
			ui.Column().Style(chatMain).Children(func() {
				ui.Column().Style(chatMessages).Children(func() {
					sh.chatList = ui.List(sh.chatMessages, func(m *chatMessage) int { return m.id }, func(m *chatMessage, _ ui.ListRow) {
						sh.chatMessageRow(m)
					}).RowStyle(s.Padding(8, 4)).Style(s.Grow(1)).Label("Messages").FollowEnd()
				})
				ui.Show(func() bool { return sh.chatMessagesStatus.Get() == history.Loading }, func() {
					ui.Text("Loading messages…").Key("chat-messages-loading").Style(placeholder)
				})
				ui.Show(func() bool { return sh.chatMessagesStatus.Get() == history.Error }, func() {
					ui.Text(func() string { return sh.chatMessagesErr.Get() }).Key("chat-messages-error").Style(alertText)
					ui.Button("Retry").Key("chat-messages-retry").OnClick(sh.retryMessages)
				})
				ui.Show(func() bool { return sh.chatError.Get() != "" }, func() {
					ui.Row().Style(chatRow).Children(func() {
						ui.Text(func() string { return sh.chatError.Get() }).Key("chat-error").Style(alertText)
						ui.Button("Retry").Key("chat-retry").
							Disabled(func() bool { return sh.chatStreaming.Get() }).
							OnClick(sh.retryChatSend)
					})
				})
				ui.Show(func() bool { return sh.chatSaveErr != nil && sh.chatSaveErr.Get() != "" }, func() {
					ui.Text(func() string { return sh.chatSaveErr.Get() }).Key("chat-save-error").Style(alertText)
				})
				sh.chatUploadErrorLine()
				sh.branchErrorLine()
				sh.clearErrorLine()
				ui.Show(func() bool { return sh.chatModelErr != nil && sh.chatModelErr.Get() != "" }, func() {
					ui.Text(func() string { return sh.chatModelErr.Get() }).Key("chat-model-error").Style(alertText)
				})
				ui.Show(func() bool { return sh.chatTopicId.Get() != "" }, func() {
					ui.Row().Style(chatRow).Children(func() {
						ui.Spacer()
						ui.Button("New chat").Key("new-chat").OnClick(sh.newChat)
					})
				})
				sh.chatComposerView()
				sh.chatClearDialog()
			})
			sh.chatWorkingPanelView()
		})
	})
}

// chatMessageActions is one message's action bar: the mini icon buttons
// that copy the message's raw text through MyGo's clipboard, branch the
// conversation at a message that has a server id (Copy and Branch for a
// loaded history message), and, for a new chat, edit a user message or
// delete any message, and for the last assistant reply of a new chat the
// Regenerate button.
func (sh *Shell) chatMessageActions(m *chatMessage) {
	ui.Row().Style(chatActions).Children(func() {
		ui.ButtonBase().
			Key("copy-" + strconv.Itoa(m.id)).
			Label("Copy").
			Style(chatIconButton).
			OnClick(func() { ui.Current().WriteClipboard(m.text.Peek()) }).
			Children(func() {
				ui.Icon(copyIcon).Style(s.Width(14), s.Height(14))
			})
		sh.branchButton(m)
		sh.translateButton(m)
		if sh.canEdit(m) {
			ui.ButtonBase().
				Key("edit-" + strconv.Itoa(m.id)).
				Label("Edit").
				Style(chatIconButton).
				Disabled(func() bool { return sh.chatStreaming.Get() }).
				OnClick(func() { sh.editChatMessage(m) }).
				Children(func() {
					ui.Icon(pencilIcon).Style(s.Width(14), s.Height(14))
				})
		}
		ui.Show(func() bool { return sh.canRegenerate(m) }, func() {
			ui.Button("Regenerate").
				Key("regenerate-" + strconv.Itoa(m.id)).
				Style(chatRegenerateButton).
				Disabled(func() bool { return sh.chatStreaming.Get() }).
				OnClick(sh.regenerateLastReply)
		})
		if sh.canDelete(m) {
			ui.ButtonBase().
				Key("delete-" + strconv.Itoa(m.id)).
				Label("Delete").
				Style(chatIconButton).
				Disabled(func() bool { return sh.chatStreaming.Get() }).
				OnClick(func() { sh.deleteChatMessage(m) }).
				Children(func() {
					ui.Icon(trashIcon).Style(s.Width(14), s.Height(14))
				})
		}
	})
}

// canEdit reports whether m can be edited: a user message sent in this
// chat (a new chat or a selected conversation), never one loaded from a
// saved topic.
func (sh *Shell) canEdit(m *chatMessage) bool {
	return m != nil && !m.fromHistory && m.role == chat.RoleUser
}

// canDelete reports whether m can be deleted: any user or assistant message
// sent in this chat. Messages loaded from a saved topic stay unedited.
func (sh *Shell) canDelete(m *chatMessage) bool {
	return m != nil && !m.fromHistory && (m.role == chat.RoleUser || m.role == chat.RoleAssistant)
}

// editChatMessage edits a user message sent in this chat: that message and
// every message after it leave the conversation, the saved copies of those
// that have a server id leave the server through message.removeMessage, and
// each removed message's pending save is tombstoned so it leaves no saved
// copy behind. Its text replaces the composer's text and the composer takes
// the focus. Nothing is sent until the user sends the message, which then
// carries the remaining conversation and the new user text through the F-052
// path as new messages with new ids. History loaded from a saved topic never
// edits, and a reply in flight keeps Edit disabled.
func (sh *Shell) editChatMessage(target *chatMessage) {
	if sh.chatSvc == nil || sh.chatOpen == nil || !sh.chatOpen.Peek() {
		return
	}
	if sh.chatStreaming.Peek() || !sh.canEdit(target) {
		return
	}
	ms := sh.chatMessages.Peek()
	at := slices.Index(ms, target)
	if at < 0 {
		return
	}
	text := target.text.Peek()
	removed := slices.Clone(ms[at:])
	sh.chatMessages.Set(slices.Clone(ms[:at]))
	sh.chatFailed = nil
	sh.chatError.Set("")
	sh.chatInput.Set(text)
	sh.storeComposerDraft()
	if sh.chatComposer != nil {
		sh.chatComposer.Focus()
	}
	sh.removeSavedMessages(removed...)
}

// deleteChatMessage removes a message sent in this chat from the
// conversation, keeping the other messages in order. A message with a server
// id — one whose save succeeded — also has its saved copy removed on the
// server through message.removeMessage {id}; a pending save is tombstoned so
// it leaves no saved copy behind, a message never saved sends nothing, and
// history loaded from a saved topic is never touched. A reply in flight keeps
// Delete disabled.
func (sh *Shell) deleteChatMessage(target *chatMessage) {
	if sh.chatSvc == nil || sh.chatOpen == nil || !sh.chatOpen.Peek() {
		return
	}
	if sh.chatStreaming.Peek() || !sh.canDelete(target) {
		return
	}
	if !slices.Contains(sh.chatMessages.Peek(), target) {
		return
	}
	sh.removeChatMessage(target)
	sh.chatFailed = nil
	sh.chatError.Set("")
	sh.removeSavedMessages(target)
}

// canRegenerate reports whether m is the last assistant message sent in
// this chat, with a user message before it, and the open agent has a
// Provider and Model to send a request. Messages loaded from a saved topic
// never regenerate.
func (sh *Shell) canRegenerate(m *chatMessage) bool {
	if m == nil || m.fromHistory || m.role != chat.RoleAssistant || !sh.chatModel().configured() {
		return false
	}
	if sh.chatMessages == nil {
		return false
	}
	ms := sh.chatMessages.Get()
	if len(ms) < 2 || ms[len(ms)-1] != m || ms[len(ms)-2].role != chat.RoleUser {
		return false
	}
	return true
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

// chatHistoryOf converts messages to the request's history messages, in
// order.
func chatHistoryOf(ms []*chatMessage) []chat.Message {
	out := make([]chat.Message, 0, len(ms))
	for _, m := range ms {
		out = append(out, chat.Message{Role: m.role, Content: m.text.Peek()})
	}
	return out
}

// chatHistory returns every prior user and assistant message of the open
// conversation, in order, for the next request's messages.
func (sh *Shell) chatHistory() []chat.Message {
	return chatHistoryOf(sh.chatMessages.Peek())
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
	if sh.chatComposerDisabledPeek() {
		return
	}
	if sh.chatStreaming.Peek() || !sh.chatModelPeek().configured() {
		return
	}
	text := strings.TrimSpace(sh.chatInput.Peek())
	if text == "" {
		return
	}
	if sh.chatCtx == nil {
		return
	}

	key := sh.currentDraftKey()
	files := chatFilesOf(sh.chatUploadsOf(key))
	sh.chatInput.Set("")
	sh.removeDraft(key)
	sh.clearChatUploads(key)
	sh.closeInputHistory()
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
		files:     files,
		done:      ui.NewSignal(true),
	}
	prior := sh.chatHistory()
	sh.chatMessages.Update(func(ms []*chatMessage) []*chatMessage { return append(ms, user) })
	sh.startChatReply(prior, text, true)
}

// regenerateLastReply replaces the last assistant reply sent in this chat:
// the reply leaves the message list and the user message before it is sent
// again through the F-052 path, with the conversation up to that user
// message as the request's messages. Messages loaded from a saved topic
// never regenerate.
func (sh *Shell) regenerateLastReply() {
	if sh.chatSvc == nil || sh.chatOpen == nil || !sh.chatOpen.Peek() {
		return
	}
	if sh.chatStreaming.Peek() || !sh.chatModelPeek().configured() || sh.chatCtx == nil {
		return
	}
	ms := sh.chatMessages.Peek()
	if len(ms) < 2 {
		return
	}
	last, prev := ms[len(ms)-1], ms[len(ms)-2]
	if last.fromHistory || last.role != chat.RoleAssistant || prev.role != chat.RoleUser {
		return
	}
	history := chatHistoryOf(ms[:len(ms)-2])
	userText := prev.text.Peek()
	sh.removeChatMessage(last)
	sh.startChatReply(history, userText, false)
}

// startChatReply adds a fresh empty assistant message at the end of the
// message list and streams the reply for prior and userText through the
// chat service: the shared send path of F-052, Regenerate and Retry. The
// answer streams into the message's Markdown, its reasoning into an expanded
// Thinking block — the header reading "Thinking" while it reasons and its
// duration once it is done — which collapses when the stream completes, and
// its tool calls into one card each under the answer. Send is replaced by
// Stop while the reply streams and Regenerate stays disabled; a failed
// request or stream shows its error line with Retry and, when no text,
// reasoning or tool call arrived, leaves no empty assistant message, keeping
// the user message.
//
// newUser is whether the attempt adds a user message to the conversation
// (Send and Edit): the attempt saves the chat's server conversation on the
// first send, saves the user message it adds and saves the reply once it
// completes or is stopped with partial content. Each message is created with
// a client-generated id its save passes to message.createMessage and keeps
// as its server id once saved. A failed save shows its own error line without
// removing the messages or stopping the reply.
func (sh *Shell) startChatReply(prior []chat.Message, userText string, newUser bool) {
	agent := sh.chatRequestAgent()
	c := sh.chatCtx
	if c == nil {
		return
	}

	sh.chatError.Set("")
	if sh.chatSaveErr != nil {
		sh.chatSaveErr.Set("")
	}
	sh.chatFailed = nil
	// The chat's last message is the user message this attempt saves when
	// it adds one: the new send's user message, or the last user message of
	// a first save after a failed topic creation.
	var userMsg *chatMessage
	if ms := sh.chatMessages.Peek(); len(ms) > 0 && ms[len(ms)-1].role == chat.RoleUser {
		userMsg = ms[len(ms)-1]
	}
	sh.chatNext++
	reply := &chatMessage{
		id:           sh.chatNext,
		role:         chat.RoleAssistant,
		createdAt:    ui.Current().Now(),
		clientId:     history.NewMessageId(),
		save:         &messageSave{},
		saved:        ui.NewSignal(false),
		text:         ui.NewSignal(""),
		reasoning:    ui.NewSignal(""),
		thinking:     ui.NewSignal(thinkingState{}),
		thinkingOpen: ui.NewSignal(true),
		done:         ui.NewSignal(false),
		toolCalls:    ui.NewSignalFunc([]chat.ToolCall(nil), slices.Equal[[]chat.ToolCall]),
		toolCallsNow: &chatToolCallsNow{},
		stats:        ui.NewSignal(chat.Stats{}),
		statsNow:     &chatStatsNow{},
		translation:  newChatTranslation(),
	}
	sh.chatMessages.Update(func(ms []*chatMessage) []*chatMessage { return append(ms, reply) })
	sh.chatStreaming.Set(true)
	if sh.chatList != nil && sh.chatList.Valid() {
		sh.chatList.ScrollToEnd()
	}

	ctx, cancel := context.WithCancel(context.Background())
	sh.chatCancel = cancel
	sh.chatSeq++
	seq := sh.chatSeq
	save := sh.newChatSaveAttempt(c, agent, userText, newUser, userMsg, reply)

	go func() {
		defer cancel()
		topicId := save.saveUser()
		var content, reasoning strings.Builder
		finalStats, err := sh.chatSvc.SendStreamTools(ctx, agent, prior, userText,
			func(delta string) {
				content.WriteString(delta)
				full := content.String()
				c.Post(func() {
					if seq != sh.chatSeq {
						return
					}
					endThinking(reply)
					reply.text.Set(full)
				})
			},
			func(delta string) {
				reasoning.WriteString(delta)
				full := reasoning.String()
				c.Post(func() {
					if seq != sh.chatSeq {
						return
					}
					startThinking(reply)
					reply.reasoning.Set(full)
				})
			},
			func(stats chat.Stats) {
				reply.statsNow.set(stats)
				c.Post(func() {
					if seq != sh.chatSeq {
						return
					}
					reply.stats.Set(stats)
				})
			},
			func(calls []chat.ToolCall) {
				reply.toolCallsNow.set(calls)
				c.Post(func() {
					if seq != sh.chatSeq {
						return
					}
					endThinking(reply)
					reply.toolCalls.Set(calls)
				})
			})
		empty := content.Len() == 0 && reasoning.Len() == 0 && len(reply.toolCallsNow.get()) == 0
		c.Post(func() {
			if seq != sh.chatSeq {
				return
			}
			if err != nil && !errors.Is(err, context.Canceled) {
				sh.chatError.Set(err.Error())
				failed := &chatFailedAttempt{
					history:  append([]chat.Message(nil), prior...),
					userText: userText,
				}
				if empty {
					// A request that failed before any text, reasoning
					// or tool call came leaves no empty assistant
					// message in the conversation.
					sh.removeChatMessage(reply)
				} else {
					failed.partial = reply
				}
				sh.chatFailed = failed
			}
			reply.stats.Set(finalStats)
			reply.toolCalls.Set(reply.toolCallsNow.get())
			endThinking(reply)
			reply.thinkingOpen.Set(false)
			reply.done.Set(true)
			sh.chatStreaming.Set(false)
		})
		save.saveReply(topicId, content.String(), err)
	}()
}
