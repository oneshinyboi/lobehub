package shell

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/users"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/trpc"
)

// profileTimeout is how long a profile request (the read, a save or the
// change-email request) may take before it fails.
const profileTimeout = 30 * time.Second

// usernamePattern and emailPattern are the rules LobeHub's Profile page
// checks a username and a new email address against: a username is letters,
// digits and underscores, 1 to 64 characters; an email address has one @ and
// a dotted domain.
var (
	usernamePattern = regexp.MustCompile(`^\w+$`)
	emailPattern    = regexp.MustCompile(`^[^\s@]+@[^\s@.]+(\.[^\s@.]+)+$`)
)

// errUsernameTaken is what PATCH /api/v1/users/me/profile answers when
// another user already holds the username: HTTP 409.
var errUsernameTaken = errors.New("username already taken")

// userProfile is the signed-in user's profile as the Profile page shows it:
// the fields GET /api/v1/users/me answers with (a missing value is "").
type userProfile struct {
	id       string
	avatar   string
	fullName string
	username string
	email    string
}

// profileDisplayName returns the name the shell names the user by: their
// full name, else their username, else their email, "" when they have none.
func profileDisplayName(p userProfile) string {
	for _, v := range []string{p.fullName, p.username, p.email} {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// profileSidebarName returns the name the settings sidebar's Profile row
// shows: the user's full name, else their username (LobeHub's nickName),
// "" when they have neither.
func profileSidebarName(p userProfile) string {
	for _, v := range []string{p.fullName, p.username} {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

// profileAvatarURL returns the URL the user's avatar picture loads from: an
// absolute http(s) URL as it is, or a server-served path (/webapi/...) under
// the signed-in server, as LobeHub's desktop app resolves its avatar; "" for
// no avatar.
func profileAvatarURL(avatar, serverURL string) string {
	avatar = strings.TrimSpace(avatar)
	switch {
	case avatar == "":
		return ""
	case strings.HasPrefix(avatar, "http://"), strings.HasPrefix(avatar, "https://"):
		return avatar
	case strings.HasPrefix(avatar, "/"):
		return strings.TrimRight(serverURL, "/") + avatar
	default:
		return ""
	}
}

// loadUserProfile re-reads the signed-in user's profile — GET
// /api/v1/users/me — in the background. Signing in loads it for the Home
// greeting and the settings sidebar's Profile row, and opening Settings
// loads it again for the Profile page. A load already running is not
// started twice, and an answer that arrives after the sign-in state moved
// on (signing out, or signing in again) is dropped.
func (sh *Shell) loadUserProfile() {
	if sh.authSvc == nil || sh.profileCtx == nil || sh.phase == nil || sh.userName == nil {
		return
	}
	if sh.phase.Peek() != auth.SignedIn || sh.profileLoading {
		return
	}
	sh.profileLoading = true
	sh.profileSeq++
	seq := sh.profileSeq
	c := sh.profileCtx
	svc := sh.authSvc
	go func() {
		p, err := fetchProfile(svc)
		c.Post(func() {
			if seq != sh.profileSeq {
				return
			}
			sh.profileLoading = false
			if err != nil {
				sh.profileError.Set("Could not load your profile.")
				return
			}
			sh.profileError.Set("")
			sh.applyProfile(p)
		})
	}()
}

// loadInterests reads the signed-in user's interests from the user state
// (user.getUserState — the REST profile carries none), in the background, as
// opening Settings does. An answer that arrives after the sign-in state
// moved on is dropped.
func (sh *Shell) loadInterests() {
	if sh.authSvc == nil || sh.profileCtx == nil || sh.phase == nil {
		return
	}
	if sh.phase.Peek() != auth.SignedIn {
		return
	}
	sh.interestsSeq++
	seq := sh.interestsSeq
	c := sh.profileCtx
	svc := sh.authSvc
	go func() {
		interests, err := fetchInterests(svc)
		c.Post(func() {
			if seq != sh.interestsSeq {
				return
			}
			if err == nil {
				sh.profileInterests.Set(normalizeInterests(interests))
			}
		})
	}()
}

// applyProfile publishes the loaded profile to the shell: the Profile page's
// rows, the settings sidebar's Profile row, and the name the Home greeting
// and message headers show. The fields of a save in flight are left alone.
func (sh *Shell) applyProfile(p userProfile) {
	if sh.profile != nil {
		sh.profile.Set(p)
	}
	if sh.profileNameDraft != nil && !sh.profileFullNameSaving.Peek() {
		sh.profileNameDraft.Set(p.fullName)
	}
	if sh.profileUsernameDraft != nil && !sh.profileUsernameSaving.Peek() {
		sh.profileUsernameDraft.Set(p.username)
	}
	if sh.userName != nil {
		sh.userName.Set(profileDisplayName(p))
	}
}

// applyProfileAnswer publishes the profile a save answered with: the profile
// fields become the server's, and the fields show them. The interests stay —
// a profile answer carries none.
func (sh *Shell) applyProfileAnswer(p userProfile) {
	if sh.profile == nil {
		return
	}
	cur := sh.profile.Peek()
	if p.id == "" {
		p.id = cur.id
	}
	sh.profile.Set(p)
	if sh.profileNameDraft != nil && !sh.profileFullNameSaving.Peek() {
		sh.profileNameDraft.Set(p.fullName)
	}
	if sh.profileUsernameDraft != nil && !sh.profileUsernameSaving.Peek() {
		sh.profileUsernameDraft.Set(p.username)
	}
	if sh.userName != nil {
		sh.userName.Set(profileDisplayName(p))
	}
}

// clearUserProfile forgets the signed-in user's profile — signing out — and
// drops the answers still on their way.
func (sh *Shell) clearUserProfile() {
	sh.profileSeq++
	sh.profileLoading = false
	sh.interestsSeq++
	sh.profileInterestsSeq++
	if sh.userName != nil {
		sh.userName.Set("")
	}
	setIf(sh.profile, userProfile{})
	setIf(sh.profileError, "")
	setIf(sh.profileNameDraft, "")
	setIf(sh.profileFullNameSaving, false)
	setIf(sh.profileFullNameErr, "")
	setIf(sh.profileUsernameDraft, "")
	setIf(sh.profileUsernameSaving, false)
	setIf(sh.profileUsernameErr, "")
	if sh.profileInterests != nil {
		sh.profileInterests.Set(nil)
	}
	setIf(sh.profileInterestsErr, "")
	setIf(sh.profileInterestDraft, "")
	setIf(sh.profileInterestInput, false)
	setIf(sh.profileEmailEditing, false)
	setIf(sh.profileEmailDraft, "")
	setIf(sh.profileEmailSaving, false)
	setIf(sh.profileEmailErr, "")
	setIf(sh.profileEmailNotice, "")
}

// setIf writes v to sig when the shell has the signal.
func setIf[T any](sig *ui.Signal[T], v T) {
	if sig != nil {
		sig.Set(v)
	}
}

// saveFullName saves the Fullname field: Enter in the field, or leaving it.
// An empty text or the stored full name sends nothing; otherwise the field
// is disabled while PATCH /api/v1/users/me/profile {fullName} runs, and the
// answer's profile replaces the shell's. A failed save says so under the
// field.
func (sh *Shell) saveFullName() {
	if sh.authSvc == nil || sh.profile == nil || sh.profileFullNameSaving == nil || sh.profileCtx == nil {
		return
	}
	if sh.profileFullNameSaving.Peek() {
		return
	}
	value := strings.TrimSpace(sh.profileNameDraft.Peek())
	if value == "" || value == sh.profile.Peek().fullName {
		return
	}
	sh.profileFullNameSaving.Set(true)
	sh.profileFullNameErr.Set("")
	seq := sh.profileSeq
	c := sh.profileCtx
	svc := sh.authSvc
	body := users.UsersUpdateProfileJSONBody{FullName: &value}
	go func() {
		p, err := patchProfile(svc, body)
		c.Post(func() {
			sh.profileFullNameSaving.Set(false)
			if seq != sh.profileSeq {
				return
			}
			if err != nil {
				sh.profileFullNameErr.Set(profileSaveFailed)
				return
			}
			sh.applyProfileAnswer(p)
		})
	}()
}

// saveUsername saves the Username field: Enter in the field, or leaving it.
// The value is validated as LobeHub validates it first — required, at most
// 64 characters, letters, digits and underscores — and a valid change runs
// PATCH /api/v1/users/me/profile {username}, the field disabled until it
// answers. A username another user holds says "Username is already taken".
func (sh *Shell) saveUsername() {
	if sh.authSvc == nil || sh.profile == nil || sh.profileUsernameSaving == nil || sh.profileCtx == nil {
		return
	}
	if sh.profileUsernameSaving.Peek() {
		return
	}
	value := strings.TrimSpace(sh.profileUsernameDraft.Peek())
	if value == sh.profile.Peek().username {
		return
	}
	if msg := validateUsername(value); msg != "" {
		sh.profileUsernameErr.Set(msg)
		return
	}
	sh.profileUsernameSaving.Set(true)
	sh.profileUsernameErr.Set("")
	seq := sh.profileSeq
	c := sh.profileCtx
	svc := sh.authSvc
	body := users.UsersUpdateProfileJSONBody{Username: &value}
	go func() {
		p, err := patchProfile(svc, body)
		c.Post(func() {
			sh.profileUsernameSaving.Set(false)
			if seq != sh.profileSeq {
				return
			}
			switch {
			case errors.Is(err, errUsernameTaken):
				sh.profileUsernameErr.Set(profileUsernameDuplicate)
			case err != nil:
				sh.profileUsernameErr.Set(profileUsernameFailed)
			default:
				sh.applyProfileAnswer(p)
			}
		})
	}()
}

// saveInterests saves the user's interests with the user.updateInterests
// mutation LobeHub's Interests row calls. The list shows its new value at
// once, as LobeHub patches the user optimistically; a failed save puts the
// previous list back and says "Changes could not be saved".
func (sh *Shell) saveInterests(next []string) {
	if sh.authSvc == nil || sh.profileInterests == nil || sh.profileCtx == nil {
		return
	}
	next = normalizeInterests(next)
	prev := sh.profileInterests.Peek()
	if slices.Equal(prev, next) {
		return
	}
	sh.profileInterestsSeq++
	seq := sh.profileInterestsSeq
	sh.profileInterestsErr.Set("")
	sh.profileInterests.Set(next)
	c := sh.profileCtx
	svc := sh.authSvc
	go func() {
		err := updateInterests(svc, next)
		c.Post(func() {
			if seq != sh.profileInterestsSeq {
				return
			}
			if err != nil {
				sh.profileInterests.Set(prev)
				sh.profileInterestsErr.Set(profileSaveFailed)
			}
		})
	}()
}

// saveEmail saves the change-email field: the address is checked as
// LobeHub's Email row checks it — a valid address, not the current one — and
// then posted to the server's change-email endpoint, which sends a
// verification link to the new address. The answer closes the field with
// "Verification email sent…", or says why the change was refused.
func (sh *Shell) saveEmail() {
	if sh.authSvc == nil || sh.profile == nil || sh.profileEmailSaving == nil || sh.profileCtx == nil {
		return
	}
	if sh.profileEmailSaving.Peek() {
		return
	}
	value := strings.TrimSpace(sh.profileEmailDraft.Peek())
	if value == "" {
		return
	}
	if !emailPattern.MatchString(value) {
		sh.profileEmailErr.Set(profileEmailInvalid)
		return
	}
	if cur := strings.TrimSpace(sh.profile.Peek().email); cur != "" && strings.EqualFold(value, cur) {
		sh.profileEmailErr.Set(profileEmailSame)
		return
	}
	sh.profileEmailSaving.Set(true)
	sh.profileEmailErr.Set("")
	seq := sh.profileSeq
	c := sh.profileCtx
	svc := sh.authSvc
	go func() {
		status, code, err := changeEmail(svc, value)
		c.Post(func() {
			sh.profileEmailSaving.Set(false)
			if seq != sh.profileSeq {
				return
			}
			switch {
			case err == nil:
				sh.profileEmailEditing.Set(false)
				sh.profileEmailDraft.Set("")
				sh.profileEmailErr.Set("")
				sh.profileEmailNotice.Set(profileEmailSuccess)
			case code == "EMAIL_ALREADY_IN_USE":
				sh.profileEmailErr.Set(strings.ReplaceAll(profileEmailInUse, profileEmailInUseToken, value))
			case code == "EMAIL_NOT_ALLOWED":
				sh.profileEmailErr.Set(profileEmailNotAllowed)
			case status == http.StatusTooManyRequests:
				sh.profileEmailErr.Set(profileEmailTooMany)
			default:
				sh.profileEmailErr.Set(profileEmailFailed)
			}
		})
	}()
}

// usernameRuleError returns the error the Username field shows as the user
// types v: LobeHub's rule that a username is letters, digits and
// underscores; an empty field shows none until it is saved.
func usernameRuleError(v string) string {
	if strings.TrimSpace(v) == "" {
		return ""
	}
	if !usernamePattern.MatchString(v) {
		return profileUsernameRule
	}
	return ""
}

// validateUsername returns the error the Username field shows when a save is
// asked for: required, at most 64 characters, spells letters, digits and
// underscores.
func validateUsername(v string) string {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return profileUsernameRequired
	}
	if utf8.RuneCountInString(trimmed) > 64 {
		return profileUsernameTooLong
	}
	if !usernamePattern.MatchString(trimmed) {
		return profileUsernameRule
	}
	return ""
}

// usersClient builds the generated users REST client for svc with the
// current access token as its bearer token.
func usersClient(svc *auth.Service, ctx context.Context) (*users.ClientWithResponses, error) {
	token, err := svc.AccessToken(ctx)
	if err != nil {
		return nil, err
	}
	bearer := func(_ context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Bearer "+token)
		return nil
	}
	return users.NewClientWithResponses(svc.ServerURL(),
		users.WithHTTPClient(&http.Client{Timeout: profileTimeout}),
		users.WithRequestEditorFn(bearer))
}

// profileFromUser returns the userProfile of the generated User a UsersMe
// answer carries.
func profileFromUser(u users.User) userProfile {
	p := userProfile{id: u.Id}
	for _, field := range []struct {
		src *string
		dst *string
	}{
		{u.Avatar, &p.avatar},
		{u.FullName, &p.fullName},
		{u.Username, &p.username},
		{u.Email, &p.email},
	} {
		if field.src != nil {
			*field.dst = *field.src
		}
	}
	return p
}

// profileFromProfile returns the userProfile of the generated UserProfile a
// profile answer carries.
func profileFromProfile(p users.UserProfile) userProfile {
	out := userProfile{id: p.Id}
	for _, field := range []struct {
		src *string
		dst *string
	}{
		{p.Avatar, &out.avatar},
		{p.FullName, &out.fullName},
		{p.Username, &out.username},
		{p.Email, &out.email},
	} {
		if field.src != nil {
			*field.dst = *field.src
		}
	}
	return out
}

// fetchProfile requests the signed-in user with the access token: GET
// /api/v1/users/me, the generated UsersMe call. It returns the profile the
// answer carries; a non-200 answer or a body that is not a user is an error.
func fetchProfile(svc *auth.Service) (userProfile, error) {
	ctx, cancel := context.WithTimeout(context.Background(), profileTimeout)
	defer cancel()
	client, err := usersClient(svc, ctx)
	if err != nil {
		return userProfile{}, err
	}
	resp, err := client.UsersMeWithResponse(ctx, nil)
	if err != nil {
		return userProfile{}, err
	}
	if resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return userProfile{}, fmt.Errorf("users/me answered HTTP %d", resp.StatusCode())
	}
	u, err := resp.JSON200.Data.AsUser()
	if err != nil {
		return userProfile{}, err
	}
	return profileFromUser(u), nil
}

// patchProfile saves profile fields with PATCH /api/v1/users/me/profile, the
// generated UsersUpdateProfile call, and returns the profile the answer
// carries. A 409 answer — a username another user holds — is
// errUsernameTaken.
func patchProfile(svc *auth.Service, body users.UsersUpdateProfileJSONBody) (userProfile, error) {
	ctx, cancel := context.WithTimeout(context.Background(), profileTimeout)
	defer cancel()
	client, err := usersClient(svc, ctx)
	if err != nil {
		return userProfile{}, err
	}
	resp, err := client.UsersUpdateProfileWithResponse(ctx, nil, users.UsersUpdateProfileJSONRequestBody(body))
	if err != nil {
		return userProfile{}, err
	}
	switch resp.StatusCode() {
	case http.StatusOK:
		if resp.JSON200 == nil {
			return userProfile{}, errors.New("profile update answered no profile")
		}
		return profileFromProfile(resp.JSON200.Data), nil
	case http.StatusConflict:
		return userProfile{}, errUsernameTaken
	default:
		return userProfile{}, fmt.Errorf("profile update answered HTTP %d", resp.StatusCode())
	}
}

// fetchInterests reads the signed-in user's interests: the user state's
// interests field (user.getUserState), the query LobeHub's store reads them
// from, since the REST profile carries none.
func fetchInterests(svc *auth.Service) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), profileTimeout)
	defer cancel()
	client := trpc.NewClient(svc.ServerURL(),
		trpc.WithHTTPClient(&http.Client{Timeout: profileTimeout}),
		trpc.WithTokenSource(svc))
	value, err := client.Call(ctx, "user.getUserState", nil)
	if err != nil {
		return nil, err
	}
	if _, ok := value.(map[string]any); !ok {
		return nil, errors.New("user state carried no interests")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var state struct {
		Interests []string `json:"interests"`
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, err
	}
	return state.Interests, nil
}

// updateInterests saves the user's interests with the user.updateInterests
// mutation, the call LobeHub's Interests row makes.
func updateInterests(svc *auth.Service, interests []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), profileTimeout)
	defer cancel()
	client := trpc.NewClient(svc.ServerURL(),
		trpc.WithHTTPClient(&http.Client{Timeout: profileTimeout}),
		trpc.WithTokenSource(svc))
	_, err := client.Call(ctx, "user.updateInterests", interests)
	return err
}

// changeEmail posts a new address to the server's better-auth change-email
// endpoint, as LobeHub's EmailRow does; the server sends a verification link
// to the new address. It returns the HTTP status and the error code the
// endpoint answered with (0 for no answer).
func changeEmail(svc *auth.Service, newEmail string) (status int, code string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), profileTimeout)
	defer cancel()
	token, err := svc.AccessToken(ctx)
	if err != nil {
		return 0, "", err
	}
	payload, err := json.Marshal(map[string]string{
		"callbackURL": "/settings/profile",
		"newEmail":    newEmail,
	})
	if err != nil {
		return 0, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		svc.ServerURL()+"/api/auth/change-email", bytes.NewReader(payload))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{Timeout: profileTimeout}).Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var answer struct {
		Code   string `json:"code"`
		Status bool   `json:"status"`
	}
	_ = json.Unmarshal(body, &answer)
	if resp.StatusCode >= http.StatusBadRequest {
		return resp.StatusCode, answer.Code, fmt.Errorf("change email answered HTTP %d", resp.StatusCode)
	}
	return resp.StatusCode, "", nil
}
