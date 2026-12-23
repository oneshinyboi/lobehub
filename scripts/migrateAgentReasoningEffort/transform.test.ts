import { describe, expect, it } from 'vitest';

import { backfillAgentChatConfig, pickModelChatConfig } from './transform';

describe('backfillAgentChatConfig', () => {
  it('copies the model pick into the agent chat config', () => {
    expect(
      backfillAgentChatConfig(
        { historyCount: 10, reasoningEffort: 'low' },
        { reasoningEffort: 'high', reasoningMode: 'pro' },
      ),
    ).toEqual({
      changed: true,
      next: { historyCount: 10, reasoningEffort: 'high', reasoningMode: 'pro' },
    });
  });

  it('clears stale agent values when the model has no pick', () => {
    expect(
      backfillAgentChatConfig(
        { enableReasoning: true, reasoningEffort: 'high', reasoningMode: 'pro' },
        undefined,
      ),
    ).toEqual({
      changed: true,
      next: { enableReasoning: true },
    });
  });

  it('is a no-op when the agent already matches', () => {
    const chatConfig = { reasoningEffort: 'high' };
    expect(backfillAgentChatConfig(chatConfig, { reasoningEffort: 'high' })).toEqual({
      changed: false,
    });
  });

  it('is a no-op for an agent with neither side set', () => {
    expect(backfillAgentChatConfig(undefined, undefined)).toEqual({ changed: false });
  });
});

describe('pickModelChatConfig', () => {
  it('returns only the chatConfig object', () => {
    expect(pickModelChatConfig({ chatConfig: { reasoningEffort: 'low' } })).toEqual({
      reasoningEffort: 'low',
    });
    expect(pickModelChatConfig({})).toBeUndefined();
    expect(pickModelChatConfig(null)).toBeUndefined();
  });
});
