# 011 — Add Forgejo as a second Git sync backend alongside GitHub

Status: accepted
Date: 2026-12-19
Accepted: 2026-12-19 — option B (additive Forgejo provider beside GitHub) chosen over the mirror workaround and the provider-neutral refactor.

## Context

The skill Git path is GitHub-only end to end, and the repo just became a
self-hosted OSS build with workspaces (F-007…F-014): the owner runs their own
Forgejo (17.0.2 at forgejo.veryshiny.net) and wants the skills kept there to
sync like GitHub ones.

What is GitHub-specific today:

- **Identity** — `upstream` on an installed skill is
  `{ owner, repo, path, ref, installedCommit?, installedFingerprint? }`; no
  host or provider, so `owner/repo` on two hosts collides, and identifiers
  (`owner-repo-path`) carry no host either.
- **Reading a repo at a commit** — `GitHub` module (`parseRepoUrl`, GitHub API
  URLs) + `GitHubSkillRepository` (Market OAuth proxy, Vault `GITHUB_TOKEN`,
  Redis ref/package caches) + `SkillImporter` (`importFromGitHub`,
  `discoverGitHubSkills`, `importGitHubSkills`, `checkGitHubUpdates`,
  `applyGitHubUpdate`).
- **Ingress** — `POST /api/webhooks/skills/github`, `parseGitHubPushPayload`
  (`deleted` flag), bearer `lhsk_…` token, and the GitHub Action wiring.
- **Client** — `parseGithubSource` (github.com URLs only), `GithubImportPage`,
  `searchGithubRepos`, "From GitHub" group, Git sync page copy/endpoint.

Constraints agreed 2026-12-19:

- full Forgejo source, staged: import first, then push sync, then parity;
- any Forgejo host, recorded per skill on `upstream`, not a global env;
- trigger = native Forgejo repo webhook, bearer token via its Authorization
  header (no Action required);
- repo read token from the user's Vault KV credentials, like `GITHUB_TOKEN`;
- additive: GitHub behaviour stays as it is.

Verified against Forgejo 17.0.2 (swagger + a public repo on
forgejo.veryshiny.net) and the Forgejo docs:

- Webhook type `forgejo`, POST JSON push payload: `ref`, `before`, `after`,
  `repository.{full_name,name,owner.login}`, `pusher`, `sender`; headers
  `X-Forgejo-Event: push`, `X-Forgejo-Delivery`, `X-Forgejo-Signature`
  (HMAC-SHA256 hex when a secret is set); the webhook config carries an
  `authorization_header` field (Forgejo docs show it can send an
  `Authorization` header to the target).
- Branch deletion is a separate `delete` event (`X-Forgejo-Event: delete`, payload
  `ref` / `ref_type` / `repository`, no `after`) — not a push with a zero `after` like
  GitHub's `deleted: true`. A Push-only hook delivers nothing on delete; the parser still
  treats a 40-zero `after` as deleted defensively.
- API v1: `GET /repos/{o}/{r}/git/commits/{ref}` accepts a branch name and
  returns `.sha`; `GET /repos/{o}/{r}/archive/{sha}.zip` returns a zip with one
  top-level folder (same shape `readGitHubArchive` strips); auth is
  `Authorization: token <token>` (not Bearer); `/repos/{o}/{r}/contents/…`,
  `/branches/{branch}`, `/repos/search` exist for later parity.
- Forgejo Actions exists but is explicitly not GitHub-Actions-compatible
  (`.forgejo/workflows`, though it reads `.github/workflows`); native webhooks
  make it unnecessary here.

Not verified: a live Forgejo webhook delivery into a local dev server, and
whether a Forgejo token is already in the product Vault.

## Decision

Add Forgejo as an additive provider beside the GitHub path; do not generalise
the GitHub-named layer now.

1. `upstream` gains `provider: 'github' | 'forgejo'` and `host` (hostname);
   rows without them mean GitHub. JSONB only — no migration.
2. A Forgejo repository reader (API v1) behind the same two methods the
   importer needs (`resolveCommit`, `downloadCommitZip`), Forgejo URL parsing
   (`/owner/repo`, `/src/branch/<ref>/<path>`, `/src/commit/<sha>/<path>`) and
   a Vault token resolver matched by host or Forgejo name.
3. `POST /api/webhooks/skills/forgejo` beside `/api/webhooks/skills/github`,
   same `lhsk_…` bearer token from the webhook's Authorization header;
   Forgejo push parse (zero `after` treated as deleted defensively); matching by provider + host +
   owner/repo/ref; deliveries recorded as `host/owner/repo`.
4. Git sync page: Forgejo wiring (endpoint, Authorization header, Push events)
   beside the GitHub Action wiring.

## Consequences

Easier: skills kept in Forgejo import and update on push without GitHub; the
credential, delivery and scoping models are reused unchanged.

Harder: two provider paths for a while; Forgejo skill identifiers need a
host/provider prefix so a Forgejo `owner-repo-path` cannot collide with a
GitHub one; the delivery `repo` string gets two shapes (bare `owner/name` for
GitHub, `host/owner/name` for Forgejo).

We give up: one provider-neutral "git" layer for now.

## Alternatives

- **Do nothing — mirror Forgejo → GitHub (push mirror)**. Rejected: still
  needs GitHub, and the log would show the GitHub identity, not the Forgejo one
  the owner actually pushes to.
- **Generalise first (`GitProvider` interface, GitHub-named surfaces
  renamed)**. Deferred: touches the F-002/F-004/F-005/F-006 surfaces and ~200
  GitHub tests; can follow once both providers exist.
- **Forgejo Actions posting the GitHub Action's payload to the existing
  endpoint**. Rejected: the apply path still fetches from api.github.com and
  needs a Forgejo reader anyway; Forgejo Actions is only familiar, not
  compatible.

## Revisit if

A third forge is wanted (do the provider abstraction then), or Forgejo/Gitea
webhook payloads diverge enough that one parser cannot serve both.
