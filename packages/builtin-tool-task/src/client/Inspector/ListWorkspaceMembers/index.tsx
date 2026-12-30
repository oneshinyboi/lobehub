'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { cssVar, Text } from '@lobehub/ui';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { inspectorTextStyles } from '@/styles';

import type { ListWorkspaceMembersParams, ListWorkspaceMembersState } from '../../../types';

export const ListWorkspaceMembersInspector = memo<
  BuiltinInspectorProps<ListWorkspaceMembersParams, ListWorkspaceMembersState>
>(({ isArgumentsStreaming, isLoading, pluginState }) => {
  const { t } = useTranslation('plugin');
  const count = pluginState?.count;
  const pending = isArgumentsStreaming || isLoading;
  const content = (
    <>
      <span>{t('builtins.lobe-task.apiName.listWorkspaceMembers')}</span>
      {typeof count === 'number' && (
        <Text code as={'span'} color={cssVar.colorTextSecondary} fontSize={12}>
          {count}
        </Text>
      )}
    </>
  );

  return (
    <div className={inspectorTextStyles.root}>
      {pending ? <StatusShimmer text={content} /> : content}
    </div>
  );
});

ListWorkspaceMembersInspector.displayName = 'ListWorkspaceMembersInspector';

export default ListWorkspaceMembersInspector;
