package shell

import (
	"math"
	"slices"
)

// chatTabPlacement is one tab the strip shows, with the width LobeHub's
// tab layout gives it across the strip's measured width.
type chatTabPlacement struct {
	tab   chatTab
	width float32
}

// chatTabStrip is the strip's allocation for the open agent's tabs: the
// tabs that show, each with its width, in strip order, and the tabs hidden
// behind the overflow control, also in strip order.
type chatTabStrip struct {
	visible []chatTabPlacement
	hidden  []chatTab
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
// one tab shown, the active one.
func allocateChatTabWidths(activeIndex, count int, usableWidth float32) ([]int, []float32, int) {
	if count <= 0 {
		return nil, nil, 0
	}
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
// width the strip measured, as LobeHub's layoutStrip does: every tab
// visible with its width while they fit, else the tabs that fit with the
// rest behind the overflow control.
func layoutChatTabs(tabs []chatTab, activeID string, stripWidth float32) chatTabStrip {
	if len(tabs) == 0 || stripWidth <= 0 {
		return chatTabStrip{}
	}
	activeIndex := -1
	for i := range tabs {
		if tabs[i].id == activeID {
			activeIndex = i
			break
		}
	}
	indices, widths, _ := allocateChatTabWidths(activeIndex, len(tabs), stripWidth-chatTabNewButtonWidth)
	visible := make([]chatTabPlacement, 0, len(indices))
	for i, at := range indices {
		visible = append(visible, chatTabPlacement{tab: tabs[at], width: widths[i]})
	}
	var hidden []chatTab
	for i := range tabs {
		if !slices.Contains(indices, i) {
			hidden = append(hidden, tabs[i])
		}
	}
	return chatTabStrip{visible: visible, hidden: hidden}
}
