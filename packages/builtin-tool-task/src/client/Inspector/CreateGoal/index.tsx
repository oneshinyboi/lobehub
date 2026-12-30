'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { inspectorTextStyles } from '@/styles';

import type { CreateGoalParams, CreateGoalState } from '../../../types';

const CreateGoalInspector = memo<BuiltinInspectorProps<CreateGoalParams, CreateGoalState>>(
  ({ args, partialArgs, isArgumentsStreaming, isLoading, pluginState }) => {
    const { t } = useTranslation('plugin');
    const name = args?.name || partialArgs?.name || pluginState?.name;

    return (
      <div className={inspectorTextStyles.root}>
        <span>
          {isArgumentsStreaming || isLoading ? (
            <StatusShimmer text={<>{t('builtins.builtin-goal.apiName.createGoal')}</>} />
          ) : (
            <>{t('builtins.builtin-goal.apiName.createGoal')}</>
          )}
        </span>
        {name && <span> · {name}</span>}
      </div>
    );
  },
);

CreateGoalInspector.displayName = 'CreateGoalInspector';

export default CreateGoalInspector;
