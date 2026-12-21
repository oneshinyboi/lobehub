# Workspace connector on the caller's own personal device — design (F-022)

Decision: `.loop/decisions/017-workspace-connector-personal-device.md`.

## Flow — call a shared workspace connector with This Device selected

1. Workspace chat, member picked **This Device** for themselves: the run context has
   `workspaceId: '<ws>'`, `activeDeviceScope: 'personal'`, `activeDeviceId: '<their device>'`.
   The device was unshared from the workspace (it exists only in the member's personal pool).
2. `ToolExecutionService` resolves the connector: a workspace connector of the run's
   content workspace (`relayConnector.workspaceId === '<ws>'`, `workspaceId === '<ws>'`).
3. `wrongPool`: `resolveRunWorkspaceId(context)` is `undefined` for a personal-scope active
   device. It is **not** a wrong pool when the connector's workspace is the run's content
   workspace and the active device is the caller's own personal device → tunnel target is
   `{ deviceId: activeDeviceId, workspaceId: undefined }` (personal pool).
4. `executeMcpViaDevice`: with a personal-device target (`!target.workspaceId`) the view is
   relayed (`relaysView`) — `result.state.mcpApp = { relayDeviceId, resourceUri, server }`
   (no `relayWorkspaceId`, because the device has no workspace), when `mcp_apps` is on and
   the device's client includes `'apps'`.
5. The client renders the view and calls `connector/run` (`callTool` / `readUiResource`)
   with `relayDeviceId` only. `resolveConnectorDevice` (no binding; same connector) accepts
   a personal-pool view device for a workspace connector: `resolveBoundMcpDevice` proves
   the device is the caller's own personal device, the call/read is sent with
   `workspaceId: undefined`, no workspace delegation is signed (`target.workspaceId` is
   undefined).

## The three spots

### 1. `apps/server/src/services/toolExecution/index.ts` — `wrongPool` (~line 611)

```ts
const deviceWorkspaceId = context.userId ? await resolveRunWorkspaceId(context) : undefined;
const connectorWorkspaceId = relayConnector?.workspaceId;
const wrongPool = relayConnector !== undefined && deviceWorkspaceId !== connectorWorkspaceId;
```

Exempt: connector belongs to the run's content workspace AND the run's active device is
the caller's personal device (scope `personal` + an `activeDeviceId`):

```ts
const personalDevice =
  relayConnector !== undefined &&
  connectorWorkspaceId !== undefined &&
  context.activeDeviceScope === 'personal' &&
  !!context.activeDeviceId &&
  connectorWorkspaceId === (await resolveContentWorkspaceId(context));
const wrongPool =
  relayConnector !== undefined &&
  deviceWorkspaceId !== connectorWorkspaceId &&
  !personalDevice;
```

`resolveContentWorkspaceId` is already imported in this file (line 69) and must be used
instead of `context.workspaceId` so a run whose `workspaceId` was lost but whose agent is
in a workspace still matches. When `wrongPool` is false the existing code path calls
`resolveMcpTunnelTarget(context, deviceWorkspaceId)` with `deviceWorkspaceId === undefined`
→ the active personal device in the personal pool. Do not touch the two error messages.

### 2. `apps/server/src/services/toolExecution/index.ts` — `relaysView` in `executeMcpViaDevice` (~line 894)

```ts
const relaysView =
  !!relayConnector &&
  (!!mcpParams.boundDevice || (!relayConnector.workspaceId && !target.workspaceId));
```

→ `!!mcpParams.boundDevice || !target.workspaceId`. Bound connectors unchanged; a workspace
connector on a **workspace** device target still has `target.workspaceId` set, so no view
(unbound connectors on workspace devices stay view-less). Update the function's doc comment
above (`relayConnector`) to mention the workspace connector on the caller's own personal
device.

### 3. `apps/server/src/services/connector/exec.ts` — `resolveConnectorDevice` (~line 308)

```ts
if (!binding && viewDevice && (connector.workspaceId || viewDevice.workspaceId)) {
  throw new ConnectorToolCallError('FORBIDDEN', `Connector '${connector.name}' shows interactive views from a device only when it is bound to one. Bind it to a device to use its views here.`);
}
```

→ refuse only when the view names a workspace pool (`viewDevice.workspaceId` set). A view
from a personal device (no `relayWorkspaceId`) is allowed for a workspace connector just as
for the caller's personal connector; `resolveBoundMcpDevice` still gates on the device being
one of the caller's own personal devices. Keep the message and the binding-mismatch check
above it untouched. Update the comment above the function.

Both `callConnectorToolById` and `readConnectorUiResourceById` go through
`resolveConnectorDevice`, so this one change covers view calls and view reads.

## Matrix (unbound connector; no `boundDevice`)

| connector workspace | run / view device pool | before | after |
| --- | --- | --- | --- |
| workspace `<ws>` | run on caller's personal device (This Device), `<ws>` is the run's content workspace | refused: "requires a workspace device" | tunnel to the personal device; view relayed (`relayDeviceId` only) |
| workspace `<ws>` | run on personal device, connector from another workspace | refused | refused (unchanged) |
| workspace `<ws>` | run on personal device, `activeDeviceId` missing | refused | refused (unchanged) |
| workspace `<ws>` | run on a workspace device | tunnel to the workspace pool, no view | unchanged |
| personal (none) | run on a workspace device | refused: "requires a personal device" | unchanged |
| workspace `<ws>` | view call/read from a workspace view device (`relayWorkspaceId` set) | refused (bind it) | unchanged |
| personal (none) | view call/read from a workspace view device | refused | unchanged |
| any | view call/read from the caller's personal device (`relayDeviceId` only) | personal connector allowed; workspace connector refused | allowed for both (`workspaceId: undefined`) |
| bound connector | any | binding decides | unchanged |

## Tests

- `apps/server/src/services/toolExecution/__tests__/deviceMcpApps.test.ts` — rewrite the
  case "does not tunnel an unbound workspace connector to the active personal device" into
  the new behaviour: tunnels to the active personal device (`workspaceId: undefined`), sends
  `mcpCall: { mcpApps: true }`, result keeps `mcpApp` with `relayDeviceId` and no
  `relayWorkspaceId`. Add: a workspace connector of another workspace still refused with
  "Select a device in this workspace"; personal scope without `activeDeviceId` still refused.
- `apps/server/src/services/connector/exec.deviceView.test.ts` — move the
  "a shared connector to their own device" row out of the refused `it.each` into a positive
  test (workspace connector + `relayDeviceId` only → runs on that device with
  `workspaceId: undefined`), and keep the three refused rows; add a `readConnectorUiResourceById`
  positive case for a workspace connector with `relayDeviceId` only.
- New `apps/server/src/services/toolExecution/__tests__/personalDeviceWorkspaceConnector.test.ts`
  — tunnel target + gateway call shape + relayed view (`relayDeviceId` only, no
  `relayWorkspaceId`), plus the kept refusals.
- New `apps/server/src/services/connector/exec.workspaceConnectorView.test.ts` — view call
  and view read for a workspace connector on the caller's personal device (device call with
  `workspaceId: undefined`, target cache key without workspaceId), plus the refused
  workspace-device view case.

## Overlay inventory

`docs/selfhosted/SELFHOSTED.md` gains a row per changed/added upstream file (both source
files + both new test files + both modified test files, task F-022) and a bullet per source
edit under "Justified non-re-export changes"; the intro file count is updated to match the
row count (54).
