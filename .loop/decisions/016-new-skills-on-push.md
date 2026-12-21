# 016 — A push installs new skills found in a tracked repository

Status: accepted
Date: 2026-12-20

## Context

Git sync applies a push to skills that are already installed and track that
provider + host + owner/repo + ref (`applySkillSyncPush` matches `findGitHubInstalls()`).
A new skill folder committed to the repo matches no installed skill, so no discovery runs
and nothing lands (owner report 2026-12-20: adding a new skill to a Forgejo repo does not
result in a new skill in LobeHub).

The design (`.loop/design/skill-git-sync.md`) only ever described "apply the push to each
matched skill"; new skills were left to the manual import flow.

## Decision

When a push matches at least one installed skill (the repo + branch is tracked), after the
normal per-skill apply, scan the pushed commit's archive with the existing discovery
machinery (pinned to `after`, whole repo) and install candidates in status `new` through
the existing import path. Each installed skill records an `applied` delivery row
(skillId = the new skill, repo / ref / commit as the push); a candidate that cannot be
installed records `conflict` or `failed` with `skillId: null` and the error.

Pushes to a repo/branch with no installed skill stay a no-op; deleted pushes and non-branch
refs remain no-ops. Shared `applySkillSyncPush` path → both GitHub and Forgejo.

## Consequences

- "Add a skill folder to the repo, push" now lands in LobeHub, with a delivery row naming
  the skill.
- A tracked push costs one extra archive read + parse for discovery.
- Candidates other than `new` (unchanged / update / conflict / invalid / forbidden) are not
  installed by this step — updates stay the per-skill apply.

## Alternatives

- **Manual import only (status quo)** — rejected: that is the reported gap; a push should
  land the skill.
- **A "rescan repository" button** — useful but does not match the expectation that the push
  itself lands; the manual import flow already exists for discovery.
- **Install `new` candidates from every repo the token can see** — rejected: a push to an
  untracked repo must not install anything.

## Revisit if

Tracked repos carry noisy candidate folders (want per-repo opt-out), or auto-removal of
skills whose folder disappeared is asked for.
