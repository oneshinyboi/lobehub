package shell

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// labels are the sidebar item labels, in sidebar order.
var labels = []string{"Chats", "Agents", "Pages", "Library", "Browser", "Settings"}

// guestHomeHeading returns the Home heading of a shell with no signed-in
// user, the guest greeting for the current hour.
func guestHomeHeading() string {
	return homeGreetingText(time.Now().Hour(), "")
}

// assertHomeSection checks that the shell shows the Home surface in the Chats
// section: its greeting heading, the prompt field with its Send button and no
// section placeholder.
func assertHomeSection(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if hs := headings(tt); len(hs) != 1 || hs[0] != guestHomeHeading() {
		t.Errorf("headings %q, want [%q] (the guest Home greeting)", hs, guestHomeHeading())
	}
	if _, ok := tt.AccessByRole(ui.RoleTextField, "Prompt"); !ok {
		t.Errorf("Home prompt field missing; texts %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Send"); !ok {
		t.Errorf("Home Send button missing; texts %q", tt.Texts())
	}
	for _, want := range labels {
		if placeholder := want + " placeholder"; tt.HasExactText(placeholder) {
			t.Errorf("section placeholder %q shown on Home; texts %q", placeholder, tt.Texts())
		}
	}
}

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
	headingBox, ok := tt.Find(guestHomeHeading())
	if !ok {
		t.Fatalf("no box for the Home heading; texts %q", tt.Texts())
	}
	if brandBox.X >= headingBox.X {
		t.Errorf("brand at x=%v is not left of the Home heading at x=%v", brandBox.X, headingBox.X)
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
// the Chats section's Home surface, the Docs surface in Pages or Library, or
// a single header naming the section, its placeholder and no other
// section's, and its sidebar item selected.
func assertSection(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if label == "Chats" {
		assertHomeSection(t, tt)
	} else if isDocsLabel(label) {
		assertDocsSurface(t, tt, label)
	} else {
		if hs := headings(tt); len(hs) != 1 || hs[0] != label {
			t.Errorf("headings %q, want [%q]", hs, label)
		}
		for _, want := range labels {
			placeholder := want + " placeholder"
			if got, expect := tt.HasExactText(placeholder), want == label; got != expect {
				t.Errorf("section %q: placeholder %q shown=%v, want %v; texts %q", label, placeholder, got, expect, tt.Texts())
			}
		}
	}
	if isDocsLabel(label) {
		want := []string{label, docsLandingLabel(label)}
		if sel := selectedItems(tt); !slices.Equal(sel, want) {
			t.Errorf("section %q: selected sidebar items %q, want %q", label, sel, want)
		}
	} else if sel := selectedItems(tt); len(sel) != 1 || sel[0] != label {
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

// isDocsLabel reports whether the sidebar label names a section that opens
// the Docs surface: Pages and Library.
func isDocsLabel(label string) bool {
	return label == "Pages" || label == "Library"
}

// TestShellSidebarKeyboardNavigation checks the sidebar's keyboard selection
// over all six sections — Pages and Library included: Up/Down walk the rows,
// Home and End jump to the ends, typing a row's first letter picks it, and a
// Docs row chosen from the keyboard lands on its Docs section.
func TestShellSidebarKeyboardNavigation(t *testing.T) {
	tt := newTester(t)
	// Clicking a sidebar row focuses the sidebar's tree.
	if err := tt.Click("Chats"); err != nil {
		t.Fatalf("click Chats: %v", err)
	}
	tt.Frame()

	// Down walks the six sections in sidebar order (Pages and Library are
	// not skipped), each landing where a click on its row lands.
	for _, want := range []string{"Agents", "Pages", "Library", "Browser", "Settings"} {
		tt.Key(0, ui.KeyDown)
		tt.Frame()
		assertSection(t, tt, want)
	}
	// Up walks them back.
	for _, want := range []string{"Browser", "Library", "Pages", "Agents", "Chats"} {
		tt.Key(0, ui.KeyUp)
		tt.Frame()
		assertSection(t, tt, want)
	}

	// Down from a Docs-selected row moves to the next row, not back to the
	// top of the sidebar. (Returning to Chats puts the focus in the Home
	// prompt, as it does from a click: click the row again to focus the
	// sidebar.)
	if err := tt.Click("Chats"); err != nil {
		t.Fatalf("focus Chats: %v", err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	assertSection(t, tt, "Agents")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	assertSection(t, tt, "Pages")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	assertSection(t, tt, "Library")
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	assertSection(t, tt, "Browser")

	// Home jumps to the first row (which puts the focus in the Home
	// prompt); End, from the sidebar focused again, to the last.
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	assertSection(t, tt, "Chats")
	if err := tt.Click("Chats"); err != nil {
		t.Fatalf("focus Chats: %v", err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	assertSection(t, tt, "Settings")

	// Type-ahead picks a row by its first letter: "p" Pages, then (after the
	// typing pause) "l" Library.
	tt.Key(0, ui.KeyP)
	tt.Frame()
	assertSection(t, tt, "Pages")
	tt.Advance(2 * time.Second)
	tt.Key(0, ui.KeyL)
	tt.Frame()
	assertSection(t, tt, "Library")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// docsLandingLabel returns the docs sidebar section a shell section lands on,
// as the sidebar shows it: the Docs home for Pages and the Knowledge bases
// gallery for Library.
func docsLandingLabel(label string) string {
	if label == "Library" {
		return docsLibraryTitle
	}
	return docsHomeTitle
}

// assertDocsSurface checks that the shell shows the Docs surface in label —
// Pages or Library: the Docs sidebar with the Library breadcrumb over the
// Home, Drive, Knowledge bases and Works sections, the landing section
// highlighted, the content pane's heading naming it, and no placeholder.
func assertDocsSurface(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if _, ok := tt.AccessByRole(ui.RoleTree, "Library"); !ok {
		t.Errorf("%s: no Docs sidebar named Library; access %+v", label, tt.AccessAll())
	}
	if !tt.HasExactText("Library") {
		t.Errorf("%s: the Library breadcrumb missing; texts %q", label, tt.Texts())
	}
	for _, name := range []string{docsHomeTitle, docsDriveTitle, docsLibraryTitle, docsWorksTitle} {
		info, ok := tt.AccessByRole(ui.RoleTreeItem, name)
		if !ok {
			t.Errorf("%s: Docs section %q missing; texts %q", label, name, tt.Texts())
			continue
		}
		if info.UnclippedBounds.X < SidebarWidth {
			t.Errorf("%s: Docs section %q at x=%v is not right of the shell sidebar", label, name, info.UnclippedBounds.X)
		}
	}
	landing := docsLandingLabel(label)
	if hs := headings(tt); len(hs) != 1 || hs[0] != landing {
		t.Errorf("%s: headings %q, want [%q]", label, hs, landing)
	}
	info, ok := tt.AccessByRole(ui.RoleTreeItem, landing)
	if !ok || !info.Selected {
		t.Errorf("%s: Docs section %q not selected; access %+v", label, landing, tt.AccessAll())
	}
	for _, unwanted := range []string{"Pages placeholder", "Library placeholder"} {
		if tt.HasExactText(unwanted) {
			t.Errorf("%s: placeholder %q shown; texts %q", label, unwanted, tt.Texts())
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
	if min := minChannelSum(tt.Image(), headingBounds(t, tt, guestHomeHeading())); min > 384 {
		t.Errorf("header text is not dark on the light background (darkest pixel sum %d)", min)
	}

	tt.SetDark(true)
	if got := tt.Image().RGBAAt(2, 2); isLight(got) {
		t.Errorf("sidebar surface %v in the dark appearance, want dark", got)
	}
	if got := tt.Image().RGBAAt(1276, 796); isLight(got) {
		t.Errorf("content background %v in the dark appearance, want dark", got)
	}
	if max := maxChannelSum(tt.Image(), headingBounds(t, tt, guestHomeHeading())); max < 384 {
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
