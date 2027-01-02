package shell

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
)

// The agent sidebar's texts, as LobeHub's AgentSidebar, NavPanel and topic
// locales word them: the back link's accessible name, the Search row
// (chat:tab.search), the Topics section title (topic:sidebar.title), and the
// topic groups' titles — the Pinned favourites (topic:pinned) and the
// updated-time buckets (topic:groupTitle.byTime.*).
const (
	agentSidebarBackLabel   = "Back to home"
	agentSidebarSearchLabel = "Search"
	topicsSectionLabel      = "Topics"
	topicsPinnedTitle       = "Pinned"
	topicsTodayTitle        = "Today"
	topicsYesterdayTitle    = "Yesterday"
	topicsWeekTitle         = "This week"
	topicsMonthTitle        = "This month"
	agentSwitchListLabel    = "Agents"
	agentSwitchSearchLabel  = "Search agents"
	agentSwitchSearchHint   = "Search agent..."
	agentSwitchEmptyLabel   = "No search results found"
	startNewTopicLabel      = "Start new topic"
)

// The topic groups' ids: the favourites group and LobeHub's fixed time
// buckets (getTimeGroupId); an earlier month of the current year is
// "YYYY-MM" and an earlier year is "YYYY".
const (
	topicsPinnedGroup    = "pinned"
	topicsTodayGroup     = "today"
	topicsYesterdayGroup = "yesterday"
	topicsWeekGroup      = "week"
	topicsMonthGroup     = "month"
)

var (
	// agentSidebarColumn is the agent sidebar's content column between the
	// panel's top and the shared footer: the header, the navigation rows and
	// the scrolling topics section, as LobeHub's SideBarLayout stacks them.
	agentSidebarColumn = s.Of(
		s.Direction(s.Vertical),
		s.Grow(1),
		s.MinHeight(0),
		s.Align(s.Stretch),
		s.Gap(0),
	)
	// agentSidebarHeader is the agent header row: the Back button and the
	// agent switch trigger, as LobeHub's SideBarHeaderLayout draws the
	// agent sidebar's header (6 DIP inline padding, 1 DIP top).
	agentSidebarHeader = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(2),
		s.Padding(1, 6, 0, 6),
		s.NoShrink(true),
	)
	// agentSidebarHeaderButton is a 28 DIP icon button of the agent header
	// (the Back link).
	agentSidebarHeaderButton = s.Of(
		s.Width(28),
		s.Height(28),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// agentSidebarSwitch is the header's agent trigger: the agent's avatar,
	// its name and the chevrons, as LobeHub's SidebarHeaderSelectTrigger.
	agentSidebarSwitch = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(2),
		s.Radius(6),
		s.MinWidth(32),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// agentSidebarNameStyle is the agent's name in the header trigger: 14 DIP
	// weight 500 in the text colour.
	agentSidebarNameStyle = s.Of(
		s.FontSize(14),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	// agentSidebarNav is the navigation list under the header: the Start new
	// topic and Search rows at the panel's 4 DIP inline inset, as LobeHub's
	// Nav list sits under the AgentSidebar header.
	agentSidebarNav = s.Of(
		s.Direction(s.Vertical),
		s.Padding(0, 4),
		s.Gap(1),
		s.Align(s.Stretch),
		s.NoShrink(true),
	)
	// agentNavRow is one navigation row of the agent sidebar: 36 DIP high,
	// the icon in a 28 DIP box and the label at 14 DIP, as LobeHub's NavItem.
	agentNavRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Width(s.Fill),
		s.Height(36),
		s.Padding(0, 4),
		s.Radius(8),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Disabled(s.Cursor(s.CursorDefault)),
	)
	// agentNavRowLabel is a navigation row's label: 14 DIP in the secondary
	// text colour.
	agentNavRowLabel = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.TextMuted),
		s.Grow(1),
		s.SingleLine(true),
	)
	// agentNavIconBox is the 28 DIP box a navigation row's 18 DIP glyph sits
	// centred in.
	agentNavIconBox = s.Of(
		s.Width(28),
		s.Height(28),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	)
	// agentSidebarScroll is the agent sidebar's scrolling body under the
	// header and the navigation rows: it fills the room above the footer and
	// scrolls when the topics do not all fit.
	agentSidebarScroll = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Overflow(s.Scroll),
		s.Padding(0, 4),
		s.Align(s.Stretch),
		s.Gap(1),
	)
	// topicsSection is the Topics accordion inside the agent sidebar's body.
	topicsSection = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Gap(0),
		s.Padding(0),
	)
	// topicsSectionHeaderRow is the Topics accordion's header row: the
	// collapse trigger filling it.
	topicsSectionHeaderRow = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(2),
	)
	// topicsSectionTrigger is the "Topics" trigger: the section title, the
	// agent's topic count and the collapse indicator inline at its end, as
	// LobeHub's accordion trigger (padding-block 4, padding-inline 8/4).
	topicsSectionTrigger = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Gap(4),
		s.Grow(1),
		s.Padding(4, 8, 4, 4),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// topicsSectionTitle is the "Topics" section title: 12 DIP weight 500 in
	// the secondary text colour.
	topicsSectionTitle = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
	)
	// topicsCount is the count beside the "Topics" title: 11 DIP, muted.
	topicsCount = s.Of(
		s.FontSize(11),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
	)
	// topicGroupStyle is one group of the topic list — the Pinned favourites
	// or a time bucket: its header and its rows.
	topicGroupStyle = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Gap(0),
	)
	// topicGroupTrigger is a group's header: 32 DIP high, its title at 12 DIP
	// weight 500 in the secondary text colour and the collapse indicator at
	// its end, as LobeHub's time group accordion header.
	topicGroupTrigger = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Gap(4),
		s.Width(s.Fill),
		s.Height(32),
		s.Padding(4, 8, 4, 4),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// topicGroupTitle is a group's title: 12 DIP weight 500, secondary.
	topicGroupTitle = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
	)
	// topicGroupRows is a group's rows: one per topic, with a 1 DIP gap.
	topicGroupRows = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Gap(1),
	)
	// topicsListStyle is the topic list's column: the groups and the Show
	// more button under them.
	topicsListStyle = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Gap(2),
	)
	// agentSwitchPanel is the agent switch popover's panel: the search field
	// over the agents list, as LobeHub's SwitcherMenu shows it.
	agentSwitchPanel = s.Of(
		s.MinWidth(200),
		s.Padding(8),
		s.Gap(8),
		s.Align(s.Stretch),
	)
	// agentSwitchList is the switch popover's agents list.
	agentSwitchList = s.Of(
		s.Direction(s.Vertical),
		s.Gap(1),
		s.Align(s.Stretch),
	)
	// agentSwitchRow is one agent row of the switch popover: its avatar and
	// its name.
	agentSwitchRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Width(s.Fill),
		s.Padding(4, 6),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
)

// initAgentSidebar sets up the agent sidebar's own state: whether the agent
// switch popover shows and its search text, whether the Topics section is
// collapsed and which topic groups are. It runs once, from the shell's
// constructors.
func (sh *Shell) initAgentSidebar() {
	sh.agentSwitchOpen = ui.NewSignal(false)
	sh.agentSwitchQuery = ui.NewSignal("")
	sh.topicsCollapsed = ui.NewSignal(false)
	sh.collapsedTopicGroups = ui.NewSignalFunc[map[string]bool](nil, nil)
}

// resetAgentSidebarState clears the agent sidebar's transient state — the
// switch popover, its search text and the collapsed sections — as signing
// out does.
func (sh *Shell) resetAgentSidebarState() {
	if sh.agentSwitchOpen != nil {
		sh.agentSwitchOpen.Set(false)
	}
	if sh.agentSwitchQuery != nil {
		sh.agentSwitchQuery.Set("")
	}
	if sh.topicsCollapsed != nil {
		sh.topicsCollapsed.Set(false)
	}
	if sh.collapsedTopicGroups != nil {
		sh.collapsedTopicGroups.Set(nil)
	}
	if sh.topicSearchInput != nil {
		sh.topicSearchInput = nil
	}
}

// agentSidebarShown reports, for a binding, whether the sidebar is the
// agent's sidebar: the Agents section with an agent's chat open, as LobeHub's
// nav panel shows the AgentSidebar on the /agent/:id route. Every other route
// keeps the global sidebar.
func (sh *Shell) agentSidebarShown() bool {
	return sh.chatHeaderShown()
}

// agentSidebarView builds the agent sidebar's content, the nav panel's layer
// on the agent route: the agent header (Back to Home and the agent switch),
// the Start new topic and Search rows, and the scrolling Topics section. The
// shared footer sits under it, as LobeHub's panel footer stays outside the
// swapped content.
func (sh *Shell) agentSidebarView() {
	ui.Column().Style(agentSidebarColumn).Key("agent-sidebar").Children(func() {
		sh.agentSidebarHeaderView()
		sh.agentSidebarNavView()
		ui.ScrollView().Style(agentSidebarScroll).Key("agent-sidebar-scroll").Children(func() {
			sh.topicsSectionView()
		})
	})
}

// agentSidebarHeaderView is the agent sidebar's header row: the Back button
// to Home and the agent switch trigger, as LobeHub's SideBarHeaderLayout
// heads AgentSidebar.
func (sh *Shell) agentSidebarHeaderView() {
	ui.Row().Style(agentSidebarHeader).Key("agent-sidebar-header").Children(func() {
		sh.agentSidebarBackButton()
		sh.agentSidebarSwitch()
		ui.Spacer()
	})
}

// agentSidebarBackButton is the agent header's Back link: a 28 DIP chevron
// button that shows the Home section, as LobeHub's BackButton leaves the
// agent route for "/".
func (sh *Shell) agentSidebarBackButton() {
	btn := ui.ButtonBase().
		Key("agent-sidebar-back").
		Label(agentSidebarBackLabel).
		Tooltip(agentSidebarBackLabel).
		Style(agentSidebarHeaderButton)
	btn.OnClick(sh.backToHomeFromAgent)
	btn.Children(func() {
		ui.Icon(chevronLeftIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
	})
}

// backToHomeFromAgent shows the Home section: the agent header's Back
// button. It is the same view change the sidebar's Home row makes, and it
// closes the agent switch popover if it shows.
func (sh *Shell) backToHomeFromAgent() {
	sh.closeAgentSwitch()
	if sh.selected != nil {
		sh.selected.Set("chats")
	}
}

// closeAgentSwitch closes the agent switch popover if it shows: leaving the
// agent route or switching agents.
func (sh *Shell) closeAgentSwitch() {
	if sh.agentSwitchOpen != nil {
		sh.agentSwitchOpen.Set(false)
	}
}

// agentSidebarTitle returns the open agent's display title for the agent
// header trigger, reading the signals it follows: the agent's Title or its
// id while the Chat has none, as the other agent rows name it. The chat's
// title signal is read too, so the binding follows an agent switch — opening
// another agent sets the chat's title to that agent's.
func (sh *Shell) agentSidebarTitle() string {
	if sh.chatOpen == nil || !sh.chatOpen.Get() {
		return ""
	}
	if sh.chatTitle != nil {
		_ = sh.chatTitle.Get()
	}
	if sh.chatAgentTitle != "" {
		return sh.chatAgentTitle
	}
	return sh.chatAgentId
}

// agentSidebarSwitch is the agent header's switch trigger: the agent's
// avatar, its name and the chevrons, as LobeHub's SidebarHeaderSelectTrigger
// shows the active agent. Clicking it opens the switch popover.
func (sh *Shell) agentSidebarSwitch() {
	btn := ui.ButtonBase().
		Key("agent-sidebar-agent").
		Label(sh.agentSidebarTitle).
		Style(agentSidebarSwitch)
	btn.OnClick(sh.toggleAgentSwitch)
	btn.Children(func() {
		ui.Dynamic(func() {
			title := sh.agentSidebarTitle()
			sidebarAvatar(title, 24, false)
			ui.Text(title).Style(agentSidebarNameStyle)
		})
		ui.Icon(chevronsUpDownIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
	})
	ui.Popover(btn, sh.agentSwitchOpen, func(panel ui.Element) {
		panel.Key("agent-switch-panel")
		panel.Style(agentSwitchPanel)
		sh.agentSwitchPanelView()
	}, ui.Placement{Side: ui.SideBottom, Offset: 4})
}

// toggleAgentSwitch opens or closes the agent switch popover: the header
// trigger's click. Opening it starts the search field empty.
func (sh *Shell) toggleAgentSwitch() {
	if sh.agentSwitchOpen == nil {
		return
	}
	if sh.agentSwitchOpen.Peek() {
		sh.agentSwitchOpen.Set(false)
		return
	}
	if sh.agentSwitchQuery != nil {
		sh.agentSwitchQuery.Set("")
	}
	sh.agentSwitchOpen.Set(true)
}

// agentSwitchPanelView fills the agent switch popover: a search field over
// the loaded agents, as LobeHub's SwitcherMenu lists them — each row the
// agent's avatar and name, the open agent marked, and a pick opening that
// agent's chat.
func (sh *Shell) agentSwitchPanelView() {
	ui.Column().Style(agentSwitchPanel).Children(func() {
		field := ui.SearchField(sh.agentSwitchQuery)
		field.Key("agent-switch-search")
		field.Label(agentSwitchSearchLabel)
		field.Placeholder(agentSwitchSearchHint)
		field.AutoFocus()
		ui.Column().Style(agentSwitchList).Role(ui.RoleList).Label(agentSwitchListLabel).Children(func() {
			ui.For(func() []agents.Agent { return sh.agentSwitchAgents() }, agentID, func(a agents.Agent) {
				sh.agentSwitchRowView(a)
			})
		})
		ui.Show(func() bool { return len(sh.agentSwitchAgents()) == 0 }, func() {
			ui.Text(agentSwitchEmptyLabel).Key("agent-switch-empty").Style(sidebarEmptyText)
		})
	})
}

// agentSwitchAgents returns the agents the switch popover lists: the loaded
// agents in server order, narrowed by the search field's text — an agent
// matches by its name, case-insensitively. It reads the signals, so call it
// inside a binding.
func (sh *Shell) agentSwitchAgents() []agents.Agent {
	if sh.agentList == nil {
		return nil
	}
	list := sh.agentList.Get()
	q := ""
	if sh.agentSwitchQuery != nil {
		q = strings.ToLower(strings.TrimSpace(sh.agentSwitchQuery.Get()))
	}
	if q == "" {
		return list
	}
	out := make([]agents.Agent, 0, len(list))
	for _, a := range list {
		if strings.Contains(strings.ToLower(session.AgentTitle(a)), q) {
			out = append(out, a)
		}
	}
	return out
}

// agentSwitchRowView is one agent of the switch popover: its avatar and its
// name, marked selected while it is the open agent; clicking it opens that
// agent's chat.
func (sh *Shell) agentSwitchRowView(a agents.Agent) {
	title := session.AgentTitle(a)
	row := ui.ButtonBase().
		Key("agent-switch-row-" + a.Id).
		Label(title).
		Style(agentSwitchRow)
	row.AccessSelected(func() bool { return a.Id == sh.chatAgentId })
	row.OnClick(func() { sh.pickAgentSwitch(a) })
	row.Children(func() {
		sidebarAvatar(title, 22, false)
		ui.Text(title).Style(sidebarRowLabel)
	})
}

// pickAgentSwitch closes the agent switch popover and opens the picked
// agent's chat, as choosing another agent does; picking the open agent only
// closes the popover.
func (sh *Shell) pickAgentSwitch(a agents.Agent) {
	sh.closeAgentSwitch()
	if a.Id == sh.chatAgentId {
		return
	}
	sh.openChat(a)
}

// agentSidebarNavView is the agent sidebar's navigation list under the
// header: the Start new topic row and the Search row, in LobeHub's Nav
// order.
func (sh *Shell) agentSidebarNavView() {
	ui.Column().Style(agentSidebarNav).Key("agent-sidebar-nav").Children(func() {
		sh.startNewTopicEntry()
		sh.agentSidebarSearchEntry()
	})
}

// startNewTopicEntry is the navigation list's Start new topic row, as
// LobeHub's Nav shows topic:actions.addNewTopic under the agent header: its
// MessageSquarePlus glyph beside the title. It opens the open agent's new
// chat — the same result as the chat's New chat control and the tab strip's +
// (the New chat tab is added when absent and made active, the new-chat view
// shows) — and is disabled while the composer is disabled (a selected
// conversation's messages loading, or after their load failed), as the other
// chat controls are.
func (sh *Shell) startNewTopicEntry() {
	btn := ui.ButtonBase().
		Key("chat-start-new-topic").
		Label(startNewTopicLabel).
		Style(agentNavRow).
		Disabled(func() bool { return sh.chatComposerDisabled() }).
		OnClick(sh.newChat)
	btn.Children(func() {
		ui.Box().Style(agentNavIconBox).Children(func() {
			ui.Icon(messageSquarePlusIcon).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(startNewTopicLabel).Style(agentNavRowLabel)
	})
}

// agentSidebarSearchEntry is the navigation list's Search row, as LobeHub's
// Nav shows chat:tab.search under Start new topic. Its click gives the
// Topics section's search field the focus.
func (sh *Shell) agentSidebarSearchEntry() {
	btn := ui.ButtonBase().
		Key("agent-sidebar-search").
		Label(agentSidebarSearchLabel).
		Style(agentNavRow)
	btn.OnClick(sh.focusTopicSearch)
	btn.Children(func() {
		ui.Box().Style(agentNavIconBox).Children(func() {
			ui.Icon(searchIcon).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(agentSidebarSearchLabel).Style(agentNavRowLabel)
	})
}

// focusTopicSearch gives the Topics section's search field the focus: the
// Search row's click. It does nothing while the field is not shown.
func (sh *Shell) focusTopicSearch() {
	if sh.topicSearchInput != nil {
		sh.topicSearchInput.Focus()
	}
}

// topicsSectionView is the agent sidebar's Topics section, LobeHub's Topic
// accordion: its header — the "Topics" title, the agent's topic count and the
// collapse indicator — over the topic search field and the agent's
// conversations while it is expanded, with the loading, error and empty
// states the list shows.
func (sh *Shell) topicsSectionView() {
	ui.Column().Style(topicsSection).Key("chat-topics").Children(func() {
		sh.topicsSectionHeader()
		ui.Show(func() bool { return !sh.topicsSectionCollapsed() }, func() {
			ui.Show(func() bool { return sh.chatTopicsStatus.Get() == history.Ready }, func() {
				sh.topicSearchField()
			})
			ui.Show(sh.topicsLoading, func() {
				ui.Text("Loading conversations…").Key("chat-topics-loading").Style(placeholder)
			})
			ui.Show(func() bool { return sh.chatTopicsStatus.Get() == history.Ready }, func() {
				ui.Show(sh.topicSearchActive, func() {
					sh.topicSearchResultsView()
				}, func() {
					sh.topicsList()
				})
			})
			ui.Show(func() bool { return sh.chatTopicActionErr.Get() != "" }, func() {
				ui.Text(func() string { return sh.chatTopicActionErr.Get() }).Key("chat-topics-action-error").Style(alertText)
			})
			ui.Show(func() bool { return sh.chatTopicsStatus.Get() == history.Error }, func() {
				ui.Text(func() string { return sh.chatTopicsError.Get() }).Key("chat-topics-error").Style(alertText)
				ui.Button("Retry").Key("chat-topics-retry").OnClick(sh.retryTopics)
			})
		})
	})
}

// topicsSectionHeader is the Topics accordion's header: the collapse trigger
// with the "Topics" title, the agent's topic count while it is greater than
// zero and the 7 DIP collapse indicator — pointing right while collapsed and
// down while open — as LobeHub's Topic accordion header shows them.
func (sh *Shell) topicsSectionHeader() {
	ui.Row().Style(topicsSectionHeaderRow).Key("chat-topics-header").Children(func() {
		trigger := ui.ButtonBase().
			Key("chat-topics-toggle").
			Label(topicsSectionLabel).
			Style(topicsSectionTrigger)
		trigger.Expanded(func() bool { return !sh.topicsSectionCollapsed() })
		trigger.OnClick(sh.toggleTopicsSection)
		trigger.Children(func() {
			ui.Text(topicsSectionLabel).Style(topicsSectionTitle)
			ui.Show(func() bool { return sh.chatTopicsTotal != nil && sh.chatTopicsTotal.Get() > 0 }, func() {
				ui.Text(func() string { return strconv.Itoa(sh.chatTopicsTotal.Get()) }).
					Key("chat-topics-count").
					Style(topicsCount)
			})
			ui.Icon(recentsIndicatorIcon).Style(
				s.Width(7),
				s.Height(7),
				s.TextColor(s.Palette.TextMuted),
				s.Dynamic(func() s.Attr {
					if sh.topicsSectionCollapsed() {
						return s.Rotate(0)
					}
					return s.Rotate(90)
				}),
			)
		})
	})
}

// topicsSectionCollapsed reports, for a binding, whether the Topics section
// is collapsed.
func (sh *Shell) topicsSectionCollapsed() bool {
	return sh.topicsCollapsed != nil && sh.topicsCollapsed.Get()
}

// toggleTopicsSection collapses or expands the Topics section: the section
// header's click.
func (sh *Shell) toggleTopicsSection() {
	if sh.topicsCollapsed == nil {
		return
	}
	sh.topicsCollapsed.Set(!sh.topicsCollapsed.Peek())
}

// topicGroup is one group of the agent sidebar's topic list: the Pinned
// favourites group or one updated-time bucket, with its rows in the list's
// order.
type topicGroup struct {
	id     string
	title  string
	topics []history.Topic
}

// topicGroups builds the agent sidebar's topic groups from the loaded
// conversations, as LobeHub's groupedTopicsForSidebar: the favourite topics
// under Pinned first, then the rest in updated-time buckets — Today,
// Yesterday, This week, This month, then each earlier month of the current
// year under its name and each earlier year under the year — newest bucket
// first. It reads the loaded conversations, so call it inside a binding.
func (sh *Shell) topicGroups() []topicGroup {
	if sh.chatTopics == nil {
		return nil
	}
	topics := sh.chatTopics.Get()
	if len(topics) == 0 {
		return nil
	}
	now := time.Now()
	var pinned []history.Topic
	var ids []string
	byId := map[string][]history.Topic{}
	for _, t := range topics {
		if t.Favorite {
			pinned = append(pinned, t)
			continue
		}
		id := topicTimeGroupId(t.UpdatedAt, now)
		if _, ok := byId[id]; !ok {
			ids = append(ids, id)
		}
		byId[id] = append(byId[id], t)
	}
	groups := make([]topicGroup, 0, len(ids)+1)
	if len(pinned) > 0 {
		groups = append(groups, topicGroup{id: topicsPinnedGroup, title: topicsPinnedTitle, topics: pinned})
	}
	sortTimeGroupIds(ids)
	for _, id := range ids {
		groups = append(groups, topicGroup{id: id, title: topicTimeGroupTitle(id), topics: byId[id]})
	}
	return groups
}

// topicTimeGroupId returns the updated-time bucket of moment t, as LobeHub's
// getTimeGroupId: today, yesterday, this week (the last seven days), this
// month, then "YYYY-MM" for an earlier month of the current year and "YYYY"
// for an earlier year. A topic without an updated time (the zero time) is
// placed with today's.
func topicTimeGroupId(t, now time.Time) string {
	if t.IsZero() {
		return topicsTodayGroup
	}
	lt := t.In(now.Location())
	ty, tm, td := lt.Date()
	ny, nm, nd := now.Date()
	if ty == ny && tm == nm && td == nd {
		return topicsTodayGroup
	}
	if y, m, d := now.AddDate(0, 0, -1).Date(); ty == y && tm == m && td == d {
		return topicsYesterdayGroup
	}
	if lt.After(now.Add(-7 * 24 * time.Hour)) {
		return topicsWeekGroup
	}
	if ty == ny && tm == nm {
		return topicsMonthGroup
	}
	if ty == ny {
		return fmt.Sprintf("%04d-%02d", ty, int(tm))
	}
	return strconv.Itoa(ty)
}

// sortTimeGroupIds orders time bucket ids newest first: the fixed buckets in
// LobeHub's order (today, yesterday, week, month), then the month and year
// ids in descending order.
func sortTimeGroupIds(ids []string) {
	rank := func(id string) int {
		switch id {
		case topicsTodayGroup:
			return 0
		case topicsYesterdayGroup:
			return 1
		case topicsWeekGroup:
			return 2
		case topicsMonthGroup:
			return 3
		}
		return 4
	}
	sort.SliceStable(ids, func(i, j int) bool {
		ri, rj := rank(ids[i]), rank(ids[j])
		if ri != rj {
			return ri < rj
		}
		if ri == 4 {
			return ids[i] > ids[j]
		}
		return false
	})
}

// topicTimeGroupTitle returns the title of a time bucket: LobeHub's fixed
// bucket names ("Today", "Yesterday", "This week", "This month"), the month's
// name for a "YYYY-MM" id and the year for a "YYYY" id.
func topicTimeGroupTitle(id string) string {
	switch id {
	case topicsTodayGroup:
		return topicsTodayTitle
	case topicsYesterdayGroup:
		return topicsYesterdayTitle
	case topicsWeekGroup:
		return topicsWeekTitle
	case topicsMonthGroup:
		return topicsMonthTitle
	}
	if _, month, ok := strings.Cut(id, "-"); ok {
		if m, err := strconv.Atoi(month); err == nil && m >= 1 && m <= 12 {
			return time.Month(m).String()
		}
	}
	return id
}

// topicGroupCollapsed reports, for a binding, whether the topic group id is
// collapsed.
func (sh *Shell) topicGroupCollapsed(id string) bool {
	if sh.collapsedTopicGroups == nil {
		return false
	}
	return sh.collapsedTopicGroups.Get()[id]
}

// toggleTopicGroup collapses or expands the topic group id: a group
// header's click.
func (sh *Shell) toggleTopicGroup(id string) {
	if sh.collapsedTopicGroups == nil {
		return
	}
	cur := sh.collapsedTopicGroups.Peek()
	next := make(map[string]bool, len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	if next[id] {
		delete(next, id)
	} else {
		next[id] = true
	}
	sh.collapsedTopicGroups.Set(next)
}

// topicGroupView is one group of the topic list: its collapsible header —
// the group's title and the collapse indicator — and, while it is expanded,
// its topics as conversation rows.
func (sh *Shell) topicGroupView(g topicGroup) {
	ui.Column().Style(topicGroupStyle).Key("chat-topic-group-" + g.id).Children(func() {
		trigger := ui.ButtonBase().
			Key("chat-topic-group-toggle-" + g.id).
			Label(g.title).
			Style(topicGroupTrigger)
		trigger.Expanded(func() bool { return !sh.topicGroupCollapsed(g.id) })
		trigger.OnClick(func() { sh.toggleTopicGroup(g.id) })
		trigger.Children(func() {
			ui.Text(g.title).Style(topicGroupTitle)
			ui.Icon(recentsIndicatorIcon).Style(
				s.Width(7),
				s.Height(7),
				s.TextColor(s.Palette.TextMuted),
				s.Dynamic(func() s.Attr {
					if sh.topicGroupCollapsed(g.id) {
						return s.Rotate(0)
					}
					return s.Rotate(90)
				}),
			)
		})
		ui.Show(func() bool { return !sh.topicGroupCollapsed(g.id) }, func() {
			ui.Column().Style(topicGroupRows).Children(func() {
				ui.For(g.topics, func(t history.Topic) string { return t.Id }, func(t history.Topic) {
					sh.conversationRow(t)
				})
			})
		})
	})
}
