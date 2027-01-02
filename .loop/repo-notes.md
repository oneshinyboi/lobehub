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

- **The native app's lambda tRPC calls need the `Oidc-Auth` header, not `Authorization`.** The server's lambda tRPC
  context (`packages/trpc/src/lambda/context.ts`) authenticates only from `Oidc-Auth`
  (`LOBE_CHAT_OIDC_AUTH_HEADER`); `Authorization: Bearer` is for the REST `/api/v1` clients and `/trpc/lambda/*`
  answers 401 to it. The Electron app's backend proxy sets `Oidc-Auth` on proxied requests. (F-110 evaluator, 2027-01-01.)

## Dead ends

- A scheduler/cron for update checks: this deployment may not run one.
- Reusing the SCM GitHub App webhook for skills: app-scoped, not user-scoped.
- Reinstalling to fix type errors that name no feature file: it re-resolves from the registry and moves the count around without changing the cause.
- Hand-linking formatter plugins into `node_modules`: the hoisted linker is the real fix, and a hand link is lost on the next install.

## Eval runs: headless cage desk only; copies isolated (side by side allowed)

Every app run for a feature — measurements and manual checks — happens inside a headless cage
desk, never on the host display. The harness setup recipe is in
`apps/desktop/scripts/perf/README.md`.

- Start one desk per run (`niri-computer-use desk start --size 2560x1440 <name>`) and launch the
  app copy inside its env (`XDG_RUNTIME_DIR=/run/user/1000/ncu-d/<name>`, `WAYLAND_DISPLAY=wayland-1`,
  `NIRI_SOCKET`, `DBUS_SESSION_BUS_ADDRESS`, `AT_SPI_BUS_ADDRESS`, `TMPDIR` from the desk record),
  with an isolated profile copy and its own CDP port. The desk is headless (its own niri/dbus,
  `WLR_BACKENDS=headless`, 2560x1440 @ 60 Hz, hardware GPU): no window on the user's display, no
  host niri focus/workspace actions, the user's own LobeHub window is never touched.
- **Copies may run side by side (limit lifted, decision 034):** the LobeHub reference and the
  native app (and base/candidate) may be alive together in the same desk for comparison. Every
  instance keeps its own profile dir, its own CDP port / `MYGO_AUTOMATION` socket and its recorded
  PID; stop only the PIDs you started. Performance measurements still run one copy at a time in a
  quiet desk. Keep screenshots/numbers in /tmp.
- **One desk at a time**, and close everything when the run ends (also on error paths): close the
  app copy, `niri-computer-use desk stop <name>`. Verify with the process list
  (`ps -eo pid,args | grep '[.]lobe-eval/.*lobehub-desktop'` prints nothing) and
  `niri-computer-use desk list` (no desk left). Never leave a copy or desk between turns or after
  you reply.
- Inside the desk the window has the desk's own focus, so animations (`working`) run without any
  host focus; `hidden` is measured by minimizing through the app's own IPC
  (`window.electronAPI.invoke('windows.minimizeWindow')`). No `Page.bringToFront` or host
  `niri msg` actions are needed.
- If an eval copy that is not yours is alive, never start a second one: if another worker is active
  (`agent-loop status`) wait for its run, else close the leftover cleanly through its CDP port
  (`Browser.close`) or its exact PID from the process list.
- Both worker role prompts carry this rule; the planner puts the desk-only recipe in every
  contract whose manual checks launch the app.

## Native desktop (MyGo) app in a task (from 2026-12-31)

- Private headless desk: each feature/worker spawns its own — `niri-computer-use desk start <name>` (e.g. `desk start f055`; 1920x1080; several desks may run at once). Endpoints in
  `niri-computer-use desk list`: desk dir (e.g. `/run/user/1000/ncu-d/<name>`), Wayland display
  (`wayland-1`), session bus address. Stop only your own desk with `niri-computer-use desk stop <name>`; never
  leave a desk or an app copy running after the task.
- Run a MyGo app inside the desk: build first, then launch the binary detached and record its
  PID: `cd apps/desktop-mygo && go build -o /tmp/lobehub-desktop ./cmd/lobehub-desktop` then
  `setsid nohup env XDG_RUNTIME_DIR=<desk dir> WAYLAND_DISPLAY=<wayland display> DBUS_SESSION_BUS_ADDRESS=<desk session bus> /tmp/lobehub-desktop >/tmp/app.log 2>&1 < /dev/null & echo "pid=$!"`.
  Stop only that PID; never pkill / killall / pattern-kill (a pattern also hits the tool shell).
- Observe: `niri-agent-desk` tools (`desktop_state`, `screenshot`), or `grim` with the desk's
  Wayland display; AT-SPI via the MCP `elements` call. Driving via the desk MCP is read-only on
  niri 26.12 (acquire_desktop -> read_only), so drive the app with its own automation socket:
  `MYGO_AUTOMATION=/tmp/<name>.sock` (a MyGo app that imports
  `github.com/egoist/mygo/plugins/automation` and is built without `mygo_noinspector`), CLI:
  `go build -o /tmp/mygo-automation github.com/egoist/mygo/plugins/automation/cmd/mygo-automation`
  then `/tmp/mygo-automation open --socket /tmp/<name>.sock` and `snapshot`, `press`, `fill`,
  `key`, `type`, `wheel`, `screenshot`. Compositor keyboard: `wtype -k ...`.
- Headless UI tests: `ui.Tester` (Go tests need no display). `go vet`/`go test` run offline:
  Go 1.27.5 is on PATH and the module cache has MyGo v1.0.0-beta.19 and its deps
  (`GOPROXY=off go build ./...` works). `ui` signals are main-thread only (writing one from a
  goroutine logs a warning; use `ui.Current().Post`).
- A `ui.WebView` inside native UI is an opaque `webview` element to the automation plugin: no
  eval/snapshot/CapturePage through it yet (MyGo fork patch P1, decision 033). `Window.CapturePage`
  and the automation screenshot show a hole where the webview draws; the desk (compositor)
  screenshot shows the page.

## Working agreement — native desktop (user, 2026-12-31)

- Prefer existing, well-maintained Go libraries over hand-written code when they fit the
  outcome; the agents should make their lives easy in the implementation, but never at the
  cost of the outcome (parity, behaviour, performance). Standard library + a proven library
  beats a bespoke reimplementation; a library that only covers part of the outcome does not.

## Housekeeping (planner)

- After a feature lands, remove its attempt worktree: `git worktree remove --force .loop/worktrees/F-0XX-a1` (only the in-flight feature's worktree stays); `git worktree prune`; check with `git worktree list` and `du -sh .loop/worktrees`.
- Watch `df -h /home`: each attempt worktree carries `node_modules` (several GB). Remove landed ones after every PASS, and stale `verify-*` worktrees left by evaluators.
- Never remove another live attempt's worktree or a fork repo's in-flight worktree.

## Feature, UX and UI parity — all equally important (user, 2027-01-01)

Feature parity, UX parity and UI parity are all equally important (user, 2027-01-01): the same
capabilities, the same flows and the same look. The native app must match LobeHub's **UI** as
closely as its behaviour: screens, layout, chrome and
controls — not only the features behind them. The ledger must hold the missing UI surfaces as
features (audit LobeHub's routes under `src/routes/(main)/*` and the Electron chrome under
`src/features/Electron/*` — tab bar, titlebar, navigation — against the native shell's sections).

**UI parity workflow (decision 034, design/ui-parity-workflow.md) — the goal is the
specification; the reference is mapped by the workers.**
- The goal is the specification; the contract is a means to an end and the goal is strictly above
  it, everywhere. For UI the goal names LobeHub as the reference: what LobeHub does (its source and
  the running app) is the requirement — not the contract's or the planner's description of it.
- Reference: this repo's source (`src/features/…`, `src/routes/…`, `packages/…`) and the running
  app — the LobeHub desktop built from this repo (`apps/desktop`, isolated `--user-data-dir`, own
  `--remote-debugging-port`, headless cage desk, CDP) or the LobeHub web app at the same viewport.
  Where a capture and the source disagree, the running app wins.
- Implementer: before writing code, map what LobeHub does for the feature (structure: what sits
  where; elements; wording; states; interactions; data sources) and write it to
  `.loop/maps/F-0xx.md` — committed in the candidate and listed in `paths`. Implement from the map
  and the goal. If the contract contradicts the reference, the goal wins: report a contract defect.
- Evaluator: map the reference yourself (source + instrumented app), run the reference and the
  candidate in the same desk and compare the same state (viewport, data, steps), and record what
  the reference does beside what the candidate does. Contract-conformant but reference-divergent
  → `fail`; a contract that contradicts the reference → `contract_defect`.
- Planner: the contract is a brief — goal, the reference it serves, the bounds (paths, invariants,
  outOfScope), acceptance commands, test policy. Never restate what LobeHub does in a contract;
  `provides` and manual checks only where they say something the goal does not. No element names,
  keys, dimensions or mechanisms.
- Copies may run side by side: the one-copy limit is lifted (see "Eval runs"). Isolation stays.
- Known parity gaps from the user's screenshot review (2027-01-01, not fixed yet): sidebar Recents
  lists agents (LobeHub: Home/Recents → types 'sidebar' → recent chats + pages); topic header
  above the tab strip (LobeHub: TabBar in the TitleBar, header inside the conversation route
  below); two left columns (LobeHub: one nav panel, route swaps it — /agent/:id → AgentSidebar).

### Match the UI look and flow — and read LobeHub's source for what a screenshot cannot show (user, 2026-01-01)

The native UI must **generally match LobeHub's look and flow** — the same screens, layout, elements,
wording, icons, spacing as a whole, the same interaction flows. It does NOT need pixel-level
matching; do not spend time chasing small pixel differences ("too far, would be a waste of time").
Screenshots show the look but not the interactions: when a behaviour cannot be seen in a screenshot
(hover/focus/disabled states, keyboard shortcuts, menu open/close, what a click does, ordering,
validation, persistence, loading/error paths), read LobeHub's source (src/features/…, src/routes/…,
apps/desktop/src/…, node_modules/@lobehub/ui) and judge the native behaviour against the code as
well. For every gap say whether you compared screens or read source.

## Direct edits (no loop) — decision 035

The planner may commit directly, without a contract, implementer or evaluator, only the
non-behavioural class:
- documentation of the current state: `apps/desktop-mygo/README.md` and other docs describing what
  the code already does; `.loop/**` records;
- comments;
- generated output — run the generator the change's input requires;
- formatting-only / lockfile churn from a landed change, tests green.

Never direct, however small: anything a user can see or the app does — the native UI and its copy,
behaviour, shipped config, dependencies, behaviour tests. Size is never the boundary; several
quick edits that together change behaviour are one feature.
Record every direct edit (sha + one line) in `.loop/direct-edits.md` the same turn, and name it in
the reply. A doc never substitutes for a fix.

## Product audits (agent-loop-kit 94b3a75)

For a product pass (UI parity sweep, flow check after several landings) use the kit's audit flow, not a
hand-made `lh task create`:

- `agent-loop audit start "<title>" --question "..."` (or `--question-file <file>`, optional `--base <sha>`)
  starts a fresh Loop Evaluator with no contract and no candidate SHA; recorded in `.loop/audits.json`
  (`A-001`, …), autoContinue on. Re-running with the same title+base reuses the audit.
- The evaluator ends with `agent-loop audit report A-001 --summary "..." [--notes <file>] --task <taskId>`
  — records the report, saves notes to `.loop/audits/A-001.md`, completes the task and wakes the planner.
- `agent-loop audit list` lists audits and reports.
- T-342 (UI parity audit) predates the command and stands as a plain task.
