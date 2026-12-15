# 003 — Name the skill on each Git sync delivery row, grouped by push

Status: accepted
Date: 2026-12-15

## Context

The Git sync view's Recent deliveries card (`GitSyncPage.tsx`, F-004) renders one
row per delivery: repo, ref, short commit, status tag and time. A push that
changes one skill and re-checks the rest writes one delivery per matched skill —
17 rows for the owner's `oneshinyboi/lobehub-skills` push (1 applied, 16
unchanged), every one sharing repo/ref/commit. The row never says which skill
it is about, so the 17 rows read as the same check repeating (observed on the
running product).

A delivery already carries `skill_id` → `agent_skills.id`. The row has no name
of its own and `listSyncDeliveries` returns the raw rows.

## Decision

1. `SkillSyncDeliverySummary` gains `skillName: string | null`.
   `SkillSyncDeliveryModel.list` left-joins `agent_skills` on `skill_id` and
   returns `agent_skills.name` as `skillName` (null when `skill_id` is null).
   No schema change, no migration — the join is read-only.
2. The deliveries card groups rows by push — `(repo, ref, commit)`. One header
   per push shows repo, branch, short commit, time and a per-status count
   summary (`1 Applied · 16 Up to date`); the per-skill rows beneath lead with
   the skill name and keep their status tag.
3. `unchanged` stays a recorded row and a visible label; en-US reads
   `Up to date` and zh-CN reads `已是最新` (the status value stays
   `unchanged`).

## Consequences

- Every delivery row names its skill, and one push reads as one block, so the
  50-row default page reads as about three pushes instead of 50 rows.
- `GitSyncPage.test.tsx` has to change: a status label can now appear in the
  group summary as well as in the row tag.
- The API shape grows one field; older clients ignore it.
- A soft-deleted skill still resolves its name through the join (the join does
  not filter `deleted_at`); a hard-deleted skill takes its rows with it through
  the cascade.

## Alternatives

- **Collapse a push to one count line.** Rejected: loses which skill applied,
  the one thing the log is read for.
- **Drop `unchanged` rows.** Rejected: they are the receipt that the push
  checked the other skills and left them alone.
- **Denormalise the skill name onto `skill_sync_deliveries`.** Rejected: schema
  change and migration for a read a join answers; the row already references
  the skill.
- **Resolve names client-side from the skills store.** Rejected: the view does
  not load the skill registry and would need a second fetch; the server already
  has the row's skill id.

## Revisit if

The deliveries list gains a per-push endpoint, or the limit is raised so one
push no longer spans the default page, or null-skill deliveries become common
enough that the `—` fallback needs a real label.
