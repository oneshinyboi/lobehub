'use client';

import {
  Button,
  createModal,
  Flexbox,
  Input,
  ModalFooter,
  type ModalInstance,
  Text,
  toast,
  useModalContext,
} from '@lobehub/ui';
import { t as translate } from 'i18next';
import { memo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { lambdaClient } from '@/libs/trpc/client';

import { useSwitchWorkspace } from '../../hooks/useSwitchWorkspace';
import { useWorkspaceStore, type WorkspaceListItem } from '../../store/workspace';

/** The irreversible consequences listed above the type-to-confirm input. */
const WARNING_ITEM_KEYS = [
  'workspace.general.delete.confirm.warning.items.agents',
  'workspace.general.delete.confirm.warning.items.conversations',
  'workspace.general.delete.confirm.warning.items.files',
  'workspace.general.delete.confirm.warning.items.members',
] as const;

type DeleteErrorKey =
  | 'workspace.general.delete.blocked.environments'
  | 'workspace.general.delete.blocked.pendingTransfer'
  | 'workspace.general.delete.failed';

/**
 * Server refusals are stable substrings rather than codes, so the modal can
 * point at the actual blocker (a pending agent transfer, environments still on
 * the workspace) instead of a generic failure.
 */
const getDeleteErrorKey = (error: unknown): DeleteErrorKey => {
  const message = (error instanceof Error ? error.message : String(error ?? '')).toLowerCase();

  if (message.includes('agent transfer')) return 'workspace.general.delete.blocked.pendingTransfer';
  if (message.includes('environments')) return 'workspace.general.delete.blocked.environments';

  return 'workspace.general.delete.failed';
};

interface DeleteWorkspaceModalProps {
  workspace: WorkspaceListItem;
}

/**
 * Type-to-confirm deletion for a workspace. Deleting cascades everything in the
 * workspace and cannot be undone, so the confirm button only arms once the
 * workspace name is typed (trimmed, case-insensitive).
 */
const DeleteWorkspaceModal = memo<DeleteWorkspaceModalProps>(({ workspace }) => {
  const { t } = useTranslation('setting');
  const { close } = useModalContext();
  const applyWorkspaces = useWorkspaceStore((state) => state.applyWorkspaces);
  const { switchToPersonal } = useSwitchWorkspace();

  const [confirmText, setConfirmText] = useState('');
  const [loading, setLoading] = useState(false);
  const [errorKey, setErrorKey] = useState<DeleteErrorKey | null>(null);

  const armed =
    confirmText.trim().toLowerCase() === workspace.name.trim().toLowerCase() &&
    workspace.name.trim().length > 0;
  const namePrompt = String(
    t('workspace.general.delete.confirm.namePrompt', { name: workspace.name }),
  );

  const handleConfirm = async () => {
    if (!armed || loading) return;

    setLoading(true);
    setErrorKey(null);

    try {
      await lambdaClient.workspace.delete.mutate();
    } catch (error) {
      setErrorKey(getDeleteErrorKey(error));
      setLoading(false);
      return;
    }

    close();

    try {
      const list = (await lambdaClient.workspace.list.query()) as WorkspaceListItem[];
      applyWorkspaces(list);
    } catch {
      // The workspace is already gone; a stale list only delays the picker update.
    }

    await switchToPersonal();
    toast.success(String(t('workspace.general.delete.success')));
    setLoading(false);
  };

  return (
    <>
      <Flexbox gap={12} paddingBlock={8} paddingInline={16}>
        <Text>{t('workspace.general.delete.confirm.warning.lead', { name: workspace.name })}</Text>
        <ul style={{ margin: 0, paddingInlineStart: 20 }}>
          {WARNING_ITEM_KEYS.map((key) => (
            <li key={key}>
              <Text>{t(key)}</Text>
            </li>
          ))}
        </ul>
        <Text type={'secondary'}>
          {t('workspace.general.delete.confirm.content', { name: workspace.name })}
        </Text>
        <Input
          autoFocus
          aria-label={namePrompt}
          disabled={loading}
          placeholder={workspace.name}
          value={confirmText}
          onPressEnter={() => void handleConfirm()}
          onChange={(event) => {
            setConfirmText(event.target.value);
            setErrorKey(null);
          }}
        />
        {errorKey && (
          <Text role={'alert'} type={'danger'}>
            {t(errorKey)}
          </Text>
        )}
      </Flexbox>
      <ModalFooter>
        <Button disabled={loading} onClick={close}>
          {t('cancel', { ns: 'common' })}
        </Button>
        <Button
          danger
          disabled={!armed || loading}
          loading={loading}
          onClick={() => void handleConfirm()}
        >
          {t('workspace.general.delete.confirm.ok')}
        </Button>
      </ModalFooter>
    </>
  );
});

DeleteWorkspaceModal.displayName = 'DeleteWorkspaceModal';

export const openDeleteWorkspaceModal = (workspace: WorkspaceListItem): ModalInstance =>
  createModal({
    content: <DeleteWorkspaceModal workspace={workspace} />,
    footer: null,
    styles: { content: { padding: 0 } },
    title: translate('workspace.general.delete.confirm.title', { ns: 'setting' }),
    width: 460,
  });

export default DeleteWorkspaceModal;
