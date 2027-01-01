package shell

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/catalogs"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
)

// modelPickerLimit is the most rows the model picker lists at once; a query
// that matches more shows the count caption instead.
const modelPickerLimit = 50

// noModelLabel is the Model control's label while neither the open agent
// nor a pick names a Provider and a Model.
const noModelLabel = "No model configured"

var (
	headerRow = s.Of(
		s.Direction(s.Horizontal),
		s.Gap(12),
		s.Align(s.Center),
	)
	modelControlButton = s.Of(
		s.Padding(4, 10),
		s.Radius(8),
	)
	modelPickerPanel = s.Of(
		s.Width(360),
	)
	modelPicker = s.Of(
		s.Gap(6),
		s.Align(s.Stretch),
	)
	modelPickerCaption = s.Of(
		s.FontSize(13),
		s.TextColor(s.Palette.TextMuted),
	)
	modelPickerList = s.Of(
		s.MaxHeight(360),
		s.Overflow(s.Scroll),
		s.Gap(2),
		s.Align(s.Stretch),
	)
	modelOptionRow = s.Of(
		s.Direction(s.Horizontal),
		s.Padding(6, 8),
		s.Radius(6),
		s.Gap(8),
		s.Align(s.Center),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	modelOptionName = s.Of(
		s.FontSize(14),
		s.TextColor(s.Palette.Text),
	)
	modelOptionProvider = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
	)
)

// modelChoice names a model and the provider that serves it: the override
// the picker sets for an agent's new chat.
type modelChoice struct {
	ProviderID string
	ModelID    string
}

// configured reports whether the choice names both a provider and a model,
// the two fields a chat request needs.
func (c modelChoice) configured() bool {
	return strings.TrimSpace(c.ProviderID) != "" && strings.TrimSpace(c.ModelID) != ""
}

// modelOption is one row of the model picker: a model of the embedded
// catalog with the provider that serves it.
type modelOption struct {
	choice       modelChoice
	name         string
	providerName string
}

// key names the option's row: its provider and model ids.
func (o modelOption) key() string {
	return o.choice.ProviderID + "/" + o.choice.ModelID
}

// chatModelOptions returns the models the picker offers: every enabled chat
// model (ModelCard.Type "chat") whose provider card is enabled in the
// embedded model-bank catalog, ordered by provider name, provider id and
// then model display name (falling back to the model id). The embedded
// catalog never changes, so the list is built once.
var chatModelOptions = sync.OnceValue(func() []modelOption {
	var options []modelOption
	for _, provider := range catalogs.ModelBank.Providers {
		if !provider.Enabled {
			continue
		}
		providerName := strings.TrimSpace(provider.Name)
		if providerName == "" {
			providerName = provider.ID
		}
		for _, model := range catalogs.ModelsByProvider(provider.ID) {
			if !model.Enabled || model.Type != "chat" {
				continue
			}
			name := strings.TrimSpace(model.DisplayName)
			if name == "" {
				name = model.ID
			}
			options = append(options, modelOption{
				choice:       modelChoice{ProviderID: model.ProviderID, ModelID: model.ID},
				name:         name,
				providerName: providerName,
			})
		}
	}
	sort.SliceStable(options, func(i, j int) bool {
		a, b := options[i], options[j]
		if c := compareFolded(a.providerName, b.providerName); c != 0 {
			return c < 0
		}
		if a.choice.ProviderID != b.choice.ProviderID {
			return a.choice.ProviderID < b.choice.ProviderID
		}
		if c := compareFolded(a.name, b.name); c != 0 {
			return c < 0
		}
		return a.choice.ModelID < b.choice.ModelID
	})
	return options
})

// compareFolded compares a and b case-insensitively, falling back to their
// exact bytes when their folded forms agree.
func compareFolded(a, b string) int {
	fa, fb := strings.ToLower(a), strings.ToLower(b)
	switch {
	case fa < fb:
		return -1
	case fa > fb:
		return 1
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// chatModelMatches returns the picker options that match query,
// case-insensitively over the model id and display name and the provider
// id and name, in picker order. An empty query matches every option.
func chatModelMatches(query string) []modelOption {
	all := chatModelOptions()
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return all
	}
	matches := make([]modelOption, 0, len(all))
	for _, option := range all {
		if strings.Contains(strings.ToLower(option.choice.ModelID), q) ||
			strings.Contains(strings.ToLower(option.name), q) ||
			strings.Contains(strings.ToLower(option.choice.ProviderID), q) ||
			strings.Contains(strings.ToLower(option.providerName), q) {
			matches = append(matches, option)
		}
	}
	return matches
}

// modelDisplayName returns the model's display name in the embedded catalog,
// falling back to its id when the catalog has no card for the provider and
// model or the card has no display name.
func modelDisplayName(choice modelChoice) string {
	if card, ok := catalogs.LookupModel(choice.ProviderID, choice.ModelID); ok {
		if name := strings.TrimSpace(card.DisplayName); name != "" {
			return name
		}
	}
	return choice.ModelID
}

// chatModel reads the open chat's model and provider for a binding: the
// open saved conversation's pinned Model and Provider when both are set,
// then the agent's override when the picker set one, and the agent's own
// Provider and Model otherwise.
func (sh *Shell) chatModel() modelChoice {
	if sh.chatTopicModel != nil {
		if pinned := sh.chatTopicModel.Get(); pinned.configured() {
			return pinned
		}
	}
	return sh.agentModel()
}

// agentModel reads the agent's override, or the agent's own Provider and
// Model when the picker set none, for a binding.
func (sh *Shell) agentModel() modelChoice {
	override := modelChoice{}
	if sh.chatModelOverride != nil {
		override = sh.chatModelOverride.Get()
	}
	if override.configured() {
		return override
	}
	return modelChoice{ProviderID: sh.chatAgent.Provider, ModelID: sh.chatAgent.Model}
}

// chatModelPeek is chatModel for event handlers and goroutines, reading the
// signals without subscribing.
func (sh *Shell) chatModelPeek() modelChoice {
	if sh.chatTopicModel != nil {
		if pinned := sh.chatTopicModel.Peek(); pinned.configured() {
			return pinned
		}
	}
	return sh.agentModelPeek()
}

// agentModelPeek is agentModel for event handlers and goroutines, reading
// the signals without subscribing.
func (sh *Shell) agentModelPeek() modelChoice {
	override := modelChoice{}
	if sh.chatModelOverride != nil {
		override = sh.chatModelOverride.Peek()
	}
	if override.configured() {
		return override
	}
	return modelChoice{ProviderID: sh.chatAgent.Provider, ModelID: sh.chatAgent.Model}
}

// chatRequestAgent returns the open agent's chat configuration with the
// override's provider and model in place of the agent's when the picker set
// one, keeping its SystemRole.
func (sh *Shell) chatRequestAgent() chat.Agent {
	agent := sh.chatAgent
	if override := sh.chatModelPeek(); override.configured() {
		agent.Provider = override.ProviderID
		agent.Model = override.ModelID
	}
	return agent
}

// modelControlLabel is the Model control's label: the current model's
// catalog display name (falling back to its id), or "No model configured"
// while neither the agent nor an override names a provider and a model.
func (sh *Shell) modelControlLabel() string {
	choice := sh.chatModel()
	if !choice.configured() {
		return noModelLabel
	}
	return modelDisplayName(choice)
}

// modelControlVisible reports whether the header shows the Model control:
// in the Agents section with a chat open — a new chat or a selected saved
// conversation, which sends with the same model override.
func (sh *Shell) modelControlVisible() bool {
	if sh.chatOpen == nil || sh.selected == nil {
		return false
	}
	return sh.current().ID == "agents" && sh.chatOpen.Get()
}

// modelControl builds the header's Model control: a button named "Model"
// labelled with the current model, disabled while a reply streams, a model
// update is in flight or the composer is disabled, that opens the model
// picker popup.
func (sh *Shell) modelControl() {
	btn := ui.Button(func() string { return sh.modelControlLabel() }).Key("chat-model")
	btn.Label("Model")
	btn.Style(modelControlButton)
	btn.Disabled(func() bool {
		return (sh.chatStreaming != nil && sh.chatStreaming.Get()) ||
			(sh.chatModelBusy != nil && sh.chatModelBusy.Get()) ||
			sh.chatComposerDisabled()
	})
	btn.OnClick(sh.toggleModelPicker)
	ui.Popover(btn, sh.chatModelOpen, func(panel ui.Element) {
		panel.Style(modelPickerPanel)
		sh.modelPickerView()
	})
}

// toggleModelPicker opens or closes the model picker: opening starts from an
// empty search, so the first rows of the catalog show. It does nothing while
// a reply streams or a model update is in flight.
func (sh *Shell) toggleModelPicker() {
	if sh.chatModelOpen == nil {
		return
	}
	if sh.chatModelOpen.Peek() {
		sh.chatModelOpen.Set(false)
		return
	}
	if sh.chatStreaming != nil && sh.chatStreaming.Peek() {
		return
	}
	if sh.chatModelBusy != nil && sh.chatModelBusy.Peek() {
		return
	}
	if sh.chatModelQuery != nil {
		sh.chatModelQuery.Set("")
	}
	sh.chatModelOpen.Set(true)
}

// pickModel chooses choice as the open chat's model and closes the picker,
// clearing its search. In a saved conversation — a selected conversation,
// or a new chat whose first send already created its topic — the choice is
// written to that conversation with topic.updateTopicModel through the
// history manager: the Model control is disabled while the request is in
// flight, the choice applies to the chat and the conversation on success,
// and a failure shows the chat's model error line and keeps the previous
// model. In a new chat with no conversation yet the choice is the agent's
// override for its new chats (F-065): the header shows it and the next send
// and the topic its first send creates carry it.
func (sh *Shell) pickModel(choice modelChoice) {
	if !choice.configured() || sh.chatModelOverride == nil {
		return
	}
	if sh.chatModelBusy != nil && sh.chatModelBusy.Peek() {
		return
	}
	sh.resetModelPicker()
	if topicId := sh.chatSaveTopicId; topicId != "" && sh.hist != nil {
		sh.setTopicModel(topicId, choice)
		return
	}
	if sh.chatTopicModel != nil {
		sh.chatTopicModel.Set(modelChoice{})
	}
	if sh.chatModelChoices == nil {
		sh.chatModelChoices = map[string]modelChoice{}
	}
	if sh.chatAgentId != "" {
		sh.chatModelChoices[sh.chatAgentId] = choice
	}
	sh.chatModelOverride.Set(choice)
}

// resetModelPicker closes the picker and clears its search.
func (sh *Shell) resetModelPicker() {
	if sh.chatModelOpen != nil {
		sh.chatModelOpen.Set(false)
	}
	if sh.chatModelQuery != nil {
		sh.chatModelQuery.Set("")
	}
}

// clearChatModelChoices drops every agent's model override, as signing out
// does, and closes the picker.
func (sh *Shell) clearChatModelChoices() {
	sh.chatModelChoices = map[string]modelChoice{}
	if sh.chatModelOverride != nil {
		sh.chatModelOverride.Set(modelChoice{})
	}
	sh.resetModelPicker()
}

// modelPickerView builds the model picker popup: a search field focused on
// open, the match count caption when more than modelPickerLimit models
// match, and up to modelPickerLimit rows of the matching enabled chat
// models, each showing the model's name and its provider's name.
func (sh *Shell) modelPickerView() {
	ui.Column().Style(modelPicker).Children(func() {
		search := ui.TextInput(sh.chatModelQuery)
		search.Label("Search models")
		search.Placeholder("Search models")
		search.Key("model-search")
		search.AutoFocus()
		ui.Show(func() bool { return len(sh.modelPickerMatches()) > modelPickerLimit }, func() {
			ui.Text(func() string {
				return fmt.Sprintf("%d matches — type to narrow", len(sh.modelPickerMatches()))
			}).Key("model-matches").Style(modelPickerCaption)
		})
		ui.Column().Style(modelPickerList).Role(ui.RoleList).Label("Models").Children(func() {
			ui.For(func() []modelOption { return sh.modelPickerRows() }, func(o modelOption) string { return o.key() }, func(o modelOption) {
				row := ui.Row().Style(modelOptionRow).Key("model-option-" + o.key()).Role(ui.RoleListItem)
				row.OnClick(func() { sh.pickModel(o.choice) })
				row.Children(func() {
					ui.Text(o.name).Style(modelOptionName)
					ui.Spacer()
					ui.Text(o.providerName).Style(modelOptionProvider)
				})
			})
		})
	})
}

// modelPickerMatches returns the picker options matching the search text,
// reading the query for a binding.
func (sh *Shell) modelPickerMatches() []modelOption {
	query := ""
	if sh.chatModelQuery != nil {
		query = sh.chatModelQuery.Get()
	}
	return chatModelMatches(query)
}

// modelPickerRows returns the rows the picker shows: the first
// modelPickerLimit matches.
func (sh *Shell) modelPickerRows() []modelOption {
	matches := sh.modelPickerMatches()
	if len(matches) > modelPickerLimit {
		matches = matches[:modelPickerLimit]
	}
	return matches
}
