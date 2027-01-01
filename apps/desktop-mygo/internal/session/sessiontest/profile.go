package sessiontest

import (
	"encoding/json"
	"io"
	"net/http"
)

// This file holds the stub's answers for the Profile page: the profile
// update (PATCH /api/v1/users/me/profile), the user state's interests
// (user.getUserState) and their save (user.updateInterests), and the
// change-email request (POST /api/auth/change-email), with their failure
// controls.

// ProfileUpdate is one PATCH /api/v1/users/me/profile request the server
// received: the fields it carried (nil for the ones it left out) and the
// token it bore.
type ProfileUpdate struct {
	Authorization string
	Avatar        *string
	FullName      *string
	Username      *string
}

// EmailChange is one POST /api/auth/change-email request the server
// received: the address asked for, the callback it named and the token it
// bore.
type EmailChange struct {
	Authorization string
	NewEmail      string
	CallbackURL   string
}

// profileControls holds the profile routes' and the interests procedures'
// controls; Server.mu protects them.
type profileControls struct {
	// updates are the profile updates received, in order.
	updates []ProfileUpdate
	// emailChanges are the change-email requests received, in order.
	emailChanges []EmailChange
	// takenUsernames are the usernames PATCH /api/v1/users/me/profile
	// answers 409 for; takenEmails the addresses change-email answers
	// EMAIL_ALREADY_IN_USE for.
	takenUsernames map[string]bool
	takenEmails    map[string]bool
	// failUpdate and failUpdateMessage, when non-zero / non-empty, are the
	// HTTP status and tRPC-style message the profile update answers with;
	// failInterests and failInterestsMessage the same for
	// user.updateInterests.
	failUpdate           int
	failUpdateMessage    string
	failInterests        int
	failInterestsMessage string
}

// ProfileUpdates returns the profile updates the server received, in order.
func (s *Server) ProfileUpdates() []ProfileUpdate {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]ProfileUpdate(nil), s.prof.updates...)
}

// EmailChanges returns the change-email requests the server received, in
// order.
func (s *Server) EmailChanges() []EmailChange {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]EmailChange(nil), s.prof.emailChanges...)
}

// SetTakenUsername makes PATCH /api/v1/users/me/profile answer 409 for name,
// as another account holding the username does.
func (s *Server) SetTakenUsername(name string) {
	s.mu.Lock()
	if s.prof.takenUsernames == nil {
		s.prof.takenUsernames = map[string]bool{}
	}
	s.prof.takenUsernames[name] = true
	s.mu.Unlock()
}

// SetTakenEmail makes POST /api/auth/change-email answer EMAIL_ALREADY_IN_USE
// for address.
func (s *Server) SetTakenEmail(address string) {
	s.mu.Lock()
	if s.prof.takenEmails == nil {
		s.prof.takenEmails = map[string]bool{}
	}
	s.prof.takenEmails[address] = true
	s.mu.Unlock()
}

// FailProfileUpdate makes PATCH /api/v1/users/me/profile answer status with
// message; status 0 makes it succeed again.
func (s *Server) FailProfileUpdate(status int, message string) {
	s.mu.Lock()
	s.prof.failUpdate, s.prof.failUpdateMessage = status, message
	s.mu.Unlock()
}

// FailInterests makes user.updateInterests answer status with a tRPC error
// message; status 0 makes it succeed again.
func (s *Server) FailInterests(status int, message string) {
	s.mu.Lock()
	s.prof.failInterests, s.prof.failInterestsMessage = status, message
	s.mu.Unlock()
}

// serveProfileUpdate answers PATCH /api/v1/users/me/profile: it records the
// fields, applies them to the user GET /api/v1/users/me answers with, and
// answers the updated profile, as the REST route does. A username another
// user holds answers 409.
func (s *Server) serveProfileUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		http.NotFound(w, r)
		return
	}
	raw, _ := io.ReadAll(r.Body)
	var body struct {
		Avatar   *string `json:"avatar"`
		FullName *string `json:"fullName"`
		Username *string `json:"username"`
	}
	_ = json.Unmarshal(raw, &body)
	s.mu.Lock()
	s.prof.updates = append(s.prof.updates, ProfileUpdate{
		Authorization: r.Header.Get("Authorization"),
		Avatar:        body.Avatar,
		FullName:      body.FullName,
		Username:      body.Username,
	})
	fail, failMessage := s.prof.failUpdate, s.prof.failUpdateMessage
	taken := body.Username != nil && s.prof.takenUsernames[*body.Username]
	if fail == 0 && taken {
		fail, failMessage = http.StatusConflict, "USERNAME_TAKEN"
	}
	if fail == 0 {
		if s.user == nil {
			s.user = &User{}
		}
		if body.Avatar != nil {
			s.user.Avatar = *body.Avatar
		}
		if body.FullName != nil {
			s.user.FullName = *body.FullName
		}
		if body.Username != nil {
			s.user.Username = *body.Username
		}
	}
	user := User{}
	if s.user != nil {
		user = *s.user
	}
	s.mu.Unlock()
	if fail == http.StatusConflict {
		writeJSON(w, http.StatusConflict, map[string]any{
			"success":   false,
			"code":      "conflict",
			"error":     failMessage,
			"message":   failMessage,
			"requestId": "req-1",
			"timestamp": stamp,
		})
		return
	}
	if fail != 0 {
		writeAPIError(w, fail, "internal_error", failMessage)
		return
	}
	optional := func(v string) any {
		if v == "" {
			return nil
		}
		return v
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"success":   true,
		"timestamp": stamp,
		"data": map[string]any{
			"id":       "user-1",
			"avatar":   optional(user.Avatar),
			"email":    optional(user.Email),
			"fullName": optional(user.FullName),
			"username": optional(user.Username),
		},
	})
}

// serveUserState answers the user.getUserState query with the user's
// interests, the field the Profile page reads from the user state.
func (s *Server) serveUserState(w http.ResponseWriter) {
	s.mu.Lock()
	interests := []string{}
	if s.user != nil && len(s.user.Interests) > 0 {
		interests = append(interests, s.user.Interests...)
	}
	s.mu.Unlock()
	writeSuperJSONResult(w, map[string]any{
		"userId":    "user-1",
		"interests": interests,
	}, nil)
}

// serveUpdateInterests answers the user.updateInterests mutation with the
// new list, recording it on the user.
func (s *Server) serveUpdateInterests(w http.ResponseWriter, input json.RawMessage) {
	var interests []string
	_ = json.Unmarshal(input, &interests)
	s.mu.Lock()
	if s.user == nil {
		s.user = &User{}
	}
	s.user.Interests = append([]string(nil), interests...)
	s.mu.Unlock()
	writeSuperJSONResult(w, map[string]any{"interests": interests}, nil)
}

// serveChangeEmail answers POST /api/auth/change-email: it records the
// request and answers as better-auth does — {status: true} — unless the
// address is taken, which answers EMAIL_ALREADY_IN_USE.
func (s *Server) serveChangeEmail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	raw, _ := io.ReadAll(r.Body)
	var body struct {
		NewEmail    string `json:"newEmail"`
		CallbackURL string `json:"callbackURL"`
	}
	_ = json.Unmarshal(raw, &body)
	s.mu.Lock()
	s.prof.emailChanges = append(s.prof.emailChanges, EmailChange{
		Authorization: r.Header.Get("Authorization"),
		NewEmail:      body.NewEmail,
		CallbackURL:   body.CallbackURL,
	})
	taken := s.prof.takenEmails[body.NewEmail]
	s.mu.Unlock()
	if taken {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"code":    "EMAIL_ALREADY_IN_USE",
			"message": "This email is already used by another account.",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": true})
}
