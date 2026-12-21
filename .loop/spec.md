# lobehub-fork — spec: Git sync follow-ups (token delete, new skills on push)

Completed before this spec (on `main`, must keep working):
- Forgejo skill backend — F-015–F-019 (`.loop/design/forgejo-skill-sync.md`, decisions `011`, `013`).
- Workspace delete — F-020 (`.loop/decisions/014-workspace-delete.md`), released in v2.3.9-fork.8.
- GitHub skill sync — F-001–F-006 (`.loop/design/skill-git-sync.md`, decisions `001`–`003`).

## Outcome

After this ships, a Git sync owner can delete a sync token outright (not only revoke it), and
a new skill folder pushed to a repository + branch that already has an installed skill lands
in LobeHub from the push itself — for Forgejo and GitHub alike.

## Users

- Diamond and any Git sync owner, personal or workspace scope.

## Constraints

- Tokens: hard delete through the existing credential model → procedure → client → Sync
  tokens card; the existing `skill_sync_deliveries.credential_id` ON DELETE CASCADE removes
  that token's deliveries — no schema change, no migration.
- Push auto-install: only for a push to a repo + branch that already has at least one
  installed skill tracking it (the existing provider + host + owner/repo + ref match); the
  pushed commit's archive is scanned with the existing discovery, `new` candidates are
  installed through the existing import path, deliveries recorded as today.
- One feature in flight; loop lands on `main`; new copy en-US + zh-CN by hand.

## Non-goals

- Making delivery history outlive a deleted token (nullable `credential_id` migration).
- Bulk delete, undo, or soft delete for tokens.
- Removing skills when their folder disappears from the repo.
- Installing from repos/branches that have no installed skill (those pushes stay a no-op).
- Forgejo repo search; other forges; schema changes.

## Assumptions (answered 2026-12-20)

- A1 — Delete is hard delete of the credential row; its delivery rows cascade away with it.
- A2 — Delete is offered on every credential row (active and revoked), behind a confirm.
- A3 — Auto-install covers both providers (shared `applySkillSyncPush` path).
- A4 — A newly installed skill's delivery row is `applied` (skillId = the new skill); a
  candidate that cannot be installed records `conflict`/`failed` with `skillId` null and the
  error.
- A5 — Candidates other than `new` (unchanged / update / conflict / invalid / forbidden) are
  not installed by the new step; updates stay the per-skill apply.

## Acceptance (epic)

- `deleteSyncCredential` hard-deletes only the caller's own credential (owner + workspace
  scope), returns `{ deleted: boolean }`; the token stops authenticating; `list` no longer
  returns it; its delivery rows are gone.
- The Sync tokens card offers Delete on active and revoked rows behind a confirmation;
  success removes the row; failure shows an error.
- A push to a tracked repo/branch adding a new skill folder installs it (upstream with
  path/ref/installedCommit, identifier, sourceUrl) and records an `applied` delivery row;
  a push to an untracked repo/branch installs nothing; GitHub and Forgejo both.
- Everything from the earlier epics keeps working.

## Features

- F-021 Delete sync tokens — model delete + procedure + client service + Sync tokens card
  Delete action with confirmation; model and UI tests; en-US + zh-CN copy.
- F-022 Auto-install new skills found on a push in a tracked repository — discovery at the
  pushed commit + install of `new` candidates + delivery rows; server only; tests.

## Design and decisions

- `.loop/design/git-sync-followups.md`
- `.loop/decisions/015-git-sync-token-delete.md`
- `.loop/decisions/016-new-skills-on-push.md`
