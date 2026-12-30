'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import type { BuiltinInspectorProps } from '@lobechat/types';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { highlightTextStyles, inspectorTextStyles } from '@/styles';

interface CrawlSinglePageParams {
  url: string;
}

export const CrawlSinglePageInspector = memo<BuiltinInspectorProps<CrawlSinglePageParams>>(
  ({ args, partialArgs, isArgumentsStreaming }) => {
    const { t } = useTranslation('plugin');

    const url = args?.url || partialArgs?.url;

    if (isArgumentsStreaming && !url) {
      return (
        <div className={inspectorTextStyles.root}>
          <span>
            <StatusShimmer text={<>{t('builtins.lobe-web-browsing.apiName.crawlSinglePage')}</>} />
          </span>
        </div>
      );
    }

    return (
      <div className={inspectorTextStyles.root}>
        <span>
          {isArgumentsStreaming ? (
            <StatusShimmer
              text={
                <>
                  {t('builtins.lobe-web-browsing.apiName.crawlSinglePage')}:{'\u00A0'}
                </>
              }
            />
          ) : (
            <>
              {t('builtins.lobe-web-browsing.apiName.crawlSinglePage')}:{'\u00A0'}
            </>
          )}
        </span>
        {url && <span className={highlightTextStyles.gold}>{url}</span>}
      </div>
    );
  },
);

CrawlSinglePageInspector.displayName = 'CrawlSinglePageInspector';

export default CrawlSinglePageInspector;
