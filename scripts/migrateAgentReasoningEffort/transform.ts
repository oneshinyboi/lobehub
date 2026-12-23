export const REASONING_CONFIG_KEYS = ['reasoningEffort', 'reasoningMode'] as const;

const isRecord = (value: unknown): value is Record<string, unknown> =>
  !!value && typeof value === 'object' && !Array.isArray(value);

export interface BackfillAgentChatConfigResult {
  changed: boolean;
  next?: Record<string, unknown> | null;
}

/**
 * Copies the personal model-instance reasoning pick (`ai_models.config.chatConfig`)
 * into an agent's `chat_config`, replacing the two agent reasoning fields.
 *
 * The old model-instance runtime respected only the model config, so the two
 * agent fields are always rewritten: set from the model pick when it has one,
 * otherwise removed so a pre-migration legacy agent value cannot resurface now
 * that the agent config is the source of truth.
 */
export const backfillAgentChatConfig = (
  chatConfig: unknown,
  modelChatConfig: unknown,
): BackfillAgentChatConfigResult => {
  const current = isRecord(chatConfig) ? chatConfig : undefined;
  const model = isRecord(modelChatConfig) ? modelChatConfig : undefined;

  const next: Record<string, unknown> = { ...current };
  for (const key of REASONING_CONFIG_KEYS) {
    const value = model?.[key];
    if (value === undefined || value === null) delete next[key];
    else next[key] = value;
  }

  const changed = REASONING_CONFIG_KEYS.some((key) => {
    const before = current && Object.hasOwn(current, key) ? current[key] : undefined;
    const after = Object.hasOwn(next, key) ? next[key] : undefined;
    return before !== after;
  });
  if (!changed) return { changed: false };

  return {
    changed: true,
    // Keep a missing config missing when the only change is clearing stale keys.
    next: Object.keys(next).length === 0 && !current ? null : next,
  };
};

export const pickModelChatConfig = (config: unknown): Record<string, unknown> | undefined => {
  if (!isRecord(config)) return undefined;
  const chatConfig = config.chatConfig;
  return isRecord(chatConfig) ? chatConfig : undefined;
};
