# Git sync follow-ups — design

Decisions: `.loop/decisions/015-git-sync-token-delete.md`,
`.loop/decisions/016-new-skills-on-push.md`.

## Flow — delete a sync token (F-021)

1. Owner opens the Git sync view → Sync tokens card. Every row (Active or Revoked) shows
   Delete beside Revoke.
2. Delete opens a confirmation that says the token stops working at once and its deliveries
   are removed.
3. Confirm → `agentSkills.deleteSyncCredential({ id })` → `SkillSyncCredentialModel.delete`
   hard-deletes the caller's row → the list refreshes (row gone).
4. The token answers 401 from the next request (`resolveSyncToken` no longer finds it); the
   delivery rows recorded with it are gone (FK cascade).

## Flow — new skill on push (F-023)

1. A push arrives (GitHub or Forgejo) for provider + host + owner/repo + branch, commit `after`.
2. Existing step (unchanged): every installed skill tracking that repo + branch is applied
   and gets its delivery row.
3. New step: when at least one installed skill matched (the repo + branch is tracked), the
   pushed commit's archive is scanned with the existing discovery machinery pinned to
   `after` (whole repo).
4. Candidates in status `new` are installed through the existing import path — same
   upstream fields (provider/host/owner/repo/path/ref/installedCommit, installedFingerprint),
   identifier, manifest and sourceUrl at the commit; `source: 'market'`.
5. Each installed skill records an `applied` delivery row (skillId = the new skill, repo /
   ref / commit as the push). A candidate that cannot be installed records `conflict` or
   `failed` with `skillId: null` and the error text.
6. Other candidate statuses (unchanged / update / conflict / invalid / forbidden) are not
   installed by this step — updates are the per-skill apply in step 2.
7. A push to a repo or branch with no installed skill stays a no-op; deleted pushes and
   non-branch refs remain no-ops.

## States

- Delete: idle → confirm → deleting (button loading on that row) → row removed / error text.
- Push: same delivery rows as today (`applied`, `unchanged`, `conflict`, `failed`, `ignored`).

## Data

- No schema change, no migration.
- Deleting a credential cascades its `skill_sync_deliveries` rows (existing FK on delete
  cascade).
- Auto-installed skill rows are ordinary imported skills (`source: 'market'`, upstream with
  `provider` / `host`).

## Permissions

- Delete is scoped exactly like list/revoke: the caller's own rows, personal vs workspace.
- Push auto-install runs under the sync token's owner + workspace (the same scope the apply
  already uses).

## Failure modes

- Delete unknown / another owner's id → `{ deleted: false }`, nothing changes.
- Delete network error → delete error text near the card; the row stays.
- Push discovery / import failure for a candidate → `failed` delivery row with the error;
  other skills and candidates unaffected.
- A folder without a parseable SKILL.md → discovery status `invalid`, not installed.

## Slices

- F-021 Delete sync tokens (S1) — walking skeleton: model → procedure → service → card +
  confirm.
- F-023 Auto-install new skills on push (S2) — server only (planned; F-022 is the workspace connector personal-device fix).
