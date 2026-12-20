# lobehub-fork — spec: delete workspace

Completed before this spec (on `main`, must keep working):
- Self-hosted workspace epic — F-007–F-014 (`.loop/design/selfhosted-workspace.md`,
  `.loop/decisions/004`–`010`), released in v2.3.9-fork.5.
- Forgejo skill backend — F-015–F-019 (`.loop/design/forgejo-skill-sync.md`,
  `.loop/decisions/011`, `013`), on `main`, not yet deployed.
- GitHub skill sync — F-001–F-006 (`.loop/design/skill-git-sync.md`, decisions `001`–`003`).

## Outcome

After this ships, the owner of a self-hosted LobeHub workspace can delete that workspace
from Workspace settings → General after a type-to-confirm dialog; the workspace and
everything in it (agents, topics, messages, members, invitations, connectors, skills) is
removed, the owner is switched back to personal and the workspace disappears from every
member's picker. Non-owners never see the control and are refused by the server.

## Users

- Diamond and any self-hosted workspace owner.
- Workspace admins / members / viewers: unchanged (no delete control; refused).
- Other members of the deleted workspace: their picker no longer lists it.

## Constraints

- Owner only: `wsOwnerProcedure` (role owner) + the model's `primary_owner_id` match.
- Delete goes through `WorkspaceModel.delete`; every workspace-scoped FK cascades except
  `environments.workspace_id`, which stays `on delete restrict`.
- Reuse the existing upstream `workspace.general.delete.*` copy where it fits; never show
  the cloud-billing lines (subscription / budget / payment / spend).
- No schema change, no migration, no new dependency, no audit-log entry
  (`workspace_audit_logs` cascades with the workspace).
- A pending agent-transfer job and a remaining environment row both block the delete with
  a readable message.
- New copy exists in `packages/locales/src/default/setting.ts` (en-US source),
  `locales/en-US/setting.json` and hand-translated `locales/zh-CN/setting.json`; no other
  locale keys change.
- Everything lands on `main` via the loop; one feature in flight.

## Non-goals

- Transferring ownership, leaving a workspace, restore/undo, soft delete / recycle bin.
- Deleting a workspace from the switcher, the mobile Me list or the `lh` CLI.
- Cascading environments, changing the environments FK, migrations.
- Cloud billing copy, audit-log entry, email notices.

## Acceptance (epic)

- `workspace.delete` (owner) removes the workspace row and cascades; `workspace.list` no
  longer returns it. Admin, member, viewer and outsider are refused (FORBIDDEN); personal
  mode is refused (BAD_REQUEST).
- Pending agent transfer → `PRECONDITION_FAILED` whose message includes `agent transfer`.
- Existing environment row → `PRECONDITION_FAILED` whose message includes `environments`.
- General page: owner sees the danger zone; admin does not. The modal requires typing the
  workspace name to arm the confirm button; confirming deletes, refreshes the list,
  switches to personal and toasts success; a blocked failure stays in the modal with the
  mapped inline message.

## Features

- F-020 Workspace settings: owner-only delete workspace — server `delete` procedure
  (role gate + blocked-error mapping), Danger zone on the General page with the
  type-to-confirm modal, tests on both sides, three new locale keys.

## Design and decisions

- `.loop/decisions/014-workspace-delete.md`
- `.loop/design/selfhosted-workspace.md`, `.loop/design/forgejo-skill-sync.md` (completed work)
