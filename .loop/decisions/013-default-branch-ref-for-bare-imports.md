# 013 — Bare-URL imports track the default branch, not HEAD

Status: accepted
Date: 2026-12-20
Accepted: 2026-12-20 — resolve the default branch at import and match a legacy
`HEAD` ref only on the repo's default-branch push, ahead of the parity slice.

## Context

A skill imported from a repository URL without a ref records `upstream.ref = 'HEAD'`:
`parseSourceUrl(url, 'HEAD')` is used by both `gitHubCollection` (discovery + batch
import) and `importFromGitHub`, so every bare-URL import — GitHub and Forgejo — stores
`HEAD`. `applySkillSyncPush` matches `upstream.ref === push.branch`, and no push branch
is named `HEAD`: a push to `main` silently never matches those skills.

The F-017 evaluator found this on the live product: importing
`https://forgejo.veryshiny.net/<owner>/<repo>` stored `ref: 'HEAD'` and a `main` push
produced no delivery; importing `…/src/branch/main/…` stored `main` and synced. Same
for GitHub (pre-existing since F-003).

`GitHubSkillUpstream.ref` documents `HEAD` as "follows the default branch", but no
code in the push path resolves it to a branch name.

## Decision

1. When the URL has no ref, the importer resolves the repository's default branch and
   records its name in `upstream.ref` (never `'HEAD'`):
   - GitHub: `GET https://api.github.com/repos/{owner}/{repo}` → `default_branch`
     (existing GitHub repository token/proxy path);
   - Forgejo: `GET https://<host>/api/v1/repos/{owner}/{repo}` → `default_branch`
     (existing Forgejo Vault-token retry).
2. `applySkillSyncPush` also matches a skill whose upstream still says `'HEAD'` when
   the pushed branch is the repository's default branch, resolved on the same
   provider + host with the same token path. A push to any other branch does not
   match it.

Explicit ref URLs (`…/tree/<branch>[/<path>]`, `…/src/branch/<ref>/<path>`,
`…/src/tag/<tag>/<path>`, `…/src/commit/<sha>/<path>`, `importFromGitHub({ branch })`)
keep storing that ref unchanged.

## Consequences

- A bare-URL import syncs from the next push of its default branch; new imports never
  store `'HEAD'`.
- Skills imported before this fix (still `ref: 'HEAD'`) start matching their repo's
  default-branch pushes without a re-import; a re-import also updates them.
- Identifiers do not change: `sourceKey` and the digest exclude the ref.
- One extra repository read per bare-URL import, and one per push only when a
  `'HEAD'`-ref candidate exists for that repository.
- Update checks and update apply keep working for `'HEAD'` skills (they resolve `HEAD`
  through the provider reader as before).

## Alternatives

- **Match `'HEAD'` to any branch push.** Rejected: a feature-branch push would
  overwrite an installed skill.
- **Only normalise at import, leave existing `'HEAD'` rows.** Rejected: skills
  imported before the fix would stay silently unsynced.
- **Only match at push time.** Rejected: new imports would keep storing a value no
  branch can equal, and the stored ref shown in URLs would stay `HEAD`.

## Revisit if

A repository renames its default branch after import — the stored branch name stops
resolving; a re-import picks the new default branch. Or if the repository read is
unavailable during import and a fallback is wanted.
