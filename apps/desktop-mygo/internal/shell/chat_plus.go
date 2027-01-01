package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The Add (Plus) menu's conversation items, as LobeHub's chat and setting
// locales label them: the attachments group (chat:plus.addAttachments), the
// tools item (setting:tools.picker.title), the skills item (chat:
// workingPanel.resources.filter.skills), the vault group (chat:plus.vault.
// title) and the advanced parameters item (setting:settingModel.params.
// title). The Goal item and the Formatting tool row keep their own files.
const (
	attachmentsActionLabel = "Attachments"
	toolsActionLabel       = "Tools"
	skillsActionLabel      = "Skills"
	vaultActionLabel       = "Vault"
	paramsActionLabel      = "Advanced parameters"
)

var (
	// libraryBigIcon is Lucide's library-big icon, the glyph of the menu's
	// Attachments row, as LobeHub's Plus menu shows it.
	libraryBigIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect width="8" height="18" x="3" y="3" rx="1"/><path d="M7 3v18"/><path d="M20.4 18.9c.2.5-.1 1.1-.6 1.3l-1.9.7c-.5.2-1.1-.1-1.3-.6L11.1 5.1c-.2-.5.1-1.1.6-1.3l1.9-.7c.5-.2 1.1.1 1.3.6Z"/></svg>`))
	// wrenchIcon is Lucide's wrench icon, the glyph of the menu's Tools row
	// (LobeHub's WrenchIcon).
	wrenchIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.106-3.105c.32-.322.863-.22.983.218a6 6 0 0 1-8.259 7.057l-7.91 7.91a1 1 0 0 1-2.999-3l7.91-7.91a6 6 0 0 1 7.057-8.259c.438.12.54.662.219.984z"/></svg>`))
	// skillsIcon is LobeHub's SkillsIcon, the glyph of the menu's Skills row.
	skillsIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15.4434 2.31193C14.545 1.80659 13.4501 1.79785 12.5438 2.28878L3.04743 7.43264C2.40205 7.78222 2 8.45724 2 9.19122V16.8303C2 17.5529 2.38972 18.2192 3.01948 18.5735L8.55657 21.6881C9.45496 22.1934 10.5499 22.2022 11.4562 21.7112L20.9526 16.5674C21.598 16.2178 22 15.5428 22 14.8088V7.1697C22 6.44715 21.6103 5.78078 20.9805 5.42654L15.4434 2.31193Z"/><path d="M22 6 11.456 11.711C10.55 12.202 9.455 12.193 8.557 11.688L2 8M22 11 11.456 16.711C10.55 17.202 9.455 17.193 8.557 16.688L2 13M10 12V22"/></svg>`))
	// keyRoundIcon is Lucide's key-round icon, the glyph of the menu's Vault
	// row and of each saved credential in its submenu (LobeHub's
	// KeyRoundIcon).
	keyRoundIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z"/><circle cx="16.5" cy="7.5" r=".5" fill="currentColor"/></svg>`))
	// settings2Icon is Lucide's settings-2 icon, the glyph of the menu's
	// Advanced parameters row (LobeHub's Settings2Icon).
	settings2Icon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 17H5"/><path d="M19 7h-9"/><circle cx="17" cy="17" r="3"/><circle cx="7" cy="7" r="3"/></svg>`))
	// checkIcon is Lucide's check icon, the tick beside the chosen approval
	// mode in its dropdown and the chosen device in the device dropdown.
	checkIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg>`))
	// chatPlusSubmenu is the look of the Plus menu's submenus (the
	// Attachments and Vault flyouts): as wide as the menu itself, one item
	// per row, as LobeHub's ActionDropdown submenus draw them.
	chatPlusSubmenu = s.Of(
		s.MinWidth(196),
		s.Padding(2),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// chatPlusSubmenuNote is a submenu's status line (its loading, empty or
	// error text), the size and muted color of a menu row's label.
	chatPlusSubmenuNote = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.Padding(2, 8),
	)
	// chatPlusList is the column of a Plus submenu's list rows (the Vault
	// submenu's credentials): one row per entry, no gap.
	chatPlusList = s.Of(
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// chatPlusTrailing is the trailing glyph of a Plus menu row that opens a
	// submenu: small and muted.
	chatPlusTrailing = s.Of(
		s.Width(12),
		s.Height(12),
		s.TextColor(s.Palette.TextMuted),
	)
)

// initChatPlusMenu sets up the Plus menu's submenu state: both submenus
// closed when the menu opens.
func (sh *Shell) initChatPlusMenu() {
	sh.chatPlusAttachmentsOpen = ui.NewSignal(false)
	sh.chatPlusVaultOpen = ui.NewSignal(false)
}

// chatPlusMenuItems builds the Plus menu — LobeHub's conversation menu in its
// order, its groups joined by dividers:
//
//	[Attachments] | [Tools · Skills · Vault] | [Goal] | [Formatting tool · Advanced parameters]
//
// with LobeHub's labels: chat:plus.addAttachments, setting:tools.picker.title,
// chat:workingPanel.resources.filter.skills, chat:plus.vault.title, editor:
// slash.goal, editor:actions.typobar.title and setting:settingModel.params.
// title. Attachments holds the existing Upload file or image item, Vault the
// saved credentials the signed-in account returns; Goal, the Formatting tool
// switch and Upload keep the behaviour they had. This runs each time the
// menu opens.
func (sh *Shell) chatPlusMenuItems() {
	sh.chatPlusAttachmentsItem()
	ui.Divider().Key("chat-plus-divider-core")
	sh.chatPlusToolsItem()
	sh.chatPlusSkillsItem()
	sh.chatPlusVaultItem()
	sh.chatPlusGoalItem()
	sh.chatPlusTypoItem()
	sh.chatPlusParamsItem()
}

// chatPlusAttachmentsItem adds the Plus menu's attachments group: the
// Attachments row (key chat-plus-attachments, with the LibraryBig icon and a
// trailing chevron) that opens its submenu — the Upload file or image item
// (key chat-plus-upload) — beside it. LobeHub's Attachments submenu holds the
// upload and the knowledge-base entry; without a knowledge-base surface here
// the upload is its one item.
func (sh *Shell) chatPlusAttachmentsItem() {
	if sh.chatPlusAttachmentsOpen == nil {
		return
	}
	btn := ui.ButtonBase().
		Key("chat-plus-attachments").
		Label(attachmentsActionLabel).
		HasPopup(ui.PopupMenu).
		Style(chatPlusItem).
		OnClick(sh.toggleChatPlusAttachments)
	btn.Children(func() {
		ui.Icon(libraryBigIcon).Style(s.Width(14), s.Height(14))
		ui.Text(attachmentsActionLabel)
		ui.Spacer()
		ui.Icon(chevronRightIcon).Style(chatPlusTrailing)
	})
	ui.Popover(btn, sh.chatPlusAttachmentsOpen, func(panel ui.Element) {
		panel.Key("chat-plus-attachments-menu")
		panel.Style(chatPlusSubmenu)
		sh.chatPlusAttachmentItems()
	}, ui.Placement{Side: ui.SideRight, Offset: 2})
}

// chatPlusAttachmentItems fills the Attachments submenu: the Upload file or
// image item (key chat-plus-upload) with its FileUp icon, which closes the
// menu and opens the file picker as before.
func (sh *Shell) chatPlusAttachmentItems() {
	item := ui.ButtonBase().
		Key("chat-plus-upload").
		Label(uploadActionLabel).
		Style(chatPlusItem).
		OnClick(sh.pickUploadFiles)
	item.Children(func() {
		ui.Icon(fileUpIcon).Style(s.Width(14), s.Height(14))
		ui.Text(uploadActionLabel)
	})
}

// toggleChatPlusAttachments opens or closes the Attachments submenu: the
// Attachments row's click. Opening it closes the Vault submenu, so one
// submenu shows at a time.
func (sh *Shell) toggleChatPlusAttachments() {
	if sh.chatPlusAttachmentsOpen == nil {
		return
	}
	if sh.chatPlusAttachmentsOpen.Peek() {
		sh.chatPlusAttachmentsOpen.Set(false)
		return
	}
	if sh.chatPlusVaultOpen != nil {
		sh.chatPlusVaultOpen.Set(false)
	}
	sh.chatPlusAttachmentsOpen.Set(true)
}

// chatPlusToolsItem adds the Plus menu's Tools row (key chat-plus-tools):
// LobeHub's useToolsMenuItem, which closes the menu and opens the right-hand
// working sidebar on its tools tab. The native working panel has no tools tab
// yet (it carries Overview and Browser), so the item opens the panel on its
// Overview tab.
func (sh *Shell) chatPlusToolsItem() {
	sh.chatPlusActionItem("chat-plus-tools", toolsActionLabel, wrenchIcon, sh.openChatWorkingPanelOverview)
}

// chatPlusSkillsItem adds the Plus menu's Skills row (key chat-plus-skills):
// LobeHub's useSkillsMenuItem, which closes the menu and opens the right-hand
// working sidebar on its skills tab. The native working panel has no skills
// tab yet (it carries Overview and Browser), so the item opens the panel on
// its Overview tab.
func (sh *Shell) chatPlusSkillsItem() {
	sh.chatPlusActionItem("chat-plus-skills", skillsActionLabel, skillsIcon, sh.openChatWorkingPanelOverview)
}

// chatPlusParamsItem adds the Plus menu's Advanced parameters row (key
// chat-plus-params): LobeHub's params item (setting:settingModel.params.title,
// Settings2Icon), which closes the menu and opens the right-hand working
// sidebar on its advanced parameters tab — or closes it when that tab is
// already the active one. The native working panel has no parameters tab yet
// (it carries Overview and Browser), so the item opens the panel on its
// Overview tab.
func (sh *Shell) chatPlusParamsItem() {
	sh.chatPlusActionItem("chat-plus-params", paramsActionLabel, settings2Icon, sh.openChatWorkingPanelOverview)
}

// chatPlusActionItem adds one plain row of the Plus menu: key, label and
// glyph; its click closes the menu (and any open submenu) and runs action.
func (sh *Shell) chatPlusActionItem(key, label string, glyph *ui.SVG, action func()) {
	item := ui.ButtonBase().
		Key(key).
		Label(label).
		Style(chatPlusItem).
		OnClick(func() {
			sh.closeChatPlusMenu()
			action()
		})
	item.Children(func() {
		ui.Icon(glyph).Style(s.Width(14), s.Height(14))
		ui.Text(label)
	})
}

// closeChatPlusMenu closes the Plus menu and its submenus: choosing an item
// and every other close of the menu leave no submenu behind.
func (sh *Shell) closeChatPlusMenu() {
	if sh.chatPlusOpen != nil {
		sh.chatPlusOpen.Set(false)
	}
	sh.closeChatPlusSubmenus()
}

// closeChatPlusSubmenus closes the Plus menu's submenus (the Attachments and
// Vault flyouts) when they show.
func (sh *Shell) closeChatPlusSubmenus() {
	if sh.chatPlusAttachmentsOpen != nil {
		sh.chatPlusAttachmentsOpen.Set(false)
	}
	if sh.chatPlusVaultOpen != nil {
		sh.chatPlusVaultOpen.Set(false)
	}
}
