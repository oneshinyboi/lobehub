# Forgejo skill sync — design

Decision: `.loop/decisions/011-forgejo-git-sync-backend.md` (accepted 2026-12-19 — option B,
additive provider beside GitHub).

## Flow

Import:
1. Owner opens Skills → import and pastes a Forgejo repo URL:
   `https://forgejo.veryshiny.net/oneshinyboi/agent-loop-kit`, or narrowed:
   `https://forgejo.veryshiny.net/oneshinyboi/agent-loop-kit/src/branch/main/skills/foo`
   (also `/src/tag/<tag>[/<path>]`, `/src/commit/<sha>[/<path>]`).
   Any `https` host other than github.com is a Forgejo host.
2. Client `parseGithubSource` returns `{ owner, repo, ref?, path?, url }`; the url is the
   Forgejo URL the server takes. The existing import page and `?github=<url>` deep link
   work unchanged.
3. Server resolves the ref through Forgejo API v1:
   `GET https://<host>/api/v1/repos/{owner}/{repo}/git/commits/{ref}` → `.sha`
   (`HEAD` and branch/tag names are accepted), then
   `GET https://<host>/api/v1/repos/{owner}/{repo}/archive/{commit}.zip` — a zip with one
   wrapper directory, the shape the existing archive reader already strips. Discovery and
   import run through the existing importer methods and procedures.
4. Installed row: `source: 'market'`,
   `upstream: { provider: 'forgejo', host, owner, repo, path, ref, installedCommit, installedFingerprint }`,
   `manifest.sourceUrl` at the Forgejo commit, identifier carrying the host so it cannot
   collide with a GitHub `owner-repo-path` identifier.

Sync (F-016 / F-017):
1. Owner mints a sync token (F-001, unchanged).
2. Forgejo repo → Settings → Webhooks → Add webhook (type Forgejo): Target URL
   `https://<lobehub>/api/webhooks/skills/forgejo`, POST JSON, Authorization header
   `Bearer lhsk_…`, Push events.
3. Push → handler resolves the bearer token → parses the Forgejo push payload
   (`ref`, `after`, `repository.full_name`, host from `repository.html_url`; a 40-zero
   `after` is treated as deleted defensively) → matches installed skills by provider + host +
   owner/repo/ref → same apply outcomes as GitHub → delivery rows with `repo = host/owner/repo`.
   Branch deletion is a separate Forgejo `delete` event (`X-Forgejo-Event: delete`, no
   `after`): a Push-only hook delivers nothing and the skill stays at its installed commit; a
   delete payload posted to the route answers 400.

## States

- Import: the existing discovery list (new / update / unchanged / conflict / invalid) and
  import outcomes (created / updated / unchanged / failed / conflict / forbidden).
  A non-Forgejo host answers 404/HTML → typed import error (NOT_FOUND tone).
- Sync view: deliveries grouped by push (F-006) — a Forgejo push reads
  `forgejo.veryshiny.net/oneshinyboi/agent-loop-kit · main · 3f2a1b9c · 1 Applied · 16 Up to date`.
- Empty, loading, error + retry unchanged.

## Data

- `agent_skills.upstream` (JSONB) gains optional `provider?: 'github' | 'forgejo'` and
  `host?: string` (bare lowercase hostname). Absent means GitHub on github.com — every
  existing row stays valid. No migration, no schema change.
- Identifiers: Forgejo `forgejo-<host-dashed>-<owner>-<repo>[-<last path segment>]` + the
  existing 20-hex digest suffix. GitHub identifiers unchanged.
- Deliveries (F-016): `repo` is `owner/repo` for GitHub (unchanged) and
  `host/owner/repo` for Forgejo; `ref`, `commit`, `skill_id`, status unchanged.
- Token: Forgejo read token is a Vault KV credential (key or name mentions `forgejo` or
  the host; value named `FORGEJO_TOKEN` / `FORGEJO_ACCESS_TOKEN` / `FORGEJO_PAT`, else
  the only value). Sent as `Authorization: token <token>` only when the anonymous call
  is refused (401/403/404). Never persisted on the skill.

## Permissions

- Import and update: existing `skillWriteProcedure` RBAC (`agent:update`); scope digest
  and `assertCanOverwrite` unchanged.
- Webhook (F-016): bearer `lhsk_…` token resolves the owner + workspace (F-001); a push
  only touches that owner's (or workspace's) skills.
- Vault reads: same user + shared-workspace reader pattern as GitHub tokens.

## Failure modes

- Host not a Forgejo (404 / non-JSON): import fails with a typed error, nothing stored.
- Private repo without a Vault token: 401/403/404 → typed access error; with token the
  retry succeeds.
- GitHub push vs Forgejo skill: `applySkillSyncPush` matches GitHub-tracked skills only
  (provider/host check), so a Forgejo skill with the same owner/repo/ref is not touched.
- Update check for a Forgejo skill resolves on its own host, never api.github.com.
- Push edge cases (F-016): missing/invalid token → 401; invalid payload → 400; zero-sha or
  non-commit `after` → `ignored`; apply failure → `failed` with error text. A Forgejo 17
  branch deletion is a separate `delete` event (no `after`): a Push-only hook delivers
  nothing; a delete payload answers 400.

## Slices

- S1 = F-015: Forgejo import by URL — types, Forgejo reader, Vault token, importer wiring,
  update check/apply, client URL parse + githubSkillUrl guard. Walking skeleton.
- S2 = F-016: `POST /api/webhooks/skills/forgejo` + Forgejo push parse + provider/host
  matching + `host/owner/repo` delivery rows.
- S3 = F-017: Git sync page Forgejo wiring (endpoint, steps, locale keys).
- S4 = F-018: parity — "From Forgejo" installed group, Forgejo repo search, update UI copy.

## Out of scope (all slices)

GitLab / Bitbucket; Gitea brand; Forgejo Actions; HMAC secret verification; provider-neutral
rename; schema or migration; http:// hosts; rate-limit quotas.
