'use client';

import type { BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { FilePathDisplay } from '../../components/FilePathDisplay';
import { StatusShimmer } from '../../components/StatusShimmer';
import { inspectorTextStyles } from '../../styles';

interface ListFilesArgs {
  directoryPath?: string;
  path?: string;
}

export const createListLocalFilesInspector = (translationKey: string) => {
  const Inspector = memo<BuiltinInspectorProps<ListFilesArgs, any>>(
    ({ args, partialArgs, isArgumentsStreaming, pluginState, isLoading }) => {
      const { t } = useTranslation('plugin');

      const dirPath = args?.path || args?.directoryPath || partialArgs?.path || '';
      const resultCount = pluginState?.totalCount ?? pluginState?.files?.length ?? 0;

      if (isArgumentsStreaming) {
        if (!dirPath)
          return (
            <div className={inspectorTextStyles.root}>
              <span>
                <StatusShimmer text={t(translationKey as any)} />
              </span>
            </div>
          );

        return (
          <div className={inspectorTextStyles.root}>
            <span style={{ marginInlineEnd: 6 }}>
              <StatusShimmer text={<>{t(translationKey as any)}:</>} />
            </span>
            <FilePathDisplay isDirectory filePath={dirPath} />
          </div>
        );
      }

      return (
        <div className={inspectorTextStyles.root}>
          <span style={{ marginInlineEnd: 6 }}>
            {isLoading ? (
              <StatusShimmer text={<>{t(translationKey as any)}:</>} />
            ) : (
              <>{t(translationKey as any)}:</>
            )}
          </span>
          <FilePathDisplay isDirectory filePath={dirPath} />
          {!isLoading && resultCount > 0 && (
            <span style={{ marginInlineStart: 4 }}>({resultCount})</span>
          )}
        </div>
      );
    },
  );
  Inspector.displayName = 'ListLocalFilesInspector';
  return Inspector;
};
