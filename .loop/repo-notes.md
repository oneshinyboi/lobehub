# Repo notes

Durable knowledge for every implementer session. Keep it short.

## Commands

- install: `bun install` (root `bun.lock`; `node_modules` already present)
- dev: `bun run dev:spa` (frontend only, proxies to :3010) — not needed for server tests
- test (one file): `cd packages/database && bunx vitest run --silent='passed-only' <file>`
- test (server): `cd apps/server && bunx vitest run --silent='passed-only' <file>`
- lint + related tests: `bun run check <paths…>`
- typecheck: `bun run type-check` (tsrs over `tsconfig.type-check.json`, whole repo)
- migrations live in `packages/database/migrations/NNNN_name.sql` + `meta/`; regenerate with the drizzle flow, never hand-edit `meta/` snapshots

## Conventions

- Server code reaches the database through `packages/database/src/models/*`, not ad-hoc drizzle in routers.
- TRPC procedures live in `apps/server/src/routers/lambda/*` and register in that directory's `index.ts`.
- Hono routes live in `apps/server/src/router-hono/**`, mounted by `src/app/(backend)` route shells.
- Ownership is `userId` + nullable `workspaceId` on every content table; personal mode runs with `workspaceId` undefined.
- User-facing strings: add to `packages/locales/src/default/*.ts`, mirror `locales/en-US/`, hand-translate `locales/zh-CN/`.
- Source and test files stay at or below 1200 lines.

## Known baseline

- `bun run type-check` is **red on `main`**, for reasons unrelated to any feature here:
  - `apps/server/src/router-hono/webhooks/handlers/linearCallback.ts(53,84)` implicit `any`
  - duplicate `framer-motion` type instances in `node_modules/.bun/` (two unrelated `MotionProxy`/`MotionValue` types)
- The pre-commit hook runs `npm run type-check` on `main` only, so commits to `main` need `HUSKY=0 git commit`. Feature branches are unaffected.
- Because of that baseline, acceptance never asserts a green whole-repo type check. It asserts that no type error names the feature's own files:
  `bun run type-check > /tmp/tc.log 2>&1; ! grep -E '<feature paths>' /tmp/tc.log`

## Gotchas

- `pnpm`-style commands in AGENTS.md are historical for deps here: the root lockfile is `bun.lock`.
- `bun run check` with no paths inspects staged/unstaged/untracked changes — in a clean checkout it finds nothing, so always pass explicit paths.
- The full `bun run type-check` is slow (whole repo). Budget for it.
- `SkillImporter` needs `(db, userId, workspaceId?, {githubToken, githubProxy, workspaceRole?})`; the Vault token resolver is only built inside the TRPC `skillProcedure` today.
- Skills are versioned (`agent_skill_versions`); the update path must go through the existing importer, not write `content` directly.

## Dead ends

- A scheduler/cron for update checks: this deployment may not run one.
- Reusing the SCM GitHub App webhook for skills: app-scoped, not user-scoped.
