'use client';

import { ICON_SIZE } from '@lobechat/const/iconSize';
import type { RenameLocalFileParams } from '@lobechat/electron-client-ipc';
import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { MaterialFileTypeIcon } from '@lobehub/ui';
import * as stylex from '@stylexjs/stylex';
import path from 'path-browserify-esm';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { highlightTextStyles, inspectorTextStyles } from '@/styles';

import type { LocalRenameFileState } from '../../..';

const styles = stylex.create({ icon: { flexShrink: 0, marginInlineEnd: '4px' } });

export const RenameLocalFileInspector = memo<
  BuiltinInspectorProps<RenameLocalFileParams, LocalRenameFileState>
>(({ args, partialArgs, isArgumentsStreaming }) => {
  const { t } = useTranslation('plugin');

  const filePath = args?.path || partialArgs?.path || '';
  const newName = args?.newName || partialArgs?.newName || '';

  // Get the old filename from path
  const oldName = filePath ? path.basename(filePath) : '';

  return (
    <div className={inspectorTextStyles.root}>
      {oldName && newName ? (
        <>
          <span>
            {isArgumentsStreaming ? (
              <StatusShimmer
                text={`${t('builtins.lobe-local-system.apiName.renameLocalFile')} ${oldName} → `}
              />
            ) : (
              <>
                {t('builtins.lobe-local-system.apiName.renameLocalFile')} {oldName} →{' '}
              </>
            )}
          </span>
          <MaterialFileTypeIcon
            className={stylex.props(styles.icon).className}
            filename={newName}
            size={ICON_SIZE.sm}
            type={'file'}
            variant={'raw'}
          />
          <span className={highlightTextStyles.primary}>
            {isArgumentsStreaming ? <StatusShimmer text={newName} /> : newName}
          </span>
        </>
      ) : (
        <span>
          {isArgumentsStreaming ? (
            <StatusShimmer text={t('builtins.lobe-local-system.apiName.renameLocalFile')} />
          ) : (
            t('builtins.lobe-local-system.apiName.renameLocalFile')
          )}
        </span>
      )}
    </div>
  );
});

RenameLocalFileInspector.displayName = 'RenameLocalFileInspector';
