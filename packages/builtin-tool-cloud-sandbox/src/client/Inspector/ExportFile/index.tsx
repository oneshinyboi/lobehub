'use client';

import { FilePathDisplay, StatusShimmer } from '@lobechat/shared-tool-ui/components';
import { inspectorTextStyles } from '@lobechat/shared-tool-ui/styles';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { cssVar, Icon } from '@lobehub/ui';
import { Check, X } from 'lucide-react';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import type { ExportFileState } from '../../../types';

interface ExportFileArgs {
  path?: string;
}

export const ExportFileInspector = memo<BuiltinInspectorProps<ExportFileArgs, ExportFileState>>(
  ({ args, partialArgs, isArgumentsStreaming, pluginState, isLoading }) => {
    const { t } = useTranslation('plugin');

    const filePath = args?.path || partialArgs?.path || '';
    const showShiny = isArgumentsStreaming || isLoading;

    return (
      <div className={inspectorTextStyles.root}>
        <span style={{ marginInlineEnd: 6 }}>
          {showShiny ? (
            <StatusShimmer text={<>{t('builtins.lobe-cloud-sandbox.apiName.exportFile')}:</>} />
          ) : (
            <>{t('builtins.lobe-cloud-sandbox.apiName.exportFile')}:</>
          )}
        </span>
        {filePath && <FilePathDisplay filePath={filePath} />}
        {!isLoading && pluginState !== undefined && (
          <span style={{ marginInlineStart: 4 }}>
            {pluginState.success ? (
              <Icon color={cssVar.colorSuccess} icon={Check} />
            ) : (
              <Icon color={cssVar.colorError} icon={X} />
            )}
          </span>
        )}
      </div>
    );
  },
);

ExportFileInspector.displayName = 'ExportFileInspector';
