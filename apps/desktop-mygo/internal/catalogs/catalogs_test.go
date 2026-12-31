package catalogs_test

import (
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/lobehub/lobehub/apps/desktop-mygo/internal/catalogs"
)

const (
	wantModelCards       = 2040
	wantProviderCards    = 91
	wantToolPackages     = 44
	wantManifestPackages = 43
	wantToolManifests    = 50
	wantDistinctIDs      = 49
	// singleManifestPackages is the number of manifest-bearing packages that
	// export exactly one BuiltinToolManifest (43 manifest-bearing packages
	// minus agent-signal, goal, skills and webhook, which export several).
	wantSingleManifestPackages = 39
)

func assertSHA256Hex(t *testing.T, name, value string) {
	t.Helper()
	if len(value) != 64 {
		t.Fatalf("%s = %q, want 64 hex characters", name, value)
	}
	if _, err := hex.DecodeString(value); err != nil {
		t.Fatalf("%s = %q is not hex: %v", name, value, err)
	}
}

// TestEmbeddedModelCatalog loads the embedded model-bank catalog and checks it
// is complete and consistent: 2,040 model cards and 91 provider cards at the
// base the assets were generated from, readable from the embedded JSON without
// node_modules or network.
func TestEmbeddedModelCatalog(t *testing.T) {
	catalog := catalogs.ModelBank
	if catalog == nil {
		t.Fatal("catalogs.ModelBank is nil")
	}

	if got, want := len(catalog.Models), wantModelCards; got != want {
		t.Fatalf("len(catalogs.ModelBank.Models) = %d, want %d", got, want)
	}
	if got, want := catalog.Counts.Models, wantModelCards; got != want {
		t.Fatalf("ModelBank.Counts.Models = %d, want %d", got, want)
	}
	if got, want := catalogs.ModelCardCount, wantModelCards; got != want {
		t.Fatalf("catalogs.ModelCardCount = %d, want %d", got, want)
	}
	if got, want := len(catalog.Providers), wantProviderCards; got != want {
		t.Fatalf("len(catalogs.ModelBank.Providers) = %d, want %d", got, want)
	}
	if got, want := catalog.Counts.Providers, wantProviderCards; got != want {
		t.Fatalf("ModelBank.Counts.Providers = %d, want %d", got, want)
	}
	if got, want := catalogs.ProviderCardCount, wantProviderCards; got != want {
		t.Fatalf("catalogs.ProviderCardCount = %d, want %d", got, want)
	}

	assertSHA256Hex(t, "ModelBank.SourceFingerprint", catalog.SourceFingerprint)
	if catalog.SourceFingerprint != catalogs.CatalogSourceFingerprint {
		t.Fatalf("ModelBank.SourceFingerprint = %q, want CatalogSourceFingerprint %q; regenerate the catalogs with: %s",
			catalog.SourceFingerprint, catalogs.CatalogSourceFingerprint, catalogs.RegenerateCommand)
	}

	providerIDs := make(map[string]struct{}, len(catalog.Providers))
	for i, provider := range catalog.Providers {
		if provider.ID == "" {
			t.Fatalf("providers[%d] has an empty id", i)
		}
		if provider.Name == "" {
			t.Fatalf("provider %q has an empty name", provider.ID)
		}
		if _, duplicate := providerIDs[provider.ID]; duplicate {
			t.Fatalf("provider id %q is duplicated", provider.ID)
		}
		providerIDs[provider.ID] = struct{}{}
		if !json.Valid(provider.Raw) {
			t.Fatalf("provider %q has invalid raw JSON", provider.ID)
		}
		var raw map[string]any
		if err := json.Unmarshal(provider.Raw, &raw); err != nil {
			t.Fatalf("provider %q raw JSON is not an object: %v", provider.ID, err)
		}
		if raw["id"] != provider.ID {
			t.Fatalf("provider %q raw JSON id = %v", provider.ID, raw["id"])
		}
	}

	modelKeys := make(map[string]struct{}, len(catalog.Models))
	for i, model := range catalog.Models {
		if model.ID == "" || model.ProviderID == "" || model.Type == "" || model.DisplayName == "" {
			t.Fatalf("models[%d] is missing a required field: id=%q providerId=%q type=%q displayName=%q",
				i, model.ID, model.ProviderID, model.Type, model.DisplayName)
		}
		key := model.ProviderID + "/" + model.ID
		if _, duplicate := modelKeys[key]; duplicate {
			t.Fatalf("model %q is duplicated", key)
		}
		modelKeys[key] = struct{}{}
		if !json.Valid(model.Raw) {
			t.Fatalf("model %q has invalid raw JSON", key)
		}
		var raw map[string]any
		if err := json.Unmarshal(model.Raw, &raw); err != nil {
			t.Fatalf("model %q raw JSON is not an object: %v", key, err)
		}
		if raw["id"] != model.ID || raw["providerId"] != model.ProviderID {
			t.Fatalf("model %q raw JSON id/providerId = %v/%v", key, raw["id"], raw["providerId"])
		}
	}

	first := catalog.Models[0]
	if got, ok := catalogs.LookupModel(first.ProviderID, first.ID); !ok || got.ID != first.ID || got.ProviderID != first.ProviderID {
		t.Fatalf("LookupModel(%q, %q) = (%q, %q), %v", first.ProviderID, first.ID, got.ProviderID, got.ID, ok)
	}
	if byProvider := catalogs.ModelsByProvider(first.ProviderID); len(byProvider) == 0 || byProvider[0].ID != first.ID {
		t.Fatalf("ModelsByProvider(%q) did not return the catalog cards of the provider", first.ProviderID)
	}
	if provider, ok := catalogs.LookupProvider(first.ProviderID); !ok || provider.ID != first.ProviderID {
		t.Fatalf("LookupProvider(%q) = (%q), %v", first.ProviderID, provider.ID, ok)
	}
}

// TestEmbeddedToolCatalog loads the embedded builtin tool manifest catalog and
// checks it against the tree and the generated counts: 44 package records
// equal the packages/builtin-tool-* directories, 43 packages carry at least
// one manifest, 50 manifest objects with 49 distinct identifiers, every
// manifest has a non-empty identifier and api list, and builtin-tool-claude-code
// carries zero manifests.
func TestEmbeddedToolCatalog(t *testing.T) {
	catalog := catalogs.BuiltinTools
	if catalog == nil {
		t.Fatal("catalogs.BuiltinTools is nil")
	}

	if got, want := len(catalog.Packages), wantToolPackages; got != want {
		t.Fatalf("len(catalogs.BuiltinTools.Packages) = %d, want %d", got, want)
	}
	if got, want := catalog.Counts.Packages, wantToolPackages; got != want {
		t.Fatalf("BuiltinTools.Counts.Packages = %d, want %d", got, want)
	}
	if got, want := catalogs.ToolPackageCount, wantToolPackages; got != want {
		t.Fatalf("catalogs.ToolPackageCount = %d, want %d", got, want)
	}

	treePackages := treeBuiltinToolPackages(t)
	if got, want := len(treePackages), wantToolPackages; got != want {
		t.Fatalf("tree has %d packages/builtin-tool-* package directories, want %d", got, want)
	}
	catalogPackages := make([]string, len(catalog.Packages))
	for i, pkg := range catalog.Packages {
		catalogPackages[i] = pkg.Package
	}
	if !reflect.DeepEqual(catalogPackages, treePackages) {
		t.Fatalf("embedded tool catalog packages = %v, tree packages/builtin-tool-* dirs = %v; regenerate the catalogs with: %s",
			catalogPackages, treePackages, catalogs.RegenerateCommand)
	}

	perPackage := make(map[string]int, len(catalog.Packages))
	identifiers := make(map[string]int)
	manifestPackages := 0
	manifestCount := 0
	for i, pkg := range catalog.Packages {
		if i > 0 && catalog.Packages[i-1].Package >= pkg.Package {
			t.Fatalf("tool packages are not strictly sorted at %q after %q", pkg.Package, catalog.Packages[i-1].Package)
		}
		if got, want := pkg.Path, "packages/"+pkg.Package; got != want {
			t.Fatalf("package %s has path %q, want %q", pkg.Package, got, want)
		}
		perPackage[pkg.Package] = len(pkg.Manifests)
		if len(pkg.Manifests) > 0 {
			manifestPackages++
		}

		previousKey := ""
		for j, manifest := range pkg.Manifests {
			manifestCount++
			identifiers[manifest.Identifier]++
			if manifest.ExportName == "" {
				t.Fatalf("manifest %d of %s has an empty export name", j, pkg.Package)
			}
			if manifest.Identifier == "" {
				t.Fatalf("manifest %s of %s has an empty identifier", manifest.ExportName, pkg.Package)
			}
			if !strings.HasPrefix(manifest.Module, pkg.Path+"/src/") {
				t.Fatalf("manifest %s of %s has module %q outside the package src", manifest.ExportName, pkg.Package, manifest.Module)
			}
			key := manifest.ExportName + "\x00" + manifest.Module
			if j > 0 && previousKey >= key {
				t.Fatalf("manifests of %s are not sorted by export name at %s", pkg.Package, manifest.ExportName)
			}
			previousKey = key

			if !json.Valid(manifest.Manifest) {
				t.Fatalf("manifest %s of %s has invalid JSON", manifest.ExportName, pkg.Package)
			}
			var inner struct {
				API []struct {
					Description string `json:"description"`
					Name        string `json:"name"`
				} `json:"api"`
				Identifier string `json:"identifier"`
				Meta       struct {
					Title string `json:"title"`
				} `json:"meta"`
				Type string `json:"type"`
			}
			if err := json.Unmarshal(manifest.Manifest, &inner); err != nil {
				t.Fatalf("manifest %s of %s is not a JSON object: %v", manifest.ExportName, pkg.Package, err)
			}
			if inner.Identifier != manifest.Identifier {
				t.Fatalf("manifest %s of %s has inner identifier %q, want %q", manifest.ExportName, pkg.Package, inner.Identifier, manifest.Identifier)
			}
			if len(inner.API) == 0 {
				t.Fatalf("manifest %s of %s has an empty api list", manifest.ExportName, pkg.Package)
			}
			for k, api := range inner.API {
				if api.Name == "" {
					t.Fatalf("manifest %s of %s api[%d] has an empty name", manifest.ExportName, pkg.Package, k)
				}
				if api.Description == "" {
					t.Fatalf("manifest %s of %s api[%d] has an empty description", manifest.ExportName, pkg.Package, k)
				}
			}
			if inner.Type != "builtin" {
				t.Fatalf("manifest %s of %s has type %q, want builtin", manifest.ExportName, pkg.Package, inner.Type)
			}
			if inner.Meta.Title == "" {
				t.Fatalf("manifest %s of %s has an empty meta title", manifest.ExportName, pkg.Package)
			}
		}
	}

	if manifestPackages != wantManifestPackages {
		t.Fatalf("packages with at least one manifest = %d, want %d", manifestPackages, wantManifestPackages)
	}
	if catalog.Counts.ManifestPackages != wantManifestPackages {
		t.Fatalf("BuiltinTools.Counts.ManifestPackages = %d, want %d", catalog.Counts.ManifestPackages, wantManifestPackages)
	}
	if catalogs.ToolManifestPackageCount != wantManifestPackages {
		t.Fatalf("catalogs.ToolManifestPackageCount = %d, want %d", catalogs.ToolManifestPackageCount, wantManifestPackages)
	}
	if manifestCount != wantToolManifests {
		t.Fatalf("manifest objects = %d, want %d", manifestCount, wantToolManifests)
	}
	if catalog.Counts.Manifests != wantToolManifests {
		t.Fatalf("BuiltinTools.Counts.Manifests = %d, want %d", catalog.Counts.Manifests, wantToolManifests)
	}
	if catalogs.ToolManifestCount != wantToolManifests {
		t.Fatalf("catalogs.ToolManifestCount = %d, want %d", catalogs.ToolManifestCount, wantToolManifests)
	}
	if len(identifiers) != wantDistinctIDs {
		t.Fatalf("distinct manifest identifiers = %d, want %d", len(identifiers), wantDistinctIDs)
	}
	if catalog.Counts.DistinctIdentifiers != wantDistinctIDs {
		t.Fatalf("BuiltinTools.Counts.DistinctIdentifiers = %d, want %d", catalog.Counts.DistinctIdentifiers, wantDistinctIDs)
	}
	if catalogs.ToolDistinctIdentifierCount != wantDistinctIDs {
		t.Fatalf("catalogs.ToolDistinctIdentifierCount = %d, want %d", catalogs.ToolDistinctIdentifierCount, wantDistinctIDs)
	}

	multiManifest := map[string]int{
		"builtin-tool-agent-signal": 4,
		"builtin-tool-claude-code":  0,
		"builtin-tool-goal":         3,
		"builtin-tool-skills":       2,
		"builtin-tool-webhook":      2,
	}
	singleManifest := 0
	for _, pkg := range catalog.Packages {
		want, special := multiManifest[pkg.Package]
		if !special {
			want = 1
		}
		if got := perPackage[pkg.Package]; got != want {
			t.Fatalf("package %s has %d manifests, want %d", pkg.Package, got, want)
		}
		if !special {
			singleManifest++
		}
	}
	if singleManifest != wantSingleManifestPackages {
		t.Fatalf("single-manifest packages = %d, want %d", singleManifest, wantSingleManifestPackages)
	}

	claudeCode, found := catalogs.LookupToolPackage("builtin-tool-claude-code")
	if !found {
		t.Fatal("builtin-tool-claude-code is missing from the embedded tool catalog")
	}
	if len(claudeCode.Manifests) != 0 {
		t.Fatalf("builtin-tool-claude-code has %d manifests, want 0 (no manifest is fabricated for it)", len(claudeCode.Manifests))
	}
	if got := catalogs.ToolManifestsByIdentifier("claude-code"); len(got) != 0 {
		t.Fatalf("ToolManifestsByIdentifier(\"claude-code\") = %d manifests, want 0", len(got))
	}

	goal, found := catalogs.LookupToolPackage("goal")
	if !found || len(goal.Manifests) != 3 {
		t.Fatalf("LookupToolPackage(\"goal\") = %d manifests, %v; want 3, true", len(goal.Manifests), found)
	}
	skills, found := catalogs.LookupToolPackage("builtin-tool-skills")
	if !found || len(skills.Manifests) != 2 {
		t.Fatalf("LookupToolPackage(\"builtin-tool-skills\") = %d manifests, %v; want 2, true", len(skills.Manifests), found)
	}
	skillManifests := catalogs.ToolManifestsByIdentifier("builtin-skills")
	if len(skillManifests) != 2 {
		t.Fatalf("ToolManifestsByIdentifier(\"builtin-skills\") = %d manifests, want 2", len(skillManifests))
	}
	skillModules := make(map[string]bool, len(skillManifests))
	for _, manifest := range skillManifests {
		if manifest.Identifier != "builtin-skills" {
			t.Fatalf("builtin-skills lookup returned manifest with identifier %q", manifest.Identifier)
		}
		skillModules[manifest.Module] = true
	}
	for _, module := range []string{
		"packages/builtin-tool-skills/src/manifest.desktop.ts",
		"packages/builtin-tool-skills/src/manifest.ts",
	} {
		if !skillModules[module] {
			t.Fatalf("builtin-skills manifest from %s is missing", module)
		}
	}

	assertSHA256Hex(t, "BuiltinTools.SourceFingerprint", catalog.SourceFingerprint)
	if catalog.SourceFingerprint != catalogs.CatalogSourceFingerprint {
		t.Fatalf("BuiltinTools.SourceFingerprint = %q, want CatalogSourceFingerprint %q; regenerate the catalogs with: %s",
			catalog.SourceFingerprint, catalogs.CatalogSourceFingerprint, catalogs.RegenerateCommand)
	}
}
