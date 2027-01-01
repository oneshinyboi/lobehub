package shell

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session"
)

// The Agents directory's texts, as LobeHub's common namespace writes them.
const (
	// agentsTitle heads the directory, as LobeHub's AgentViewAll page heads
	// it with agentViewAll.title.
	agentsTitle = "Agents"
	// agentsSearchPlaceholder is the directory search field's placeholder
	// (navPanel.searchAgent); agentsSearchLabel is the field's accessible
	// name.
	agentsSearchPlaceholder = "Search agent..."
	agentsSearchLabel       = "Search agents"
	// agentsSearchEmpty is shown when the search matches no agent
	// (navPanel.searchResultEmpty).
	agentsSearchEmpty = "No search results found"
	// agentsNone is shown when the account holds no agents (agentViewAll.empty).
	agentsNone = "No agents yet"
	// agentsUntitled labels an agent whose title is blank
	// (agentViewAll.untitled).
	agentsUntitled = "Untitled agent"
)

// The Agents directory's metrics, from LobeHub's AgentCard and
// AgentCardGrid: the 80 DIP cover band whose bottom edge the 56 DIP avatar
// ring (a 3 DIP rim around the 50 DIP face) straddles, the 260 DIP minimum
// column and the 16 DIP gap between cards.
const (
	agentCoverHeight   = 80
	agentAvatarSize    = 56
	agentAvatarWidth   = 3
	agentCardMinColumn = 260
	agentGridGap       = 16
)

// LobeHub's generated-character avatar, the palette a card's cover band and
// face are tinted from: the shapes an `agent-avatar:<shape>:<colour>` value
// picks from, the colour keys its seeds cycle through in getAgentAvatarTraits
// order, and each colour key's swatch.
var (
	agentAvatarShapes = []string{
		"lobot", "face", "cloud", "ghost", "cat", "bear", "bunny", "frog",
		"robot", "star", "cookie", "pudding", "bowl", "mug", "sprout",
		"bulb", "chat", "book", "magnifier", "rocket", "shield", "tile",
		"hex", "capsule",
	}
	// agentAvatarColors are the palette keys getAgentAvatarTraits seeds an
	// agent's generated character from, in its order. ink is a colour a
	// choice may pick but a seed never offers.
	agentAvatarColors = []string{
		"red", "volcano", "orange", "green", "cyan", "geekblue", "purple",
		"magenta", "gray",
	}
	agentAvatarPalette = map[string]s.Color{
		"red":      s.Oklch(0.55, 0.19, 25),
		"volcano":  s.Oklch(0.60, 0.17, 45),
		"orange":   s.Oklch(0.65, 0.15, 70),
		"green":    s.Oklch(0.58, 0.14, 145),
		"cyan":     s.Oklch(0.60, 0.12, 195),
		"geekblue": s.Oklch(0.52, 0.17, 265),
		"purple":   s.Oklch(0.52, 0.17, 295),
		"magenta":  s.Oklch(0.55, 0.18, 335),
		"gray":     s.Oklch(0.55, 0.02, 260),
		"ink":      s.Oklch(0.30, 0.02, 260),
	}
)

// agentTints is each palette swatch as a cover band's fill: LobeHub mixes the
// avatar colour 72% with the card's container, color-mix(in srgb, <avatar
// colour> 72%, <container>), so the band stays calm in either appearance. The
// container's light and dark surfaces are #f4f4f5 and #27272a.
var agentTints = func() map[string]s.Color {
	out := make(map[string]s.Color, len(agentAvatarPalette))
	for key, c := range agentAvatarPalette {
		out[key] = s.LightDark(
			c.Mix(s.Hex("#f4f4f5"), 0.28),
			c.Mix(s.Hex("#27272a"), 0.28),
		)
	}
	return out
}()

var (
	// agentsScroll is the directory's scroll lane filling the Agents
	// section's content area under the page heading: the card wall scrolls
	// inside it when it outgrows the window, as LobeHub's page scrolls.
	agentsScroll = s.Of(
		s.Grow(1),
		s.Width(s.Fill),
		s.MinHeight(0),
	)
	// agentsDirectory is the directory's one column: the search row above
	// the card wall, 16 DIP apart as LobeHub's WideScreenContainer sets it.
	agentsDirectory = s.Of(
		s.Width(s.Fill),
		s.Gap(16),
		s.Align(s.Stretch),
	)
	// agentsSearchRow is the row leading the personal directory: the search
	// field at its start, as LobeHub's personal mode leads with the search
	// box where a workspace shows its Segmented split instead.
	agentsSearchRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(12),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.Width(s.Fill),
	)
	// agentsSearchStyle is the search field: LobeHub's 240 DIP cap.
	agentsSearchStyle = s.Of(
		s.Width(s.Fill),
		s.MaxWidth(240),
	)
	// agentGrid is LobeHub's AgentCardGrid: as many 260 DIP columns as the
	// content holds, each card sharing its column's width, 16 DIP apart.
	agentGrid = s.Of(
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Columns(s.RepeatAutoFill(s.Fr(1).Min(agentCardMinColumn))),
		s.Gap(agentGridGap),
	)
	// agentCardShadow is the lift under a hovered card, LobeHub's
	// boxShadowTertiary.
	agentCardShadow = s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.12)}
	// agentCard is LobeHub's AgentCard: a bordered block on the content's
	// face, its cover band over the avatar, name and description centred
	// below, and under the pointer it rises a DIP with a shadow.
	agentCard = s.Of(
		s.Direction(s.Vertical),
		s.Align(s.Stretch),
		s.Justify(s.Start),
		s.NoShrink(false),
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Background(s.Palette.Background),
		s.BorderWidth(1),
		s.BorderColor(s.Palette.Border),
		s.Radius(12),
		s.Overflow(s.Clip),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Y(-1), s.Shadow(agentCardShadow)),
	)
	// agentCover is the card's cover band: straight-edged, 80 DIP tall,
	// across the card's full width — the card's rounded corners clip only
	// its top two corners.
	agentCover = s.Of(
		s.Width(s.Fill),
		s.Height(agentCoverHeight),
		s.NoShrink(true),
	)
	// agentCoverNeutral is the band of an agent without an avatar: the
	// neutral fill that stays when there is no avatar colour to tint it.
	agentCoverNeutral = s.Of(s.Background(s.Palette.SurfaceHover))
	// agentCardBody is the card's centred column under the cover: the
	// avatar pulled up over the cover's bottom edge, the name and the
	// description, 16 DIP clear of the card's sides and bottom.
	agentCardBody = s.Of(
		s.Width(s.Fill),
		s.Padding(0, 16, 16, 16),
		s.Gap(0),
		s.Align(s.Center),
	)
	// agentAvatarRingStyle is the round avatar: LobeHub's 56 DIP ring around
	// the 50 DIP face, its 3 DIP rim in the card's own face where it
	// straddles the cover's bottom edge.
	agentAvatarRingStyle = s.Of(
		s.Width(agentAvatarSize),
		s.Height(agentAvatarSize),
		s.NoShrink(true),
		s.MarginTop(-agentAvatarSize/2),
		s.Radius(agentAvatarSize/2),
		s.BorderWidth(agentAvatarWidth),
		s.BorderColor(s.Palette.Background),
		s.Align(s.Center),
		s.Justify(s.Center),
	)
	// agentAvatarInitial is the avatar's first letter, white on the avatar
	// colour.
	agentAvatarInitial = s.Of(
		s.FontSize(20),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Hex("#ffffff")),
	)
	// agentCardName is the card's name: the agent's title on one centred
	// line, cut with an ellipsis where the card is narrower.
	agentCardName = s.Of(
		s.Width(s.Fill),
		s.MarginTop(8),
		s.FontSize(14),
		s.FontWeight(s.Semibold),
		s.LineHeight(22.0/14.0),
		s.TextAlign(s.Center),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	// agentCardDescription is the card's description: two centred lines at
	// most, cut with an ellipsis, below the name.
	agentCardDescription = s.Of(
		s.Width(s.Fill),
		s.MarginTop(8),
		s.FontSize(12),
		s.LineHeight(18.0/12.0),
		s.MaxLines(2),
		s.TextAlign(s.Center),
		s.TextColor(s.Palette.TextMuted),
		s.BreakAll(true),
	)
)

// initAgents sets up the Agents directory's state: the search field's text,
// empty at start. It runs once, from the shell's constructors.
func (sh *Shell) initAgents() {
	sh.agentQuery = ui.NewSignal("")
}

// resetAgentsState empties the Agents directory's search field, as signing
// out does.
func (sh *Shell) resetAgentsState() {
	if sh.agentQuery != nil {
		sh.agentQuery.Set("")
	}
}

// agentsSection is the Agents section once signed in: an open agent's chat
// while there is one, LobeHub's Agents directory otherwise.
func (sh *Shell) agentsSection() {
	ui.Show(func() bool { return sh.chatOpen != nil && sh.chatOpen.Get() }, func() {
		sh.chatView()
	}, func() {
		sh.agentsListSection()
	})
}

// agentsListSection is the Agents section with no chat open: "Loading
// agents…" while the session loads, the error message with Retry when the
// load failed, and LobeHub's Agents directory once the agents loaded — the
// heading's search field over the wall of agent cards.
func (sh *Shell) agentsListSection() {
	ui.Show(func() bool { return sh.sessionStatus.Get() == session.Loading }, func() {
		ui.Text("Loading agents…").Key("agents-loading").Style(placeholder)
	})
	ui.Show(func() bool { return sh.sessionStatus.Get() == session.Ready }, func() {
		sh.agentsDirectoryView()
	})
	ui.Show(func() bool { return sh.sessionStatus.Get() == session.Error }, func() {
		ui.Text(func() string { return sh.sessionError.Get() }).Style(alertText)
		ui.Button("Retry").Key("retry-session").OnClick(sh.retrySession)
	})
}

// agentsDirectoryView is the loaded directory: the search field leading the
// content, the wall of agent cards under it, in a scroll lane so a wall
// taller than the window scrolls.
func (sh *Shell) agentsDirectoryView() {
	ui.ScrollView().Style(agentsScroll).Key("agents-directory").Children(func() {
		ui.Column().Style(agentsDirectory).Children(func() {
			ui.Row().Style(agentsSearchRow).Children(func() {
				sh.agentsSearchField()
			})
			sh.agentsMatchesView()
		})
	})
}

// agentsSearchField is the directory's search field: MyGo's search field (a
// magnifier, and a clear control while it holds text) carrying LobeHub's
// "Search agent..." placeholder, named "Search agents" for assistive
// technology and capped at 240 DIP. Typing filters the cards as it goes.
func (sh *Shell) agentsSearchField() {
	field := ui.SearchField(sh.agentQuery)
	field.Key("agents-search")
	field.Label(agentsSearchLabel)
	field.Placeholder(agentsSearchPlaceholder)
	field.Style(agentsSearchStyle)
}

// agentsMatchesView is what the directory shows under its search field: the
// wall of the agents the search matches, or the empty state — "No search
// results found" for a search that matches nothing, "No agents yet" when the
// account holds no agent at all.
func (sh *Shell) agentsMatchesView() {
	ui.Show(func() bool { return len(sh.filteredAgents()) == 0 }, func() {
		ui.Show(sh.agentsSearching, func() {
			ui.Text(agentsSearchEmpty).Key("agents-search-empty").Style(placeholder)
		}, func() {
			ui.Text(agentsNone).Key("agents-empty").Style(placeholder)
		})
	}, func() {
		sh.agentsGridView()
	})
}

// agentsSearching reports, for a binding, whether the search field holds a
// keyword: a space-only text searches for nothing.
func (sh *Shell) agentsSearching() bool {
	return sh.agentQuery != nil && strings.TrimSpace(sh.agentQuery.Get()) != ""
}

// agentsGridView is AgentCardGrid holding a card per agent the search
// matches, in server order.
func (sh *Shell) agentsGridView() {
	ui.Box().Style(agentGrid).Key("agents-grid").Children(func() {
		ui.For(sh.filteredAgents, func(a agents.Agent) string { return a.Id }, func(a agents.Agent) {
			sh.agentCardView(a)
		})
	})
}

// filteredAgents returns the agents the directory lists: the loaded agents in
// server order, narrowed by the search text — case-insensitively matching an
// agent's title or its description, as LobeHub's filter does. An empty search
// keeps the whole list.
func (sh *Shell) filteredAgents() []agents.Agent {
	list := sh.agentList.Get()
	if sh.agentQuery == nil {
		return list
	}
	q := strings.ToLower(strings.TrimSpace(sh.agentQuery.Get()))
	if q == "" {
		return list
	}
	out := make([]agents.Agent, 0, len(list))
	for _, a := range list {
		if agentMatchesQuery(a, q) {
			out = append(out, a)
		}
	}
	return out
}

// agentMatchesQuery reports whether a's card title or description holds the
// lower-cased search keyword q.
func agentMatchesQuery(a agents.Agent, q string) bool {
	if strings.Contains(strings.ToLower(agentCardTitle(a)), q) {
		return true
	}
	return a.Description != nil && strings.Contains(strings.ToLower(*a.Description), q)
}

// agentCardTitle returns the name on a's card: its Title, or LobeHub's
// "Untitled agent" when the title is blank.
func agentCardTitle(a agents.Agent) string {
	if a.Title != nil {
		if title := strings.TrimSpace(*a.Title); title != "" {
			return title
		}
	}
	return agentsUntitled
}

// agentDescription returns a's description for its card, trimmed, and ""
// when it has none.
func agentDescription(a agents.Agent) string {
	if a.Description == nil {
		return ""
	}
	return strings.TrimSpace(*a.Description)
}

// agentCardView is one agent's card in the wall: LobeHub's AgentCard — the
// cover band tinted from the agent's avatar, the circular avatar straddling
// the cover's bottom edge, the centred name on one line and the two-line
// description when it has one. A click opens the agent's chat, as the old
// row did.
func (sh *Shell) agentCardView(a agents.Agent) {
	title := agentCardTitle(a)
	card := ui.ButtonBase().Key("agent-card-" + a.Id).Label(title).Style(agentCard)
	card.OnClick(func() { sh.openChat(a) })
	card.Children(func() {
		cover := agentCover
		if tint, ok := agentCoverTint(a); ok {
			cover = s.Of(agentCover, s.Background(tint))
		} else {
			cover = s.Of(agentCover, agentCoverNeutral)
		}
		ui.Box().Key("agent-cover-" + a.Id).Style(cover)
		ui.Column().Style(agentCardBody).Children(func() {
			sh.agentCardAvatar(a, title)
			ui.Text(title).Style(agentCardName)
			if desc := agentDescription(a); desc != "" {
				ui.Text(desc).Style(agentCardDescription)
			}
		})
	})
}

// agentCardAvatar is the card's circular avatar: the 50 DIP face inside the
// 56 DIP ring, drawn as the rest of the shell's avatars are — the agent's
// first letter on its avatar colour. Assistive technology skips the face:
// the card's button already names the agent.
func (sh *Shell) agentCardAvatar(a agents.Agent, title string) {
	box := ui.Box().Style(s.Of(agentAvatarRingStyle, s.Background(agentAvatarFill(a, title))))
	box.AccessHidden(true)
	box.Children(func() {
		ui.Text(avatarInitial(title)).Style(agentAvatarInitial)
	})
}

// agentAvatarFill returns the colour of a's avatar face: the swatch its
// avatar picks, else the swatch LobeHub's generated character seeded by its
// id wears, and for an agent without an avatar the shell's hashed tile
// colour for its name.
func agentAvatarFill(a agents.Agent, title string) s.Color {
	if key, ok := agentAvatarKey(a); ok {
		return agentAvatarPalette[key]
	}
	return avatarColor(title)
}

// agentCoverTint returns the fill of a's cover band and whether the agent has
// an avatar to take the tint from: an agent without an avatar keeps the
// neutral band.
func agentCoverTint(a agents.Agent) (s.Color, bool) {
	key, ok := agentAvatarKey(a)
	if !ok {
		return s.Color{}, false
	}
	return agentTints[key], true
}

// defaultAgentAvatar is the legacy default avatar image LobeHub treats as no
// avatar of the agent's own.
const defaultAgentAvatar = "/avatars/agent-default.png"

// agentAvatarKey returns the generated-avatar palette key of a's avatar and
// whether the agent wears an avatar at all: the colour its
// `agent-avatar:<shape>:<colour>` choice picks, or the colour LobeHub's
// generated character seeded by the agent's id wears for any other avatar. An
// agent with no avatar (blank, or the legacy default image) has none.
func agentAvatarKey(a agents.Agent) (string, bool) {
	avatar := ""
	if a.Avatar != nil {
		avatar = strings.TrimSpace(*a.Avatar)
	}
	if avatar == "" || avatar == defaultAgentAvatar {
		return "", false
	}
	if key, ok := parseAgentAvatarColor(avatar); ok {
		return key, true
	}
	return agentSeedColor(a.Id), true
}

// parseAgentAvatarColor reads the palette key of an
// `agent-avatar:<shape>:<colour>` value, as @lobehub/ui's parseAgentAvatar
// does: the shape must be one of the character's and the colour one of the
// palette's.
func parseAgentAvatarColor(v string) (string, bool) {
	parts := strings.Split(v, ":")
	if len(parts) != 3 || parts[0] != "agent-avatar" {
		return "", false
	}
	if !slices.Contains(agentAvatarShapes, parts[1]) {
		return "", false
	}
	if _, ok := agentAvatarPalette[parts[2]]; !ok {
		return "", false
	}
	return parts[2], true
}

// agentSeedColor returns the palette key LobeHub's generated character picks
// for an agent without a picked colour: AGENT_AVATAR_COLORS[(hash >>> 3) %
// len], the hash of "lh3174:"+id @lobehub/ui's getAgentAvatarTraits takes.
func agentSeedColor(id string) string {
	h := agentSeedHash("lh3174:" + id)
	return agentAvatarColors[(h>>3)%uint32(len(agentAvatarColors))]
}

// agentSeedHash is @lobehub/ui's hashSeed: FNV-1a over the seed's bytes,
// then the murmur3 finalizer.
func agentSeedHash(seed string) uint32 {
	h := uint32(0x811c9dc5)
	for i := 0; i < len(seed); i++ {
		h ^= uint32(seed[i])
		h *= 16777619
	}
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return h
}
