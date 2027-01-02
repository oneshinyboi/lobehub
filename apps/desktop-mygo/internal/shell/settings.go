package shell

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// settingsSidebarWidth is the width of the settings sidebar in DIPs: the
// shell's own sidebar width, so the Settings surface sits beside it.
const settingsSidebarWidth = SidebarWidth

// settingsTabProfile is the tab the Settings section opens on, as LobeHub's
// settings index opens on its Profile page.
const settingsTabProfile = "profile"

// The settings surface's copy, from the setting locale's group.* and tab.*
// keys, the auth locale's tab.profile (the sidebar row, "My account") and
// profile.title (the page heading, "Profile"), and the settings search's
// strings.
const (
	settingsTitle              = "Settings"
	settingsHomeLabel          = "Home"
	settingsSearchLabel        = "Search settings"
	settingsSearchPlaceholder  = "Search settings..."
	settingsProfileLabel       = "My account"
	settingsProfileTitle       = "Profile"
	settingsSignedInPrefix     = "Signed in to "
	settingsGroupAccount       = "Account"
	settingsGroupAgent         = "Agent"
	settingsGroupRuntime       = "Runtime"
	settingsGroupConnection    = "Connections"
	settingsGroupData          = "Data & developer"
	settingsGroupSystem        = "System & developer"
	settingsSearchEmptyPattern = `No settings found for %q`
)

// settingsTab is one row of the settings sidebar: the tab it selects, its
// label and Lucide icon, and whether the row leads out of settings (LobeHub
// marks those with an outbound cue).
type settingsTab struct {
	key      string
	label    string
	icon     *ui.SVG
	external bool
}

// settingsGroup is one category of the settings sidebar: its title and its
// rows.
type settingsGroup struct {
	key   string
	title string
	tabs  []settingsTab
}

// settingsGroups returns LobeHub's settings sidebar in its order: the
// account's own settings, the agent's, where runs happen, the services the
// space reaches, the data it keeps, and the system's tools — the rows
// useCategory lists under the setting locale's category titles.
func settingsGroups() []settingsGroup {
	return []settingsGroup{
		{
			key:   "account",
			title: settingsGroupAccount,
			tabs: []settingsTab{
				{key: settingsTabProfile, label: settingsProfileLabel},
				{key: "appearance", label: "Appearance", icon: paletteIcon},
				{key: "conversation", label: "Conversation", icon: messagesSquareIcon},
				{key: "hotkey", label: "Hotkeys", icon: keyboardIcon},
				{key: "notification", label: "Notifications", icon: bellIcon},
				{key: "memory", label: "Memory", icon: brainCircuitIcon},
			},
		},
		{
			key:   "agent",
			title: settingsGroupAgent,
			tabs: []settingsTab{
				{key: "provider", label: "Provider", icon: brainIcon},
				{key: "service-model", label: "Service model", icon: sparklesIcon},
				{key: "skill", label: "Skills", icon: skillsIcon, external: true},
				{key: "tools", label: "Tools", icon: wrenchIcon},
				{key: "labels", label: "Labels", icon: tagIcon},
			},
		},
		{
			key:   "resource",
			title: settingsGroupRuntime,
			tabs: []settingsTab{
				{key: "devices", label: "Devices", icon: monitorSmartphoneIcon},
				{key: "subscription-accounts", label: "Subscription accounts", icon: gaugeIcon},
				{key: "environments", label: "Environments & vault", icon: containerIcon},
			},
		},
		{
			key:   "connection",
			title: settingsGroupConnection,
			tabs: []settingsTab{
				{key: "mcp", label: "MCP servers", icon: cableIcon, external: true},
				{key: "automations", label: "Automations", icon: zapIcon},
				{key: "webhooks", label: "Webhooks", icon: webhookIcon},
			},
		},
		{
			key:   "data",
			title: settingsGroupData,
			tabs: []settingsTab{
				{key: "stats", label: "Statistics", icon: chartColumnBigIcon},
				{key: "storage", label: "Storage", icon: databaseIcon},
				{key: "trash", label: "Trash", icon: trash2Icon},
				{key: "apikey", label: "API key", icon: keyIcon},
			},
		},
		{
			key:   "system",
			title: settingsGroupSystem,
			tabs: []settingsTab{
				{key: "proxy", label: "Proxy", icon: ethernetPortIcon},
				{key: "system-tools", label: "System tools", icon: squareTerminalIcon},
				{key: "advanced", label: "Diagnostics & debugging", icon: stethoscopeIcon},
				{key: "oauth-apps", label: "OAuth apps", icon: appWindowIcon},
				{key: "labs", label: "Labs", icon: flaskConicalIcon},
				{key: "about", label: "About", icon: infoIcon},
			},
		},
	}
}

// settingsTabByKey returns the settings tab with key and whether the
// sidebar's groups carry one.
func settingsTabByKey(key string) (settingsTab, bool) {
	for _, g := range settingsGroups() {
		for _, tab := range g.tabs {
			if tab.key == key {
				return tab, true
			}
		}
	}
	return settingsTab{}, false
}

var (
	// settingsSurfaceStyle lays the Settings section out as LobeHub's
	// settings surface: the settings sidebar on the left and the selected
	// tab's page filling the rest.
	settingsSurfaceStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.MinHeight(0),
		s.Height(s.Fill),
		s.Align(s.Stretch),
		s.Gap(0),
	)
	// settingsSidebarStyle is the settings sidebar: a column the width of
	// the shell's sidebar, its header, search field and footer pinned around
	// the scrolling list of groups.
	settingsSidebarStyle = s.Of(
		s.Width(settingsSidebarWidth),
		s.NoShrink(true),
		s.Direction(s.Vertical),
		s.Padding(0),
		s.Gap(0),
		s.Overflow(s.Visible),
		s.Height(s.Fill),
		s.Align(s.Stretch),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	// settingsSidebarHeaderStyle is the settings sidebar's breadcrumb row:
	// the home button and "Settings", as LobeHub's settings sidebar heads
	// its nav panel.
	settingsSidebarHeaderStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(4),
		s.Align(s.Center),
		s.Padding(8, 10, 2, 10),
		s.NoShrink(true),
	)
	// settingsHomeButtonStyle is the breadcrumb's home button.
	settingsHomeButtonStyle = s.Of(
		s.Padding(4),
		s.Radius(6),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// settingsBreadcrumbStyle is the breadcrumb's "Settings" text.
	settingsBreadcrumbStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
	)
	// settingsSearchRowStyle holds the search field under the breadcrumb.
	settingsSearchRowStyle = s.Of(
		s.Padding(4, 10, 8, 10),
		s.NoShrink(true),
	)
	// settingsSearchFieldStyle is the search field filling that row.
	settingsSearchFieldStyle = s.Of(
		s.Width(s.Fill),
		s.MinWidth(0),
	)
	// settingsSidebarScroll is the settings sidebar's scrolling middle: the
	// groups and their rows under the search field.
	settingsSidebarScroll = s.Of(
		s.Grow(1),
		s.MinHeight(0),
		s.Overflow(s.Scroll),
		s.Padding(0, 10, 8, 10),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// settingsGroupsStyle is the column of groups inside that scroll.
	settingsGroupsStyle = s.Of(
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// settingsGroupTitleStyle is a group's title: "Account", "Agent",
	// "Runtime", "Connections", "Data & developer", "System & developer",
	// small and muted as LobeHub's accordion triggers show them.
	settingsGroupTitleStyle = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.TextMuted),
		s.Padding(10, 8, 2, 8),
		s.SingleLine(true),
	)
	// settingsProfileRowBase is the Profile row's look before its selected
	// fill: the sidebar item's own padding and hover.
	settingsProfileRowBase = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(5, 8),
		s.Radius(6),
		s.NoShrink(true),
		s.NoWrap(true),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// settingsProfileRowLabelStyle is the Profile row's label, filling the
	// row after its avatar as a sidebar item's label does.
	settingsProfileRowLabelStyle = s.Of(
		s.Grow(1),
		s.SingleLine(true),
	)
	// settingsEmptyTextStyle is the line the search shows when no setting
	// row matches its text.
	settingsEmptyTextStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.Padding(8, 8, 2, 8),
	)
	// settingsSidebarFooterStyle pins the signed-in server and Sign out at
	// the settings sidebar's bottom, as the shell's sidebar pins its footer.
	settingsSidebarFooterStyle = s.Of(
		s.Direction(s.Vertical),
		s.Gap(6),
		s.Align(s.Stretch),
		s.Padding(8, 10),
		s.NoShrink(true),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	// settingsSignedInStyle is the "Signed in to <server>" line.
	settingsSignedInStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.BreakAll(true),
	)
	// settingsPageStyle is the settings content pane: the selected tab's
	// heading over its page, padded as the shell's content column is.
	settingsPageStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.MinHeight(0),
		s.Height(s.Fill),
		s.Padding(24),
		s.Gap(12),
		s.Align(s.Stretch),
	)
	// settingsPageScroll is the page's scrolling body under its heading.
	settingsPageScroll = s.Of(
		s.Grow(1),
		s.Width(s.Fill),
		s.MinHeight(0),
	)
)

// initSettings sets up the settings surface's state: the selected tab, the
// search field's text, and the Profile page's fields and save state. It runs
// once, from the shell's constructors.
func (sh *Shell) initSettings() {
	sh.settingsTab = ui.NewSignal(settingsTabProfile)
	sh.settingsQuery = ui.NewSignal("")

	sh.profile = ui.NewSignal(userProfile{})
	sh.profileError = ui.NewSignal("")
	sh.profileNameDraft = ui.NewSignal("")
	sh.profileFullNameSaving = ui.NewSignal(false)
	sh.profileFullNameErr = ui.NewSignal("")
	sh.profileUsernameDraft = ui.NewSignal("")
	sh.profileUsernameSaving = ui.NewSignal(false)
	sh.profileUsernameErr = ui.NewSignal("")
	sh.profileInterests = ui.NewSignalFunc[[]string](nil, slices.Equal)
	sh.profileInterestsErr = ui.NewSignal("")
	sh.profileInterestDraft = ui.NewSignal("")
	sh.profileInterestInput = ui.NewSignal(false)
}

// resetSettingsState forgets the settings surface's in-memory state — the
// selected tab and the search text, as signing out does; the profile fields
// clearUserProfile clears go with it.
func (sh *Shell) resetSettingsState() {
	if sh.settingsTab != nil {
		sh.settingsTab.Set(settingsTabProfile)
	}
	if sh.settingsQuery != nil {
		sh.settingsQuery.Set("")
	}
}

// bindSettings connects the settings surface to the view: the user's profile
// loads whenever Settings opens while signed in, and the Username field's
// rule error follows what is typed into it, as LobeHub's row validates as
// the user edits. It runs once, when the view is made.
func (sh *Shell) bindSettings() {
	ui.Watch(sh.settingsOpen, func(open, _ bool) {
		if open {
			sh.loadUserProfile()
			sh.loadInterests()
		}
	})
	ui.Watch(func() string { return sh.profileUsernameDraft.Get() }, func(v, _ string) {
		if sh.profileUsernameErr == nil {
			return
		}
		sh.profileUsernameErr.Set(usernameRuleError(v))
	})
}

// settingsOpen reports, for a binding, whether the Settings section shows
// its signed-in surface: the section selected while signed in.
func (sh *Shell) settingsOpen() bool {
	return sh.selected != nil && sh.selected.Get() == "settings" &&
		sh.phase != nil && sh.phase.Get() == auth.SignedIn
}

// settingsSurfaceShown reports whether the Settings section shows the
// settings surface rather than the sign-in panel: the signed-in Settings
// section.
func (sh *Shell) settingsSurfaceShown() bool {
	return sh.settingsOpen()
}

// settingsSurface is the Settings section once signed in: LobeHub's
// two-pane settings surface — the settings sidebar with its search field and
// grouped setting rows on the left, the selected tab's page on the right.
func (sh *Shell) settingsSurface() {
	ui.Row().Style(settingsSurfaceStyle).Key("settings-surface").Children(func() {
		sh.settingsSidebarView()
		sh.settingsPageView()
	})
}

// settingsSidebarView is the settings sidebar: the breadcrumb header, the
// search field, the groups of setting rows and the signed-in footer.
func (sh *Shell) settingsSidebarView() {
	ui.Sidebar(sh.settingsTab, func() {
		sh.settingsSidebarHeaderView()
		ui.Column().Style(settingsSearchRowStyle).Children(func() {
			sh.settingsSearchFieldView()
		})
		ui.Column().Style(settingsSidebarScroll).Children(func() {
			sh.settingsGroupsView()
		})
		sh.settingsSidebarFooterView()
	}).Label(settingsTitle).Style(settingsSidebarStyle).Key("settings-sidebar")
}

// settingsSidebarHeaderView is the settings sidebar's breadcrumb: the home
// button, which shows the Home surface's section, and "Settings", as
// LobeHub's settings sidebar heads its nav panel.
func (sh *Shell) settingsSidebarHeaderView() {
	ui.Row().Style(settingsSidebarHeaderStyle).Children(func() {
		home := ui.ButtonBase().Key("settings-home").Label(settingsHomeLabel).Style(settingsHomeButtonStyle)
		home.OnClick(func() {
			if sh.selected != nil {
				sh.selected.Set(DefaultID)
			}
		})
		home.Children(func() {
			ui.Icon(homeIcon).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
		})
		ui.Text(settingsTitle).Style(settingsBreadcrumbStyle)
	})
}

// settingsSearchFieldView is the settings sidebar's search field: MyGo's
// search field with LobeHub's "Search settings..." placeholder. Typing
// filters the setting rows as it goes.
func (sh *Shell) settingsSearchFieldView() {
	field := ui.SearchField(sh.settingsQuery)
	sh.clockKey(field.Element)
	field.Key("settings-search")
	field.Label(settingsSearchLabel)
	field.Placeholder(settingsSearchPlaceholder)
	field.Style(settingsSearchFieldStyle)
}

// settingsGroupsView is the settings sidebar's groups: every category title
// over its rows, narrowed by the search field's text, with the "no settings
// found" line while a search matches no row.
func (sh *Shell) settingsGroupsView() {
	ui.Column().Style(settingsGroupsStyle).Key("settings-groups").Children(func() {
		ui.Show(sh.settingsNoMatches, func() {
			ui.Text(sh.settingsNoMatchesText).Key("settings-search-empty").Style(settingsEmptyTextStyle)
		})
		for _, g := range settingsGroups() {
			ui.Show(func() bool { return len(sh.visibleSettingsTabs(g)) > 0 }, func() {
				ui.Text(g.title).Key("settings-group-" + g.key).Style(settingsGroupTitleStyle)
				for _, tab := range g.tabs {
					ui.Show(func() bool { return sh.settingsTabShown(tab) }, func() {
						sh.settingsTabRow(tab)
					})
				}
			})
		}
	})
}

// settingsTabRow is one setting row: its icon and label, choosing the tab,
// with LobeHub's outbound cue on the rows that lead out of settings.
func (sh *Shell) settingsTabRow(tab settingsTab) {
	if tab.key == settingsTabProfile {
		sh.settingsProfileRowView()
		return
	}
	item := ui.SidebarItem(tab.key, tab.icon, tab.label)
	if tab.external {
		item.Children(func() {
			ui.Icon(arrowUpRightIcon).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
		})
	}
}

// settingsProfileRowView is the settings sidebar's Profile row: the signed-in
// user's avatar and display name ("My account" while the profile has neither
// a full name nor a username), choosing the Profile tab.
func (sh *Shell) settingsProfileRowView() {
	btn := ui.ButtonBase().Key("settings-tab-profile").Role(ui.RoleTreeItem)
	btn.Label(sh.settingsProfileRowLabel)
	btn.Checked(func() bool { return sh.settingsTab.Get() == settingsTabProfile })
	btn.Style(s.Of(settingsProfileRowBase, s.Background(func() s.Color {
		if sh.settingsTab.Get() == settingsTabProfile {
			return s.Palette.SurfacePressed
		}
		return s.Color{}
	})))
	btn.OnClick(func() { sh.settingsTab.Set(settingsTabProfile) })
	btn.Children(func() {
		sh.profileAvatarView(24, true)
		ui.Text(sh.settingsProfileRowLabel).Style(settingsProfileRowLabelStyle)
	})
}

// settingsSidebarFooterView pins the signed-in server and the way out at the
// settings sidebar's bottom: the "Signed in to <server>" line (with the
// sign-in error and Retry while a refresh failed) and Sign out.
func (sh *Shell) settingsSidebarFooterView() {
	ui.Column().Style(settingsSidebarFooterStyle).Key("settings-sidebar-footer").Children(func() {
		ui.Text(func() string { return settingsSignedInPrefix + sh.serverURL.Get() }).
			Key("settings-signed-in-to").
			Style(settingsSignedInStyle)
		ui.Show(func() bool { return sh.authError.Get() != "" }, func() {
			ui.Text(func() string { return sh.authError.Get() }).Style(alertText)
			ui.Button("Retry").Key("retry-refresh").OnClick(sh.retryRefresh)
		})
		ui.Button("Sign out").Key("settings-sign-out").OnClick(sh.signOut)
	})
}

// settingsPageView is the settings content pane: the selected tab's heading
// over the tab's page. Only the Profile tab has a page; the other tabs show
// their heading alone.
func (sh *Shell) settingsPageView() {
	ui.Column().Style(settingsPageStyle).Key("settings-page").Children(func() {
		ui.Text(sh.settingsPageTitle).Key("settings-page-title").Role(ui.RoleHeading).Level(1).Style(header)
		ui.Divider()
		ui.ScrollView().Style(settingsPageScroll).Key("settings-page-scroll").Children(func() {
			ui.Show(func() bool { return sh.settingsTab.Get() == settingsTabProfile }, func() {
				sh.profilePageView()
			})
		})
	})
}

// settingsPageTitle returns the selected tab's heading for a binding: the
// auth locale's profile.title, "Profile", for the Profile tab — under its
// "My account" sidebar row — and the tab's label for any other.
func (sh *Shell) settingsPageTitle() string {
	if sh.settingsTab == nil {
		return settingsProfileTitle
	}
	key := sh.settingsTab.Get()
	if key == settingsTabProfile {
		return settingsProfileTitle
	}
	if tab, ok := settingsTabByKey(key); ok {
		return tab.label
	}
	return settingsProfileTitle
}

// settingsProfileRowLabel returns the Profile row's label for a binding: the
// signed-in user's full name or username, else "My account".
func (sh *Shell) settingsProfileRowLabel() string {
	if sh.profile != nil {
		if name := profileSidebarName(sh.profile.Get()); name != "" {
			return name
		}
	}
	return settingsProfileLabel
}

// settingsQueryText returns the search field's keyword, trimmed and
// lower-cased.
func (sh *Shell) settingsQueryText() string {
	if sh.settingsQuery == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(sh.settingsQuery.Get()))
}

// settingsTabLabel returns the label tab's row shows for a binding.
func (sh *Shell) settingsTabLabel(tab settingsTab) string {
	if tab.key == settingsTabProfile {
		return sh.settingsProfileRowLabel()
	}
	return tab.label
}

// settingsTabShown reports, for a binding, whether tab's row survives the
// search field's text: a row whose label holds the keyword,
// case-insensitively. An empty search keeps every row.
func (sh *Shell) settingsTabShown(tab settingsTab) bool {
	q := sh.settingsQueryText()
	if q == "" {
		return true
	}
	return strings.Contains(strings.ToLower(sh.settingsTabLabel(tab)), q)
}

// visibleSettingsTabs returns the rows of g the search field leaves.
func (sh *Shell) visibleSettingsTabs(g settingsGroup) []settingsTab {
	out := make([]settingsTab, 0, len(g.tabs))
	for _, tab := range g.tabs {
		if sh.settingsTabShown(tab) {
			out = append(out, tab)
		}
	}
	return out
}

// settingsNoMatches reports, for a binding, whether the search field holds a
// keyword that matches no setting row.
func (sh *Shell) settingsNoMatches() bool {
	if sh.settingsQueryText() == "" {
		return false
	}
	for _, g := range settingsGroups() {
		if len(sh.visibleSettingsTabs(g)) > 0 {
			return false
		}
	}
	return true
}

// settingsNoMatchesText is the line a search with no match shows, as
// LobeHub's settings search writes it.
func (sh *Shell) settingsNoMatchesText() string {
	if sh.settingsQuery == nil {
		return ""
	}
	return fmt.Sprintf(settingsSearchEmptyPattern, strings.TrimSpace(sh.settingsQuery.Get()))
}
