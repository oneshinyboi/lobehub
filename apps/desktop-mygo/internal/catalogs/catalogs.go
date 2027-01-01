package catalogs

import (
	"encoding/json"
	"fmt"
	"strings"
)

// RegenerateCommand regenerates the embedded catalogs from the TypeScript
// sources. Run it from the repository root.
const RegenerateCommand = "bun scripts/native/gen-catalogs.ts"

// SourceHashFile records the sha256 fingerprint of the catalog sources the
// embedded assets were generated from.
const SourceHashFile = "catalog_sources.sha256"

// ModelCatalogCounts summarizes the embedded model-bank catalog.
type ModelCatalogCounts struct {
	Models    int `json:"models"`
	Providers int `json:"providers"`
}

// ToolCatalogCounts summarizes the embedded builtin tool manifest catalog.
type ToolCatalogCounts struct {
	DistinctIdentifiers int `json:"distinctIdentifiers"`
	ManifestPackages    int `json:"manifestPackages"`
	Manifests           int `json:"manifests"`
	Packages            int `json:"packages"`
}

// ModelCard is one model of the model-bank default model list
// (LOBE_DEFAULT_MODEL_LIST).
type ModelCard struct {
	ID          string `json:"id"`
	ProviderID  string `json:"providerId"`
	DisplayName string `json:"displayName"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	// ContextWindowTokens is the model's context window in tokens as the
	// model-bank card states it; 0 when the card states none.
	ContextWindowTokens int `json:"contextWindowTokens"`
	// Raw is the complete card JSON as generated from model-bank.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON decodes the typed fields and keeps the complete card JSON.
func (m *ModelCard) UnmarshalJSON(data []byte) error {
	type plain ModelCard
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*m = ModelCard(decoded)
	m.Raw = append(json.RawMessage(nil), data...)
	return nil
}

// ProviderCard is one provider card of the model-bank default provider list
// (getDefaultModelProviderList()).
type ProviderCard struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Enabled     bool   `json:"enabled"`
	// Raw is the complete card JSON as generated from model-bank.
	Raw json.RawMessage `json:"-"`
}

// UnmarshalJSON decodes the typed fields and keeps the complete card JSON.
func (p *ProviderCard) UnmarshalJSON(data []byte) error {
	type plain ProviderCard
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*p = ProviderCard(decoded)
	p.Raw = append(json.RawMessage(nil), data...)
	return nil
}

// ToolManifest is one BuiltinToolManifest exported by a builtin-tool package.
type ToolManifest struct {
	// ExportName is the name the module exports the manifest under.
	ExportName string `json:"exportName"`
	// Identifier is the manifest's tool identifier.
	Identifier string `json:"identifier"`
	// Manifest is the complete BuiltinToolManifest JSON.
	Manifest json.RawMessage `json:"manifest"`
	// Module is the repository-relative module that exports the manifest.
	Module string `json:"module"`
}

// ToolPackage is one packages/builtin-tool-* package record: its directory
// name and the BuiltinToolManifest objects the package exports. A package
// that exports no manifest (builtin-tool-claude-code) has an empty list.
type ToolPackage struct {
	Manifests []ToolManifest `json:"manifests"`
	Package   string         `json:"package"`
	Path      string         `json:"path"`
}

// ModelCatalog is the embedded model-bank catalog: the default model list and
// the default provider cards.
type ModelCatalog struct {
	Counts            ModelCatalogCounts `json:"counts"`
	Models            []ModelCard        `json:"models"`
	Providers         []ProviderCard     `json:"providers"`
	SourceFingerprint string             `json:"sourceFingerprint"`
}

// ToolCatalog is the embedded builtin tool manifest catalog: one package
// record for every packages/builtin-tool-* package, sorted by directory name.
type ToolCatalog struct {
	Counts            ToolCatalogCounts `json:"counts"`
	Packages          []ToolPackage     `json:"packages"`
	SourceFingerprint string            `json:"sourceFingerprint"`
}

// ModelBank holds the embedded model-bank catalog: 2,040 model cards and 91
// provider cards at the base the assets were generated from.
var ModelBank = mustLoadModelCatalog(generatedModelCatalogJSON)

// BuiltinTools holds the embedded builtin tool manifest catalog: 44 package
// records, 43 of them manifest-bearing, 50 manifests with 49 distinct
// identifiers at the base the assets were generated from.
var BuiltinTools = mustLoadToolCatalog(generatedToolCatalogJSON)

var (
	modelsByKey        = indexModels(ModelBank.Models)
	modelsByProvider   = indexModelsByProvider(ModelBank.Models)
	providersByID      = indexProviders(ModelBank.Providers)
	toolPackagesByName = indexToolPackages(BuiltinTools.Packages)
	toolManifestsByID  = indexToolManifests(BuiltinTools.Packages)
)

func mustLoadModelCatalog(data []byte) *ModelCatalog {
	var catalog ModelCatalog
	if err := json.Unmarshal(data, &catalog); err != nil {
		panic(fmt.Sprintf("catalogs: invalid embedded model catalog: %v", err))
	}
	if len(catalog.Models) == 0 || len(catalog.Providers) == 0 {
		panic("catalogs: embedded model catalog is empty")
	}
	return &catalog
}

func mustLoadToolCatalog(data []byte) *ToolCatalog {
	var catalog ToolCatalog
	if err := json.Unmarshal(data, &catalog); err != nil {
		panic(fmt.Sprintf("catalogs: invalid embedded tool catalog: %v", err))
	}
	if len(catalog.Packages) == 0 {
		panic("catalogs: embedded tool catalog is empty")
	}
	return &catalog
}

func modelKey(providerID, id string) string {
	return providerID + "\x00" + id
}

func indexModels(models []ModelCard) map[string]ModelCard {
	index := make(map[string]ModelCard, len(models))
	for _, model := range models {
		index[modelKey(model.ProviderID, model.ID)] = model
	}
	return index
}

func indexModelsByProvider(models []ModelCard) map[string][]ModelCard {
	index := make(map[string][]ModelCard)
	for _, model := range models {
		index[model.ProviderID] = append(index[model.ProviderID], model)
	}
	return index
}

func indexProviders(providers []ProviderCard) map[string]ProviderCard {
	index := make(map[string]ProviderCard, len(providers))
	for _, provider := range providers {
		index[provider.ID] = provider
	}
	return index
}

func indexToolPackages(packages []ToolPackage) map[string]ToolPackage {
	index := make(map[string]ToolPackage, len(packages))
	for _, pkg := range packages {
		index[pkg.Package] = pkg
	}
	return index
}

func indexToolManifests(packages []ToolPackage) map[string][]ToolManifest {
	index := make(map[string][]ToolManifest)
	for _, pkg := range packages {
		for _, manifest := range pkg.Manifests {
			index[manifest.Identifier] = append(index[manifest.Identifier], manifest)
		}
	}
	return index
}

// LookupModel returns the model-bank model card of providerID with the given
// model id.
func LookupModel(providerID, id string) (ModelCard, bool) {
	model, ok := modelsByKey[modelKey(providerID, id)]
	return model, ok
}

// ModelsByProvider returns the model-bank model cards of providerID in
// catalog order.
func ModelsByProvider(providerID string) []ModelCard {
	models := modelsByProvider[providerID]
	if len(models) == 0 {
		return nil
	}
	return append([]ModelCard(nil), models...)
}

// LookupProvider returns the model-bank provider card with the given id.
func LookupProvider(id string) (ProviderCard, bool) {
	provider, ok := providersByID[id]
	return provider, ok
}

// LookupToolPackage returns the record of a packages/builtin-tool-* package.
// It accepts the directory name ("builtin-tool-a2ui") or the short name
// ("a2ui").
func LookupToolPackage(name string) (ToolPackage, bool) {
	if pkg, ok := toolPackagesByName[name]; ok {
		return pkg, true
	}
	if !strings.HasPrefix(name, "builtin-tool-") {
		pkg, ok := toolPackagesByName["builtin-tool-"+name]
		return pkg, ok
	}
	return ToolPackage{}, false
}

// ToolManifestsByIdentifier returns every embedded manifest with the given
// identifier in catalog (package then export) order. More than one manifest
// can share an identifier: builtin-tool-skills exports builtin-skills from
// both src/manifest.ts and src/manifest.desktop.ts.
func ToolManifestsByIdentifier(identifier string) []ToolManifest {
	manifests := toolManifestsByID[identifier]
	if len(manifests) == 0 {
		return nil
	}
	return append([]ToolManifest(nil), manifests...)
}
