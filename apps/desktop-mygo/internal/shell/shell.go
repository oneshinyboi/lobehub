// Package shell is the LobeHub desktop shell: a left sidebar with the brand
// and the sections, a header naming the selected section, and that section's
// placeholder content area. It is drawn with MyGo's native ui package; the
// colours come from the window theme's palette, so the shell follows the
// system light and dark appearance.
package shell

import (
	"context"
	"net/http"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/documents"
	knowledgebases "github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/knowledge-bases"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/recent"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
)

// Brand is the product name shown at the top of the sidebar.
const Brand = "LobeHub"

// DefaultID is the section selected when the shell opens.
const DefaultID = "chats"

// Section is one item of the sidebar and the placeholder content the shell
// shows while it is selected.
type Section struct {
	// ID identifies the section in the sidebar's selection.
	ID string
	// Label is the sidebar item's text and the header's text.
	Label string
	// Placeholder is the placeholder text of the section's content area.
	Placeholder string
	// Icon is the LobeHub icon the sidebar row shows before its label.
	Icon *ui.SVG
}

// Sections are the shell's sections, in sidebar order, each with LobeHub's
// icon: Home for the Home row (id chats, LobeHub's tab.home), Bot for
// Agents, LibraryBig for Library and Settings for Settings. Placeholder is
// the placeholder text of a section with no surface yet: the Home section
// shows the Home surface (homeSection), Library the Docs surface
// (docsSurface) and Settings the sign-in panel or the settings surface.
// LobeHub has no Browser section: the in-app browser is the conversation
// working panel's Browser tab (workingPanelBrowserContent). LobeHub has no
// Pages section either: the Library row is the single entry to the Docs
// surface, as LobeHub's useNavLayout lists only its resource row (the old
// /page URLs only redirect to /resource).
var Sections = []Section{
	{ID: "chats", Label: "Home", Icon: homeIcon},
	{ID: "agents", Label: "Agents", Placeholder: "Agents placeholder", Icon: botIcon},
	{ID: "library", Label: "Library", Icon: libraryIcon},
	{ID: "settings", Label: "Settings", Placeholder: "Settings placeholder", Icon: settingsIcon},
}

// SidebarWidth is the width of the sidebar in DIPs.
const SidebarWidth = 240

// contentPadding is the padding of the content column (the window beside the
// sidebar) on every side, in DIPs. The chat split sits inside it.
const contentPadding = 24

var (
	// layout is the body under the title bar: the sidebar and the content
	// filling what the title bar leaves.
	layout = s.Of(
		s.Grow(1),
		s.Width(s.Fill),
		s.MinHeight(0),
		s.Align(s.Stretch),
		s.Background(s.Palette.Background),
	)
	sidebar = s.Of(
		s.Width(SidebarWidth),
		s.Direction(s.Vertical),
		s.Padding(0),
		s.Gap(0),
		s.Overflow(s.Visible),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	brand = s.Of(
		s.Padding(4, 8, 12, 8),
		s.FontSize(20),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	content = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Padding(contentPadding),
		s.Gap(12),
		s.Background(s.Palette.Background),
	)
	header = s.Of(
		s.FontSize(24),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	placeholder = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.TextMuted),
	)
)

// Shell is the desktop shell's state: the selected section and, when the app
// has them, the sign-in area's view of the auth service and the workspace
// and agents of the session.
type Shell struct {
	selected *ui.Signal[string]

	// authSvc is the sign-in service; nil leaves the shell without the
	// sign-in area.
	authSvc     *auth.Service
	phase       *ui.Signal[auth.Phase]
	serverURL   *ui.Signal[string]
	authError   *ui.Signal[string]
	serverInput *ui.Signal[string]

	// homeInput is the Home composer's prompt text and homeComposer its
	// TextArea, which a starter suggestion gives the focus. homeAgentID is
	// the agent the Home prompt goes to ("" for the first loaded agent),
	// homeAgentOpen is whether the Home agent selector's popup shows, and
	// userName is the signed-in user's display name for the Home greeting
	// ("" while signed out or unknown), loaded from GET /api/v1/users/me.
	// profileCtx is the view's context the profile answer posts to:
	// profileSeq drops an answer the sign-in state moved under, and
	// profilePhase is the auth phase the profile last followed.
	homeInput     *ui.Signal[string]
	homeComposer  *ui.TextAreaElement
	homeAgentID   *ui.Signal[string]
	homeAgentOpen *ui.Signal[bool]
	userName      *ui.Signal[string]
	profileCtx    *ui.Context
	profileSeq    int
	profilePhase  auth.Phase

	// settingsTab is the settings sidebar's selected tab ("profile" at
	// start) and settingsQuery the settings search field's text: what the
	// user typed to filter the setting rows.
	settingsTab   *ui.Signal[string]
	settingsQuery *ui.Signal[string]

	// profile is the signed-in user's profile as the Profile page shows it,
	// loaded from GET /api/v1/users/me when Settings opens (and when signing
	// in); profileError what the page says when the load failed, and
	// profileLoading marks a load in flight so one is not started twice.
	profile        *ui.Signal[userProfile]
	profileError   *ui.Signal[string]
	profileLoading bool
	// profileNameDraft and profileUsernameDraft are the Fullname and
	// Username fields' text, profileFullNameSaving and profileUsernameSaving
	// whether their save request is in flight (their fields are disabled
	// while it is) and profileFullNameErr and profileUsernameErr the line
	// under the field.
	profileNameDraft      *ui.Signal[string]
	profileFullNameSaving *ui.Signal[bool]
	profileFullNameErr    *ui.Signal[string]
	profileUsernameDraft  *ui.Signal[string]
	profileUsernameSaving *ui.Signal[bool]
	profileUsernameErr    *ui.Signal[string]
	// profileInterests is the user's interests as the Interests row shows
	// them — LobeHub's interest area keys and the user's own tags,
	// normalized (user.getUserState) — with profileInterestsErr the line a
	// failed save shows, profileInterestsSeq dropping a failed save's
	// rollback a newer change superseded, profileInterestDraft the custom
	// interest field's text and profileInterestInput whether it shows.
	profileInterests     *ui.Signal[[]string]
	profileInterestsErr  *ui.Signal[string]
	profileInterestsSeq  int
	profileInterestDraft *ui.Signal[string]
	profileInterestInput *ui.Signal[bool]
	// openExternal opens an external link in the system browser — the Email
	// row's "Update email" opens the web app's profile page there. nil is
	// mygo.Shell.OpenExternal; SetOpenExternal replaces it.
	openExternal func(string) error

	// interestsSeq drops an interests answer (user.getUserState) the
	// sign-in state moved under.
	interestsSeq int

	// sess is the session manager; nil leaves the sidebar and the Agents
	// section without workspace and agents.
	sess          *session.Manager
	workspaceName *ui.Signal[string]
	agentList     *ui.Signal[[]agents.Agent]
	sessionStatus *ui.Signal[session.Status]
	sessionError  *ui.Signal[string]
	// agentQuery is the Agents directory's search text: what the user typed
	// into the directory's search field, narrowing the cards to the agents
	// whose title or description holds it.
	agentQuery *ui.Signal[string]

	// workspaceMenuOpen and helpMenuOpen are whether the sidebar's workspace
	// menu and the footer's account menu show. sidebarFavorites is the ids of
	// the agents the user starred (the Favorites group), kept in memory for
	// the signed-in session and cleared when signing out.
	workspaceMenuOpen *ui.Signal[bool]
	helpMenuOpen      *ui.Signal[bool]
	sidebarFavorites  *ui.Signal[[]string]

	// recents is the manager of the sidebar's Recents group and the All
	// recents drawer — the account's recent chats and pages from the server
	// — and the signals below mirror its state: recentsItems, recentsStatus,
	// recentsError, recentsValidating and recentsPageSize for the sidebar's
	// list, recentsAllItems, recentsAllStatus, recentsAllError and
	// recentsAllValidating for the drawer's 50-row list. recentsCollapsed is
	// whether the Recents section is collapsed, recentsHoverRow the row key
	// under the pointer (a row shows its action button while hovered, as
	// LobeHub does) and recentsHoverHeader whether the section header is
	// hovered (its ⋯ menu button shows then). recentsDrawerOpen and
	// recentsDrawerQuery are the All
	// recents drawer's state; recentsRename* the Rename dialog's and
	// recentsDelete* the Delete confirmation's. recentsDeleteSeq drops a
	// topic file check a newer check or a sign-out superseded, and recentsCtx
	// is the view's context the background answers post to.
	recents                  *recent.Manager
	recentsItems             *ui.Signal[[]recent.Item]
	recentsStatus            *ui.Signal[recent.Status]
	recentsError             *ui.Signal[string]
	recentsValidating        *ui.Signal[bool]
	recentsPageSize          *ui.Signal[int]
	recentsCollapsed         *ui.Signal[bool]
	recentsHoverRow          *ui.Signal[string]
	recentsHoverHeader       *ui.Signal[bool]
	recentsAllItems          *ui.Signal[[]recent.Item]
	recentsAllStatus         *ui.Signal[recent.Status]
	recentsAllError          *ui.Signal[string]
	recentsAllValidating     *ui.Signal[bool]
	recentsDrawerOpen        *ui.Signal[bool]
	recentsDrawerQuery       *ui.Signal[string]
	recentsRenameOpen        *ui.Signal[bool]
	recentsRenameItem        recent.Item
	recentsRenameDraft       *ui.Signal[string]
	recentsRenameSaving      *ui.Signal[bool]
	recentsRenameErr         *ui.Signal[string]
	recentsDeleteOpen        *ui.Signal[bool]
	recentsDeleteItem        recent.Item
	recentsDeleteHasFiles    *ui.Signal[bool]
	recentsDeleteRemoveFiles *ui.Signal[bool]
	recentsDeleteSaving      *ui.Signal[bool]
	recentsDeleteErr         *ui.Signal[string]
	recentsDeleteSeq         int
	recentsCtx               *ui.Context

	// chatSvc sends messages for the open chat; nil leaves no chat.
	chatSvc *chat.Service
	// hist loads the open agent's conversations and the selected topic's
	// messages; nil leaves the chat without conversation history.
	hist *history.Manager
	// chatTabs is the window's tab strip — every tab the window holds in
	// the order it holds them, each a route (a screen) — as the strip shows
	// them, and chatTabActive is the active tab's id. winTabs is the tab
	// list the signals mirror, winTabActive the active tab's id, winClosed
	// the closed stack the Reopen closed tab control undoes, tabHistories
	// each tab's own view history (for Back and Forward) and winNewChat an
	// agent's unsaved new-chat view kept while its route is not shown.
	// Signing out resets the window to one tab on the screen shown.
	// chatTabsSize is the width the strip measured (Element.Size) for the
	// tab layout, and chatTabOverflowOpen whether the overflow control's
	// menu of the tabs that did not fit shows.
	//
	// chatTabDrop is the candidate drop a drag of a tab previews — the
	// strip's order with the dragged tab at that slot and in that run —
	// empty while no drag previews one; chatTabDrag is the press on a tab
	// that drives the drag (nil while no press is on a tab), and
	// chatTabsStrip the strip the drag measures its pointer from.
	chatTabs            *ui.Signal[[]chatTab]
	chatTabActive       *ui.Signal[string]
	chatTabsSize        ui.Reader[ui.Size]
	chatTabOverflowOpen *ui.Signal[bool]
	chatTabDrop         *ui.Signal[chatTabDrop]
	chatTabDrag         *chatTabDrag
	chatTabsStrip       ui.Element
	winTabs             []chatTab
	winTabActive        string
	winTabSeq           int
	winClosed           [][]chatClosedTab
	tabHistories        map[string]*tabHistory
	winNewChat          map[string]chatNewState
	// topicTitles remembers each conversation's title the shell has seen —
	// from the loaded conversations, a selected row or a rename — so a tab's
	// title resolves while the agent's list is loading or closed (as
	// LobeHub's tab cache keeps tab titles).
	topicTitles map[string]string

	// chatOpen is whether the Agents section shows an open chat.
	chatOpen  *ui.Signal[bool]
	chatTitle *ui.Signal[string]
	// chatAgent is the open agent's chat configuration, and chatAgentId,
	// chatAgentTitle and chatAgentInfo its id, display title and the agent
	// the Agents list holds — the one whose avatar its message headers draw.
	// chatAgentID mirrors chatAgentId as a signal: the view history follows
	// it, so switching from one agent's chat to another's (the section and
	// the chat open unchanged) is recorded as a view of its own.
	chatAgent        chat.Agent
	chatAgentId      string
	chatAgentID      *ui.Signal[string]
	chatAgentTitle   string
	chatAgentInfo    agents.Agent
	chatMessages     *ui.Signal[[]*chatMessage]
	chatInput        *ui.Signal[string]
	chatError        *ui.Signal[string]
	chatFailed       *chatFailedAttempt
	chatStreaming    *ui.Signal[bool]
	chatMD           markdown.Options
	chatList         *ui.ListElement[*chatMessage, int]
	chatCtx          *ui.Context
	chatNext         int
	chatSeq          int
	chatCancel       context.CancelFunc
	chatTopics       *ui.Signal[[]history.Topic]
	chatTopicsStatus *ui.Signal[history.Status]
	chatTopicsError  *ui.Signal[string]
	chatTopicsTotal  *ui.Signal[int]
	chatTopicId      *ui.Signal[string]
	// chatRouteTopic is the route topic of the open chat: the selected
	// conversation's id (chatTopicId), or the topic the first send created
	// (chatSaveTopicId) before it is selected, "" for a new chat. The view
	// watch follows it, so an agent tab's route is the conversation the chat
	// shows.
	chatRouteTopic     *ui.Signal[string]
	chatMessagesStatus *ui.Signal[history.Status]
	chatMessagesErr    *ui.Signal[string]
	chatHistoryMsgs    []history.Message

	// chatSaveTopicId is the server conversation the open chat saves its
	// messages to: a selected saved topic's id, or the topic its first send
	// created for a new chat ("" until then). chatSaveErr is the error line
	// a failed save shows in the chat, and chatSaveLive marks whether the
	// chat a reply's save belongs to is still the open one.
	chatSaveTopicId string
	// chatConversation is the open conversation's key for state kept per
	// conversation (its browser page): "topic:<id>" for a conversation saved
	// on the server and "draft:<agentId>" for a new chat, "" with no chat
	// open. syncChatConversation keeps it following the open conversation.
	chatConversation *ui.Signal[string]
	chatSaveErr      *ui.Signal[string]
	chatSaveLive     *chatSaveLive

	// chatBranching is whether a topic.forkTopic request for a message's
	// Branch action is in flight: every Branch button shows disabled while
	// it is. chatBranchErr is the error line a failed branch shows in the
	// chat, and chatBranchSeq drops a branch answer the chat or the
	// selected conversation changed under.
	chatBranching *ui.Signal[bool]
	chatBranchErr *ui.Signal[string]
	chatBranchSeq int

	// chatTranslating is whether a chat.translate request for an assistant
	// message is in flight: every message's Translate action shows
	// disabled while it is. chatTranslateSeq drops a translation answer
	// the chat or the selected conversation changed under.
	chatTranslating  *ui.Signal[bool]
	chatTranslateSeq int

	// chatClearConfirm is whether the Clear confirmation dialog is open,
	// chatClearing whether a clear request (message.removeMessagesByAssistant
	// and, for a saved conversation, topic.removeTopic) is in flight — the
	// Clear button is disabled while it is — and chatClearErr is the error
	// line a failed clear shows in the chat. chatClearSeq drops a clear
	// answer the chat or the selected conversation changed under.
	chatClearConfirm *ui.Signal[bool]
	chatClearing     *ui.Signal[bool]
	chatClearErr     *ui.Signal[string]
	chatClearSeq     int

	// chatTopicEdit is the conversation whose title is edited inline in the
	// agent sidebar's Topics section, "" for none, and chatTopicDraft is the editor's
	// text. chatTopicConfirm is the conversation awaiting delete
	// confirmation, "" for none. chatTopicBusy is the conversation whose
	// rename, pin or delete request is in flight, "" for none, and
	// chatTopicActionErr is the error line a failed one shows in the column.
	chatTopicEdit      *ui.Signal[string]
	chatTopicDraft     *ui.Signal[string]
	chatTopicConfirm   *ui.Signal[string]
	chatTopicBusy      *ui.Signal[string]
	chatTopicActionErr *ui.Signal[string]

	// chatTopicsMore is whether the next page of conversations (the column's
	// Show more button) is loading: the button is disabled while it is.
	chatTopicsMore *ui.Signal[bool]

	// chatTopicSearch is the Topics search field's text:
	// what the user typed. chatTopicSearchFor is the keyword of the search
	// whose outcome the column shows, "" while the column is not in search
	// mode. chatTopicSearchStatus is where that search stands — Idle (no
	// search mode, the topic.getTopics list shows), Loading (the request is
	// in flight), Ready (its rows show) or Error (chatTopicSearchErr says
	// why). chatTopicSearchTopics are the rows the search returned, and
	// chatTopicSearchSeq drops an answer a newer search, a clear or a reset
	// superseded.
	chatTopicSearch       *ui.Signal[string]
	chatTopicSearchFor    string
	chatTopicSearchStatus *ui.Signal[history.Status]
	chatTopicSearchErr    *ui.Signal[string]
	chatTopicSearchTopics *ui.Signal[[]history.Topic]
	chatTopicSearchSeq    int

	// agentSwitchOpen and agentSwitchQuery are the agent sidebar header's
	// switch popover: whether it shows and its search field's text. It lists
	// the loaded agents to open another agent's chat from the agent route.
	// agentSwitchRecents are the recently opened agents' ids, newest first
	// (LobeHub's switcher recents): the popover's Recent rows.
	agentSwitchOpen    *ui.Signal[bool]
	agentSwitchQuery   *ui.Signal[string]
	agentSwitchRecents *ui.Signal[[]string]
	// topicRowHover is the conversation row the pointer is over (its topic
	// id): a row shows its trailing actions while hovered, as LobeHub's
	// NavItem reveals its actions on hover; "" while no row is hovered.
	topicRowHover *ui.Signal[string]
	// topicsCollapsed is whether the agent sidebar's Topics section is
	// collapsed and collapsedTopicGroups the topic groups that are, by group
	// id (the Pinned favourites group and the updated-time buckets).
	topicsCollapsed      *ui.Signal[bool]
	collapsedTopicGroups *ui.Signal[map[string]bool]
	// topicSearchInput is the agent sidebar's Topics search field, so the
	// Search row can give it the focus; nil while the field is not shown.
	topicSearchInput *ui.TextInputElement

	// chatTopicMenuOpen is whether the chat header's ⋯ topic menu shows — the
	// open topic's information and its actions — and chatWorkingPanelOpen the
	// user's own choice to see the right-hand working panel, which the
	// header's Overview toggle and Working panel button open and close. The
	// panel renders only while the message column keeps room for it
	// (chatWorkingPanelShown), so this choice is kept across a narrow window
	// and the panel comes back when the window widens. chatWorkingPanelTab is
	// the tab shown in the panel: "overview" (the default) or "browser".
	chatTopicMenuOpen    *ui.Signal[bool]
	chatWorkingPanelOpen *ui.Signal[bool]
	chatWorkingPanelTab  *ui.Signal[string]

	// contentSize is the content column's measured size (Element.Size), the
	// window minus the 240 DIP sidebar: the working panel works out the
	// message column's width from it (chatWorkingPanelFits).
	contentSize ui.Reader[ui.Size]

	// chatComposer is the chat's Message field, under a new chat and under
	// a selected saved conversation's messages: Edit gives it the focus.
	chatComposer *ui.TextAreaElement

	// chatTypoBar is whether the composer shows its formatting toolbar: the
	// Plus menu's Formatting tool switch turns it on and off, off at start.
	// chatTypoUnderlined tells whether the Message field's selection lies
	// inside an <ins> … </ins> span: the toolbar's Underline button shows its
	// active state while it does, synced after every frame and after each
	// edit the toolbar makes.
	chatTypoBar        *ui.Signal[bool]
	chatTypoUnderlined *ui.Signal[bool]

	// chatUploads holds each conversation's composer uploads in memory,
	// keyed like drafts (draftKey): the files chosen in the conversation's
	// composer, uploading or uploaded. chatUploadList is the open
	// conversation's list the composer's chips show — switching
	// conversations restores that conversation's files, and uploads are
	// never written to drafts.json. chatUploadSeq numbers uploads (their
	// chips' keys), chatUploadGen counts resets (signing out drops the
	// answers of uploads in flight), chatUploadErr is the error line a
	// failed upload shows in the chat, and chatPlusOpen is whether the Plus
	// menu shows. chatPlusAttachmentsOpen and chatPlusVaultOpen are whether
	// the menu's Attachments and Vault submenus show beside their rows: the
	// menu closes them with itself and they open closed.
	chatUploads             map[string][]chatUpload
	chatUploadList          *ui.Signal[[]chatUpload]
	chatUploadSeq           int
	chatUploadGen           int
	chatUploadErr           *ui.Signal[string]
	chatPlusOpen            *ui.Signal[bool]
	chatPlusAttachmentsOpen *ui.Signal[bool]
	chatPlusVaultOpen       *ui.Signal[bool]
	// uploadHTTP is the HTTP client uploads go through; pickFiles chooses the
	// files of the Plus menu's Upload file or image item (nil opens the
	// system file picker, tests answer without a native dialog).
	uploadHTTP *http.Client
	pickFiles  func() ([]string, error)

	// chatVaultStatus is how the Vault submenu's credential list stands —
	// Idle (not fetched yet), Loading, Ready (chatVaultCreds holds the list
	// the signed-in account returned) or Error (chatVaultErr says why) —
	// chatVaultCreds is that list, and chatVaultSeq drops an answer the
	// submenu closing or a newer load superseded.
	chatVaultStatus *ui.Signal[history.Status]
	chatVaultCreds  *ui.Signal[[]contextCredential]
	chatVaultErr    *ui.Signal[string]
	chatVaultSeq    int

	// chatApprovalMode is the control bar's approval mode — auto-run (Auto
	// approve) at start — and chatApprovalOpen whether its mode dropdown
	// shows; chatDeviceOpen whether the device chip's dropdown shows.
	chatApprovalMode *ui.Signal[approvalMode]
	chatApprovalOpen *ui.Signal[bool]
	chatDeviceOpen   *ui.Signal[bool]

	// drafts keeps each conversation's unsent composer text: the open
	// agent's new chat (no topic selected) and each saved topic, separately
	// per agent. draftsPath is drafts.json in the app's user data directory
	// ("" keeps drafts in memory only), draftsRev counts changes to the set
	// of conversations holding a draft so the Topics rows' [Draft] hints
	// follow, and draftsClock is the last timestamp used to
	// order the oldest draft.
	drafts      map[string]draftEntry
	draftsPath  string
	draftsRev   *ui.Signal[int]
	draftsClock int64

	// inputHistory holds each agent's sent prompts, newest first, kept in
	// history.json beside drafts.json: the same trimmed prompt sent again
	// moves to the front instead of duplicating, and at most
	// MaxInputHistory entries are kept per agent. inputHistoryPath is
	// history.json in the app's user data directory ("" keeps the history
	// in memory only) and inputHistoryClock is the last timestamp used, so
	// the timestamps stay in order. inputHistoryOpen and
	// inputHistoryActive are the composer's input-history popup: whether
	// it shows, and which of the rows inputHistoryShown — the open agent's
	// entries as the popup opened, newest first — is the active one.
	inputHistory       map[string][]inputHistoryEntry
	inputHistoryPath   string
	inputHistoryClock  int64
	inputHistoryOpen   *ui.Signal[bool]
	inputHistoryActive *ui.Signal[int]
	inputHistoryShown  []inputHistoryEntry

	// chatModelOverride is the open agent's model choice from the picker,
	// zero while the agent's own Provider and Model are used;
	// chatModelChoices holds each agent's choice for the signed-in session.
	// chatModelOpen and chatModelQuery are the model picker popup's state,
	// and chatModelRail is its selected rail tab: an enabled provider's id
	// or modelFavoritesTab (the Favorites star); it is "" while a search
	// spans every provider.
	chatModelOverride *ui.Signal[modelChoice]
	chatModelChoices  map[string]modelChoice
	chatModelOpen     *ui.Signal[bool]
	chatModelQuery    *ui.Signal[string]
	chatModelRail     *ui.Signal[string]

	// chatEffortByAgent and chatEffortByTopic keep the reasoning effort
	// the user picked: chatEffortByAgent maps an agent's id to the level
	// its new chats use, chatEffortByTopic maps a saved conversation's id
	// to "provider/model\x00level" — the level pinned for that model in
	// that conversation. chatEffortSlider is the picker's reasoning-effort
	// slider position (the level's index) while the picker shows.
	chatEffortByAgent *ui.Signal[map[string]string]
	chatEffortByTopic *ui.Signal[map[string]string]
	chatEffortSlider  *ui.Signal[float64]

	// chatEffortWrites is the queue of reasoning-effort saves, run one at a
	// time in pick order; chatEffortWriteSeq numbers the picks and
	// chatEffortLastSeq holds each scope's latest pick's number, so a failed
	// save only rolls back a pick no later pick replaced.
	chatEffortWrites   chan chatEffortWrite
	chatEffortWriteSeq int
	chatEffortLastSeq  map[string]int

	// chatTopicModel is the open saved conversation's pinned model: the
	// selected conversation's Model and Provider when both are set, or
	// those of the topic a new chat's first send created, zero while it
	// pins none. chatModelBusy is whether a topic.updateTopicModel request
	// for the open conversation is in flight — the model chip is disabled
	// while it is — and chatModelErr is the error line a failed
	// update shows in the chat; chatModelSeq drops an answer the chat or
	// conversation changed under.
	chatTopicModel *ui.Signal[modelChoice]
	chatModelBusy  *ui.Signal[bool]
	chatModelErr   *ui.Signal[string]
	chatModelSeq   int

	// browsers is each conversation's browser state (its address, URL,
	// loading state and history) by the conversation's key ("topic:<id>" or
	// "draft:<agentId>"), so each conversation keeps its own page while the
	// working panel closes or another conversation opens. browser is the
	// window's one browser page and web view, which every conversation's
	// Browser tab drives: MyGo 1.0.0-beta.19 on Linux paints only the first
	// live web view of a window. browserSource makes that page and web view:
	// nil makes a web view of the shell's window (windowBrowserPage);
	// SetBrowserFactory replaces it.
	browsers      map[string]*browserTab
	browser       *browserPage
	browserSource func() (page, ui.NativeWebView)

	// docsSection and docsItem are where the Docs surface — the Library
	// section's two-pane surface — shows: the category section's
	// key ("home", "drive", "library", "works") or the view an opened item
	// shows ("page" for a document, "kb" for a knowledge base), with
	// docsItem that document or knowledge base's id ("" for a section).
	docsSection *ui.Signal[string]
	docsItem    *ui.Signal[string]
	// docsStatus is how loading the Docs surface's lists stands, with
	// docsError the message a failed load shows. docsBases holds the
	// server's knowledge bases (KnowledgeBasesList), docsMyDocs the user's
	// own documents and docsSharedDocs the documents teammates shared in a
	// workspace (DocumentsList), with docsSharedErr the message a failed
	// shared load shows.
	docsStatus       *ui.Signal[history.Status]
	docsError        *ui.Signal[string]
	docsBases        *ui.Signal[[]knowledgebases.KnowledgeBaseListItem]
	docsMyDocs       *ui.Signal[[]documents.DocumentSummary]
	docsSharedDocs   *ui.Signal[[]documents.DocumentSummary]
	docsSharedStatus *ui.Signal[history.Status]
	docsSharedErr    *ui.Signal[string]
	// docsLoaded says the shell holds the knowledge bases and the user's
	// documents, docsLoading and docsSharedLoading whether a load is in
	// flight, docsSeq and docsSharedSeq drop answers a sign-out or a newer
	// load superseded, and docsCtx is the view's context the answers post
	// to.
	docsLoaded        bool
	docsLoading       bool
	docsSharedLoading bool
	docsSeq           int
	docsSharedSeq     int
	docsCtx           *ui.Context
	// docsRestoredSel is the sidebar section a Back or Forward restored the
	// view to while it changed the selection: the selection watch skips its
	// landing for that change so the restored Docs place stays.
	docsRestoredSel string

	// zoom is the window's zoom percentage: the window's content is zoomed
	// by it through zoomCtx, the view's context. LobeHub's title bar shows no
	// zoom level — zoom is an application-menu action, here the window's keys
	// (registerTitleBarShortcuts).
	zoom    *ui.Signal[int]
	zoomCtx *ui.Context

	// clockOpen is whether the title bar's Clock button shows its
	// RecentlyViewed popover; clockRecent and clockPinned are the pages the
	// popover lists — the window's recently viewed pages and the pages the
	// user pinned — with pinnedPath the pinned-pages.json file they are
	// written to ("" keeps the pinned pages in memory only).
	clockOpen   *ui.Signal[bool]
	clockRecent *ui.Signal[[]titlebarPage]
	clockPinned *ui.Signal[[]titlebarPage]
	pinnedPath  string

	// windowMaximized is whether the window is maximized, as the title bar's
	// maximize button shows it: the restore glyph and name while true. The
	// window's OnMaximize and OnUnmaximize events set it.
	// minimizeWindow, toggleMaximizeWindow and closeWindow are what the
	// window control buttons do; nil acts on the window the shell runs in
	// (SetWindowControls replaces them for tests).
	windowMaximized      *ui.Signal[bool]
	minimizeWindow       func()
	toggleMaximizeWindow func()
	closeWindow          func()

	// connectionOpen is whether the Connection drawer shows — the title bar's
	// status icon opens it — with connectionShowEndpoint whether its sign-in
	// view shows the self-hosted server's URL field and connectionEndpoint
	// that field's text. connectionSignInMethod names the sign-in method the
	// drawer's last attempt used ("cloud" or "selfhost", "" for none),
	// connectionSignInError its failure for the Alert, and signInRemaining
	// the seconds left of a waiting sign-in (0 hides the countdown).
	connectionOpen         *ui.Signal[bool]
	connectionShowEndpoint *ui.Signal[bool]
	connectionEndpoint     *ui.Signal[string]
	connectionSignInMethod *ui.Signal[string]
	connectionSignInError  *ui.Signal[string]
	signInRemaining        *ui.Signal[int]
	signInCancel           func()

	// themeMode is the ThemeButton's choice (mygo.ThemeSystem, ThemeLight or
	// ThemeDark), themeMenuOpen whether its Automatic / Light / Dark menu
	// shows, themePath the appearance.json file the choice is saved in ("" in
	// memory only) and themeApply hands the choice to the app's appearance
	// (nil uses MyGo's theme module); tests replace it with a recorder.
	themeMode     *ui.Signal[string]
	themeMenuOpen *ui.Signal[bool]
	themePath     string
	themeApply    func(string)

	// canBack and canForward say whether the active tab's history has an
	// entry in that direction — the title bar's Back and Forward enabled
	// state. windowTitle is the OS window title the shell set last.
	// agentTrails is each tab's back-origin trail — the last page outside
	// an agent chat and each agent chat entered from it in that tab — which
	// the agent sidebar's Back button walks back to its origin, as
	// LobeHub's per-owner backOrigin does: switching tabs is not a
	// navigation, so each tab keeps its own trail.
	agentTrails map[string][]agentTrailEntry
	canBack     *ui.Signal[bool]
	canForward  *ui.Signal[bool]
	windowTitle *ui.Signal[string]
}

// New returns a shell with the Home section selected and no sign-in area.
func New() *Shell {
	sh := &Shell{selected: ui.NewSignal(DefaultID)}
	sh.initChrome()
	sh.initTitlebarPages(nil)
	sh.initTheme(nil)
	sh.initSidebar()
	sh.initAgentSidebar()
	sh.initHome()
	sh.initAgents()
	sh.initSettings()
	sh.initDocs()
	sh.initChatTabs()
	return sh
}

// SetOpenExternal replaces how the shell opens an external link in the
// system browser: nil restores mygo.Shell.OpenExternal, as the sign-in flow
// opens its authorization page. Tests hand in a recorder.
func (sh *Shell) SetOpenExternal(fn func(string) error) {
	sh.openExternal = fn
}

// openExternalURL hands u to the system browser — mygo.Shell.OpenExternal
// unless SetOpenExternal replaced it — and returns its error.
func (sh *Shell) openExternalURL(u string) error {
	if sh.openExternal != nil {
		return sh.openExternal(u)
	}
	return mygo.Shell.OpenExternal(u)
}

// Close stops the shell's background work: a reply in flight is cancelled
// and the conversation history and recent-list loaders are closed.
func (sh *Shell) Close() {
	sh.cancelChatStream()
	if sh.hist != nil {
		sh.hist.Close()
	}
	if sh.recents != nil {
		sh.recents.Close()
	}
}

// current returns the section the sidebar selects, falling back to the
// first section for an ID that names none.
func (sh *Shell) current() Section {
	id := sh.selected.Get()
	for _, sec := range Sections {
		if sec.ID == id {
			return sec
		}
	}
	return Sections[0]
}

// View builds the shell's elements. It runs once, as the window opens, and
// the bindings read the selected section again as the sidebar changes it.
func (sh *Shell) View() {
	sh.zoomCtx = ui.Current()
	sh.watchWindowState()
	if sh.chatSvc != nil {
		sh.chatCtx = ui.Current()
	}
	if sh.authSvc != nil {
		sh.bindAuth()
	}
	sh.bindSettings()
	if sh.hist != nil {
		sh.bindHistory()
	}
	if sh.recents != nil {
		sh.bindRecents()
	}
	if sh.sess != nil {
		sh.bindSession()
	}
	sh.bindDocs()
	sh.bindTabs()
	sh.bindChrome()
	ui.Column().Style(windowLayout).Children(func() {
		sh.titleBarView()
		ui.Row().Style(layout).Children(func() {
			ui.Sidebar(sh.selected, func() {
				ui.Show(sh.agentSidebarShown, func() {
					sh.agentSidebarView()
				}, func() {
					sh.sidebarHeader()
					ui.Column().Style(sidebarScroll).Children(func() {
						for _, sec := range Sections {
							if isDocsSection(sec.ID) {
								sh.docsShellItem(sec)
								continue
							}
							ui.SidebarItem(sec.ID, sec.Icon, sec.Label)
						}
						sh.sidebarGroups()
					})
				})
				sh.sidebarFooter()
			}).Label("Sections").Style(sidebar)
			ui.Show(sh.settingsSurfaceShown, func() {
				sh.settingsSurface()
			}, func() {
				ui.Show(sh.docsShown, func() {
					sh.docsSurface()
				}, func() {
					contentColumn := ui.Column().Style(content)
					sh.contentSize = contentColumn.Size()
					contentColumn.Children(func() {
						ui.Show(func() bool { return sh.current().ID == "chats" }, func() {
							sh.homeSection()
						}, func() {
							ui.Row().Style(headerRow).Children(func() {
								ui.Text(func() string { return sh.headerLabel() }).Role(ui.RoleHeading).Level(1).Style(header)
								sh.chatTopicMenuButton()
								ui.Spacer()
								sh.chatWorkingPanelToggles()
							})
							ui.Divider()
							if sh.authSvc == nil {
								ui.Text(func() string { return sh.current().Placeholder }).Style(placeholder)
								return
							}
							ui.Show(func() bool { return sh.current().ID == "settings" }, func() {
								sh.authPanel()
							}, func() {
								if sh.sess == nil {
									ui.Text(func() string { return sh.current().Placeholder }).Style(placeholder)
									return
								}
								ui.Show(func() bool {
									return sh.current().ID == "agents" && sh.phase.Get() == auth.SignedIn
								}, func() {
									sh.agentsSection()
								}, func() {
									ui.Text(func() string { return sh.current().Placeholder }).Style(placeholder)
								})
							})
						})
					})
				})
			})
		})
		sh.recentsOverlayView()
		sh.connectionOverlayView()
		sh.recentsDialogs()
	})
}
