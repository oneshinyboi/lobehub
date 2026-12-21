# 017 — A workspace connector can run on the caller's own personal device

Status: accepted
Date: 2026-12-21

## Context

In a workspace chat on a member's own machine, the member picks **This Device**
(the per-user `local` device override: `activeDeviceScope: 'personal'`, `activeDeviceId`
set) after unsharing their desktop from the workspace so other members cannot reach it.
A shared workspace connector (e.g. `browsermcp` of workspace `cayze`) then fails:

```
MCP server 'browsermcp' requires a workspace device. Select a device in this workspace and try again.
```

`ToolExecutionService` compares pools (`wrongPool`): `resolveRunWorkspaceId(context)`
deliberately returns `undefined` for a personal-scope active device (that device has no
connection under a workspace principal), the workspace connector's pool is the workspace,
so the pools differ and the call is refused before it can tunnel.

The same refusal sits in two more places once the call goes through:

1. `executeMcpViaDevice` only relays an MCP App view (`relaysView`) for a bound connector
   or for `!relayConnector.workspaceId && !target.workspaceId` — a workspace connector on a
   personal device target would drop the view.
2. `resolveConnectorDevice` (`apps/server/src/services/connector/exec.ts`) refuses an
   unbound connector's view call/read naming a device (`viewDevice`) whenever
   `connector.workspaceId || viewDevice.workspaceId` — a workspace connector's view on a
   personal device is refused with "shows interactive views from a device only when it is
   bound to one".

Binding the connector to the device was rejected as the fix: a binding is a workspace
device visible to the whole workspace, so it does not express "only my machine". The
alternative "resolver" change (making the server treat the workspace device as "this
device is the local machine" through `sharedFromDeviceId`/`sourceDeviceId`) was also
rejected by the owner in favour of unsharing the device and using This Device.

## Decision

Three exemptions, one per pool comparison, gated on the active device being the caller's
own **personal** device:

1. `wrongPool` in `apps/server/src/services/toolExecution/index.ts` — false when
   `context.activeDeviceScope === 'personal'`, `context.activeDeviceId` is set, and the
   connector's workspace equals the run's content workspace
   (`connectorWorkspaceId === await resolveContentWorkspaceId(context)`). The tunnel target
   stays the active device in the personal pool (`workspaceId: undefined`).
2. `relaysView` in `executeMcpViaDevice` — a view is relayed whenever the tunnel target is
   a personal device (`!target.workspaceId`), so a workspace connector there keeps the MCP
   App view exactly as a personal connector does (`relayDeviceId`, no `relayWorkspaceId`).
3. `resolveConnectorDevice` in `apps/server/src/services/connector/exec.ts` — without a
   binding, a view device named by the caller is refused only when it names a workspace
   pool (`viewDevice.workspaceId` set). A personal-pool view device (no `relayWorkspaceId`)
   is accepted for a workspace connector as for the caller's own connector;
   `resolveBoundMcpDevice` still proves it is one of the caller's own personal devices.

Refused as before: a personal connector on a workspace device ("requires a personal
device"), a workspace connector of another workspace ("requires a workspace device"), a
workspace connector with personal scope but no `activeDeviceId` (no implicit pick), and an
unbound connector's view on a workspace device ("shows interactive views from a device
only when it is bound to one").

## Consequences

- In a workspace chat, a member can run a shared workspace connector on their own machine
  via This Device; its credentials only ever reach a device in the caller's own personal
  pool (ownership checked by `resolveBoundMcpDevice`), never another member's.
- The connector's MCP App views work from the web too: the stored view state carries
  `relayDeviceId` only, and the view's calls and reads are relayed to that personal device
  in the personal pool (`workspaceId: undefined`, no workspace delegation signed).
- Bound workspace connectors, workspace-device runs, and the personal-connector rules are
  unchanged.
- Two small upstream edits (`toolExecution/index.ts`, `connector/exec.ts`) — recorded in
  `docs/selfhosted/SELFHOSTED.md`.

## Alternatives

- **Bind the workspace connector to the device** — rejected: a binding is a workspace
  device, shared with and reachable by the workspace, not the caller's own machine.
- **Change `resolveRunWorkspaceId` / the resolver so a workspace connector addresses the
  personal pool** — rejected: it changes pool semantics for every workspace-run device call
  (local system, files, CLI) instead of the connector exemption only.
- **Keep views off for this case (wrongPool only)** — rejected by the owner: the
  browsermcp view is what the chat uses.

## Revisit if

LobeHub adds a per-member connector binding (bind a connector to one user's own device), or
a connector can be copied into the caller's personal scope.
