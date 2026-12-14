# Skill sync from GitHub — design

## Flow

1. Owner opens Settings → Skills → Git sync, mints a token for a label
   (`personal-skills`). The plaintext is shown once; the row keeps only
   `sha256(token)`.
2. Owner adds the token as `SKILL_SYNC_TOKEN` in the repository and commits a
   workflow that runs on `push` and posts the event payload to
   `POST /api/webhooks/skills/github` with `Authorization: Bearer …`.
3. On push, LobeHub resolves the token to its owner, matches installed skills by
   `upstream.{owner, repo, ref}`, and applies the new commit to each.
4. Every skill touched gets a delivery row: `applied`, `unchanged`,
   `skipped_local_changes` or `failed` with a message.
5. The Settings panel lists the last deliveries per repository.

## States

- **Empty** — no credential: the panel explains the two-step wiring
  (mint a token, add the workflow) and shows the endpoint.
- **Loading** — minting a token is a round trip; the plaintext appears once and
  is not recoverable afterwards.
- **Error** — a delivery that failed shows its message and the commit it tried;
  the installed skill still works at its previous version.
- **Success** — a skill whose `upstream.installedCommit` equals the pushed `after`.

## Data

`skill_sync_credentials`

| column | notes |
|---|---|
| `id` | text pk |
| `user_id` | owner, always set |
| `workspace_id` | null in personal mode; the future workspace scope |
| `label` | shown in the UI, free text |
| `token_hash` | `sha256(token)`, unique, never returned |
| `last_used_at` | set on every accepted delivery |
| `revoked_at` | soft revoke; a revoked token answers 401 |

`skill_sync_deliveries`

| column | notes |
|---|---|
| `id` | text pk |
| `credential_id` | which token delivered it |
| `user_id`, `workspace_id` | scope, copied for querying and for a future workspace view |
| `repo`, `ref`, `commit` | `owner/name` lowercased, branch, 40-hex sha |
| `skill_id` | the skill it applied to, null when nothing matched |
| `status` | `applied \| unchanged \| skipped_local_changes \| conflict \| failed \| ignored` |
| `error` | the failure message, when there is one |
| `created_at` | when the delivery was handled |

Unique on `(repo, ref, commit, skill_id)` so a redelivered push is a no-op.

Scope: both tables sit in the same `user_id` + nullable `workspace_id` shape as
`agent_skills`, so a workspace repository is a row with `workspace_id` set, not
a second system.

## Permissions

- Minting and revoking is a write procedure on the owner; workspace mode uses
  the existing `agent:update` RBAC check.
- The token is the endpoint's only authority. It is 32 random bytes
  (base64url), compared by hash, and revoked tokens answer 401. No user session
  is involved, so the endpoint must never accept a token from a query string or
  a body.

## Failure modes

| Situation | Behaviour |
|---|---|
| Unknown or revoked token | 401, no delivery row |
| Push to an untracked branch | 200, no delivery row |
| `deleted: true`, or `after` not a 40-hex sha | `ignored`, old skill kept |
| Skill edited locally since install | `skipped_local_changes`, old skill kept |
| `SKILL.md` malformed at the new commit | `failed` with the parse message, old skill kept |
| Vault/Market unreachable for a private repo | `failed`, old skill kept |
| Two deliveries race | the import lock serialises them; the second sees the commit already installed and records `unchanged` |
| Force push to an older commit | applied — in Git, HEAD is the truth |

## Slices

- **S1** — credential table, token minting and revocation, scope rules.
- **S2** — the endpoint: token → owner → matching skills → apply → delivery log.
- **S3** — the Settings surface: mint once, endpoint URL, recent deliveries.
