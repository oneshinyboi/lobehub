# 007 — Docker pages hang and 500 after F-008: the slug catch-all matcher also matches Next's own rewrite targets

Status: accepted — 2026-12-19
Feature: F-010

## Context

Deploying v2.3.9-fork.4 (`36eff760eb`) to the Docker stack (chat.veryshiny.net, Portainer stack 107,
container `lobehub`) made every page hang about 30 s and then return `Internal Server Error`; the
server log repeats:

```
Failed to proxy http://127.0.0.1:3210/spa/en-US__0 Error: socket hang up
Failed to proxy http://127.0.0.1:3210/spa-auth/en-US/oauth/consent/... Error: socket hang up
Failed to proxy http://127.0.0.1:3210/spa/en-US__0/agent/agt_fbiyakkERQzE/tpc_... Error: socket hang up
```

The server itself boots fine (migrations pass, Next.js 16.3.8 ready on 3210, gateway started).
fork.2 (re-deployed as the rollback) works.

Mechanism:

1. The Docker image sets `MIDDLEWARE_REWRITE_THROUGH_LOCAL=1` (Dockerfile line 165). In
   `src/libs/next/proxy/define-config.ts` the middleware then rewrites every page request to the
   absolute URL `http://127.0.0.1:${PORT || 3210}<path>`, so Next's router proxies the rewritten
   request over HTTP back to the same server — a fresh request that goes through the middleware
   matcher again.
2. F-008 added the slug catch-all `config.matcher` entry in `src/proxy.ts`. Its negative lookahead
   excluded `_spa`, `_spa-auth`, `_spa-share`, `_spa-workbench` (leading underscore) — names that do
   not exist. The real internal Next routes are `src/app/spa`, `src/app/spa-auth`, `src/app/spa-share`
   and `src/app/spa-workbench`, and the middleware rewrites to `/spa/<variants><path>`,
   `/spa-auth/<locale><path>`, `/spa-share/<locale><path>`, `/spa-workbench/<locale><path>`
   (e.g. `/spa/en-US__0`, `/spa-auth/en-US/signin`).
3. So after F-008 every rewrite target re-enters the middleware: `/spa/en-US__0` matches the
   catch-all, `defaultMiddleware` treats it as an SPA route, rewrites again to
   `/spa/en-US__0/spa/en-US__0`, proxies to itself, and so on until the proxy socket dies
   (`socket hang up` after the 30 s proxy timeout) and Next answers 500.
4. Serialized route-variant prefixes (`/en-US__0/...`, `/zh-CN__1/...`, `/ar__0/...`) also match the
   catch-all, so the `nextjsOnlyRoutes` rewrite (`/${route}<path>`) has the same re-entry problem.
5. In dev / non-Docker (`MIDDLEWARE_REWRITE_THROUGH_LOCAL` unset) the rewrite is an internal path
   rewrite without HTTP re-entry, which is why F-008's unit tests and local dev never saw the loop.

Verified with a temporary probe against the real middleware (env `MIDDLEWARE_REWRITE_THROUGH_LOCAL=1`):
every `x-middleware-rewrite` target returned by `middleware()` —
`/spa/en-US__0`, `/spa-auth/en-US/signin?hl=en-US`, `/spa/en-US__0/agent/agt_1`,
`/spa/en-US__0/team-a/agent/inbox`, `/spa-share/en-US/share/t/topic-1`,
`/spa-workbench/en-US/verify/run-1` — is matched by the catch-all entry, and `/en-US__0/signin`
is matched too.

## Decision

F-010 extends the negative lookahead of the same catch-all entry in `src/proxy.ts` to exclude:

- the four internal SPA route prefixes `spa`, `spa-auth`, `spa-share`, `spa-workbench`
  (each with a `(?:/|$)` boundary), and
- serialized route-variant prefixes `(?:[a-z]{2}(?:-[A-Z]{2})?)__[01](?:/|$)` (covers the 18
  locales × `0|1`).

The `_spa*` exclusions and all other exclusions stay. Verified with path-to-regexp `parse` +
`tokensToRegexp`: `/spa`, `/spa/en-US__0`, `/spa-auth/en-US/signin`, `/spa-share/...`,
`/spa-workbench/...`, `/en-US__0/signin`, `/zh-CN__1/agent/x`, `/ar__0/x` are no longer matched;
`/team-a`, `/team-a/agent/inbox`, `/team-a/settings/members` still match; `/api/chat` still does not.

The regression test extends `selfhosted/__tests__/proxySlugMatcher.test.ts` (red on base) with the
real internal paths, the variant paths, and the property that every `x-middleware-rewrite` target
from `middleware()` is NOT matched by `config.matcher`. The `src/proxy.ts` justification in
`docs/selfhosted/SELFHOSTED.md` is corrected to the real route names and the variant exclusion.

## Consequences

- Docker deployment works again: rewrite targets skip middleware and land on the `/spa*` route
  handlers; deep links still work (slug catch-all unchanged).
- No change to middleware logic, route handlers, Dockerfile or workflows; `src/proxy.ts` remains a
  one-entry matcher edit plus a corrected justification.
- A new release (2.3.9-fork.5) must be cut and deployed. fork.3 (markdown/attention error) and
  fork.4 (this proxy loop) are broken and should not be used.

## Alternatives

- Drop the catch-all matcher (revert WS-16): deep links bounce to `/` again — WS-16 is an explicit
  requirement.
- Short-circuit inside `defaultMiddleware` when the pathname is already an internal rewrite target:
  edits the upstream middleware logic, and the catch-all would still keep the extra middleware
  work; the matcher is the right layer.
- Enumerate the 18 variant locales explicitly in the lookahead: longer and drifts when locales
  change.

## Revisit if

- Upstream changes the internal SPA route names or the route-variants serialization: update the
  lookahead and the tests.
- Upstream ships its own slug matcher: drop ours.
