'use client';

import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import { Flexbox, Spin, Text } from '@lobehub/ui';
import * as stylex from '@stylexjs/stylex';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import { densityTokens } from '@/styles/density.stylex';

const styles = stylex.create({
  container: { paddingBlock: densityTokens['--lobe-density-content-gap'] },
});

const InitializingState = memo(() => {
  const { t } = useTranslation('chat');

  return (
    <Flexbox className={stylex.props(styles.container).className} gap={12}>
      <Flexbox horizontal align="center" gap={8}>
        <Spin size="small" variant="network" />
        <Text weight={500}>
          <StatusShimmer text={<>{t('task.status.initializing')}</>} />
        </Text>
      </Flexbox>
    </Flexbox>
  );
});

InitializingState.displayName = 'InitializingState';

export default InitializingState;
