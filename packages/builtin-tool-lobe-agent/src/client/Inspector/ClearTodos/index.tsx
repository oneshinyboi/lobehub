'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { cssVar } from '@lobehub/ui/stylex/cssVar.stylex';
import * as stylex from '@stylexjs/stylex';
import { memo } from 'react';
import { Trans, useTranslation } from 'react-i18next';

import { inspectorTextStyles } from '@/styles';

import type { ClearTodosParams, ClearTodosState } from '../../../types';

const styles = stylex.create({
  mode: {
    paddingBlockEnd: '1px',
    color: cssVar.colorText,
    backgroundImage: `linear-gradient(to top, ${cssVar.colorWarningBg} 40%, transparent 40%)`,
    backgroundColor: 'transparent',
  },
});

export const ClearTodosInspector = memo<BuiltinInspectorProps<ClearTodosParams, ClearTodosState>>(
  ({ args, partialArgs, isArgumentsStreaming }) => {
    const { t } = useTranslation('plugin');

    const mode = args?.mode || partialArgs?.mode;

    if (isArgumentsStreaming && !mode) {
      return (
        <div className={inspectorTextStyles.root}>
          <span>
            <StatusShimmer text={t('builtins.lobe-agent.apiName.clearTodos')} />
          </span>
        </div>
      );
    }

    const modeLabel =
      mode === 'all'
        ? t('builtins.lobe-agent.apiName.clearTodos.modeAll')
        : t('builtins.lobe-agent.apiName.clearTodos.modeCompleted');

    const content = (
      <Trans
        components={{ mode: <span {...stylex.props(styles.mode)} /> }}
        i18nKey="builtins.lobe-agent.apiName.clearTodos.result"
        ns="plugin"
        values={{ mode: modeLabel }}
      />
    );

    return (
      <div className={inspectorTextStyles.root}>
        {isArgumentsStreaming ? <StatusShimmer text={content} /> : content}
      </div>
    );
  },
);

ClearTodosInspector.displayName = 'ClearTodosInspector';

export default ClearTodosInspector;
