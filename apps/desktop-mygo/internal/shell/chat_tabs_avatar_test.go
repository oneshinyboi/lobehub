package shell

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// avatarTabsFixture returns a signed-in shell whose one agent Researcher
// wears the red generated avatar (agent-avatar:cat:red) and has count saved
// conversations — Topic 01 .. Topic NN — each with an assistant answer.
func avatarTabsFixture(t *testing.T, count int) *sessionFixture {
	t.Helper()
	topics := make([]sessiontest.Topic, 0, count)
	for i := 1; i <= count; i++ {
		topics = append(topics, sessiontest.Topic{Id: fmt.Sprintf("t-%02d", i), Title: strptr(fmt.Sprintf("Topic %02d", i))})
	}
	return newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		agent := chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful.")
		picked := "agent-avatar:cat:red"
		agent.Avatar = &picked
		s.SetAgents(agent)
		s.SetTopics("agt-1", topics...)
		for i := 1; i <= count; i++ {
			s.SetMessages(fmt.Sprintf("t-%02d", i), sessiontest.Message{
				Id:      fmt.Sprintf("m-%02d", i),
				Role:    "assistant",
				Content: strptr(fmt.Sprintf("Topic %02d answer", i)),
			})
		}
	})
}

// topicTabName returns the title the tab of Topic NN (of Researcher) shows:
// the conversation's title and the agent's name, as LobeHub composes them.
func topicTabName(i int) string {
	return fmt.Sprintf("Topic %02d · Researcher", i)
}

// openTopicTabs opens the agent's chat on its first conversation and then
// opens each further conversation in a fresh tab from the strip's + button,
// leaving the last active.
func openTopicTabs(t *testing.T, f *sessionFixture, count int) {
	t.Helper()
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("Topic 01") })
	for i := 1; i <= count; i++ {
		if i > 1 {
			f.sh.newTab()
		}
		f.sh.applyRoute(viewState{section: "agents", agent: "agt-1", topic: fmt.Sprintf("t-%02d", i)})
		f.tt.Frame()
	}
}

// tabInkColumns returns the first and last column of the tab at r that
// shows anything other than the tab's background, scanning the middle rows
// of the tab clear of its rounded corners, and the background colour
// sampled inside the tab's leading edge.
func tabInkColumns(img *image.RGBA, r ui.Rect) (first, last int, bg color.RGBA) {
	bg = img.RGBAAt(int(r.X)+4, int(r.Y+r.H/2))
	first, last = -1, -1
	for x := int(r.X) + 1; x < int(r.X+r.W)-1; x++ {
		for y := int(r.Y + 11); y <= int(r.Y+15); y++ {
			if !samePixel(img.RGBAAt(x, y), bg) {
				if first < 0 {
					first = x
				}
				last = x
				break
			}
		}
	}
	return first, last, bg
}

// tabHasInitial reports whether a light stroke — the avatar's first letter
// in white — shows inside the avatar box at r.
func tabHasInitial(img *image.RGBA, avatar ui.Rect) bool {
	for x := int(avatar.X) + 3; x < int(avatar.X+avatar.W)-3; x++ {
		for y := int(avatar.Y) + 3; y < int(avatar.Y+avatar.H)-3; y++ {
			c := img.RGBAAt(x, y)
			if c.R > 235 && c.G > 200 && c.B > 200 {
				return true
			}
		}
	}
	return false
}

// TestResolveChatTabTier checks LobeHub's resolveTabTier thresholds: icon
// below 58 DIP, narrow from 58, compact from 96 and full from 130.
func TestResolveChatTabTier(t *testing.T) {
	cases := []struct {
		width float32
		want  chatTabTier
	}{
		{32, chatTabTierIcon},
		{40, chatTabTierIcon},
		{57, chatTabTierIcon},
		{57.9, chatTabTierIcon},
		{58, chatTabTierNarrow},
		{72, chatTabTierNarrow},
		{95, chatTabTierNarrow},
		{95.9, chatTabTierNarrow},
		{96, chatTabTierCompact},
		{114, chatTabTierCompact},
		{129, chatTabTierCompact},
		{130, chatTabTierFull},
		{150, chatTabTierFull},
		{200, chatTabTierFull},
	}
	for _, tc := range cases {
		if got := resolveChatTabTier(tc.width); got != tc.want {
			t.Errorf("resolveChatTabTier(%v) = %v, want %v", tc.width, got, tc.want)
		}
	}
}

// TestShellChatTabAvatarLeads checks that every chat tab leads with the
// open agent's circular 16 DIP avatar — the agent's colour with its first
// letter on it, the fill the chat header draws — before its title, and that
// at the full tier (130 DIP and wider) the title and the close control show
// beside it.
func TestShellChatTabAvatarLeads(t *testing.T) {
	f := avatarTabsFixture(t, 2)
	openTopicTabs(t, f, 2)
	eventually(t, f.tt, "the active conversation's messages", func() bool {
		return f.tt.HasText("Topic 02 answer")
	})
	bounds := tabBounds(f.tt)
	for name, r := range bounds {
		if r.W < chatTabFullTierMin {
			t.Fatalf("tab %q width = %v, want a full-tier tab of at least %d DIP", name, r.W, chatTabFullTierMin)
		}
	}
	img := f.tt.Image()
	tabs := chatTabs(f.tt)
	if len(tabs) != 2 {
		t.Fatalf("tabs = %d, want 2", len(tabs))
	}
	for i, a := range tabs {
		r := a.Bounds
		// The avatar leads the tab, 8 DIP in: its fill shows at the left of
		// the box, before the title ink, with the first letter on it.
		bg := img.RGBAAt(int(r.X)+4, int(r.Y+r.H/2))
		fill := img.RGBAAt(int(r.X)+10, int(r.Y+r.H/2))
		if !saturated(fill) {
			t.Errorf("tab %d (%s): pixel at the avatar's leading edge = %v, want the agent's colour", i, a.Name, fill)
		}
		if samePixel(fill, bg) {
			t.Errorf("tab %d (%s): avatar fill %v equals the tab background %v", i, a.Name, fill, bg)
		}
		if other := img.RGBAAt(int(r.X)+20, int(r.Y+r.H/2)); !samePixel(fill, other) {
			t.Errorf("tab %d (%s): avatar pixels %v and %v differ, want one fill", i, a.Name, fill, other)
		}
		avatar := ui.Rect{X: r.X + chatTabAvatarInset, Y: r.Y + (chatTabHeight-chatTabAvatarSize)/2, W: chatTabAvatarSize, H: chatTabAvatarSize}
		if !tabHasInitial(img, avatar) {
			t.Errorf("tab %d (%s): no first letter drawn on the avatar %+v", i, a.Name, avatar)
		}
		// The title ink follows the avatar to its right: the first ink
		// stands at the avatar's leading inset, the last well past it.
		first, last, _ := tabInkColumns(img, r)
		if first < int(r.X)+7 || first > int(r.X)+10 {
			t.Errorf("tab %d (%s): first ink column at x=%d, want the avatar's leading edge near x=%.0f", i, a.Name, first, r.X+chatTabAvatarInset)
		}
		if last <= int(avatar.X+avatar.W)+20 {
			t.Errorf("tab %d (%s): ink ends at x=%d, want the title to the right of the avatar %+v", i, a.Name, last, avatar)
		}
		if _, ok := f.tt.AccessByRole(ui.RoleButton, "Close "+a.Name); !ok {
			t.Errorf("tab %d (%s): close control missing at the full tier; texts %q", i, a.Name, f.tt.Texts())
		}
	}
	// The panel's avatar is the colour the chat header's circular avatar
	// draws for the same agent.
	names := messagesText(f.tt, "Researcher")
	if len(names) == 0 {
		t.Fatalf("no assistant message header named Researcher; access %+v", messagesAccess(f.tt))
	}
	name := names[0]
	headerFill := img.RGBAAt(int(name.Bounds.X-8-24+6), int(name.Bounds.Y+name.Bounds.H/2))
	tabFill := img.RGBAAt(int(tabs[0].Bounds.X)+10, int(tabs[0].Bounds.Y+tabs[0].Bounds.H/2))
	if !saturated(headerFill) || !samePixel(headerFill, tabFill) {
		t.Errorf("chat header avatar fill = %v, tab avatar fill = %v, want the same agent colour", headerFill, tabFill)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabTierCompactAndNarrow checks the middle tiers: with 8
// tabs in the default window the inactive tabs sit at compact widths (96
// to 130 DIP) and show title and close control; with 12 tabs they sit at
// narrow widths (58 to 96 DIP) and show the title with no close control,
// while the active tab is still held at 150 DIP at the full tier.
func TestShellChatTabTierCompactAndNarrow(t *testing.T) {
	compact := avatarTabsFixture(t, 8)
	openTopicTabs(t, compact, 8)
	eventually(t, compact.tt, "the 8 tabs", func() bool { return len(chatTabs(compact.tt)) == 8 })
	cb := tabBounds(compact.tt)
	for name, r := range cb {
		switch name {
		case topicTabName(8):
			if r.W != chatTabActiveMinWidth {
				t.Errorf("active tab %q width = %v, want the %d DIP active hold", name, r.W, chatTabActiveMinWidth)
			}
		default:
			if r.W < chatTabCompactTierMin || r.W >= chatTabFullTierMin {
				t.Errorf("inactive tab %q width = %v, want a compact width of %d..%d DIP", name, r.W, chatTabCompactTierMin, chatTabFullTierMin)
			}
			if _, ok := compact.tt.AccessByRole(ui.RoleButton, "Close "+name); !ok {
				t.Errorf("compact tab %q has no close control; texts %q", name, compact.tt.Texts())
			}
			// The title shows after the avatar at the compact tier too.
			first, last, _ := tabInkColumns(compact.tt.Image(), r)
			if first < 0 || last <= first+chatTabAvatarSize {
				t.Errorf("compact tab %q ink runs x=%d..%d, want the title after the avatar", name, first, last)
			}
		}
	}
	if _, ok := compact.tt.AccessByRole(ui.RoleButton, "Close "+topicTabName(8)); !ok {
		t.Errorf("active compact-width-hold tab Topic 08 has no close control; texts %q", compact.tt.Texts())
	}

	narrow := avatarTabsFixture(t, 12)
	resizeForStrip(t, narrow.tt, 1026)
	openTopicTabs(t, narrow, 12)
	eventually(t, narrow.tt, "the 12 tabs", func() bool { return len(chatTabs(narrow.tt)) == 12 })
	nb := tabBounds(narrow.tt)
	img := narrow.tt.Image()
	for name, r := range nb {
		if name == topicTabName(12) {
			if r.W != chatTabActiveMinWidth {
				t.Errorf("active tab %q width = %v, want the %d DIP active hold", name, r.W, chatTabActiveMinWidth)
			}
			continue
		}
		if r.W < chatTabNarrowTierMin || r.W >= chatTabCompactTierMin {
			t.Errorf("inactive tab %q width = %v, want a narrow width of %d..%d DIP", name, r.W, chatTabNarrowTierMin, chatTabCompactTierMin)
		}
		if _, ok := narrow.tt.AccessByRole(ui.RoleButton, "Close "+name); ok {
			t.Errorf("narrow tab %q offers a close control below the %d DIP compact tier", name, chatTabCompactTierMin)
		}
		// The avatar leads at the 8 DIP inset and the title ink runs on
		// to its right.
		first, last, _ := tabInkColumns(img, r)
		if first < int(r.X)+7 || first > int(r.X)+10 {
			t.Errorf("narrow tab %q first ink x=%d, want the avatar leading at x=%.0f", name, first, r.X+chatTabAvatarInset)
		}
		if last <= int(r.X)+chatTabAvatarInset+chatTabAvatarSize+16 {
			t.Errorf("narrow tab %q ink ends x=%d, want the title after the avatar", name, last)
		}
	}
	if _, ok := narrow.tt.AccessByRole(ui.RoleButton, "Close "+topicTabName(12)); !ok {
		t.Errorf("the active 150 DIP tab Topic 12 has no close control; texts %q", narrow.tt.Texts())
	}
	if u := compact.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
	if u := narrow.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatTabTierIcon checks the icon tier: with 16 tabs in the
// default window the inactive tabs are narrower than 58 DIP, so the avatar
// stands centred alone — no title ink beside it, no close control — while
// the active tab, held at 150 DIP, keeps its title and close control.
func TestShellChatTabTierIcon(t *testing.T) {
	f := avatarTabsFixture(t, 16)
	openTopicTabs(t, f, 16)
	eventually(t, f.tt, "the 16 tabs", func() bool { return len(chatTabs(f.tt)) == 16 })
	img := f.tt.Image()
	bounds := tabBounds(f.tt)
	for name, r := range bounds {
		if name == topicTabName(16) {
			if r.W != chatTabActiveMinWidth {
				t.Errorf("active tab %q width = %v, want the %d DIP active hold", name, r.W, chatTabActiveMinWidth)
			}
			if _, ok := f.tt.AccessByRole(ui.RoleButton, "Close "+topicTabName(16)); !ok {
				t.Errorf("active full-tier tab Topic 16 has no close control; texts %q", f.tt.Texts())
			}
			first, last, _ := tabInkColumns(img, r)
			if last <= first+chatTabAvatarSize+16 {
				t.Errorf("active tab Topic 16 ink runs x=%d..%d, want its title", first, last)
			}
			continue
		}
		if r.W >= chatTabNarrowTierMin {
			t.Errorf("inactive tab %q width = %v, want an icon width under %d DIP", name, r.W, chatTabNarrowTierMin)
		}
		if _, ok := f.tt.AccessByRole(ui.RoleButton, "Close "+name); ok {
			t.Errorf("icon-tier tab %q offers a close control below the %d DIP compact tier", name, chatTabCompactTierMin)
		}
		// The only ink is the avatar, centred in the tab: its span is the
		// 16 DIP circle and its middle is the tab's middle.
		first, last, _ := tabInkColumns(img, r)
		if first < 0 {
			t.Errorf("icon-tier tab %q shows no avatar at all", name)
			continue
		}
		if span := float32(last - first + 1); span > chatTabAvatarSize+4 {
			t.Errorf("icon-tier tab %q ink spans %.0f DIP (x=%d..%d), want only the centred %d DIP avatar", name, span, first, last, chatTabAvatarSize)
		}
		mid := float32(first+last) / 2
		if want := r.X + r.W/2; mid < want-2 || mid > want+2 {
			t.Errorf("icon-tier tab %q avatar centre x=%.1f, want the tab's centre %.1f", name, mid, want)
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
