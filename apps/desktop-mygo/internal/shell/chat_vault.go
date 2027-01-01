package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/history"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/trpc"
)

// The Vault submenu's texts, as LobeHub's chat locale words them: the
// credential list's loading line (plus.vault.loading), its empty line
// (plus.vault.empty), its failed load (plus.vault.loadFailed) and the tag of
// a credential another scope owns — the workspace's (plus.vault.workspace) or
// another member's (plus.vault.sharedBy).
const (
	vaultLoadingLabel    = "Loading…"
	vaultEmptyLabel      = "No saved credentials yet"
	vaultLoadFailedLabel = "Couldn’t load credentials. Retry"
	vaultWorkspaceLabel  = "Workspace"
	vaultSharedByPrefix  = "Shared by "
)

// contextCredential is one of the signed-in account's saved credentials as
// market.creds.listForContext returns it: its key, the name the composer's
// vault lists it under, and when another scope owns it, the workspace or the
// member it is shared by.
type contextCredential struct {
	Key              string `json:"key"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	OwnerType        string `json:"ownerType"`
	OwnerDisplayName string `json:"ownerDisplayName"`
}

// label is the credential's name in the Vault submenu: its name, or its key
// when it carries no name.
func (c contextCredential) label() string {
	if name := strings.TrimSpace(c.Name); name != "" {
		return name
	}
	return c.Key
}

// owner is the credential's sharing note, as LobeHub's vault rows carry it: a
// workspace credential reads "Workspace", one another member shares "Shared
// by <name>", and the caller's own read none ("").
func (c contextCredential) owner() string {
	switch {
	case c.OwnerType == "organization":
		return vaultWorkspaceLabel
	case strings.TrimSpace(c.OwnerDisplayName) != "":
		return vaultSharedByPrefix + strings.TrimSpace(c.OwnerDisplayName)
	default:
		return ""
	}
}

// initChatVault sets up the Vault submenu's credential list: not fetched
// yet, no credentials, no failure and no request in flight.
func (sh *Shell) initChatVault() {
	sh.chatVaultStatus = ui.NewSignal(history.Idle)
	sh.chatVaultCreds = ui.NewSignalFunc[[]contextCredential](nil, nil)
	sh.chatVaultErr = ui.NewSignal("")
	sh.chatVaultSeq = 0
}

// resetChatVault drops the Vault submenu's credential list and the request in
// flight: signing out drops the account's credentials the menu listed, and an
// answer that arrives after is dropped.
func (sh *Shell) resetChatVault() {
	sh.chatVaultSeq++
	if sh.chatVaultStatus != nil {
		sh.chatVaultStatus.Set(history.Idle)
	}
	if sh.chatVaultCreds != nil {
		sh.chatVaultCreds.Set(nil)
	}
	if sh.chatVaultErr != nil {
		sh.chatVaultErr.Set("")
	}
}

// chatPlusVaultItem adds the Plus menu's Vault row (key chat-plus-vault, with
// the KeyRound icon and a trailing chevron): LobeHub's useVaultMenuItem, whose
// submenu lists the saved credentials the signed-in account can use in this
// scope (market.creds.listForContext). Clicking the row opens the submenu
// beside it and loads the credentials.
func (sh *Shell) chatPlusVaultItem() {
	if sh.chatPlusVaultOpen == nil {
		return
	}
	btn := ui.ButtonBase().
		Key("chat-plus-vault").
		Label(vaultActionLabel).
		HasPopup(ui.PopupMenu).
		Style(chatPlusItem).
		OnClick(sh.toggleChatPlusVault)
	btn.Children(func() {
		ui.Icon(keyRoundIcon).Style(s.Width(14), s.Height(14))
		ui.Text(vaultActionLabel)
		ui.Spacer()
		ui.Icon(chevronRightIcon).Style(chatPlusTrailing)
	})
	ui.Popover(btn, sh.chatPlusVaultOpen, func(panel ui.Element) {
		panel.Key("chat-plus-vault-menu")
		panel.Style(chatPlusSubmenu)
		sh.chatVaultItems()
	}, ui.Placement{Side: ui.SideRight, Offset: 2})
}

// toggleChatPlusVault opens or closes the Vault submenu: the Vault row's
// click. Opening it closes the Attachments submenu, so one submenu shows at a
// time, and loads the account's credentials.
func (sh *Shell) toggleChatPlusVault() {
	if sh.chatPlusVaultOpen == nil {
		return
	}
	if sh.chatPlusVaultOpen.Peek() {
		sh.chatPlusVaultOpen.Set(false)
		sh.chatVaultSeq++
		return
	}
	if sh.chatPlusAttachmentsOpen != nil {
		sh.chatPlusAttachmentsOpen.Set(false)
	}
	sh.chatPlusVaultOpen.Set(true)
	sh.loadChatVaultCreds()
}

// chatVaultItems fills the Vault submenu: while the credentials load its
// "Loading…" line; after a failed load its "Couldn’t load credentials. Retry"
// row, which loads them again; and once loaded either its "No saved
// credentials yet" line or one row per credential, named and tagged with the
// workspace or member that shares it. Picking a credential closes the menu and
// gives the Message field the focus, as LobeHub's vault item focuses the
// editor; the native composer has no context chip for the credential yet, so
// the message carries nothing of it.
func (sh *Shell) chatVaultItems() {
	if sh.chatVaultStatus == nil {
		return
	}
	ui.Show(func() bool {
		status := sh.chatVaultStatus.Get()
		return status == history.Idle || status == history.Loading
	}, func() {
		ui.Text(vaultLoadingLabel).Key("chat-vault-loading").Style(chatPlusSubmenuNote)
	})
	ui.Show(func() bool { return sh.chatVaultStatus.Get() == history.Error }, func() {
		item := ui.ButtonBase().
			Key("chat-vault-retry").
			Label(vaultLoadFailedLabel).
			Style(chatPlusItem).
			OnClick(sh.retryChatVaultCreds)
		item.Children(func() {
			ui.Text(vaultLoadFailedLabel).Style(s.FontSize(12))
		})
	})
	ui.Show(func() bool { return sh.chatVaultStatus.Get() == history.Ready }, func() {
		ui.Show(func() bool { return len(sh.chatVaultCreds.Get()) == 0 }, func() {
			ui.Text(vaultEmptyLabel).Key("chat-vault-empty").Style(chatPlusSubmenuNote)
		})
		ui.Column().Style(chatPlusList).Role(ui.RoleList).Label(vaultActionLabel).Children(func() {
			ui.For(func() []contextCredential { return sh.chatVaultCreds.Get() },
				func(c contextCredential) string { return c.Key },
				func(c contextCredential) { sh.chatVaultCredentialRow(c) })
		})
	})
}

// chatVaultCredentialRow adds one credential row of the Vault submenu: its
// key icon and name, then the workspace or sharing note when it has one. Its
// click closes the menu and focuses the Message field.
func (sh *Shell) chatVaultCredentialRow(c contextCredential) {
	row := ui.Row().Style(chatPlusItem).Key("chat-vault-cred-" + c.Key).Role(ui.RoleListItem)
	row.Label(c.label())
	row.OnClick(func() {
		sh.closeChatPlusMenu()
		if sh.chatComposer != nil {
			sh.chatComposer.Focus()
		}
	})
	row.Children(func() {
		ui.Icon(keyRoundIcon).Style(s.Width(14), s.Height(14))
		ui.Text(c.label()).Style(s.FontSize(14))
		if owner := c.owner(); owner != "" {
			ui.Spacer()
			ui.Text(owner).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
	})
}

// retryChatVaultCreds loads the account's credentials again: the Vault
// submenu's "Couldn’t load credentials. Retry" row.
func (sh *Shell) retryChatVaultCreds() { sh.loadChatVaultCreds() }

// loadChatVaultCreds asks the server for the saved credentials the signed-in
// account can use in this scope (market.creds.listForContext) off the UI
// thread. A list already loaded stays while a retry loads. Its answer posts
// back to the UI thread and is dropped when a newer request or a reset
// superseded it.
func (sh *Shell) loadChatVaultCreds() {
	if sh.chatVaultStatus == nil || sh.authSvc == nil || sh.chatCtx == nil {
		return
	}
	sh.chatVaultSeq++
	seq := sh.chatVaultSeq
	if sh.chatVaultStatus.Peek() != history.Ready {
		sh.chatVaultStatus.Set(history.Loading)
	}
	if sh.chatVaultErr != nil {
		sh.chatVaultErr.Set("")
	}
	c := sh.chatCtx
	go func() {
		creds, err := sh.fetchChatVaultCreds()
		c.Post(func() { sh.finishChatVaultCreds(seq, creds, err) })
	}()
}

// fetchChatVaultCreds calls market.creds.listForContext through the tRPC
// client with the auth service's access token and decodes its
// {data: [...]} answer into the credentials the Vault submenu lists.
func (sh *Shell) fetchChatVaultCreds() ([]contextCredential, error) {
	if sh.authSvc == nil {
		return nil, errors.New("not signed in")
	}
	client := trpc.NewClient(
		sh.authSvc.ServerURL(),
		trpc.WithHTTPClient(sh.uploadHTTPClient()),
		trpc.WithTokenSource(sh.authSvc),
	)
	value, err := client.Call(context.Background(), "market.creds.listForContext", nil)
	if err != nil {
		return nil, err
	}
	return parseChatVaultCreds(value)
}

// parseChatVaultCreds reads the market.creds.listForContext result: its data
// array of credentials. A result that is not that object is an error.
func parseChatVaultCreds(value any) ([]contextCredential, error) {
	if _, ok := value.(map[string]any); !ok {
		return nil, errors.New("the server sent no credential list")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("could not read the credential list: %w", err)
	}
	var payload struct {
		Data []contextCredential `json:"data"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("unexpected credential list response: %w", err)
	}
	return payload.Data, nil
}

// finishChatVaultCreds publishes the Vault submenu's credential list: the
// credentials when the call answered — an empty list shows the empty line —
// and a failure shows the retry row. An answer that a newer load or a reset
// superseded is dropped.
func (sh *Shell) finishChatVaultCreds(seq int, creds []contextCredential, err error) {
	if sh.chatVaultStatus == nil || seq != sh.chatVaultSeq {
		return
	}
	if err != nil {
		sh.chatVaultStatus.Set(history.Error)
		if sh.chatVaultErr != nil {
			sh.chatVaultErr.Set(err.Error())
		}
		return
	}
	if sh.chatVaultCreds != nil {
		sh.chatVaultCreds.Set(creds)
	}
	sh.chatVaultStatus.Set(history.Ready)
}
