import BusinessNotification from '@/business/client/BusinessSettingPages/Notification';
import { serverConfigSelectors, useServerConfigStore } from '@/store/serverConfig';

import WebNotificationSettings from './web';

/**
 * The web Notification tab: every deployment gets the browser Notification API
 * controls, and business deployments keep their own notification centre
 * (email / IM / inbox / push) underneath.
 */
const NotificationSettings = () => {
  const enableBusinessFeatures = useServerConfigStore(serverConfigSelectors.enableBusinessFeatures);

  return (
    <>
      <WebNotificationSettings />
      {enableBusinessFeatures && <BusinessNotification />}
    </>
  );
};

export default NotificationSettings;
