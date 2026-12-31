// Package api holds the Go client for LobeHub's REST v1 API generated from
// packages/openapi/openapi.yml.
//
// Each OpenAPI tag is generated into its own package under internal/api/<tag>
// by scripts/native/gen-openapi.sh, which also writes openapi.sha256, the hash
// of the spec the client was built from. The tests in this package check that
// the committed client still matches the spec and exercise a generated
// operation against an httptest server.
package api
