package trpc_test

import (
	"encoding/json"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/trpc"
)

// TestGeneratedInventoryMatchesLambdaRouter checks the committed inventory
// covers the lambda router of this checkout.
func TestGeneratedInventoryMatchesLambdaRouter(t *testing.T) {
	if got, want := len(trpc.Procedures), 1687; got != want {
		t.Fatalf("len(trpc.Procedures) = %d, want %d", got, want)
	}
	if got, want := trpc.TotalProcedureCount, len(trpc.Procedures); got != want {
		t.Fatalf("TotalProcedureCount = %d, want %d", got, want)
	}

	counts := map[trpc.ProcedureKind]int{}
	withInput := 0
	derivedCounts := map[string]int{}
	for i, procedure := range trpc.Procedures {
		if procedure.Name == "" {
			t.Fatalf("procedures[%d] has an empty name", i)
		}
		if i > 0 && trpc.Procedures[i-1].Name >= procedure.Name {
			t.Fatalf("procedures are not strictly sorted at %q after %q", procedure.Name, trpc.Procedures[i-1].Name)
		}
		switch procedure.Kind {
		case trpc.KindQuery, trpc.KindMutation, trpc.KindSubscription:
		default:
			t.Fatalf("procedure %q has invalid kind %q", procedure.Name, procedure.Kind)
		}
		counts[procedure.Kind]++
		if procedure.HasInput() {
			withInput++
			if !json.Valid(procedure.InputSchema) {
				t.Fatalf("procedure %q has invalid input JSON Schema: %s", procedure.Name, procedure.InputSchema)
			}
			var schema map[string]any
			if err := json.Unmarshal(procedure.InputSchema, &schema); err != nil {
				t.Fatalf("procedure %q input schema is not a JSON object: %v", procedure.Name, err)
			}
			if len(schema) == 0 {
				t.Fatalf("procedure %q has an empty input schema", procedure.Name)
			}
		}
	}
	derivedCounts["total"] = len(trpc.Procedures)
	derivedCounts["query"] = counts[trpc.KindQuery]
	derivedCounts["mutation"] = counts[trpc.KindMutation]
	derivedCounts["subscription"] = counts[trpc.KindSubscription]
	derivedCounts["withInput"] = withInput

	wantCounts := map[string]int{
		"total":        1687,
		"query":        647,
		"mutation":     1039,
		"subscription": 1,
		"withInput":    1553,
	}
	for name, want := range wantCounts {
		if got := derivedCounts[name]; got != want {
			t.Errorf("procedure count %s = %d, want %d", name, got, want)
		}
	}
	if got, want := trpc.Inventory.Counts, (trpc.InventoryCounts{
		Total:        1687,
		Query:        647,
		Mutation:     1039,
		Subscription: 1,
		WithInput:    1553,
	}); got != want {
		t.Errorf("Inventory.Counts = %+v, want %+v", got, want)
	}
	if trpc.QueryProcedureCount != 647 || trpc.MutationProcedureCount != 1039 || trpc.SubscriptionProcedureCount != 1 || trpc.WithInputProcedureCount != 1553 {
		t.Errorf("generated count constants = query:%d mutation:%d subscription:%d withInput:%d, want 647/1039/1/1553",
			trpc.QueryProcedureCount, trpc.MutationProcedureCount, trpc.SubscriptionProcedureCount, trpc.WithInputProcedureCount)
	}

	healthcheck, ok := trpc.LookupProcedure("healthcheck")
	if !ok {
		t.Fatal("healthcheck procedure is missing from the inventory")
	}
	if healthcheck.Kind != trpc.KindQuery || healthcheck.HasInput() {
		t.Errorf("healthcheck = kind %q hasInput %v, want query without input", healthcheck.Kind, healthcheck.HasInput())
	}

	subscription, ok := trpc.LookupProcedure("user.watchOnboardingGenerationProgress")
	if !ok {
		t.Fatal("user.watchOnboardingGenerationProgress procedure is missing from the inventory")
	}
	if subscription.Kind != trpc.KindSubscription || !subscription.HasInput() {
		t.Errorf("user.watchOnboardingGenerationProgress = kind %q hasInput %v, want subscription with input", subscription.Kind, subscription.HasInput())
	}

	post, ok := trpc.LookupProcedure("changelog.getPostById")
	if !ok {
		t.Fatal("changelog.getPostById procedure is missing from the inventory")
	}
	if post.Kind != trpc.KindQuery || !post.HasInput() {
		t.Errorf("changelog.getPostById = kind %q hasInput %v, want query with input", post.Kind, post.HasInput())
	}
	var postSchema map[string]any
	if err := json.Unmarshal(post.InputSchema, &postSchema); err != nil {
		t.Fatalf("changelog.getPostById input schema is invalid JSON: %v", err)
	}
	if postSchema["type"] != "object" {
		t.Errorf("changelog.getPostById input schema type = %v, want object", postSchema["type"])
	}

	createAgent, ok := trpc.LookupProcedure("agent.createAgent")
	if !ok {
		t.Fatal("agent.createAgent procedure is missing from the inventory")
	}
	if createAgent.Kind != trpc.KindMutation || !createAgent.HasInput() {
		t.Errorf("agent.createAgent = kind %q hasInput %v, want mutation with input", createAgent.Kind, createAgent.HasInput())
	}

	emailList, ok := trpc.LookupProcedure("agentAccount.email.list")
	if !ok {
		t.Fatal("agentAccount.email.list procedure is missing from the inventory")
	}
	if !schemaHasStringValue(emailList.InputSchema, "format", "date-time") {
		t.Errorf("agentAccount.email.list input schema does not map Date inputs to date-time strings: %s", emailList.InputSchema)
	}

	if _, ok := trpc.LookupProcedure("does.not.exist"); ok {
		t.Error("LookupProcedure(does.not.exist) returned ok")
	}
}

func schemaHasStringValue(raw json.RawMessage, key, want string) bool {
	var schema any
	if err := json.Unmarshal(raw, &schema); err != nil {
		return false
	}
	var walk func(node any) bool
	walk = func(node any) bool {
		switch typed := node.(type) {
		case map[string]any:
			if typed[key] == want {
				return true
			}
			for _, value := range typed {
				if walk(value) {
					return true
				}
			}
		case []any:
			for _, value := range typed {
				if walk(value) {
					return true
				}
			}
		}
		return false
	}
	return walk(schema)
}
