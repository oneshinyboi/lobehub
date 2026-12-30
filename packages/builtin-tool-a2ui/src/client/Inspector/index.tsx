'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import { inspectorTextStyles } from '@lobechat/shared-tool-ui/styles';
import type { BuiltinInspector, BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import {
  A2uiApiName,
  type ReadCardDocsParams,
  type RenderUIParams,
  type RenderUIState,
} from '../../types';

export const RenderUIInspector = memo<BuiltinInspectorProps<RenderUIParams, RenderUIState>>(
  ({ isArgumentsStreaming, isLoading, pluginState }) => {
    const { t } = useTranslation('plugin');
    const title = pluginState?.surface?.title;
    return (
      <div className={inspectorTextStyles.root}>
        <span>
          {isArgumentsStreaming || isLoading ? (
            <StatusShimmer text={<>{t('builtins.lobe-a2ui.apiName.renderUI')}</>} />
          ) : (
            <>{t('builtins.lobe-a2ui.apiName.renderUI')}</>
          )}
        </span>
        {title ? <span>：{title}</span> : null}
      </div>
    );
  },
);

RenderUIInspector.displayName = 'A2uiRenderUIInspector';

export const ReadCardDocsInspector = memo<BuiltinInspectorProps<ReadCardDocsParams>>(
  ({ args, isArgumentsStreaming, isLoading }) => {
    const { t } = useTranslation('plugin');
    const names = Array.isArray(args?.components) ? args.components.join(', ') : '';
    return (
      <div className={inspectorTextStyles.root}>
        <span>
          {isArgumentsStreaming || isLoading ? (
            <StatusShimmer text={<>{t('builtins.lobe-a2ui.apiName.readCardDocs')}</>} />
          ) : (
            <>{t('builtins.lobe-a2ui.apiName.readCardDocs')}</>
          )}
        </span>
        {names ? <span>：{names}</span> : null}
      </div>
    );
  },
);

ReadCardDocsInspector.displayName = 'A2uiReadCardDocsInspector';

export const A2uiInspectors: Record<string, BuiltinInspector> = {
  [A2uiApiName.readCardDocs]: ReadCardDocsInspector as BuiltinInspector,
  [A2uiApiName.renderUI]: RenderUIInspector as BuiltinInspector,
};
