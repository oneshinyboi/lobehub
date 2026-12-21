// @vitest-environment node
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { deviceGateway } from '@/server/services/deviceGateway';
import {
  resolveMcpClientKinds,
  resolveMcpDeviceFeatures,
} from '@/server/services/deviceGateway/deviceChannels';
import { getMcpParamsFingerprint } from '@/server/services/mcp/deviceView';
import { isMcpAppsEnabled } from '@/server/services/mcp/featureGate';

import { ToolExecutionService } from '../index';

const row = vi.hoisted(() => ({ workspaceId: null as string | null }));
vi.mock('@/database/models/connector', () => ({
  ConnectorModel: vi.fn(function () {
    return {
      resolveToolSets: async () => [
        {
          id: 'c',
          identifier: 'browsermcp',
          isEnabled: true,
          mcpConnectionType: 'stdio',
          metadata: {},
          toolIdentifier: 'browsermcp',
          workspaceId: row.workspaceId,
        },
      ],
    };
  }),
}));
vi.mock('@/server/modules/KeyVaultsEncrypt', () => ({
  KeyVaultsGateKeeper: { initWithEnvKey: async () => ({}) },
}));
vi.mock('@/server/services/mcp/featureGate', () => ({ isMcpAppsEnabled: vi.fn() }));
vi.mock('@/server/services/deviceGateway', () => ({
  deviceGateway: { executeMcpCall: vi.fn(), isConfigured: true },
}));
vi.mock('@/server/services/deviceGateway/deviceChannels', () => ({
  resolveMcpClientKinds: vi.fn(async () => ['cli']),
  resolveMcpDeviceFeatures: vi.fn(),
}));
vi.mock('@/server/services/deviceGateway/dispatchAuthorization', () => ({
  resolveDeviceDispatchAuthorizationFailure: async () => undefined,
}));

/** A stdio MCP server shared by the workspace, run on the caller's own desktop. */
const stdio = {
  args: ['server.mjs'],
  command: 'node',
  env: { A: '1' },
  name: 'browsermcp',
  type: 'stdio',
};
const payload = {
  apiName: 'show',
  arguments: '{}',
  id: 'call',
  identifier: 'browsermcp',
  type: 'mcp',
} as any;
const connectorManifest = { connector: { id: 'c', identifier: 'browsermcp' }, mcpParams: stdio };
const serverDBWithAgentWorkspace = (workspaceId: string) => ({
  select: vi.fn(() => ({
    from: vi.fn(() => ({
      where: vi.fn(() => ({
        limit: vi.fn(async () => [{ workspaceId }]),
      })),
    })),
  })),
});
interface RunOptions {
  activeDeviceId?: string;
  activeDeviceScope?: 'personal';
  agentId?: string;
  serverDB?: unknown;
  workspaceId?: string;
}
const run = (manifest: Record<string, unknown>, options: RunOptions = {}) =>
  new ToolExecutionService({
    builtinToolsExecutor: {} as never,
    mcpService: { callTool: vi.fn() } as never,
  }).executeTool(payload, {
    activeDeviceId: 'my-desktop',
    serverDB: {},
    toolManifestMap: { browsermcp: manifest },
    userId: 'me',
    ...options,
  } as any);
const sentRequest = () => vi.mocked(deviceGateway.executeMcpCall).mock.calls[0][0];
const sentParams = () => sentRequest().params;

describe("ToolExecutionService — a workspace connector on the caller's own personal device", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    row.workspaceId = null;
    vi.mocked(isMcpAppsEnabled).mockResolvedValue(true);
    vi.mocked(resolveMcpDeviceFeatures).mockResolvedValue(['apps']);
    vi.mocked(deviceGateway.executeMcpCall).mockResolvedValue({
      content: 'shown',
      state: {
        content: [{ text: 'shown', type: 'text' }],
        mcpApp: { resourceUri: 'ui://browsermcp/view', server: 'fingerprint-from-device' },
      },
      success: true,
    });
  });

  it("tunnels a workspace connector to the caller's active personal device in the personal pool", async () => {
    row.workspaceId = 'ws1';

    const result = await run(connectorManifest, {
      activeDeviceScope: 'personal',
      workspaceId: 'ws1',
    });

    expect(result.success).toBe(true);
    expect(resolveMcpClientKinds).toHaveBeenCalledWith('me', 'my-desktop', undefined);
    expect(deviceGateway.executeMcpCall).toHaveBeenCalledWith(
      expect.objectContaining({
        apiName: 'show',
        arguments: '{}',
        clientKinds: ['cli'],
        deviceId: 'my-desktop',
        identifier: 'browsermcp',
        userId: 'me',
        workspaceId: undefined,
      }),
      undefined,
    );
    expect(sentParams()).toMatchObject({
      args: ['server.mjs'],
      command: 'node',
      mcpCall: { mcpApps: true },
      name: 'browsermcp',
      type: 'stdio',
    });
  });

  it('relays the view of a workspace connector with its personal device id only', async () => {
    row.workspaceId = 'ws1';

    const result = await run(connectorManifest, {
      activeDeviceScope: 'personal',
      workspaceId: 'ws1',
    });

    expect((result.state as any).mcpApp).toEqual({
      relayDeviceId: 'my-desktop',
      resourceUri: 'ui://browsermcp/view',
      server: await getMcpParamsFingerprint(stdio as any),
    });
    expect((result.state as any).mcpApp).not.toHaveProperty('relayWorkspaceId');
  });

  it("matches the connector against the agent's content workspace when the run lost its workspaceId", async () => {
    row.workspaceId = 'ws1';

    const result = await run(connectorManifest, {
      activeDeviceScope: 'personal',
      agentId: 'agent-1',
      serverDB: serverDBWithAgentWorkspace('ws1'),
    });

    expect(result.success).toBe(true);
    expect(deviceGateway.executeMcpCall).toHaveBeenCalledWith(
      expect.objectContaining({ deviceId: 'my-desktop', workspaceId: undefined }),
      undefined,
    );
    expect((result.state as any).mcpApp).toMatchObject({ relayDeviceId: 'my-desktop' });
  });

  it('keeps the call plain while MCP Apps are off', async () => {
    row.workspaceId = 'ws1';
    vi.mocked(isMcpAppsEnabled).mockResolvedValue(false);

    const result = await run(connectorManifest, {
      activeDeviceScope: 'personal',
      workspaceId: 'ws1',
    });

    expect(sentParams()).not.toHaveProperty('mcpCall');
    expect(result.state).not.toHaveProperty('mcpApp');
  });

  it("keeps the call plain on a personal device that can't serve views", async () => {
    row.workspaceId = 'ws1';
    vi.mocked(resolveMcpDeviceFeatures).mockResolvedValue([]);

    const result = await run(connectorManifest, {
      activeDeviceScope: 'personal',
      workspaceId: 'ws1',
    });

    expect(sentParams()).not.toHaveProperty('mcpCall');
    expect(result.state).not.toHaveProperty('mcpApp');
  });

  it('still refuses a workspace connector from another workspace with the workspace-device message', async () => {
    row.workspaceId = 'other-ws';

    const result = await run(connectorManifest, {
      activeDeviceScope: 'personal',
      workspaceId: 'ws1',
    });

    expect(result).toMatchObject({
      content: expect.stringContaining(
        "MCP server 'browsermcp' requires a workspace device. Select a device in this workspace and try again.",
      ),
      error: { code: 'MCP_DEVICE_UNAVAILABLE' },
      success: false,
    });
    expect(deviceGateway.executeMcpCall).not.toHaveBeenCalled();
  });

  it('still refuses a workspace connector in personal scope without an active device', async () => {
    row.workspaceId = 'ws1';

    const result = await run(connectorManifest, {
      activeDeviceId: undefined,
      activeDeviceScope: 'personal',
      workspaceId: 'ws1',
    });

    expect(result).toMatchObject({
      content: expect.stringContaining('Select a device in this workspace'),
      error: { code: 'MCP_DEVICE_UNAVAILABLE' },
      success: false,
    });
    expect(deviceGateway.executeMcpCall).not.toHaveBeenCalled();
  });

  it('still relays no view for an unbound workspace connector on a workspace device', async () => {
    row.workspaceId = 'ws1';

    const result = await run(connectorManifest, {
      activeDeviceId: 'ws-nas',
      workspaceId: 'ws1',
    });

    expect(deviceGateway.executeMcpCall).toHaveBeenCalledWith(
      expect.objectContaining({ deviceId: 'ws-nas', workspaceId: 'ws1' }),
      undefined,
    );
    expect(sentParams()).not.toHaveProperty('mcpCall');
    expect(result.state).not.toHaveProperty('mcpApp');
  });

  it('still refuses a personal connector on a workspace device', async () => {
    const result = await run(connectorManifest, { workspaceId: 'ws1' });

    expect(result).toMatchObject({
      content: expect.stringContaining('Switch to a personal device'),
      error: { code: 'MCP_DEVICE_UNAVAILABLE' },
      success: false,
    });
    expect(deviceGateway.executeMcpCall).not.toHaveBeenCalled();
  });
});
