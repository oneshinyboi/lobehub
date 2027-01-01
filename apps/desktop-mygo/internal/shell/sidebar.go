package shell

import (
	"slices"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
)

// sidebarFooterKey is the key of the sidebar's footer row: the Help and
// Settings entries pinned at the bottom of the sidebar, below the scrolling
// sections and groups, so the footer is reachable without scrolling the
// section list.
const sidebarFooterKey = "sidebar-footer"

// recentLimit is the most agents the sidebar's Recents group lists, as
// LobeHub's default recent page size.
const recentLimit = 10

// The sidebar groups' headings, as LobeHub's sidebar names its Favorites,
// Agents and Recents sections.
const (
	favoritesHeading = "Favorites"
	agentsHeading    = "Agents"
	recentsHeading   = "Recents"
)

// The sidebar's icons, from Lucide as the rest of the shell's are: the
// section rows' Home, Bot, FilePen, LibraryBig and Settings buttons, the
// workspace menu's ChevronsUpDown, the footer's CircleHelp, the favorite
// toggle's Star, and Globe for an HTML artifact's row of the Docs surface.
var (
	homeIcon           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8"/><path d="M3 10a2 2 0 0 1 .709-1.528l7-6a2 2 0 0 1 2.582 0l7 6A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`))
	botIcon            = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 8V4H8"/><rect width="16" height="12" x="4" y="8" rx="2"/><path d="M2 14h2"/><path d="M20 14h2"/><path d="M15 13v2"/><path d="M9 13v2"/></svg>`))
	pageIcon           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12.659 22H18a2 2 0 0 0 2-2V8a2.4 2.4 0 0 0-.706-1.706l-3.588-3.588A2.4 2.4 0 0 0 14 2H6a2 2 0 0 0-2 2v9.34"/><path d="M14 2v5a1 1 0 0 0 1 1h5"/><path d="M10.378 12.622a1 1 0 0 1 3 3.003L8.36 20.637a2 2 0 0 1-.854.506l-2.867.837a.5.5 0 0 1-.62-.62l.836-2.869a2 2 0 0 1 .506-.853z"/></svg>`))
	libraryIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="8" height="18" x="3" y="3" rx="1"/><path d="M7 3v18"/><path d="M20.4 18.9c.2.5-.1 1.1-.6 1.3l-1.9.7c-.5.2-1.1-.1-1.3-.6L11.1 5.1c-.2-.5.1-1.1.6-1.3l1.9-.7c.5-.2 1.1.1 1.3.6Z"/></svg>`))
	globeIcon          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/></svg>`))
	settingsIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9.671 4.136a2.34 2.34 0 0 1 4.659 0 2.34 2.34 0 0 0 3.319 1.915 2.34 2.34 0 0 1 2.33 4.033 2.34 2.34 0 0 0 0 3.831 2.34 2.34 0 0 1-2.33 4.033 2.34 2.34 0 0 0-3.319 1.915 2.34 2.34 0 0 1-4.659 0 2.34 2.34 0 0 0-3.32-1.915 2.34 2.34 0 0 1-2.33-4.033 2.34 2.34 0 0 0 0-3.831A2.34 2.34 0 0 1 6.35 6.051a2.34 2.34 0 0 0 3.319-1.915"/><circle cx="12" cy="12" r="3"/></svg>`))
	chevronsUpDownIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m7 15 5 5 5-5"/><path d="m7 9 5-5 5 5"/></svg>`))
	helpIcon           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M9 9.5a3 2.5 0 0 1 6 0c0 2-2 2-3 3.5"/><path d="M12 17h.01"/></svg>`))
	starIcon           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M11.525 2.295a.53.53 0 0 1 .95 0l2.31 4.679a2.12 2.12 0 0 0 1.595 1.16l5.166.756a.53.53 0 0 1 .294.904l-3.736 3.638a2.12 2.12 0 0 0-.611 1.878l.882 5.14a.53.53 0 0 1-.771.56l-4.618-2.428a2.12 2.12 0 0 0-1.973 0L6.396 21.01a.53.53 0 0 1-.77-.56l.881-5.139a2.12 2.12 0 0 0-.611-1.879L2.16 9.795a.53.53 0 0 1 .294-.906l5.165-.755a2.12 2.12 0 0 0 1.597-1.16z"/></svg>`))
)

var (
	// sidebarScroll is the sidebar's middle column between its header and
	// footer: the sections and the Favorites / Agents / Recents groups, the
	// only part of the sidebar that scrolls when it does not fit.
	sidebarScroll = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Overflow(s.Scroll),
		s.Padding(0, 10),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// workspaceHeaderRow is the sidebar header's workspace row: the
	// workspace's avatar tile, its name and the workspace menu button.
	workspaceHeaderRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Padding(8, 10, 6, 10),
		s.NoShrink(true),
	)
	workspaceName = s.Of(
		s.FontSize(14),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
		s.Grow(1),
		s.SingleLine(true),
	)
	// sidebarButton is the sidebar's icon button: the workspace menu button,
	// the footer's Help and Settings entries and an agent row's favorite
	// toggle.
	sidebarButton = s.Of(
		s.Padding(4),
		s.Radius(6),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// sidebarFooter is the sidebar's footer row at the bottom of the sidebar:
	// the Help and Settings entries at its start, above a border that
	// separates it from the sections.
	sidebarFooter = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(2),
		s.Align(s.Center),
		s.Padding(6, 8),
		s.NoShrink(true),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	// sidebarGroups is the Favorites / Agents / Recents area under the
	// sections: one heading per group and its agent rows.
	sidebarGroups = s.Of(
		s.Gap(2),
		s.Align(s.Stretch),
		s.PaddingTop(6),
	)
	// sidebarGroupTitle is a group's heading: "Favorites", "Agents" or
	// "Recents", small and muted as LobeHub's sidebar section titles.
	sidebarGroupTitle = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.TextMuted),
		s.Padding(8, 8, 2, 8),
		s.SingleLine(true),
	)
	// sidebarGroupList is one group's rows.
	sidebarGroupList = s.Of(
		s.Gap(1),
		s.Align(s.Stretch),
	)
	// sidebarRow is a group's agent row: the row's open button and its
	// favorite toggle.
	sidebarRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(2),
		s.Align(s.Center),
	)
	// sidebarRowButton is an agent row's open button: its avatar (or star)
	// and title, filling the row beside the favorite toggle.
	sidebarRowButton = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Grow(1),
		s.Padding(3, 6),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	sidebarRowLabel = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.Text),
		s.Grow(1),
		s.SingleLine(true),
	)
	// sidebarSkeletonBar is one of the skeleton rows the Agents group shows
	// while the agent list loads, as LobeHub's sidebar shows a skeleton list.
	sidebarSkeletonBar = s.Of(
		s.Height(12),
		s.Radius(6),
		s.Background(s.Palette.SurfaceHover),
	)
	sidebarEmptyText = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
		s.Padding(3, 8),
		s.SingleLine(true),
	)
	// sidebarMenu is a sidebar menu's panel, and sidebarMenuItem one of its
	// rows.
	sidebarMenu = s.Of(
		s.MinWidth(160),
		s.Padding(2),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	sidebarMenuItemStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Padding(4, 8),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
)

// initSidebar sets up the sidebar's own state: whether its two menus show,
// the ids of the starred agents (the Favorites group) and the recently
// opened agents (the Recents group). It runs once, from the shell's
// constructors.
func (sh *Shell) initSidebar() {
	sh.workspaceMenuOpen = ui.NewSignal(false)
	sh.helpMenuOpen = ui.NewSignal(false)
	sh.sidebarFavorites = ui.NewSignalFunc[[]string](nil, slices.Equal)
	sh.sidebarRecents = ui.NewSignalFunc[[]string](nil, slices.Equal)
}

// resetSidebarState clears the sidebar's in-memory state — the starred and
// recently opened agents and the open menu — as signing out does.
func (sh *Shell) resetSidebarState() {
	if sh.sidebarFavorites != nil {
		sh.sidebarFavorites.Set(nil)
	}
	if sh.sidebarRecents != nil {
		sh.sidebarRecents.Set(nil)
	}
	sh.closeSidebarMenus()
}

// closeSidebarMenus closes the workspace menu and the Help menu.
func (sh *Shell) closeSidebarMenus() {
	if sh.workspaceMenuOpen != nil {
		sh.workspaceMenuOpen.Set(false)
	}
	if sh.helpMenuOpen != nil {
		sh.helpMenuOpen.Set(false)
	}
}

// sidebarHeader is the sidebar's header above the sections: the workspace's
// avatar, name and menu button while a workspace is loaded, and the brand
// LobeHub otherwise, as LobeHub's sidebar header shows the workspace or the
// product logo. It stays above the scrolling sections, so the workspace name
// stays in view.
func (sh *Shell) sidebarHeader() {
	if sh.sess == nil || sh.phase == nil || sh.workspaceName == nil {
		ui.Text(Brand).Style(brand).Key("sidebar-brand")
		return
	}
	ui.Show(func() bool {
		return sh.phase.Get() == auth.SignedIn && sh.workspaceName.Get() != ""
	}, func() {
		sh.workspaceHeaderView()
	}, func() {
		ui.Text(Brand).Style(brand).Key("sidebar-brand")
	})
}

// workspaceHeaderView is the workspace header: the workspace's avatar tile,
// its name and the workspace menu button, as LobeHub's workspace header shows
// the active workspace with its menu.
func (sh *Shell) workspaceHeaderView() {
	ui.Row().Style(workspaceHeaderRow).Key("sidebar-header").Children(func() {
		ui.Dynamic(func() {
			sidebarAvatar(sh.workspaceName.Get(), 24, true)
		})
		ui.Text(func() string { return sh.workspaceName.Get() }).Key("workspace").Style(workspaceName)
		sh.workspaceMenuButton()
	})
}

// workspaceMenuButton is the workspace header's menu button: a chevrons
// button named "Workspace menu" that opens the workspace menu beside it.
func (sh *Shell) workspaceMenuButton() {
	btn := ui.ButtonBase().Key("workspace-menu").Label("Workspace menu").Style(sidebarButton)
	btn.OnClick(sh.toggleWorkspaceMenu)
	btn.Children(func() {
		ui.Icon(chevronsUpDownIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
	})
	ui.Popover(btn, sh.workspaceMenuOpen, func(panel ui.Element) {
		panel.Key("workspace-menu-panel")
		panel.Style(sidebarMenu)
		sh.workspaceMenuItems()
	}, ui.Placement{Side: ui.SideBottom, Offset: 4})
}

// toggleWorkspaceMenu opens or closes the workspace menu: the workspace menu
// button's click.
func (sh *Shell) toggleWorkspaceMenu() {
	if sh.workspaceMenuOpen == nil {
		return
	}
	if sh.workspaceMenuOpen.Peek() {
		sh.workspaceMenuOpen.Set(false)
		return
	}
	sh.closeSidebarMenus()
	sh.workspaceMenuOpen.Set(true)
}

// workspaceMenuItems fills the workspace menu: Settings, which shows the
// Settings section, and Sign out while signed in.
func (sh *Shell) workspaceMenuItems() {
	sh.sidebarMenuItem("workspace-menu-settings", "Settings", sh.showSettings)
	ui.Show(func() bool { return sh.phase != nil && sh.phase.Get() == auth.SignedIn }, func() {
		sh.sidebarMenuItem("workspace-menu-sign-out", "Sign out", sh.signOutFromSidebar)
	})
}

// openSidebarAgent opens the agent's chat from the sidebar: it switches to
// the Agents section and opens the agent's chat there, as choosing the agent
// in the Agents list does.
func (sh *Shell) openSidebarAgent(a agents.Agent) {
	if sh.selected != nil {
		sh.selected.Set("agents")
	}
	sh.openChat(a)
}

// sidebarGroups is the Favorites / Agents / Recents area under the sections,
// while signed in: the workspace's agents from the loaded agent list, grouped
// as LobeHub's sidebar groups them. The Favorites group lists the starred
// agents and the Recents group the recently opened ones — each hidden while
// it holds no agent, as LobeHub hides its empty Favorites and Recents
// sections — and the Agents group lists every loaded agent, a skeleton while
// the list loads and "No agents yet" for an empty list.
func (sh *Shell) sidebarGroups() {
	if sh.sess == nil || sh.phase == nil || sh.agentList == nil || sh.sessionStatus == nil {
		return
	}
	ui.Show(func() bool { return sh.phase.Get() == auth.SignedIn }, func() {
		ui.Column().Style(sidebarGroups).Key("sidebar-groups").Children(func() {
			ui.Show(func() bool { return len(sh.favoriteAgents()) > 0 }, func() {
				ui.Text(favoritesHeading).Style(sidebarGroupTitle)
				ui.Column().Style(sidebarGroupList).Children(func() {
					ui.For(func() []agents.Agent { return sh.favoriteAgents() }, agentID, func(a agents.Agent) {
						sh.sidebarFavoriteRow(a)
					})
				})
			})
			ui.Text(agentsHeading).Style(sidebarGroupTitle)
			ui.Show(func() bool { return sh.sessionStatus.Get() != session.Ready }, func() {
				sh.sidebarAgentsSkeleton()
			})
			ui.Show(func() bool { return sh.sessionStatus.Get() == session.Ready }, func() {
				ui.Show(func() bool { return len(sh.agentList.Get()) == 0 }, func() {
					ui.Text("No agents yet").Key("sidebar-agents-empty").Style(sidebarEmptyText)
				})
				ui.Column().Style(sidebarGroupList).Children(func() {
					ui.For(sh.agentList, agentID, func(a agents.Agent) {
						sh.sidebarAgentRow(a)
					})
				})
			})
			ui.Show(func() bool { return len(sh.recentAgents()) > 0 }, func() {
				ui.Text(recentsHeading).Style(sidebarGroupTitle)
				ui.Column().Style(sidebarGroupList).Children(func() {
					ui.For(func() []agents.Agent { return sh.recentAgents() }, agentID, func(a agents.Agent) {
						sh.sidebarRecentRow(a)
					})
				})
			})
		})
	})
}

// agentID is the key of an agent's row: its id.
func agentID(a agents.Agent) string { return a.Id }

// sidebarFavoriteRow is one agent of the Favorites group: its star and
// title, opening the agent's chat.
func (sh *Shell) sidebarFavoriteRow(a agents.Agent) {
	title := session.AgentTitle(a)
	open := ui.ButtonBase().Key("sidebar-favorite-open-" + a.Id).Label(title).Style(sidebarRowButton)
	open.OnClick(func() { sh.openSidebarAgent(a) })
	open.Children(func() {
		ui.Icon(starIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
		ui.Text(title).Style(sidebarRowLabel)
	})
}

// sidebarAgentRow is one agent of the Agents group: its avatar and title,
// opening the agent's chat, and the favorite toggle that adds it to or
// removes it from the Favorites group.
func (sh *Shell) sidebarAgentRow(a agents.Agent) {
	title := session.AgentTitle(a)
	ui.Row().Style(sidebarRow).Key("sidebar-agent-" + a.Id).Children(func() {
		open := ui.ButtonBase().Key("sidebar-agent-open-" + a.Id).Label(title).Style(sidebarRowButton)
		open.OnClick(func() { sh.openSidebarAgent(a) })
		open.Children(func() {
			sidebarAvatar(title, 22, false)
			ui.Text(title).Style(sidebarRowLabel)
		})
		sh.sidebarFavoriteButton(a)
	})
}

// sidebarFavoriteButton is an agent row's favorite toggle: a star button that
// stars the agent (adding it to the Favorites group) or unstars it, pressed
// while the agent is starred, named "Add to favorites" before and "Remove
// from favorites" after, as LobeHub names the action.
func (sh *Shell) sidebarFavoriteButton(a agents.Agent) {
	btn := ui.ButtonBase().
		Key("sidebar-favorite-" + a.Id).
		Role(ui.RoleToggleButton).
		Style(sidebarButton)
	btn.Label(func() string {
		if sh.isFavorite(a.Id) {
			return "Remove from favorites"
		}
		return "Add to favorites"
	})
	btn.Checked(func() bool { return sh.isFavorite(a.Id) })
	btn.OnClick(func() { sh.toggleFavorite(a.Id) })
	btn.Children(func() {
		ui.Icon(starIcon).Style(s.Width(14), s.Height(14), s.TextColor(func() s.Color {
			if sh.isFavorite(a.Id) {
				return s.Palette.Accent
			}
			return s.Palette.TextMuted
		}))
	})
}

// sidebarRecentRow is one agent of the Recents group: its avatar and title,
// opening the agent's chat.
func (sh *Shell) sidebarRecentRow(a agents.Agent) {
	title := session.AgentTitle(a)
	open := ui.ButtonBase().Key("sidebar-recent-open-" + a.Id).Label(title).Style(sidebarRowButton)
	open.OnClick(func() { sh.openSidebarAgent(a) })
	open.Children(func() {
		sidebarAvatar(title, 22, false)
		ui.Text(title).Style(sidebarRowLabel)
	})
}

// sidebarAgentsSkeleton is the Agents group's loading state: three skeleton
// bars where the rows will be, as LobeHub's sidebar shows a skeleton list
// while the agent list loads.
func (sh *Shell) sidebarAgentsSkeleton() {
	ui.Column().Style(sidebarGroupList).Key("sidebar-agents-loading").Children(func() {
		for i, width := range []float32{0.72, 0.55, 0.64} {
			bar := ui.Box().Style(sidebarSkeletonBar, s.Width(s.Percent(width*100)))
			bar.Key("sidebar-agents-skeleton-" + string(rune('0'+i)))
		}
	})
}

// sidebarFooter is the sidebar's footer at the bottom of the sidebar, below
// the scrolling sections: the Help entry with its account menu — Settings and
// Sign out / Sign in — and the Settings entry, as LobeHub's footer row shows
// them at the start of the row. Being outside the scrolling sections, it
// stays reachable without scrolling the section list.
func (sh *Shell) sidebarFooter() {
	ui.Row().Style(sidebarFooter).Key(sidebarFooterKey).Children(func() {
		sh.sidebarHelpButton()
		sh.sidebarSettingsButton()
	})
}

// sidebarHelpButton is the footer's Help entry: a "?" icon button named
// "Help" that opens the account menu above it.
func (sh *Shell) sidebarHelpButton() {
	btn := ui.ButtonBase().Key("sidebar-help").Label("Help").Style(sidebarButton)
	btn.OnClick(sh.toggleHelpMenu)
	btn.Children(func() {
		ui.Icon(helpIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
	})
	ui.Popover(btn, sh.helpMenuOpen, func(panel ui.Element) {
		panel.Key("help-menu-panel")
		panel.Style(sidebarMenu)
		sh.helpMenuItems()
	}, ui.Placement{Side: ui.SideTop, Offset: 4})
}

// toggleHelpMenu opens or closes the footer's account menu: the Help
// button's click.
func (sh *Shell) toggleHelpMenu() {
	if sh.helpMenuOpen == nil {
		return
	}
	if sh.helpMenuOpen.Peek() {
		sh.helpMenuOpen.Set(false)
		return
	}
	sh.closeSidebarMenus()
	sh.helpMenuOpen.Set(true)
}

// helpMenuItems fills the footer's account menu: Settings, which shows the
// Settings section, and Sign out while signed in — Sign in while signed out.
func (sh *Shell) helpMenuItems() {
	sh.sidebarMenuItem("help-menu-settings", "Settings", sh.showSettings)
	ui.Show(func() bool { return sh.phase != nil && sh.phase.Get() == auth.SignedIn }, func() {
		sh.sidebarMenuItem("help-menu-sign-out", "Sign out", sh.signOutFromSidebar)
	}, func() {
		sh.sidebarMenuItem("help-menu-sign-in", "Sign in", sh.showSettings)
	})
}

// sidebarMenuItem adds a row of a sidebar menu: a menu item named label that
// closes the menus and runs click.
func (sh *Shell) sidebarMenuItem(key, label string, click func()) {
	item := ui.ButtonBase().
		Key(key).
		Label(label).
		Role(ui.RoleMenuItem).
		Style(sidebarMenuItemStyle)
	item.OnClick(click)
	item.Children(func() {
		ui.Text(label)
	})
}

// sidebarSettingsButton is the footer's Settings entry: a gear button named
// "Settings" that shows the Settings section.
func (sh *Shell) sidebarSettingsButton() {
	btn := ui.ButtonBase().Key("sidebar-settings").Label("Settings").Style(sidebarButton)
	btn.OnClick(sh.showSettings)
	btn.Children(func() {
		ui.Icon(settingsIcon).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
	})
}

// showSettings shows the Settings section: the footer's Settings entry, the
// menu items that go to Settings. It closes the sidebar's menus first.
func (sh *Shell) showSettings() {
	sh.closeSidebarMenus()
	if sh.selected != nil {
		sh.selected.Set("settings")
	}
}

// signOutFromSidebar signs out from a sidebar menu item: it closes the menus
// and signs out, as the Settings section's Sign out button does.
func (sh *Shell) signOutFromSidebar() {
	sh.closeSidebarMenus()
	sh.signOut()
}

// sidebarAvatar is a small avatar tile for name: its first letter on a color
// picked from the name — the rounded square of a workspace, the circle of an
// agent — as LobeHub's avatar fallback shows it. Assistive technology skips
// the tile: the row's button already names the workspace or agent.
func sidebarAvatar(name string, size float32, square bool) ui.Element {
	radius := size / 2
	if square {
		radius = 8
	}
	box := ui.Box().Style(
		s.Width(size),
		s.Height(size),
		s.NoShrink(true),
		s.Radius(radius),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(avatarColor(name)),
	)
	box.AccessHidden(true)
	box.Children(func() {
		ui.Text(avatarInitial(name)).Style(
			s.FontSize(11),
			s.FontWeight(s.Semibold),
			s.TextColor(s.Hex("#ffffff")),
		)
	})
	return box
}

// avatarInitial returns the first letter or digit of name, upper case, and
// "" when name has none.
func avatarInitial(name string) string {
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return string(unicode.ToUpper(r))
		}
	}
	return ""
}

// avatarColor returns the tile color of name, its hue picked from the name's
// hash as MyGo's Avatar picks it.
func avatarColor(name string) s.Color {
	h := uint32(2166136261)
	for i := 0; i < len(name); i++ {
		h = (h ^ uint32(name[i])) * 16777619
	}
	return s.Oklch(0.62, 0.14, float32(h%360))
}

// isFavorite reports, for a binding, whether the user starred the agent id.
func (sh *Shell) isFavorite(id string) bool {
	if sh.sidebarFavorites == nil {
		return false
	}
	return slices.Contains(sh.sidebarFavorites.Get(), id)
}

// toggleFavorite stars or unstars the agent id in memory: the favorite
// toggle's click. Signing out clears the starred agents.
func (sh *Shell) toggleFavorite(id string) {
	if sh.sidebarFavorites == nil {
		return
	}
	cur := sh.sidebarFavorites.Peek()
	next := make([]string, 0, len(cur)+1)
	starred := false
	for _, v := range cur {
		if v == id {
			starred = true
			continue
		}
		next = append(next, v)
	}
	if !starred {
		next = append(next, id)
	}
	sh.sidebarFavorites.Set(next)
}

// recordRecent puts the agent id at the front of the Recents group, dropping
// the oldest past recentLimit: opening an agent's chat records it.
func (sh *Shell) recordRecent(id string) {
	if sh.sidebarRecents == nil || id == "" {
		return
	}
	cur := sh.sidebarRecents.Peek()
	next := make([]string, 0, min(len(cur)+1, recentLimit))
	next = append(next, id)
	for _, v := range cur {
		if v == id || len(next) >= recentLimit {
			continue
		}
		next = append(next, v)
	}
	sh.sidebarRecents.Set(next)
}

// favoriteAgents returns, for a binding, the loaded agents the user starred,
// in the order they were starred: the Favorites group's rows.
func (sh *Shell) favoriteAgents() []agents.Agent {
	if sh.agentList == nil || sh.sidebarFavorites == nil {
		return nil
	}
	return agentsByID(sh.agentList.Get(), sh.sidebarFavorites.Get())
}

// recentAgents returns, for a binding, the loaded agents whose chat was
// opened most recently, newest first: the Recents group's rows.
func (sh *Shell) recentAgents() []agents.Agent {
	if sh.agentList == nil || sh.sidebarRecents == nil {
		return nil
	}
	return agentsByID(sh.agentList.Get(), sh.sidebarRecents.Get())
}

// agentsByID returns the agents of list named by ids, in the order of ids,
// skipping ids the loaded list no longer holds: the sidebar's groups list
// only agents the workspace's loaded agent list carries.
func agentsByID(list []agents.Agent, ids []string) []agents.Agent {
	if len(list) == 0 || len(ids) == 0 {
		return nil
	}
	byID := make(map[string]agents.Agent, len(list))
	for _, a := range list {
		byID[a.Id] = a
	}
	out := make([]agents.Agent, 0, len(ids))
	for _, id := range ids {
		if a, ok := byID[id]; ok {
			out = append(out, a)
		}
	}
	return out
}
