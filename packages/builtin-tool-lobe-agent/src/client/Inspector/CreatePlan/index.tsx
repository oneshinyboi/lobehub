'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { Trans, useTranslation } from 'react-i18next';

import { highlightTextStyles, inspectorTextStyles } from '@/styles';

import type { CreatePlanParams, CreatePlanState } from '../../../types';

export const CreatePlanInspector = memo<BuiltinInspectorProps<CreatePlanParams, CreatePlanState>>(
  ({ args, partialArgs, isArgumentsStreaming }) => {
    const { t } = useTranslation('plugin');

    const goal = args?.goal || partialArgs?.goal;

    if (isArgumentsStreaming && !goal) {
      return (
        <div className={inspectorTextStyles.root}>
          <span>
            <StatusShimmer text={t('builtins.lobe-agent.apiName.createPlan')} />
          </span>
        </div>
      );
    }

    const content = goal ? (
      <Trans
        components={{ goal: <span className={highlightTextStyles.primary} /> }}
        i18nKey="builtins.lobe-agent.apiName.createPlan.result"
        ns="plugin"
        values={{ goal }}
      />
    ) : (
      <span>{t('builtins.lobe-agent.apiName.createPlan')}</span>
    );

    return (
      <div className={inspectorTextStyles.root}>
        {isArgumentsStreaming ? <StatusShimmer text={content} /> : content}
      </div>
    );
  },
);

CreatePlanInspector.displayName = 'CreatePlanInspector';

export default CreatePlanInspector;
