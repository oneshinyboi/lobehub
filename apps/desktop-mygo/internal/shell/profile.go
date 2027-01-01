package shell

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/users"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/auth"
)

// profileTimeout is how long the user profile request may take before the
// Home greeting keeps its name-less form.
const profileTimeout = 30 * time.Second

// loadUserProfile reads the signed-in user's display name for the Home
// greeting through GET /api/v1/users/me in the background. A failed request
// or an answer without a name leaves the greeting without one; an answer that
// arrives after the sign-in state moved on (signing out, or signing in again)
// is dropped.
func (sh *Shell) loadUserProfile() {
	if sh.authSvc == nil || sh.profileCtx == nil || sh.userName == nil || sh.phase == nil {
		return
	}
	if sh.phase.Peek() != auth.SignedIn {
		return
	}
	sh.profileSeq++
	seq := sh.profileSeq
	c := sh.profileCtx
	svc := sh.authSvc
	go func() {
		name := fetchDisplayName(svc)
		c.Post(func() {
			if seq != sh.profileSeq {
				return
			}
			sh.userName.Set(name)
		})
	}()
}

// clearUserProfile forgets the signed-in user's display name — signing out —
// and drops an answer still on its way.
func (sh *Shell) clearUserProfile() {
	sh.profileSeq++
	if sh.userName != nil {
		sh.userName.Set("")
	}
}

// fetchDisplayName requests the signed-in user with the access token and
// returns the name LobeHub's Home greets them by: the full name, else the
// username, else the email, and "" when the server gives none or the request
// fails.
func fetchDisplayName(svc *auth.Service) string {
	ctx, cancel := context.WithTimeout(context.Background(), profileTimeout)
	defer cancel()
	token, err := svc.AccessToken(ctx)
	if err != nil {
		return ""
	}
	bearer := func(_ context.Context, req *http.Request) error {
		req.Header.Set("Authorization", "Bearer "+token)
		return nil
	}
	client, err := users.NewClientWithResponses(svc.ServerURL(),
		users.WithHTTPClient(&http.Client{Timeout: profileTimeout}),
		users.WithRequestEditorFn(bearer))
	if err != nil {
		return ""
	}
	resp, err := client.UsersMeWithResponse(ctx, nil)
	if err != nil || resp.StatusCode() != http.StatusOK || resp.JSON200 == nil {
		return ""
	}
	u, err := resp.JSON200.Data.AsUser()
	if err != nil {
		return ""
	}
	for _, v := range []*string{u.FullName, u.Username, u.Email} {
		if v != nil && strings.TrimSpace(*v) != "" {
			return strings.TrimSpace(*v)
		}
	}
	return ""
}
