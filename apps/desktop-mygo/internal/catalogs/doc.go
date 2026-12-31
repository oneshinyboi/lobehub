// Package catalogs provides the embedded LobeHub catalogs for the native
// desktop app: the model-bank catalog (the default model list and the default
// provider cards) and the builtin tool catalog (one record per
// packages/builtin-tool-* package holding the BuiltinToolManifest objects the
// package exports).
//
// Both catalogs are committed JSON assets embedded in the binary with
// go:embed (model_catalog.gen.json and tool_catalog.gen.json), so the app can
// read them with no network, no node_modules and no server. Regenerate them
// from the repository root with:
//
//	bun scripts/native/gen-catalogs.ts
//
// catalog_sources.sha256 records the fingerprint of the catalog sources the
// assets were generated from: for every file under packages/model-bank/src and,
// for every packages/builtin-tool-* package directory (a packages/ directory
// with the prefix and a package.json), every file under its src plus its
// package.json — sorted by repository-relative path, the hash receives the
// path bytes, a NUL byte, the file bytes, and a NUL byte. The drift test in
// this package re-hashes the same inputs from the repository root and fails
// when the fingerprint differs or the builtin-tool package set changed.
package catalogs
