import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ConnectorToolPermission } from '@/database/schemas';
import { deviceGateway } from '@/server/services/deviceGateway';
import { resolveMcpDeviceFeatures } from '@/server/services/deviceGateway/deviceChannels';
import { resolveBoundMcpDevice } from '@/server/services/mcp/deviceTunnel';
import { getMcpParamsFingerprint } from '@/server/services/mcp/deviceView';
import { isMcpAppsEnabled } from '@/server/services/mcp/featureGate';
import { redisService } from '@/server/services/redis';

import { callConnectorToolById, readConnectorUiResourceById } from './exec';

const signMcpDeviceGrant = vi.hoisted(() => vi.fn());

vi.mock('@/server/services/mcp', () => ({
  mcpService: { callTool: vi.fn(), readUiResource: vi.fn() },
}));
vi.mock('@/server/services/deviceGateway', () => ({
  deviceGateway: { executeMcpCall: vi.fn(), isConfigured: true, readMcpUiResource: vi.fn() },
}));
vi.mock('@/server/services/deviceGateway/deviceChannels', () => ({
  resolveMcpDeviceFeatures: vi.fn(),
}));
vi.mock('@/libs/trpc/utils/internalJwt', () => ({ signMcpDeviceGrant }));
vi.mock('@/server/services/redis', () => ({
  redisService: {
    mcpDeviceRelay: { rememberTarget: vi.fn(async (_scope, fetch) => fetch()) },
  },
}));
vi.mock('@/server/services/mcp/deviceTunnel', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  resolveBoundMcpDevice: vi.fn(),
}));
vi.mock('@/server/services/mcp/featureGate', () => ({ isMcpAppsEnabled: vi.fn() }));
vi.mock('./tokens', () => ({
  ensureFreshConnectorToken: vi.fn(async (c) => c),
  ensureFreshLinkToken: vi.fn(async (_c, link) => link),
}));
vi.mock('./refresh', () => ({
  buildLastSyncedAtMap: vi.fn(() => new Map()),
  connectorSyncContextForRow: vi.fn(() => ({})),
  scheduleStaleConnectorToolsRefresh: vi.fn(),
}));

/** A stdio MCP Apps server a workspace shares, run through `lh connect`. */
const connector = (
  metadata: Record<string, unknown> | null = null,
  workspaceId: string | null = 'ws1',
) =>
  ({
    credentials: null,
    id: 'c1',
    identifier: 'poki',
    isEnabled: true,
    mcpConnectionType: 'stdio',
    mcpServerUrl: null,
    mcpStdioConfig: { args: ['stdio.mjs'], command: 'node', env: { TOKEN: 'secret' } },
    metadata,
    name: 'Poki',
    oidcConfig: null,
    workspaceId,
  }) as any;
const stdioParams = {
  args: ['stdio.mjs'],
  command: 'node',
  env: { TOKEN: 'secret' },
  name: 'poki',
  type: 'stdio' as const,
};
const tools = [
  {
    metadata: { mcpAppVisibility: ['app'] },
    permission: ConnectorToolPermission.auto,
    toolName: 'screen_read',
  },
];
const ctx = (row = connector()) =>
  ({
    workspaceId: row.workspaceId ?? undefined,
    agentModel: { existsById: vi.fn().mockResolvedValue(true) },
    connectorModel: {
      forRow() {
        return this;
      },
      getLinkModel: () => ({ listByConnectorIds: vi.fn().mockResolvedValue([]) }),
      queryByIdentifiers: vi.fn().mockResolvedValue([row]),
    },
    connectorToolModel: { queryByConnector: vi.fn().mockResolvedValue(tools) },
    serverDB: {},
    userId: 'u1',
  }) as any;
const call = async (over: Record<string, unknown> = {}, row = connector()) =>
  callConnectorToolById(
    {
      args: '{}',
      fromApp: true,
      identifier: 'poki',
      server: await getMcpParamsFingerprint(stdioParams),
      toolName: 'screen_read',
      ...over,
    },
    ctx(row),
  );
const read = async (over: Record<string, unknown> = {}, row = connector()) =>
  readConnectorUiResourceById(
    {
      identifier: 'poki',
      server: await getMcpParamsFingerprint(stdioParams),
      uri: 'ui://poki/screen',
      ...over,
    },
    ctx(row),
  );

describe("a workspace connector view on the caller's own personal device", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(isMcpAppsEnabled).mockResolvedValue(true);
    vi.mocked(resolveMcpDeviceFeatures).mockResolvedValue(['apps']);
    vi.mocked(resolveBoundMcpDevice).mockImplementation(async ({ binding }) => ({
      clientKinds: ['cli'],
      deviceId: binding.deviceId,
      workspaceId: binding.workspaceId,
    }));
    vi.mocked(deviceGateway.executeMcpCall).mockResolvedValue({
      content: 'frame',
      state: {
        content: [{ text: 'frame', type: 'text' }],
        mcpApp: { resourceUri: 'ui://poki/screen' },
      },
      success: true,
    } as never);
    vi.mocked(deviceGateway.readMcpUiResource).mockResolvedValue({
      contents: [{ text: '<p>screen</p>', uri: 'ui://poki/screen' }],
    } as never);
  });

  it("runs a workspace connector's view call on the caller's personal device in the personal pool", async () => {
    const result = (await call({ relayDeviceId: 'my-laptop' })) as any;

    expect(resolveBoundMcpDevice).toHaveBeenCalledWith({
      binding: { deviceId: 'my-laptop' },
      identifier: 'poki',
      serverDB: {},
      userId: 'u1',
    });
    expect(deviceGateway.executeMcpCall).toHaveBeenCalledWith({
      apiName: 'screen_read',
      arguments: '{}',
      clientKinds: ['cli'],
      deviceId: 'my-laptop',
      identifier: 'poki',
      params: { ...stdioParams, mcpCall: { fromApp: true, mcpApps: true } },
      userId: 'u1',
      workspaceId: undefined,
    });
    expect(redisService.mcpDeviceRelay.rememberTarget).toHaveBeenCalledWith(
      { connectorId: 'c1', deviceId: 'my-laptop', userId: 'u1', workspaceId: undefined },
      expect.any(Function),
    );
    expect(signMcpDeviceGrant).not.toHaveBeenCalled();
    expect(result.state.mcpApp).toEqual({
      relayDeviceId: 'my-laptop',
      resourceUri: 'ui://poki/screen',
      server: await getMcpParamsFingerprint(stdioParams),
    });
    expect(result.state.mcpApp).not.toHaveProperty('relayWorkspaceId');
  });

  it("reads a workspace connector's view on the caller's personal device with no workspace id", async () => {
    await expect(read({ relayDeviceId: 'my-laptop' })).resolves.toEqual({
      contents: [{ text: '<p>screen</p>', uri: 'ui://poki/screen' }],
    });

    expect(resolveBoundMcpDevice).toHaveBeenCalledWith({
      binding: { deviceId: 'my-laptop' },
      identifier: 'poki',
      serverDB: {},
      userId: 'u1',
    });
    expect(deviceGateway.readMcpUiResource).toHaveBeenCalledWith({
      clientKinds: ['cli'],
      deviceId: 'my-laptop',
      params: stdioParams,
      uri: 'ui://poki/screen',
      userId: 'u1',
      workspaceId: undefined,
    });
    expect(redisService.mcpDeviceRelay.rememberTarget).toHaveBeenCalledWith(
      { connectorId: 'c1', deviceId: 'my-laptop', userId: 'u1', workspaceId: undefined },
      expect.any(Function),
    );
    expect(signMcpDeviceGrant).not.toHaveBeenCalled();
  });

  it.each([
    ['a workspace connector', connector()],
    ['a personal connector', connector(null, null)],
  ])('refuses an unbound %s view call and read naming a workspace device', async (_case, row) => {
    const refusal = {
      code: 'FORBIDDEN',
      message: expect.stringContaining(
        'shows interactive views from a device only when it is bound to one',
      ),
    };

    await expect(
      call({ relayDeviceId: 'ws-nas', relayWorkspaceId: 'ws1' }, row),
    ).rejects.toMatchObject(refusal);
    await expect(
      read({ relayDeviceId: 'ws-nas', relayWorkspaceId: 'ws1' }, row),
    ).rejects.toMatchObject(refusal);

    expect(resolveBoundMcpDevice).not.toHaveBeenCalled();
    expect(deviceGateway.executeMcpCall).not.toHaveBeenCalled();
    expect(deviceGateway.readMcpUiResource).not.toHaveBeenCalled();
  });
});
