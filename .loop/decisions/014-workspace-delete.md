# 014 — Deleting a workspace: the model exists, nothing exposes it — owner-only delete on the General page

Status: accepted — 2026-12-20
Features: F-020

## Context

Diamond asked where the option to delete a workspace is (2026-12-19). There is none in the
self-hosted build:

- `selfhosted/server/routers/workspace.ts` exposes `checkSlugAvailable`, `create`,
  `ensureMarketOrganization`, `getById`, `getMyStatistics`, `getSettings`, `getStatistics`,
  `list`, `update` — no `delete` procedure (and `workspaceMember` has no "leave" either).
- Workspace settings → General (F-012) edits the name and URL/slug and shows the role and
  workspace ID — no delete. The switcher (desktop user panel + mobile Me list, F-014) only
  lists and creates; the `lh workspace` CLI has no delete command either.
- The database model already has `WorkspaceModel.delete(id)`
  (`packages/database/src/models/workspace.ts`): it refuses while an agent-transfer job
  still touches the workspace (throws the `AGENT_TRANSFER_PENDING_OWNER_DELETE` sentinel),
  then deletes the `workspaces` row where `primary_owner_id = caller`. Every
  workspace-scoped FK cascades with the row **except** `environments.workspace_id`, which
  is `onDelete: 'restrict'` — a workspace that still has an environment row cannot be
  deleted until the environments are removed (`Workspace settings → Environments & vault`,
  which is always present in this build).
- Roles: invitations and `updateRole` only assign admin/member/viewer — the `owner` role
  is the creator's (`workspaces.primary_owner_id`). `wsOwnerProcedure` already exists in
  `selfhosted/server/workspaceAuth.ts`, so an owner-only gate lines up with the model's
  `primary_owner_id` check.
- Upstream cloud locale keys `workspace.general.delete.*` already exist (en-US, zh-CN and
  `packages/locales/src/default/setting.ts`) but no OSS UI uses them. Some of that copy is
  cloud-billing only (subscription / billing / spend warnings) and must not be shown here.
  The type-to-confirm copy (`warning.lead`, `warning.items.*`, `confirm.content`,
  `confirm.ok`, `confirm.title`) fits the self-hosted product.
- Audit log: `workspace_audit_logs.workspace_id` is `on delete cascade` — a
  `workspace.deleted` entry written before the delete would be deleted with the workspace,
  so no audit entry is recorded (there is nowhere for it to live).

## Decision

**F-020 — owner-only delete workspace: a `workspace.delete` mutation + a Danger zone on the
General page.**

- **Server** — `delete` mutation on the selfhosted workspace router (`wsOwnerProcedure`,
  no input) calling `new WorkspaceModel(db, ctx.userId).delete(ctx.workspaceId)`:
  - the model's pending-transfer sentinel (`AGENT_TRANSFER_PENDING_OWNER_DELETE`) is mapped
    to `TRPCError` code `PRECONDITION_FAILED` with a stable message including
    `agent transfer`;
  - a Postgres foreign-key violation (code `23503`) from the `environments` restrict is
    mapped to `PRECONDITION_FAILED` with a stable message including `environments`;
  - other errors bubble. The role gate already refuses admin/member/viewer/outsider and
    personal mode (no `X-Workspace-Id`).
- **Client** — the General page renders a **Danger zone** (heading, description, danger
  button) only when the active workspace's role is `owner`. Clicking it opens a
  type-to-confirm modal that reuses the existing `workspace.general.delete.*` copy
  (warning lead with the workspace name, the agents / conversations / files / members
  items — not billing — the confirm content line) and the existing confirm OK label. The
  confirm button stays disabled until the typed text equals the workspace name (trimmed,
  case-insensitive). Confirming calls `workspace.delete`; on success the modal closes, the
  workspace list is refetched into `applyWorkspaces`, `useSwitchWorkspace().switchToPersonal()`
  runs (clears active + persisted, navigates `/`) and a success toast shows. On failure
  the modal stays open with a specific inline message.
- **New copy** (en-US source + hand-translated zh-CN + `packages/locales/src/default/setting.ts`):
  `workspace.general.delete.success`,
  `workspace.general.delete.blocked.pendingTransfer`,
  `workspace.general.delete.blocked.environments`.
- **Tests** — extend `selfhosted/server/__tests__/workspaceRouter.test.ts` and
  `selfhosted/client/features/WorkspaceGeneral/index.test.tsx`.

## Consequences

- A workspace owner can delete their workspace from settings; the deletion cascades
  (memberships, agents, topics, messages, connectors, skills, invitations…).
- Admins see the General page but not the danger zone; the server refuses them anyway.
- A workspace with environments must have them removed (Environments & vault) first; the
  modal says so instead of surfacing a raw 500. A pending agent transfer likewise.
- No schema change, no migration, no new dependency, no audit-log entry.
- Touch points: `selfhosted/server/routers/workspace.ts`,
  `selfhosted/server/__tests__/workspaceRouter.test.ts`,
  `selfhosted/client/features/WorkspaceGeneral/` (page + modal + tests),
  `packages/locales/src/default/setting.ts`, `locales/en-US/setting.json`,
  `locales/zh-CN/setting.json`.

## Alternatives

- Soft delete / recycle bin: `workspaces` has no `deletedAt`; a restore flow and excluded
  rows everywhere would be a much bigger design. The model's hard `delete` is the only
  semantic available.
- Cascade environments (change the FK to `on delete cascade` + migration): environments
  reference external sandbox state the delete path cannot clean up; keeping `restrict`
  and telling the owner to remove them first is honest and needs no migration.
- Delete from the workspace switcher menu / `lh` CLI: the General page already holds the
  workspace-level settings and the role read; a CLI command is separate scope.
