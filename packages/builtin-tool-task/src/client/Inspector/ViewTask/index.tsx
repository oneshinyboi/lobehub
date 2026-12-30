'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { cssVar } from '@lobehub/ui/stylex/cssVar.stylex';
import * as stylex from '@stylexjs/stylex';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { inspectorTextStyles } from '@/styles';

import type { ViewTaskParams, ViewTaskState } from '../../../types';

const styles = stylex.create({
  identifierChip: {
    flexShrink: 0,
    marginInlineStart: '6px',
    paddingBlock: '2px',
    paddingInline: '8px',
    borderRadius: '999px',
    fontFamily: cssVar.fontFamilyCode,
    fontSize: '12px',
    color: cssVar.colorTextSecondary,
    backgroundColor: cssVar.colorFillTertiary,
    backgroundImage: 'none',
  },
});

export const ViewTaskInspector = memo<BuiltinInspectorProps<ViewTaskParams, ViewTaskState>>(
  ({ args, partialArgs, isArgumentsStreaming, isLoading, pluginState }) => {
    const { t } = useTranslation('plugin');

    const identifier = pluginState?.identifier ?? args?.identifier ?? partialArgs?.identifier;

    return (
      <div className={inspectorTextStyles.root}>
        <span>
          {isArgumentsStreaming || isLoading ? (
            <StatusShimmer text={<>{t('builtins.lobe-task.apiName.viewTask')}</>} />
          ) : (
            <>{t('builtins.lobe-task.apiName.viewTask')}</>
          )}
        </span>
        {identifier && <span {...stylex.props(styles.identifierChip)}>{identifier}</span>}
      </div>
    );
  },
);

ViewTaskInspector.displayName = 'ViewTaskInspector';

export default ViewTaskInspector;
