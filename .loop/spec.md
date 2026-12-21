# lobehub-fork — spec: check synced repositories for changes now (F-024)

Completed before this spec (on `main`, must keep working):
- Git sync follow-ups — F-021 delete sync tokens (decision `015`), F-023 auto-install new
  skills on a push (decision `016`, design `.loop/design/skill-auto-install-on-push.md`).
- Workspace connector on the caller's own personal device — F-022 (decision `017`).
- Forgejo skill backend — F-015–F-019 (`.loop/design/forgejo-skill-sync.md`, decisions `011`, `013`).
- Workspace delete — F-020 (decision `014`).
- GitHub skill sync — F-001–F-006 (`.loop/design/skill-git-sync.md`, decisions `001`–`003`).
- Self-hosted workspace epic — F-007–F-014 (`.loop/design/selfhosted-workspace.md`).

## Outcome

After this ships, a user whose library syncs GitHub or Forgejo repositories can press
**Check for changes now** on the Git sync page and whatever a missed webhook left behind —
updated installed skills and new skill folders — is applied to their library from the
branch head with the delivery rows a push would record, while a check with nothing new
changes nothing.

## Users
- Diamond and any skill owner (personal or workspace) using Git sync.

## Constraints
- One mutation `agentSkills.checkSyncNow`; one service `checkSkillSyncNow` reusing
  `applySkillSyncPush` at the resolved branch head (`after = head`), so behaviour — updates,
  local-change protection, new-folder install, delivery rows, dedupe by (repo, ref, commit,
  skillId) — is identical to a webhook push at that commit.
- Tracked groups come from installed skills' upstreams (provider, host for Forgejo,
  owner/repo, ref); legacy `ref: 'HEAD'` resolves the default branch; pinned installs and
  skills without upstream are skipped; no tracked repo → `{ checked: 0, outcomes: [] }`.
- Delivery rows need a credential id: the caller's newest active (non-revoked) sync token
  in the same scope is used; none → PRECONDITION_FAILED and the page disables the action
  with a hint.
- One repo's failure is an outcome `error`; other repos still run.
- No schema change, no migration, no new flag; en-US + hand-translated zh-CN copy shipped.
- One feature in flight; loop lands on `main`.

## Non-goals
- Scheduled / automatic catch-up; per-repo or per-token buttons; check without any sync
  token; changing webhook, push or delivery semantics; schema changes.

## Acceptance (epic)
- Pressing Check for changes now on the Git sync page resolves every tracked repo + branch
  head and applies it like a push: updated installed skills get Applied rows, new folders
  install with Applied rows, local edits stay `skipped_local_changes`, repeated checks at
  the same head write nothing.
- Failures are reported per repo (error listed in the page) without stopping the others;
  the delivery list refreshes after a check; button disabled with a hint when no active
  sync token exists.
- Everything from the earlier epics keeps working.

## Features
- F-024 Check for changes now on the Git sync page — `resolveBranchHead` on the importer,
  `checkSkillSyncNow` service, `checkSyncNow` mutation, types, client service + hook +
  GitSyncPage action and summary, en-US + zh-CN copy, tests.

## Design and decisions
- `.loop/design/skill-sync-check-now.md`
- `.loop/decisions/018-manual-sync-check.md`
