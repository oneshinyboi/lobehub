package shell

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/files"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// plusActionLabel is the composer's Plus button's accessible name: LobeHub's
// Plus action title (chat:plus.contextTooltip).
const plusActionLabel = "Add files, tools, and more context…"

// uploadActionLabel is the Plus menu's upload item: LobeHub's upload label
// (chat:upload.action.fileOrImageUpload).
const uploadActionLabel = "Upload file or image"

// uploadInFlightText is what an upload's chip shows beside the file's name
// while the upload runs.
const uploadInFlightText = "Uploading…"

var (
	// plusIcon is Lucide's plus icon, the glyph of the composer's Plus button.
	plusIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="M12 5v14"/></svg>`))
	// fileUpIcon is Lucide's file-up icon, the glyph of the Plus menu's
	// Upload file or image item.
	fileUpIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M12 12v6"/><path d="m15 15-3-3-3 3"/></svg>`))
	// uploadRemoveIcon is Lucide's x icon, the glyph of an uploaded chip's
	// Remove button.
	uploadRemoveIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`))
	// chatUploadRow is the row of the open conversation's upload chips above
	// the Message field.
	chatUploadRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(6),
		s.Wrap(true),
		s.Align(s.Center),
	)
	// chatUploadChip is one upload's chip: the file's name, then its
	// "Uploading…" state or its Remove button.
	chatUploadChip = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(6),
		s.Align(s.Center),
		s.Padding(2, 8),
		s.Radius(999),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
	)
	// chatUploadName is an upload chip's file name.
	chatUploadName = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	// chatUploadStatus is an upload chip's "Uploading…" text.
	chatUploadStatus = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
	)
	// chatPlusMenu is the Plus menu panel: a dropdown as wide as LobeHub's
	// Plus menu, one item per row. It opens beside the Plus button and,
	// as the composer sits at the window's bottom edge, the taller menu
	// goes above it, where there is room, as LobeHub's Plus dropdown does.
	chatPlusMenu = s.Of(
		s.MinWidth(196),
		s.Padding(2),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	// chatPlusItem is the Plus menu's item: a full-width row with the
	// item's icon and label.
	chatPlusItem = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(8),
		s.Align(s.Center),
		s.Padding(2, 8),
		s.Radius(6),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// chatMessageFiles is the column of attachment names under a sent user
	// message's text.
	chatMessageFiles = s.Of(
		s.Gap(2),
		s.Align(s.End),
	)
	// chatMessageFilesStart is the column of attachment names under an
	// assistant message's text: the same lines, aligned with the answer's
	// text.
	chatMessageFilesStart = s.Of(
		s.Gap(2),
		s.Align(s.Start),
	)
	// chatMessageFile is one attachment's name under a message's text.
	chatMessageFile = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.SingleLine(true),
	)
)

// chatUpload is one file chosen in a conversation's composer: its number,
// its name, whether the upload finished and the id the server gave it.
type chatUpload struct {
	// seq numbers the upload in the shell, unique among all uploads: the
	// chip and its Remove button are keyed with it.
	seq int
	// name is the file's name: the chosen file's name while the upload
	// runs and the uploaded file's name once the server answered.
	name string
	// done reports whether the upload finished; until then the chip shows
	// the name with "Uploading…" and no Remove button.
	done bool
	// fileId is the uploaded file's id on the server: the files array of
	// the message the file is sent with carries it.
	fileId string
}

// chatFile is one uploaded file attached to a sent user message: its id on
// the server, saved in the message's files array, and its name, shown under
// the message's text.
type chatFile struct {
	id   string
	name string
}

// uploadError is a failed upload. Status is the HTTP status when the server
// answered; Code and Message are what its REST error envelope said; Cause is
// the failure that got no answer, when there was one.
type uploadError struct {
	Status  int
	Code    string
	Message string
	Cause   error
}

// Error says what failed: the HTTP status, the REST error's code and
// message, and the transport failure when there was no answer.
func (e *uploadError) Error() string {
	var parts []string
	if e.Status != 0 {
		status := fmt.Sprintf("HTTP %d", e.Status)
		if text := http.StatusText(e.Status); text != "" {
			status += " " + text
		}
		parts = append(parts, status)
	}
	if e.Code != "" {
		parts = append(parts, e.Code)
	}
	if e.Message != "" {
		parts = append(parts, e.Message)
	}
	if e.Cause != nil {
		parts = append(parts, e.Cause.Error())
	}
	if len(parts) == 0 {
		return "the upload failed"
	}
	return strings.Join(parts, ": ")
}

// Unwrap makes errors.Is and errors.As see the transport failure.
func (e *uploadError) Unwrap() error { return e.Cause }

// uploadedFile is what a successful upload answers: the uploaded file's id,
// name and type.
type uploadedFile struct {
	Id       string
	Name     string
	Size     int
	Url      string
	FileType string
}

// initChatUpload sets up the composer's upload state: no conversation holds
// uploads, the open upload list is empty, no upload error line shows and the
// Plus menu is closed.
func (sh *Shell) initChatUpload() {
	sh.chatUploads = map[string][]chatUpload{}
	sh.chatUploadList = ui.NewSignalFunc[[]chatUpload](nil, slices.Equal[[]chatUpload])
	sh.chatUploadSeq = 0
	sh.chatUploadGen = 0
	sh.chatUploadErr = ui.NewSignal("")
	sh.chatPlusOpen = ui.NewSignal(false)
	sh.uploadHTTP = &http.Client{}
}

// chatUploadsOf returns the conversation key's uploads in memory.
func (sh *Shell) chatUploadsOf(key string) []chatUpload {
	if key == "" || sh.chatUploads == nil {
		return nil
	}
	return sh.chatUploads[key]
}

// setChatUploads replaces the conversation key's uploads in memory; while
// the conversation is the open one the composer's chips follow.
func (sh *Shell) setChatUploads(key string, list []chatUpload) {
	if key == "" || sh.chatUploads == nil {
		return
	}
	var stored []chatUpload
	if len(list) > 0 {
		stored = append([]chatUpload(nil), list...)
		sh.chatUploads[key] = stored
	} else {
		delete(sh.chatUploads, key)
	}
	if sh.chatUploadList == nil || key != sh.currentDraftKey() {
		return
	}
	if len(stored) == 0 {
		sh.chatUploadList.Set(nil)
		return
	}
	sh.chatUploadList.Set(append([]chatUpload(nil), stored...))
}

// restoreChatUploads shows the conversation (agentId, topicId)'s uploads in
// the composer and drops the upload error line of the conversation being
// left: switching conversations keeps each conversation's own files.
func (sh *Shell) restoreChatUploads(agentId, topicId string) {
	if sh.chatUploadList == nil {
		return
	}
	list := sh.chatUploads[draftKey(agentId, topicId)]
	if len(list) == 0 {
		sh.chatUploadList.Set(nil)
	} else {
		sh.chatUploadList.Set(append([]chatUpload(nil), list...))
	}
	if sh.chatUploadErr != nil {
		sh.chatUploadErr.Set("")
	}
}

// clearChatUploads drops the conversation key's uploads: sending the
// conversation, clearing it and deleting it clear its files. An upload of
// the conversation still in flight is dropped when it answers.
func (sh *Shell) clearChatUploads(key string) { sh.setChatUploads(key, nil) }

// resetChatUploads drops every conversation's uploads, the open upload
// list, the upload error line and the Plus menu: signing out drops the
// composer uploads, which live in memory only. Uploads in flight answer into
// nothing.
func (sh *Shell) resetChatUploads() {
	sh.chatUploadGen++
	if sh.chatUploads != nil {
		sh.chatUploads = map[string][]chatUpload{}
	}
	if sh.chatUploadList != nil {
		sh.chatUploadList.Set(nil)
	}
	if sh.chatUploadErr != nil {
		sh.chatUploadErr.Set("")
	}
	if sh.chatPlusOpen != nil {
		sh.chatPlusOpen.Set(false)
	}
}

// chatFilesOf returns the completed uploads' files, in order: the files a
// sent user message carries.
func chatFilesOf(list []chatUpload) []chatFile {
	var out []chatFile
	for _, u := range list {
		if u.done && strings.TrimSpace(u.fileId) != "" {
			out = append(out, chatFile{id: u.fileId, name: u.name})
		}
	}
	return out
}

// chatPlusButton is the composer action row's Plus button, at the row's left
// end: an icon button named "Add files, tools, and more context…" with key
// chat-plus, disabled while the composer is disabled. Clicking it opens the
// Plus menu (key chat-plus-menu) beside the button: a dropdown whose Upload
// file or image item (key chat-plus-upload) picks files for the open
// conversation and, after a divider, whose Goal item (key chat-plus-goal) puts
// the goal marker at the head of the message.
func (sh *Shell) chatPlusButton() {
	btn := ui.ButtonBase().
		Key("chat-plus").
		Label(plusActionLabel).
		Style(chatIconButton).
		OnClick(sh.toggleChatPlusMenu)
	btn.Children(func() {
		ui.Icon(plusIcon).Style(s.Width(14), s.Height(14))
	})
	btn.Disabled(func() bool { return sh.chatComposerDisabled() })
	ui.Popover(btn, sh.chatPlusOpen, func(panel ui.Element) {
		panel.Key("chat-plus-menu")
		panel.Style(chatPlusMenu)
		sh.chatPlusMenuItems()
	}, ui.Placement{Side: ui.SideBottom, Offset: 2})
}

// toggleChatPlusMenu opens or closes the Plus menu: the Plus button's click.
// It does nothing while the composer is disabled — the Plus button is
// disabled then.
func (sh *Shell) toggleChatPlusMenu() {
	if sh.chatPlusOpen == nil {
		return
	}
	if sh.chatPlusOpen.Peek() {
		sh.chatPlusOpen.Set(false)
		return
	}
	if sh.chatComposerDisabledPeek() {
		return
	}
	sh.chatPlusOpen.Set(true)
}

// chatPlusMenuItems builds the Plus menu's items: the attachments group — the
// upload item, its FileUp icon and its "Upload file or image" label — then,
// after a divider, the goal group, then after another divider the Formatting
// tool switch. Choosing Upload file or image closes the menu and opens the
// file picker; choosing Goal closes it and puts "/goal " at the head of the
// message; toggling Formatting tool closes it and turns the formatting
// toolbar on or off.
func (sh *Shell) chatPlusMenuItems() {
	item := ui.ButtonBase().
		Key("chat-plus-upload").
		Label(uploadActionLabel).
		Style(chatPlusItem).
		OnClick(sh.pickUploadFiles)
	item.Children(func() {
		ui.Icon(fileUpIcon).Style(s.Width(14), s.Height(14))
		ui.Text(uploadActionLabel)
	})
	sh.chatPlusGoalItem()
	sh.chatPlusTypoItem()
}

// pickUploadFiles is the Plus menu's Upload file or image item: it closes
// the menu and opens the system file picker for several files off the UI
// thread; the files the user chose join the conversation's uploads when the
// picker answers, and dismissing the picker changes nothing.
func (sh *Shell) pickUploadFiles() {
	if sh.chatPlusOpen != nil {
		sh.chatPlusOpen.Set(false)
	}
	if sh.chatComposerDisabledPeek() {
		return
	}
	if sh.chatOpen == nil || !sh.chatOpen.Peek() || sh.chatCtx == nil {
		return
	}
	key := sh.currentDraftKey()
	if key == "" {
		return
	}
	gen := sh.chatUploadGen
	c := sh.chatCtx
	pick := sh.pickFiles
	go func() {
		paths, err := chooseUploadPaths(pick)
		c.Post(func() { sh.beginUploads(key, gen, paths, err) })
	}()
}

// chooseUploadPaths asks for the files to upload: the system file picker
// (mygo.Dialog.Open, several files at once), or pick when a test supplied
// one.
func chooseUploadPaths(pick func() ([]string, error)) ([]string, error) {
	if pick != nil {
		return pick()
	}
	return mygo.Dialog.Open(uploadDialogOptions())
}

// uploadDialogOptions are the system file picker's options for the upload
// item: several files at once, titled with the item's label.
func uploadDialogOptions() mygo.OpenDialogOptions {
	return mygo.OpenDialogOptions{
		Title:    uploadActionLabel,
		Multiple: true,
	}
}

// beginUploads starts the uploads of the files the picker answered with for
// the conversation key they were chosen in: dismissing the picker (no
// paths) changes nothing, and an answer for a chat that closed meanwhile is
// dropped. Each file adds a chip to its conversation while it uploads.
func (sh *Shell) beginUploads(key string, gen int, paths []string, err error) {
	if sh.chatUploadErr == nil {
		return
	}
	if gen != sh.chatUploadGen || sh.chatOpen == nil || !sh.chatOpen.Peek() {
		return
	}
	if err != nil {
		sh.chatUploadErr.Set("Could not choose files: " + err.Error())
		return
	}
	if len(paths) == 0 {
		return
	}
	sh.chatUploadErr.Set("")
	for _, path := range paths {
		sh.startUpload(key, path)
	}
}

// startUpload adds path as an upload of the conversation key and uploads
// the file in the background: the chip shows the file's name with
// "Uploading…" until the server answers, then the uploaded file's name and
// its Remove button, or the chip leaves and the chat's upload error line
// names the failure.
func (sh *Shell) startUpload(key, path string) {
	sh.chatUploadSeq++
	u := chatUpload{seq: sh.chatUploadSeq, name: filepath.Base(path)}
	list := append(append([]chatUpload(nil), sh.chatUploadsOf(key)...), u)
	sh.setChatUploads(key, list)
	c := sh.chatCtx
	if c == nil {
		return
	}
	go func() {
		uploaded, err := sh.uploadPickedFile(path)
		c.Post(func() { sh.finishUpload(key, u.seq, uploaded, err) })
	}()
}

// uploadPickedFile reads the chosen file and uploads it to the server under
// its file name.
func (sh *Shell) uploadPickedFile(path string) (uploadedFile, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return uploadedFile{}, &uploadError{Cause: err}
	}
	return sh.uploadFile(context.Background(), filepath.Base(path), content)
}

// finishUpload ends an upload on the main thread: a successful upload's chip
// shows the uploaded file's name with its Remove button and carries the
// server's file id; a failed upload's chip leaves, the chat's upload error
// line names the failure and the other uploads stay. An answer for an
// upload that left meanwhile — its conversation was sent, cleared or closed
// — is dropped.
func (sh *Shell) finishUpload(key string, seq int, uploaded uploadedFile, err error) {
	list := sh.chatUploadsOf(key)
	at := -1
	for i, u := range list {
		if u.seq == seq {
			at = i
			break
		}
	}
	if at < 0 {
		return
	}
	name := list[at].name
	if err != nil {
		out := make([]chatUpload, 0, len(list)-1)
		out = append(out, list[:at]...)
		out = append(out, list[at+1:]...)
		sh.setChatUploads(key, out)
		if sh.chatUploadErr != nil && key == sh.currentDraftKey() {
			sh.chatUploadErr.Set("Could not upload " + name + ": " + err.Error())
		}
		return
	}
	next := append([]chatUpload(nil), list...)
	if strings.TrimSpace(uploaded.Name) != "" {
		next[at].name = uploaded.Name
	}
	next[at].done = true
	next[at].fileId = uploaded.Id
	sh.setChatUploads(key, next)
}

// removeChatUpload drops the open conversation's upload seq: its chip's
// Remove button. An upload of it still in flight is dropped when it
// answers.
func (sh *Shell) removeChatUpload(seq int) {
	key := sh.currentDraftKey()
	list := sh.chatUploadsOf(key)
	out := make([]chatUpload, 0, len(list))
	for _, u := range list {
		if u.seq != seq {
			out = append(out, u)
		}
	}
	sh.setChatUploads(key, out)
}

// chatUploadChips shows the open conversation's uploads as a chip each,
// above the Message field: an upload in flight shows the file's name with
// "Uploading…", and an uploaded file shows the uploaded file's name with
// its Remove button (key chat-upload-remove-<n>, named "Remove <name>").
// With no uploads chosen nothing shows.
func (sh *Shell) chatUploadChips() {
	if sh.chatUploadList == nil {
		return
	}
	ui.Show(func() bool { return len(sh.chatUploadList.Get()) > 0 }, func() {
		ui.Row().Style(chatUploadRow).Role(ui.RoleList).Label("Uploads").Children(func() {
			ui.For(func() []chatUpload { return sh.chatUploadList.Get() },
				func(u chatUpload) int { return u.seq },
				func(u chatUpload) {
					ui.Row().Style(chatUploadChip).Key("chat-upload-" + strconv.Itoa(u.seq)).Children(func() {
						ui.Text(u.name).Style(chatUploadName)
						if !u.done {
							ui.Text(uploadInFlightText).Style(chatUploadStatus)
							return
						}
						ui.ButtonBase().
							Key("chat-upload-remove-" + strconv.Itoa(u.seq)).
							Label("Remove " + u.name).
							Style(chatIconButton).
							OnClick(func() { sh.removeChatUpload(u.seq) }).
							Children(func() {
								ui.Icon(uploadRemoveIcon).Style(s.Width(12), s.Height(12))
							})
					})
				})
		})
	})
}

// chatUploadErrorLine shows the chat's upload error line when an upload
// failed: the failure's message, naming the file it was for.
func (sh *Shell) chatUploadErrorLine() {
	if sh.chatUploadErr == nil {
		return
	}
	ui.Show(func() bool { return sh.chatUploadErr.Get() != "" }, func() {
		ui.Text(func() string { return sh.chatUploadErr.Get() }).Key("chat-upload-error").Style(alertText)
	})
}

// uploadFile uploads the file name with content to the server's POST
// /api/v1/files through the generated files client, as multipart form data
// with the file in the "file" part. The request carries the auth service's
// access token; a 401 answer refreshes it once through the auth service and
// retries the request.
func (sh *Shell) uploadFile(ctx context.Context, name string, content []byte) (uploadedFile, error) {
	if sh.authSvc == nil {
		return uploadedFile{}, auth.ErrSignedOut
	}
	uploaded, err := sh.uploadFileAttempt(ctx, name, content)
	var uploadErr *uploadError
	if err != nil && errors.As(err, &uploadErr) &&
		uploadErr.Status == http.StatusUnauthorized && ctx.Err() == nil {
		if rerr := sh.authSvc.Refresh(ctx); rerr != nil {
			return uploadedFile{}, rerr
		}
		uploaded, err = sh.uploadFileAttempt(ctx, name, content)
	}
	return uploaded, err
}

// uploadFileAttempt gets a currently valid access token, builds the
// multipart body for the file and requests POST /api/v1/files with the
// generated files client (FilesCreate), reading the uploaded file from the
// REST envelope's data.file.
func (sh *Shell) uploadFileAttempt(ctx context.Context, name string, content []byte) (uploadedFile, error) {
	token, err := sh.authSvc.AccessToken(ctx)
	if err != nil {
		return uploadedFile{}, err
	}
	bearer := func(_ context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Bearer "+token)
		return nil
	}
	client, err := files.NewClientWithResponses(
		sh.authSvc.ServerURL(),
		files.WithHTTPClient(sh.uploadHTTPClient()),
		files.WithRequestEditorFn(bearer),
	)
	if err != nil {
		return uploadedFile{}, &uploadError{Cause: err}
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", name)
	if err != nil {
		return uploadedFile{}, &uploadError{Cause: err}
	}
	if _, err := part.Write(content); err != nil {
		return uploadedFile{}, &uploadError{Cause: err}
	}
	if err := form.Close(); err != nil {
		return uploadedFile{}, &uploadError{Cause: err}
	}
	resp, err := client.FilesCreateWithBodyWithResponse(ctx, nil, form.FormDataContentType(), &body)
	if err != nil {
		return uploadedFile{}, &uploadError{Cause: err}
	}
	if resp.StatusCode() == http.StatusOK && resp.JSON200 != nil {
		if !bool(resp.JSON200.Success) {
			message := ""
			if resp.JSON200.Message != nil {
				message = strings.TrimSpace(*resp.JSON200.Message)
			}
			return uploadedFile{}, &uploadError{
				Status:  resp.StatusCode(),
				Message: firstNonEmptyText(message, "the server rejected the upload"),
			}
		}
		file := resp.JSON200.Data.File
		return uploadedFile{
			Id:       file.Id,
			Name:     file.Name,
			Size:     file.Size,
			Url:      file.Url,
			FileType: file.FileType,
		}, nil
	}
	if resp.StatusCode() == http.StatusOK {
		return uploadedFile{}, &uploadError{Status: http.StatusOK, Message: "the server sent no file"}
	}
	return uploadedFile{}, uploadResponseError(resp)
}

// uploadHTTPClient returns the HTTP client uploads go through.
func (sh *Shell) uploadHTTPClient() *http.Client {
	if sh.uploadHTTP != nil {
		return sh.uploadHTTP
	}
	return http.DefaultClient
}

// uploadResponseError builds the error for a non-200 answer of the files
// route: the HTTP status, the REST error envelope's code and message, or a
// short excerpt of a body that is not the expected envelope.
func uploadResponseError(resp *files.FilesCreateResponse) *uploadError {
	e := &uploadError{Status: resp.StatusCode()}
	if apiErr := uploadAPIError(resp); apiErr != nil {
		e.Code = strings.TrimSpace(string(apiErr.Code))
		e.Message = firstNonEmptyText(apiErr.Message, apiErr.Error)
	}
	if e.Message == "" {
		var envelope struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Error   string `json:"error"`
		}
		if json.Unmarshal(resp.Body, &envelope) == nil {
			if e.Code == "" {
				e.Code = strings.TrimSpace(envelope.Code)
			}
			e.Message = firstNonEmptyText(envelope.Message, envelope.Error)
		}
	}
	if e.Message == "" {
		if text := uploadBodyExcerpt(resp.Body); text != "" {
			e.Message = text
		}
	}
	return e
}

// uploadAPIError returns the REST error envelope the generated client parsed
// for resp's status, or nil for a status it does not declare or a body it
// could not read.
func uploadAPIError(resp *files.FilesCreateResponse) *files.ApiError {
	switch resp.StatusCode() {
	case http.StatusBadRequest:
		return resp.JSON400
	case http.StatusUnauthorized:
		return resp.JSON401
	case http.StatusForbidden:
		return resp.JSON403
	case http.StatusTooManyRequests:
		return resp.JSON429
	case http.StatusInternalServerError:
		return resp.JSON500
	}
	return nil
}

// firstNonEmptyText returns the first of values whose trimmed text is not
// empty.
func firstNonEmptyText(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// uploadBodyExcerpt returns a short trimmed excerpt of a response body that
// is not the expected REST envelope, "" when it has no text.
func uploadBodyExcerpt(body []byte) string {
	text := strings.TrimSpace(string(body))
	if len(text) > 200 {
		text = text[:200]
	}
	return text
}
