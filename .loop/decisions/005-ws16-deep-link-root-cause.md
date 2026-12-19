# 005 — WS-16: deep links bounce to `/` because the proxy matcher skips the slug, and URL→scope sync is not mounted

Status: accepted — 2026-12-19
Feature: F-008

## Context

WS-16 (T-37, canceled 2026-12-05 before investigation) reported: hard reload of a
`/{slug}` workspace URL redirects to `/` in the dev environment. Investigated on
`main` @ `505e4da367` (overlay merged, 2.3.9 + Git skill sync):

1. **The Next proxy matcher is a literal allowlist.** `src/proxy.ts` exports
   `config.matcher` as explicit root paths (`/agent`, `/settings(.*)`, `/invite/(.*)`, …).
   An arbitrary workspace slug — `/team-a`, `/team-a/agent/inbox` — matches none of
   them, so Next skips the middleware. Nothing in `src/app` matches the path either
   (every non-Next route is served by the `/spa/[variants]/[[...path]]` handler behind a
   middleware rewrite), so Next renders `src/app/not-found.tsx`, which calls
   `redirect('/')`. This is not dev-only: the same proxy.ts serves the production build.
2. **`useWorkspaceUrlSync` has no production mount.** The hook that reconciles a
   `/{slug}` URL with the workspace store (`src/features/Workspace/useWorkspaceUrlSync.ts`)
   is imported only by tests. Its upstream caller is the cloud business overlay; the OSS
   stub `src/business/client/BusinessGlobalProvider.tsx` just returns `children`. A deep
   link that gets past the middleware therefore loads with the store in personal mode
   (or on a stale persisted workspace) unless the user explicitly switched in this tab.

## Decision

F-008 fixes both, behind the existing seams:

1. `src/proxy.ts`: add one negative-lookahead matcher entry that matches slug-shaped
   paths while excluding the backend and static prefixes (`api`, `trpc`, `webapi`, `oidc`,
   `oauth`, `_next`, `_spa`, `_spa-auth`, `_spa-share`, `_spa-workbench`, `f/`, `market/`,
   `assets` …) and any path carrying a file extension. The existing `defaultMiddleware`
   already rewrites any non-Next route to `/spa/<variants>/<path>`, so no handler logic
   changes. This is a justified non-re-export upstream edit: one matcher entry, recorded
   in `docs/selfhosted/SELFHOSTED.md`.
2. `selfhosted/client/BusinessGlobalProvider.tsx`: calls `useWorkspaceUrlSync()` and
   renders its children; `src/business/client/BusinessGlobalProvider.tsx` becomes a
   one-line re-export (`export { default } from '@/selfhosted/client/BusinessGlobalProvider'`).
   The provider sits inside the router root (`RouterRoot`), so `useLocation`/`useNavigate`
   resolve for both the web and desktop routers.

Regression tests, both red on the base:
- matcher coverage for `/team-a` and `/team-a/agent/inbox` (evaluated with
  `path-to-regexp`, the matcher engine Next uses) plus the reserved exclusions
  (`/api/x`, `/trpc/x`, `/_next/...`, `/_spa/...`, `/f/id`, `/market/...`, `/favicon.ico`);
- a provider-level test that rendering at `/team-a/agent/inbox` activates the matching
  workspace store id and the `X-Workspace-Id` request header.

## Consequences

- Two upstream files join the inventory (`src/proxy.ts` and
  `src/business/client/BusinessGlobalProvider.tsx`); SELFHOSTED.md 40 → 42 files.
- Workspace deep links work on hard reload and paste in a fresh session; personal routes
  are unchanged (reserved roots still route to the SPA as before).
- Rebase risk is small and documented: the matcher list and the provider stub change
  upstream occasionally.

## Alternatives

- Add a `[workspaceSlug]` Next page that rewrites — duplicates the middleware and adds an
  upstream route the cloud build does not have.
- Rely on the persisted `localStorage` active workspace id — fails for a pasted link in a
  fresh browser and contradicts "URL is the source of truth".
- Document as a dev-only limitation — rejected on 2026-12-18: the user needs deep link
  shares to work, and the not-found redirect exists in the production code path too.

## Revisit if

- Upstream mounts `useWorkspaceUrlSync` itself or broadens the proxy matcher: drop the
  corresponding piece and keep the tests.
