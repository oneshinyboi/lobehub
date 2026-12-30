import { StatusShimmer } from '@lobechat/shared-tool-ui/components';
import { cssVar } from '@lobehub/ui/stylex/cssVar.stylex';
import * as stylex from '@stylexjs/stylex';
import { useTranslation } from 'react-i18next';

const styles = stylex.create({
  hint: {
    color: cssVar.colorTextTertiary,
    flex: 'none',
    fontSize: '12px',
    paddingInline: '4px',
    whiteSpace: 'nowrap',
  },
});

/** Sits right after the device chip while that cloud machine is waking up. */
const DeviceWakeHint = () => {
  const { t } = useTranslation('chat');

  return (
    <span {...stylex.props(styles.hint)}>
      <StatusShimmer text={t('platformAgent.deviceGuard.waking.title')} />
    </span>
  );
};

export default DeviceWakeHint;
