import type { CompressionBudget, GeneralAgentConfig } from '../types';
import { getCompressionThreshold, getKeepRecentTokens } from '../utils/tokenCounter';

type CompressionConfig = GeneralAgentConfig['compressionConfig'];

// Leave 35% of the model window for server-side context engineering (system
// role, knowledge, memories, skills, etc.) and the model's completion. The
// initial 50% threshold still supplies the lower side of the hysteresis band.
const DEFAULT_RECOMPRESSION_THRESHOLD_RATIO = 0.65;

/**
 * Find existing compression summary from messages
 * Looks for MessageGroup with type 'compression' and extracts its content
 */
export const findExistingSummary = (messages: any[]): string | undefined => {
  const compressedGroupSummaries = messages
    .filter(
      (message) =>
        (message.role === 'compressedGroup' || message.messageGroupType === 'compression') &&
        message.content,
    )
    .map((message) => message.content as string);

  if (compressedGroupSummaries.length > 0) return compressedGroupSummaries.join('\n\n');

  // Keep compatibility with the legacy system-message summary representation.
  for (let index = messages.length - 1; index >= 0; index--) {
    const msg = messages[index];
    if (msg.role === 'system' && msg.metadata?.compressionSummary) {
      return msg.content;
    }
  }
  return undefined;
};

/**
 * Use hysteresis after the first compression. A freshly compressed context can
 * sit just below the ordinary threshold; applying the same threshold again
 * makes one small tool result trigger another compression before the model can
 * act on it. Keep the initial threshold conservative, then allow the compressed
 * context to grow to a higher watermark before compressing it again.
 */
export const getCompressionThresholdRatio = (
  config: CompressionConfig,
  messages: any[],
): number | undefined => {
  const initialRatio = config?.thresholdRatio;
  if (!findExistingSummary(messages)) return initialRatio;

  const configuredRecompressionRatio = config?.recompressionThresholdRatio;
  if (configuredRecompressionRatio !== undefined) return configuredRecompressionRatio;

  return Math.max(initialRatio ?? 0, DEFAULT_RECOMPRESSION_THRESHOLD_RATIO);
};

/** Compression threshold (tokens) that applies to `messages`. */
export const getCompressionThresholdFor = (config: CompressionConfig, messages: any[]): number =>
  getCompressionThreshold({
    maxWindowToken: config?.maxWindowToken,
    thresholdRatio: getCompressionThresholdRatio(config, messages),
  });

/**
 * Kept-tail budget for the threshold that applies to `messages`, shared by the
 * trigger (`compressionBudget`) and the `compress_context` cut so both agree
 * on what stays verbatim.
 */
export const getKeepRecentTokensFor = (config: CompressionConfig, messages: any[]): number =>
  getKeepRecentTokens(getCompressionThresholdFor(config, messages), config?.keepRecentTokens);

/**
 * Budget `call_llm` evaluates after context engineering.
 *
 * With auto context compression off the budget still travels as a window-edge
 * guard: its threshold sits at the model's full window (`thresholdRatio: 1`),
 * so it fires only when the assembled request is about to outgrow the window,
 * and `hardLimitOnly` tells `call_llm` to skip the cheap early compressions
 * (cold cache). Without it an unattended run that reaches the window
 * dead-ends on the manual "Context window exceeded — Compact context" card.
 */
export const getCompressionBudgetPayload = (
  config: CompressionConfig,
  messages: any[],
): CompressionBudget | undefined => {
  const hardLimitOnly = config?.enabled === false;
  const existingSummary = findExistingSummary(messages);
  const thresholdRatio = hardLimitOnly ? 1 : getCompressionThresholdRatio(config, messages);
  const keepRecentTokens = getKeepRecentTokensFor(config, messages);

  return {
    ...(hardLimitOnly && { hardLimitOnly }),
    ...(existingSummary !== undefined && { existingSummary }),
    ...(keepRecentTokens > 0 && { keepRecentTokens }),
    ...(config?.maxWindowToken !== undefined && { maxWindowToken: config.maxWindowToken }),
    ...(thresholdRatio !== undefined && { thresholdRatio }),
  };
};
