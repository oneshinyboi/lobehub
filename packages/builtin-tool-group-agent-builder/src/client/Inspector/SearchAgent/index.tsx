'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { cssVar, Text } from '@lobehub/ui';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { highlightTextStyles, inspectorTextStyles } from '@/styles';

import type { SearchAgentParams, SearchAgentState } from '../../../types';

export const SearchAgentInspector = memo<
  BuiltinInspectorProps<SearchAgentParams, SearchAgentState>
>(({ args, partialArgs, isArgumentsStreaming, isLoading, pluginState }) => {
  const { t } = useTranslation('plugin');

  const query = args?.query || partialArgs?.query;

  // Initial streaming state
  if (isArgumentsStreaming && !query) {
    return (
      <div className={inspectorTextStyles.root}>
        <span>
          <StatusShimmer text={<>{t('builtins.lobe-group-agent-builder.apiName.searchAgent')}</>} />
        </span>
      </div>
    );
  }

  const resultCount = pluginState?.total ?? pluginState?.agents?.length ?? 0;
  const hasResults = resultCount > 0;

  return (
    <div className={inspectorTextStyles.root}>
      <span>
        {isArgumentsStreaming || isLoading ? (
          <StatusShimmer text={<>{t('builtins.lobe-group-agent-builder.apiName.searchAgent')}</>} />
        ) : (
          <>{t('builtins.lobe-group-agent-builder.apiName.searchAgent')}</>
        )}
      </span>
      {query && (
        <>
          :<span className={highlightTextStyles.primary}>{query}</span>
        </>
      )}
      {!isLoading &&
        !isArgumentsStreaming &&
        pluginState?.agents &&
        (hasResults ? (
          <span style={{ marginInlineStart: 4 }}>({resultCount})</span>
        ) : (
          <Text
            as={'span'}
            color={cssVar.colorTextDescription}
            fontSize={12}
            style={{ marginInlineStart: 4 }}
          >
            ({t('builtins.lobe-group-agent-builder.inspector.noResults')})
          </Text>
        ))}
    </div>
  );
});

SearchAgentInspector.displayName = 'SearchAgentInspector';

export default SearchAgentInspector;
