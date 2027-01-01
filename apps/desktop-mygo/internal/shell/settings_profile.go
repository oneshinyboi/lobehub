package shell

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// The Profile page's copy, from the auth locale's profile.* keys and the
// onboarding locale's interests.* keys.
const (
	profileGroupTitle        = "Account"
	profileAvatarRow         = "Avatar"
	profileFullNameRow       = "Fullname"
	profileUsernameRow       = "Username"
	profileInterestsRowLabel = "Interests"
	profileEmailRow          = "Email address"

	profileUsernamePlaceholder = "Enter a username with letters, numbers, or underscores"
	profileUsernameRequired    = "Username cannot be empty"
	profileUsernameTooLong     = "Username cannot exceed 64 characters"
	profileUsernameRule        = "Username can only contain letters, numbers, or underscores"
	profileUsernameDuplicate   = "Username is already taken"
	profileUsernameFailed      = "Failed to update username, please try again later"
	profileSaveFailed          = "Changes could not be saved"

	profileEmailPlaceholder = "new-email@example.com"
	profileUpdateEmail      = "Update email"
	profileEmailInvalid     = "Please enter a valid email address"
	profileEmailSame        = "This is already your current email. Enter a different address."
	profileEmailSuccess     = "Verification email sent. Please check your new email inbox."
	profileEmailFailed      = "Could not update your email. Check your network connection and try again."
	profileEmailTooMany     = "Too many email change attempts. Please wait a while and try again."
	profileEmailNotAllowed  = "This email isn't allowed on this site. Use an address your administrator permits."
	profileEmailInUse       = "{{email}} is already used by another account. Enter a different email, or if that account is also yours, sign in to it and change its email first, then come back and try again."
	profileEmailInUseToken  = "{{email}}"

	profileSaveLabel   = "Save"
	profileCancelLabel = "Cancel"

	interestOtherLabel  = "Other fields"
	interestPlaceholder = "Enter your interests..."
)

// interestArea is one of LobeHub's onboarding interest areas: the key the
// user profile stores it under, the label the Profile page shows and its
// icon.
type interestArea struct {
	key   string
	label string
	icon  *ui.SVG
}

// interestAreas are LobeHub's interest areas (INTEREST_AREA_KEYS) in their
// order, with the onboarding locale's labels and the area icons its
// onboarding config gives them.
var interestAreas = []interestArea{
	{key: "writing", label: "Content creation", icon: penIcon},
	{key: "coding", label: "Programming & development", icon: codeXmlIcon},
	{key: "design", label: "Design & creativity", icon: paintBucketIcon},
	{key: "education", label: "Learning & research", icon: graduationCapIcon},
	{key: "business", label: "Business & strategy", icon: chartNetworkIcon},
	{key: "marketing", label: "Marketing & promotion", icon: percentIcon},
	{key: "product", label: "Product & management", icon: targetIcon},
	{key: "sales", label: "Sales & customer relations", icon: handCoinsIcon},
	{key: "operations", label: "Operations & admin", icon: settingsIcon},
	{key: "hr", label: "People & HR", icon: usersIcon},
	{key: "finance-legal", label: "Finance & legal", icon: scaleIcon},
	{key: "creator", label: "Creator economy", icon: cameraIcon},
	{key: "investing", label: "Investing & finance", icon: lineChartIcon},
	{key: "parenting", label: "Family & parenting", icon: babyIcon},
	{key: "health", label: "Health & habits", icon: heartIcon},
	{key: "hobbies", label: "Hobbies & culture", icon: compassIcon},
	{key: "personal", label: "Personal life", icon: homeIcon},
}

var (
	// profilePageStyle is the Profile page's column: the "Account" group
	// title over its card.
	profilePageStyle = s.Of(
		s.Width(s.Fill),
		s.Gap(12),
		s.Align(s.Stretch),
	)
	// profileGroupTitleStyle is the group card's title, "Account", as
	// LobeHub's filled form group heads its card.
	profileGroupTitleStyle = s.Of(
		s.FontSize(16),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
	)
	// profileCardStyle is the group card: a bordered, rounded block holding
	// the profile's rows, one under another with dividers between.
	profileCardStyle = s.Of(
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(12),
		s.Background(s.Palette.Background),
		s.Padding(0, 16),
		s.Align(s.Stretch),
	)
	// profileRowStyle is one ProfileRow: the label in a fixed column and the
	// row's content beside it, 48 DIPs high at least.
	profileRowStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(24),
		s.MinHeight(48),
		s.Padding(10, 0),
	)
	// profileRowLabelStyle is a row's bold label column.
	profileRowLabelStyle = s.Of(
		s.Width(160),
		s.NoShrink(true),
		s.FontSize(14),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.Text),
	)
	// profileRowBodyStyle is a row's content, filling the room beside the
	// label.
	profileRowBodyStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Grow(1),
		s.MinWidth(0),
		s.Align(s.Center),
		s.Gap(8),
	)
	// profileFieldColumnStyle stacks a field over its error line.
	profileFieldColumnStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.Gap(4),
		s.Align(s.Stretch),
	)
	// profileInputStyle is a row's text field: LobeHub's filled input, a
	// third of the row wide.
	profileInputStyle = s.Of(
		s.Width(s.Fill),
		s.MaxWidth(320),
	)
	// profileValueStyle is a row's plain value text (the email address).
	profileValueStyle = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.Text),
	)
	// profileErrorStyle is the danger line under a field that could not be
	// validated or saved.
	profileErrorStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.Danger),
	)
	// profileNoticeStyle is the line a sent verification email shows.
	profileNoticeStyle = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.Success),
	)
	// profileLinkButtonStyle is a text-like action at the row's end ("Update
	// email").
	profileLinkButtonStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Padding(4, 6),
		s.Radius(6),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// profileLinkTextStyle is the link button's text.
	profileLinkTextStyle = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.Text),
	)
	// profileInterestsColumnStyle stacks the interest chips over the custom
	// interest field and the save error.
	profileInterestsColumnStyle = s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.Gap(12),
		s.Align(s.Stretch),
	)
	// profileChipsStyle is the interests' wrapping row of chips.
	profileChipsStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Wrap(true),
		s.Gap(8),
		s.Align(s.Center),
	)
	// profileChipBase is an interest chip's look before its selected fill:
	// a bordered block with the area's icon and label.
	profileChipBase = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Gap(6),
		s.Padding(7, 10),
		s.Radius(8),
		s.BorderWidth(1),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// profileChipTextStyle is a chip's label.
	profileChipTextStyle = s.Of(
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.Text),
	)
	// profileChipIconStyle is a chip's icon, muted as LobeHub's.
	profileChipIconStyle = s.Of(
		s.Width(13),
		s.Height(13),
		s.NoShrink(true),
		s.TextColor(s.Palette.TextMuted),
	)
	// profileInterestInputStyle is the custom-interest field under the chips:
	// a small field, capped as LobeHub caps it.
	profileInterestInputStyle = s.Of(
		s.Width(s.Fill),
		s.MaxWidth(240),
	)

	// profileAvatarImageStyle clips the avatar picture to its round (or
	// square) frame.
	profileAvatarImageStyle = s.Of(
		s.Overflow(s.Clip),
		s.NoShrink(true),
	)
)

// profilePageView is the Profile tab's page: LobeHub's Account group card
// with the signed-in user's profile in LobeHub's rows — Avatar, Fullname,
// Username, Interests, and the Email address when the profile has one.
func (sh *Shell) profilePageView() {
	ui.Column().Style(profilePageStyle).Key("profile-page").Children(func() {
		ui.Show(func() bool { return sh.profileError.Get() != "" }, func() {
			ui.Text(func() string { return sh.profileError.Get() }).
				Key("profile-load-error").
				Style(profileErrorStyle)
		})
		ui.Text(profileGroupTitle).Key("profile-group-title").Style(profileGroupTitleStyle)
		ui.Column().Style(profileCardStyle).Key("profile-card").Children(func() {
			sh.profileAvatarRowView()
			ui.Divider()
			sh.profileNameRowView()
			ui.Divider()
			sh.profileUsernameRowView()
			ui.Divider()
			sh.profileInterestsRowView()
			ui.Show(sh.profileHasEmail, func() {
				ui.Divider()
				sh.profileEmailRowView()
			})
		})
	})
}

// profileRow lays one Profile page row out as LobeHub's ProfileRow does: the
// label in a fixed column and the row's content beside it.
func (sh *Shell) profileRow(label string, content func()) {
	ui.Row().Style(profileRowStyle).Children(func() {
		ui.Text(label).Style(profileRowLabelStyle)
		ui.Row().Style(profileRowBodyStyle).Children(content)
	})
}

// profileAvatarRowView is the Avatar row: its label and, at the row's end,
// the avatar picture read-only.
func (sh *Shell) profileAvatarRowView() {
	sh.profileRow(profileAvatarRow, func() {
		ui.Spacer()
		sh.profileAvatarView(40, false)
	})
}

// profileAvatarView draws the signed-in user's avatar at size DIPs: the
// picture the profile's avatar URL names when it has one (fetched from the
// server, the shell's own path resolved against it), else a tile with their
// initial on a colour picked from their name, as the shell's other avatars
// are.
func (sh *Shell) profileAvatarView(size float32, square bool) {
	ui.Dynamic(func() {
		p := sh.profile.Get()
		name := profileDisplayName(p)
		if name == "" {
			name = settingsProfileLabel
		}
		serverURL := ""
		if sh.serverURL != nil {
			serverURL = sh.serverURL.Peek()
		}
		if url := profileAvatarURL(p.avatar, serverURL); url != "" {
			radius := size / 2
			if square {
				radius = 6
			}
			ui.Box().Style(
				profileAvatarImageStyle,
				s.Width(size),
				s.Height(size),
				s.Radius(radius),
			).Children(func() {
				netimage.Image(url).Style(s.Width(size), s.Height(size))
			})
			return
		}
		if square {
			sidebarAvatar(name, size, true)
			return
		}
		ui.Avatar(name, nil).Style(s.FontSize(size / 2.25))
	})
}

// profileNameRowView is the Fullname row: the field showing the signed-in
// user's full name, edited inline and saved on Enter or as the field loses
// the focus.
func (sh *Shell) profileNameRowView() {
	sh.profileRow(profileFullNameRow, func() {
		ui.Column().Style(profileFieldColumnStyle).Children(func() {
			in := ui.TextInput(sh.profileNameDraft)
			in.Key("profile-full-name")
			in.Label(profileFullNameRow)
			in.Placeholder(profileFullNameRow)
			in.Style(profileInputStyle)
			in.Disabled(func() bool { return sh.profileFullNameSaving.Get() })
			in.OnSubmit(sh.saveFullName)
			in.OnFocus(func(focused bool) {
				if !focused {
					sh.saveFullName()
				}
			})
			ui.Show(func() bool { return sh.profileFullNameErr.Get() != "" }, func() {
				ui.Text(func() string { return sh.profileFullNameErr.Get() }).
					Key("profile-full-name-error").
					Style(profileErrorStyle)
			})
		})
	})
}

// profileUsernameRowView is the Username row: the field showing the user's
// username, edited inline, validated as LobeHub's row validates it and saved
// on Enter or as the field loses the focus.
func (sh *Shell) profileUsernameRowView() {
	sh.profileRow(profileUsernameRow, func() {
		ui.Column().Style(profileFieldColumnStyle).Children(func() {
			in := ui.TextInput(sh.profileUsernameDraft)
			in.Key("profile-username")
			in.Label(profileUsernameRow)
			in.Placeholder(profileUsernamePlaceholder)
			in.Style(profileInputStyle)
			in.Disabled(func() bool { return sh.profileUsernameSaving.Get() })
			in.OnSubmit(sh.saveUsername)
			in.OnFocus(func(focused bool) {
				if !focused {
					sh.saveUsername()
				}
			})
			ui.Show(func() bool { return sh.profileUsernameErr.Get() != "" }, func() {
				ui.Text(func() string { return sh.profileUsernameErr.Get() }).
					Key("profile-username-error").
					Style(profileErrorStyle)
			})
		})
	})
}

// profileInterestsRowView is the Interests row: LobeHub's interest areas as
// chips when they are on, the user's own tags after them, and the "Other
// fields" chip that opens the field for another tag.
func (sh *Shell) profileInterestsRowView() {
	sh.profileRow(profileInterestsRowLabel, func() {
		ui.Column().Style(profileInterestsColumnStyle).Children(func() {
			ui.Row().Style(profileChipsStyle).Key("profile-interests").Children(func() {
				for _, area := range interestAreas {
					sh.interestChipView(area.key, area.label, area.icon)
				}
				ui.For(func() []string { return sh.customInterests() },
					func(v string) string { return v },
					func(v string) { sh.customInterestChipView(v) })
				sh.otherInterestChipView()
			})
			ui.Show(func() bool { return sh.profileInterestInput.Get() }, func() {
				in := ui.TextInput(sh.profileInterestDraft)
				in.Key("profile-interest-input")
				in.Placeholder(interestPlaceholder)
				in.Style(profileInterestInputStyle)
				in.OnSubmit(sh.addCustomInterest)
			})
			ui.Show(func() bool { return sh.profileInterestsErr.Get() != "" }, func() {
				ui.Text(func() string { return sh.profileInterestsErr.Get() }).
					Key("profile-interests-error").
					Style(profileErrorStyle)
			})
		})
	})
}

// interestChipView is one interest area's chip: its icon and label, filled
// while the user's interests hold the area, and toggling it when clicked.
func (sh *Shell) interestChipView(key, label string, icon *ui.SVG) {
	btn := ui.ButtonBase().Key("interest-" + key).Label(label)
	btn.Checked(func() bool { return sh.interestOn(key) })
	btn.Style(s.Of(
		profileChipBase,
		s.BorderColor(func() s.Color {
			if sh.interestOn(key) {
				return s.Palette.SurfacePressed
			}
			return s.Palette.Border
		}),
		s.Background(func() s.Color {
			if sh.interestOn(key) {
				return s.Palette.SurfacePressed
			}
			return s.Color{}
		}),
	))
	btn.OnClick(func() { sh.toggleInterest(key) })
	btn.Children(func() {
		ui.Icon(icon).Style(profileChipIconStyle)
		ui.Text(label).Style(profileChipTextStyle)
	})
}

// customInterestChipView is one of the user's own interest tags: a filled
// chip that removes itself when clicked.
func (sh *Shell) customInterestChipView(value string) {
	btn := ui.ButtonBase().Key("interest-custom-" + value).Label(value)
	btn.Checked(true)
	btn.Style(s.Of(
		profileChipBase,
		s.BorderColor(s.Palette.SurfacePressed),
		s.Background(s.Palette.SurfacePressed),
	))
	btn.OnClick(func() { sh.removeInterest(value) })
	btn.Children(func() {
		ui.Text(value).Style(profileChipTextStyle)
	})
}

// otherInterestChipView is the "Other fields" chip that opens and closes
// the custom-interest field.
func (sh *Shell) otherInterestChipView() {
	btn := ui.ButtonBase().Key("interest-other").Label(interestOtherLabel)
	btn.Checked(func() bool { return sh.profileInterestInput.Get() })
	btn.Style(s.Of(
		profileChipBase,
		s.BorderColor(func() s.Color {
			if sh.profileInterestInput.Get() {
				return s.Palette.SurfacePressed
			}
			return s.Palette.Border
		}),
		s.Background(func() s.Color {
			if sh.profileInterestInput.Get() {
				return s.Palette.SurfacePressed
			}
			return s.Color{}
		}),
	))
	btn.OnClick(func() {
		if sh.profileInterestInput == nil {
			return
		}
		sh.profileInterestInput.Set(!sh.profileInterestInput.Peek())
	})
	btn.Children(func() {
		ui.Icon(briefcaseIcon).Style(profileChipIconStyle)
		ui.Text(interestOtherLabel).Style(profileChipTextStyle)
	})
}

// profileEmailRowView is the Email row: the current address with the
// "Update email" action, which opens the change-email field with its Save
// and Cancel.
func (sh *Shell) profileEmailRowView() {
	sh.profileRow(profileEmailRow, func() {
		ui.Show(func() bool { return sh.profileEmailEditing.Get() }, func() {
			ui.Column().Style(profileFieldColumnStyle).Children(func() {
				in := ui.TextInput(sh.profileEmailDraft)
				in.Key("profile-email")
				in.Label(profileEmailPlaceholder)
				in.Placeholder(profileEmailPlaceholder)
				in.Style(profileInputStyle)
				in.Disabled(func() bool { return sh.profileEmailSaving.Get() })
				in.OnSubmit(sh.saveEmail)
				ui.Show(func() bool { return sh.profileEmailErr.Get() != "" }, func() {
					ui.Text(func() string { return sh.profileEmailErr.Get() }).
						Key("profile-email-error").
						Style(profileErrorStyle)
				})
			})
			ui.Spacer()
			ui.Button(profileCancelLabel).Key("profile-email-cancel").OnClick(sh.cancelEmailEdit)
			save := ui.PrimaryButton(profileSaveLabel)
			save.Key("profile-email-save")
			save.Disabled(func() bool { return sh.profileEmailSaving.Get() })
			save.OnClick(sh.saveEmail)
		}, func() {
			ui.Column().Style(profileFieldColumnStyle).Children(func() {
				ui.Text(func() string { return profileEmailText(sh.profile.Get().email) }).
					Key("profile-email-address").
					Style(profileValueStyle)
				ui.Show(func() bool { return sh.profileEmailNotice.Get() != "" }, func() {
					ui.Text(func() string { return sh.profileEmailNotice.Get() }).
						Key("profile-email-notice").
						Style(profileNoticeStyle)
				})
			})
			ui.Spacer()
			update := ui.ButtonBase().Key("profile-update-email").Label(profileUpdateEmail).Style(profileLinkButtonStyle)
			update.OnClick(sh.startEmailEdit)
			update.Children(func() {
				ui.Text(profileUpdateEmail).Style(profileLinkTextStyle)
			})
		})
	})
}

// profileHasEmail reports, for a binding, whether the Email row shows: as
// LobeHub's Profile page shows it only while the user has an email address.
func (sh *Shell) profileHasEmail() bool {
	if sh.profile == nil {
		return false
	}
	return strings.TrimSpace(sh.profile.Get().email) != ""
}

// customInterests returns the user's interests that are not one of LobeHub's
// areas: the custom tags the Interests row lists after the areas.
func (sh *Shell) customInterests() []string {
	if sh.profileInterests == nil {
		return nil
	}
	var out []string
	for _, v := range sh.profileInterests.Get() {
		if !isInterestAreaKey(v) {
			out = append(out, v)
		}
	}
	return out
}

// interestOn reports, for a binding, whether the user's interests hold key.
func (sh *Shell) interestOn(key string) bool {
	if sh.profileInterests == nil {
		return false
	}
	return slices.Contains(sh.profileInterests.Get(), key)
}

// toggleInterest turns the interest area key on or off and saves the
// interests.
func (sh *Shell) toggleInterest(key string) {
	if sh.profileInterests == nil {
		return
	}
	cur := sh.profileInterests.Peek()
	next := make([]string, 0, len(cur)+1)
	for _, v := range cur {
		if v != key {
			next = append(next, v)
		}
	}
	if !slices.Contains(cur, key) {
		next = append(next, key)
	}
	sh.saveInterests(next)
}

// addCustomInterest adds the custom-interest field's text as an interest and
// empties the field; an empty text or one the interests already hold is
// ignored, as LobeHub's row ignores it.
func (sh *Shell) addCustomInterest() {
	if sh.profileInterestDraft == nil || sh.profileInterests == nil {
		return
	}
	value := strings.TrimSpace(sh.profileInterestDraft.Peek())
	if value == "" {
		return
	}
	sh.profileInterestDraft.Set("")
	cur := sh.profileInterests.Peek()
	if slices.Contains(cur, value) {
		return
	}
	next := append(append([]string(nil), cur...), value)
	sh.saveInterests(next)
}

// removeInterest takes value out of the user's interests and saves them.
func (sh *Shell) removeInterest(value string) {
	if sh.profileInterests == nil {
		return
	}
	cur := sh.profileInterests.Peek()
	next := make([]string, 0, len(cur))
	for _, v := range cur {
		if v != value {
			next = append(next, v)
		}
	}
	sh.saveInterests(next)
}

// startEmailEdit opens the change-email field, empty.
func (sh *Shell) startEmailEdit() {
	if sh.profileEmailEditing == nil {
		return
	}
	sh.profileEmailEditing.Set(true)
	sh.profileEmailDraft.Set("")
	sh.profileEmailErr.Set("")
	sh.profileEmailNotice.Set("")
}

// cancelEmailEdit closes the change-email field without saving.
func (sh *Shell) cancelEmailEdit() {
	if sh.profileEmailEditing == nil {
		return
	}
	sh.profileEmailEditing.Set(false)
	sh.profileEmailDraft.Set("")
	sh.profileEmailErr.Set("")
}

// isInterestAreaKey reports whether value is one of LobeHub's interest area
// keys.
func isInterestAreaKey(value string) bool {
	_, ok := interestAreaByKey(value)
	return ok
}

// interestAreaByKey returns the interest area with key.
func interestAreaByKey(key string) (interestArea, bool) {
	for _, area := range interestAreas {
		if area.key == key {
			return area, true
		}
	}
	return interestArea{}, false
}

// normalizeInterests returns interests as LobeHub stores them: each entry
// trimmed, empty entries dropped, the area keys kept as keys and duplicates
// removed — an area once, a custom tag once.
func normalizeInterests(interests []string) []string {
	out := make([]string, 0, len(interests))
	seen := make(map[string]bool, len(interests))
	for _, v := range interests {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			continue
		}
		dedupe := "raw:" + trimmed
		if isInterestAreaKey(trimmed) {
			dedupe = "area:" + trimmed
		}
		if seen[dedupe] {
			continue
		}
		seen[dedupe] = true
		out = append(out, trimmed)
	}
	return out
}

// profileEmailText returns the email address as the Email row shows it, "--"
// when there is none.
func profileEmailText(email string) string {
	if trimmed := strings.TrimSpace(email); trimmed != "" {
		return trimmed
	}
	return "--"
}
