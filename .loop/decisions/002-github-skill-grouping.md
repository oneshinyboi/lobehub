# 002 — Group GitHub-installed skills by their tracked address, not by `source`

Status: accepted
Date: 2026-12-14

## Context

A skill installed from GitHub is stored with `source: 'market'` and an `upstream`
address. Three server pieces agree on that: `saveGitHubSkill` creates it that
way, `findGitHubInstalls` looks it up that way, and the importer tests pin it.

The client disagrees. `githubSkillUrl` in
`src/features/Marketplace/Skills/github/githubInstalled.ts` returns `null`
unless `source === 'user'`, and `useInstalledGithubSkills` reads only
`getUserAgentSkills`. So a GitHub import never reaches the "From GitHub" group.
Confirmed on the running product: a skill imported from GitHub lands in the
store's "Installed" group instead.

The two sides came from upstream commits four days apart (#23453 on 2026-11-19
and #23698 on 2026-11-23). Upstream `canary` still carries the mismatch, so it
returns on every upstream merge until it is fixed there too.

The skill still works. `source` only decides grouping, so the agent loads it.
What is lost is the GitHub row: the repo address and the Update button.

## Decision

Fix the client so a skill's GitHub address decides its group. Keep writing
`source: 'market'`.

Three client changes, all of which are needed:

1. `githubSkillUrl` accepts a `'market'` row that has `upstream` or a GitHub
   `sourceUrl`.
2. `useInstalledGithubSkills` reads the whole installed list, not only the
   `'user'` rows.
3. The store's "Installed" grid excludes rows with a GitHub address, so a skill
   is not listed in two groups.

### The selectors must not change

`getMarketAgentSkills` is not only the store's "Installed" grid. It is read in
eight places, and two of them make it load-bearing for the runtime:

- `ensureAgentMarketSkills` adds every market skill's identifier to the set an
  agent may load. A GitHub skill removed from that list can no longer be used
  by an agent.
- `useMarketSkillInstall` decides "installed", and finds the row id for
  uninstall, only by looking in the market list. `SkillDetail` looks the skill
  up there too.

So `getMarketAgentSkills` and `getUserAgentSkills` keep returning what they
return today. Change 3 is a filter applied where the grid draws its rows
(`useInstalledSkills` in `SkillsPage.tsx`), not a change to the selector.
The chat input's tool picker, the agent editor and the settings skill list are
not touched.

## Consequences

- No migration. Existing rows are already right; only the reading of them was.
- The server is untouched, so `checkGitHubUpdates`, `applyGitHubUpdate` and the
  import tests keep their meaning.
- The fix is small and in three client files, so an upstream merge that does not
  touch them keeps it. A merge that does will conflict visibly rather than
  silently revert.
- A GitHub-tracked row is now identified in two ways on the client, by helper
  rather than by `source`. That is the cost: one helper to keep in sync.

## Alternatives

- **Write `source: 'user'` for GitHub imports.** Rejected. It means rewriting
  `findGitHubInstalls`, the importer tests and `ensure.ts`'s market checks, plus
  a data migration for rows already stored as `'market'`. The server side is the
  larger and better-tested half; moving it is the more expensive direction.
- **Leave it and let F-002 add its own row.** Rejected. It leaves the same
  skill in two places and builds the auto-sync surface on a grouping that is
  known to be wrong.

## Revisit if

Upstream fixes it on `canary`. Then take upstream's version and drop ours. If
upstream instead moves GitHub imports to `source: 'user'`, this record is
superseded and the server side becomes the right one.
