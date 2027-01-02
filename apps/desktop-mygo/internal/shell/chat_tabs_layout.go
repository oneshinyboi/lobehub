package shell

import (
	"math"
	"slices"
)

// chatTabTier is how much of a tab its width leaves room for, as LobeHub's
// resolveTabTier resolves it: below chatTabNarrowTierMin only the avatar
// fits and stands centred; from there the title shows beside it; from
// chatTabCompactTierMin the close control joins the title; from
// chatTabFullTierMin the tab is at its full width.
type chatTabTier int

const (
	// chatTabTierIcon is a tab narrower than 58 DIP: the avatar alone,
	// centred, its title and close control given way.
	chatTabTierIcon chatTabTier = iota
	// chatTabTierNarrow is a tab 58 to 96 DIP wide: the avatar and the
	// title, with no close control.
	chatTabTierNarrow
	// chatTabTierCompact is a tab 96 to 130 DIP wide: the avatar, the
	// title and the close control.
	chatTabTierCompact
	// chatTabTierFull is a tab 130 DIP wide or wider: the avatar, the
	// title and the close control.
	chatTabTierFull
)

// LobeHub's resolveTabTier thresholds, in DIPs: the narrow tier begins at
// 58, the compact tier at 96 and the full tier at 130.
const (
	chatTabNarrowTierMin  = 58
	chatTabCompactTierMin = 96
	chatTabFullTierMin    = 130
)

// resolveChatTabTier returns the tier of a tab width DIPs wide, as
// LobeHub's resolveTabTier does: full from 130 DIPs, compact from 96,
// narrow from 58 and icon below that.
func resolveChatTabTier(width float32) chatTabTier {
	switch {
	case width >= chatTabFullTierMin:
		return chatTabTierFull
	case width >= chatTabCompactTierMin:
		return chatTabTierCompact
	case width >= chatTabNarrowTierMin:
		return chatTabTierNarrow
	default:
		return chatTabTierIcon
	}
}

// chatTabPlacement is one tab the strip shows, with the width LobeHub's
// tab layout gives it across the strip's measured width.
type chatTabPlacement struct {
	tab   chatTab
	width float32
}

// chatTabStrip is the strip's allocation for the open agent's tabs: the
// pinned run at the head — each tab a fixed chatTabPinnedWidth pill — the
// separator that marks its end while any tab is pinned, the flow
// (unpinned) tabs that show, each with its width, in strip order, and the
// flow tabs hidden behind the overflow control, also in strip order.
// Pinned tabs never shrink and are never hidden.
type chatTabStrip struct {
	pinned      []chatTabPlacement
	showDivider bool
	visible     []chatTabPlacement
	hidden      []chatTab
}

// placedChatTab is one tab's place across the strip as LobeHub's
// resolvePlacements puts it: the tab, the run it is in, the width the
// layout gives it and where it starts, in DIPs from the strip's start.
type placedChatTab struct {
	id     string
	pinned bool
	width  float32
	x      float32
}

// placeChatTabs places a layout's tabs across the strip as LobeHub's
// resolvePlacements does: each pinned pill 32 DIPs wide and 34 apart at
// the head, the pinned divider's 13 DIPs after the pinned run while any
// tab is pinned, then the flow tabs the strip shows at the widths the
// layout gave them, 2 DIPs apart. The tabs the strip hides behind the
// overflow control take no place.
func placeChatTabs(strip chatTabStrip) []placedChatTab {
	slots := make([]placedChatTab, 0, len(strip.pinned)+len(strip.visible))
	x := float32(0)
	for _, p := range strip.pinned {
		slots = append(slots, placedChatTab{id: p.tab.id, pinned: true, width: chatTabPinnedWidth, x: x})
		x += chatTabPinnedWidth + chatTabGap
	}
	if len(strip.pinned) > 0 {
		x += chatTabPinnedDividerWidth
	}
	for _, p := range strip.visible {
		slots = append(slots, placedChatTab{id: p.tab.id, pinned: false, width: p.width, x: x})
		x += p.width + chatTabGap
	}
	return slots
}

// chatTabAttempt is one try at laying a number of tabs out within a budget:
// which of the agent's tabs show (their places in its tabs), the width each
// gets and the room the tabs and their gaps take together.
type chatTabAttempt struct {
	indices []int
	widths  []float32
	total   float32
}

// chatTabClampWidth clamps a tab's width between LobeHub's 40 DIP minimum
// and 200 DIP maximum, at whole DIPs.
func chatTabClampWidth(width float32) float32 {
	return max(chatTabMinWidth, min(chatTabMaxWidth, float32(math.Floor(float64(width)))))
}

// attemptChatTabs lays out visibleCount of the count tabs within budget,
// LobeHub's tabLayout attemptLayout: the active tab stays on screen when it
// falls past the cut, taking the last visible place; the tabs share the
// room up to 200 DIPs each, shrinking toward 40, and while they would fall
// under the active tab's 150 DIP floor that tab holds 150 and the others
// divide the rest. What the whole-DIP widths leave over is handed out one
// DIP at a time to the tabs that can still grow, so the strip ends exactly
// at its budget.
func attemptChatTabs(visibleCount int, budget float32, count, activeIndex int) chatTabAttempt {
	indices := make([]int, visibleCount)
	for i := range indices {
		indices[i] = i
	}
	if activeIndex >= visibleCount && activeIndex >= 0 && activeIndex < count {
		indices[visibleCount-1] = activeIndex
	}
	activePosition := -1
	for i, at := range indices {
		if at == activeIndex {
			activePosition = i
			break
		}
	}
	gaps := float32(visibleCount) * chatTabGap
	even := chatTabClampWidth((budget - gaps) / float32(visibleCount))
	activeAtFloor := visibleCount > 1 && activePosition >= 0 && even < chatTabActiveMinWidth
	widths := make([]float32, visibleCount)
	for i := range widths {
		switch {
		case activeAtFloor && i == activePosition:
			widths[i] = chatTabActiveMinWidth
		case activeAtFloor:
			widths[i] = chatTabClampWidth((budget - chatTabActiveMinWidth - gaps) / float32(visibleCount-1))
		default:
			widths[i] = even
		}
	}
	total := func() float32 {
		sum := float32(0)
		for _, w := range widths {
			sum += w
		}
		return sum + gaps
	}
	if total() <= budget {
		remainder := budget - total()
		for remainder > 0 {
			before := remainder
			for i := range widths {
				if remainder <= 0 {
					break
				}
				if widths[i] >= chatTabMaxWidth || (activeAtFloor && i == activePosition) {
					continue
				}
				widths[i]++
				remainder--
			}
			if remainder == before {
				break
			}
		}
	}
	return chatTabAttempt{indices: indices, widths: widths, total: total()}
}

// allocateChatTabWidths splits usableWidth among count tabs as LobeHub's
// allocateTabWidths does: when every tab fits at its share (each shrinking
// from 200 DIPs toward 40) they all show, else the overflow control's 34
// DIPs come off the strip and the tabs are tried a few fewer at a time
// until the ones that show fit, the rest reported hidden — never fewer than
// one tab shown, the active one. activeIndex below 0 holds no tab at the
// active floor, as when the active tab is pinned and so not among the tabs
// being laid out.
func allocateChatTabWidths(activeIndex, count int, usableWidth float32) ([]int, []float32, int) {
	if count <= 0 {
		return nil, nil, 0
	}
	// The strip's measured width can carry a fraction — the title bar's text
	// and controls leave one — while the tabs' widths are whole DIPs. Lay the
	// tabs out over the whole-DIP part so the leftover DIPs stay whole and
	// the remainder handed back can't overshoot the budget and push a strip
	// that fits into the overflow.
	usableWidth = float32(math.Floor(float64(usableWidth)))
	full := attemptChatTabs(count, usableWidth, count, activeIndex)
	if full.total <= usableWidth {
		return full.indices, full.widths, 0
	}
	budget := max(chatTabMinWidth+chatTabGap, usableWidth-chatTabOverflowWidth)
	start := max(1, min(count-1, int(math.Floor(float64(budget/(chatTabMinWidth+chatTabGap))))))
	for visibleCount := start; visibleCount > 1; visibleCount-- {
		attempt := attemptChatTabs(visibleCount, budget, count, activeIndex)
		if attempt.total <= budget {
			return attempt.indices, attempt.widths, count - visibleCount
		}
	}
	last := attemptChatTabs(1, budget, count, activeIndex)
	return last.indices, last.widths, count - 1
}

// layoutChatTabs lays tabs out across the strip width stripWidth, the
// width the strip measured, as LobeHub's layoutStrip does: the pinned tabs
// form a fixed run of chatTabPinnedWidth pills at the head of the strip
// that never shrinks and never goes behind the overflow control, with
// chatTabPinnedDividerWidth more DIPs for the separator after them while
// any tab is pinned; the flow tabs are laid out over what the strip leaves
// — stripWidth minus the pinned run and the New tab button — with the
// active tab held at 150 DIPs only while it is one of the flow tabs, and
// the tabs that do not fit behind the overflow control.
func layoutChatTabs(tabs []chatTab, activeID string, stripWidth float32) chatTabStrip {
	if len(tabs) == 0 || stripWidth <= 0 {
		return chatTabStrip{}
	}
	var pinned []chatTabPlacement
	var flow []chatTab
	for i := range tabs {
		if tabs[i].pinned {
			pinned = append(pinned, chatTabPlacement{tab: tabs[i], width: chatTabPinnedWidth})
			continue
		}
		flow = append(flow, tabs[i])
	}
	pinnedWidth := float32(0)
	if len(pinned) > 0 {
		pinnedWidth = float32(len(pinned)*(chatTabPinnedWidth+chatTabGap)) + chatTabPinnedDividerWidth
	}
	activeIndex := -1
	for i := range flow {
		if flow[i].id == activeID {
			activeIndex = i
			break
		}
	}
	indices, widths, _ := allocateChatTabWidths(activeIndex, len(flow), stripWidth-pinnedWidth-chatTabNewButtonWidth)
	visible := make([]chatTabPlacement, 0, len(indices))
	for i, at := range indices {
		visible = append(visible, chatTabPlacement{tab: flow[at], width: widths[i]})
	}
	var hidden []chatTab
	for i := range flow {
		if !slices.Contains(indices, i) {
			hidden = append(hidden, flow[i])
		}
	}
	return chatTabStrip{pinned: pinned, showDivider: len(pinned) > 0, visible: visible, hidden: hidden}
}
