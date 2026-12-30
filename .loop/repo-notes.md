# Repo notes

Durable knowledge for every implementer session. Keep it short.

## Commands

- install: `bun install` (reads `bunfig.toml`; no lockfile is tracked, `.gitignore` has `*.lock`)
- dev: `bun run dev:spa` (frontend only, proxies to :3010) — not needed for server tests
- test (one file): `cd packages/database && bunx vitest run --silent='passed-only' <file>`
- test (server): `cd apps/server && bunx vitest run --silent='passed-only' <file>`
- lint + related tests: `bun run check <paths…>` — always pass explicit paths
- typecheck: `bun run type-check` (tsrs over `tsconfig.type-check.json`, whole repo)
- migrations live in `packages/database/migrations/NNNN_name.sql` + `meta/`; regenerate with the drizzle flow, never hand-edit `meta/` snapshots

## Conventions

- Server code reaches the database through `packages/database/src/models/*`, not ad-hoc drizzle in routers.
- TRPC procedures live in `apps/server/src/routers/lambda/*` and register in that directory's `index.ts`.
- Hono routes live in `apps/server/src/router-hono/**`, mounted by `src/app/(backend)` route shells.
- Ownership is `userId` + nullable `workspaceId` on every content table; personal mode runs with `workspaceId` undefined.
- User-facing strings: add to `packages/locales/src/default/*.ts`, mirror `locales/en-US/`, hand-translate `locales/zh-CN/`.
- Source and test files stay at or below 1200 lines. The size gate runs on commit.

## This fork's branches and hooks

- **Everything happens on `main`** here. Upstream's `canary` (development) and `main` (release) both map to this `main`.
- The pre-commit hook (`.githooks/pre-commit`) no longer type-checks on `main`, because this `main` is the development branch. **Never use `HUSKY=0` to commit.** lint-staged and the size gate still run, and they work.
- Committing to `main` moves the base of any in-flight feature. Do not commit while a feature is between dispatch and land.

## Running the desktop app in a task: process safety (incident 2026-12-29, F-033 eval)

- The desktop app is also the **device gateway**: the user's running LobeHub instance is what connects
  an agent to this machine. Never signal, close or kill it. No `pkill` / `killall` / `kill -<pgid>` /
  `kill 0`, and no pattern kill (`pkill -f lobehub`, `pkill -f electron`, `pkill -f LobeHub`): the
  pattern also matches the tool shell that runs the command (`sh -c '... pkill -f lobehub ...'`), so
  the shell kills its own session, the device goes offline and the user has to restart LobeHub by hand
  (this blocked the F-033 evaluator twice).
- Launch a test copy **detached in its own session** and record its PID:
  `setsid nohup <app-binary> <args> >/tmp/app.log 2>&1 < /dev/null & echo "app=$!"`.
  Use a copy of the installed app (that owns `resources/core.asar`) with an isolated
  `--user-data-dir=/tmp/<profile>` and its own `--remote-debugging-port` — never the user's port
  (9333).
- Stop only the PID you started: `kill <pid>` (then `kill -9 <pid>` if needed), or quit it through CDP
  (`Browser.close` on its browser WebSocket). Never kill a process group, never kill by name.
- After stopping, verify with `ps -p <pid>` and confirm the shell and the device still respond
  (`echo ok`); the user's app must be untouched.
- Same rule for any other long-running process started in a tool shell (dev server, watcher, app copy).
- Planner: every feature contract whose manual checks launch the app must carry this rule in its
  `acceptance.manual` (evaluators read the contract manual checks, not repo-notes).

## One instrumented window at a time, closed when done

The user keeps their own LobeHub window (the only LobeHub the agents never touch). Besides it,
there must be **at most one** instrumented eval copy open on the desktop at any moment.

- Before launching an eval copy, check what is running:
  `ps -eo pid,args | grep '[.]lobe-eval/.*lobehub-desktop' | grep -v grep` and
  `niri msg -j windows` (app_id `lobehub`). If an eval copy that is not yours is alive, never
  start a second one: if another worker is active (`agent-loop status`) wait for its run; if it is
  a leftover from a finished task, close it cleanly through its CDP port (`Browser.close`) or its
  exact PID from the process list, then start yours.
- Run A/B sequentially, not side by side: start the base copy → measure → close it (CDP
  `Browser.close` or `kill <your pid>`, then confirm gone) → start the candidate copy → measure
  → close it. Keep screenshots/numbers in /tmp and compare later.
- Close the eval window + process as soon as the run ends (also on error paths) and verify:
  `ps -eo pid,args | grep '[.]lobe-eval/.*lobehub-desktop' | grep -v grep` prints nothing and
  `niri msg -j windows` shows no eval window. Never leave a copy open between turns or after you reply.
- Both worker role prompts carry this rule; the planner includes it in every contract whose manual
  checks launch the app.

## Disk: clean landed worktrees as you go (2026-12-29)

- `/home` is btrfs, 930G, and was at **97 % metadata** (~16.5G of 17G metadata chunks, device fully
  allocated) with 97G "free" data — new files failed with `ENOSPC` even though `df` showed space.
  The cause is millions of files in per-attempt `node_modules` copies under `.loop/worktrees/`.
- Routine after every land: remove the landed attempt's worktree
  (`git worktree remove --force .loop/worktrees/F-0XX-aN`), prune stale verify worktrees
  (`git worktree prune`; `verify-*` older than the current verdict), and remove the landed
  `feature/F-0XX-aN` branch if no longer needed. Do it in the background when removing several
  (each `node_modules` tree takes ~30–60 s) and check
  `btrfs filesystem usage /home | grep Metadata` stays below ~90 %.
- Never remove the worktree of the feature currently in flight, the running evaluator's `verify-*`
  or `.lobe-eval` dirs, or the main checkout.
- `~/.lobe-eval/` and `/tmp/F-*` hold evaluator app copies — stale ones are safe to delete once the
  feature has landed.

## Acceptance commands: what works in the verifier's worktree

`loop verdict` re-runs every acceptance command in a **fresh detached worktree with no `node_modules`** and no `init.sh`. Check every command against that before dispatch.

- Unit tests run as-is only when the test never reaches a workspace package that imports a
  tsconfig alias. Bun borrows the main checkout's `node_modules`, whose relative `@lobechat/*`
  symlinks point at the MAIN checkout's `packages/…` (e.g. `@lobechat/edge-config` →
  `packages/edge-config/src/index.ts`, which imports `@/envs/app`). That path is outside the
  worktree's tsconfig `include`, so the alias is not mapped and the suite fails to load with
  `Cannot find package '@/envs/app'` (7 of 8 F-022 server suites; `connector/exec.test.ts`
  passed because it never reaches edge-config). Confirmed on base and on the candidate.
- So an acceptance command that runs such tests must provision the fresh worktree first —
  reflink copy from main, ~20 s, no disk:
  `D="$(dirname "$(git rev-parse --path-format=absolute --git-common-dir)")"; if [ ! -d node_modules ]; then sh "$D/.loop/link-deps.sh" "$D" "$PWD"; fi; …`
  before `bunx vitest run …` (same prelude as F-013; command 1 of F-022). `link-deps.sh`
  refuses unless `$PWD` is under `.loop/worktrees/` — the verifier's detached worktree is.
- `bun run check --lint` and `bun run type-check` **do not** work there. The check CLI resolves tools from its own repo root only, and type-check resolves `@lobechat/*` to the main checkout's packages.
- So the attempt worktree (and any fresh verify worktree that runs tests reaching workspace packages) needs a dependency tree of its own. Do not `bun install` there: no lockfile is tracked, so it re-resolves from the registry and may differ from the tree being verified. Instead copy `main`'s tree by reflink, which takes about 20 seconds and no disk:
  `"<repo root>"/.loop/link-deps.sh "<repo root>" "<worktree>"` (both paths absolute)
  It copies the root `node_modules` and every per-package `node_modules`, then proves `@lobechat/database` resolves inside the worktree.
- Use the gate instead, which runs both in the attempt worktree after proving that worktree is exactly the candidate:
  `"$(dirname "$(git rev-parse --path-format=absolute --git-common-dir)")"/.loop/gates.sh <F-xxx> - '<ere naming feature paths>' <lint paths…>`
- The gate's lint step **fails if lint rewrites anything**, because `bun run check --lint` autofixes and a candidate must already be formatted. Before submitting, run `bun run check <changed files> --lint` in the attempt worktree, review the diff, and commit it. Otherwise the gate tells you which files it would have changed.
- Do not write `cmd > log; ! grep … <log>`: acceptance runs under `bash -e`, so a non-zero `cmd` stops the command before the `grep` ever runs.
- A command that exits non-zero because a tool is missing is recorded as a plain `fail` and spends an attempt. It is not an `error`.
- **Vitest passes when a named test file does not exist.** Given a mix of real and missing files it runs the real ones, exits 0 and says nothing about the rest. So a command that names a new test file proves nothing on the base. Use the JSON reporter and assert the file is in `r.testResults`, remove the report file before the run, and use `&&` so a failed run never reaches the check. See F-002's first command for the exact shape.
- Prove every acceptance command in three states before dispatching: on the base it must **fail**, with a candidate that has the test but not the fix it must **fail on the assertion**, and with the full fix it must **pass**. A command that passes on the base is not a gate.

## Known baseline

- `bun run type-check` on `main` reports 6 errors, all `TS2322 MotionProxy is not assignable to MotionComponentType`: the app uses `motion@14`, `@lobehub/ui`'s published type is `typeof import('motion/react')` resolved against its own `motion@15`. Present in every `@lobehub/ui` release from 6.29.7 to 6.31.0. No upstream workflow runs a type check. Not caused by anything here; do not "fix" it in a feature.
- Acceptance therefore asserts that no type error names the feature's own files, via the gate above.

## Self-hosted workspace epic (F-007+)

- Overlay branch: `feat/workspace-phase-0` @ `f2bb3d9ccc` — 35 commits, 121 files, based on
  `main@2.3.6` (`fb729deeb5`). It is merged into `main` by F-007; never rebase or rewrite it.
- Read `docs/selfhosted/CONTEXT.md` (invariants I1–I8) and `SELFHOSTED.md` (the inventory of
  upstream files the overlay touches) before touching any `selfhosted/` code. Upstream files
  only carry a one-line re-export (or the recorded small edit) and must be in the inventory.
- Trial merge of `feat/workspace-phase-0` onto `main` (2.3.9) conflicts only in
  `apps/server/src/routers/lambda/agentQuota.ts` (content). The four auto-merges were
  `agentQuota.ingestSnapshot.test.ts`, `packages/business/const/src/index.ts`,
  `packages/const/src/apiKeyScope.ts`, `src/features/AgentTasks/AgentTaskDetail/TopicChatDrawer/index.tsx`.
- Upstream 2.3.9 added two workspace-scoped routers the overlay's fixture predates:
  `apps/server/src/routers/lambda/agentInbox.ts` and `agentSkillRegistry.ts` (both compose
  `wsCompatProcedure`); `agentShare.ts` was removed upstream. The WS-6 source inventory in
  `selfhosted/__tests__/fixtures/workspaceScopedRouters.ts` must match the merged tree.
- Selfhosted suite: `bunx vitest run selfhosted` — 27 test files. The WS-6 matrix scans the
  tree and resolves routers by middleware function identity, so a stale fixture or a
  re-export that stops composing fails there.
- The upstream stub test `packages/business-server/src/trpc-middlewares/workspaceAuth.test.ts`
  is deleted by the overlay (it asserted the old pass-through); its replacement is
  `selfhosted/server/__tests__/workspaceAuth.test.ts`. F-007 allowlists the deletion.
- Git skill sync on main is already workspace-aware: skill procedures compose
  `wsCompatProcedure`, `skill_sync_credentials` / `skill_sync_deliveries` carry nullable
  `workspace_id`, and `applySkillSyncPush` builds its importer with the credential's
  `workspaceId`. F-007 leaves those files untouched and re-runs their suites.

## Gotchas

- A new router that composes `wsProcedure` / `wsMemberProcedure` / `wsCompatProcedure` must be added to `selfhosted/__tests__/fixtures/workspaceScopedRouters.ts`; `bunx vitest run selfhosted/__tests__/crossWorkspaceMatrix.test.ts` rescans the tree and fails on drift (and calls every ws-scoped procedure with a foreign workspace id — it must answer FORBIDDEN).
- `bun run db:generate` writes the migration SQL + `meta/` snapshot + journal AND rewrites `docs/development/database-schema.dbml`, and prunes old snapshots — include the DBML in the candidate. Never hand-edit `meta/`. Tests run against PGlite built from `packages/database/migrations`, so the migration is exercised by `getTestDB()` suites.
- `HtmlDocumentFrame` renders in exactly three places: `PageEditor/HtmlPageBody.tsx`, `Portal/Document/Body.tsx` (`renderMode.mode === 'html'`), `AgentGoals/ProcessControl/GoalReportPage.tsx`. The chat artifact renderer (`Portal/Artifacts/Body/Renderer/HTML.tsx` → `InlineHtmlPreview`), `PreviewDrawer`, `GoalReportFullscreen`, the share app and Canvas use `HtmlPreview`/`InlineHtmlPreview` instead — changes to `HtmlDocumentFrame` do not reach them.
- `HtmlPreviewIframe` (in `@lobehub/ui`, not editable here) builds its own `srcDoc` and auto-height from `lobe-html-resize` messages (`frameId` scoped); extra frame scripts must be injected through the `content` string passed to it, and its `ref` prop exposes the iframe element for `event.source` checks.
- `PageEditor.tsx` HTML branch is a `Flexbox` column (`styles.artifactContent`) inside the row `contentWrapper` (the scroll host); `HtmlPageBody`'s wrapper div has `overflow: hidden` (automatic min-height 0 as a flex item), and `DocumentLikes` / `DocumentComments` only render in workspace mode (`useActiveWorkspaceId`).
- No lockfile is tracked, upstream or here, and upstream's CI runs a plain `pnpm install`. Every install resolves live from the registry, so versions can move between installs. If errors appear that name no feature file, reinstall before suspecting the candidate.
- `bunfig.toml` sets `linker = "hoisted"`. Upstream declares `publicHoistPattern` in `pnpm-workspace.yaml`; bun ignores that key, and without the hoisted linker the formatter plugins stay nested and `prettier`, `remark` and `stylelint` all fail with "Cannot find package …". Keep the two files saying the same thing.
- `tools/agent-loop/**` and `.loop/**` are excluded from prettier, remark and oxlint, like the other vendored trees. Reformatting the kit pushed `flow.mjs` past 1200 lines, and re-keying `.loop/contracts/*.json` changes the hash the ledger verifies. Do not remove those ignore entries.
- After `bun install`, `packages/i18n-extractor/src/bin.ts` shows a mode-only change (it is a package bin). Harmless; leave it unstaged.
- `pnpm`-style commands in AGENTS.md are historical for deps here; the local lockfile is `bun.lock`.
- The full `bun run type-check` is slow (whole repo). Budget for it.
- `SkillImporter` needs `(db, userId, workspaceId?, {githubToken, githubProxy, workspaceRole?})`; the Vault token resolver is only built inside the TRPC `skillProcedure` today.
- Skills are versioned (`agent_skill_versions`); the update path must go through the existing importer, not write `content` directly.
- A GitHub-imported skill is stored with `source: 'market'` (see `saveGitHubSkill` and `findGitHubInstalls`). The client's GitHub grouping only reads `source === 'user'`, which is the bug F-002 fixes on the client side.

## Dead ends

- A scheduler/cron for update checks: this deployment may not run one.
- Reusing the SCM GitHub App webhook for skills: app-scoped, not user-scoped.
- Reinstalling to fix type errors that name no feature file: it re-resolves from the registry and moves the count around without changing the cause.
- Hand-linking formatter plugins into `node_modules`: the hoisted linker is the real fix, and a hand link is lost on the next install.

## Eval focus hygiene: visible and painting, never stealing focus

The harness preflight only counts rAF frames: the eval window must be **visible and painting** on the active workspace (not minimized, not covered, not on an inactive workspace). It does **not** need OS focus.

- Launch: record the user's focused window first (`niri msg -j focused-window` → `id`), then after starting the copy hand focus straight back (`niri msg action focus-window --id <id>`); make the new window floating (`niri msg action toggle-window-floating` while it is focused) so it does not reflow the user's tiled layout.
- Never call `Page.bringToFront` or `niri msg action focus-window` on the eval window as a precondition. Only if the rAF preflight refuses because the window isn't painting: focus it, pass the preflight, refocus the user's window immediately.
- `working` (and anything measuring infinite animations): the app pauses infinite CSS animations on blur when `!document.hasFocus()` (`apps/desktop/src/preload/backgroundAnimations.ts`), so `document.hasFocus()` must read true. Do that with CDP `Emulation.setFocusEmulationEnabled { enabled: true }` on the page target — verified to make `document.hasFocus()` true, fire a `focus` event (resuming paused animations), survive real blur, and keep animations advancing on an unfocused visible window — instead of taking OS focus. Turn it off afterwards.
- Blur-pause checks need one real blur → focus pair; keep it brief and restore the user's window right after.
- `hidden`: minimize through the app's own IPC (`window.electronAPI.invoke('windows.minimizeWindow')`) rather than switching the user's active workspace. The hidden scenario needs no screen and no focus.
- Restore the user's previous focus before returning.
