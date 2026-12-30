'use client';

import type { BuiltinInspectorProps } from '@lobechat/types';
import { cssVar, Icon, Text } from '@lobehub/ui';
import { Plus } from 'lucide-react';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { FilePathDisplay } from '../../components/FilePathDisplay';
import { StatusShimmer } from '../../components/StatusShimmer';
import { inspectorTextStyles } from '../../styles';

interface WriteFileArgs {
  content?: string;
  file_path?: string;
  filePath?: string;
  path?: string;
}

export const createWriteLocalFileInspector = (translationKey: string) => {
  const Inspector = memo<BuiltinInspectorProps<WriteFileArgs, any>>(
    ({ args, partialArgs, isArgumentsStreaming, isLoading }) => {
      const { t } = useTranslation('plugin');

      const filePath =
        args?.path ||
        args?.filePath ||
        args?.file_path ||
        partialArgs?.path ||
        partialArgs?.filePath ||
        partialArgs?.file_path ||
        '';
      const lineCount = args?.content?.split('\n').length;

      if (isArgumentsStreaming) {
        if (!filePath)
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
            <FilePathDisplay filePath={filePath} />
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
          <FilePathDisplay filePath={filePath} />
          {!isLoading && lineCount && (
            <>
              {' '}
              <Text code as={'span'} color={cssVar.colorSuccess} fontSize={12}>
                <Icon icon={Plus} />
                {lineCount}
              </Text>
            </>
          )}
        </div>
      );
    },
  );
  Inspector.displayName = 'WriteLocalFileInspector';
  return Inspector;
};
