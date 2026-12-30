'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import { highlightTextStyles, inspectorTextStyles } from '@lobechat/shared-tool-ui/styles';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { type CodexWebSearchArgs, getWebSearchQuery } from './webSearchUtils';

const WebSearchInspector = memo<BuiltinInspectorProps<CodexWebSearchArgs, CodexWebSearchArgs>>(
  ({ args, partialArgs, pluginState, isArgumentsStreaming, isLoading }) => {
    const { t } = useTranslation('plugin');
    const label = t('builtins.codex.apiName.web_search', { defaultValue: 'Search the web' });
    const query =
      getWebSearchQuery(args) || getWebSearchQuery(partialArgs) || getWebSearchQuery(pluginState);

    if (isArgumentsStreaming && !query) {
      return (
        <div className={inspectorTextStyles.root}>
          <StatusShimmer text={label} />
        </div>
      );
    }

    return (
      <div className={inspectorTextStyles.root}>
        <span>
          {isArgumentsStreaming || isLoading ? <StatusShimmer text={<>{label}</>} /> : <>{label}</>}
        </span>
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

WebSearchInspector.displayName = 'CodexWebSearchInspector';

export default WebSearchInspector;
