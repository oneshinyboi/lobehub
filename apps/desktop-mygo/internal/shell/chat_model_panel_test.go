package shell

import (
	"encoding/json"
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

// focusReasoningSlider clicks the open picker's reasoning-effort slider on
// its knob, giving it the keyboard focus without moving it out of its level
// (the knob's value spans the box from 10 DIPs in to 10 DIPs from its end).
func focusReasoningSlider(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	slider := pickerSlider(t, tt)
	b := slider.Bounds
	const knobHalf = 10
	frac := float32(0)
	if slider.Max > slider.Min {
		frac = float32((slider.Now - slider.Min) / (slider.Max - slider.Min))
	}
	x := b.X + knobHalf + (b.W-2*knobHalf)*frac
	tt.ClickAt(ui.Point{X: x, Y: b.Center().Y})
	tt.Frame()
	return pickerSlider(t, tt)
}

// slideReasoningEffort moves the open picker's reasoning-effort slider with
// the keyboard: focusing it keeps its level, then key moves it (KeyEnd for
// the last level, KeyHome for the first, KeyLeft and KeyRight a step).
func slideReasoningEffort(t *testing.T, tt *ui.Tester, key ui.Key) {
	t.Helper()
	focusReasoningSlider(t, tt)
	tt.Key(0, key)
	tt.Frame()
}

// agentChatEffort returns the reasoning effort saved on the stub's agent
// chatConfig, "" when none is saved.
func agentChatEffort(stub *sessiontest.Server, agentId string) string {
	for _, a := range stub.Agents() {
		if a.Id != agentId {
			continue
		}
		level, _ := a.ChatConfig["reasoningEffort"].(string)
		return level
	}
	return ""
}

// waitAgentReasoningEffort waits until the stub has stored level as the
// agent's chatConfig.reasoningEffort through agent.updateAgentConfig.
func waitAgentReasoningEffort(t *testing.T, f *sessionFixture, agentId, level string) {
	t.Helper()
	eventually(t, f.tt, "the agent's reasoning effort to be saved", func() bool {
		return agentChatEffort(f.stub, agentId) == level
	})
}

// topicReasoningEffort returns the reasoning effort pin saved on the stub's
// conversation topicId, "" when none is saved.
func topicReasoningEffort(stub *sessiontest.Server, agentId, topicId string) string {
	for _, topic := range stub.Topics(agentId) {
		if topic.Id == topicId {
			return topic.ReasoningEffort
		}
	}
	return ""
}

// waitTopicReasoningEffort waits until the stub has stored level as the
// conversation's reasoning-effort pin through topic.updateTopicMetadata.
func waitTopicReasoningEffort(t *testing.T, f *sessionFixture, topicId, level string) {
	t.Helper()
	eventually(t, f.tt, "the conversation's reasoning effort to be saved", func() bool {
		return topicReasoningEffort(f.stub, "agt-1", topicId) == level
	})
}

// rawChatBody decodes chat request number i's body into its raw fields.
func rawChatBody(t *testing.T, stub *sessiontest.Server, i int) map[string]json.RawMessage {
	t.Helper()
	calls := stub.ChatRequests()
	if i >= len(calls) {
		t.Fatalf("chat requests = %d, want at least %d", len(calls), i+1)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(calls[i].Body, &body); err != nil {
		t.Fatalf("decode chat body %s: %v", calls[i].Body, err)
	}
	return body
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
// the picker and the resolved default effort: for a model with a
// reasoning-effort control, the composer chip and the current model row show
// the resolved level at once (the user's pick when offered, else the model
// card's default), and the bar shows the label "Reasoning effort", the
// level's name and a slider over the model's levels. Moving the slider
// records the chosen level — the secondary text and the chip follow — and
// saves it on the agent's chatConfig through agent.updateAgentConfig: on
// success the stub stores it and reopening the picker keeps it.
func TestShellChatModelPickerReasoningEffort(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "deepseek", "deepseek-v4-pro", ""))
	})
	openChat(t, f, "Researcher")
	// DeepSeek V4 Pro offers none, low, high, max with no declared default:
	// the middle level high is resolved, and LobeHub's trigger shows it at
	// once on the composer chip.
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Fatalf("model chip label before choosing effort = %q, want DeepSeek V4 Pro High", got)
	}
	openModelPicker(t, f.tt)

	// The bar: its label, the model's default level and the slider over its
	// 4 levels.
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
	// The current model row carries its effort as the secondary text.
	if got := rowNames(modelRows(f.tt)); !slices.Contains(got, "DeepSeek V4 Pro High DeepSeek") {
		t.Errorf("current row missing its default effort High as secondary text: %q", got)
	}

	// Pick Max (the last level): the secondary text on the current row and
	// the chip follow, and the pick is saved on the agent's chatConfig.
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
	waitAgentReasoningEffort(t, f, "agt-1", "max")

	// The first level is none, LobeHub's "Off": stepping Home shows it.
	f.tt.Key(0, ui.KeyHome)
	f.tt.Frame()
	if got := rowNames(modelRows(f.tt)); !slices.Contains(got, "DeepSeek V4 Pro Off DeepSeek") {
		t.Errorf("current row missing its reasoning-effort secondary text Off: %q", got)
	}
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro Off" {
		t.Errorf("model chip label after choosing Off = %q, want DeepSeek V4 Pro Off", got)
	}
	waitAgentReasoningEffort(t, f, "agt-1", "none")
	// Back to Max for the persistence checks.
	f.tt.Key(0, ui.KeyEnd)
	f.tt.Frame()
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro Max" {
		t.Errorf("model chip label after returning to Max = %q, want DeepSeek V4 Pro Max", got)
	}
	waitAgentReasoningEffort(t, f, "agt-1", "max")

	// Reopening the picker keeps the chosen level.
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

	// The saved agent config carries the pick on the server: the last
	// agent.updateAgentConfig request wrote the agent's chatConfig with the
	// chosen reasoningEffort.
	reqs := trpcRequestsFor(f.stub, "agent.updateAgentConfig")
	if len(reqs) == 0 {
		t.Fatalf("agent.updateAgentConfig requests = 0, want the effort saves")
	}
	last := reqs[len(reqs)-1]
	if last.Method != "POST" || last.Path != "/trpc/lambda/agent.updateAgentConfig" {
		t.Errorf("effort save request = %s %s, want POST /trpc/lambda/agent.updateAgentConfig", last.Method, last.Path)
	}
	if last.Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("effort save Authorization = %q, want Bearer %s", last.Authorization, sessiontest.AccessToken)
	}
	input := trpcInput(t, last.Input)
	value, _ := input["value"].(map[string]any)
	chatConfig, _ := value["chatConfig"].(map[string]any)
	if input["agentId"] != "agt-1" || chatConfig["reasoningEffort"] != "max" {
		t.Errorf("agent.updateAgentConfig input = %v, want {agentId: agt-1, value: {chatConfig: {reasoningEffort: max}}}", input)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelPickerReasoningEffortPerAgent checks the chosen effort
// is saved on the agent that chose it: another agent keeps its own default,
// and signing in again loads each agent's saved effort back from its
// chatConfig.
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
	waitAgentReasoningEffort(t, f, "agt-a", "max")

	// Writer has its own (unset) effort: the chip shows its model's default
	// level and its picker opens there, and nothing is saved for it.
	if err := f.tt.Click("Back to agents"); err != nil {
		t.Fatalf("click Back to agents: %v", err)
	}
	eventually(t, f.tt, "the agents list", func() bool { return f.tt.HasExactText("Writer") })
	if err := f.tt.Click("Writer"); err != nil {
		t.Fatalf("click Writer: %v", err)
	}
	f.tt.Frame()
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("Writer chip label = %q, want DeepSeek V4 Pro High (its model's default effort)", got)
	}
	openModelPicker(t, f.tt)
	if got := pickerSlider(t, f.tt).Now; got != 2 {
		t.Errorf("Writer effort slider = %v, want its default 2", got)
	}
	f.tt.Key(0, ui.KeyEscape)
	if got := agentChatEffort(f.stub, "agt-b"); got != "" {
		t.Errorf("Writer's saved chatConfig.reasoningEffort = %q, want none", got)
	}

	// Signing out clears the session's choices; signing in again loads the
	// saved effort back from the agent's chatConfig.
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
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro Max" {
		t.Errorf("Researcher chip label after signing in again = %q, want DeepSeek V4 Pro Max (loaded from the agent's chatConfig)", got)
	}
	openModelPicker(t, f.tt)
	if got := pickerSlider(t, f.tt).Now; got != 3 {
		t.Errorf("Researcher effort slider after signing in again = %v, want 3 (the saved max)", got)
	}
	f.tt.Key(0, ui.KeyEscape)
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelPickerReasoningEffortTopicPin checks a saved
// conversation's effort pin: a pin loaded from the conversation's metadata
// shows at once, changing the slider saves it through
// topic.updateTopicMetadata {id, metadata: {reasoningConfig:
// {reasoningEffort}}}, New chat keeps the agent's own effort (its model's
// default), and reopening the conversation shows its pinned level again.
func TestShellChatModelPickerReasoningEffortTopicPin(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "deepseek", "deepseek-v4-pro", ""))
		s.SetTopics("agt-1", sessiontest.Topic{
			Id: "t-1", Title: strptr("First chat"),
			Model: strptr("claude-fable-5"), Provider: strptr("anthropic"),
			ReasoningEffort: "max",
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
	// The pin saved on the conversation's metadata applies to its pinned
	// model at once.
	if got := modelButtonLabel(t, f.tt); got != "Claude Fable 5 Max" {
		t.Fatalf("topic chip label = %q, want Claude Fable 5 Max (the loaded pin)", got)
	}
	// Claude Fable 5's levels: low, medium, high, xhigh, max — the pin is max.
	openModelPicker(t, f.tt)
	slider := pickerSlider(t, f.tt)
	if slider.Max != 4 || slider.Now != 4 {
		t.Fatalf("topic effort slider = max %v now %v, want max 4 now 4", slider.Max, slider.Now)
	}
	// One stop left of Max is xhigh, LobeHub's "Extra high".
	focusReasoningSlider(t, f.tt)
	f.tt.Key(0, ui.KeyLeft)
	f.tt.Frame()
	if got := rowNames(modelRows(f.tt)); !slices.Contains(got, "Claude Fable 5 Extra high Anthropic") {
		t.Errorf("topic current row missing its secondary text Extra high: %q", got)
	}
	if !f.tt.HasExactText("Extra high") {
		t.Errorf("level label Extra high missing; texts %q", f.tt.Texts())
	}
	waitTopicReasoningEffort(t, f, "t-1", "xhigh")
	f.tt.Key(0, ui.KeyEscape)
	if got := modelButtonLabel(t, f.tt); got != "Claude Fable 5 Extra high" {
		t.Errorf("topic chip label after choosing Extra high = %q, want Claude Fable 5 Extra high", got)
	}
	// The pin was saved on the conversation through topic.updateTopicMetadata
	// {id, metadata: {reasoningConfig: {reasoningEffort}}}.
	reqs := trpcRequestsFor(f.stub, "topic.updateTopicMetadata")
	if len(reqs) != 1 {
		t.Fatalf("topic.updateTopicMetadata requests = %d, want 1", len(reqs))
	}
	if reqs[0].Method != "POST" || reqs[0].Path != "/trpc/lambda/topic.updateTopicMetadata" {
		t.Errorf("effort pin request = %s %s, want POST /trpc/lambda/topic.updateTopicMetadata", reqs[0].Method, reqs[0].Path)
	}
	if reqs[0].Authorization != "Bearer "+sessiontest.AccessToken {
		t.Errorf("effort pin Authorization = %q, want Bearer %s", reqs[0].Authorization, sessiontest.AccessToken)
	}
	input := trpcInput(t, reqs[0].Input)
	metadata, _ := input["metadata"].(map[string]any)
	reasoningConfig, _ := metadata["reasoningConfig"].(map[string]any)
	if input["id"] != "t-1" || reasoningConfig["reasoningEffort"] != "xhigh" {
		t.Errorf("topic.updateTopicMetadata input = %v, want {id: t-1, metadata: {reasoningConfig: {reasoningEffort: xhigh}}}", input)
	}

	// New chat is the agent's scope: the conversation's pin does not apply
	// there, and DeepSeek V4 Pro shows its default High.
	if err := f.tt.Click("New chat"); err != nil {
		t.Fatalf("click New chat: %v", err)
	}
	f.tt.Frame()
	modelButton(t, f.tt)
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("new chat chip label = %q, want DeepSeek V4 Pro High (no effort chosen for the agent)", got)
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
		return f.tt.HasText("Saved answer") && modelButtonLabel(t, f.tt) == "Claude Fable 5 Extra high"
	})
	openModelPicker(t, f.tt)
	if got := pickerSlider(t, f.tt).Now; got != 3 {
		t.Errorf("reopened topic effort slider = %v, want 3 (the pin's xhigh)", got)
	}
	if got := topicReasoningEffort(f.stub, "agt-1", "t-1"); got != "xhigh" {
		t.Errorf("stored conversation reasoning effort = %q, want xhigh", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatModelPickerReasoningEffortLoadedFromAgent checks an agent
// saved with a reasoning effort (chatConfig.reasoningEffort) opens showing
// it: the composer chip carries the level, the picker's slider sits on it
// and the current row shows it as secondary text, with nothing picked in
// this session.
func TestShellChatModelPickerReasoningEffortLoadedFromAgent(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		agent := chatAgent("agt-1", "Researcher", "deepseek", "deepseek-v4-pro", "")
		agent.ChatConfig = map[string]any{"reasoningEffort": "max"}
		s.SetAgents(agent)
	})
	openChat(t, f, "Researcher")
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro Max" {
		t.Fatalf("chip label with a saved agent effort = %q, want DeepSeek V4 Pro Max", got)
	}
	openModelPicker(t, f.tt)
	if got := pickerSlider(t, f.tt).Now; got != 3 {
		t.Errorf("effort slider with a saved agent effort = %v, want 3 (max)", got)
	}
	if got := rowNames(modelRows(f.tt)); !slices.Contains(got, "DeepSeek V4 Pro Max DeepSeek") {
		t.Errorf("current row missing the saved effort as secondary text: %q", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

// TestShellChatReasoningEffortInRequests checks the reasoning effort reaches
// the chat request as LobeHub's payload carries it: the resolved level (the
// user's pick when offered, else the card default) goes as reasoning_effort;
// a model whose effort also switches thinking (DeepSeek V4 Pro) sends
// thinking enabled with an effort, and at Off (none) thinking disabled with
// no reasoning_effort; a model without an effort control sends neither. Send,
// Regenerate and Retry all carry them.
func TestShellChatReasoningEffortInRequests(t *testing.T) {
	t.Run("controlsThinking model carries reasoning_effort and thinking", func(t *testing.T) {
		f := newSessionFixture(t, func(s *sessiontest.Server) {
			s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
			s.SetAgents(chatAgent("agt-1", "Researcher", "deepseek", "deepseek-v4-pro", ""))
			s.SetChatChunks("First reply")
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "Hello")
		eventually(t, f.tt, "the first reply", func() bool {
			return len(f.stub.ChatRequests()) == 1 && !f.sh.chatStreaming.Peek() && f.tt.HasText("First reply")
		})
		bodies := sentBodies(t, f.stub)
		if bodies[0].ReasoningEffort != "high" || bodies[0].Thinking == nil || bodies[0].Thinking.Type != "enabled" {
			t.Errorf("default effort request = reasoning_effort %q thinking %+v, want high with thinking enabled",
				bodies[0].ReasoningEffort, bodies[0].Thinking)
		}

		// Regenerate re-sends with the same resolved reasoning parameters.
		f.stub.SetChatChunks("Second reply")
		if err := f.tt.Click("Regenerate"); err != nil {
			t.Fatalf("click Regenerate: %v", err)
		}
		eventually(t, f.tt, "the regenerated reply", func() bool {
			return len(f.stub.ChatRequests()) == 2 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Second reply")
		})
		bodies = sentBodies(t, f.stub)
		if bodies[1].ReasoningEffort != "high" || bodies[1].Thinking == nil || bodies[1].Thinking.Type != "enabled" {
			t.Errorf("regenerate request = reasoning_effort %q thinking %+v, want high with thinking enabled",
				bodies[1].ReasoningEffort, bodies[1].Thinking)
		}

		// Retry (after a failed send) carries them too.
		f.stub.FailChat(500, `{"errorType":"ProviderBizError","error":{"message":"the provider is down"}}`)
		sendChatMessage(t, f, "Try once")
		eventually(t, f.tt, "the error line", func() bool { return f.tt.HasText("ProviderBizError") })
		f.stub.FailChat(0, "")
		f.stub.SetChatChunks("Retried reply")
		if err := f.tt.Click("Retry"); err != nil {
			t.Fatalf("click Retry: %v", err)
		}
		eventually(t, f.tt, "the retried reply", func() bool {
			return len(f.stub.ChatRequests()) == 4 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Retried reply")
		})
		bodies = sentBodies(t, f.stub)
		if bodies[3].ReasoningEffort != "high" || bodies[3].Thinking == nil || bodies[3].Thinking.Type != "enabled" {
			t.Errorf("retry request = reasoning_effort %q thinking %+v, want high with thinking enabled",
				bodies[3].ReasoningEffort, bodies[3].Thinking)
		}

		// Pick Off (none): the request sends thinking disabled and no
		// reasoning_effort.
		openModelPicker(t, f.tt)
		slideReasoningEffort(t, f.tt, ui.KeyHome)
		f.tt.Key(0, ui.KeyEscape)
		if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro Off" {
			t.Fatalf("chip label at Off = %q, want DeepSeek V4 Pro Off", got)
		}
		f.stub.SetChatChunks("Third reply")
		sendChatMessage(t, f, "Think later")
		eventually(t, f.tt, "the reply at Off", func() bool {
			return len(f.stub.ChatRequests()) == 5 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Third reply")
		})
		raw := rawChatBody(t, f.stub, 4)
		if got, ok := raw["reasoning_effort"]; ok {
			t.Errorf("request at Off carries reasoning_effort %s, want none", got)
		}
		var thinkingBody struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(raw["thinking"], &thinkingBody); err != nil || thinkingBody.Type != "disabled" {
			t.Errorf("thinking at Off = %s, want {type: disabled}", raw["thinking"])
		}

		// Pick Max: the next request sends the chosen effort.
		openModelPicker(t, f.tt)
		slideReasoningEffort(t, f.tt, ui.KeyEnd)
		f.tt.Key(0, ui.KeyEscape)
		if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro Max" {
			t.Fatalf("chip label after choosing Max = %q, want DeepSeek V4 Pro Max", got)
		}
		f.stub.SetChatChunks("Fourth reply")
		sendChatMessage(t, f, "Think hard")
		eventually(t, f.tt, "the reply at Max", func() bool {
			return len(f.stub.ChatRequests()) == 6 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Fourth reply")
		})
		bodies = sentBodies(t, f.stub)
		if bodies[5].ReasoningEffort != "max" || bodies[5].Thinking == nil || bodies[5].Thinking.Type != "enabled" {
			t.Errorf("request at Max = reasoning_effort %q thinking %+v, want max with thinking enabled",
				bodies[5].ReasoningEffort, bodies[5].Thinking)
		}
		if u := f.tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	})

	t.Run("non-controlsThinking model carries reasoning_effort only", func(t *testing.T) {
		f := newSessionFixture(t, func(s *sessiontest.Server) {
			s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
			s.SetAgents(chatAgent("agt-1", "Researcher", "anthropic", "claude-fable-5", ""))
			s.SetChatChunks("Reply")
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "Hello")
		eventually(t, f.tt, "the reply", func() bool {
			return len(f.stub.ChatRequests()) == 1 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Reply")
		})
		raw := rawChatBody(t, f.stub, 0)
		if string(raw["reasoning_effort"]) != `"high"` {
			t.Errorf("reasoning_effort = %s, want \"high\" (Claude Fable 5's default)", raw["reasoning_effort"])
		}
		if got, ok := raw["thinking"]; ok {
			t.Errorf("request carries thinking %s for a model whose effort does not switch thinking", got)
		}
	})

	t.Run("model without an effort control carries neither", func(t *testing.T) {
		f := newSessionFixture(t, func(s *sessiontest.Server) {
			s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
			s.SetAgents(chatAgent("agt-1", "Researcher", "cometapi", "chatgpt-4o-latest", ""))
			s.SetChatChunks("Reply")
		})
		openChat(t, f, "Researcher")
		sendChatMessage(t, f, "Hello")
		eventually(t, f.tt, "the reply", func() bool {
			return len(f.stub.ChatRequests()) == 1 && !f.sh.chatStreaming.Peek() && f.tt.HasText("Reply")
		})
		raw := rawChatBody(t, f.stub, 0)
		if got, ok := raw["reasoning_effort"]; ok {
			t.Errorf("request carries reasoning_effort %s for a model without an effort control", got)
		}
		if got, ok := raw["thinking"]; ok {
			t.Errorf("request carries thinking %s for a model without an effort control", got)
		}
	})
}

// TestShellChatModelPickerReasoningEffortSaveFailure checks a failed
// reasoning-effort save: the pick is put back to the previous level and
// LobeHub's failed-update line shows in the chat.
func TestShellChatModelPickerReasoningEffortSaveFailure(t *testing.T) {
	f := newSessionFixture(t, func(s *sessiontest.Server) {
		s.SetWorkspaces(sessiontest.Workspace{Id: "ws-1", Name: "Acme"})
		s.SetAgents(chatAgent("agt-1", "Researcher", "deepseek", "deepseek-v4-pro", ""))
		s.FailUpdateAgentConfig(500, "the server is down")
	})
	openChat(t, f, "Researcher")
	openModelPicker(t, f.tt)
	slideReasoningEffort(t, f.tt, ui.KeyEnd)
	eventually(t, f.tt, "the failed-update line", func() bool {
		return f.tt.HasText(reasoningEffortUpdateFailed)
	})
	// The pick rolled back to the model's default (high, index 2).
	f.tt.Frame()
	if got := pickerSlider(t, f.tt).Now; got != 2 {
		t.Errorf("effort slider after the failed save = %v, want 2 (rolled back to high)", got)
	}
	if got := modelButtonLabel(t, f.tt); got != "DeepSeek V4 Pro High" {
		t.Errorf("model chip label after the failed save = %q, want DeepSeek V4 Pro High", got)
	}
	if got := agentChatEffort(f.stub, "agt-1"); got != "" {
		t.Errorf("saved agent reasoning effort after the failed save = %q, want none", got)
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
