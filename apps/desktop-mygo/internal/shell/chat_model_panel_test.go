package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// pickerTabs returns the open model picker's rail tabs in order, the
// Favorites star first then each enabled provider.
func pickerTabs(t *testing.T, tt *ui.Tester) []ui.AccessInfo {
	t.Helper()
	rail, ok := tt.AccessByRole(ui.RoleTabList, "Model providers")
	if !ok {
		t.Fatalf("Model providers rail missing; texts %q", tt.Texts())
	}
	var tabs []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleTab && a.ParentID == rail.ID {
			tabs = append(tabs, a)
		}
	}
	return tabs
}

// pickerList returns the open model picker's Models list.
func pickerList(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	list, ok := tt.AccessByRole(ui.RoleList, "Models")
	if !ok {
		t.Fatalf("Models list missing; texts %q", tt.Texts())
	}
	return list
}

// pickerHeadings returns the provider headers of the open model picker's
// list, in list order: the text nodes that sit directly in the list.
func pickerHeadings(t *testing.T, tt *ui.Tester) []string {
	t.Helper()
	list := pickerList(t, tt)
	var out []string
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleText && a.ParentID == list.ID {
			out = append(out, a.Name)
		}
	}
	return out
}

// pickerSlider returns the open model picker's reasoning-effort slider.
func pickerSlider(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	slider, ok := tt.AccessByRole(ui.RoleSlider, "Reasoning effort")
	if !ok {
		t.Fatalf("Reasoning effort slider missing; texts %q", tt.Texts())
	}
	return slider
}

// slideReasoningEffort moves the open picker's reasoning-effort slider with
// the keyboard: a click gives it the focus, then key moves it (KeyEnd for
// the last level, KeyHome for the first, KeyLeft and KeyRight a step).
func slideReasoningEffort(t *testing.T, tt *ui.Tester, key ui.Key) {
	t.Helper()
	slider := pickerSlider(t, tt)
	tt.ClickAt(slider.Bounds.Center())
	tt.Key(0, key)
	tt.Frame()
}

// TestShellChatModelPickerSearchGroupsAcrossProviders checks the picker's
// search: typed text filters across every enabled provider (whatever rail
// tab was selected), matching the model's display name, id and its
// provider's name case-insensitively, and the matches stay grouped under
// their provider headers in provider name order.
func TestShellChatModelPickerSearchGroupsAcrossProviders(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "deepseek", "deepseek-v4-pro", ""))
	})
	openChat(t, f, "Researcher")
	openModelPicker(t, f.tt)

	replaceFieldText(f.tt, "gemini")
	rows := modelRows(f.tt)
	if len(rows) != 24 {
		t.Fatalf("model rows for gemini = %d, want 24: %q", len(rows), rowNames(rows))
	}
	// Matches of each provider sit under its header, in provider name order.
	if got := pickerHeadings(t, f.tt); !slices.Equal(got, []string{"CometAPI", "Google", "LobeBase"}) {
		t.Errorf("provider headers for gemini = %q, want CometAPI, Google, LobeBase", got)
	}
	// Each group holds only its own provider's models: the rows, in order,
	// list CometAPI's 4, Google's 11 and LobeBase's 9 matches.
	names := rowNames(rows)
	for i, name := range names {
		switch {
		case i < 4:
			if !strings.HasSuffix(name, " CometAPI") {
				t.Errorf("row %d %q for gemini is not CometAPI's", i, name)
			}
		case i < 15:
			if !strings.HasSuffix(name, " Google") {
				t.Errorf("row %d %q for gemini is not Google's", i, name)
			}
		default:
			if !strings.HasSuffix(name, " LobeBase") {
				t.Errorf("row %d %q for gemini is not LobeBase's", i, name)
			}
		}
	}
	for _, want := range []string{"Gemini 2.5 Pro CometAPI", "Gemini 4 Argon Google", "Nano Banana 3 LobeBase"} {
		if !slices.Contains(names, want) {
			t.Errorf("row %q missing from gemini's matches %q", want, names)
		}
	}
	// While the search spans every provider no rail tab is selected.
	for _, tab := range pickerTabs(t, f.tt) {
		if tab.Selected {
			t.Errorf("rail tab %q selected while searching across providers", tab.Name)
		}
	}

	// Clicking a rail tab leaves the search and shows that provider's
	// models again.
	if err := f.tt.Click("OpenAI"); err != nil {
		t.Fatalf("click rail tab OpenAI: %v", err)
	}
	f.tt.Frame()
	if got := len(modelRows(f.tt)); got != 11 {
		t.Errorf("model rows after clicking the OpenAI tab = %d, want 11", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelPickerSearchNoMatches checks the picker's empty state
// when nothing matches: no model rows show, LobeHub's "No results found"
// empty state shows, and clearing the search brings the rail tab's models
// back.
func TestShellChatModelPickerSearchNoMatches(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "deepseek", "deepseek-v4-pro", ""))
	})
	openChat(t, f, "Researcher")
	openModelPicker(t, f.tt)

	replaceFieldText(f.tt, "zz-no-such-model")
	if rows := modelRows(f.tt); len(rows) != 0 {
		t.Errorf("model rows for a query matching nothing = %d (%q), want none", len(rows), rowNames(rows))
	}
	if !f.tt.HasExactText("No results found") {
		t.Errorf("empty state for a search matching nothing missing; texts %q", f.tt.Texts())
	}
	replaceFieldText(f.tt, "")
	f.tt.Frame()
	if got := len(modelRows(f.tt)); got != 4 {
		t.Errorf("model rows after clearing the search = %d, want the DeepSeek tab's 4", got)
	}
	if f.tt.HasExactText("No results found") {
		t.Errorf("empty state still shown after clearing the search; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelPickerReasoningEffort checks the ReasoningEffortBar in
// the picker: for a model with a reasoning-effort control, the label
// "Reasoning effort", the level's name and a slider over the model's levels
// (from the model card's settings.reasoningEffort, defaulting to the
// resolved default). Moving the slider records the chosen level: the picker
// shows it as the current row's secondary text and the composer's chip
// shows it, and reopening the picker keeps it — persisted for the agent.
func TestShellChatModelPickerReasoningEffort(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "deepseek", "deepseek-v4-pro", ""))
	})
	openChat(t, f, "Researcher")
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro" {
		t.Fatalf("model chip label before choosing effort = %q, want DeepSeek V4 Pro", got)
	}
	openModelPicker(t, f.tt)

	// The bar: its label, the model's default level (DeepSeek V4 Pro offers
	// none, low, high, max with high as the resolved default) and the
	// slider over its 4 levels.
	if !f.tt.HasExactText("Reasoning effort") {
		t.Errorf("Reasoning effort label missing; texts %q", f.tt.Texts())
	}
	if !f.tt.HasExactText("High") {
		t.Errorf("default level High missing; texts %q", f.tt.Texts())
	}
	slider := pickerSlider(t, f.tt)
	if slider.Min != 0 || slider.Max != 3 || slider.Now != 2 || slider.Step != 1 {
		t.Errorf("effort slider = min %v max %v now %v step %v, want 0..3 now 2 step 1",
			slider.Min, slider.Max, slider.Now, slider.Step)
	}
	// Before any level is chosen the current row shows no secondary text.
	for _, row := range modelRows(f.tt) {
		if row.Name == "DeepSeek V4 Pro Max DeepSeek" {
			t.Errorf("row shows an effort before one was chosen: %q", row.Name)
		}
	}

	// Pick Max (the last level): the secondary text on the current row and
	// the chip follow.
	slideReasoningEffort(t, f.tt, ui.KeyEnd)
	if got := pickerSlider(t, f.tt).Now; got != 3 {
		t.Fatalf("effort slider after End = %v, want 3", got)
	}
	if got := rowNames(modelRows(f.tt)); !slices.Contains(got, "DeepSeek V4 Pro Max DeepSeek") {
		t.Errorf("current row missing its reasoning-effort secondary text Max: %q", got)
	}
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro Max" {
		t.Errorf("model chip label after choosing Max = %q, want DeepSeek V4 Pro Max", got)
	}
	// The first level is none, LobeHub's "Off": stepping Home shows it.
	f.tt.Key(0, ui.KeyHome)
	f.tt.Frame()
	if got := rowNames(modelRows(f.tt)); !slices.Contains(got, "DeepSeek V4 Pro Off DeepSeek") {
		t.Errorf("current row missing its reasoning-effort secondary text Off: %q", got)
	}
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro Off" {
		t.Errorf("model chip label after choosing Off = %q, want DeepSeek V4 Pro Off", got)
	}
	// Back to Max for the persistence checks.
	f.tt.Key(0, ui.KeyEnd)
	f.tt.Frame()
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro Max" {
		t.Errorf("model chip label after returning to Max = %q, want DeepSeek V4 Pro Max", got)
	}

	// Reopening the picker keeps the chosen level: it is persisted.
	f.tt.Key(0, ui.KeyEscape)
	if _, ok := f.tt.AccessByRole(ui.RoleSlider, "Reasoning effort"); ok {
		t.Errorf("reasoning-effort slider still shown after Escape")
	}
	openModelPicker(t, f.tt)
	if got := pickerSlider(t, f.tt).Now; got != 3 {
		t.Errorf("effort slider after reopening the picker = %v, want 3 (persisted)", got)
	}
	if !f.tt.HasExactText("Max") {
		t.Errorf("persisted level Max missing from the reopened picker; texts %q", f.tt.Texts())
	}
	if got := rowNames(modelRows(f.tt)); !slices.Contains(got, "DeepSeek V4 Pro Max DeepSeek") {
		t.Errorf("current row missing its secondary text after reopening: %q", got)
	}
	f.tt.Key(0, ui.KeyEscape)
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro Max" {
		t.Errorf("model chip label after reopening and closing = %q, want DeepSeek V4 Pro Max", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelPickerReasoningEffortPerAgent checks the chosen effort
// belongs to the agent that chose it: another agent keeps its own default,
// and signing out clears the choices.
func TestShellChatModelPickerReasoningEffortPerAgent(t *testing.T) {
	f := newSignInFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-a", "Researcher", "deepseek", "deepseek-v4-pro", ""),
			chatAgent("agt-b", "Writer", "deepseek", "deepseek-v4-pro", ""),
		)
	})
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in: %v", err)
	}
	eventually(t, f.tt, "signed in", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents: %v", err)
	}
	eventually(t, f.tt, "the agents", func() bool { return f.tt.HasExactText("Researcher") && f.tt.HasExactText("Writer") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	f.tt.Frame()
	openModelPicker(t, f.tt)
	slideReasoningEffort(t, f.tt, ui.KeyEnd)
	f.tt.Key(0, ui.KeyEscape)
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro Max" {
		t.Fatalf("Researcher chip label = %q, want DeepSeek V4 Pro Max", got)
	}

	// Writer has its own (unset) effort: the chip shows the model alone and
	// its picker opens on the model's default level.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents list", func() bool { return f.tt.HasExactText("Writer") })
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("click Writer: %v", err)
	}
	f.tt.Frame()
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro" {
		t.Errorf("Writer chip label = %q, want DeepSeek V4 Pro (no effort chosen)", got)
	}
	openModelPicker(t, f.tt)
	if got := pickerSlider(t, f.tt).Now; got != 2 {
		t.Errorf("Writer effort slider = %v, want its default 2", got)
	}
	f.tt.Key(0, ui.KeyEscape)

	// Signing out clears the effort pick: signing in again opens Researcher
	// on the model's default level again.
	if err := f.tt.Click("Settings"); err != nil {
		t.Fatalf("click Settings: %v", err)
	}
	if err := f.tt.Click("Sign out"); err != nil {
		t.Fatalf("click Sign out: %v", err)
	}
	eventually(t, f.tt, "signed out", func() bool {
		_, ok := f.tt.Find("Sign in")
		return ok && !f.tt.HasText("Signed in to ")
	})
	if err := f.tt.Click("Sign in"); err != nil {
		t.Fatalf("click Sign in again: %v", err)
	}
	eventually(t, f.tt, "signed in again", func() bool { return f.tt.HasText("Signed in to " + f.stub.URL()) })
	if err := f.tt.Click("Agents"); err != nil {
		t.Fatalf("click Agents again: %v", err)
	}
	eventually(t, f.tt, "the agents again", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher again: %v", err)
	}
	f.tt.Frame()
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro" {
		t.Errorf("Researcher chip label after signing in again = %q, want DeepSeek V4 Pro (the effort cleared)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelPickerReasoningEffortTopicPin checks the chosen effort
// in a saved conversation is pinned on that conversation for its model: New
// chat keeps the agent's own (unset) effort, and reopening the conversation
// shows its pinned level again.
func TestShellChatModelPickerReasoningEffortTopicPin(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "deepseek", "deepseek-v4-pro", ""))
		s.SetTopics("agt-1", sessiontest.Topic{
			Id: "t-1", Title: strptr("First chat"),
			Model: strptr("claude-fable-5"), Provider: strptr("anthropic"),
		})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the topic's messages", func() bool {
		btn, ok := f.tt.AccessByRole(ui.RoleButton, "Model")
		return ok && !btn.Disabled && f.tt.HasText("Saved answer")
	})
	if got := modelButtonLabel(t, f.tt); got != "Claude Fable 5" {
		t.Fatalf("topic chip label = %q, want Claude Fable 5", got)
	}
	// Claude Fable 5's levels: low, medium, high, xhigh, max — default high.
	openModelPicker(t, f.tt)
	slider := pickerSlider(t, f.tt)
	if slider.Max != 4 || slider.Now != 2 {
		t.Fatalf("topic effort slider = max %v now %v, want max 4 now 2", slider.Max, slider.Now)
	}
	slideReasoningEffort(t, f.tt, ui.KeyEnd)
	if got := rowNames(modelRows(f.tt)); !slices.Contains(got, "Claude Fable 5 Max Anthropic") {
		t.Errorf("topic current row missing its secondary text Max: %q", got)
	}
	// One stop left of Max is xhigh, LobeHub's "Extra high".
	f.tt.Key(0, ui.KeyLeft)
	f.tt.Frame()
	if got := rowNames(modelRows(f.tt)); !slices.Contains(got, "Claude Fable 5 Extra high Anthropic") {
		t.Errorf("topic current row missing its secondary text Extra high: %q", got)
	}
	if !f.tt.HasExactText("Extra high") {
		t.Errorf("level label Extra high missing; texts %q", f.tt.Texts())
	}
	f.tt.Key(0, ui.KeyRight)
	f.tt.Frame()
	if got := rowNames(modelRows(f.tt)); !slices.Contains(got, "Claude Fable 5 Max Anthropic") {
		t.Errorf("topic current row after stepping back to Max = %q", got)
	}
	f.tt.Key(0, ui.KeyEscape)
	if got := modelButtonLabel(t, f.tt); got != "Claude Fable 5 Max" {
		t.Errorf("topic chip label after choosing Max = %q, want Claude Fable 5 Max", got)
	}

	// New chat is the agent's scope: the topic's pin does not apply there.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	modelButton(t, f.tt)
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro" {
		t.Errorf("new chat chip label = %q, want DeepSeek V4 Pro (no effort chosen)", got)
	}
	openModelPicker(t, f.tt)
	if got := pickerSlider(t, f.tt).Now; got != 2 {
		t.Errorf("new chat effort slider = %v, want the model default 2", got)
	}
	f.tt.Key(0, ui.KeyEscape)

	// Reopening the conversation shows its pinned effort again.
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat again: %v", err)
	}
	eventually(t, f.tt, "the reopened conversation's effort", func() bool {
		return f.tt.HasText("Saved answer") && modelButtonLabel(t, f.tt) == "Claude Fable 5 Max"
	})
	openModelPicker(t, f.tt)
	if got := pickerSlider(t, f.tt).Now; got != 4 {
		t.Errorf("reopened topic effort slider = %v, want 4 (the pin)", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelPickerNoReasoningEffortControl checks the picker shows
// no ReasoningEffortBar for a model whose catalog card has no
// settings.reasoningEffort control.
func TestShellChatModelPickerNoReasoningEffortControl(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "cometapi", "chatgpt-4o-latest", ""))
	})
	openChat(t, f, "Researcher")
	openModelPicker(t, f.tt)
	if f.tt.HasExactText("Reasoning effort") {
		t.Errorf("Reasoning effort bar shown for a model without an effort control; texts %q", f.tt.Texts())
	}
	if _, ok := f.tt.AccessByRole(ui.RoleSlider, "Reasoning effort"); ok {
		t.Errorf("Reasoning effort slider shown for a model without an effort control")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
