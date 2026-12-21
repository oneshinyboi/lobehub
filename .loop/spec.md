# lobehub-fork — spec: auto-install new skills found on a push (F-023)

Completed before this spec (on `main`, must keep working):
- Git sync follow-ups — F-021 delete sync tokens (`.loop/decisions/015-git-sync-token-delete.md`).
- Workspace connector on the caller's own personal device — F-022
  (`.loop/decisions/017-workspace-connector-personal-device.md`).
- Forgejo skill backend — F-015–F-019 (`.loop/design/forgejo-skill-sync.md`, decisions `011`, `013`).
- Workspace delete — F-020 (`.loop/decisions/014-workspace-delete.md`).
- GitHub skill sync — F-001–F-006 (`.loop/design/skill-git-sync.md`, decisions `001`–`003`).
- Self-hosted workspace epic — WS-0..WS-19, F-007–F-014 (`.loop/design/selfhosted-workspace.md`).

## Outcome

After this ships, a Git sync owner who pushes a commit that adds a new skill folder to a
repository + branch that already has an installed skill tracking it finds that skill
installed in LobeHub from the push itself — for Forgejo and GitHub alike — with an Applied
delivery row naming it.

## Users

- Diamond and any Git sync owner, personal or workspace scope.

## Constraints

- Only a push to a repo + branch that matches at least one installed skill triggers the scan
  (the existing provider + host + owner/repo + ref match); untracked repos/branches, deleted
  pushes, non-branch refs and non-sha `after` stay no-ops.
- The scan reads the pushed commit's archive (`after`, pinned), whole repo, with the existing
  discovery classification; only candidates with status `new` are installed, through the
  existing import path (same upstream fields, identifier, manifest/sourceUrl at the commit,
  `source: 'market'`).
- Each installed skill records an `applied` delivery row (skillId = the new skill,
  repo/ref/commit as the push); a candidate that cannot be installed records `conflict` or
  `failed` with skillId null and an error naming its path; a failed scan records `failed`
  with skillId null and the error without losing the matched skills' outcomes.
- No schema change, no migration, no client/UI change, no locale strings, no new flags; the
  webhook handlers and routers stay as they are.
- One feature in flight; the loop lands on `main`.

## Non-goals

- Removing skills when their folder disappears from the repo.
- Installing candidates whose status is not `new` (updates stay the per-skill apply).
- Rescanning or watching repositories without a matching push; a manual "rescan repository" button.
- Per-repo opt-out; schema changes; other forges.

## Acceptance (epic)

- A push to a tracked repo/branch adding a new skill folder installs the skill (upstream
  provider/host/owner/repo/path/ref/installedCommit, identifier, sourceUrl at the commit,
  source market) in the credential's scope and records an `applied` delivery row naming it.
- Installed skills keep updating on the same push; unchanged/update/conflict/invalid/forbidden
  candidates are not installed; a conflicting or failing new candidate records conflict/failed
  with skillId null and the error; a failed scan keeps the matched outcomes and records the
  error; a redelivery adds nothing twice; untracked repos/branches stay no-ops; GitHub and
  Forgejo both.
- Everything from the earlier epics keeps working.

## Features

- F-023 Auto-install new skills found on a push in a tracked repository — commit-pinned
  discovery + new-candidate import in the shared `applySkillSyncPush` path, delivery rows;
  server only; tests.

## Design and decisions

- `.loop/design/git-sync-followups.md`
- `.loop/design/skill-auto-install-on-push.md`
- `.loop/decisions/016-new-skills-on-push.md`
