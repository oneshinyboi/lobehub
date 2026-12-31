package trpc_test

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/trpc"
)

const (
	repoRootRelative              = "../../../.."
	lambdaRouterSourceDir         = "apps/server/src/routers/lambda"
	trpcLambdaSourceDir           = "packages/trpc/src/lambda"
	businessServerLambdaSourceDir = "packages/business-server/src/lambda-routers"
	selfhostedRouterSourceDir     = "selfhosted/server/routers"
	fingerprintRecordFile         = "router_source.sha256"
	regenerateCommand             = "NODE_ENV=test bun scripts/native/gen-trpc.ts"
)

// lambdaRouterSourceDirs is the complete lambda-router source tree: routers
// re-exported from the business server and selfhosted server are part of the
// same tRPC lambda router, so their files must be fingerprinted too.
var lambdaRouterSourceDirs = []string{
	lambdaRouterSourceDir,
	trpcLambdaSourceDir,
	businessServerLambdaSourceDir,
	selfhostedRouterSourceDir,
}

// readRouterSource reads a router source file through a path that is lexically
// inside the Go module root (the package directory) but traverses up to the
// repository root. Go's test cache only revalidates files opened inside the
// package's module root, so passing this uncleaned path keeps `go test`
// from serving a cached pass after a router source file changes.
func readRouterSource(t *testing.T, rel string) []byte {
	t.Helper()
	packageDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("cannot determine package directory: %v; regenerate the tRPC inventory with: %s", err, regenerateCommand)
	}
	readPath := strings.TrimRight(packageDir, "/") + "/../../../.." + "/" + filepath.FromSlash(rel)
	contents, err := os.ReadFile(readPath)
	if err != nil {
		t.Fatalf("cannot read %s: %v; regenerate the tRPC inventory with: %s", rel, err, regenerateCommand)
	}
	return contents
}

// computeRouterSourceFingerprint walks the same .ts files the generator walked
// and hashes, in sorted repository-relative path order, the path bytes, a NUL
// byte, the file bytes and a NUL byte.
func computeRouterSourceFingerprint(t *testing.T, repoRoot string) (string, []string) {
	t.Helper()
	var files []string
	for _, dir := range lambdaRouterSourceDirs {
		root := filepath.Join(repoRoot, filepath.FromSlash(dir))
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".ts") {
				return nil
			}
			rel, err := filepath.Rel(repoRoot, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			t.Fatalf("cannot walk %s: %v; regenerate the tRPC inventory with: %s", dir, err, regenerateCommand)
		}
	}
	sort.Strings(files)

	hash := sha256.New()
	for _, rel := range files {
		contents := readRouterSource(t, rel)
		hash.Write([]byte(rel))
		hash.Write([]byte{0})
		hash.Write(contents)
		hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil)), files
}

// TestLambdaRouterSourceFingerprintIsCurrent fails when files under the lambda
// router source trees change (including a newly added file) without the tRPC
// inventory being regenerated.
func TestLambdaRouterSourceFingerprintIsCurrent(t *testing.T) {
	got, files := computeRouterSourceFingerprint(t, repoRootRelative)
	sourceDirs := strings.Join(lambdaRouterSourceDirs, ", ")

	if len(files) < len(lambdaRouterSourceDirs) {
		t.Fatalf("only %d .ts files found under %s; regenerate the tRPC inventory with: %s",
			len(files), sourceDirs, regenerateCommand)
	}
	seen := map[string]bool{}
	for _, file := range files {
		seen[file] = true
	}
	for _, required := range []string{
		lambdaRouterSourceDir + "/index.ts",
		trpcLambdaSourceDir + "/init.ts",
		businessServerLambdaSourceDir + "/workspace.ts",
		selfhostedRouterSourceDir + "/workspace.ts",
	} {
		if !seen[required] {
			t.Fatalf("router source walk did not see %s; regenerate the tRPC inventory with: %s", required, regenerateCommand)
		}
	}

	recordedBytes, err := os.ReadFile(fingerprintRecordFile)
	if err != nil {
		t.Fatalf("cannot read recorded router source fingerprint %s: %v; regenerate the tRPC inventory with: %s",
			fingerprintRecordFile, err, regenerateCommand)
	}
	recorded := strings.TrimSpace(string(recordedBytes))
	if len(recorded) != sha256.Size*2 {
		t.Fatalf("router source fingerprint record %s is malformed (got %q, want 64 hex characters); regenerate the tRPC inventory with: %s",
			fingerprintRecordFile, recorded, regenerateCommand)
	}
	if _, err := hex.DecodeString(recorded); err != nil {
		t.Fatalf("router source fingerprint record %s is not hex (%q); regenerate the tRPC inventory with: %s",
			fingerprintRecordFile, recorded, regenerateCommand)
	}

	if got != recorded {
		t.Fatalf("tRPC router source drift: the .ts files under %s hash to %s (%d files), but %s records %s. Regenerate the tRPC inventory with: %s",
			sourceDirs, got, len(files), fingerprintRecordFile, recorded, regenerateCommand)
	}
	if trpc.RouterSourceFingerprint != got {
		t.Fatalf("generated Go fingerprint %s does not match the router sources %s; regenerate the tRPC inventory with: %s",
			trpc.RouterSourceFingerprint, got, regenerateCommand)
	}
	if trpc.Inventory.SourceFingerprint != got {
		t.Fatalf("inventory sourceFingerprint %s does not match the router sources %s; regenerate the tRPC inventory with: %s",
			trpc.Inventory.SourceFingerprint, got, regenerateCommand)
	}
}
