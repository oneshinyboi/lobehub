package api_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

const (
	openAPISpecPath = "../../../../packages/openapi/openapi.yml"
	specHashPath    = "openapi.sha256"
	regenCommand    = "bash scripts/native/gen-openapi.sh"
)

// TestGeneratedClientMatchesOpenAPISpec fails when packages/openapi/openapi.yml
// has changed since the generated packages and openapi.sha256 were written.
func TestGeneratedClientMatchesOpenAPISpec(t *testing.T) {
	spec, err := os.ReadFile(openAPISpecPath)
	if err != nil {
		t.Fatalf("cannot read OpenAPI spec %s: %v; regenerate the client with: %s", openAPISpecPath, err, regenCommand)
	}
	sum := sha256.Sum256(spec)
	got := hex.EncodeToString(sum[:])

	recordedBytes, err := os.ReadFile(specHashPath)
	if err != nil {
		t.Fatalf("cannot read spec hash record %s: %v; regenerate the client with: %s", specHashPath, err, regenCommand)
	}
	recorded := strings.TrimSpace(string(recordedBytes))

	if len(recorded) != sha256.Size*2 {
		t.Fatalf("spec hash record %s is malformed (got %q, want 64 hex characters); regenerate the client with: %s", specHashPath, recorded, regenCommand)
	}
	if _, err := hex.DecodeString(recorded); err != nil {
		t.Fatalf("spec hash record %s is not hex (%q); regenerate the client with: %s", specHashPath, recorded, regenCommand)
	}

	if got != recorded {
		t.Fatalf("OpenAPI spec drift: packages/openapi/openapi.yml has sha256 %s, but the generated client was built from %s (recorded in %s). Regenerate the client with: %s", got, recorded, specHashPath, regenCommand)
	}
}
