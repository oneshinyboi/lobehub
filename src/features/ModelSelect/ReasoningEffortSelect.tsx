'use client';

import { Select, Tooltip } from '@lobehub/ui';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { useReasoningEffortControl } from '@/features/ChatInput/hooks/useReasoningEffortControl';

interface ReasoningEffortSelectProps {
  agentId: string;
  disabled?: boolean;
  model: string;
  provider: string;
}

/**
 * Default reasoning effort / mode for the agent's model, shown next to the
 * model picker on the Agent Profile page. It edits the agent's own
 * `chatConfig`, the same value a new conversation starts from.
 */
const ReasoningEffortSelect = memo<ReasoningEffortSelectProps>(
  ({ agentId, disabled, model, provider }) => {
    const { t } = useTranslation(['setting', 'chat']);

    const {
      effortLevels,
      effortValue,
      hasEffort,
      hasReasoningMode,
      hasReasoningParams,
      modeLevels,
      modeValue,
      select,
      updating,
    } = useReasoningEffortControl(model, provider, undefined, agentId);

    if (!hasReasoningParams) return null;

    return (
      <Tooltip
        title={t('settingAgent.runtimeConfig.reasoningEffortHintForAgent', { ns: 'setting' })}
      >
        <div style={{ display: 'flex', gap: 8 }}>
          {hasEffort && (
            <Select
              disabled={disabled || updating}
              placeholder={t('reasoningEffort.title', { ns: 'chat' })}
              popupMatchSelectWidth={false}
              value={effortValue}
              options={effortLevels.map((level) => ({
                label: t(`reasoningEffort.levels.${level}`, { ns: 'chat' }),
                value: level,
              }))}
              onChange={(value) => {
                if (typeof value === 'string')
                  select({ reasoningEffort: value as typeof effortValue });
              }}
            />
          )}
          {hasReasoningMode && (
            <Select
              disabled={disabled || updating}
              popupMatchSelectWidth={false}
              value={modeValue}
              options={modeLevels.map((mode) => ({
                label: t(`reasoningEffort.mode.${mode}`, { ns: 'chat' }),
                value: mode,
              }))}
              onChange={(value) => {
                if (typeof value === 'string') select({ reasoningMode: value as typeof modeValue });
              }}
            />
          )}
        </div>
      </Tooltip>
    );
  },
);

ReasoningEffortSelect.displayName = 'ReasoningEffortSelect';

export default ReasoningEffortSelect;
