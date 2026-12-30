'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { inspectorTextStyles } from '@/styles';

import type { CreateFolderArgs, CreateFolderState } from '../../../types';
import { inspectorChipStyles } from '../_styles';

export const CreateFolderInspector = memo<
  BuiltinInspectorProps<CreateFolderArgs, CreateFolderState>
>(({ args, partialArgs, isArgumentsStreaming, isLoading }) => {
  const { t } = useTranslation('plugin');

  const title = args?.title || partialArgs?.title;
  const styles = inspectorChipStyles;

  if (isArgumentsStreaming && !title) {
    return (
      <div className={inspectorTextStyles.root}>
        <span>
          <StatusShimmer text={<>{t('builtins.lobe-agent-documents.apiName.createFolder')}</>} />
        </span>
      </div>
    );
  }

  return (
    <div className={inspectorTextStyles.root} style={{ flexWrap: 'wrap', gap: 4 }}>
      <span>
        {isArgumentsStreaming || isLoading ? (
          <StatusShimmer text={<>{t('builtins.lobe-agent-documents.apiName.createFolder')}</>} />
        ) : (
          <>{t('builtins.lobe-agent-documents.apiName.createFolder')}</>
        )}
      </span>
      {title && <span className={styles.chip}>{title}</span>}
    </div>
  );
});

CreateFolderInspector.displayName = 'CreateFolderInspector';

export default CreateFolderInspector;
