# lobehub-fork — spec

## Outcome

A skill installed from a GitHub repository stays current with that repository
without anyone opening LobeHub. A push to the branch the skill tracks updates
the installed skill automatically, and the owner can see what synced and what
did not.

## Users

- Now: the owner of this fork, in personal mode. Their skills live in Git; they
  trust those repositories the way they trust their own hands.
- Next: every member of a workspace whose skills come from one shared Git
  repository. The same rows, scoped by `workspace_id`.

## Constraints

- **Fork rule: everything lands on `main`.** No `canary` branch, no upstream PR.
- **Auto-apply is the default** for GitHub-sourced skills. It must never
  destroy a skill that was edited locally — skipping is correct, clobbering is
  not.
- Workspace support must arrive as a `workspace_id` on the same tables, not as
  a second schema.
- **No scheduler.** This deployment may not run one, so the trigger comes from
  GitHub, not from a cron.
- **Private repositories must work** with the owner's existing Vault GitHub
  token; the import path already reads it.
- New user-facing strings ship en-US and zh-CN by hand.

## Non-goals

- Forgejo/Gitea or any non-GitHub host.
- Notify-only mode, per-repository toggles, and the settings surface in the
  first feature — the model records the intent, the UI comes later.
- Replacing the existing manual "check for updates" flow. It stays and keeps
  working for skills that are not wired to a push.
- Delivery retries or a queue beyond what GitHub itself retries.
- The workspace feature itself. Only the scoping is prepared.

## Acceptance

- Mint a sync token, put it in a GitHub Action in the repository, push a
  changed `SKILL.md`: the installed skill's content and
  `upstream.installedCommit` match the new commit with no UI action.
- A skill with local edits is **skipped** and the delivery says so. No data is
  lost.
- A push to a branch no installed skill tracks changes nothing.
- A skill installed from a private repository updates using the Vault token.
- The same push delivered twice applies once.

## Design and decisions

- `.loop/design/skill-git-sync.md`
- `.loop/decisions/001-skill-git-sync.md`
