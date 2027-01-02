package shell

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The model picker's texts, as LobeHub's components and chat locales word
// them: the search field's placeholder (ModelSwitchPanel.searchPlaceholder)
// and its accessible name, the provider rail's name (ModelSwitchPanel.
// providerRail), the Favorites tab (ModelSwitchPanel.favorites) and its
// empty state (ModelSwitchPanel.favoritesEmpty), and the empty state of a
// search that matches no model (cmdk.noResults).
const (
	modelSearchLabel        = "Search models"
	modelSearchPlaceholder  = "Search models..."
	modelProviderRailLabel  = "Model providers"
	modelFavoritesTab       = "favorites"
	modelFavoritesLabel     = "Favorites"
	modelFavoritesEmptyText = "No favorites yet. Click the star next to a model to add it here."
	modelSearchEmptyText    = "No results found"
	modelPickerListLabel    = "Models"
)

// modelStarIcon is Lucide's star icon, the glyph of the rail's Favorites tab.
var modelStarIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>`))

var (
	// modelPickerBody is the panel under the picker's top edge: the
	// provider rail on the left and the search field and list to its right.
	modelPickerBody = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Stretch),
		s.Gap(0),
	)
	// modelRail is the picker's left provider icon rail, LobeHub's
	// ProviderRail: one tab per rail entry, centered in a narrow column.
	modelRail = s.Of(
		s.Direction(s.Vertical),
		s.Width(44),
		s.Gap(4),
		s.Padding(4, 4),
		s.Align(s.Center),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	// modelRailTabStyle is one rail tab: its logo or star in a square hit
	// area; the active tab takes the hover fill and an accent bar on its
	// start edge as its indicator.
	modelRailTabStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Width(32),
		s.Height(32),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	// modelPickerMain is the column beside the rail: the search field and
	// the model list under it.
	modelPickerMain = s.Of(
		s.Grow(1),
		s.Gap(6),
		s.Align(s.Stretch),
		s.Padding(8),
	)
	// modelGroupHeader is one provider's header in the list: its logo and
	// its name.
	modelGroupHeader = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(6),
		s.Padding(6, 8, 2, 8),
	)
	// modelGroupHeaderName is the provider header's name.
	modelGroupHeaderName = s.Of(
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.TextColor(s.Palette.TextMuted),
		s.NoWrap(true),
	)
	// modelProviderLogo is a provider's logo tile: a rounded square in the
	// provider's colour with its initial.
	modelProviderLogo = s.Of(
		s.Width(16),
		s.Height(16),
		s.NoShrink(true),
	)
	// modelOptionEffort is the current model row's reasoning-effort
	// secondary text, after the model's name.
	modelOptionEffort = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.NoShrink(true),
	)
	// modelOptionCheck is the current model row's check mark.
	modelOptionCheck = s.Of(
		s.Width(14),
		s.Height(14),
		s.NoShrink(true),
		s.TextColor(s.Palette.Accent),
	)
	// modelPickerEmpty is the list's empty state text.
	modelPickerEmpty = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
		s.Padding(12, 8),
	)
)

// modelRailTab is one entry of the model picker's provider rail: the
// Favorites star or an enabled provider offering chat models.
type modelRailTab struct {
	id        string
	name      string
	favorites bool
}

// modelRailTabs returns the rail's entries in order: LobeHub's Favorites
// star first, then every enabled provider that offers enabled chat models.
func modelRailTabs() []modelRailTab {
	tabs := []modelRailTab{{id: modelFavoritesTab, name: modelFavoritesLabel, favorites: true}}
	for _, provider := range chatModelProviders() {
		tabs = append(tabs, modelRailTab{id: provider.id, name: provider.name})
	}
	return tabs
}

// defaultModelRail returns the rail tab the picker opens on: the current
// model's provider when the rail offers it, else the first provider, else
// Favorites when no provider offers a chat model.
func (sh *Shell) defaultModelRail() string {
	choice := sh.chatModelPeek()
	if _, ok := chatModelProvider(choice.ProviderID); ok {
		return choice.ProviderID
	}
	if providers := chatModelProviders(); len(providers) > 0 {
		return providers[0].id
	}
	return modelFavoritesTab
}

// modelPickerQuery returns the picker's search text trimmed and lowered
// for matching: "" while the search is empty. It reads the query signal,
// so call it inside a binding.
func (sh *Shell) modelPickerQuery() string {
	if sh.chatModelQuery == nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(sh.chatModelQuery.Get()))
}

// modelRailActive returns the picker's active rail tab: the selected tab
// while the search is empty, "" while a search spans every provider. It
// reads the signals, so call it inside a binding.
func (sh *Shell) modelRailActive() string {
	if sh.modelPickerQuery() != "" {
		return ""
	}
	if sh.chatModelRail == nil {
		return ""
	}
	return sh.chatModelRail.Get()
}

// selectModelRail picks a rail tab: the list shows that tab's models and
// the search clears, as LobeHub's rail does when a provider is picked.
func (sh *Shell) selectModelRail(id string) {
	if sh.chatModelRail != nil {
		sh.chatModelRail.Set(id)
	}
	if sh.chatModelQuery != nil {
		sh.chatModelQuery.Set("")
	}
}

// modelPickerGroup is one provider's models in the picker's list: the
// provider whose header (logo and name) the group shows, and its models
// in picker order.
type modelPickerGroup struct {
	provider modelProvider
	options  []modelOption
}

// chatModelOptionsOf returns the picker's options of providerID's enabled
// chat models in picker order.
func chatModelOptionsOf(providerID string) []modelOption {
	var out []modelOption
	for _, option := range chatModelOptions() {
		if option.providerID == providerID {
			out = append(out, option)
		}
	}
	return out
}

// groupModelOptions groups options by provider, in the order the options
// come — the picker's provider and model order.
func groupModelOptions(options []modelOption) []modelPickerGroup {
	var groups []modelPickerGroup
	for _, option := range options {
		if n := len(groups); n > 0 && groups[n-1].provider.id == option.providerID {
			groups[n-1].options = append(groups[n-1].options, option)
			continue
		}
		groups = append(groups, modelPickerGroup{
			provider: modelProvider{id: option.providerID, name: option.providerName},
			options:  []modelOption{option},
		})
	}
	return groups
}

// modelPickerGroups returns the provider groups the picker's list shows:
// while the search is empty, the selected rail tab's models — a provider's
// models, or none for Favorites (no model can be starred yet); while a
// search is typed, every matching model of the enabled providers, grouped
// by provider. It reads the signals, so call it inside a binding.
func (sh *Shell) modelPickerGroups() []modelPickerGroup {
	if query := sh.modelPickerQuery(); query != "" {
		return groupModelOptions(chatModelMatches(query))
	}
	rail := ""
	if sh.chatModelRail != nil {
		rail = sh.chatModelRail.Get()
	}
	if rail == modelFavoritesTab {
		return nil
	}
	provider, ok := chatModelProvider(rail)
	if !ok {
		providers := chatModelProviders()
		if len(providers) == 0 {
			return nil
		}
		provider = providers[0]
	}
	return groupModelOptions(chatModelOptionsOf(provider.id))
}

// modelPickerEntry is one row of the picker's list: a provider header
// (option is nil) or a model row.
type modelPickerEntry struct {
	key      string
	provider modelProvider
	option   *modelOption
}

// modelPickerEntries flattens the picker's provider groups into list
// rows: each group's provider header followed by its model rows. It reads
// the signals, so call it inside a binding.
func (sh *Shell) modelPickerEntries() []modelPickerEntry {
	groups := sh.modelPickerGroups()
	var entries []modelPickerEntry
	for _, group := range groups {
		entries = append(entries, modelPickerEntry{
			key:      "model-group-" + group.provider.id,
			provider: group.provider,
		})
		for i := range group.options {
			option := group.options[i]
			entries = append(entries, modelPickerEntry{
				key:    "model-option-" + option.key(),
				option: &option,
			})
		}
	}
	return entries
}

// modelPickerEmptyText returns the list's empty state text: the Favorites
// tab's empty state while it is the active tab, LobeHub's "No results
// found" while a search matches no model, and "" while the list has rows.
// It reads the signals, so call it inside a binding.
func (sh *Shell) modelPickerEmptyText() string {
	if len(sh.modelPickerGroups()) > 0 {
		return ""
	}
	if sh.modelPickerQuery() != "" {
		return modelSearchEmptyText
	}
	if sh.modelRailActive() == modelFavoritesTab {
		return modelFavoritesEmptyText
	}
	return ""
}

// modelPickerView builds the model picker popup, LobeHub's
// ModelSwitchPanel: the provider icon rail on the left (the Favorites star
// and every enabled provider's logo) and, to its right, the search field
// focused on open over the list of models grouped by provider under
// provider headers; the ReasoningEffortBar is pinned under both while the
// current model has a reasoning-effort control.
func (sh *Shell) modelPickerView() {
	effort := ui.NewMemoFunc(sh.chatModelEffortState, nil)
	ui.Column().Style(modelPicker).Key("model-picker").Children(func() {
		ui.Row().Style(modelPickerBody).Children(func() {
			sh.modelPickerRail()
			ui.Column().Style(modelPickerMain).Children(func() {
				search := ui.TextInput(sh.chatModelQuery)
				sh.clockKey(search.Element)
				search.Label(modelSearchLabel)
				search.Placeholder(modelSearchPlaceholder)
				search.Key("model-search")
				search.AutoFocus()
				ui.Column().Style(modelPickerList).Role(ui.RoleList).Label(modelPickerListLabel).Children(func() {
					ui.For(func() []modelPickerEntry { return sh.modelPickerEntries() },
						func(e modelPickerEntry) string { return e.key },
						func(e modelPickerEntry) { sh.modelPickerEntryView(e) })
				})
				ui.Show(func() bool { return sh.modelPickerEmptyText() != "" }, func() {
					ui.Text(func() string { return sh.modelPickerEmptyText() }).
						Key("model-empty").
						Style(modelPickerEmpty)
				})
			})
		})
		sh.modelReasoningEffortBar(effort)
	})
}

// modelPickerRail is the picker's provider icon rail: a vertical tab list
// of the Favorites star and every enabled provider's logo; the active tab
// is marked selected and shows the accent indicator on its start edge.
func (sh *Shell) modelPickerRail() {
	tabs := modelRailTabs()
	ui.Column().Key("model-rail").
		Style(modelRail).
		Role(ui.RoleTabList).
		Label(modelProviderRailLabel).
		Children(func() {
			ui.For(tabs, func(tab modelRailTab) string { return tab.id }, func(tab modelRailTab) {
				sh.modelRailTabView(tab)
			})
		})
}

// modelRailTabView is one rail tab: the tab's logo (the star for
// Favorites), named and tooltipped with the provider's name, selected
// while it is the active tab. Clicking it shows that tab's models.
func (sh *Shell) modelRailTabView(tab modelRailTab) {
	btn := ui.ButtonBase().
		Key("model-rail-" + tab.id).
		Label(tab.name).
		Tooltip(tab.name).
		Role(ui.RoleTab).
		Style(modelRailTabStyle)
	btn.AccessSelected(func() bool { return sh.modelRailActive() == tab.id })
	btn.Style(s.When(func() bool { return sh.modelRailActive() == tab.id },
		s.Background(s.Palette.SurfaceHover),
		s.BorderWidth(0, 0, 0, 2),
		s.BorderColor(s.Palette.Accent),
	))
	btn.OnClick(func() { sh.selectModelRail(tab.id) })
	btn.Children(func() {
		if tab.favorites {
			ui.Icon(modelStarIcon).Style(s.Width(16), s.Height(16))
			return
		}
		sh.providerLogo(tab.id, tab.name)
	})
}

// providerLogo draws a provider's brand logo, LobeHub's ProviderLogo: the
// brand tile from @lobehub/icons' avatar artwork (its background colour with
// the brand glyph scaled inside), or a letter tile for a provider without
// one. It is decorative — the rail tab and the group header already name the
// provider.
func (sh *Shell) providerLogo(providerID, providerName string) ui.Element {
	box := ui.Box().Style(modelProviderLogo)
	box.AccessHidden(true)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if spec, ok := providerLogoSpecs[providerID]; ok {
			drawProviderLogo(p, r, spec)
			return
		}
		drawProviderLetterLogo(p, r, providerName)
	})
	return box
}

// drawProviderLogo paints a provider's brand logo tile: a rounded square in
// the brand's background colour with its glyph scaled inside, as
// @lobehub/icons' IconAvatar draws type="avatar" shape="square".
func drawProviderLogo(p *ui.Painter, r ui.Rect, spec providerLogoSpec) {
	// A hairline ring keeps the light tiles (white backgrounds) visible on
	// the panel, as LobeHub's avatar shadow does.
	radius := r.W * 0.1
	p.Fill(r, s.Palette.Border, radius)
	inner := ui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
	p.Fill(inner, spec.background, radius)
	size := r.W * spec.multiple
	glyph := ui.Rect{X: r.X + (r.W-size)/2, Y: r.Y + (r.H-size)/2, W: size, H: size}
	p.Image(spec.glyph, glyph, ui.Contain)
}

// drawProviderLetterLogo paints the fallback tile for a provider without
// brand artwork: its initial on the shell's avatar colour for the name.
func drawProviderLetterLogo(p *ui.Painter, r ui.Rect, providerName string) {
	p.Fill(r, avatarColor(providerName), r.H/4)
	initial := avatarInitial(providerName)
	if initial == "" {
		return
	}
	label := p.ShapeText(initial, s.Of(s.FontSize(10), s.FontWeight(s.Semibold)), 0)
	p.Text(label, r.X+(r.W-label.Width)/2, r.Y+(r.H-label.Height)/2, s.RGB(255, 255, 255))
}

// modelPickerEntryView is one row of the list: a provider header (the
// provider's logo and name) or a model row.
func (sh *Shell) modelPickerEntryView(e modelPickerEntry) {
	if e.option == nil {
		ui.Row().Key(e.key).Style(modelGroupHeader).Children(func() {
			sh.providerLogo(e.provider.id, e.provider.name)
			ui.Text(e.provider.name).Style(modelGroupHeaderName)
		})
		return
	}
	sh.modelOptionView(*e.option)
}

// modelOptionView is one model row of the picker: its name, its reasoning
// effort as the secondary text when it is the current model and the user
// chose one for it, its provider's name, and a check mark on the current
// model. The row is marked selected while it is the current model and
// clicking it picks the model, as before.
func (sh *Shell) modelOptionView(o modelOption) {
	row := ui.Row().Style(modelOptionRow).Key("model-option-" + o.key()).Role(ui.RoleListItem)
	active := func() bool {
		current := sh.chatModel()
		return current.ProviderID == o.choice.ProviderID && current.ModelID == o.choice.ModelID
	}
	row.AccessSelected(active)
	row.Style(s.When(active, s.Background(s.Palette.SurfaceHover)))
	row.OnClick(func() { sh.pickModel(o.choice) })
	row.Children(func() {
		ui.Text(o.name).Style(modelOptionName)
		ui.Show(func() bool { return active() && sh.chatModelEffortValue() != "" }, func() {
			ui.Text(func() string { return reasoningEffortLabel(sh.chatModelEffortValue()) }).
				Key("model-option-effort-" + o.key()).
				Style(modelOptionEffort)
		})
		ui.Spacer()
		ui.Text(o.providerName).Style(modelOptionProvider)
		ui.Show(active, func() {
			// The check mark the current model row shows: decorative — the
			// row itself is marked selected.
			check := ui.Icon(checkIcon).Style(modelOptionCheck)
			check.AccessHidden(true)
		})
	})
}
