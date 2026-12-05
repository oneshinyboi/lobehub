import { Alert, Button, Flexbox, Tag } from '@lobehub/ui';
import { Form, useForm } from '@lobehub/ui/form';
import { Play } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { FORM_STYLE } from '@/const/layoutTokens';
import { SettingsSearchAnchor } from '@/features/SettingsSearch/anchor';
import {
  type BrowserNotificationPermission,
  getBrowserNotificationPermission,
  requestBrowserNotificationPermission,
  showBrowserNotification,
} from '@/services/browserNotification';

const statusColor = (permission: BrowserNotificationPermission) => {
  if (permission === 'granted') return 'success';
  if (permission === 'denied') return 'error';

  return 'warning';
};

const WebNotificationSettings = () => {
  const { t } = useTranslation('setting');
  const [permission, setPermission] = useState<BrowserNotificationPermission>(() =>
    getBrowserNotificationPermission(),
  );
  const form = useForm();

  const syncPermission = useCallback(() => {
    setPermission(getBrowserNotificationPermission());
  }, []);

  useEffect(() => {
    // Permission can change in the browser's site settings while this page is open.
    window.addEventListener('focus', syncPermission);
    document.addEventListener('visibilitychange', syncPermission);

    return () => {
      window.removeEventListener('focus', syncPermission);
      document.removeEventListener('visibilitychange', syncPermission);
    };
  }, [syncPermission]);

  const handleEnable = async () => {
    try {
      setPermission(await requestBrowserNotificationPermission());
    } catch (error) {
      console.error('Failed to request notification permission:', error);
      syncPermission();
    }
  };

  const handlePreview = () => {
    showBrowserNotification({
      body: t('webNotification.previewBody'),
      force: true,
      title: t('webNotification.previewTitle'),
    });
  };

  const hint =
    permission === 'denied'
      ? t('webNotification.deniedHint')
      : permission === 'unsupported'
        ? t('webNotification.unsupportedHint')
        : undefined;

  return (
    <Flexbox gap={16}>
      {hint && <Alert description={hint} type={permission === 'denied' ? 'error' : 'info'} />}
      <Form
        collapsible={false}
        form={form}
        itemMinWidth={FORM_STYLE.itemMinWidth}
        itemsType={'group'}
        style={FORM_STYLE.style}
        variant={'filled'}
        items={[
          {
            children: [
              {
                children: (
                  <Flexbox horizontal align={'center'} gap={8}>
                    <Tag color={statusColor(permission)}>
                      {t(`webNotification.permission.${permission}`)}
                    </Tag>
                    {permission === 'default' && (
                      <Button type={'primary'} onClick={handleEnable}>
                        {t('webNotification.request')}
                      </Button>
                    )}
                    {permission === 'granted' && (
                      <Button icon={Play} onClick={handlePreview}>
                        {t('webNotification.preview')}
                      </Button>
                    )}
                  </Flexbox>
                ),
                desc: t('webNotification.desc'),
                label: (
                  <SettingsSearchAnchor id={'notification-web-permission'}>
                    {t('webNotification.label')}
                  </SettingsSearchAnchor>
                ),
              },
            ],
            title: t('webNotification.title'),
          },
        ]}
      />
    </Flexbox>
  );
};

export default WebNotificationSettings;
