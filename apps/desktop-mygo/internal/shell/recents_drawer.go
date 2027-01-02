package shell

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/recent"
)

// recentsOverlayView draws the All recents drawer over the window while it
// is open.
func (sh *Shell) recentsOverlayView() {
	if sh.recentsDrawerOpen == nil {
		return
	}
	ui.Show(func() bool { return sh.recentsDrawerOpen.Get() }, func() {
		ui.Overlay(func() { sh.recentsDrawerView() })
	})
}

// recentsDrawerView is the All recents drawer: the 280 DIP side panel with
// its "Recents" header and close button, the "Search recent..." field and
// the 50-row list (or its 5-row skeleton, error row, or the
// "No search results found" empty state while a search matches nothing).
func (sh *Shell) recentsDrawerView() {
	panel := ui.Column().Style(recentsDrawerPanel).Key("recents-drawer")
	panel.Role(ui.RoleDialog).Label(recentsHeading)
	panel.OnPressOutside(sh.closeRecentsDrawer)
	panel.OverlayShortcut(0, ui.KeyEscape, sh.closeRecentsDrawer)
	panel.Children(func() {
		ui.Row().Style(recentsDrawerHeader).Children(func() {
			ui.Text(recentsHeading).Style(recentsDrawerTitle)
			ui.Spacer()
			closeBtn := ui.ButtonBase().
				Key("recents-drawer-close").
				Label("Close").
				Style(recentsIconButton)
			closeBtn.OnClick(sh.closeRecentsDrawer)
			closeBtn.Children(func() {
				ui.Icon(xIcon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
			})
		})
		ui.Row().Style(recentsDrawerSearchRow).Children(func() {
			field := ui.SearchField(sh.recentsDrawerQuery)
			sh.clockKey(field.Element)
			field.Key("recents-drawer-search")
			field.Label(recentsSearchPlaceholder)
			field.Placeholder(recentsSearchPlaceholder)
			field.Style(s.Grow(1))
		})
		ui.Show(func() bool { return sh.recentsDrawerLoading() }, func() {
			sh.recentsSkeleton(recentsDrawerSkeletonRows, "recents-drawer-loading")
		})
		ui.Show(sh.recentsDrawerFailed, func() {
			sh.recentsErrorView(sh.retryRecentsAll, "recents-drawer-error")
		})
		ui.Show(func() bool { return !sh.recentsDrawerLoading() && !sh.recentsDrawerFailed() }, func() {
			ui.ScrollView().Style(recentsDrawerScroll).Key("recents-drawer-scroll").Children(func() {
				sh.recentsDrawerListView()
			})
		})
	})
}

// recentsDrawerLoading reports, for a binding, whether the drawer shows its
// five placeholder rows: its list is loading with no rows to show yet.
func (sh *Shell) recentsDrawerLoading() bool {
	if sh.recentsAllStatus == nil || sh.recentsAllItems == nil {
		return false
	}
	return sh.recentsAllStatus.Get() == recent.Loading && len(sh.recentsAllItems.Get()) == 0
}

// recentsDrawerFailed reports, for a binding, whether the drawer's list
// failed to load with no rows to show: its inline error row shows then.
func (sh *Shell) recentsDrawerFailed() bool {
	if sh.recentsAllStatus == nil || sh.recentsAllItems == nil {
		return false
	}
	return sh.recentsAllStatus.Get() == recent.Error && len(sh.recentsAllItems.Get()) == 0
}

// recentsDrawerQueryText returns, for a binding, the trimmed, lower-cased
// search text of the drawer.
func (sh *Shell) recentsDrawerQueryText() string {
	if sh.recentsDrawerQuery == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(sh.recentsDrawerQuery.Get()))
}

// recentsDrawerItems returns, for a binding, the drawer's rows after its
// search filter: every loaded row while the query is empty, else the rows
// whose title holds the query case-insensitively, as LobeHub filters by
// title.
func (sh *Shell) recentsDrawerItems() []recent.Item {
	if sh.recentsAllItems == nil {
		return nil
	}
	items := sh.recentsAllItems.Get()
	keyword := sh.recentsDrawerQueryText()
	if keyword == "" {
		return items
	}
	filtered := make([]recent.Item, 0, len(items))
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Title), keyword) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

// recentsDrawerListView is the drawer's list body: the rows, or LobeHub's
// Empty "No search results found" while a search matches nothing.
func (sh *Shell) recentsDrawerListView() {
	ui.Show(func() bool {
		return sh.recentsDrawerQueryText() != "" && len(sh.recentsDrawerItems()) == 0
	}, func() {
		ui.Column().Style(recentsDrawerEmpty).Key("recents-drawer-empty").Children(func() {
			ui.Icon(searchIcon).Style(s.Width(32), s.Height(32), s.TextColor(s.Palette.TextMuted))
			ui.Text(recentsSearchEmptyLabel).Style(recentsDrawerEmptyText)
		})
	})
	ui.Show(func() bool { return len(sh.recentsDrawerItems()) > 0 }, func() {
		ui.Column().Style(recentsDrawerList).Key("recents-drawer-list").Children(func() {
			ui.For(sh.recentsDrawerItems, recentsItemKey, func(item recent.Item) {
				sh.recentsRowView(item, "recents-drawer-item-")
			})
		})
	})
}

// openRecentsDrawer opens the All recents drawer and loads its 50-row list:
// the More row's click.
func (sh *Shell) openRecentsDrawer() {
	if sh.recentsDrawerOpen == nil {
		return
	}
	sh.recentsDrawerOpen.Set(true)
	if sh.recents != nil {
		sh.recents.LoadAll()
	}
}

// closeRecentsDrawer closes the All recents drawer: its close button, an
// outside press, Escape, or opening a row.
func (sh *Shell) closeRecentsDrawer() {
	if sh.recentsDrawerOpen == nil {
		return
	}
	if sh.recentsDrawerOpen.Peek() {
		sh.recentsDrawerOpen.Set(false)
	}
}

// recentsDialogs draws the Recents group's Rename and Delete dialogs; each
// shows while its open signal is true.
func (sh *Shell) recentsDialogs() {
	sh.recentsRenameDialog()
	sh.recentsDeleteDialog()
}

// recentsRenameDialog is the Rename dialog: the title "Rename", the
// title-prefilled field (focused; Enter saves), an error line after a failed
// save, and Cancel and Save buttons — as LobeHub's openRenameModal.
func (sh *Shell) recentsRenameDialog() {
	if sh.recentsRenameOpen == nil {
		return
	}
	ui.Dialog(sh.recentsRenameOpen, func(panel ui.Element) {
		panel.Label(recentsRenameTitle)
		ui.Text(recentsRenameTitle).Style(recentsDialogTitle)
		field := ui.TextInput(sh.recentsRenameDraft)
		sh.clockKey(field.Element)
		field.Key("recents-rename-input")
		field.Label("Title")
		field.AutoFocus()
		field.Disabled(func() bool { return sh.recentsRenameSaving.Get() })
		field.OnSubmit(sh.confirmRecentsRename)
		ui.Show(func() bool { return sh.recentsRenameErr.Get() != "" }, func() {
			ui.Text(func() string { return sh.recentsRenameErr.Get() }).
				Key("recents-rename-error").
				Style(alertText)
		})
		ui.Row().Style(recentsDialogButtons).Children(func() {
			ui.Button(recentsCancelLabel).
				Key("recents-rename-cancel").
				Disabled(func() bool { return sh.recentsRenameSaving.Get() }).
				OnClick(sh.cancelRecentsRename)
			ui.PrimaryButton(recentsSaveLabel).
				Key("recents-rename-save").
				Disabled(func() bool { return sh.recentsRenameSaving.Get() }).
				OnClick(sh.confirmRecentsRename)
		})
	})
}

// recentsDeleteDialog is the Delete confirmation: the title and body for the
// row's type, the "Also delete images and files uploaded in this topic"
// checkbox for a topic that holds files, an error line after a failed
// delete, and Cancel and a danger confirm button — as LobeHub's
// confirmRemoveTopic for a topic and confirmModal for a page.
func (sh *Shell) recentsDeleteDialog() {
	if sh.recentsDeleteOpen == nil {
		return
	}
	ui.Dialog(sh.recentsDeleteOpen, func(panel ui.Element) {
		title := recentsDeleteDocumentTitle
		body := recentsDeleteDocumentBody
		action := recentsDeleteDocumentAction
		if sh.recentsDeleteItem.Type == recent.Topic {
			title = recentsDeleteTopicTitle
			body = recentsDeleteTopicBody
			action = recentsDeleteTopicAction
		}
		panel.Label(title).Description(body)
		ui.Text(title).Style(recentsDialogTitle)
		ui.Text(body).Style(recentsDialogBody)
		ui.Show(func() bool {
			return sh.recentsDeleteItem.Type == recent.Topic && sh.recentsDeleteHasFiles.Get()
		}, func() {
			ui.Checkbox(sh.recentsDeleteRemoveFiles, recentsDeleteTopicFilesLabel)
		})
		ui.Show(func() bool { return sh.recentsDeleteErr.Get() != "" }, func() {
			ui.Text(func() string { return sh.recentsDeleteErr.Get() }).
				Key("recents-delete-error").
				Style(alertText)
		})
		ui.Row().Style(recentsDialogButtons).Children(func() {
			ui.Button(recentsCancelLabel).
				Key("recents-delete-cancel").
				Disabled(func() bool { return sh.recentsDeleteSaving.Get() }).
				OnClick(sh.cancelRecentsDelete)
			ui.Button(action).
				Key("recents-delete-confirm").
				Style(recentsDangerButton).
				Disabled(func() bool { return sh.recentsDeleteSaving.Get() }).
				OnClick(sh.confirmRecentsDelete)
		})
	})
}

// startRecentsRename opens the Rename dialog for the row: the draft starts
// at the current title, and the error line and saving state are cleared.
func (sh *Shell) startRecentsRename(item recent.Item) {
	if sh.recentsRenameOpen == nil || sh.recentsRenameDraft == nil {
		return
	}
	if sh.recentsRenameSaving != nil && sh.recentsRenameSaving.Peek() {
		return
	}
	sh.recentsRenameItem = item
	sh.recentsRenameDraft.Set(item.Title)
	sh.recentsRenameErr.Set("")
	sh.recentsRenameSaving.Set(false)
	sh.recentsRenameOpen.Set(true)
}

// cancelRecentsRename closes the Rename dialog without saving: Cancel,
// Escape or a press outside the panel.
func (sh *Shell) cancelRecentsRename() {
	if sh.recentsRenameOpen == nil || sh.recentsRenameSaving == nil {
		return
	}
	if sh.recentsRenameSaving.Peek() {
		return
	}
	sh.recentsRenameOpen.Set(false)
	sh.recentsRenameErr.Set("")
	sh.recentsRenameDraft.Set("")
	sh.recentsRenameItem = recent.Item{}
}

// confirmRecentsRename saves the Rename dialog's text: an empty or unchanged
// title closes the dialog without a write, as LobeHub's RenameModal does.
// Otherwise the owning entity is renamed in the background; while the save
// runs the buttons and field are disabled, on success the dialog closes and
// an open conversation tab's title follows, and a failure keeps the dialog
// open with its error line.
func (sh *Shell) confirmRecentsRename() {
	if sh.recentsRenameOpen == nil || sh.recentsRenameSaving == nil || sh.recents == nil {
		return
	}
	if !sh.recentsRenameOpen.Peek() || sh.recentsRenameSaving.Peek() {
		return
	}
	title := strings.TrimSpace(sh.recentsRenameDraft.Peek())
	item := sh.recentsRenameItem
	if title == "" || title == item.Title {
		sh.cancelRecentsRename()
		return
	}
	c := sh.recentsCtx
	if c == nil {
		return
	}
	sh.recentsRenameErr.Set("")
	sh.recentsRenameSaving.Set(true)
	go func() {
		err := sh.recents.Rename(item, title)
		c.Post(func() { sh.finishRecentsRename(item, title, err) })
	}()
}

// finishRecentsRename ends a rename on the main thread: the saving state
// clears; a failure shows the error line and keeps the dialog open for a
// retry, a success closes the dialog and renames the conversation's open
// tab when it has one. An answer that lands after the dialog went away is
// dropped.
func (sh *Shell) finishRecentsRename(item recent.Item, title string, err error) {
	if sh.recentsRenameSaving == nil || !sh.recentsRenameSaving.Peek() {
		return
	}
	sh.recentsRenameSaving.Set(false)
	if err != nil {
		if sh.recentsRenameErr != nil {
			sh.recentsRenameErr.Set(err.Error())
		}
		return
	}
	if sh.recentsRenameOpen != nil {
		sh.recentsRenameOpen.Set(false)
	}
	if sh.recentsRenameErr != nil {
		sh.recentsRenameErr.Set("")
	}
	if sh.recentsRenameDraft != nil {
		sh.recentsRenameDraft.Set("")
	}
	sh.recentsRenameItem = recent.Item{}
	if item.Type == recent.Topic {
		sh.renameChatTab(item.Id, title)
	}
}

// startRecentsDelete starts a row's Delete: for a page the confirmation
// opens at once; for a topic the server is first asked whether the topic
// holds uploaded files (topic.hasTopicFiles, waiting at most 500 ms and
// assuming files on failure, as LobeHub does) so the dialog shows its "also
// delete files" checkbox only then. The checkbox starts checked.
func (sh *Shell) startRecentsDelete(item recent.Item) {
	if sh.recentsDeleteOpen == nil || sh.recents == nil {
		return
	}
	if sh.recentsDeleteSaving != nil && sh.recentsDeleteSaving.Peek() {
		return
	}
	if sh.recentsDeleteSaving != nil {
		sh.recentsDeleteSaving.Set(false)
	}
	sh.recentsDeleteErr.Set("")
	sh.recentsDeleteRemoveFiles.Set(true)
	sh.recentsDeleteItem = item
	sh.recentsDeleteSeq++
	seq := sh.recentsDeleteSeq
	if item.Type != recent.Topic {
		sh.recentsDeleteHasFiles.Set(false)
		sh.recentsDeleteOpen.Set(true)
		return
	}
	c := sh.recentsCtx
	if c == nil {
		return
	}
	sh.recentsDeleteHasFiles.Set(true)
	go func() {
		type check struct {
			hasFiles bool
			err      error
		}
		done := make(chan check, 1)
		go func() {
			hasFiles, err := sh.recents.HasTopicFiles(item.Id)
			done <- check{hasFiles: hasFiles, err: err}
		}()
		select {
		case res := <-done:
			hasFiles := res.hasFiles
			if res.err != nil {
				hasFiles = true
			}
			c.Post(func() { sh.finishRecentsDeleteCheck(seq, hasFiles) })
		case <-time.After(recentsCheckTimeout):
			c.Post(func() { sh.finishRecentsDeleteCheck(seq, true) })
		}
	}()
}

// finishRecentsDeleteCheck opens the Delete confirmation with the topic's
// files check answer, unless a newer delete action or a sign-out
// superseded it.
func (sh *Shell) finishRecentsDeleteCheck(seq int, hasFiles bool) {
	if seq != sh.recentsDeleteSeq || sh.recentsDeleteOpen == nil {
		return
	}
	if sh.recentsDeleteHasFiles != nil {
		sh.recentsDeleteHasFiles.Set(hasFiles)
	}
	sh.recentsDeleteOpen.Set(true)
}

// cancelRecentsDelete closes the Delete confirmation without deleting:
// Cancel, Escape or a press outside the panel.
func (sh *Shell) cancelRecentsDelete() {
	if sh.recentsDeleteOpen == nil || sh.recentsDeleteSaving == nil {
		return
	}
	if sh.recentsDeleteSaving.Peek() {
		return
	}
	sh.recentsDeleteOpen.Set(false)
	sh.recentsDeleteErr.Set("")
	sh.recentsDeleteHasFiles.Set(false)
	sh.recentsDeleteItem = recent.Item{}
}

// confirmRecentsDelete deletes the row's topic (topic.removeTopic with the
// checkbox's removeFiles) or page (document.deleteDocument) in the
// background. While the request runs the buttons are disabled; on success
// the dialog closes and the recent lists reload, and a failure keeps the
// dialog open with its error line.
func (sh *Shell) confirmRecentsDelete() {
	if sh.recentsDeleteOpen == nil || sh.recentsDeleteSaving == nil || sh.recents == nil {
		return
	}
	if !sh.recentsDeleteOpen.Peek() || sh.recentsDeleteSaving.Peek() {
		return
	}
	item := sh.recentsDeleteItem
	removeFiles := sh.recentsDeleteRemoveFiles.Peek()
	c := sh.recentsCtx
	if c == nil {
		return
	}
	sh.recentsDeleteErr.Set("")
	sh.recentsDeleteSaving.Set(true)
	go func() {
		err := sh.recents.Delete(item, removeFiles)
		c.Post(func() { sh.finishRecentsDelete(item, err) })
	}()
}

// finishRecentsDelete ends a delete on the main thread: the saving state
// clears; a failure shows the error line and keeps the dialog open, a
// success closes the dialog and revalidates the recent lists (and the Docs
// lists when the deleted row was a page and they were loaded).
func (sh *Shell) finishRecentsDelete(item recent.Item, err error) {
	if sh.recentsDeleteSaving == nil || !sh.recentsDeleteSaving.Peek() {
		return
	}
	sh.recentsDeleteSaving.Set(false)
	if err != nil {
		if sh.recentsDeleteErr != nil {
			sh.recentsDeleteErr.Set(err.Error())
		}
		return
	}
	if sh.recentsDeleteOpen != nil {
		sh.recentsDeleteOpen.Set(false)
	}
	if sh.recentsDeleteErr != nil {
		sh.recentsDeleteErr.Set("")
	}
	if sh.recentsDeleteHasFiles != nil {
		sh.recentsDeleteHasFiles.Set(false)
	}
	if sh.recentsDeleteRemoveFiles != nil {
		sh.recentsDeleteRemoveFiles.Set(true)
	}
	sh.recentsDeleteItem = recent.Item{}
	sh.refreshRecents()
	if item.Type == recent.Document && sh.docsLoaded {
		sh.reloadDocs()
	}
}
