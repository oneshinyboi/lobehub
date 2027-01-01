package shell

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/catalogs"
)

// reasoningEffortTitle is the reasoning-effort bar's label: LobeHub's
// chat:reasoningEffort.title.
const reasoningEffortTitle = "Reasoning effort"

// reasoningEffortLevels is every effort level a model card may offer, in
// model-bank's canonical low → high order (REASONING_EFFORT_LEVELS).
var reasoningEffortLevels = []string{"none", "no_think", "minimal", "low", "medium", "high", "xhigh", "max"}

// reasoningEffortLabels maps a level to the label LobeHub shows for it
// (chat:reasoningEffort.levels.<level>): Off, Minimal, Low, Medium, High,
// Extra high and Max.
var reasoningEffortLabels = map[string]string{
	"none":     "Off",
	"no_think": "Off",
	"minimal":  "Minimal",
	"low":      "Low",
	"medium":   "Medium",
	"high":     "High",
	"xhigh":    "Extra high",
	"max":      "Max",
}

// reasoningEffortLabel returns the label of level: its LobeHub label, or
// "" for a level outside the known list.
func reasoningEffortLabel(level string) string { return reasoningEffortLabels[level] }

// effortSettings is one model's reasoning-effort control, resolved: the
// levels it offers (in canonical order), the level it runs at when the user
// picked none, and whether the effort also switches thinking
// (controlsThinking: the none level turns thinking off, every other level
// turns it on).
type effortSettings struct {
	levels           []string
	def              string
	controlsThinking bool
}

// cardEffortLevels reads a model card's settings.reasoningEffort control:
// its levels in canonical order, the default it declares and whether the
// effort switches thinking too. ok is false when the card declares no
// control, no levels or only unknown levels.
func cardEffortLevels(card catalogs.ModelCard) (levels []string, def string, controlsThinking bool, ok bool) {
	if len(card.Raw) == 0 {
		return nil, "", false, false
	}
	var raw struct {
		Settings struct {
			ReasoningEffort *struct {
				ControlsThinking bool     `json:"controlsThinking"`
				Default          string   `json:"default"`
				Levels           []string `json:"levels"`
			} `json:"reasoningEffort"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(card.Raw, &raw); err != nil || raw.Settings.ReasoningEffort == nil {
		return nil, "", false, false
	}
	levels = canonicalEffortLevels(raw.Settings.ReasoningEffort.Levels)
	if len(levels) == 0 {
		return nil, "", false, false
	}
	return levels, raw.Settings.ReasoningEffort.Default, raw.Settings.ReasoningEffort.ControlsThinking, true
}

// canonicalEffortLevels returns levels in the canonical low → high order
// with duplicates dropped, as model-bank's sortReasoningEffortLevels does.
func canonicalEffortLevels(levels []string) []string {
	var out []string
	for _, level := range reasoningEffortLevels {
		if slices.Contains(levels, level) {
			out = append(out, level)
		}
	}
	return out
}

// reasoningEffortCatalog resolves every model card's reasoning-effort
// control once, keyed by provider id and model id.
var reasoningEffortCatalog = sync.OnceValue(func() map[string]effortSettings {
	type cardSettings struct {
		providerID       string
		levels           []string
		def              string
		controlsThinking bool
		has              bool
	}
	byModel := map[string][]cardSettings{}
	for _, card := range catalogs.ModelBank.Models {
		levels, def, controlsThinking, has := cardEffortLevels(card)
		byModel[card.ID] = append(byModel[card.ID], cardSettings{
			providerID:       card.ProviderID,
			levels:           levels,
			def:              def,
			controlsThinking: controlsThinking,
			has:              has,
		})
	}
	out := map[string]effortSettings{}
	for modelID, cards := range byModel {
		for _, own := range cards {
			// The model's own control, else the same model's control under
			// another provider, as LobeHub's resolveReasoningEffortSettings
			// resolves it (aggregators serve models without copying their
			// settings).
			settings := own
			if !settings.has {
				for _, other := range cards {
					if other.has {
						settings = other
						break
					}
				}
			}
			if !settings.has || len(settings.levels) == 0 {
				continue
			}
			// The first declared default the control's levels offer, else
			// the middle level (LobeHub's inherited default).
			def := ""
			for _, candidate := range append([]cardSettings{own}, cards...) {
				if candidate.has && candidate.def != "" && slices.Contains(settings.levels, candidate.def) {
					def = candidate.def
					break
				}
			}
			if def == "" {
				def = settings.levels[len(settings.levels)/2]
			}
			out[own.providerID+"\x00"+modelID] = effortSettings{
				levels:           settings.levels,
				def:              def,
				controlsThinking: settings.controlsThinking,
			}
		}
	}
	return out
})

// modelReasoningSettings returns the reasoning-effort control of the model
// providerID serves: its levels (low → high), the default level when the
// user picked none and whether it switches thinking too. ok is false for a
// model without an effort control.
func modelReasoningSettings(providerID, modelID string) (effortSettings, bool) {
	settings, found := reasoningEffortCatalog()[providerID+"\x00"+modelID]
	if !found {
		return effortSettings{}, false
	}
	return settings, true
}

// chatEffortModelKey names a model in the effort picks: "provider/model".
func chatEffortModelKey(choice modelChoice) string {
	return choice.ProviderID + "/" + choice.ModelID
}

// chatEffortPick reads the reasoning effort the user chose for the open
// chat's current model: the open saved conversation's own pin for that
// model when it has one, else the open agent's pick; "" when none was
// chosen or the model does not offer the level. It reads the signals, so
// call it inside a binding.
func (sh *Shell) chatEffortPick() string {
	choice := sh.chatModel()
	if !choice.configured() {
		return ""
	}
	var byTopic, byAgent map[string]string
	if sh.chatEffortByTopic != nil {
		byTopic = sh.chatEffortByTopic.Get()
	}
	if sh.chatEffortByAgent != nil {
		byAgent = sh.chatEffortByAgent.Get()
	}
	return sh.effortPick(choice, byTopic, byAgent)
}

// chatEffortPickPeek is chatEffortPick for event handlers and goroutines,
// reading the signals without subscribing.
func (sh *Shell) chatEffortPickPeek() string {
	choice := sh.chatModelPeek()
	if !choice.configured() {
		return ""
	}
	var byTopic, byAgent map[string]string
	if sh.chatEffortByTopic != nil {
		byTopic = sh.chatEffortByTopic.Peek()
	}
	if sh.chatEffortByAgent != nil {
		byAgent = sh.chatEffortByAgent.Peek()
	}
	return sh.effortPick(choice, byTopic, byAgent)
}

// effortPick resolves the chosen effort of choice from the two pick maps:
// the open conversation's pin when the chat saves to one and the pin is
// for choice's model, else the open agent's pick, kept only while the
// model's levels offer it.
func (sh *Shell) effortPick(choice modelChoice, byTopic, byAgent map[string]string) string {
	settings, ok := modelReasoningSettings(choice.ProviderID, choice.ModelID)
	if !ok {
		return ""
	}
	levels := settings.levels
	picked := ""
	if sh.chatSaveTopicId != "" {
		if pin := byTopic[sh.chatSaveTopicId]; pin != "" {
			if model, level, found := strings.Cut(pin, "\x00"); found && model == chatEffortModelKey(choice) {
				picked = level
			}
		}
	}
	if picked == "" {
		picked = byAgent[sh.chatAgentId]
	}
	if picked == "" || !slices.Contains(levels, picked) {
		return ""
	}
	return picked
}

// chatModelEffortState is what the picker's reasoning-effort bar shows for
// the open chat's current model: whether the model has an effort control,
// its levels and the level shown — the user's pick when the model offers it,
// else the model's default, as LobeHub's resolveReasoningEffortValue does.
type chatModelEffortState struct {
	shown  bool
	levels []string
	value  string
}

// index returns the place of the shown level in levels, -1 for none.
func (st chatModelEffortState) index() int {
	return slices.Index(st.levels, st.value)
}

// chatModelEffortState reads the reasoning-effort state of the open chat's
// current model. It reads the signals, so call it inside a binding.
func (sh *Shell) chatModelEffortState() chatModelEffortState {
	choice := sh.chatModel()
	if !choice.configured() {
		return chatModelEffortState{}
	}
	settings, ok := modelReasoningSettings(choice.ProviderID, choice.ModelID)
	if !ok {
		return chatModelEffortState{}
	}
	value := sh.chatEffortPick()
	if value == "" {
		value = settings.def
	}
	return chatModelEffortState{shown: true, levels: settings.levels, value: value}
}

// chatModelEffortStatePeek is chatModelEffortState for event handlers and
// goroutines, reading the signals without subscribing.
func (sh *Shell) chatModelEffortStatePeek() chatModelEffortState {
	choice := sh.chatModelPeek()
	if !choice.configured() {
		return chatModelEffortState{}
	}
	settings, ok := modelReasoningSettings(choice.ProviderID, choice.ModelID)
	if !ok {
		return chatModelEffortState{}
	}
	value := sh.chatEffortPickPeek()
	if value == "" {
		value = settings.def
	}
	return chatModelEffortState{shown: true, levels: settings.levels, value: value}
}

// chatModelEffortValue returns the effort level the open chat's current
// model runs at — the user's pick when the model offers it, else the model's
// default — or "" when the model has no reasoning-effort control. It reads
// the signals, so call it inside a binding.
func (sh *Shell) chatModelEffortValue() string {
	return sh.chatModelEffortState().value
}

// chatRequestReasoning returns the reasoning parameters a chat request for
// the open chat's current model carries, resolved as LobeHub's
// applyModelExtendParams resolves them: the level the model runs at — the
// user's pick when offered, else the card's default — is sent as
// reasoning_effort; a model whose effort control also switches thinking
// (controlsThinking) sends thinking "enabled" alongside an effort, or
// thinking "disabled" with no effort at Off (none). Both are "" for a model
// without an effort control.
func (sh *Shell) chatRequestReasoning() (effort, thinking string) {
	choice := sh.chatModelPeek()
	if !choice.configured() {
		return "", ""
	}
	settings, ok := modelReasoningSettings(choice.ProviderID, choice.ModelID)
	if !ok {
		return "", ""
	}
	level := sh.chatEffortPickPeek()
	if level == "" {
		level = settings.def
	}
	if settings.controlsThinking {
		if level == "none" {
			return "", "disabled"
		}
		return level, "enabled"
	}
	return level, ""
}

// syncChatEffortSlider puts the picker's effort slider on the current
// model's shown level.
func (sh *Shell) syncChatEffortSlider() {
	if sh.chatEffortSlider == nil {
		return
	}
	idx := max(sh.chatModelEffortStatePeek().index(), 0)
	sh.chatEffortSlider.Set(float64(idx))
}

// commitChatEffort records the level at index idx of the current model's
// levels as the open chat's chosen reasoning effort.
func (sh *Shell) commitChatEffort(idx int) {
	st := sh.chatModelEffortStatePeek()
	if !st.shown || idx < 0 || idx >= len(st.levels) {
		return
	}
	sh.setChatModelEffort(st.levels[idx])
}

var (
	// modelReasoningBar is the ReasoningEffortBar: the slim footer under
	// the picker's rail and list with the label, the level's name and the
	// slider, above a hairline divider.
	modelReasoningBar = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(12),
		s.Padding(8, 12),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(s.Palette.Border),
	)
	modelReasoningLabel = s.Of(
		s.FontSize(12),
		s.TextColor(s.Palette.TextMuted),
		s.NoShrink(true),
	)
	modelReasoningValue = s.Of(
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.Text),
		s.NoShrink(true),
	)
	modelReasoningSlider = s.Of(
		s.Grow(1),
		s.Height(20),
		s.MinWidth(96),
	)
)

// modelReasoningEffortBar is the picker's ReasoningEffortBar, shown as the
// panel's footer while the open chat's current model has a reasoning-effort
// control: the "Reasoning effort" label, the shown level's name (Off,
// Minimal, Low, Medium, High, Extra high, Max) and a slider over the
// model's levels. Moving the slider records the level as the chat's chosen
// effort. effort is the picker's memo of the effort state.
func (sh *Shell) modelReasoningEffortBar(effort *ui.Memo[chatModelEffortState]) {
	ui.Show(func() bool { return effort.Get().shown }, func() {
		st := effort.Peek()
		bar := ui.Row().Key("model-reasoning-effort").Style(modelReasoningBar)
		bar.Children(func() {
			ui.Text(reasoningEffortTitle).Style(modelReasoningLabel)
			ui.Text(func() string { return reasoningEffortLabel(effort.Get().value) }).
				Key("model-reasoning-value").
				Style(modelReasoningValue)
			if len(st.levels) < 2 {
				return
			}
			maxIdx := float64(len(st.levels) - 1)
			idx := 0
			slider := ui.SliderBase(sh.chatEffortSlider, 0.0, maxIdx, ui.SliderOptions{Step: 1}).
				Key("model-reasoning-slider").
				Label(reasoningEffortTitle).
				Style(modelReasoningSlider)
			slider.OnChange(func() {
				sh.commitChatEffort(int(sh.chatEffortSlider.Peek()))
			})
			slider.Draw(func(p *ui.Painter, r ui.Rect) {
				drawReasoningSlider(p, r, idx, int(maxIdx))
			})
			ui.Effect(func() {
				idx = int(sh.chatEffortSlider.Get())
				slider.Repaint()
			})
		})
	})
}

// drawReasoningSlider paints the reasoning-effort slider: a slim track
// filled to the current stop, a dot on every other stop the model offers
// and a round knob marking the current one.
func drawReasoningSlider(p *ui.Painter, r ui.Rect, idx, maxIdx int) {
	if maxIdx <= 0 {
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx > maxIdx {
		idx = maxIdx
	}
	const knob = float32(14)
	const trackH = float32(4)
	cy := r.Y + r.H/2
	start := r.X + knob/2
	end := r.X + r.W - knob/2
	if end < start {
		start, end = r.X, r.X+r.W
	}
	span := end - start
	x := start + span*float32(idx)/float32(maxIdx)
	y := cy - trackH/2
	p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: trackH}, s.Palette.Border, trackH/2)
	if x > r.X {
		p.Fill(ui.Rect{X: r.X, Y: y, W: x - r.X, H: trackH}, s.Palette.Text, trackH/2)
	}
	// The stops the model offers, each a dot; the knob covers the current.
	for i := 0; i <= maxIdx; i++ {
		if i == idx {
			continue
		}
		cx := start + span*float32(i)/float32(maxIdx)
		p.Fill(ui.Rect{X: cx - 1.5, Y: cy - 1.5, W: 3, H: 3}, s.Palette.TextMuted, 1.5)
	}
	p.Fill(ui.Rect{X: x - knob/2, Y: cy - knob/2, W: knob, H: knob}, s.RGB(255, 255, 255), knob/2)
	p.StrokePath(new(ui.Path).Circle(x, cy, knob/2-0.5), 1, s.Palette.Border)
}
