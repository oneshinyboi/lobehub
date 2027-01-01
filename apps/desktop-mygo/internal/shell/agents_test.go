package shell

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/api/agents"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// agentCards returns the Agents directory's cards among titles, in the
// window's order: the content area's buttons named one of the titles, right
// of the sidebar.
func agentCards(tt *ui.Tester, titles ...string) []ui.AccessInfo {
	want := make(map[string]bool, len(titles))
	for _, title := range titles {
		want[title] = true
	}
	var out []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Bounds.X >= SidebarWidth && want[a.Name] {
			out = append(out, a)
		}
	}
	return out
}

// directoryCard returns the Agents directory's card named title.
func directoryCard(t *testing.T, tt *ui.Tester, title string) ui.AccessInfo {
	t.Helper()
	cards := agentCards(tt, title)
	if len(cards) == 0 {
		t.Fatalf("no agent card %q in the directory; texts %q", title, tt.Texts())
	}
	return cards[0]
}

// agentCardTitles returns the names of the Agents directory's cards among
// titles, in the window's order.
func agentCardTitles(tt *ui.Tester, titles ...string) []string {
	cards := agentCards(tt, titles...)
	out := make([]string, 0, len(cards))
	for _, c := range cards {
		out = append(out, c.Name)
	}
	return out
}

// searchAgents replaces the Agents directory's search text with q: clicks
// the search field, selects what it holds and types q.
func searchAgents(t *testing.T, tt *ui.Tester, q string) {
	t.Helper()
	if err := tt.Click(agentsSearchLabel); err != nil {
		t.Fatalf("click %s: %v", agentsSearchLabel, err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(q)
	tt.Frame()
}

// near reports whether a and b are within tol of each other.
func near(a, b, tol float32) bool { return a >= b-tol && a <= b+tol }

// samePixel reports whether two drawn colours match, allowing the rounding of
// antialiased edges.
func samePixel(a, b color.RGBA) bool {
	diff := func(x, y uint8) int {
		d := int(x) - int(y)
		if d < 0 {
			d = -d
		}
		return d
	}
	return diff(a.R, b.R) <= 2 && diff(a.G, b.G) <= 2 && diff(a.B, b.B) <= 2
}

// saturated reports whether c carries a colour — its channels spread by more
// than 16 — as an avatar swatch and the cover it tints do, where the neutral
// cover fill and the card's face do not.
func saturated(c color.RGBA) bool {
	hi := max(int(c.R), int(c.G), int(c.B))
	lo := min(int(c.R), int(c.G), int(c.B))
	return hi-lo > 16
}

// coverBand returns the first and last row of the card's cover band, scanning
// down the card's inside left edge: the rows carrying the band's fill.
func coverBand(img *image.RGBA, card ui.Rect) (top, bottom int) {
	x := int(card.X) + 8
	band := img.RGBAAt(x, int(card.Y)+10)
	top = -1
	for y := int(card.Y); y < int(card.Y+card.H); y++ {
		if samePixel(img.RGBAAt(x, y), band) {
			top = y
			break
		}
	}
	if top < 0 {
		return -1, -1
	}
	bottom = top
	for y := top; y < int(card.Y+card.H); y++ {
		if !samePixel(img.RGBAAt(x, y), band) {
			break
		}
		bottom = y
	}
	return top, bottom
}

// TestAgentsDirectoryShowsSearchAndCards checks LobeHub's Agents directory in
// personal mode: the page heading with the search field leading the content,
// the responsive wall of agent cards under it — a card per agent in server
// order, the cover band tinted from the avatar (neutral without one), the
// circular avatar straddling the band's bottom edge, the centred name
// ("Untitled agent" when blank) and the description.
func TestAgentsDirectoryShowsSearchAndCards(t *testing.T) {
	geekblue := "agent-avatar:lobot:geekblue"
	descResearcher := "Finds sources and cites them"
	descWriter := "Writes long posts"
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			sessiontest.Agent{Id: "agt-1", Title: strptr("Researcher"), Description: strptr(descResearcher), Avatar: &geekblue},
			sessiontest.Agent{Id: "agt-2", Title: strptr("Writer"), Description: strptr(descWriter)},
			sessiontest.Agent{Id: "agt-3"},
		)
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Researcher") })

	// The page heading is the Agents section's heading, in the content.
	heading := headingBounds(t, f.tt, agentsTitle)
	if heading.X < SidebarWidth {
		t.Errorf("Agents heading at x=%v is not in the content", heading.X)
	}

	// The search field leads the content: LobeHub's "Search agent..."
	// placeholder, a search field to assistive technology, capped at 240 DIP.
	field, ok := f.tt.AccessByRole(ui.RoleTextField, agentsSearchLabel)
	if !ok {
		t.Fatalf("agent search field missing; texts %q", f.tt.Texts())
	}
	if field.Placeholder != agentsSearchPlaceholder {
		t.Errorf("search field placeholder = %q, want %q", field.Placeholder, agentsSearchPlaceholder)
	}
	if !field.Search {
		t.Errorf("search field is not a search field: %+v", field)
	}
	if field.Bounds.W > 240.5 {
		t.Errorf("search field width = %v, want at most 240", field.Bounds.W)
	}
	if field.Bounds.X < SidebarWidth {
		t.Errorf("search field at x=%v is not in the content", field.Bounds.X)
	}

	// The card wall: a card per agent in server order, filling one row of
	// equal columns at least 260 DIP wide, 16 DIP apart, under the search.
	titles := []string{"Researcher", "Writer", "Untitled agent"}
	cards := agentCards(f.tt, titles...)
	if got := agentCardTitles(f.tt, titles...); !slices.Equal(got, titles) {
		t.Fatalf("agent cards %q, want %q in server order; texts %q", got, titles, f.tt.Texts())
	}
	for _, c := range cards {
		if c.Bounds.X < SidebarWidth {
			t.Errorf("card %q at x=%v is not in the content", c.Name, c.Bounds.X)
		}
		if c.Bounds.W < agentCardMinColumn {
			t.Errorf("card %q width = %v, want at least %d", c.Name, c.Bounds.W, agentCardMinColumn)
		}
		if c.Bounds.Y <= field.Bounds.Y+field.Bounds.H {
			t.Errorf("card %q at y=%v is not under the search field (bottom %v)", c.Name, c.Bounds.Y, field.Bounds.Y+field.Bounds.H)
		}
	}
	for i := 1; i < len(cards); i++ {
		if !near(cards[i].Bounds.Y, cards[0].Bounds.Y, 0.5) {
			t.Errorf("card %q at y=%v is not on its row (%v)", cards[i].Name, cards[i].Bounds.Y, cards[0].Bounds.Y)
		}
		if !near(cards[i].Bounds.W, cards[0].Bounds.W, 0.5) {
			t.Errorf("card %q width = %v, want the column width %v", cards[i].Name, cards[i].Bounds.W, cards[0].Bounds.W)
		}
		gap := cards[i].Bounds.X - (cards[i-1].Bounds.X + cards[i-1].Bounds.W)
		if !near(gap, agentGridGap, 0.5) {
			t.Errorf("gap between %q and %q = %v, want %d", cards[i-1].Name, cards[i].Name, gap, agentGridGap)
		}
	}

	// The description shows inside its card, centred under the avatar.
	researcher := cards[0]
	descBox, ok := f.tt.Find(descResearcher)
	if !ok {
		t.Fatalf("the description %q is not shown; texts %q", descResearcher, f.tt.Texts())
	}
	if descBox.X < researcher.Bounds.X || descBox.X+descBox.W > researcher.Bounds.X+researcher.Bounds.W {
		t.Errorf("description box %v is not inside its card %v", descBox, researcher.Bounds)
	}
	descCentre := descBox.X + descBox.W/2
	cardCentre := researcher.Bounds.X + researcher.Bounds.W/2
	if !near(descCentre, cardCentre, 2) {
		t.Errorf("description centre x=%v, want the card's centre %v", descCentre, cardCentre)
	}

	img := f.tt.Image()

	// The cover band is the top 80 DIP of the card, tinted from the avatar's
	// colour for an agent that has one and the neutral fill for one without.
	bandTop, bandBottom := coverBand(img, researcher.Bounds)
	if bandTop < 0 {
		t.Fatalf("no cover band found on the researcher card %v", researcher.Bounds)
	}
	if h := bandBottom - bandTop + 1; h < agentCoverHeight-2 || h > agentCoverHeight+2 {
		t.Errorf("cover band height = %d, want %d", h, agentCoverHeight)
	}
	x := int(researcher.Bounds.X) + 8
	tint := img.RGBAAt(x, bandTop+10)
	if !saturated(tint) {
		t.Errorf("cover band %v is not tinted from the avatar colour", tint)
	}
	writer := directoryCard(t, f.tt, "Writer")
	writerTop, _ := coverBand(img, writer.Bounds)
	if writerTop < 0 {
		t.Fatalf("no cover band found on the writer card %v", writer.Bounds)
	}
	wx := int(writer.Bounds.X) + 8
	neutral := img.RGBAAt(wx, writerTop+10)
	if saturated(neutral) {
		t.Errorf("cover band of the avatared-less agent %v is not the neutral fill", neutral)
	}
	surface := img.RGBAAt(x, bandBottom+12)
	if samePixel(neutral, surface) {
		t.Errorf("neutral cover band %v and the card face %v are the same", neutral, surface)
	}

	// The circular avatar straddles the cover's bottom edge: its face colour
	// shows both above and below the band's last row.
	cx := int(cardCentre)
	faceAbove := img.RGBAAt(cx, bandBottom-16)
	faceBelow := img.RGBAAt(cx, bandBottom+16)
	if !saturated(faceAbove) {
		t.Errorf("avatar face at (%d, %d) = %v is not its colour", cx, bandBottom-16, faceAbove)
	}
	if !samePixel(faceAbove, faceBelow) {
		t.Errorf("avatar face above the cover edge = %v, below = %v, want the same", faceAbove, faceBelow)
	}
	if !samePixel(img.RGBAAt(cx, bandTop+10), tint) {
		// The band shows above the avatar at the card's centre too.
		t.Errorf("band at the card centre = %v, want its tint %v", img.RGBAAt(cx, bandTop+10), tint)
	}
	belowAvatar := img.RGBAAt(cx, bandBottom+32)
	if !samePixel(belowAvatar, surface) {
		t.Errorf("pixel below the avatar = %v, want the card face %v", belowAvatar, surface)
	}
}

// TestAgentsDirectoryCardHoverLifts checks that pointing at a card lifts it a
// DIP and casts its shadow, and that moving off puts it back.
func TestAgentsDirectoryCardHoverLifts(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(sessiontest.Agent{Id: "agt-1", Title: strptr("Researcher"), Description: strptr("Finds sources")})
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Researcher") })

	rest := directoryCard(t, f.tt, "Researcher")
	cx := int(rest.Bounds.X + rest.Bounds.W/2)
	below := int(rest.Bounds.Y+rest.Bounds.H) + 3
	img := f.tt.Image()
	background := img.RGBAAt(cx, int(rest.Bounds.Y+rest.Bounds.H)+30)
	if under := img.RGBAAt(cx, below); !samePixel(under, background) {
		t.Errorf("shadow under the card at rest: %v where the background is %v", under, background)
	}

	f.tt.MoveTo(rest.Bounds.Center())
	hovered := directoryCard(t, f.tt, "Researcher")
	if !near(hovered.Bounds.Y, rest.Bounds.Y-1, 0.01) {
		t.Errorf("hovered card at y=%v, want %v (one DIP up)", hovered.Bounds.Y, rest.Bounds.Y-1)
	}
	img = f.tt.Image()
	if under := img.RGBAAt(cx, below); samePixel(under, background) {
		t.Errorf("no shadow under the hovered card at (%d, %d): %v is the background", cx, below, under)
	}

	f.tt.MoveTo(ui.Point{X: 4, Y: 4})
	back := directoryCard(t, f.tt, "Researcher")
	if !near(back.Bounds.Y, rest.Bounds.Y, 0.01) {
		t.Errorf("card after moving off at y=%v, want %v", back.Bounds.Y, rest.Bounds.Y)
	}
}

// TestAgentsDirectorySearchFiltersCards checks that the search field filters
// the cards as it is typed, case-insensitively by title and description,
// that a search matching nothing shows LobeHub's no-result text, and that
// the clear control empties the field and brings the wall back.
func TestAgentsDirectorySearchFiltersCards(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			sessiontest.Agent{Id: "agt-1", Title: strptr("Researcher"), Description: strptr("Finds sources and cites them")},
			sessiontest.Agent{Id: "agt-2", Title: strptr("Writer"), Description: strptr("Writes long posts")},
			sessiontest.Agent{Id: "agt-3", Title: strptr("Reviewer"), Description: strptr("Checks the draft")},
		)
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Researcher") })

	titles := []string{"Researcher", "Writer", "Reviewer"}
	if got := agentCardTitles(f.tt, titles...); !slices.Equal(got, titles) {
		t.Fatalf("agent cards %q, want %q at start", got, titles)
	}

	// A description word in capitals matches its agent, case-insensitively.
	searchAgents(t, f.tt, "CITES")
	if got := agentCardTitles(f.tt, titles...); !slices.Equal(got, []string{"Researcher"}) {
		t.Errorf("cards for %q = %q, want [Researcher]", "CITES", got)
	}
	if f.tt.HasExactText(agentsSearchEmpty) {
		t.Errorf("no-result text shown with a match; texts %q", f.tt.Texts())
	}

	// A title word matches its agent.
	searchAgents(t, f.tt, "writer")
	if got := agentCardTitles(f.tt, titles...); !slices.Equal(got, []string{"Writer"}) {
		t.Errorf("cards for %q = %q, want [Writer]", "writer", got)
	}

	// A word matching no title or description shows the no-result text, not
	// the empty directory's.
	searchAgents(t, f.tt, "zzz-no-such-agent")
	if got := agentCardTitles(f.tt, titles...); len(got) != 0 {
		t.Errorf("cards for a missing word = %q, want none", got)
	}
	if !f.tt.HasExactText(agentsSearchEmpty) {
		t.Errorf("no-result text %q missing; texts %q", agentsSearchEmpty, f.tt.Texts())
	}
	if f.tt.HasExactText(agentsNone) {
		t.Errorf("empty directory text shown for a search without matches; texts %q", f.tt.Texts())
	}

	// The field's clear control empties it and brings the whole wall back.
	if got := len(buttonsNamed(f.tt, "Clear")); got != 1 {
		t.Fatalf("Clear controls in the filled search field = %d, want 1", got)
	}
	if err := f.tt.Click("Clear"); err != nil {
		t.Fatalf("click Clear: %v", err)
	}
	f.tt.Frame()
	if got := agentCardTitles(f.tt, titles...); !slices.Equal(got, titles) {
		t.Errorf("cards after Clear = %q, want %q", got, titles)
	}
	if f.tt.HasExactText(agentsSearchEmpty) {
		t.Errorf("no-result text kept after Clear; texts %q", f.tt.Texts())
	}
	if field, ok := f.tt.AccessByRole(ui.RoleTextField, agentsSearchLabel); !ok || field.Value != "" {
		t.Errorf("search field after Clear = %+v (present %v), want empty", field, ok)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestAgentsDirectoryEmptyKeepsSearchAndEmptyText checks the empty directory:
// the search field still leads it, "No agents yet" shows while the search is
// empty, and "No search results found" once the search matches nothing.
func TestAgentsDirectoryEmptyKeepsSearchAndEmptyText(t *testing.T) {
	f := newSessionFixture(t, nil)
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the empty state", func() bool {
		return slices.Contains(contentTexts(f.tt), agentsNone)
	})

	field, ok := f.tt.AccessByRole(ui.RoleTextField, agentsSearchLabel)
	if !ok {
		t.Fatalf("agent search field missing for the empty directory; texts %q", f.tt.Texts())
	}
	if field.Placeholder != agentsSearchPlaceholder {
		t.Errorf("search field placeholder = %q, want %q", field.Placeholder, agentsSearchPlaceholder)
	}
	searchAgents(t, f.tt, "anything")
	if got := contentTexts(f.tt); !slices.Contains(got, agentsSearchEmpty) {
		t.Errorf("no-result text %q missing; content %q", agentsSearchEmpty, got)
	}
	if got := contentTexts(f.tt); slices.Contains(got, agentsNone) {
		t.Errorf("empty directory text shown beside the no-result text; content %q", got)
	}
}

// TestAgentsDirectoryCardOpensChat checks that clicking a card opens that
// agent's chat through the existing flow: the chat's header names the agent,
// the chat replaces the directory and the new chat's composer is there.
func TestAgentsDirectoryCardOpensChat(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			sessiontest.Agent{Id: "agt-1", Title: strptr("Researcher"), Description: strptr("Finds sources")},
			sessiontest.Agent{Id: "agt-2", Title: strptr("Writer")},
		)
	})
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents to load", func() bool { return f.tt.HasExactText("Researcher") })

	card := directoryCard(t, f.tt, "Writer")
	f.tt.ClickAt(card.Bounds.Center())
	f.tt.Frame()
	eventually(t, f.tt, "the agent's chat", func() bool { return f.tt.HasExactText("Back to agents") })
	if hb := headingBounds(t, f.tt, "Writer"); hb.X < SidebarWidth {
		t.Errorf("chat header %q at x=%v is not in the content", "Writer", hb.X)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok {
		t.Errorf("chat composer missing after the card's click; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, agentsSearchLabel); ok {
		t.Errorf("agents directory still shown under the open chat; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestAgentCardHelpers checks the pure parts of the directory: the card's
// name and description, the search match, and the avatar palette key its
// cover is tinted from — LobeHub's generated-character seed and picked
// colour.
func TestAgentCardHelpers(t *testing.T) {
	blank := "   "
	title := "  Researcher  "
	if got := agentCardTitle(agents.Agent{Id: "agt-1"}); got != agentsUntitled {
		t.Errorf("card title without a title = %q, want %q", got, agentsUntitled)
	}
	if got := agentCardTitle(agents.Agent{Id: "agt-1", Title: &blank}); got != agentsUntitled {
		t.Errorf("card title with a blank title = %q, want %q", got, agentsUntitled)
	}
	if got := agentCardTitle(agents.Agent{Id: "agt-1", Title: &title}); got != "Researcher" {
		t.Errorf("card title = %q, want Researcher", got)
	}

	desc := "  Finds sources  "
	if got := agentDescription(agents.Agent{Id: "agt-1"}); got != "" {
		t.Errorf("description without a description = %q, want empty", got)
	}
	if got := agentDescription(agents.Agent{Id: "agt-1", Description: &desc}); got != "Finds sources" {
		t.Errorf("description = %q, want Finds sources", got)
	}

	a := agents.Agent{Id: "agt-1", Title: &title, Description: &desc}
	for _, tc := range []struct {
		q    string
		want bool
	}{
		{"research", true}, // the title
		{"sources", true},  // the description
		{"writer", false},
	} {
		if got := agentMatchesQuery(a, tc.q); got != tc.want {
			t.Errorf("agentMatchesQuery(%q) = %v, want %v", tc.q, got, tc.want)
		}
	}
	if got := agentMatchesQuery(agents.Agent{Id: "agt-3"}, "untitled"); !got {
		t.Errorf("agentMatchesQuery(untitled) on an untitled agent = false, want true")
	}

	// The generated-character colour seed: LobeHub's getAgentAvatarTraits
	// hash of "lh3174:" plus the id picks the palette key.
	for id, want := range map[string]string{
		"agt-1": "green",
		"agt-a": "red",
		"agt-c": "magenta",
	} {
		if got := agentSeedColor(id); got != want {
			t.Errorf("agentSeedColor(%q) = %q, want %q", id, got, want)
		}
	}

	// Whether the agent has an avatar, and the palette key its cover is
	// tinted from.
	picked := "agent-avatar:lobot:geekblue"
	ink := "agent-avatar:lobot:ink"
	badColour := "agent-avatar:lobot:chartreuse"
	badShape := "agent-avatar:nosuchshape:geekblue"
	url := "https://example.com/avatar.png"
	empty := "  "
	defaultAvatar := "/avatars/agent-default.png"
	for _, tc := range []struct {
		name   string
		avatar *string
		want   string
		ok     bool
	}{
		{"no avatar", nil, "", false},
		{"blank avatar", &empty, "", false},
		{"legacy default avatar", &defaultAvatar, "", false},
		{"picked colour", &picked, "geekblue", true},
		{"picked ink", &ink, "ink", true},
		{"unknown colour seeds", &badColour, "green", true},
		{"unknown shape seeds", &badShape, "green", true},
		{"image avatar seeds", &url, "green", true},
	} {
		got, ok := agentAvatarKey(agents.Agent{Id: "agt-1", Avatar: tc.avatar})
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: agentAvatarKey = %q, %v, want %q, %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}

	// The cover band is tinted only for an agent with an avatar.
	if _, ok := agentCoverTint(agents.Agent{Id: "agt-1"}); ok {
		t.Errorf("agentCoverTint of an agent without an avatar = tinted, want neutral")
	}
	tint, ok := agentCoverTint(agents.Agent{Id: "agt-1", Avatar: &picked})
	if !ok {
		t.Fatalf("agentCoverTint of an agent with an avatar = neutral, want tinted")
	}
	if tint == agentTints["geekblue"] && tint == agentTints["red"] {
		t.Errorf("cover tints of geekblue and red are the same: %v", tint)
	}
}
