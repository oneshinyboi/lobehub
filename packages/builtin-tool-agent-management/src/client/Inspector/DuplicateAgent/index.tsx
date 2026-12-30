'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { createStaticStyles, Flexbox } from '@lobehub/ui';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { highlightTextStyles } from '@/styles';

import type { DuplicateAgentParams } from '../../../types';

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

export const DuplicateAgentInspector = memo<BuiltinInspectorProps<DuplicateAgentParams>>(
  ({ args, partialArgs, isArgumentsStreaming }) => {
    const { t } = useTranslation('plugin');

    const agentId = args?.agentId || partialArgs?.agentId;
    const newTitle = args?.newTitle || partialArgs?.newTitle;

    if (isArgumentsStreaming && !agentId) {
      return (
        <div className={styles.root}>
          <span>
            <StatusShimmer
              text={<>{t('builtins.lobe-agent-management.apiName.duplicateAgent')}</>}
            />
          </span>
        </div>
      );
    }

    return (
      <Flexbox horizontal align={'center'} className={styles.root} gap={8}>
        <span className={styles.title}>
          {isArgumentsStreaming ? (
            <StatusShimmer
              text={<>{t('builtins.lobe-agent-management.inspector.duplicateAgent.title')}</>}
            />
          ) : (
            <>{t('builtins.lobe-agent-management.inspector.duplicateAgent.title')}</>
          )}
        </span>
        <span className={highlightTextStyles.primary}>{newTitle || agentId}</span>
      </Flexbox>
    );
  },
);

DuplicateAgentInspector.displayName = 'DuplicateAgentInspector';

export default DuplicateAgentInspector;
