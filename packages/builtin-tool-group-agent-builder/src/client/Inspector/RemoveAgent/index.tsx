'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { createStaticStyles, cssVar, Flexbox } from '@lobehub/ui';
import { Check } from 'lucide-react';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import Avatar from '@/components/Avatar';

import type { RemoveAgentParams, RemoveAgentState } from '../../../types';

const styles = createStaticStyles(({ css, cssVar: cv }) => ({
  root: css`
    overflow: hidden;
    display: flex;
    gap: 8px;
    align-items: center;
  `,
  statusIcon: css`
    flex-shrink: 0;
    margin-block-end: -2px;
  `,
  title: css`
    flex-shrink: 0;
    color: ${cv.colorTextSecondary};
    white-space: nowrap;
  `,
}));

export const RemoveAgentInspector = memo<
  BuiltinInspectorProps<RemoveAgentParams, RemoveAgentState>
>(({ args, partialArgs, isArgumentsStreaming, isLoading, pluginState }) => {
  const { t } = useTranslation('plugin');

  const agentId = args?.agentId || partialArgs?.agentId;
  const displayName = pluginState?.agentName || agentId;
  const avatar = pluginState?.agentAvatar;

  // Initial streaming state
  if (isArgumentsStreaming && !agentId) {
    return (
      <div className={styles.root}>
        <span>
          <StatusShimmer text={<>{t('builtins.lobe-group-agent-builder.apiName.removeAgent')}</>} />
        </span>
      </div>
    );
  }

  const isSuccess = pluginState?.success;

  return (
    <Flexbox horizontal align={'center'} className={styles.root} gap={8}>
      <span className={styles.title}>
        {isArgumentsStreaming || isLoading ? (
          <StatusShimmer
            text={<>{t('builtins.lobe-group-agent-builder.apiName.removeAgent')}:</>}
          />
        ) : (
          <>{t('builtins.lobe-group-agent-builder.apiName.removeAgent')}:</>
        )}
      </span>
      {avatar && (
        <Avatar avatar={avatar} shape={'square'} size={20} title={displayName || undefined} />
      )}
      {displayName && <span>{displayName}</span>}
      {!isLoading && isSuccess && (
        <Check className={styles.statusIcon} color={cssVar.colorSuccess} size="1em" />
      )}
    </Flexbox>
  );
});

RemoveAgentInspector.displayName = 'RemoveAgentInspector';

export default RemoveAgentInspector;
