// @vitest-environment node
import type * as ModelRuntime from '@lobechat/model-runtime';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { RuntimeFactoryDeps } from '../runtimeFactory';
import { createAgentRuntime } from '../runtimeFactory';

const modelRuntime = vi.hoisted(() => ({ getModelPropertyWithFallback: vi.fn() }));
vi.mock('@lobechat/model-runtime', async (importOriginal) => ({
  ...(await importOriginal<typeof ModelRuntime>()),
  getModelPropertyWithFallback: modelRuntime.getModelPropertyWithFallback,
}));

const compressionConfigOf = async (agentState: any) => {
  const agentFactory = vi.fn((config: any) => ({ config, runner: vi.fn() }));
  const deps = {
    agentFactory,
    completeGroupMemberBarrier: vi.fn(),
    coordinator: { isInterrupted: vi.fn(), loadAgentState: vi.fn() },
    delegate: {},
    serverDB: {},
    userId: 'user_1',
  } as unknown as RuntimeFactoryDeps;

  await createAgentRuntime(deps, { agentState, operationId: 'op_1', stepIndex: 0 });

  return agentFactory.mock.calls[0][0].compressionConfig;
};

const stateFor = (userModelRow?: { contextWindowTokens?: number | null }) => ({
  modelRuntimeConfig: {
    model: 'deepseek/deepseek-v4.1-flash-1214',
    modelFacts: {
      cards: [],
      model: 'deepseek/deepseek-v4.1-flash-1214',
      provider: 'vercelaigateway',
      ...(userModelRow && { userModelRow }),
    },
    provider: 'vercelaigateway',
  },
  world: { agent: { chatConfig: { enableContextCompression: false } } },
});

describe('createAgentRuntime — compression window', () => {
  beforeEach(() => {
    modelRuntime.getModelPropertyWithFallback.mockReset();
  });

  it('reads the window from the frozen user model row when the bundled bank has no card', async () => {
    modelRuntime.getModelPropertyWithFallback.mockResolvedValue(undefined);

    const config = await compressionConfigOf(stateFor({ contextWindowTokens: 1_048_576 }));

    expect(modelRuntime.getModelPropertyWithFallback).not.toHaveBeenCalled();
    expect(config).toEqual({ enabled: false, maxWindowToken: 1_048_576 });
  });

  it('falls back to the bundled model bank when the frozen row has no window', async () => {
    modelRuntime.getModelPropertyWithFallback.mockResolvedValue(200_000);

    const config = await compressionConfigOf(stateFor({ contextWindowTokens: null }));

    expect(modelRuntime.getModelPropertyWithFallback).toHaveBeenCalledWith(
      'deepseek/deepseek-v4.1-flash-1214',
      'contextWindowTokens',
      'vercelaigateway',
    );
    expect(config).toEqual({ enabled: false, maxWindowToken: 200_000 });
  });
});
