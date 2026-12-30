'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import { highlightTextStyles, inspectorTextStyles } from '@lobechat/shared-tool-ui/styles';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { ClaudeCodeApiName, type WebSearchArgs } from '../../types';

export const WebSearchInspector = memo<BuiltinInspectorProps<WebSearchArgs>>(
  ({ args, partialArgs, isArgumentsStreaming, isLoading }) => {
    const { t } = useTranslation('plugin');
    const label = t(ClaudeCodeApiName.WebSearch as any);
    const query = (args?.query || partialArgs?.query || '').trim();

    if (isArgumentsStreaming && !query) {
      return (
        <div className={inspectorTextStyles.root}>
          <StatusShimmer text={label} />
        </div>
      );
    }

    const isShiny = isArgumentsStreaming || isLoading;

    return (
      <div className={inspectorTextStyles.root}>
        <span>{isShiny ? <StatusShimmer text={label} /> : <>{label}</>}</span>
        {query && (
          <>
            <span>: </span>
            <span className={highlightTextStyles.primary}>{query}</span>
          </>
        )}
      </div>
    );
  },
);

WebSearchInspector.displayName = 'ClaudeCodeWebSearchInspector';
