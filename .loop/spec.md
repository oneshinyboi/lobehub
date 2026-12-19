# lobehub-fork — spec: self-hosted workspace epic

Completed before this spec: GitHub skill sync (F-001–F-006, `.loop/design/skill-git-sync.md`,
`.loop/decisions/001`–`003`). It stays on `main` and must keep working.

## Outcome

After this ships, Diamond can use the self-hosted LobeHub with other people in a shared
workspace — invite someone by link, accept as that account, work inside the
member-/admin-only and shared/private rules, manage members, teams and the audit log — on
`main` at 2.3.9 with the `feat/workspace-phase-0` overlay merged and isolated, and the
GitHub skill sync working in personal mode and scoped to a workspace.

## Users

- Diamond, owner/admin, on the self-hosted instance.
- Other humans invited into a workspace (admin / member / viewer).
- Diamond in personal mode: everything he has today keeps working unchanged.

## Constraints

- Fork rule: everything lands on `main` via the loop; one feature in flight.
- The overlay's invariants I1–I8 (`docs/selfhosted/CONTEXT.md`) stay binding: overlay code
  lives in `selfhosted/`, upstream files gain only one-line re-exports and are listed in
  `docs/selfhosted/SELFHOSTED.md`, no new dependencies, no schema or migration changes.
- The overlay keeps its 35-commit history: integration is a merge of
  `feat/workspace-phase-0` (`f2bb3d9ccc`) into `main`, not a rebase or a rewrite.
- Every workspace-scoped procedure refuses a foreign workspace — the WS-6 cross-workspace
  matrix is the gate, including the routers added upstream since 2.3.6 (`agentInbox`,
  `agentSkillRegistry`).
- The GitHub skill sync (F-001–F-006) is unchanged and its suites keep passing.
- New user-facing strings ship en-US and zh-CN by hand.

## Non-goals

- Contacts, Channels, DMs, billing, credits, subscriptions, workspace API keys.
- `feat/workspace-phase-1`.
- Schema changes, new dependencies, or a second workspace schema.
- Deploy automation: the release stays the manual workflow, deployment stays a human action.

## Assumptions (answered 2026-12-18)

- A1 — "Works well with Git skill sync" means full workspace-scoped sync: a workspace admin
  can mint a workspace-scoped token, a push updates the workspace's installed skills,
  deliveries are scoped to that workspace, non-admins are refused, another workspace sees
  nothing; personal mode unchanged.
- A2 — The overlay reaches `main` by a merge commit through the loop (no rebase), then all
  follow-up features land on `main`.
- A3 — WS-16 is in scope and deep links must work: when a workspace `/{slug}` URL is
  hard-reloaded or pasted, the app shall stay on that workspace URL instead of landing
  on `/` (confirmed 2026-12-18). Fixed in the overlay with a regression test that fails
  before; a dev-only root cause still needs proof that the shipped build is unaffected.
- A4 — The loop stops at verified `main`, a two-account product checklist and
  release/rollout notes; the release + deploy is Diamond's; the two-account pass runs on
  the deployed build.

## Acceptance (epic, from "Finish the self-hosted workspace epic")

- Product pass: create a workspace; invite a second account by link; accept as that
  account; member-only and admin-only behaviour; shared and private visibility; members,
  teams and audit-log pages with real data; personal mode unchanged; hard reload and
  pasted workspace link.
- Deployment: verify the final SHA and overlay inventory after any WS-16 fix; verify
  Onlyboxes credential injection and the custom build; decide `main` release vs
  staging-only trial.
- Clean finish: no runner, server or worktree left alive.

## Features (planned; only the next one is contracted)

- F-007 Merge the workspace overlay onto `main` (2.3.9 + Git skill sync). DONE — 505e4da367.
- F-008 WS-16 — make workspace deep links survive hard reload / paste: the Next proxy
  matcher must cover `/{slug}` paths and `useWorkspaceUrlSync` must be mounted globally
  (`.loop/decisions/005-ws16-deep-link-root-cause.md`). DONE — b2933aad78.
- Workspace-scoped Git skill sync — verified end-to-end 2026-12-19; no gap, no contract
  (`.loop/design/release-and-product-pass.md`).
- F-009 Product-pass finding 1 — v2.3.9-fork.3 renders `Expected a handler with the
  attention API` on every message (desktop + Docker): pnpm's `mdast-util-to-markdown: 2.1.2`
  pin leaks into the CJK extension after `remark-cjk-friendly@2.3.5` made mdast a peer.
  Fix: pin `remark-cjk-friendly: 2.3.4` in the root `pnpm-workspace.yaml` overrides, add a
  resolution regression test, list the file in SELFHOSTED.md
  (`.loop/decisions/006-markdown-cjk-dependency-regression.md`). DONE — f82e2d0ebc.
- F-010 Product-pass finding 2 — v2.3.9-fork.4 in Docker hangs then returns 500: the
  F-008 catch-all matcher also matches the middleware's own rewrite targets (`/spa*` are
  the real routes, the lookahead excluded `_spa*`; variant prefixes `en-US__0` too), so
  with `MIDDLEWARE_REWRITE_THROUGH_LOCAL=1` every rewrite re-enters the middleware and
  loops (`Failed to proxy http://127.0.0.1:3210/spa/... socket hang up`). Fix: exclude
  the real internal prefixes + variant prefixes in `src/proxy.ts`, extend the matcher
  tests, fix the SELFHOSTED.md justification
  (`.loop/decisions/007-proxy-matcher-spa-rewrite-loop.md`). DONE — 71d4d5e98c
  (a2 candidate b3124cbcc146 rebased onto the moved main; re-verified PASS).
- F-011 Product-pass finding 3 — v2.3.9-fork.5 desktop: switching to a workspace flickers
  and lands back in Personal; creating a workspace doesn't land in it either. The shell
  navigates the frozen root router (useSwitchWorkspace / CreateWorkspaceModal use
  react-router useNavigate instead of useWorkspaceAwareNavigate), and useWorkspaceUrlSync
  re-runs on an activeId-only change and reads the stale personal tab URL → silent
  switchToPersonal. Fix: use the app's workspace-aware navigation in both shell call sites,
  drop activeId from the URL-sync effect deps (read current id at run time), add desktop
  regression tests, add useWorkspaceUrlSync.ts to SELFHOSTED.md
  (`.loop/decisions/008-desktop-workspace-switch-reverts.md`).
- F-012 Product-pass finding 4a — workspace settings → General is blank (`WorkspaceGeneral`
  is the OSS `() => null` stub) though `workspace.update` / `checkSlugAvailable` /
  `getById` and the `workspace.general.*` locale keys exist. Fix: selfhosted Workspace
  General page (name + URL/slug edit with availability + confirm, role, workspace ID),
  re-exported from the stub (`.loop/decisions/009-workspace-settings-empty-pages.md`).
- F-013 Product-pass finding 4b — workspace settings → Notifications and the whole
  Subscription group (Plans, Usage, Credits, Budget, Billing) are blank cloud-only stubs.
  Fix: gate the Subscription group and the workspace Notification item with
  `enableBusinessFeatures` in `useCategory.tsx`, update its test
  (`.loop/decisions/009-workspace-settings-empty-pages.md`).
- F-014 Product-pass finding 5 — mobile/PWA has no in-app way into a workspace:
  the switcher only lives in the desktop user-panel popover; the mobile Me page
  lists no workspaces. Fix: selfhosted `useMobileWorkspaceCells` hook returned
  through the existing `useBusinessMeCells` business seam: Personal + one cell
  per workspace (avatar + name, explicit switch) + Create workspace, trailing
  divider, same locale keys as the desktop switcher
  (`.loop/decisions/010-mobile-workspace-switcher.md`).
- F-015+ Product-pass fixes — one contract per finding. Open until the deployed pass.
- Deployment — verified `main` + two-account checklist + release/rollout notes:
  `.loop/design/release-and-product-pass.md`. RELEASED 2026-12-19: v2.3.9-fork.3 (`2002057662`,
  broken Markdown), v2.3.9-fork.4 (`36eff760eb`, broken Docker proxy loop), **v2.3.9-fork.5**
  (`243daee71c`, deployed — Markdown + Docker proxy loop fixed); product pass in progress.

## Design and decisions

- `.loop/design/selfhosted-workspace.md`
- `.loop/decisions/004-workspace-epic-integration.md`
- `.loop/decisions/005-ws16-deep-link-root-cause.md`
- `.loop/decisions/006-markdown-cjk-dependency-regression.md`
- `.loop/decisions/007-proxy-matcher-spa-rewrite-loop.md`
- `.loop/decisions/008-desktop-workspace-switch-reverts.md`
- `.loop/decisions/009-workspace-settings-empty-pages.md`
- `.loop/decisions/010-mobile-workspace-switcher.md`
- `docs/selfhosted/CONTEXT.md`, `REVIEW.md`, `SELFHOSTED.md` (on `feat/workspace-phase-0`,
  carried onto `main` by F-007)
