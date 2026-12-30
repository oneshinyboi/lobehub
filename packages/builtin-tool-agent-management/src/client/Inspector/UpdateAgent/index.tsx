'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { createStaticStyles, Flexbox } from '@lobehub/ui';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { highlightTextStyles } from '@/styles';

import type { UpdateAgentParams } from '../../../types';

const styles = createStaticStyles(({ css, cssVar }) => ({
  root: css`
    overflow: hidden;
    display: flex;
    gap: 8px;
    align-items: center;
  `,
  title: css`
    flex-shrink: 0;
    color: ${cssVar.colorTextSecondary};
    white-space: nowrap;
  `,
}));

export const UpdateAgentInspector = memo<BuiltinInspectorProps<UpdateAgentParams>>(
  ({ args, partialArgs, isArgumentsStreaming }) => {
    const { t } = useTranslation('plugin');

    const agentId = args?.agentId || partialArgs?.agentId;

    if (isArgumentsStreaming && !agentId) {
      return (
        <div className={styles.root}>
          <span>
            <StatusShimmer text={<>{t('builtins.lobe-agent-management.apiName.updateAgent')}</>} />
          </span>
        </div>
      );
    }

    return (
      <Flexbox horizontal align={'center'} className={styles.root} gap={8}>
        <span className={styles.title}>
          {isArgumentsStreaming ? (
            <StatusShimmer
              text={<>{t('builtins.lobe-agent-management.inspector.updateAgent.title')}</>}
            />
          ) : (
            <>{t('builtins.lobe-agent-management.inspector.updateAgent.title')}</>
          )}
        </span>
        {agentId && <span className={highlightTextStyles.primary}>{agentId}</span>}
      </Flexbox>
    );
  },
);

UpdateAgentInspector.displayName = 'UpdateAgentInspector';

export default UpdateAgentInspector;
