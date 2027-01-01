package shell

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/chat"
	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/session/sessiontest"
)

// modelButton returns the composer's Model chip: the button named "Model",
// present in a new chat and in a selected saved conversation.
func modelButton(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	btn, ok := tt.AccessByRole(ui.RoleButton, "Model")
	if !ok {
		t.Fatalf("Model button missing; texts %q", tt.Texts())
	}
	return btn
}

// modelButtonLabel returns the visible label of the composer's Model chip:
// the text the button shows after its "Model" label.
func modelButtonLabel(t *testing.T, tt *ui.Tester) string {
	t.Helper()
	texts := tt.Texts()
	for i, text := range texts {
		if text == "Model" && i+1 < len(texts) {
			return texts[i+1]
		}
	}
	t.Fatalf("Model button label missing; texts %q", texts)
	return ""
}

// TestShellChatModelChipIsInComposerNotHeader checks the model control is the
// composer's chip, in its action row directly before Send, and that the chat
// header has no Model control.
func TestShellChatModelChipIsInComposerNotHeader(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	openChat(t, f, "Researcher")
	btn := modelButton(t, f.tt)

	// The header no longer carries a Model control: the one button named
	// Model is the composer chip, below the header row of the title.
	heading := headingBounds(t, f.tt, "Researcher")
	if btn.Bounds.Center().Y <= heading.Y+heading.H {
		t.Errorf("Model control at %v sits in the header row of the heading %v; want the composer chip", btn.Bounds, heading)
	}
	count := 0
	for _, a := range f.tt.AccessAll() {
		if a.Role == ui.RoleButton && a.Name == "Model" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("Model buttons = %d, want 1 (the composer chip only)", count)
	}

	// The chip sits in the composer action row, directly before Send: on
	// Send's row, to its left, under the Message field and message list.
	send, ok := f.tt.AccessByRole(ui.RoleButton, "Send")
	if !ok {
		t.Fatalf("Send button missing; texts %q", f.tt.Texts())
	}
	if dy := btn.Bounds.Center().Y - send.Bounds.Center().Y; dy < -4 || dy > 4 {
		t.Errorf("Model chip center y=%.1f is not on Send's row center y=%.1f", btn.Bounds.Center().Y, send.Bounds.Center().Y)
	}
	if gap := send.Bounds.X - (btn.Bounds.X + btn.Bounds.W); gap < -0.5 || gap > 16 {
		t.Errorf("Model chip right edge to Send left edge gap = %.1f, want the chip directly before Send", gap)
	}
	if msg, ok := f.tt.AccessByRole(ui.RoleTextField, "Message"); !ok || btn.Bounds.Y < msg.Bounds.Y+msg.Bounds.H {
		t.Errorf("Model chip at y=%.1f is not under the Message field ending at y=%.1f (present %v)", btn.Bounds.Y, msg.Bounds.Y+msg.Bounds.H, ok)
	}
	if list, ok := f.tt.AccessByRole(ui.RoleList, "Messages"); ok && btn.Bounds.Y < list.Bounds.Y+list.Bounds.H {
		t.Errorf("Model chip at y=%.1f is not under the message list ending at y=%.1f", btn.Bounds.Y, list.Bounds.Y+list.Bounds.H)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// modelRows returns the accessible info of the model picker's rows in order:
// the list items of the Models list.
func modelRows(tt *ui.Tester) []ui.AccessInfo {
	list, ok := tt.AccessByRole(ui.RoleList, "Models")
	if !ok {
		return nil
	}
	var rows []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleListItem && a.ParentID == list.ID {
			rows = append(rows, a)
		}
	}
	return rows
}

// rowNames returns the accessible names of rows, e.g. "Claude Fable 5
// Anthropic".
func rowNames(rows []ui.AccessInfo) []string {
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.Name
	}
	return names
}

// openModelPicker clicks the composer's Model chip and checks the picker
// popup opened with its focused search field.
func openModelPicker(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("Model"); err != nil {
		t.Fatalf("click Model: %v", err)
	}
	search, ok := tt.AccessByRole(ui.RoleTextField, "Search models")
	if !ok {
		t.Fatalf("Search models field missing after opening the picker; texts %q", tt.Texts())
	}
	if !search.Focused {
		t.Errorf("Search models field is not focused on open: %+v", search)
	}
}

// pickModel opens the picker, types query into its focused search field and
// clicks the row showing name.
func pickModel(t *testing.T, tt *ui.Tester, query, name string) {
	t.Helper()
	openModelPicker(t, tt)
	tt.Type(query)
	if err := tt.Click(name); err != nil {
		t.Fatalf("click model row %q: %v", name, err)
	}
}

// TestShellChatModelControlLabelStates checks the composer's Model chip in
// each label state: the agent's model shown by its catalog DisplayName, its
// Model ID when the catalog has no card for it, and "No model configured"
// as the chip's label when the agent has none.
func TestShellChatModelControlLabelStates(t *testing.T) {
	tests := []struct {
		name      string
		agent     sessiontest.Agent
		wantLabel string
	}{
		{
			name:      "agent model uses the catalog display name",
			agent:     chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""),
			wantLabel: "GPT-4o",
		},
		{
			name:      "model outside the catalog falls back to its id",
			agent:     chatAgent("agt-1", "Researcher", "openai", "my-local-model", ""),
			wantLabel: "my-local-model",
		},
		{
			name:      "no model configured",
			agent:     chatAgent("agt-1", "Researcher", "", "", ""),
			wantLabel: "No model configured",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newSessionFixture(t, func(s *sessiontest.Server) {
				s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
				s.SetAgents(tc.agent)
			})
			openChat(t, f, "Researcher")
			btn := modelButton(t, f.tt)
			if btn.Disabled {
				t.Errorf("Model chip disabled in a new chat with no reply streaming: %+v", btn)
			}
			if got := modelButtonLabel(t, f.tt); got != tc.wantLabel {
				t.Errorf("Model chip label = %q, want %q; texts %q", got, tc.wantLabel, f.tt.Texts())
			}
			if tc.wantLabel == "No model configured" {
				// The existing text is the chip's label: it shows inside
				// the Model button.
				box, ok := f.tt.Find("No model configured")
				if !ok {
					t.Fatalf("No model configured not shown; texts %q", f.tt.Texts())
				}
				if box.Center().X < btn.Bounds.X || box.Center().X > btn.Bounds.X+btn.Bounds.W ||
					box.Center().Y < btn.Bounds.Y || box.Center().Y > btn.Bounds.Y+btn.Bounds.H {
					t.Errorf("No model configured at %v is not inside the Model control %v", box, btn.Bounds)
				}
			} else if f.tt.HasExactText("No model configured") {
				t.Errorf("No model configured shown for an agent with a model; texts %q", f.tt.Texts())
			}
			if u := f.tt.Untracked(); len(u) > 0 {
				t.Errorf("signals read once, outside any binding, at %v", u)
			}
		})
	}
}

// TestShellChatModelPickerOpensWithFocusedSearch checks that clicking the
// Model control opens the picker popup with the search field focused, that
// the picker's anchor toggles it, and that Escape closes it.
func TestShellChatModelPickerOpensWithFocusedSearch(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	openChat(t, f, "Researcher")
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models"); ok {
		t.Fatalf("Search models shown before the Model control is clicked; texts %q", f.tt.Texts())
	}

	if err := f.tt.Click("Model"); err != nil {
		t.Fatalf("click Model: %v", err)
	}
	search, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models")
	if !ok {
		t.Fatalf("Search models field missing after opening the picker; texts %q", f.tt.Texts())
	}
	if !search.Focused {
		t.Errorf("Search models field is not focused on open: %+v", search)
	}
	if !f.tt.Focused("Search models") {
		t.Errorf("Search models does not hold the keyboard focus; texts %q", f.tt.Texts())
	}
	if len(modelRows(f.tt)) == 0 {
		t.Errorf("the picker lists no models; texts %q", f.tt.Texts())
	}

	// Escape closes the picker.
	f.tt.Key(0, ui.KeyEscape)
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models"); ok {
		t.Errorf("Search models still shown after Escape; texts %q", f.tt.Texts())
	}
	if len(modelRows(f.tt)) != 0 {
		t.Errorf("model rows still shown after Escape")
	}

	// The Model control toggles the picker closed again.
	openModelPicker(t, f.tt)
	if err := f.tt.Click("Model"); err != nil {
		t.Fatalf("click Model to close: %v", err)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models"); ok {
		t.Errorf("Search models still shown after clicking the anchor; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelPickerGroupsAndRail checks the picker's LobeHub panel:
// a provider icon rail on the left (the Favorites star, then every enabled
// provider that offers chat models), the current model's provider tab
// selected, and the list showing that provider's models grouped under its
// provider header (logo and name). Every row shows the model's name and its
// provider, and the current model's row is marked selected with a check.
func TestShellChatModelPickerGroupsAndRail(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "deepseek", "deepseek-v4-pro", ""))
	})
	openChat(t, f, "Researcher")
	openModelPicker(t, f.tt)

	// The rail lists the Favorites star then every enabled provider that
	// offers chat models, in provider name order.
	tabs := pickerTabs(t, f.tt)
	var tabNames []string
	selected := map[string]bool{}
	for _, tab := range tabs {
		tabNames = append(tabNames, tab.Name)
		selected[tab.Name] = tab.Selected
	}
	wantTabs := []string{"Favorites", "Anthropic", "CometAPI", "DeepSeek", "Google", "LobeBase", "OpenAI"}
	if !slices.Equal(tabNames, wantTabs) {
		t.Errorf("rail tabs = %q, want %q", tabNames, wantTabs)
	}
	// The picker opens on the current model's provider: DeepSeek selected.
	if !selected["DeepSeek"] {
		t.Errorf("rail tab DeepSeek not selected on open: %v", selected)
	}
	for _, name := range tabNames {
		if name != "DeepSeek" && selected[name] {
			t.Errorf("rail tab %q selected while the current model is DeepSeek's", name)
		}
	}

	// The list shows DeepSeek's 4 enabled chat models under the DeepSeek
	// provider header, each row showing the model's name and its provider.
	rows := modelRows(f.tt)
	wantRows := []string{
		"DeepSeek V4 Flash DeepSeek",
		"DeepSeek V4 Flash Vision Exp DeepSeek",
		"DeepSeek V4 Pro High DeepSeek",
		"DeepSeek V4.1 Flash DeepSeek",
	}
	if names := rowNames(rows); !slices.Equal(names, wantRows) {
		t.Fatalf("model rows on the DeepSeek tab = %q, want %q", names, wantRows)
	}
	// The DeepSeek provider header sits above the first row.
	list := pickerList(t, f.tt)
	headerY := float32(0)
	foundHeader := false
	for _, a := range f.tt.AccessAll() {
		if a.Role == ui.RoleText && a.ParentID == list.ID && a.Name == "DeepSeek" {
			headerY, foundHeader = a.Bounds.Y, true
		}
	}
	if !foundHeader {
		t.Fatalf("provider header DeepSeek missing from the list; texts %q", f.tt.Texts())
	}
	if rows[0].Bounds.Y < headerY {
		t.Errorf("first row at y=%.1f is above the DeepSeek header at y=%.1f", rows[0].Bounds.Y, headerY)
	}

	// The current model's row is the only one marked selected (it carries
	// the check mark).
	var activeRow ui.AccessInfo
	for _, row := range rows {
		if row.Selected {
			if activeRow.Name != "" {
				t.Errorf("more than one model row selected: %q and %q", activeRow.Name, row.Name)
			}
			activeRow = row
		}
	}
	if activeRow.Name != "DeepSeek V4 Pro High DeepSeek" {
		t.Errorf("selected row = %q, want DeepSeek V4 Pro High DeepSeek (its default effort shown)", activeRow.Name)
	}

	// Switching the rail to Anthropic shows Anthropic's 12 models under its
	// header, and none is selected (the current model is DeepSeek's).
	if err := f.tt.Click("Anthropic"); err != nil {
		t.Fatalf("click rail tab Anthropic: %v", err)
	}
	f.tt.Frame()
	rows = modelRows(f.tt)
	if len(rows) != 12 {
		t.Fatalf("model rows on the Anthropic tab = %d, want 12: %q", len(rows), rowNames(rows))
	}
	for _, name := range rowNames(rows) {
		if !strings.HasSuffix(name, " Anthropic") {
			t.Errorf("row %q on the Anthropic tab does not show its provider", name)
		}
	}
	for _, row := range rows {
		if row.Selected {
			t.Errorf("row %q selected on the Anthropic tab; the current model is DeepSeek V4 Pro", row.Name)
		}
	}
	// The rail marks Anthropic selected now, and DeepSeek no longer.
	selected = map[string]bool{}
	for _, tab := range pickerTabs(t, f.tt) {
		selected[tab.Name] = tab.Selected
	}
	if !selected["Anthropic"] || selected["DeepSeek"] {
		t.Errorf("rail selection after picking Anthropic = %v, want Anthropic only", selected)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models"); !ok {
		t.Errorf("search field missing after switching the rail tab; texts %q", f.tt.Texts())
	}

	// The Favorites tab shows LobeHub's favorites empty state.
	if err := f.tt.Click("Favorites"); err != nil {
		t.Fatalf("click rail tab Favorites: %v", err)
	}
	f.tt.Frame()
	if len(modelRows(f.tt)) != 0 {
		t.Errorf("model rows on the Favorites tab = %d, want none", len(modelRows(f.tt)))
	}
	if !f.tt.HasExactText("No favorites yet. Click the star next to a model to add it here.") {
		t.Errorf("favorites empty state missing; texts %q", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelPickerSearchFiltersModels checks the picker's search:
// case-insensitively over the model's display name, the model's id and the
// provider's name, listing only the enabled chat models of enabled
// providers.
func TestShellChatModelPickerSearchFiltersModels(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
	})
	openChat(t, f, "Researcher")
	openModelPicker(t, f.tt)

	// By display name.
	replaceFieldText(f.tt, "gemini")
	names := rowNames(modelRows(f.tt))
	if len(names) != 24 {
		t.Errorf("rows for display name gemini = %d, want 24: %q", len(names), names)
	}
	if !slices.Contains(names, "Gemini 4 Argon Google") || !slices.Contains(names, "Gemini 2.5 Pro CometAPI") {
		t.Errorf("gemini rows %q missing an expected model", names)
	}
	if slices.Contains(names, "Claude Fable 5 Anthropic") {
		t.Errorf("Claude Fable 5 listed for gemini: %q", names)
	}

	// By model id: only the model whose id is deepseek-v4-pro matches.
	replaceFieldText(f.tt, "deepseek-v4-pro")
	names = rowNames(modelRows(f.tt))
	if !slices.Equal(names, []string{"DeepSeek V4 Pro DeepSeek"}) {
		t.Errorf("rows for model id deepseek-v4-pro = %q, want [DeepSeek V4 Pro DeepSeek]", names)
	}

	// By provider name, case-insensitively: every enabled chat model of
	// Anthropic and nothing else.
	replaceFieldText(f.tt, "AnThRoPiC")
	names = rowNames(modelRows(f.tt))
	if len(names) != 12 {
		t.Errorf("rows for provider AnThRoPiC = %d, want 12: %q", len(names), names)
	}
	for _, name := range names {
		if !strings.HasSuffix(name, " Anthropic") {
			t.Errorf("row %q listed for provider AnThRoPiC is not an Anthropic model", name)
		}
	}
	for _, name := range names {
		if name == "ChatGPT-4o CometAPI" {
			t.Errorf("CometAPI row listed for provider AnThRoPiC: %q", names)
		}
	}

	// A disabled model of an enabled provider is not offered: openai's
	// gpt-4o card is disabled in the catalog, so only CometAPI's models
	// match gpt-4o.
	replaceFieldText(f.tt, "gpt-4o")
	names = rowNames(modelRows(f.tt))
	if !slices.Equal(names, []string{"ChatGPT-4o CometAPI", "GPT-4o Mini CometAPI"}) {
		t.Errorf("rows for gpt-4o = %q, want the two CometAPI models only", names)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelPickUpdatesLabelAndNextSend checks that picking a row
// sets the agent's override: the picker closes, the header shows the picked
// model's name, and the next send and regenerate go to the override's
// provider path with the override's model and provider in the body.
func TestShellChatModelPickUpdatesLabelAndNextSend(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("First reply")
	})
	openChat(t, f, "Researcher")
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Fatalf("header model label before picking = %q, want GPT-4o", got)
	}

	// Pick DeepSeek V4 Pro (provider deepseek) — another provider's path.
	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models"); ok {
		t.Errorf("Search models still shown after picking a row; texts %q", f.tt.Texts())
	}
	if len(modelRows(f.tt)) != 0 {
		t.Errorf("model rows still shown after picking a row")
	}
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("header model label after picking = %q, want DeepSeek V4 Pro; texts %q", got, f.tt.Texts())
	}
	if f.tt.HasExactText("GPT-4o") {
		t.Errorf("old model label GPT-4o still shown after picking; texts %q", f.tt.Texts())
	}

	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the reply from the picked model", func() bool {
		return len(f.stub.ChatRequests()) == 1 && len(f.sh.chatMessages.Peek()) == 2 &&
			!f.sh.chatStreaming.Peek() && f.tt.HasText("First reply")
	})
	calls := f.stub.ChatRequests()
	if calls[0].Path != "/webapi/chat/deepseek" {
		t.Errorf("chat path = %q, want /webapi/chat/deepseek (the override's provider)", calls[0].Path)
	}
	body := sentBodies(t, f.stub)[0]
	if body.Model != "deepseek-v4-pro" || body.Provider != "deepseek" {
		t.Errorf("model/provider = %q/%q, want deepseek-v4-pro/deepseek", body.Model, body.Provider)
	}
	wantMessages := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Hello"},
	}
	if !slices.Equal(body.Messages, wantMessages) {
		t.Errorf("messages = %+v, want %+v (the agent's SystemRole kept)", body.Messages, wantMessages)
	}

	// Regenerate goes through the override too.
	f.stub.SetChatChunks("Second reply")
	if err := f.tt.Click("Regenerate"); err != nil {
		t.Fatalf("click Regenerate: %v", err)
	}
	eventually(t, f.tt, "the regenerated reply", func() bool {
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Second reply")
	})
	calls = f.stub.ChatRequests()
	if calls[1].Path != "/webapi/chat/deepseek" {
		t.Errorf("regenerate path = %q, want /webapi/chat/deepseek (the override's provider)", calls[1].Path)
	}
	bodies := sentBodies(t, f.stub)
	if bodies[1].Model != "deepseek-v4-pro" || bodies[1].Provider != "deepseek" {
		t.Errorf("regenerate model/provider = %q/%q, want deepseek-v4-pro/deepseek", bodies[1].Model, bodies[1].Provider)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelOverrideUsedByRetry checks that Retry re-sends the
// failed attempt through the override's provider path and model.
func TestShellChatModelOverrideUsedByRetry(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
	})
	openChat(t, f, "Researcher")
	pickModel(t, f.tt, "claude-fable-5", "Claude Fable 5")
	if got := modelButtonLabel(t, f.tt); got != "Claude Fable 5 High" {
		t.Fatalf("header model label after picking = %q, want Claude Fable 5 High", got)
	}

	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the error line", func() bool {
		return f.tt.HasText("ProviderBizError") && f.tt.HasText("the provider is down")
	})

	f.stub.FailChat(0, "")
	f.stub.SetChatChunks("Recovered reply")
	if err := f.tt.Click("Retry"); err != nil {
		t.Fatalf("click Retry: %v", err)
	}
	eventually(t, f.tt, "the recovered reply", func() bool {
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Recovered reply")
	})
	calls := f.stub.ChatRequests()
	if calls[0].Path != "/webapi/chat/anthropic" || calls[1].Path != "/webapi/chat/anthropic" {
		t.Errorf("chat paths = %q then %q, want /webapi/chat/anthropic for both", calls[0].Path, calls[1].Path)
	}
	bodies := sentBodies(t, f.stub)
	for i, body := range bodies {
		if body.Model != "claude-fable-5" || body.Provider != "anthropic" {
			t.Errorf("request %d model/provider = %q/%q, want claude-fable-5/anthropic", i, body.Model, body.Provider)
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatNoModelAgentPicksModelThenSends checks an agent with no
// Provider or Model: the Model control shows "No model configured" and Send
// stays disabled; picking a model clears that state, updates the header,
// enables Send and sends through the picked provider and model.
func TestShellChatNoModelAgentPicksModelThenSends(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "", "", "You are helpful."))
		s.SetChatChunks("Picked reply")
	})
	openChat(t, f, "Researcher")
	if got := modelButtonLabel(t, f.tt); got != "No model configured" {
		t.Fatalf("header model label = %q, want No model configured", got)
	}
	if !f.tt.HasExactText("No model configured") {
		t.Errorf("No model configured missing; texts %q", f.tt.Texts())
	}
	if err := f.tt.Click("Message"); err != nil {
		t.Fatalf("focus Message: %v", err)
	}
	f.tt.Type("Hello")
	if send, ok := f.tt.AccessByRole(ui.RoleButton, "Send"); !ok || !send.Disabled {
		t.Errorf("Send with text and no model configured = %+v (present %v), want disabled", send, ok)
	}

	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	if f.tt.HasExactText("No model configured") {
		t.Errorf("No model configured still shown after picking a model; texts %q", f.tt.Texts())
	}
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("header model label after picking = %q, want DeepSeek V4 Pro High", got)
	}
	send, ok := f.tt.AccessByRole(ui.RoleButton, "Send")
	if !ok {
		t.Fatalf("Send button missing after picking a model; texts %q", f.tt.Texts())
	}
	if send.Disabled {
		t.Errorf("Send disabled after picking a model with text typed: %+v", send)
	}
	if err := f.tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	eventually(t, f.tt, "the reply from the picked model", func() bool {
		return len(f.stub.ChatRequests()) == 1 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Picked reply")
	})
	calls := f.stub.ChatRequests()
	if calls[0].Path != "/webapi/chat/deepseek" {
		t.Errorf("chat path = %q, want /webapi/chat/deepseek", calls[0].Path)
	}
	body := sentBodies(t, f.stub)[0]
	if body.Model != "deepseek-v4-pro" || body.Provider != "deepseek" {
		t.Errorf("model/provider = %q/%q, want deepseek-v4-pro/deepseek", body.Model, body.Provider)
	}
	wantMessages := []chat.Message{
		{Role: chat.RoleSystem, Content: "You are helpful."},
		{Role: chat.RoleUser, Content: "Hello"},
	}
	if !slices.Equal(body.Messages, wantMessages) {
		t.Errorf("messages = %+v, want %+v (the agent's SystemRole kept)", body.Messages, wantMessages)
	}
	// The agent can now regenerate too: the picked model makes it
	// configured.
	eventually(t, f.tt, "the Regenerate button", func() bool {
		regen, ok := f.tt.AccessByRole(ui.RoleButton, "Regenerate")
		return ok && !regen.Disabled
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelOverridesPerAgent checks that each agent keeps its own
// override: picking a model for one agent leaves the other agent's header and
// sends on its own model, and going back to the first agent still shows and
// sends its own pick.
func TestShellChatModelOverridesPerAgent(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(
			chatAgent("agt-a", "Researcher", "openai", "gpt-4o", ""),
			chatAgent("agt-b", "Writer", "openai", "gpt-4o", ""),
		)
		s.SetChatChunks("ok")
	})
	openChat(t, f, "Researcher")
	pickModel(t, f.tt, "claude-fable-5", "Claude Fable 5")
	if got := modelButtonLabel(t, f.tt); got != "Claude Fable 5 High" {
		t.Fatalf("Researcher model label after picking = %q, want Claude Fable 5 High", got)
	}

	// Back to the agents list and open the other agent: it starts on its
	// own model, not Researcher's override.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents list", func() bool { return f.tt.HasExactText("Writer") })
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("click Writer: %v", err)
	}
	f.tt.Frame()
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Errorf("Writer model label = %q, want its own GPT-4o", got)
	}
	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("Writer model label after picking = %q, want DeepSeek V4 Pro High", got)
	}

	// Writer's send goes to its own override.
	sendChatMessage(t, f, "from writer")
	eventually(t, f.tt, "Writer's reply", func() bool {
		return len(f.stub.ChatRequests()) == 1 && !f.sh.chatStreaming.Peek()
	})
	calls := f.stub.ChatRequests()
	if calls[0].Path != "/webapi/chat/deepseek" {
		t.Errorf("Writer chat path = %q, want /webapi/chat/deepseek", calls[0].Path)
	}
	if body := sentBodies(t, f.stub)[0]; body.Model != "deepseek-v4-pro" || body.Provider != "deepseek" {
		t.Errorf("Writer model/provider = %q/%q, want deepseek-v4-pro/deepseek", body.Model, body.Provider)
	}

	// Researcher still has its own override.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents again: %v", err)
	}
	eventually(t, f.tt, "the agents list again", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	f.tt.Frame()
	if got := modelButtonLabel(t, f.tt); got != "Claude Fable 5 High" {
		t.Errorf("Researcher model label = %q, want its own Claude Fable 5", got)
	}
	sendChatMessage(t, f, "from researcher")
	eventually(t, f.tt, "Researcher's reply", func() bool {
		return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek()
	})
	calls = f.stub.ChatRequests()
	if calls[1].Path != "/webapi/chat/anthropic" {
		t.Errorf("Researcher chat path = %q, want /webapi/chat/anthropic", calls[1].Path)
	}
	if body := sentBodies(t, f.stub)[1]; body.Model != "claude-fable-5" || body.Provider != "anthropic" {
		t.Errorf("Researcher model/provider = %q/%q, want claude-fable-5/anthropic", body.Model, body.Provider)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelOverridesClearedOnSignOut checks that signing out drops
// every agent's override: after signing in again the agent's header shows
// its own model and the next send uses the agent's defaults.
func TestShellChatModelOverridesClearedOnSignOut(t *testing.T) {
	f := newSignInFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", "You are helpful."))
		s.SetChatChunks("reply text")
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
	eventually(t, f.tt, "the agent after sign-in", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher: %v", err)
	}
	f.tt.Frame()
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Fatalf("model label before picking = %q, want GPT-4o", got)
	}
	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Fatalf("model label after picking = %q, want DeepSeek V4 Pro High", got)
	}

	// Sign out clears the override.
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
	eventually(t, f.tt, "the agent again", func() bool { return f.tt.HasExactText("Researcher") })
	if err := f.tt.Click("Researcher"); err != nil {
		t.Fatalf("click Researcher again: %v", err)
	}
	f.tt.Frame()
	if got := modelButtonLabel(t, f.tt); got != "GPT-4o" {
		t.Errorf("model label after signing in again = %q, want GPT-4o (the override cleared)", got)
	}
	if f.tt.HasExactText("DeepSeek V4 Pro High") {
		t.Errorf("DeepSeek V4 Pro still shown after signing in again; texts %q", f.tt.Texts())
	}

	// The next send uses the agent's defaults again.
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the reply", func() bool {
		return len(f.stub.ChatRequests()) == 1 && !f.sh.chatStreaming.Peek() && f.tt.HasText("reply text")
	})
	calls := f.stub.ChatRequests()
	if calls[0].Path != "/webapi/chat/openai" {
		t.Errorf("chat path = %q, want /webapi/chat/openai (the agent default)", calls[0].Path)
	}
	if body := sentBodies(t, f.stub)[0]; body.Model != "gpt-4o" || body.Provider != "openai" {
		t.Errorf("model/provider = %q/%q, want gpt-4o/openai (the agent default)", body.Model, body.Provider)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelControlDisabledWhileStreaming checks that the Model
// control is disabled while a reply streams, cannot open the picker, and is
// enabled again once the reply finishes.
func TestShellChatModelControlDisabledWhileStreaming(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetChatChunks("streamed")
		s.HoldChat()
	})
	openChat(t, f, "Researcher")
	if btn := modelButton(t, f.tt); btn.Disabled {
		t.Fatalf("Model control disabled before sending: %+v", btn)
	}
	sendChatMessage(t, f, "Hello")
	eventually(t, f.tt, "the reply mid-stream", func() bool {
		return f.sh.chatStreaming.Peek() && len(f.stub.ChatRequests()) == 1
	})
	btn := modelButton(t, f.tt)
	if !btn.Disabled {
		t.Errorf("Model control while streaming = %+v, want disabled", btn)
	}
	// While streaming Stop takes Send's place right after the chip.
	stop, ok := f.tt.AccessByRole(ui.RoleButton, "Stop")
	if !ok {
		t.Fatalf("Stop button missing while streaming; texts %q", f.tt.Texts())
	}
	if dy := btn.Bounds.Center().Y - stop.Bounds.Center().Y; dy < -4 || dy > 4 {
		t.Errorf("Model chip center y=%.1f is not on Stop's row center y=%.1f", btn.Bounds.Center().Y, stop.Bounds.Center().Y)
	}
	if gap := stop.Bounds.X - (btn.Bounds.X + btn.Bounds.W); gap < -0.5 || gap > 16 {
		t.Errorf("Model chip right edge to Stop left edge gap = %.1f, want the chip directly before Stop", gap)
	}
	if err := f.tt.Click("Model"); err == nil {
		f.tt.Frame()
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models"); ok {
		t.Errorf("the picker opened while the Model control was disabled; texts %q", f.tt.Texts())
	}

	f.stub.ReleaseChat()
	eventually(t, f.tt, "the reply to finish", func() bool {
		return !f.sh.chatStreaming.Peek() && f.tt.HasText("streamed")
	})
	if btn := modelButton(t, f.tt); btn.Disabled {
		t.Errorf("Model control after the reply finished = %+v, want enabled", btn)
	}
	openModelPicker(t, f.tt)
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelControlInSavedTopic checks that a selected saved
// conversation whose row pins no model falls back to the agent's picked
// override, that a pick there pins the model on the conversation
// (topic.updateTopicModel) instead of changing the agent's override, and
// that New chat still uses the override while reopening the conversation
// shows the pinned model again.
func TestShellChatModelControlInSavedTopic(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "openai", "gpt-4o", ""))
		s.SetTopics("agt-1", sessiontest.Topic{Id: "t-1", Title: strptr("First chat")})
		s.SetMessages("t-1", sessiontest.Message{Id: "m-1", Role: "assistant", Content: strptr("Saved answer")})
	})
	openChat(t, f, "Researcher")
	eventually(t, f.tt, "the conversations", func() bool { return f.tt.HasExactText("First chat") })
	modelButton(t, f.tt)
	pickModel(t, f.tt, "deepseek-v4-pro", "DeepSeek V4 Pro")

	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat: %v", err)
	}
	eventually(t, f.tt, "the topic's messages and enabled Model control", func() bool {
		btn, ok := f.tt.AccessByRole(ui.RoleButton, "Model")
		return ok && !btn.Disabled && f.tt.HasText("Saved answer")
	})
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("model label in the saved conversation = %q, want DeepSeek V4 Pro (the agent's override kept)", got)
	}
	if _, ok := f.tt.AccessByRole(ui.RoleTextField, "Search models"); ok {
		t.Errorf("model picker shown before clicking Model; texts %q", f.tt.Texts())
	}

	// The picker opens in the saved conversation and pins the picked model
	// on it with topic.updateTopicModel.
	pickModel(t, f.tt, "claude-fable-5", "Claude Fable 5")
	eventually(t, f.tt, "the picked model in the saved conversation", func() bool {
		btn, ok := f.tt.AccessByRole(ui.RoleButton, "Model")
		return ok && !btn.Disabled && modelButtonLabel(t, f.tt) == "Claude Fable 5 High"
	})
	reqs := trpcRequestsFor(f.stub, "topic.updateTopicModel")
	if len(reqs) != 1 {
		t.Fatalf("topic.updateTopicModel requests = %d, want 1", len(reqs))
	}
	if input := trpcInput(t, reqs[0].Input); input["id"] != "t-1" ||
		input["model"] != "claude-fable-5" || input["provider"] != "anthropic" {
		t.Errorf("topic.updateTopicModel input = %v, want t-1 pinned to claude-fable-5/anthropic", input)
	}

	// New chat keeps the agent's override: the conversation's pinned model
	// applies to that conversation only.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	modelButton(t, f.tt)
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("model label after New chat = %q, want DeepSeek V4 Pro (the agent's override kept)", got)
	}

	// Reopening the conversation shows its pinned model again.
	if err := f.tt.Click("First chat"); err != nil {
		t.Fatalf("click First chat again: %v", err)
	}
	eventually(t, f.tt, "the reopened conversation's pinned model", func() bool {
		return f.tt.HasText("Saved answer") && modelButtonLabel(t, f.tt) == "Claude Fable 5 High"
	})
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
