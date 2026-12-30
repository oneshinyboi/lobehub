'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { cssVar } from '@lobehub/ui/stylex/cssVar.stylex';
import * as stylex from '@stylexjs/stylex';
import { Check, X } from 'lucide-react';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { highlightTextStyles, inspectorTextStyles } from '@/styles';

import type { ImportFromMarketParams, ImportFromMarketState } from '../../../types';

const styles = stylex.create({ statusIcon: { marginBlockEnd: '-2px', marginInlineStart: '4px' } });

export const ImportFromMarketInspector = memo<
  BuiltinInspectorProps<ImportFromMarketParams, ImportFromMarketState>
>(({ args, partialArgs, isArgumentsStreaming, isLoading, pluginState }) => {
  const { t } = useTranslation('plugin');

  const identifier = args?.identifier || partialArgs?.identifier;
  const displayName = pluginState?.name || identifier;

  if (isArgumentsStreaming && !identifier) {
    return (
      <div className={inspectorTextStyles.root}>
        <span>
          <StatusShimmer text={<>{t('builtins.lobe-skill-store.apiName.importFromMarket')}</>} />
        </span>
      </div>
    );
  }

  const isSuccess = pluginState?.success;
  const hasResult = pluginState?.success !== undefined;

  return (
    <div className={inspectorTextStyles.root}>
      <span>
        {isArgumentsStreaming || isLoading ? (
          <StatusShimmer text={<>{t('builtins.lobe-skill-store.apiName.importFromMarket')}:</>} />
        ) : (
          <>{t('builtins.lobe-skill-store.apiName.importFromMarket')}:</>
        )}
      </span>
      {displayName && <span className={highlightTextStyles.primary}>{displayName}</span>}
      {!isLoading &&
        hasResult &&
        (isSuccess ? (
          <Check
            className={stylex.props(styles.statusIcon).className}
            color={cssVar.colorSuccess}
            size="1em"
          />
        ) : (
          <X
            className={stylex.props(styles.statusIcon).className}
            color={cssVar.colorError}
            size="1em"
          />
        ))}
    </div>
  );
});

ImportFromMarketInspector.displayName = 'ImportFromMarketInspector';
