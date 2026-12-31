// Package trpc provides the generated inventory of LobeHub's lambda tRPC
// procedures and a Go client for calling them with superjson.
//
// The procedure inventory (inventory.gen.json, embedded in the binary by
// inventory.gen.go) is generated from the zod input schemas of the lambda
// router in apps/server/src/routers/lambda. Regenerate it from the repository
// root with:
//
//	NODE_ENV=test bun scripts/native/gen-trpc.ts
//
// router_source.sha256 records the fingerprint of the router sources the
// inventory was generated from: for every .ts file under
// apps/server/src/routers/lambda, packages/trpc/src/lambda,
// packages/business-server/src/lambda-routers and selfhosted/server/routers,
// sorted by its repository-relative path, the hash receives the path bytes, a
// NUL byte, the file bytes, and a NUL byte. The drift test in this package
// rewrites the same hash from the repository root and fails when it differs
// from the record.
//
// The client speaks tRPC's HTTP transport with the superjson transformer:
// queries use GET with URL-encoded superjson input, mutations use POST with a
// superjson JSON body, results are decoded from the superjson envelope
// (including Date and undefined meta values), and tRPC error envelopes are
// mapped to *Error.
package trpc
