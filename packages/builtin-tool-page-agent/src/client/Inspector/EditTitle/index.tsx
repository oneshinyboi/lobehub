'use client';

import type { EditTitleArgs } from '@lobechat/editor-runtime';
import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { Trans, useTranslation } from 'react-i18next';

import { highlightTextStyles, inspectorTextStyles } from '@/styles';

import type { EditTitleState } from '../../../types';

export const EditTitleInspector = memo<BuiltinInspectorProps<EditTitleArgs, EditTitleState>>(
  ({ args, partialArgs, isArgumentsStreaming }) => {
    const { t } = useTranslation('plugin');

    const title = args?.title || partialArgs?.title;

    const content = title ? (
      <Trans
        components={{ title: <span className={highlightTextStyles.gold} /> }}
        i18nKey="builtins.lobe-page-agent.apiName.editTitle.result"
        ns="plugin"
        values={{ title }}
      />
    ) : (
      <span>{t('builtins.lobe-page-agent.apiName.editTitle')}</span>
    );

    return (
      <div className={inspectorTextStyles.root}>
        {isArgumentsStreaming ? <StatusShimmer text={content} /> : content}
      </div>
    );
  },
);

EditTitleInspector.displayName = 'EditTitleInspector';

export default EditTitleInspector;
