'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { createStaticStyles, Flexbox, useTheme } from '@lobehub/ui';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import AgentAvatar from '@/components/AgentAvatar';
import { highlightTextStyles } from '@/styles';

import type { CreateAgentParams } from '../../../types';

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

export const CreateAgentInspector = memo<BuiltinInspectorProps<CreateAgentParams>>(
  ({ args, partialArgs, isArgumentsStreaming }) => {
    const { t } = useTranslation('plugin');
    const theme = useTheme();

    const title = args?.title || partialArgs?.title;
    const avatar = args?.avatar || partialArgs?.avatar;

    if (isArgumentsStreaming && !title) {
      return (
        <div className={styles.root}>
          <span>
            <StatusShimmer text={<>{t('builtins.lobe-agent-management.apiName.createAgent')}</>} />
          </span>
        </div>
      );
    }

    return (
      <Flexbox horizontal align={'center'} className={styles.root} gap={8}>
        <span className={styles.title}>
          {isArgumentsStreaming ? (
            <StatusShimmer
              text={<>{t('builtins.lobe-agent-management.inspector.createAgent.title')}</>}
            />
          ) : (
            <>{t('builtins.lobe-agent-management.inspector.createAgent.title')}</>
          )}
        </span>
        <AgentAvatar
          avatar={avatar}
          background={theme.colorBgContainer}
          shape={'square'}
          size={24}
          title={title || undefined}
        />
        {title && <span className={highlightTextStyles.primary}>{title}</span>}
      </Flexbox>
    );
  },
);

CreateAgentInspector.displayName = 'CreateAgentInspector';

export default CreateAgentInspector;
