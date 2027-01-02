package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// routesTabsFixture returns a signed-in shell with an agent Researcher
// (agt-1) holding Alpha chat (t-1, "Alpha chat", with an answer), a
// knowledge base Homeserver, a document Story Game Field Guide and a
// workspace Acme: enough screens — Home, Agents, Library (its sections and
// a page), Settings and the agent's chat — to hold tabs across routes.
func routesTabsFixture(t *testing.T) *sessionFixture {
	t.Helper()
	return newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""),
			chatAgent("agt-2", "Writer", "openai", "gpt-4o", ""),
		)
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("Alpha chat")})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Alpha answer")})
		s.SetKnowledgeBases(sessiontest.KnowledgeBase{Id: "kb-1", Name: "Homeserver"})
		s.SetDocuments(sessiontest.Document{Id: "doc-1", Title: "Story Game Field Guide"})
	})
}

// TestShellWindowTabsAcrossRoutes checks that the window's one tab strip
// follows the user across the whole app, as LobeHub's route tabs do: the
// active tab's route is the screen shown — Home, the Agents directory, an
// agent's new chat or conversation, the Library sections, a document, the
// Settings tabs — and the active tab's title (and route) changes in place
// as the user navigates, with no extra tab added.
func TestShellWindowTabsAcrossRoutes(t *testing.T) {
	f := routesTabsFixture(t)
	waitTabs(t, f, "the Home tab at boot", "Home")
	waitSelectedTab(t, f, "the Home tab active at boot", "Home")

	// Library: its landing is the knowledge bases gallery, titled as
	// LobeHub's /resource/library tab is; the Docs sections update the tab's
	// title in place.
	clickShellRow(t, f.tt, "Library")
	eventually(t, f.tt, "the Docs lists", func() bool { return f.tt.HasExactText("Homeserver") })
	waitTabs(t, f, "the Library tab titled for the knowledge bases gallery", "Knowledge base")
	waitSelectedTab(t, f, "the Library tab active", "Knowledge base")
	clickDocsRow(t, f.tt, "Drive")
	waitTabs(t, f, "the Drive docs section in the same tab", "Drive")
	clickDocsRow(t, f.tt, "Works")
	waitTabs(t, f, "the Works docs section in the same tab", "Works")
	clickDocsRow(t, f.tt, "Home")
	waitTabs(t, f, "the Docs home in the same tab", "Library")
	// A document's own page: its title is the document's, as LobeHub's docs
	// item route meta names the tab.
	clickDocsRow(t, f.tt, "Home")
	eventually(t, f.tt, "the document in the docs sidebar", func() bool {
		return f.tt.HasExactText("Story Game Field Guide")
	})
	if err := f.tt.Click("Story Game Field Guide"); err != nil {
		t.Fatalf("click the document: %v", err)
	}
	eventually(t, f.tt, "the document's page", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Story Game Field Guide"
	})
	waitTabs(t, f, "the document's title in the tab", "Story Game Field Guide")

	// Settings: the sidebar's Settings row opens the profile tab ("My
	// account", LobeHub's /settings -> /settings/profile); another settings
	// tab renames the same tab.
	clickShellRow(t, f.tt, "Settings")
	eventually(t, f.tt, "the settings surface", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Appearance")
		return ok
	})
	waitTabs(t, f, "the Settings profile tab", "My account")
	if err := f.tt.Click("Appearance"); err != nil {
		t.Fatalf("click Appearance: %v", err)
	}
	eventually(t, f.tt, "the Appearance page", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Appearance"
	})
	waitTabs(t, f, "the Appearance settings tab", "Appearance")

	// Agents: the directory is the tab's title; an agent's new chat is the
	// agent's name; a conversation is "<conversation> · <agent>".
	clickShellRow(t, f.tt, "Agents")
	eventually(t, f.tt, "the Agents directory", func() bool { return f.tt.HasExactText("Researcher") })
	waitTabs(t, f, "the Agents directory tab", "Agents")
	clickAgentCard(t, f.tt, "Researcher")
	waitTabs(t, f, "the agent's new-chat tab", "Researcher")
	waitSelectedTab(t, f, "the new-chat tab active", "Researcher")
	waitConversations(t, f, "Alpha chat")
	clickConversationRow(t, f.tt, "Alpha chat")
	eventually(t, f.tt, "Alpha chat's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})
	waitTabs(t, f, "the conversation's title and agent in the tab", "Alpha chat · Researcher")

	// Settings, from the conversation's sidebar footer: the same one tab
	// turns to Settings' profile page.
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click the agent sidebar's footer Settings: %v", err)
	}
	eventually(t, f.tt, "the Settings surface", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Appearance")
		return ok
	})
	waitTabs(t, f, "Settings in the one tab", "My account")
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellNewTabOpensHomeFromEveryScreen checks the strip's + button (New
// tab) as LobeHub's TabBar has it (NEW_TAB_URL = '/'): from any screen it
// appends a fresh Home tab and shows Home, while the screen the user was on
// stays in its own tab and comes back when that tab is clicked.
func TestShellNewTabOpensHomeFromEveryScreen(t *testing.T) {
	f := routesTabsFixture(t)

	// From a conversation: + appends Home, active.
	openChat(t, f, "Researcher")
	waitConversations(t, f, "Alpha chat")
	clickConversationRow(t, f.tt, "Alpha chat")
	const alpha = "Alpha chat · Researcher"
	waitTabs(t, f, "the conversation in the first tab", alpha)
	newHomeTab(t, f)
	waitTabs(t, f, "Home appended after the conversation", alpha, "Home")
	waitSelectedTab(t, f, "the new Home tab active", "Home")
	eventually(t, f.tt, "the Home surface", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt")
		return ok
	})

	// From Library: + appends another Home, the Library screen stays in its
	// tab.
	clickShellRow(t, f.tt, "Library")
	eventually(t, f.tt, "the Library screen", func() bool { return f.tt.HasExactText("Homeserver") })
	waitTabs(t, f, "the Library tab", alpha, "Knowledge base")
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab from Library: %v", err)
	}
	waitTabs(t, f, "a fresh Home tab after Library", alpha, "Knowledge base", "Home")
	waitSelectedTab(t, f, "the newest Home tab active", "Home")
	eventually(t, f.tt, "the Home surface from Library", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt")
		return ok
	})

	// From Settings: + appends another Home; clicking the conversation's tab
	// brings its messages back.
	clickShellRow(t, f.tt, "Settings")
	eventually(t, f.tt, "the Settings surface", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Appearance")
		return ok
	})
	waitTabs(t, f, "the Settings tab", alpha, "Knowledge base", "My account")
	if err := f.tt.Click("New tab"); err != nil {
		t.Fatalf("click New tab from Settings: %v", err)
	}
	waitTabs(t, f, "a fresh Home tab after Settings", alpha, "Knowledge base", "My account", "Home")
	waitSelectedTab(t, f, "the newest Home tab active", "Home")

	// The conversation's tab still holds its conversation.
	if err := f.tt.Click(alpha); err != nil {
		t.Fatalf("click the conversation tab: %v", err)
	}
	waitSelectedTab(t, f, "the conversation tab active", alpha)
	eventually(t, f.tt, "Alpha chat's messages back", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})

	// The Library tab still holds the Library screen.
	if err := f.tt.Click("Knowledge base"); err != nil {
		t.Fatalf("click the Library tab: %v", err)
	}
	waitSelectedTab(t, f, "the Library tab active", "Knowledge base")
	eventually(t, f.tt, "the Library screen back", func() bool { return f.tt.HasExactText("Homeserver") })

	// The Settings tab still holds the Settings surface.
	if err := f.tt.Click("My account"); err != nil {
		t.Fatalf("click the Settings tab: %v", err)
	}
	waitSelectedTab(t, f, "the Settings tab active", "My account")
	eventually(t, f.tt, "the Settings surface back", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Appearance")
		return ok
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellWindowTabsCloseAndPinAcrossRoutes checks the strip's close and
// pin behaviour across route tabs: closing the active tab makes its
// neighbour active and shows that tab's screen (whatever screen it holds),
// and pinning moves any route's tab into the pinned run at the head of the
// strip, where the hotkeys and the width hold follow it.
func TestShellWindowTabsCloseAndPinAcrossRoutes(t *testing.T) {
	f := routesTabsFixture(t)
	// Tabs: Home, Library, a conversation and Settings.
	clickShellRow(t, f.tt, "Library")
	eventually(t, f.tt, "the Library screen", func() bool { return f.tt.HasExactText("Homeserver") })
	openTopicInNewTab(t, f, "Researcher", "Alpha chat")
	const alpha, lib = "Alpha chat · Researcher", "Knowledge base"
	waitTabs(t, f, "the Home, Library and conversation tabs", lib, alpha)
	newHomeTab(t, f)
	waitTabs(t, f, "a Home tab after the conversation", lib, alpha, "Home")
	clickShellRow(t, f.tt, "Settings")
	eventually(t, f.tt, "the Settings surface", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Appearance")
		return ok
	})
	waitTabs(t, f, "the Settings tab", lib, alpha, "My account")
	waitSelectedTab(t, f, "the Settings tab active", "My account")

	// Closing the active Settings tab makes its left neighbour (the
	// conversation) active and shows its screen.
	if err := f.tt.Click("Close My account"); err != nil {
		t.Fatalf("click Close My account: %v", err)
	}
	waitTabs(t, f, "Settings closed", lib, alpha)
	waitSelectedTab(t, f, "the conversation tab active", alpha)
	eventually(t, f.tt, "the conversation's messages", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Alpha chat" && f.tt.HasText("Alpha answer")
	})

	// Closing the inactive Library tab leaves the conversation as it is.
	if err := f.tt.Click("Close " + lib); err != nil {
		t.Fatalf("click Close Knowledge base: %v", err)
	}
	waitTabs(t, f, "Library closed", alpha)
	waitSelectedTab(t, f, "the conversation stays active", alpha)
	// The lone tab is not closable; + adds a Home tab, which can be closed.
	if _, ok := f.tt.AccessByRole(ui.RoleButton, "Close "+alpha); ok {
		t.Errorf("close control offered for the lone tab; texts %q", f.tt.Texts())
	}
	newHomeTab(t, f)
	waitTabs(t, f, "Home beside the conversation", alpha, "Home")
	chooseTabMenu(t, f, "Home", "Pin tab")
	waitTabs(t, f, "Home pinned to the head", "Home", alpha)
	if r := tabBounds(f.tt)["Home"]; r.W != chatTabPinnedWidth {
		t.Errorf("pinned Home tab width = %v, want %d DIP", r.W, chatTabPinnedWidth)
	}
	// The pinned Home tab shows Home when activated by its hotkey, and the
	// conversation tab keeps its own screen.
	f.tt.Key(ui.Cmd, ui.Key1)
	waitSelectedTab(t, f, "the pinned Home tab active on Cmd/Ctrl+1", "Home")
	eventually(t, f.tt, "the Home surface from the pinned tab", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt")
		return ok
	})
	f.tt.Key(ui.Cmd, ui.Key2)
	waitSelectedTab(t, f, "the conversation tab active on Cmd/Ctrl+2", alpha)
	eventually(t, f.tt, "the conversation's messages again", func() bool {
		return f.tt.HasText("Alpha answer")
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellWindowTabsPerTabHistory checks that each tab keeps its own view
// history, as LobeHub's per-tab routers do: Back and Forward walk the
// active tab's views and leave the other tabs' routes and histories as
// they were.
func TestShellWindowTabsPerTabHistory(t *testing.T) {
	f := routesTabsFixture(t)
	// First tab: Home -> Library -> Drive.
	clickShellRow(t, f.tt, "Library")
	eventually(t, f.tt, "the Library screen", func() bool { return f.tt.HasExactText("Homeserver") })
	clickDocsRow(t, f.tt, "Drive")
	waitTabs(t, f, "the Drive tab", "Drive")
	// Second tab: Home -> Agents directory.
	newHomeTab(t, f)
	waitTabs(t, f, "the new Home tab", "Drive", "Home")
	waitSelectedTab(t, f, "the Home tab active", "Home")
	clickShellRow(t, f.tt, "Agents")
	eventually(t, f.tt, "the Agents directory", func() bool { return f.tt.HasExactText("Researcher") })
	waitTabs(t, f, "the Agents directory tab", "Drive", "Agents")
	waitSelectedTab(t, f, "the Agents tab active", "Agents")

	// Back on the second tab returns to its Home, leaving the first tab's
	// Drive tab as it was.
	clickChromeButton(t, f.tt, "Back")
	waitTabs(t, f, "the second tab back on Home", "Drive", "Home")
	waitSelectedTab(t, f, "the second Home tab active", "Home")
	eventually(t, f.tt, "the Home surface", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt")
		return ok
	})

	// The first tab's history is its own: switching to it shows Drive, and
	// Back walks its views (Knowledge base, then the Library landing it
	// started from), not the second tab's.
	if err := f.tt.Click("Drive"); err != nil {
		t.Fatalf("click the Drive tab: %v", err)
	}
	waitSelectedTab(t, f, "the Drive tab active", "Drive")
	clickChromeButton(t, f.tt, "Back")
	eventually(t, f.tt, "the Library screen after Back on the first tab", func() bool {
		return f.tt.HasExactText("Homeserver")
	})
	waitTabs(t, f, "the first tab back on the Library tab", "Knowledge base", "Home")
	clickChromeButton(t, f.tt, "Back")
	waitTabs(t, f, "the first tab back on Home", "Home", "Home")
	eventually(t, f.tt, "the Home surface after the last Back", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt")
		return ok
	})
	if !chromeButton(t, f.tt, "Back").Disabled {
		t.Errorf("Back enabled at the start of the first tab's history")
	}
	// Forward walks the first tab's history forward again; the second tab's
	// Home stays Home.
	clickChromeButton(t, f.tt, "Forward")
	waitTabs(t, f, "Library on the first tab", "Knowledge base", "Home")
	clickChromeButton(t, f.tt, "Forward")
	waitTabs(t, f, "Drive on the first tab", "Drive", "Home")
	if got := chatTabNames(f.tt); !slices.Equal(got, []string{"Drive", "Home"}) {
		t.Errorf("tabs after Forward on the first tab = %q, want [Drive Home]", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellWindowSettingsTabResetsToProfile checks that opening Settings
// from the sidebar opens its profile tab — "My account", as LobeHub's
// /settings redirects to /settings/profile — even when another settings tab
// was shown earlier, while a settings tab in another tab keeps its own
// settings route when switched back to.
func TestShellWindowSettingsTabResetsToProfile(t *testing.T) {
	f := routesTabsFixture(t)
	clickShellRow(t, f.tt, "Settings")
	eventually(t, f.tt, "the settings surface", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Appearance")
		return ok
	})
	waitTabs(t, f, "the profile tab", "My account")
	if err := f.tt.Click("Appearance"); err != nil {
		t.Fatalf("click Appearance: %v", err)
	}
	eventually(t, f.tt, "the Appearance page", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Appearance"
	})
	waitTabs(t, f, "the Appearance tab", "Appearance")

	// Leaving Settings for Home and opening Settings again lands on its
	// profile tab.
	clickShellRow(t, f.tt, "Home")
	eventually(t, f.tt, "the Home surface", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTextField, "Prompt")
		return ok
	})
	waitTabs(t, f, "Home in the tab", "Home")
	clickShellRow(t, f.tt, "Settings")
	eventually(t, f.tt, "the Settings profile page", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Profile"
	})
	waitTabs(t, f, "the profile tab again", "My account")

	// A second tab on the Appearance settings tab, then toggling tabs keeps
	// each settings route in its own tab.
	newHomeTab(t, f)
	waitTabs(t, f, "the new Home tab", "My account", "Home")
	clickShellRow(t, f.tt, "Settings")
	eventually(t, f.tt, "the settings surface in the new tab", func() bool {
		_, ok := f.tt.AccessByRole(ui.RoleTreeItem, "Appearance")
		return ok
	})
	if err := f.tt.Click("Appearance"); err != nil {
		t.Fatalf("click Appearance again: %v", err)
	}
	waitTabs(t, f, "the second settings tab on Appearance", "My account", "Appearance")
	if err := f.tt.Click("My account"); err != nil {
		t.Fatalf("click the first settings tab: %v", err)
	}
	eventually(t, f.tt, "the first settings tab's Profile page", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Profile"
	})
	if err := f.tt.Click("Appearance"); err != nil {
		t.Fatalf("click the second settings tab: %v", err)
	}
	eventually(t, f.tt, "the second settings tab's Appearance page", func() bool {
		hs := headings(f.tt)
		return len(hs) == 1 && hs[0] == "Appearance"
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
