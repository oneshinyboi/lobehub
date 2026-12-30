'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { inspectorTextStyles } from '@/styles';

import type { CreateDocumentArgs, CreateDocumentState } from '../../../types';
import { inspectorChipStyles } from '../_styles';

export const CreateDocumentInspector = memo<
  BuiltinInspectorProps<CreateDocumentArgs, CreateDocumentState>
>(({ args, partialArgs, isArgumentsStreaming, isLoading }) => {
  const { t } = useTranslation('plugin');

  const title = args?.title || partialArgs?.title;
  const scope = args?.scope || partialArgs?.scope;
  const styles = inspectorChipStyles;

  if (isArgumentsStreaming && !title) {
    return (
      <div className={inspectorTextStyles.root}>
        <span>
          <StatusShimmer text={<>{t('builtins.lobe-agent-documents.apiName.createDocument')}</>} />
        </span>
      </div>
    );
  }

  return (
    <div className={inspectorTextStyles.root} style={{ flexWrap: 'wrap', gap: 4 }}>
      <span>
        {isArgumentsStreaming || isLoading ? (
          <StatusShimmer text={<>{t('builtins.lobe-agent-documents.apiName.createDocument')}</>} />
        ) : (
          <>{t('builtins.lobe-agent-documents.apiName.createDocument')}</>
        )}
      </span>
      {title && <span className={styles.chip}>{title}</span>}
      {scope && (
        <>
          <span className={styles.separator}>·</span>
          <span className={styles.subdued}>
            {t(`builtins.lobe-agent-documents.inspector.scope.${scope}` as const)}
          </span>
        </>
      )}
    </div>
  );
});

CreateDocumentInspector.displayName = 'CreateDocumentInspector';

export default CreateDocumentInspector;
