package trpc_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/trpc"
)

func TestSuperJSONRoundTripsDateAndUndefined(t *testing.T) {
	when := time.Date(2026, 12, 31, 2, 3, 4, 567_000_000, time.UTC)
	earlier := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)

	input := map[string]any{
		"when":    when,
		"missing": trpc.Undefined,
		"items":   []any{when, trpc.Undefined, nil, "text"},
		"zero":    0,
		"nested": map[string]any{
			"dot.key": earlier,
		},
	}

	encoded, err := trpc.MarshalSuperJSON(input)
	if err != nil {
		t.Fatalf("MarshalSuperJSON: %v", err)
	}

	var wire struct {
		JSON map[string]any `json:"json"`
		Meta struct {
			Values map[string][]string `json:"values"`
			V      int                 `json:"v"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(encoded, &wire); err != nil {
		t.Fatalf("encoded envelope is not valid superjson JSON: %v\n%s", err, encoded)
	}
	if wire.Meta.V != 1 {
		t.Errorf("meta.v = %d, want 1", wire.Meta.V)
	}
	if got := wire.JSON["when"]; got != "2026-12-31T02:03:04.567Z" {
		t.Errorf("json.when = %v, want 2026-12-31T02:03:04.567Z", got)
	}
	if _, ok := wire.JSON["missing"]; !ok {
		t.Error("json.missing is absent; superjson writes undefined as JSON null")
	} else if wire.JSON["missing"] != nil {
		t.Errorf("json.missing = %v, want null", wire.JSON["missing"])
	}
	items, ok := wire.JSON["items"].([]any)
	if !ok || len(items) != 4 {
		t.Fatalf("json.items = %#v, want four elements", wire.JSON["items"])
	}
	if items[1] != nil {
		t.Errorf("json.items[1] = %v, want null", items[1])
	}

	wantAnnotations := map[string]string{
		"when":            "Date",
		"missing":         "undefined",
		"items.0":         "Date",
		"items.1":         "undefined",
		`nested.dot\.key`: "Date",
	}
	for path, want := range wantAnnotations {
		kinds, ok := wire.Meta.Values[path]
		if !ok {
			t.Errorf("meta.values[%q] is missing; got %v", path, wire.Meta.Values)
			continue
		}
		if len(kinds) != 1 || kinds[0] != want {
			t.Errorf("meta.values[%q] = %v, want [%s]", path, kinds, want)
		}
	}

	decoded, err := trpc.UnmarshalSuperJSON(encoded)
	if err != nil {
		t.Fatalf("UnmarshalSuperJSON: %v", err)
	}
	result, ok := decoded.(map[string]any)
	if !ok {
		t.Fatalf("decoded value has type %T, want map[string]any", decoded)
	}
	gotWhen, ok := result["when"].(time.Time)
	if !ok || !gotWhen.Equal(when) {
		t.Errorf("decoded when = %#v, want %s", result["when"], when)
	}
	if !trpc.IsUndefined(result["missing"]) {
		t.Errorf("decoded missing = %#v, want Undefined", result["missing"])
	}
	if result["zero"] != float64(0) {
		t.Errorf("decoded zero = %#v, want float64(0)", result["zero"])
	}
	decodedItems, ok := result["items"].([]any)
	if !ok || len(decodedItems) != 4 {
		t.Fatalf("decoded items = %#v, want four elements", result["items"])
	}
	if got, ok := decodedItems[0].(time.Time); !ok || !got.Equal(when) {
		t.Errorf("decoded items[0] = %#v, want %s", decodedItems[0], when)
	}
	if !trpc.IsUndefined(decodedItems[1]) {
		t.Errorf("decoded items[1] = %#v, want Undefined", decodedItems[1])
	}
	if decodedItems[2] != nil || decodedItems[3] != "text" {
		t.Errorf("decoded items[2:] = %#v, want [nil text]", decodedItems[2:])
	}
	nested, ok := result["nested"].(map[string]any)
	if !ok {
		t.Fatalf("decoded nested = %#v, want map[string]any", result["nested"])
	}
	if got, ok := nested["dot.key"].(time.Time); !ok || !got.Equal(earlier) {
		t.Errorf("decoded nested.dot.key = %#v, want %s", nested["dot.key"], earlier)
	}
}

func TestSuperJSONRootAnnotationsRoundTrip(t *testing.T) {
	when := time.Date(2026, 12, 31, 2, 3, 4, 567_000_000, time.UTC)

	encodedDate, err := trpc.MarshalSuperJSON(when)
	if err != nil {
		t.Fatalf("MarshalSuperJSON(time.Time): %v", err)
	}
	var wire struct {
		JSON string `json:"json"`
		Meta struct {
			Values []string `json:"values"`
			V      int      `json:"v"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(encodedDate, &wire); err != nil {
		t.Fatalf("root Date envelope: %v", err)
	}
	if wire.JSON != "2026-12-31T02:03:04.567Z" || len(wire.Meta.Values) != 1 || wire.Meta.Values[0] != "Date" || wire.Meta.V != 1 {
		t.Fatalf("root Date envelope = %s, want superjson root Date annotation", encodedDate)
	}
	decodedDate, err := trpc.UnmarshalSuperJSON(encodedDate)
	if err != nil {
		t.Fatalf("UnmarshalSuperJSON(root Date): %v", err)
	}
	if got, ok := decodedDate.(time.Time); !ok || !got.Equal(when) {
		t.Errorf("decoded root Date = %#v, want %s", decodedDate, when)
	}

	encodedUndefined, err := trpc.MarshalSuperJSON(trpc.Undefined)
	if err != nil {
		t.Fatalf("MarshalSuperJSON(Undefined): %v", err)
	}
	decodedUndefined, err := trpc.UnmarshalSuperJSON(encodedUndefined)
	if err != nil {
		t.Fatalf("UnmarshalSuperJSON(root undefined): %v", err)
	}
	if !trpc.IsUndefined(decodedUndefined) {
		t.Errorf("decoded root undefined = %#v, want Undefined", decodedUndefined)
	}
}

// TestUnmarshalSuperJSONRecordedWireShape decodes the envelope shape recorded
// from the live probe (result data with Date and undefined meta values).
func TestUnmarshalSuperJSONRecordedWireShape(t *testing.T) {
	payload := `{"json":{"date":"2026-12-31T02:03:04.567Z","image":null,"title":"Hello"},"meta":{"values":{"date":["Date"],"image":["undefined"]},"v":1}}`
	decoded, err := trpc.UnmarshalSuperJSON([]byte(payload))
	if err != nil {
		t.Fatalf("UnmarshalSuperJSON: %v", err)
	}
	result, ok := decoded.(map[string]any)
	if !ok {
		t.Fatalf("decoded value has type %T, want map[string]any", decoded)
	}
	wantDate := time.Date(2026, 12, 31, 2, 3, 4, 567_000_000, time.UTC)
	gotDate, ok := result["date"].(time.Time)
	if !ok || !gotDate.Equal(wantDate) {
		t.Errorf("date = %#v, want %s", result["date"], wantDate)
	}
	if !trpc.IsUndefined(result["image"]) {
		t.Errorf("image = %#v, want Undefined", result["image"])
	}
	if result["title"] != "Hello" {
		t.Errorf("title = %#v, want Hello", result["title"])
	}
}
