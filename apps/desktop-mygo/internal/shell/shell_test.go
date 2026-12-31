package shell

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// labels are the sidebar item labels, in sidebar order.
var labels = []string{"Chats", "Agents", "Pages", "Library", "Browser", "Settings"}

func newTester(t *testing.T) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(New().View, 1280, 800)
	t.Cleanup(tt.Close)
	return tt
}

// headings returns the names of the headings the window shows.
func headings(tt *ui.Tester) []string {
	var names []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleHeading {
			names = append(names, a.Name)
		}
	}
	return names
}

// selectedItems returns the names of the selected sidebar items.
func selectedItems(tt *ui.Tester) []string {
	var names []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTreeItem && a.Selected {
			names = append(names, a.Name)
		}
	}
	return names
}

// TestShellShowsSidebar checks the shell's structure: the brand and all
// sections in the left sidebar, and the content to its right.
func TestShellShowsSidebar(t *testing.T) {
	tt := newTester(t)

	if !tt.HasExactText(Brand) {
		t.Errorf("brand %q not shown; texts %q", Brand, tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleTree, "Sections"); !ok {
		t.Errorf("no sidebar named Sections; access %+v", tt.AccessAll())
	}
	var items []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTreeItem {
			items = append(items, a.Name)
		}
	}
	if !slices.Equal(items, labels) {
		t.Errorf("sidebar items %q, want %q", items, labels)
	}
	for _, label := range labels {
		info, ok := tt.AccessByRole(ui.RoleTreeItem, label)
		if !ok {
			t.Errorf("sidebar item %q missing; texts %q", label, tt.Texts())
			continue
		}
		if !info.Selectable {
			t.Errorf("sidebar item %q is not selectable", label)
		}
	}

	brandBox, ok := tt.Find(Brand)
	if !ok {
		t.Fatalf("no box for brand %q", Brand)
	}
	placeholderBox, ok := tt.Find("Chats placeholder")
	if !ok {
		t.Fatalf("no box for the placeholder; texts %q", tt.Texts())
	}
	if brandBox.X >= placeholderBox.X {
		t.Errorf("brand at x=%v is not left of the placeholder at x=%v", brandBox.X, placeholderBox.X)
	}
}

// TestShellSwitchesSections checks that clicking a sidebar item shows that
// section's header and placeholder, and removes the previous section's.
func TestShellSwitchesSections(t *testing.T) {
	tt := newTester(t)
	assertSection(t, tt, "Chats")

	for _, label := range []string{"Agents", "Pages", "Library", "Browser", "Settings", "Chats"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
		assertSection(t, tt, label)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// assertSection checks that the shell shows label as its selected section:
// a single header naming it, its placeholder and no other section's, and its
// sidebar item selected.
func assertSection(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if hs := headings(tt); len(hs) != 1 || hs[0] != label {
		t.Errorf("headings %q, want [%q]", hs, label)
	}
	for _, want := range labels {
		placeholder := want + " placeholder"
		if got, expect := tt.HasExactText(placeholder), want == label; got != expect {
			t.Errorf("section %q: placeholder %q shown=%v, want %v; texts %q", label, placeholder, got, expect, tt.Texts())
		}
	}
	if sel := selectedItems(tt); len(sel) != 1 || sel[0] != label {
		t.Errorf("section %q: selected sidebar items %q, want [%q]", label, sel, label)
	}
	for _, want := range labels {
		info, ok := tt.AccessByRole(ui.RoleTreeItem, want)
		if !ok {
			t.Errorf("sidebar item %q missing", want)
			continue
		}
		if info.Selected != (want == label) {
			t.Errorf("sidebar item %q selected=%v, want %v", want, info.Selected, want == label)
		}
	}
}

// TestShellFollowsSystemAppearance checks that the shell follows the
// system's light and dark appearance with MyGo's default themes: the
// sidebar and content surfaces turn dark in a dark appearance, and the
// header text stays legible against what is behind it.
func TestShellFollowsSystemAppearance(t *testing.T) {
	tt := newTester(t)

	if got := tt.Image().RGBAAt(2, 2); !isLight(got) {
		t.Errorf("sidebar surface %v in the light appearance, want light", got)
	}
	if got := tt.Image().RGBAAt(1276, 796); !isLight(got) {
		t.Errorf("content background %v in the light appearance, want light", got)
	}
	if min := minChannelSum(tt.Image(), headingBounds(t, tt, "Chats")); min > 384 {
		t.Errorf("header text is not dark on the light background (darkest pixel sum %d)", min)
	}

	tt.SetDark(true)
	if got := tt.Image().RGBAAt(2, 2); isLight(got) {
		t.Errorf("sidebar surface %v in the dark appearance, want dark", got)
	}
	if got := tt.Image().RGBAAt(1276, 796); isLight(got) {
		t.Errorf("content background %v in the dark appearance, want dark", got)
	}
	if max := maxChannelSum(tt.Image(), headingBounds(t, tt, "Chats")); max < 384 {
		t.Errorf("header text is not light on the dark background (lightest pixel sum %d)", max)
	}

	tt.SetDark(false)
	if got := tt.Image().RGBAAt(2, 2); !isLight(got) {
		t.Errorf("sidebar surface %v back in the light appearance, want light", got)
	}
}

func headingBounds(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleHeading, name)
	if !ok {
		t.Fatalf("no heading %q; texts %q", name, tt.Texts())
	}
	if info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("heading %q has no box: %+v", name, info.Bounds)
	}
	return info.Bounds
}

func channelSum(c color.RGBA) int { return int(c.R) + int(c.G) + int(c.B) }

func isLight(c color.RGBA) bool { return channelSum(c) > 3*128 }

// extremeChannelSum returns the smallest (min true) or largest channel sum
// of the pixels of img inside r.
func extremeChannelSum(img *image.RGBA, r ui.Rect, min bool) int {
	best := 255 * 3
	if !min {
		best = 0
	}
	x0, y0 := int(r.X), int(r.Y)
	x1, y1 := int(r.X+r.W), int(r.Y+r.H)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			sum := channelSum(img.RGBAAt(x, y))
			if min {
				if sum < best {
					best = sum
				}
			} else if sum > best {
				best = sum
			}
		}
	}
	return best
}

func minChannelSum(img *image.RGBA, r ui.Rect) int {
	return extremeChannelSum(img, r, true)
}

func maxChannelSum(img *image.RGBA, r ui.Rect) int {
	return extremeChannelSum(img, r, false)
}
