# Check for changes now — design (F-024)

Decision: `.loop/decisions/018-manual-sync-check.md`.
Reuses F-023 (`.loop/design/skill-auto-install-on-push.md`) and the sync service
(`.loop/design/skill-git-sync.md`).

## Flow

1. The user opens Skills → Git sync (the Git sync page) and presses **Check for changes
   now** in the Recent deliveries card header. The button is disabled (with a hint) when
   the caller has no active (non-revoked) sync token; while it runs it shows a loading
   state.
2. `agentSkills.checkSyncNow` (mutation, `skillWriteProcedure` → `agent:update` gate):
   - lists the caller's sync tokens (`SkillSyncCredentialModel.list()`, newest first) and
     takes the newest with `revokedAt === null`; none → `PRECONDITION_FAILED`
     (`Create a sync token before checking for changes.`).
   - calls `checkSkillSyncNow({ db: ctx.serverDB, credential: { credentialId, userId,
     workspaceId: ctx.workspaceId ?? null } })`.
3. `checkSkillSyncNow` (`apps/server/src/services/skill/skillSync.ts`):
   - reads the scope's installed skills (`AgentSkillModel.findGitHubInstalls()`);
   - builds repo + branch groups from skills that have `upstream`:
     - provider `forgejo` when `upstream.provider === 'forgejo'` (host = lowercased
       `upstream.host`, missing host skips the skill), else `github`;
     - key = provider + host + lowercased owner + lowercased repo + `upstream.ref`;
     - skills without `upstream` and pinned installs (`isCommit(upstream.ref)`) are skipped;
   - no groups → `{ checked: 0, outcomes: [] }` (no importer built, no network);
   - one `createSkillSyncImporter(db, credential)` for the whole check;
   - per group, in a stable order (repo display then ref):
     1. branch: `upstream.ref === 'HEAD'` → `importer.resolveDefaultBranch({ host, owner,
        provider, repo })`, else the ref itself;
     2. head: `importer.resolveBranchHead({ branch, host, owner, provider, repo })`
        (new public method on `SkillImporter`, reusing the private `resolveCommit` so the
        same GitHub / Forgejo reader and Vault token path is used);
     3. `applySkillSyncPush({ credential, db, push: { after: head, branch, deleted: false,
        name: repo, owner, provider, ...(forgejo ? { host } : {}) } })` — exactly the push
        path of F-001/F-016/F-023: matched skills applied (local edits stay
        `skipped_local_changes`), the commit scanned whole-repo and `new` candidates
        installed, delivery rows keyed by (repo, ref, commit, skillId);
     4. outcome `{ repo, ref: branch, commit: head, deliveries: results }`.
   - any failure in step 1–3 (ref/head resolution, apply) is caught: outcome
     `{ repo, ref, error: message }` (commit only when resolved), later groups still run.
   - `repo` in an outcome is the delivery log's repo string: `host/owner/name` lowercased
     for Forgejo, `owner/name` lowercased for GitHub.
   - returns `{ checked: outcomes.length, outcomes }`.

Ordering/outcome shape matters for the UI summary and the tests.

## Types (`packages/types/src/skill/index.ts`)

```ts
/** One outcome of the manual "check for changes now" per tracked repo + branch. */
export interface SkillSyncCheckOutcome {
  /** Branch head commit the check applied, when the branch resolved. */
  commit?: string;
  /** Delivery rows recorded by this check (empty when nothing new was recorded). */
  deliveries: { skillId: string | null; status: SkillSyncDeliveryStatus }[];
  /** Why this repository could not be checked. */
  error?: string;
  repo: string;
  ref: string;
}

export interface SkillSyncCheckSummary {
  checked: number;
  outcomes: SkillSyncCheckOutcome[];
}
```

Server `SkillSyncResult` (`{ skillId: string | null; status: SkillSyncDeliveryStatus }`)
is structurally identical to `deliveries[number]`.

## SkillImporter (`apps/server/src/services/skill/importer.ts`)

- `export interface RepoBranchSource { branch: string; host?: string; owner: string;
  provider?: 'github' | 'forgejo'; repo: string }` — `RepoSkillSource` can extend it
  (`RepoSkillSource extends RepoBranchSource { commit: string }`), both shapes stay
  assignable.
- `private repoCommitInfo(source: RepoBranchSource)` (currently takes `RepoSkillSource` and
  never reads `commit`).
- `async resolveBranchHead(source: RepoBranchSource): Promise<string>` — `return
  this.resolveCommit(this.repoCommitInfo(source))`. No archive read, no default-branch
  fallback.

Nothing else in the importer changes.

## Client

- `src/services/skill/index.ts`: `checkSyncNow(): Promise<SkillSyncCheckSummary>` →
  `lambdaClient.agentSkills.checkSyncNow.mutate()`.
- `src/features/Marketplace/Skills/github/useGitSyncCheck.ts` (new): mirrors
  `useGitSyncDeliveries` — state `{ check, checking, error, result }`, `check()` calls
  `agentSkillService.checkSyncNow()`, stores `result` or `error`, then awaits the
  `onSettled` callback (the page passes `() => deliveries.refresh()`), returns the summary
  or undefined. Unmount-safe (`alive` ref), no call on mount.
- `src/features/Marketplace/Skills/github/GitSyncPage.tsx`:
  - page creates `const check = useGitSyncCheck(() => deliveries.refresh())`;
  - `DeliveriesCard` gets `check` state and `hasActiveToken` (`credentials.some(c =>
    !c.revokedAt)`), renders in the card header a row: title on the left, the
    **Check for changes now** button on the right (disabled + hint text when
    `!hasActiveToken`, loading while `checking`);
  - after the button: the result line and error line:
    - `check.error` → `t('market.skills.gitSync.check.failed')` + error message (danger);
    - `check.result`: `checked === 0` → `check.empty`; else when any outcome has `error` →
      one `check.repoFailed` line per errored outcome (`{ repo, ref, error }`); else
      `applied = sum(deliveries where status === 'applied')` → `applied > 0` →
      `check.summary` (`{ repos: checked, applied }`), else `check.upToDate` (`{ repos }`).
    - Keep the deliveries list refresh after every successful check.

## Copy (en-US source in `packages/locales/src/default/setting.ts`, mirrored to
`locales/en-US/setting.json`, hand-translated in `locales/zh-CN/setting.json`)

| key | en-US | zh-CN |
| --- | --- | --- |
| `market.skills.gitSync.check.button` | Check for changes now | 立即检查更新 |
| `market.skills.gitSync.check.empty` | Nothing to check — no repository is synced yet. | 没有可检查的仓库 — 还没有同步任何仓库。 |
| `market.skills.gitSync.check.failed` | Couldn't check for changes. | 检查更新失败。 |
| `market.skills.gitSync.check.needsToken` | Add a sync token first to check for changes. | 请先添加同步令牌，再检查更新。 |
| `market.skills.gitSync.check.repoFailed` | {{repo}} ({{ref}}): {{error}} | {{repo}}（{{ref}}）：{{error}} |
| `market.skills.gitSync.check.summary` | Checked {{repos}} repositories — {{applied}} applied. | 已检查 {{repos}} 个仓库 — 应用了 {{applied}} 项更新。 |
| `market.skills.gitSync.check.upToDate` | Checked {{repos}} repositories — nothing new. | 已检查 {{repos}} 个仓库 — 没有新变化。 |

## Edge cases

- No active token → mutation throws PRECONDITION_FAILED; button disabled + `needsToken` hint.
- No tracked repo → `{ checked: 0, outcomes: [] }`; UI shows `check.empty`.
- Head already delivered/checked → `applySkillSyncPush` returns `[]` (delivery dedupe),
  nothing written; `upToDate`.
- Head never delivered, skills already at head → one `unchanged` row per matched skill
  (recorded by the push logic), so `applied` is 0 and `upToDate` shows (rows appear).
- Legacy `ref: 'HEAD'` → default branch resolved once by the check, again inside
  `applySkillSyncPush` when matched (unchanged behaviour); failure of the resolution is the
  outcome's `error`.
- Pinned installs (`ref` is a 40-hex commit) and skills without `upstream` are not checked.
- Two skills on the same repo + branch → one group, one head resolution, both matched by
  the apply.
- One repo's failure (deleted branch, token cannot read, rate limit) → `error` on that
  outcome; other groups still run; UI lists the error line and keeps going.
- Workspace scope: the mutation runs in the request's workspace; installed skills,
  credentials and rows all come from that scope (`workspaceId` on the rows).

## Tests

Server:

- `apps/server/src/services/skill/skillSync.checkNow.test.ts` (new, PGlite DB, `./importer`
  mocked like `skillSync.test.ts` — the mock class also exposes `resolveBranchHead`,
  `resolveDefaultBranch`, `discoverRepoSkillsAtCommit`, `importRepoSkillsAtCommit`):
  - tracked repo+branch: resolves head, applies at head (install/update rows recorded),
    outcome `{ repo, ref, commit, deliveries }`, `checked` matches;
  - repeat at the same head: no new rows, `deliveries: []`;
  - legacy `HEAD` ref: default branch resolved and used as the branch;
  - Forgejo repo: provider + host passed to `resolveBranchHead` and the apply, outcome repo
    is `host/owner/name`;
  - head resolution error on one group: error outcome, other group still checked;
  - two skills on the same repo+branch → one group / one head resolution;
  - no tracked repo → `{ checked: 0, outcomes: [] }`, importer not constructed;
  - pinned skill (`ref` = sha) and skill without `upstream` are not checked;
  - workspace credential → installed/rows carry the workspace.
- `apps/server/src/routers/lambda/agentSkills.checkSyncNow.test.ts` (new, like
  `agentSkills.syncDeliveries.test.ts`, `@/server/services/skill/skillSync` mocked with
  `checkSkillSyncNow`): no active token → PRECONDITION_FAILED, service not called; newest
  active token chosen (revoked newer one skipped) and passed as
  `{ credentialId, userId, workspaceId: null }`; workspace mode passes the workspace id;
  returns the service summary.
- `apps/server/src/services/skill/importer.commitScan.test.ts` (modified): add
  `resolveBranchHead` cases — GitHub and Forgejo: resolves the given branch through the
  provider reader (`GitHub.prototype.resolveCommit` / `Forgejo.prototype.resolveCommit`
  spies) and returns the sha; a missing Forgejo host throws SkillImportError; does not
  download an archive.

Client:

- `src/features/Marketplace/Skills/github/GitSyncPage.checkNow.test.tsx` (new; mocks
  `@/services/skill` like `GitSyncPage.test.tsx` plus `checkSyncNow`): button disabled with
  the `needsToken` hint when no active token (revoked-only list counts as none); clicking
  calls `checkSyncNow`, shows `check.summary` (and `upToDate` / `empty` variants), lists
  `check.repoFailed` lines for errored outcomes, shows `check.failed` + message on a
  rejected call, and refreshes the delivery list after a successful check. Existing
  GitSyncPage tests stay green (no `checkSyncNow` call on mount).

## Acceptance

- Command 1: root `bunx vitest run` over the server + client suites listed in the contract
  (with the `.loop/link-deps.sh` prelude), JSON report asserted for every named file.
- Command 2: `.loop/gates.sh F-024 - '<ere>' <changed files>` (lint + per-file type gate).
