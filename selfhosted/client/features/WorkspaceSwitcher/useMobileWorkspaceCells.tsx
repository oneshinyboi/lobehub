'use client';

import { CircleUserRound, Plus } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import { type CellProps } from '@/components/Cell';
import WorkspaceAvatar from '@/components/WorkspaceAvatar';

import { useSwitchWorkspace } from '../../hooks/useSwitchWorkspace';
import { useWorkspaces } from '../../hooks/useWorkspaces';
import { openCreateWorkspaceModal } from './CreateWorkspaceModal';

const PERSONAL_KEY = '__personal__';
const CREATE_KEY = '__create__';

/**
 * Workspace switcher cells for the mobile Me page, returned through the
 * `useBusinessMeCells` business seam. Mirrors the desktop switcher's rows in
 * the Me page's Cell format: Personal, one cell per workspace (avatar + name),
 * Create workspace, then a trailing divider (the Settings group above already
 * ends with one).
 *
 * Switching goes through `useSwitchWorkspace()` (explicit: persists and
 * navigates), never the silent URL-sync variant. A caller with zero workspaces
 * still gets Personal and Create workspace — no workspace rows and no dead end.
 */
const useMobileWorkspaceCells = (): CellProps[] => {
  const { t } = useTranslation('common');
  const workspaces = useWorkspaces();
  const { switchToPersonal, switchWorkspace } = useSwitchWorkspace();

  const personalCell: CellProps = {
    icon: CircleUserRound,
    key: PERSONAL_KEY,
    label: t('workspace.scope.personal', { defaultValue: 'Personal' }),
    onClick: () => {
      void switchToPersonal();
    },
  };

  const workspaceCells: CellProps[] = workspaces.map((workspace) => ({
    icon: <WorkspaceAvatar avatar={workspace.avatar} name={workspace.name} size={24} />,
    key: workspace.id,
    label: workspace.name,
    onClick: () => {
      void switchWorkspace(workspace.id);
    },
  }));

  const createCell: CellProps = {
    icon: Plus,
    key: CREATE_KEY,
    label: t('workspace.create.entry', { defaultValue: 'Create workspace' }),
    onClick: () => {
      openCreateWorkspaceModal();
    },
  };

  return [personalCell, ...workspaceCells, createCell, { type: 'divider' }];
};

export default useMobileWorkspaceCells;
