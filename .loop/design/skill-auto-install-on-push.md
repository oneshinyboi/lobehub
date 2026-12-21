# Auto-install new skills found on a push — design (F-023)

Decisions: `.loop/decisions/016-new-skills-on-push.md`.
Flow reference: `.loop/design/git-sync-followups.md` ("Flow — new skill on push").
Signals / data model: `.loop/design/skill-git-sync.md` (delivery rows, upstream fields).

## Flow

1. A push arrives on the GitHub webhook or the native Forgejo webhook for a sync credential
   (provider + host + owner/repo + branch, commit `after`). `applySkillSyncPush` is the one
   shared path.
2. Existing step (unchanged): every installed skill tracking that provider/host/repo/branch
   (including legacy `ref: 'HEAD'` matched through the resolved default branch) is applied
   and gets its delivery row as today. No matched skill → the push stays a no-op (early
   return; no scan).
3. New step, only when the push is not deleted and `after` is a commit (Forgejo zero sha
   counts as deleted): scan the repository at `after` (pinned commit, whole repository, no
   path filter) with the discovery classification used by `discoverGitHubSkills`.
4. Candidates whose status is `new` are installed at the same commit through the existing
   import path (`saveGitHubSkill`), in path order.
5. Each installed skill records an `applied` delivery row (skillId = the new skill, repo /
   ref / commit as the push) and is appended to the returned results.
6. A `new` candidate that cannot be installed records `conflict` (SkillImportError CONFLICT)
   or `failed` (anything else) with `skillId: null` and an error that names the candidate
   path (`<path>: <message>`). Other candidates still run.
7. A scan failure (archive download or discovery throws) is caught: matched-skill outcomes
   are still recorded and returned, plus one `failed` row with `skillId: null` and the
   scan's error message.
8. Other candidate statuses (`unchanged`, `update`, `conflict`, `invalid`, `forbidden`) are
   not installed and record nothing — updates stay the per-skill apply of step 2.
9. A redelivered push: the matched skills' deliveries already exist (skipped), the scan now
   sees the auto-installed skill as `unchanged` (same commit/content) → nothing installed,
   no new rows; returned results `[]`.

## SkillImporter additions (`apps/server/src/services/skill/importer.ts`)

The sync path knows the repository coordinates and the pinned commit; it must not resolve a
branch head or the default branch, and it must not go through URL parsing (branch names can
contain `/`). Add two public methods that reuse the existing machinery:

- `discoverRepoSkillsAtCommit(source): Promise<GitHubSkillDiscovery>`

  ```ts
  source = {
    branch: string;            // push.branch
    commit: string;            // push.after (pinned — never resolved)
    host?: string;             // Forgejo host (lowercased); absent for GitHub
    owner: string;             // push.owner (as received)
    provider?: 'github' | 'forgejo';
    repo: string;              // push.name (as received)
  }
  ```

  Build `info: SkillRepoInfo` (`{ branch, host, owner, provider: 'forgejo', repo }` for
  Forgejo, `{ branch, owner, repo }` for GitHub; throw a SkillImportError for a Forgejo
  source without a host). Download the archive with `downloadCommitZip(info, commit)`, read
  it whole with `readGitHubArchive(buffer, '')`, and run the same classification that
  `discoverGitHubSkills` runs (extract the block that turns `directories` into candidates —
  `parseSkillMd`, `gitHubIdentifiers`, `findImportMatches`, `gitHubTarget`, `unchanged`,
  `workspaceRole` forbidden rule — into a shared private helper so both discovery methods
  give identical statuses). Return `{ candidates, commit, scope: this.importScope }`;
  candidates sorted by path as today.

- `importRepoSkillsAtCommit(source, paths): Promise<RepoSkillImportOutcome[]>`

  One archive download for all paths: download at `commit`, `readGitHubArchive(buffer, '')`,
  map directories by path; for each requested path (in the given order) `parseGitHubDirectory`,
  `snapshotUrl({ ...info, path }, commit)`, `saveGitHubSkill({ ...info, path }, sourceUrl, parsed,
  commit, undefined, /* expectedRevision */ null)`; catch errors per path. Outcome:
  `{ path, status: 'created' | 'updated' | 'unchanged' | 'conflict' | 'forbidden' | 'failed',
     skillId?: string, error?: string }` — `skillId` from `result.skill.id` on success,
  CONFLICT → `conflict`, other SkillImportError (or any error) → `failed`, `error` = message.
  The installed skill is therefore identical to a manual `importGitHubSkills` install:
  `source: 'market'`, upstream `{ provider, host, owner, repo, path, ref: source.branch,
  installedCommit: source.commit, installedFingerprint }`, generated identifier, manifest
  with repository + sourceUrl at the commit, stored resources and zip.

Do not change `discoverGitHubSkills`, `importGitHubSkills`, `importFromGitHub` or their
inputs (the UI flow and `packages/types` stay as they are). `gitHubCollection` stays the
URL-based path; the new methods are the coordinates-based path.

## applySkillSyncPush changes (`apps/server/src/services/skill/skillSync.ts`)

After the matched-skill loop (and after the early return for `matched.length === 0`):

```ts
if (!push.deleted && !(isForgejo && push.after === ZERO_SHA) && isCommit(push.after)) {
  // scan at push.after, install 'new' candidates, record rows
}
```

The scan and install use the same lazily created importer (`getImporter()`), so the
credential owner's Vault token path (GitHub or Forgejo host) is used.

Delivery rows use `SkillSyncDeliveryModel.record` with the same `repo` / `ref` (branch) /
`commit` (`push.after`) as the matched rows:

| outcome | status | skillId | error |
| --- | --- | --- | --- |
| installed (created / updated) | `applied` | new skill id | null |
| import returned unchanged | `unchanged` | existing skill id | null |
| import CONFLICT / FORBIDDEN | `conflict` | null | `<path>: <message>` |
| any other import failure | `failed` | null | `<path>: <message>` |
| scan/archive failure | `failed` | null | scan message |

Delivery key caveat: the unique key is `(repo, ref, commit, skillId)` and `skillId` null is a
single key, so a push has at most one none-skill row. Process failing candidates in path
order and let `record()` dedupe — the first failure's path + message is kept. (No schema
change; this matches the existing `skillId: null` semantics of the delivery log.)

Returned results: `SkillSyncResult.skillId` becomes `string | null`; matched-skill results
first (as today), then the inserted candidate rows in path order (`{ skillId, status }`).
Only inserted rows are pushed (same rule as the matched loop). `record()`'s `inserted: false`
on a redelivery keeps results `[]`.

## Failure modes

- Scan/archive download throws → matched outcomes already recorded; record one `failed`
  row (`skillId: null`, message) inside try/catch; never rethrow out of
  `applySkillSyncPush` for a scan failure.
- One candidate import throws → that candidate gets `conflict` / `failed`; the loop
  continues with the next candidate.
- Archive exceeds the scan limits (50k files / 128 MB / 200 skills) → SkillParseError →
  same as scan failure (failed row with the message).
- Redelivered push → no duplicate rows, no second install, results `[]`.
- Untracked repo/branch, tag push (`branch: null`), deleted push, non-sha `after` → no scan
  (no importer constructed).

## Tests

Update existing (approved):

- `apps/server/src/services/skill/skillSync.test.ts` — importer mock gains the two new
  methods (defaults: discovery `{ candidates: [], commit: pushedCommit, scope: 'scope' }`,
  import `[]`). The "unchanged without downloading", "skips locally edited" and "no
  recorded fingerprint" cases now construct the importer for the scan; assert the scan
  inputs (`commit: pushedCommit`, owner/repo/branch/provider) and that `applyGitHubUpdate`
  was not called, instead of "importer never constructed".
- `apps/server/src/services/skill/skillSync.defaultBranch.test.ts` — the real
  `SkillImporter` is used with a fetch stub that rejects every non-metadata URL; spy the
  new discovery method (and import method where needed) to return empty results so no
  archive request is made.
- `apps/server/src/router-hono/webhooks/__tests__/skillSync.test.ts` and
  `.../skillSync.forgejo.test.ts` — importer mock class gains the two methods
  (`vi.fn` defaults returning no candidates), so the handler tests keep their `results`
  assertions.

New suites (named by acceptance command 1):

- `apps/server/src/services/skill/skillSync.autoInstall.test.ts` (real PGlite DB, importer
  mocked like `skillSync.test.ts`):
  - push with a `new` candidate → discovery called with pinned `push.after` and provider
    coordinates; import called with the new candidate paths only; delivery row `applied`
    with the new skill id; result appended after the matched skill's result;
  - candidate statuses `unchanged`/`update`/`conflict`/`invalid`/`forbidden` → no import
    call for them, no rows;
  - failing candidate (CONFLICT → `conflict`; other error → `failed`) with `skillId: null`
    and `<path>: message`; a second candidate still installs;
  - scan throws → matched skill row still recorded, one `failed` row with `skillId: null`
    and the message;
  - untracked branch, tag (`branch: null`), deleted push, non-sha `after` → discovery and
    import not called, no rows;
  - redelivery (run twice) → one row per skill, one install, second results `[]`;
  - workspace credential → the installed skill row has `workspaceId` = the workspace;
  - Forgejo push → coordinates carry provider `forgejo` + host `forgejo.very…` (lowercased),
    `repo` is `host/owner/name`.
- `apps/server/src/services/skill/importer.commitScan.test.ts` (real PGlite DB, synthetic
  zips with `fflate`, `vi.spyOn(GitHub.prototype, 'downloadCommitZip')` /
  `Forgejo.prototype.downloadCommitZip` like `importer.githubCollection.test.ts` and
  `importer.forgejo.test.ts`; `resolveCommit`/`resolveDefaultBranch` spies assert they are
  never called):
  - discovery at a pinned GitHub commit: whole repo scanned, `new`/`invalid`/`conflict`
    classification, `commit` is the pinned sha, no `resolveCommit`/`resolveDefaultBranch`;
  - discovery at a pinned Forgejo commit: host + provider on the archive request, same
    classification;
  - import of chosen paths creates the skill with upstream `{ owner, repo, path, ref:
    branch, installedCommit: commit, installedFingerprint }` (plus `provider`/`host` for
    Forgejo), identifier and `manifest.sourceUrl` equal to the manual path, and returns
    `{ path, status: 'created', skillId }`; importing the same paths again → `unchanged`,
    no duplicate row;
  - import failure per path returns `conflict` / `failed` with `error` while the other path
    succeeds.

## Out of scope

Client/UI, routers, webhook handlers, schema/migrations, GitHub/Forgejo modules and
readers, removing vanished skills, rescanning without a push, per-repo opt-out.
