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

## Acceptance commands: what works in the verifier's worktree

`loop verdict` re-runs every acceptance command in a **fresh detached worktree with no `node_modules`** and no `init.sh`. Check every command against that before dispatch.

- Unit tests work as-is: bun walks up to the main checkout's `node_modules`.
- `bun run check --lint` and `bun run type-check` **do not** work there. The check CLI resolves tools from its own repo root only, and type-check resolves `@lobechat/*` to the main checkout's packages.
- Use the gate instead, which runs both in the attempt worktree, where the implementer's `bun install` lives, after proving that worktree is exactly the candidate:
  `"$(dirname "$(git rev-parse --path-format=absolute --git-common-dir)")"/.loop/gates.sh <F-xxx> - '<ere naming feature paths>' <lint paths…>`
- Do not write `cmd > log; ! grep … <log>`: acceptance runs under `bash -e`, so a non-zero `cmd` stops the command before the `grep` ever runs.
- A command that exits non-zero because a tool is missing is recorded as a plain `fail` and spends an attempt. It is not an `error`.

## Known baseline

- `bun run type-check` on `main` reports 6 errors, all `TS2322 MotionProxy is not assignable to MotionComponentType`: the app uses `motion@14`, `@lobehub/ui`'s published type is `typeof import('motion/react')` resolved against its own `motion@15`. Present in every `@lobehub/ui` release from 6.29.7 to 6.31.0. No upstream workflow runs a type check. Not caused by anything here; do not "fix" it in a feature.
- Acceptance therefore asserts that no type error names the feature's own files, via the gate above.

## Gotchas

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
