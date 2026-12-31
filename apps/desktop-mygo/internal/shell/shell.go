// Package shell is the LobeHub desktop shell: a left sidebar with the brand
// and the sections, a header naming the selected section, and that section's
// placeholder content area. It is drawn with MyGo's native ui package; the
// colours come from the window theme's palette, so the shell follows the
// system light and dark appearance.
package shell

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Brand is the product name shown at the top of the sidebar.
const Brand = "LobeHub"

// DefaultID is the section selected when the shell opens.
const DefaultID = "chats"

// Section is one item of the sidebar and the placeholder content the shell
// shows while it is selected.
type Section struct {
	// ID identifies the section in the sidebar's selection.
	ID string
	// Label is the sidebar item's text and the header's text.
	Label string
	// Placeholder is the placeholder text of the section's content area.
	Placeholder string
}

// Sections are the shell's sections, in sidebar order.
var Sections = []Section{
	{ID: "chats", Label: "Chats", Placeholder: "Chats placeholder"},
	{ID: "agents", Label: "Agents", Placeholder: "Agents placeholder"},
	{ID: "pages", Label: "Pages", Placeholder: "Pages placeholder"},
	{ID: "library", Label: "Library", Placeholder: "Library placeholder"},
	{ID: "settings", Label: "Settings", Placeholder: "Settings placeholder"},
}

// sidebarWidth is the width of the sidebar in DIPs.
const sidebarWidth = 240

var (
	layout = s.Of(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Stretch),
		s.Background(s.Palette.Background),
	)
	sidebar = s.Of(
		s.Width(sidebarWidth),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	brand = s.Of(
		s.Padding(4, 8, 12, 8),
		s.FontSize(20),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	content = s.Of(
		s.Grow(1),
		s.Height(s.Fill),
		s.Padding(24),
		s.Gap(12),
		s.Background(s.Palette.Background),
	)
	header = s.Of(
		s.FontSize(24),
		s.FontWeight(s.Bold),
		s.TextColor(s.Palette.Text),
		s.SingleLine(true),
	)
	placeholder = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.TextMuted),
	)
)

// Shell is the desktop shell's state: the selected section.
type Shell struct {
	selected *ui.Signal[string]
}

// New returns a shell with the Chats section selected.
func New() *Shell {
	return &Shell{selected: ui.NewSignal(DefaultID)}
}

// current returns the section the sidebar selects, falling back to the
// first section for an ID that names none.
func (sh *Shell) current() Section {
	id := sh.selected.Get()
	for _, sec := range Sections {
		if sec.ID == id {
			return sec
		}
	}
	return Sections[0]
}

// View builds the shell's elements. It runs once, as the window opens, and
// the bindings read the selected section again as the sidebar changes it.
func (sh *Shell) View() {
	ui.Row().Style(layout).Children(func() {
		ui.Sidebar(sh.selected, func() {
			ui.Text(Brand).Style(brand)
			for _, sec := range Sections {
				ui.SidebarItem(sec.ID, nil, sec.Label)
			}
		}).Label("Sections").Style(sidebar)
		ui.Column().Style(content).Children(func() {
			ui.Text(func() string { return sh.current().Label }).Role(ui.RoleHeading).Level(1).Style(header)
			ui.Divider()
			ui.Text(func() string { return sh.current().Placeholder }).Style(placeholder)
		})
	})
}
