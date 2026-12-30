'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { inspectorTextStyles } from '@/styles';

import type { UpdateIdentityMemoryParams, UpdateIdentityMemoryState } from '../../../types';

export const UpdateIdentityMemoryInspector = memo<
  BuiltinInspectorProps<UpdateIdentityMemoryParams, UpdateIdentityMemoryState>
>(({ args, partialArgs, isArgumentsStreaming, isLoading }) => {
  const { t } = useTranslation('plugin');

  const id = args?.id || partialArgs?.id;

  // Initial streaming state
  if (isArgumentsStreaming && !id) {
    return (
      <div className={inspectorTextStyles.root}>
        <span>
          <StatusShimmer
            text={<>{t('builtins.lobe-user-memory.apiName.updateIdentityMemory')}</>}
          />
        </span>
      </div>
    );
  }

  return (
    <div className={inspectorTextStyles.root}>
      <span>
        {isArgumentsStreaming || isLoading ? (
          <StatusShimmer
            text={<>{t('builtins.lobe-user-memory.apiName.updateIdentityMemory')}</>}
          />
        ) : (
          <>{t('builtins.lobe-user-memory.apiName.updateIdentityMemory')}</>
        )}
      </span>
    </div>
  );
});

UpdateIdentityMemoryInspector.displayName = 'UpdateIdentityMemoryInspector';

export default UpdateIdentityMemoryInspector;
