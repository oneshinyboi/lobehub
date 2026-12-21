# 018 — "Check for changes now" re-applies each tracked branch head as a push

Status: accepted
Date: 2026-12-21

## Context

Git sync is push-driven (F-001–F-006, Forgejo F-015–F-019, auto-install new skills F-023):
a webhook delivery applies a commit to installed skills tracking that repo + branch and
installs new skill folders found at it. If the webhook is missed — LobeHub was down, the
event failed, the server rejected it — nothing ever applies that commit: the delivery log
has no row and no rescan exists.

What exists today for recovery: the per-skill update check (`checkGitHubUpdates`, refresh of
the From GitHub / From Forgejo groups; installed skills only, no new folders), the manual
"Add from GitHub / Forgejo" flow (Find skills → select → import; manual per repo), and
redelivering the webhook from the git host. None is one "catch up this scope now" action.

Decision 016 explicitly deferred a "rescan repository" button out of F-023 (the push must
land the change on its own).

## Decision

Add a page-level action on the Git sync view — **Check for changes now** — backed by one
server mutation `agentSkills.checkSyncNow` and one service function `checkSkillSyncNow`:

- It derives the tracked repo + branch groups from the caller's installed skills
  (provider, host for Forgejo, owner/repo, ref; a legacy `ref: 'HEAD'` resolves the default
  branch first; pinned installs — `ref` is a commit sha — and skills without `upstream` are
  skipped).
- For each group it resolves the branch's current head commit (new
  `SkillImporter.resolveBranchHead`, same GitHub/Forgejo + Vault token path as the import)
  and feeds that commit through the existing `applySkillSyncPush` as a non-deleted push
  with `after = head`. So it does exactly what a webhook delivery for that commit does:
  applies updates to matched skills (local changes still `skipped_local_changes`), scans
  the commit (whole repo) and installs `new` candidates, records delivery rows keyed by
  (repo, ref, commit, skillId) — the existing dedupe makes a repeat a no-op.
- Delivery rows need a credential id (`skill_sync_deliveries.credential_id` is NOT NULL):
  the mutation uses the caller's newest active (non-revoked) sync token in the same
  personal/workspace scope as the row's identity. Without any active token it answers
  PRECONDITION_FAILED and the page disables the action with a hint ("Add a sync token
  first…").
- The response lists every outcome (`{ repo, ref, commit?, deliveries: [{ skillId, status }],
  error? }`) plus `checked`; a repo whose head cannot be resolved (or whose apply throws)
  carries `error` and the other repos still run.
- UI: button in the Recent deliveries card header; after it finishes the delivery list
  refreshes and a line reports repositories checked + applied count (or "nothing new"),
  with per-repo errors; copy shipped in en-US + hand-translated zh-CN.
- No schema change, no migration, no new flag, no client router other than the mutation.

## Consequences

- One click after an outage catches up installed-skill updates and new skill folders across
  every tracked repo + branch of the caller's scope, and records the same rows a push would.
- A head that was already delivered (or already checked) writes nothing; a head that never
  had a delivery records one row per matched skill (`unchanged` when the skill is already at
  that commit), so the check is visible in the delivery log.
- Each check costs one ref resolution plus the normal apply/scan archive reads per tracked
  repo + branch; it runs sequentially in the request.
- Revoking every sync token disables the action (no identity to record rows on); creating a
  new token re-enables it.

## Alternatives

- **A button on each sync token row** — rejected: tokens share the library scope (installed
  skills belong to the user/workspace, not to a token); every row's button would do the
  same check.
- **A per-skill "check all updates" that only applies installed skills** — rejected: it
  would miss new skill folders, which is half the outage recovery (F-023).
- **Call the webhook endpoint over HTTP** — rejected: the plaintext token is not recoverable;
  calling the shared service in-process is equivalent and keeps the one code path.
- **Scheduled or automatic background catch-up** — not asked; adds a job, rate-limit and
  scheduling concerns. Revisit if manual checks prove insufficient.

## Revisit if

- Users without any sync token need the check (would need a schema change so a delivery row
  need not reference a credential).
- Automatic/scheduled catch-up is wanted.
- A scope grows enough tracked repos that one request is too slow (then per-repo selection).
