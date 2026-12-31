package catalogs_test

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/catalogs"
)

const (
	catalogRepoRootRelative = "../../../.."
	modelBankSourceDir      = "packages/model-bank/src"
	packagesSourceDir       = "packages"
	builtinToolDirPrefix    = "builtin-tool-"
)

// catalogReadPath returns the path to a repository-relative path that is
// lexically inside the Go module root (the package directory) while traversing
// up to the repository root. Go's test cache only revalidates files opened
// inside the package's module root, so passing this uncleaned path keeps
// `go test` from serving a cached pass after a catalog source file changes.
func catalogReadPath(t *testing.T, rel string) string {
	t.Helper()
	packageDir, err := os.Getwd()
	if err != nil {
		t.Fatalf("cannot determine package directory: %v; regenerate the catalogs with: %s", err, catalogs.RegenerateCommand)
	}
	return strings.TrimRight(packageDir, "/") + "/" + catalogRepoRootRelative + "/" + filepath.FromSlash(rel)
}

// treeBuiltinToolPackages returns the sorted directory names of the
// packages/builtin-tool-* packages of this checkout: directories under
// packages/ with the builtin-tool- prefix that contain a package.json.
func treeBuiltinToolPackages(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(catalogReadPath(t, packagesSourceDir))
	if err != nil {
		t.Fatalf("cannot read %s: %v; regenerate the catalogs with: %s", packagesSourceDir, err, catalogs.RegenerateCommand)
	}
	packages := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || !strings.HasPrefix(name, builtinToolDirPrefix) {
			continue
		}
		info, err := os.Stat(catalogReadPath(t, packagesSourceDir+"/"+name+"/package.json"))
		if err != nil || info.IsDir() {
			continue
		}
		packages = append(packages, name)
	}
	sort.Strings(packages)
	return packages
}

// catalogSourceFiles walks the catalog source inputs the generator hashes:
// every file under packages/model-bank/src and, for every packages/builtin-tool-*
// package, every file under its src plus its package.json.
func catalogSourceFiles(t *testing.T) []string {
	t.Helper()
	files := make([]string, 0)
	walkDir := func(relDir string) {
		root := filepath.Join(catalogRepoRootRelative, filepath.FromSlash(relDir))
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() || !entry.Type().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(catalogRepoRootRelative, path)
			if err != nil {
				return err
			}
			files = append(files, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			t.Fatalf("cannot walk %s: %v; regenerate the catalogs with: %s", relDir, err, catalogs.RegenerateCommand)
		}
	}
	walkDir(modelBankSourceDir)
	for _, pkg := range treeBuiltinToolPackages(t) {
		walkDir(packagesSourceDir + "/" + pkg + "/src")
		files = append(files, packagesSourceDir+"/"+pkg+"/package.json")
	}
	sort.Strings(files)
	return files
}

// computeCatalogSourceFingerprint re-hashes the catalog sources the same way
// the generator does: in sorted repository-relative path order, the hash
// receives the path bytes, a NUL byte, the file bytes and a NUL byte.
func computeCatalogSourceFingerprint(t *testing.T) (string, []string) {
	t.Helper()
	files := catalogSourceFiles(t)
	hash := sha256.New()
	for _, rel := range files {
		contents, err := os.ReadFile(catalogReadPath(t, rel))
		if err != nil {
			t.Fatalf("cannot read %s: %v; regenerate the catalogs with: %s", rel, err, catalogs.RegenerateCommand)
		}
		hash.Write([]byte(rel))
		hash.Write([]byte{0})
		hash.Write(contents)
		hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil)), files
}

// TestCatalogSourceFingerprintIsCurrent fails when any catalog source file
// (packages/model-bank/src/** or packages/builtin-tool-*/(src/**|package.json))
// changed without the embedded catalogs being regenerated.
func TestCatalogSourceFingerprintIsCurrent(t *testing.T) {
	got, files := computeCatalogSourceFingerprint(t)

	seen := make(map[string]bool, len(files))
	for _, file := range files {
		seen[file] = true
	}
	for _, required := range []string{
		modelBankSourceDir + "/aiModels/index.ts",
		modelBankSourceDir + "/modelProviders/index.ts",
		packagesSourceDir + "/builtin-tool-calculator/package.json",
		packagesSourceDir + "/builtin-tool-calculator/src/manifest.ts",
		packagesSourceDir + "/builtin-tool-claude-code/package.json",
	} {
		if !seen[required] {
			t.Fatalf("catalog source walk did not see %s; regenerate the catalogs with: %s", required, catalogs.RegenerateCommand)
		}
	}

	recordedBytes, err := os.ReadFile(catalogs.SourceHashFile)
	if err != nil {
		t.Fatalf("cannot read recorded catalog source fingerprint %s: %v; regenerate the catalogs with: %s",
			catalogs.SourceHashFile, err, catalogs.RegenerateCommand)
	}
	recorded := strings.TrimSpace(string(recordedBytes))
	if len(recorded) != sha256.Size*2 {
		t.Fatalf("catalog source fingerprint record %s is malformed (got %q, want 64 hex characters); regenerate the catalogs with: %s",
			catalogs.SourceHashFile, recorded, catalogs.RegenerateCommand)
	}
	if _, err := hex.DecodeString(recorded); err != nil {
		t.Fatalf("catalog source fingerprint record %s is not hex (%q); regenerate the catalogs with: %s",
			catalogs.SourceHashFile, recorded, catalogs.RegenerateCommand)
	}

	if got != recorded {
		t.Fatalf("catalog source drift: the catalog sources hash to %s (%d files), but %s records %s. Regenerate the catalogs with: %s",
			got, len(files), catalogs.SourceHashFile, recorded, catalogs.RegenerateCommand)
	}
	if catalogs.CatalogSourceFingerprint != got {
		t.Fatalf("generated Go fingerprint %s does not match the catalog sources %s; regenerate the catalogs with: %s",
			catalogs.CatalogSourceFingerprint, got, catalogs.RegenerateCommand)
	}
	if catalogs.ModelBank.SourceFingerprint != got {
		t.Fatalf("model catalog sourceFingerprint %s does not match the catalog sources %s; regenerate the catalogs with: %s",
			catalogs.ModelBank.SourceFingerprint, got, catalogs.RegenerateCommand)
	}
	if catalogs.BuiltinTools.SourceFingerprint != got {
		t.Fatalf("tool catalog sourceFingerprint %s does not match the catalog sources %s; regenerate the catalogs with: %s",
			catalogs.BuiltinTools.SourceFingerprint, got, catalogs.RegenerateCommand)
	}
}

// TestBuiltinToolPackageSetIsCurrent fails when a packages/builtin-tool-*
// package was added or removed without the embedded catalogs being regenerated.
func TestBuiltinToolPackageSetIsCurrent(t *testing.T) {
	tree := treeBuiltinToolPackages(t)
	catalog := make([]string, len(catalogs.BuiltinTools.Packages))
	for i, pkg := range catalogs.BuiltinTools.Packages {
		catalog[i] = pkg.Package
	}
	if reflect.DeepEqual(tree, catalog) {
		return
	}
	treeSet := make(map[string]bool, len(tree))
	for _, name := range tree {
		treeSet[name] = true
	}
	catalogSet := make(map[string]bool, len(catalog))
	for _, name := range catalog {
		catalogSet[name] = true
	}
	var treeOnly, catalogOnly []string
	for _, name := range tree {
		if !catalogSet[name] {
			treeOnly = append(treeOnly, name)
		}
	}
	for _, name := range catalog {
		if !treeSet[name] {
			catalogOnly = append(catalogOnly, name)
		}
	}
	t.Fatalf("builtin-tool package set drift: the tree has %d packages/builtin-tool-* packages, the embedded tool catalog has %d (in the tree only: %v; in the catalog only: %v). Regenerate the catalogs with: %s",
		len(tree), len(catalog), treeOnly, catalogOnly, catalogs.RegenerateCommand)
}
