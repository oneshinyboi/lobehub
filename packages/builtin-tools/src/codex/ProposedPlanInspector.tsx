'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import { inspectorTextStyles } from '@lobechat/shared-tool-ui/styles';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

const ProposedPlanInspector = memo<BuiltinInspectorProps>(({ isArgumentsStreaming, isLoading }) => {
  const { t } = useTranslation('plugin');
  return (
    <div className={inspectorTextStyles.root}>
      {isArgumentsStreaming || isLoading ? (
        <StatusShimmer
          text={<>{t('builtins.codex.apiName.proposed_plan', { defaultValue: 'Plan' })}</>}
        />
      ) : (
        <>{t('builtins.codex.apiName.proposed_plan', { defaultValue: 'Plan' })}</>
      )}
    </div>
  );
});

ProposedPlanInspector.displayName = 'CodexProposedPlanInspector';

export default ProposedPlanInspector;
