'use client';

import { WORKSPACE_SLUG_MAX, WORKSPACE_SLUG_MIN } from '@lobechat/const';
import { ICON_SIZE } from '@lobechat/const/iconSize';
import {
  Button,
  confirmModal,
  copyToClipboard,
  cssVar,
  Divider,
  Flexbox,
  Icon,
  Input,
  Tag,
  Text,
  toast,
} from '@lobehub/ui';
import { CircleAlert, CircleCheck, Copy, LoaderCircle } from 'lucide-react';
import { memo, useCallback, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

import { useWorkspaceAwareNavigate } from '@/features/Workspace/useWorkspaceAwareNavigate';
import WorkspaceAdminOnly from '@/features/WorkspaceSetting/AdminOnly';
import { lambdaClient } from '@/libs/trpc/client';

import { useActiveWorkspace } from '../../hooks/useActiveWorkspace';
import { useIsWorkspaceOwner } from '../../hooks/useIsWorkspaceOwner';
import { useWorkspaceStore, type WorkspaceListItem } from '../../store/workspace';
import { isValidWorkspaceSlug, normalizeSlugInput } from '../WorkspaceSwitcher/slug';
import { openDeleteWorkspaceModal } from './DeleteWorkspaceModal';

/** Long enough to keep typing from firing a request per keystroke. */
const AVAILABILITY_DEBOUNCE_MS = 350;

/** Same bound the server's zod schema enforces on `workspace.update`. */
const WORKSPACE_NAME_MAX = 255;

/** Server refusal raised when another workspace already owns the slug. */
const TAKEN_SLUG_MESSAGE = 'Workspace slug is already taken';

type Availability = 'available' | 'checking' | 'current' | 'error' | 'idle' | 'taken';

type CheckResult = {
  slug: string;
  status: 'available' | 'error' | 'taken';
};

type SlugErrorKey =
  | 'workspace.general.url.invalidConsecutive'
  | 'workspace.general.url.invalidLength'
  | 'workspace.general.url.invalidPattern';

const capitalize = (value: string) => value.charAt(0).toUpperCase() + value.slice(1);

/**
 * Which upstream hint explains why `slug` cannot be saved. The order mirrors
 * the server schema: length bounds first, then the character/shape rules.
 */
const getSlugErrorKey = (slug: string): null | SlugErrorKey => {
  if (slug.length < WORKSPACE_SLUG_MIN || slug.length > WORKSPACE_SLUG_MAX)
    return 'workspace.general.url.invalidLength';
  if (slug.includes('--')) return 'workspace.general.url.invalidConsecutive';
  if (!isValidWorkspaceSlug(slug)) return 'workspace.general.url.invalidPattern';
  return null;
};

interface SlugStatusProps {
  availability: Availability;
  errorKey: null | SlugErrorKey;
  slugChanged: boolean;
}

const SlugStatus = memo<SlugStatusProps>(({ availability, errorKey, slugChanged }) => {
  const { t } = useTranslation('setting');

  if (errorKey) {
    return (
      <Flexbox horizontal align={'center'} gap={4}>
        <Icon icon={CircleAlert} size={ICON_SIZE.xs} style={{ color: cssVar.colorWarning }} />
        <Text fontSize={12} style={{ color: cssVar.colorWarning }}>
          {t(errorKey)}
        </Text>
      </Flexbox>
    );
  }

  if (!slugChanged) return null;

  if (availability === 'checking') {
    return (
      <Flexbox horizontal align={'center'} gap={4}>
        <Icon spin icon={LoaderCircle} size={ICON_SIZE.xs} />
        <Text fontSize={12} type={'secondary'}>
          {t('workspace.create.slugChecking', { defaultValue: 'Checking availability…' })}
        </Text>
      </Flexbox>
    );
  }

  if (availability === 'taken') {
    return (
      <Flexbox horizontal align={'center'} gap={4}>
        <Icon icon={CircleAlert} size={ICON_SIZE.xs} style={{ color: cssVar.colorError }} />
        <Text fontSize={12} style={{ color: cssVar.colorError }}>
          {t('workspace.general.url.taken')}
        </Text>
      </Flexbox>
    );
  }

  if (availability === 'error') {
    return (
      <Text fontSize={12} style={{ color: cssVar.colorWarning }}>
        {t('workspace.create.slugCheckFailed', {
          defaultValue: 'Could not check availability. Keep typing to retry.',
        })}
      </Text>
    );
  }

  if (availability === 'available') {
    return (
      <Flexbox horizontal align={'center'} gap={4}>
        <Icon icon={CircleCheck} size={ICON_SIZE.xs} style={{ color: cssVar.colorSuccess }} />
        <Text fontSize={12} style={{ color: cssVar.colorSuccess }}>
          {t('workspace.create.slugAvailable', { defaultValue: 'This URL is available.' })}
        </Text>
      </Flexbox>
    );
  }

  return null;
});

SlugStatus.displayName = 'WorkspaceGeneralSlugStatus';

/**
 * Workspace Settings → General. Admin-only at the route via
 * `WorkspaceAdminOnly` and again on the server (`wsAdminProcedure`).
 *
 * The editable surface is the workspace name and its URL slug, validated and
 * availability-checked with the same helpers the create modal uses. A slug
 * change is confirmed before saving because existing links stop working; a
 * successful rename redirects to the new URL so the current route stays valid.
 * Role and workspace ID are read-only rows.
 */
const WorkspaceGeneralContent = memo(() => {
  const { t } = useTranslation('setting');
  const navigate = useWorkspaceAwareNavigate();
  const workspace = useActiveWorkspace();
  const isWorkspaceOwner = useIsWorkspaceOwner();
  const applyWorkspaces = useWorkspaceStore((state) => state.applyWorkspaces);

  const [name, setName] = useState(workspace?.name ?? '');
  const [slug, setSlug] = useState(workspace?.slug ?? '');
  const [checkResult, setCheckResult] = useState<CheckResult | null>(null);
  const [saving, setSaving] = useState(false);
  const initializedWorkspaceId = useRef<null | string>(null);

  // Fill the form when the active workspace first resolves (or changes). Later
  // list refreshes while the same workspace is active must not overwrite an
  // unsaved edit.
  useEffect(() => {
    if (!workspace || initializedWorkspaceId.current === workspace.id) return;
    initializedWorkspaceId.current = workspace.id;
    setName(workspace.name);
    setSlug(workspace.slug);
  }, [workspace]);

  const trimmedName = name.trim();
  const currentSlug = workspace?.slug ?? '';
  const slugChanged = workspace !== null && slug !== currentSlug;
  const errorKey = workspace ? getSlugErrorKey(slug) : null;
  const slugReady = workspace !== null && !errorKey;

  // `checking` is derived, so editing the slug starts a fresh check without an
  // effect writing state during render. The current slug is owned by this
  // workspace already: never ask the server (it would report it as taken).
  const availability: Availability = !slugReady
    ? 'idle'
    : !slugChanged
      ? 'current'
      : checkResult?.slug === slug
        ? checkResult.status
        : 'checking';

  useEffect(() => {
    if (!workspace || !slugChanged || !slugReady) return;

    let cancelled = false;
    const timer = setTimeout(async () => {
      try {
        const { available } = await lambdaClient.workspace.checkSlugAvailable.query({ slug });
        if (!cancelled) setCheckResult({ slug, status: available ? 'available' : 'taken' });
      } catch {
        if (!cancelled) setCheckResult({ slug, status: 'error' });
      }
    }, AVAILABILITY_DEBOUNCE_MS);

    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [slug, slugChanged, slugReady, workspace]);

  const nameChanged = workspace !== null && trimmedName !== workspace.name;
  const nameValid = trimmedName.length > 0 && trimmedName.length <= WORKSPACE_NAME_MAX;
  const canSave =
    workspace !== null &&
    !saving &&
    (nameChanged || slugChanged) &&
    nameValid &&
    slugReady &&
    (!slugChanged || availability === 'available');

  const runUpdate = useCallback(async () => {
    if (!workspace) return;

    // Only changed fields are sent; an untouched name or slug never reaches the
    // server (and a re-sent slug would fail the server's taken-slug check).
    const updates: { name?: string; slug?: string } = {};
    if (trimmedName !== workspace.name) updates.name = trimmedName;
    if (slug !== workspace.slug) updates.slug = slug;
    if (Object.keys(updates).length === 0) return;

    setSaving(true);
    try {
      await lambdaClient.workspace.update.mutate(updates);

      try {
        const list = (await lambdaClient.workspace.list.query()) as WorkspaceListItem[];
        applyWorkspaces(list);
        const updated = list.find((item) => item.id === workspace.id);
        if (updated) {
          setName(updated.name);
          setSlug(updated.slug);
        }
      } catch {
        // The save already succeeded; a stale list only delays the picker until
        // its next fetch.
        setName(trimmedName);
      }

      toast.success(String(t('workspace.general.updateSuccess')));

      if (updates.slug) {
        navigate(`/${updates.slug}/settings/general`, { escape: true });
      }
    } catch (error) {
      const message = error instanceof Error ? error.message : '';
      if (message.includes(TAKEN_SLUG_MESSAGE)) setCheckResult({ slug, status: 'taken' });
      toast.error(String(t('workspace.general.updateFailed')));
    } finally {
      setSaving(false);
    }
  }, [applyWorkspaces, navigate, slug, t, trimmedName, workspace]);

  const handleSave = useCallback(() => {
    if (!canSave || !workspace) return;

    if (!slugChanged) {
      void runUpdate();
      return;
    }

    confirmModal({
      cancelText: t('cancel', { ns: 'common' }),
      content: String(t('workspace.general.url.confirm.content', { old: workspace.slug })),
      okText: String(t('workspace.general.url.confirm.ok')),
      onOk: () => runUpdate(),
      title: String(t('workspace.general.url.confirm.title', { next: slug })),
    });
  }, [canSave, runUpdate, slug, slugChanged, t, workspace]);

  const handleCopyId = useCallback(async () => {
    if (!workspace) return;

    try {
      await copyToClipboard(workspace.id);
      toast.success(String(t('workspace.general.id.copied')));
    } catch {
      // Clipboard access can be unavailable; the ID stays visible to select.
    }
  }, [t, workspace]);

  const handleOpenDelete = useCallback(() => {
    if (!workspace) return;

    openDeleteWorkspaceModal(workspace);
  }, [workspace]);

  if (!workspace) return null;

  const role = workspace.role;
  const roleText = role
    ? String(t(`workspace.member.roles.${role}`, { defaultValue: capitalize(role) }))
    : '—';

  return (
    <Flexbox gap={24}>
      <Flexbox gap={4}>
        <Text strong fontSize={24}>
          {t('workspace.general.title')}
        </Text>
        <Text type={'secondary'}>{t('workspace.general.subtitle')}</Text>
      </Flexbox>

      <Flexbox gap={20}>
        <Flexbox gap={6}>
          <Text weight={500}>{t('workspace.general.name.title')}</Text>
          <Text fontSize={12} type={'secondary'}>
            {t('workspace.general.name.description')}
          </Text>
          <Input
            aria-label={String(t('workspace.general.name.title'))}
            maxLength={WORKSPACE_NAME_MAX}
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
          <Text fontSize={12} type={'secondary'}>
            {t('workspace.general.name.hint', { max: WORKSPACE_NAME_MAX })}
          </Text>
        </Flexbox>

        <Flexbox gap={6}>
          <Text weight={500}>{t('workspace.general.url.title')}</Text>
          <Text fontSize={12} type={'secondary'}>
            {t('workspace.general.url.description')}
          </Text>
          <Input
            aria-label={String(t('workspace.general.url.title'))}
            prefix={'/'}
            value={slug}
            onChange={(event) => setSlug(normalizeSlugInput(event.target.value))}
          />
          <SlugStatus availability={availability} errorKey={errorKey} slugChanged={slugChanged} />
          {slugChanged && (
            <Text fontSize={12} style={{ color: cssVar.colorWarning }}>
              {t('workspace.general.url.renameWarning')}
            </Text>
          )}
          <Text fontSize={12} type={'secondary'}>
            {t('workspace.general.url.hint', { max: WORKSPACE_SLUG_MAX })}
          </Text>
        </Flexbox>
      </Flexbox>

      <Flexbox horizontal justify={'flex-end'}>
        <Button disabled={!canSave} loading={saving} type={'primary'} onClick={handleSave}>
          {t('workspace.general.save')}
        </Button>
      </Flexbox>

      <Divider />

      <Flexbox gap={16}>
        <Flexbox horizontal align={'center'} gap={8}>
          <Text type={'secondary'}>{t('workspace.general.role.label')}</Text>
          <Tag>{roleText}</Tag>
        </Flexbox>

        <Flexbox gap={4}>
          <Text weight={500}>{t('workspace.general.id.title')}</Text>
          <Text fontSize={12} type={'secondary'}>
            {t('workspace.general.id.description')}
          </Text>
          <Flexbox horizontal align={'center'} gap={8}>
            <Text code>{workspace.id}</Text>
            <Button
              icon={<Copy size={ICON_SIZE.sm} />}
              size={'small'}
              onClick={() => void handleCopyId()}
            >
              {t('copy', { ns: 'common' })}
            </Button>
          </Flexbox>
          <Text fontSize={12} type={'secondary'}>
            {t('workspace.general.id.hint')}
          </Text>
        </Flexbox>
      </Flexbox>

      {isWorkspaceOwner && (
        <>
          <Divider />
          <Flexbox gap={12}>
            <Text weight={500}>{t('workspace.general.delete.title')}</Text>
            <Text fontSize={12} type={'secondary'}>
              {t('workspace.general.delete.description')}
            </Text>
            <Flexbox horizontal>
              <Button danger onClick={handleOpenDelete}>
                {t('workspace.general.delete.cta')}
              </Button>
            </Flexbox>
          </Flexbox>
        </>
      )}
    </Flexbox>
  );
});

WorkspaceGeneralContent.displayName = 'WorkspaceGeneralContent';

const WorkspaceGeneral = memo(() => (
  <WorkspaceAdminOnly>
    <WorkspaceGeneralContent />
  </WorkspaceAdminOnly>
));

WorkspaceGeneral.displayName = 'WorkspaceGeneral';

export default WorkspaceGeneral;
