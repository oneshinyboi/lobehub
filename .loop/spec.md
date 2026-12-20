# lobehub-fork — spec: Forgejo skill backend

Completed before this spec (on `main`, must keep working):
- GitHub skill sync — F-001–F-006 (`.loop/design/skill-git-sync.md`, `.loop/decisions/001`–`003`).
- Self-hosted workspace epic — F-007–F-014 (`.loop/design/selfhosted-workspace.md`, `.loop/decisions/004`–`010`), released in v2.3.9-fork.5.

## Outcome

After this ships, Diamond — and any owner of a self-hosted LobeHub with a Forgejo instance —
can install skills from a Forgejo repository by pasting its URL and have pushes to that
repository update the installed skills through a native Forgejo webhook, with the same sync
token and delivery log as GitHub; GitHub skill sync keeps working unchanged.

## Users

- Diamond on the self-hosted instance, skills kept in `forgejo.veryshiny.net`.
- Any self-hosted owner with their own Forgejo host (any https host).
- GitHub users: unchanged.

## Constraints

- Decision 011 accepted: additive provider beside the GitHub path; no provider-neutral rename yet.
- `upstream` is JSONB — add optional `provider` / `host` only; no schema change, no migration.
- Any Forgejo host (https); the host is recorded per skill on `upstream`, not in a global env.
- Trigger: native Forgejo repo webhook (type Forgejo) → `/api/webhooks/skills/forgejo` with
  `Authorization: Bearer lhsk_…` (the F-001 sync token); no Forgejo Action, no secret store.
- Repo read token: Vault KV credential for Forgejo (like `GITHUB_TOKEN`), never the sync token.
- Everything lands on `main` via the loop; one feature in flight; new copy en-US + zh-CN by hand.

## Non-goals

- GitLab, Bitbucket, Gitea brand (Forgejo's Gitea-format payload/API is covered).
- Forgejo Actions workflows; HMAC `X-Forgejo-Signature` verification.
- Renaming GitHub-named procedures/types/hooks (`discoverGitHubSkills`, `GitHubSkillUpstream`,
  the "From GitHub" group) or the provider-neutral refactor.
- Public marketplace/registry, org-level webhooks, rate-limit quotas, http:// hosts.
- Changing the GitHub path, credentials procedures, webhook payload parser or the schema.

## Assumptions (answered 2026-12-19)

- A1 — Any https host other than github.com is treated as a Forgejo host; `host` is the bare
  lowercase hostname; absent `provider`/`host` means GitHub/github.com.
- A2 — `host` is stored per skill on `upstream` (not a deployment env var).
- A3 — Forgejo read token: Vault KV cred key/name mentions `forgejo` or the host; value named
  `FORGEJO_TOKEN` / `FORGEJO_ACCESS_TOKEN` / `FORGEJO_PAT`, else the only value; sent as
  `Authorization: token <token>` only after an anonymous refusal.
- A4 — A Forgejo skill's identifier includes the host so it cannot equal a GitHub identifier
  for the same owner/repo/path.
- A5 — Deliveries for Forgejo pushes show `repo = host/owner/repo`; GitHub deliveries keep
  `owner/repo`.
- A6 — Slices ship in order S1 import → S2 webhook → S3 sync page → S4 parity; only the next
  slice is contracted.

## Acceptance (epic)

- Import from a Forgejo URL (public and private with Vault token): discover, import, re-scan
  unchanged, host-carrying upstream, host-safe identifier, source link at the Forgejo commit.
- Update check and apply update for Forgejo skills resolve on their own host; never call
  api.github.com for a Forgejo repo; update keeps provider/host.
- A Forgejo push to `/api/webhooks/skills/forgejo` (bearer token) updates matching Forgejo
  skills only and records `host/owner/repo` deliveries; a GitHub skill with the same
  owner/repo is not matched by a Forgejo push and vice versa.
- GitHub import, update and push sync unchanged; existing suites pass.
- A skill imported from a bare repository URL records the repository's default branch in
  `upstream.ref` (not `HEAD`) and a push to that branch applies; a legacy `HEAD`-ref skill
  matches only the repository's default-branch push (decision 013).

## Features (planned; only the next one is contracted)

- F-015 Forgejo skill import by URL (S1 — types, reader, Vault token, importer wiring,
  update check/apply, client URL parse + githubSkillUrl guard).
- F-016 Forgejo push webhook → apply → deliveries (S2).
- F-017 Git sync page: Forgejo wiring (S3).
- F-018 Default-branch tracking for bare-URL imports (decision 013 — inserted after F-017:
  a bare-URL import stored `ref: HEAD` and never matched a push; both providers).
- F-019 From Forgejo installed group on the Skills page (S4 — rows with host/owner/repo,
  update action, Open on Forgejo, en-US/zh-CN copy). Forgejo repo search is deferred
  (needs a host picker and a server proxy); it is not on the critical path.

## Design and decisions

- `.loop/design/forgejo-skill-sync.md`
- `.loop/decisions/011-forgejo-git-sync-backend.md`
- `.loop/decisions/013-default-branch-ref-for-bare-imports.md`
- `.loop/design/skill-git-sync.md`, `.loop/design/selfhosted-workspace.md` (completed work)
