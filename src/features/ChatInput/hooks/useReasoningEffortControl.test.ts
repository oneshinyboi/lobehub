import type { LobeAgentChatConfig } from '@lobechat/types';
import { act, renderHook } from '@testing-library/react';
import type { AiModelReasoningConfig, AiModelReasoningEffortSettings } from 'model-bank';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useReasoningEffortControl } from './useReasoningEffortControl';

const AGENT_ID = 'agent-1';

const testState = vi.hoisted(() => ({
  agent: {
    chatConfigs: {} as Record<string, Partial<LobeAgentChatConfig> | undefined>,
    updateAgentChatConfigById: vi.fn(() => Promise.resolve()),
  },
  ai: {
    effort: undefined as AiModelReasoningEffortSettings | undefined,
    reasoningMode: false,
  },
  chat: {
    topicEffortUpdatingIds: [] as string[],
    /** keyed by `${topicId}/${provider}/${model}` — mirrors getTopicReasoningConfigForModel */
    topicConfigs: {} as Record<string, AiModelReasoningConfig | undefined>,
    updateTopicReasoningConfig: vi.fn(() => Promise.resolve()),
  },
}));

vi.mock('@/store/chat', () => ({
  useChatStore: <T>(selector: (state: typeof testState.chat) => T) => selector(testState.chat),
}));

vi.mock('@/store/chat/slices/topic/selectors', () => ({
  topicSelectors: {
    getTopicReasoningConfigForModel:
      (topicId: string, model: string, provider: string) => (state: typeof testState.chat) =>
        state.topicConfigs[`${topicId}/${provider}/${model}`],
  },
}));

vi.mock('@/store/aiInfra', () => ({
  aiModelSelectors: {
    isModelHasReasoningControls: () => (state: typeof testState.ai) =>
      !!state.effort || state.reasoningMode,
    isModelHasReasoningMode: () => (state: typeof testState.ai) => state.reasoningMode,
    modelReasoningEffortSettings: () => (state: typeof testState.ai) => state.effort,
  },
  useAiInfraStore: <T>(selector: (state: typeof testState.ai) => T) => selector(testState.ai),
}));

vi.mock('@/store/agent', () => ({
  useAgentStore: <T>(selector: (state: typeof testState.agent) => T) => selector(testState.agent),
}));

vi.mock('@/store/agent/selectors', () => ({
  chatConfigByIdSelectors: {
    getChatConfigById: (agentId: string) => (state: typeof testState.agent) =>
      state.chatConfigs[agentId] ?? {},
  },
}));

const CLAUDE_EFFORT: AiModelReasoningEffortSettings = {
  default: 'high',
  levels: ['low', 'medium', 'high', 'max'],
};

beforeEach(() => {
  testState.ai.effort = undefined;
  testState.ai.reasoningMode = false;
  testState.agent.chatConfigs = {};
  testState.agent.updateAgentChatConfigById.mockClear();
  testState.agent.updateAgentChatConfigById.mockImplementation(() => Promise.resolve());
  testState.chat.topicConfigs = {};
  testState.chat.topicEffortUpdatingIds = [];
  testState.chat.updateTopicReasoningConfig.mockClear();
});

describe('useReasoningEffortControl', () => {
  it('reports no reasoning params when the model declares none', () => {
    const { result } = renderHook(() =>
      useReasoningEffortControl('gpt-4o', 'openai', undefined, AGENT_ID),
    );

    expect(result.current.hasReasoningParams).toBe(false);
    expect(result.current.hasEffort).toBe(false);
    expect(result.current.effortLevels).toEqual([]);
    expect(result.current.effortValue).toBeUndefined();
    expect(result.current.hasReasoningMode).toBe(false);
  });

  it('exposes the card levels and the action config value', () => {
    testState.ai.effort = { default: 'medium', levels: ['minimal', 'low', 'medium', 'high'] };
    testState.agent.chatConfigs[AGENT_ID] = { reasoningEffort: 'high' };

    const { result } = renderHook(() =>
      useReasoningEffortControl('gpt-5', 'openai', undefined, AGENT_ID),
    );

    expect(result.current.hasEffort).toBe(true);
    expect(result.current.effortLevels).toEqual(['minimal', 'low', 'medium', 'high']);
    expect(result.current.effortValue).toBe('high');
  });

  it('shows the card default — the level the runtime sends — when the agent picked nothing', () => {
    testState.ai.effort = { default: 'high', levels: ['low', 'medium', 'high', 'max'] };

    const { result } = renderHook(() =>
      useReasoningEffortControl('MiniMax-M3.1-Flash', 'minimax', undefined, AGENT_ID),
    );

    expect(result.current.effortValue).toBe('high');
  });

  it('falls back to the card default when the agent pick is no longer offered', () => {
    testState.ai.effort = { default: 'high', levels: ['low', 'high'] };
    testState.agent.chatConfigs[AGENT_ID] = { reasoningEffort: 'medium' };

    const { result } = renderHook(() =>
      useReasoningEffortControl('gemini-3-pro', 'google', undefined, AGENT_ID),
    );

    expect(result.current.effortValue).toBe('high');
  });

  it('keeps the reasoning mode separate from the effort level', () => {
    testState.ai.effort = CLAUDE_EFFORT;
    testState.ai.reasoningMode = true;
    testState.agent.chatConfigs[AGENT_ID] = { reasoningMode: 'pro' };

    const { result } = renderHook(() =>
      useReasoningEffortControl('claude', 'anthropic', undefined, AGENT_ID),
    );

    expect(result.current.effortValue).toBe('high');
    expect(result.current.hasReasoningMode).toBe(true);
    expect(result.current.modeValue).toBe('pro');
    expect(result.current.modeLevels).toEqual(['standard', 'pro']);
  });

  it('writes the agent config, and sends the last pick made during a write once it settles', async () => {
    let release!: () => void;
    testState.agent.updateAgentChatConfigById.mockImplementationOnce(
      () =>
        new Promise<void>((resolve) => {
          release = resolve;
        }),
    );
    testState.ai.effort = CLAUDE_EFFORT;
    testState.ai.reasoningMode = true;

    const { result } = renderHook(() =>
      useReasoningEffortControl('claude', 'anthropic', undefined, AGENT_ID),
    );
    act(() => {
      result.current.select({ reasoningEffort: 'max' });
    });

    expect(testState.agent.updateAgentChatConfigById).toHaveBeenCalledWith(AGENT_ID, {
      reasoningEffort: 'max',
    });
    expect(result.current.updating).toBe(true);

    act(() => {
      result.current.select({ reasoningEffort: 'low' });
      result.current.select({ reasoningEffort: 'medium' });
      result.current.select({ reasoningMode: 'pro' });
    });

    // Held, not sent, while the first write is in flight — but already shown.
    expect(testState.agent.updateAgentChatConfigById).toHaveBeenCalledTimes(1);
    expect(result.current.effortValue).toBe('medium');
    expect(result.current.modeValue).toBe('pro');

    await act(async () => {
      release();
      await Promise.resolve();
    });

    expect(testState.agent.updateAgentChatConfigById).toHaveBeenCalledTimes(2);
    expect(testState.agent.updateAgentChatConfigById).toHaveBeenLastCalledWith(AGENT_ID, {
      reasoningEffort: 'medium',
      reasoningMode: 'pro',
    });
  });

  it('drops a held pick when the model changes before the write settles', async () => {
    let release!: () => void;
    testState.agent.updateAgentChatConfigById.mockImplementationOnce(
      () =>
        new Promise<void>((resolve) => {
          release = resolve;
        }),
    );
    testState.ai.effort = CLAUDE_EFFORT;

    const { result, rerender } = renderHook(
      ({ model }) => useReasoningEffortControl(model, 'anthropic', undefined, AGENT_ID),
      { initialProps: { model: 'claude' } },
    );
    act(() => {
      result.current.select({ reasoningEffort: 'high' });
    });
    expect(testState.agent.updateAgentChatConfigById).toHaveBeenCalledTimes(1);

    act(() => {
      result.current.select({ reasoningEffort: 'low' });
    });
    rerender({ model: 'claude-next' });
    await act(async () => {
      release();
      await Promise.resolve();
    });
    rerender({ model: 'claude' });

    expect(testState.agent.updateAgentChatConfigById).toHaveBeenCalledTimes(1);
  });

  describe('topic scope', () => {
    it('uses the topic in-flight state rather than the agent-config write state', () => {
      testState.chat.topicEffortUpdatingIds = ['topic-1'];

      const { result } = renderHook(() =>
        useReasoningEffortControl('claude', 'anthropic', 'topic-1', AGENT_ID),
      );
      expect(result.current.updating).toBe(true);
      act(() => result.current.select({ reasoningEffort: 'high' }));

      expect(testState.chat.updateTopicReasoningConfig).not.toHaveBeenCalled();
    });

    it('shows the topic pin over the agent config when pinned for this model', () => {
      testState.ai.effort = CLAUDE_EFFORT;
      testState.ai.reasoningMode = true;
      testState.agent.chatConfigs[AGENT_ID] = { reasoningEffort: 'low', reasoningMode: 'pro' };
      testState.chat.topicConfigs['topic-1/anthropic/claude'] = { reasoningEffort: 'max' };

      const { result } = renderHook(() =>
        useReasoningEffortControl('claude', 'anthropic', 'topic-1', AGENT_ID),
      );

      expect(result.current.effortValue).toBe('max');
      // the pin replaces the whole config: an unset mode falls back to the param default
      expect(result.current.modeValue).toBe('standard');
    });

    it('falls back to the agent config when the topic has no pin for this model', () => {
      testState.ai.effort = CLAUDE_EFFORT;
      testState.agent.chatConfigs[AGENT_ID] = { reasoningEffort: 'low' };

      const { result } = renderHook(() =>
        useReasoningEffortControl('claude', 'anthropic', 'topic-1', AGENT_ID),
      );

      expect(result.current.effortValue).toBe('low');
    });

    it('writes the topic pin (seeded from the agent config) instead of the agent config', () => {
      testState.ai.effort = CLAUDE_EFFORT;
      testState.ai.reasoningMode = true;
      testState.agent.chatConfigs[AGENT_ID] = { reasoningEffort: 'low', reasoningMode: 'pro' };

      const { result } = renderHook(() =>
        useReasoningEffortControl('claude', 'anthropic', 'topic-1', AGENT_ID),
      );
      act(() => result.current.select({ reasoningEffort: 'max' }));

      expect(testState.chat.updateTopicReasoningConfig).toHaveBeenCalledWith(
        'topic-1',
        { reasoningEffort: 'max' },
        { reasoningEffort: 'low', reasoningMode: 'pro' },
      );
      expect(testState.agent.updateAgentChatConfigById).not.toHaveBeenCalled();
    });
  });
});
