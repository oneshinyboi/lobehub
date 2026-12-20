# Release and two-account product pass — self-hosted workspace epic

Status 2026-12-20: released **v2.3.9-fork.8** (run 50585805846, tag on `b0a1c27a49`; contains
F-015 `e8077cd20b`, F-016 `d734aadc46`, F-017 `058dd8f681`, F-018 `ba9ebd8907`, F-019 `ce0e771a1e`,
F-020 `bdfff198f6`). fork.7 (`fc2d9b8b98`) shipped F-012..F-014; fork.6 (`b129440c26`) shipped
F-011; fork.5 (`243daee71c`) was the product-pass build. Do not use fork.3 / fork.4 (broken, see below).

## Release cut — 2026-12-19

- Pushed `main` `5967162e0a..2002057662` (47 commits: the overlay merge `505e4da367`,
  F-008 `b2933aad78`, loop commits, this doc).
- Manual Release (Desktop + Docker), channel `stable`, version derived `2.3.9-fork.3`: all jobs
  green (~23 min). GitHub release (not prerelease) with AppImage, tar.gz, rpm, deb, snap.
- Docker: `diamondcoder295/lobehub:2.3.9-fork.3` (linux/amd64 + linux/arm64 manifest) and
  `:latest` updated.

## Release history after fork.3 — 2026-12-19

- **v2.3.9-fork.4** — run [50462633127](https://github.com/oneshinyboi/lobehub/actions/runs/50462633127),
  tag on `36eff760eb` (includes F-009 `f82e2d0ebc`, the `remark-cjk-friendly: 2.3.4` pin).
  Fixed the Markdown `attention` render error on the desktop build, but in Docker every page
  hung ~30 s then returned 500 (`Failed to proxy http://127.0.0.1:3210/spa/... socket hang up`):
  the F-008 catch-all matcher also matched the middleware's own `/spa*` / `/spa-auth*` /
  `/spa-share*` / `/spa-workbench*` rewrite targets (and `/en-US__0` variant prefixes) under
  `MIDDLEWARE_REWRITE_THROUGH_LOCAL=1`, looping. Deployed to stack 107, reverted to fork.2.
  **Broken — do not use.**
- **v2.3.9-fork.6** — run [50530139251](https://github.com/oneshinyboi/lobehub/actions/runs/50530139251),
  built from `b129440c26` (F-011 `d7b2027e24`: desktop workspace switch + create modal use the
  active tab's navigator, URL sync ignores activeId-only changes). Fixes product-pass finding 3.
  Gotcha: main moved while the ~25 min build ran (F-012 landed + ledger commit), so the
  workflow-created tag pointed at `38a2c114f0` (includes F-012) while the image/AppImage were
  built from the run's `github.sha` `b129440c26` — the tag was re-pointed to `b129440c26`.
  Do not commit to main while a release is building (or re-point the tag afterwards).
  F-012 (`7c62ec951a`, workspace General page) is **not** in fork.6; it ships in the next build.
- **v2.3.9-fork.7** — run [50534954136](https://github.com/oneshinyboi/lobehub/actions/runs/50534954136),
  tag on `fc2d9b8b98` (the run's `github.sha`; main did not move during the build).
  Contains F-012 `7c62ec951a` (workspace settings → General: name, URL/slug, role, ID),
  F-013 `001e4a3812` (workspace settings hides the blank Notifications + Subscription tabs)
  and F-014 `aa5ae71e84` (mobile/PWA Me page workspace switcher). Docker
  `diamondcoder295/lobehub:2.3.9-fork.7` + `:latest`, AppImage/Release published
  2026-12-19T20:43Z, all 7 jobs green (~25 min). **Deploy this one** next.
- **v2.3.9-fork.8** — run [50585805846](https://github.com/oneshinyboi/lobehub/actions/runs/50585805846),
  tag on `b0a1c27a49` (the run's `github.sha`; main did not move during the build).
  Contains the Forgejo skill backend — F-015 `e8077cd20b` (import by URL), F-016 `d734aadc46`
  (Forgejo push webhook / Git skill sync), F-017 `058dd8f681` (Git sync page Forgejo wiring),
  F-018 `ba9ebd8907` (default-branch tracking for bare-URL imports), F-019 `ce0e771a1e`
  (Skills page From Forgejo installed group) — plus F-020 `bdfff198f6` (owner-only delete
  workspace on workspace settings → General). Docker `diamondcoder295/lobehub:2.3.9-fork.8` +
  `:latest`, AppImage/Release published 2026-12-20T05:46Z, all 7 jobs green (~24 min).
  **Deploy this one** next.

## Product pass — progress 2026-12-19 (browser, chat.veryshiny.net on fork.5)

Passed so far on the deployed fork.5:
- Create workspace (`team-a`) ✓; switcher lists it ✓.
- Invite the second account by link, accept signed-in ✓ (browser); member lands in the
  workspace and sees shared content ✓.
- Shared agent created from the primary account is visible to the second account ✓;
  opened it from the second account through the agent link ✓.
- Personal/private agents are not accessible from the other account ✓.

Confirmed on fork.7 (Diamond, 2026-12-19):
- Desktop workspace switch works (F-011), and hard reload on a `/{slug}` deep link stays in
  the workspace (item 7) ✓.
- Workspace settings → General works (F-012); every blank workspace settings page is hidden
  (F-013) ✓.
- The member account has fewer permissions than admins/owners (item 4) ✓.
- The PWA/mobile view now has the workspace switcher and workspace settings (F-014) ✓.

Findings opened meanwhile:
- F-011 — desktop app: workspace switch flickers and reverts to Personal (shell
  navigates the frozen root router; URL sync re-runs on activeId). Fixed, landed `d7b2027e24`; shipped in fork.6.
- F-012 — workspace settings → General is a blank cloud stub; build the selfhosted
  General page (name, URL, role, workspace ID). Landed `7c62ec951a`; ships in fork.7.
- F-013 — workspace settings → Notifications and the Subscription group (Plans, Usage,
  Credits, Budget, Billing) are blank cloud-only stubs; hide them when business
  features are off (non-goals: no billing build). Landed `001e4a3812`; ships in fork.7.
- F-014 — mobile/PWA: no way into a workspace — the switcher only lives in the desktop
  user-panel popover and the mobile Me page lists no workspaces. Switcher cells on the
  Me page via the existing `useBusinessMeCells` seam (Personal, workspaces, Create
  workspace). Landed `aa5ae71e84`; ships in fork.7.
- Still to check on fork.7: Members / Teams / Audit log pages with real data (item 5),
  Git skill sync in workspace mode (item 9), personal mode sanity (item 8).

- **v2.3.9-fork.5** — run [50469874473](https://github.com/oneshinyboi/lobehub/actions/runs/50469874473),
  tag on `243daee71c` (includes F-010 `71d4d5e98c`, matcher excludes the real internal routes +
  variant prefixes; a2 candidate `b3124cbcc146` rebased onto the moved main, re-verified PASS).
  GitHub release published 2026-12-19T09:42Z (AppImage, tar.gz, rpm, deb, snap); Docker
  `diamondcoder295/lobehub:2.3.9-fork.5` (amd64 + arm64) and `:latest` updated 09:41Z.
  All 7 workflow jobs green (~24 min). **Deploy this one** (stack 107 image tag → fork.5,
  full 48-var env PUT), then the smoke + checklist below.

## Where `main` stands

- Code content SHA: `b2933aad78f2e30c9ee4b0a0eaf41a519c110be1` — F-008, WS-16 deep-link fix.
  Directly before it: `505e4da36713` — F-007, merge of `feat/workspace-phase-0`
  (`f2bb3d9ccc`) into `main` 2.3.9. The 35 overlay commits are in history, no rebase.
- Ledger commits after the code SHA (`d5a855259e` and later) touch only `.loop/`.
- Overlay inventory: `docs/selfhosted/SELFHOSTED.md` has 42 rows = the 42 upstream files
  changed since `56ab60f7bb` (overlay + the two WS-16 upstream files). No missing, no extra.

### Checks already run on this SHA

| check | result |
| --- | --- |
| WS-16 targeted tests (`proxySlugMatcher`, `workspaceDeepLink`) | 67 tests pass, red before the fix |
| selfhosted suite (29 files) | 303 tests pass |
| F-007 merge suites (agentQuota, skill sync app + DB) | 32 + 46 + 23 tests pass |
| Onlyboxes credential injection + sandbox provider | 23 tests pass (7 + 16) |
| lint / type-check | clean; only the 6 known `MotionProxy` baseline errors |

### F-009 — workspace-scoped Git skill sync: verified, no gap, no contract

Checked on the merged main:

- `agentSkills` procedures compose `wsCompatProcedure` (`ctx.workspaceId`) and writes go
  through `withScopedPermission('agent:update')`. RBAC: owner/admin hold `agent:update:all`,
  member `agent:update:owner`, viewer has none — so a viewer is refused, a member manages
  their own skills/credentials, an owner/admin manages all.
- `SkillSyncCredentialModel` and `SkillSyncDeliveryModel` are constructed with
  `ctx.workspaceId`; credentials are creator-scoped inside the workspace (a second member
  lists only their own, and only in that workspace); revocation only touches the caller's
  own live rows.
- `applySkillSyncPush` builds its importer with `credential.workspaceId` — a workspace
  token's deliveries and skill updates stay in that workspace.
- The webhook `POST /api/webhooks/skills/github` accepts only `Authorization: Bearer <lhsk_…>`
  and reads the scope from the credential row.

So the workspace-mode Git sync works with no new code; checklist item 9 below covers it on
the deployed build.

## 1. Cut the release (Diamond)

GitHub → `oneshinyboi/lobehub` → Actions → **Manual Release (Desktop + Docker)** → Run workflow:

- Branch: `main`
- version: leave empty (`<base>-fork.<run>` → `2.3.9-fork.N`) or set it explicitly
- channel: `stable`

Jobs: `version` → `desktop` AppImage → `docker-build` linux/amd64 + linux/arm64 →
GitHub release `v<version>` and image `diamondcoder295/lobehub:<version>`.

Decision taken 2026-12-19: **`main` release** — `v2.3.9-fork.3` is cut; the two-account
pass (A4) runs on the deployed build.

## 2. Deploy and smoke

1. Pull `diamondcoder295/lobehub:<version>` on the server and restart the container with the
   existing env (`DATABASE_URL`, Redis, auth, `SANDBOX_PROVIDER=onlyboxes`, `ONLYBOXES_*`,
   the Vault/GitHub token).
2. Smoke:
   - `https://chat.veryshiny.net/` loads; sign-in works as Diamond.
   - Personal mode unchanged: agents/chat, Skills page (`/marketplace/skill`), Git sync
     entry, settings.
   - Onlyboxes credential injection: in a chat with the sandbox tool, inject a credential
     (e.g. the Vault GitHub token); the sandbox sees the real env value, the UI shows the
     masked preview, no `notFound` is reported.
3. Rollback is the previous release tag — this epic landed no schema or migration change.

## 3. Two-account product pass

Accounts: **A** = Diamond (workspace owner); **B** = a second human account (a second
email, or a fresh signup through the invite link).

| # | Step | Expect |
| --- | --- | --- |
| 1 | A: create workspace `team-a` | lands on `/team-a`; switcher lists it; hard reload stays on `/team-a` (no bounce to `/`) |
| 2 | A: Members → invite B as `member`, copy the invite URL | invite link carries the token |
| 3 | B, signed out: open invite URL → sign in → accept | the token URL survives sign-in; lands on `/team-a` |
| 4 | B: look around the workspace | B sees chat and shared content; admin-only controls (invite, role change, remove, workspace settings) are hidden or refused |
| 5 | A: Members / Teams / Audit log pages | real data: both accounts and their roles; team create/edit works; audit rows for invite, accept and member changes |
| 6 | A shares an agent or skill (`workspace` visibility), keeps another private | B sees the shared one, not the private one |
| 7 | Deep links: hard reload `/team-a` and `/team-a/settings/members`; paste a `/team-a/agent/...` link in a fresh browser as B | stays on the workspace URL; the workspace is active (requests carry `X-Workspace-Id`) |
| 8 | A: personal mode `/agent` etc. | personal data unchanged; no workspace rows leak in; workspace data stays in the workspace |
| 9 | Git skill sync in workspace mode: A on `/team-a/marketplace/skill` opens Git sync and mints a workspace token; push a commit to a test skills repo via the GitHub Action; then B on the same page | the workspace skill updates and a delivery row appears under the workspace; A's personal Git sync list is unchanged; B sees the workspace list but not A's credential (creator-scoped); B (member) can mint their own; a viewer role would be refused |

## 4. Finish

- Record the outcome on the epic page (`pages/Finish the self-hosted workspace epic.md`).
- Clean finish: no runner, server or worktree left alive; `git worktree list` shows only the
  main checkout.
