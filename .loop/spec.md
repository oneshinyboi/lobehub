# lobehub-fork — spec: workspace connector on the caller's own personal device (F-022)

Completed before this spec (on `main`, must keep working):
- Git sync follow-ups — F-021 delete sync tokens (`.loop/decisions/015-git-sync-token-delete.md`);
  its second slice, auto-install new skills on push (`.loop/decisions/016-new-skills-on-push.md`),
  is still planned as F-023.
- Forgejo skill backend — F-015–F-019 (`.loop/design/forgejo-skill-sync.md`, decisions `011`, `013`).
- Workspace delete — F-020 (`.loop/decisions/014-workspace-delete.md`), released in v2.3.9-fork.8.
- Self-hosted workspace epic — WS-0..WS-19, F-007–F-014 (`.loop/design/selfhosted-workspace.md`).

## Outcome

After this ships, a workspace member who unshared their own computer from the workspace and
picked This Device (the per-user `local` device override) can run a shared workspace
connector on that computer from a workspace chat — including its MCP App views — instead of
being told the connector "requires a workspace device".

## Users

- Diamond and any workspace member using a workspace chat with This Device selected.

## Constraints

- Three exemptions only (decision 017): the unbound-MCP `wrongPool` check and the
  `relaysView` check in `apps/server/src/services/toolExecution/index.ts`, and the unbound
  view-device gate in `resolveConnectorDevice` (`apps/server/src/services/connector/exec.ts`).
- The active device must be the caller's own personal device (`activeDeviceScope:
  'personal'`, `activeDeviceId` set) and the connector must belong to the run's content
  workspace; the tunnel stays in the personal pool (`workspaceId: undefined`).
- Genuine pool mismatches keep their refusals and messages.
- No schema change, no client change, no new copy; the stored view state already omits
  `relayWorkspaceId` for a personal device.
- `docs/selfhosted/SELFHOSTED.md` records the upstream files this feature edits.

## Non-goals

- Binding a connector to one member's own device (per-user binding).
- Changing `resolveRunWorkspaceId` / resolver parity ("this device is the local machine").
- Personal connector on a workspace device, or unbound connector views on a workspace device.
- Changing workspace device sharing, membership or visibility rules.

## Acceptance (epic)

- In a workspace-scoped run whose active device is the caller's own personal device
  (This Device), a workspace connector of the run's content workspace tunnels to that
  device in the personal pool instead of failing "requires a workspace device".
- The call's MCP App view is kept (`relayDeviceId`, no `relayWorkspaceId`), and the view's
  calls and `ui://` reads are relayed to that personal device.
- A workspace connector of another workspace, personal scope without an active device, a
  personal connector on a workspace device, and unbound connector views on workspace
  devices all keep their refusals.
- Everything from the earlier epics keeps working.

## Features

- F-022 A workspace connector on the caller's own personal device — wrongPool exemption,
  view relay, view call/read exemption; server only; tests.

## Design and decisions

- `.loop/design/mcp-connector-personal-device.md`
- `.loop/decisions/017-workspace-connector-personal-device.md`
