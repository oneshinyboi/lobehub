/**
 * @vitest-environment happy-dom
 */
import { act, renderHook } from '@testing-library/react';
import { CircleUserRound, Plus } from 'lucide-react';
import type { ReactElement } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import useBusinessMeCells from '@/business/client/features/User/useBusinessMeCells';
import WorkspaceAvatar from '@/components/WorkspaceAvatar';

import type { WorkspaceListItem } from '../../store/workspace';

const mocks = vi.hoisted(() => ({
  openCreate: vi.fn(),
  switchToPersonal: vi.fn(),
  switchWorkspace: vi.fn(),
  workspaces: [] as WorkspaceListItem[],
}));

vi.mock('../../hooks/useWorkspaces', () => ({ useWorkspaces: () => mocks.workspaces }));

vi.mock('../../hooks/useSwitchWorkspace', () => ({
  useSwitchWorkspace: () => ({
    switchToPersonal: mocks.switchToPersonal,
    switchWorkspace: mocks.switchWorkspace,
  }),
}));

vi.mock('./CreateWorkspaceModal', () => ({
  openCreateWorkspaceModal: mocks.openCreate,
}));

const workspace = (overrides: Partial<WorkspaceListItem>): WorkspaceListItem =>
  ({
    avatar: null,
    id: 'ws-1',
    name: 'Acme',
    role: 'owner',
    slug: 'acme',
    ...overrides,
  }) as WorkspaceListItem;

const labelsOf = (cells: ReturnType<typeof useBusinessMeCells>): string[] =>
  cells.map((cell) => (cell.type === 'divider' ? 'divider' : String(cell.label)));

beforeEach(() => {
  vi.clearAllMocks();
  mocks.workspaces = [];
});

describe('useMobileWorkspaceCells via useBusinessMeCells', () => {
  it('gives Personal, Create workspace and a trailing divider with zero workspaces', () => {
    const { result } = renderHook(() => useBusinessMeCells());

    const cells = result.current;
    expect(cells).toHaveLength(3);
    expect(labelsOf(cells)).toEqual(['Personal', 'Create workspace', 'divider']);
    expect(cells[2]).toEqual({ type: 'divider' });

    expect(cells[0].icon).toBe(CircleUserRound);
    expect(cells[1].icon).toBe(Plus);

    // Distinct stable keys so the Me page list never collides.
    expect(cells[0].key).toBeTruthy();
    expect(cells[1].key).toBeTruthy();
    expect(cells[0].key).not.toBe(cells[1].key);

    // Clicking Create opens the create modal with no arguments.
    act(() => {
      cells[1].onClick?.();
    });
    expect(mocks.openCreate).toHaveBeenCalledTimes(1);
    expect(mocks.openCreate).toHaveBeenCalledWith();
    expect(mocks.switchWorkspace).not.toHaveBeenCalled();

    // Clicking Personal goes through the explicit switch.
    act(() => {
      cells[0].onClick?.();
    });
    expect(mocks.switchToPersonal).toHaveBeenCalledTimes(1);
    expect(mocks.switchWorkspace).not.toHaveBeenCalled();
  });

  it('shows one cell per workspace in list order with avatar, name and stable key', () => {
    mocks.workspaces = [
      workspace({
        avatar: 'https://cdn.example.com/acme.png',
        id: 'ws-1',
        name: 'Acme',
        slug: 'acme',
      }),
      workspace({ avatar: null, id: 'ws-2', name: 'Design', slug: 'design' }),
    ];

    const { result } = renderHook(() => useBusinessMeCells());
    const cells = result.current;

    expect(cells).toHaveLength(5);
    expect(labelsOf(cells)).toEqual(['Personal', 'Acme', 'Design', 'Create workspace', 'divider']);
    expect(cells[4]).toEqual({ type: 'divider' });

    // Workspace rows carry the workspace id as a stable key, distinct from
    // the Personal and Create entries.
    expect(cells[1].key).toBe('ws-1');
    expect(cells[2].key).toBe('ws-2');
    expect(new Set(cells.slice(0, 4).map((cell) => cell.key)).size).toBe(4);

    const acmeAvatar = cells[1].icon as ReactElement<{ avatar?: string; name?: string }>;
    expect(acmeAvatar.type).toBe(WorkspaceAvatar);
    expect(acmeAvatar.props).toMatchObject({
      avatar: 'https://cdn.example.com/acme.png',
      name: 'Acme',
    });

    const designAvatar = cells[2].icon as ReactElement<{ avatar?: string; name?: string }>;
    expect(designAvatar.type).toBe(WorkspaceAvatar);
    expect(designAvatar.props.name).toBe('Design');

    // Each workspace cell switches into its own workspace explicitly.
    act(() => {
      cells[1].onClick?.();
    });
    expect(mocks.switchWorkspace).toHaveBeenLastCalledWith('ws-1');

    act(() => {
      cells[2].onClick?.();
    });
    expect(mocks.switchWorkspace).toHaveBeenLastCalledWith('ws-2');
    expect(mocks.switchWorkspace).toHaveBeenCalledTimes(2);
    expect(mocks.switchToPersonal).not.toHaveBeenCalled();
  });

  it('keeps hook order stable as the workspace list changes', () => {
    const { result, rerender } = renderHook(() => useBusinessMeCells());
    expect(labelsOf(result.current)).toEqual(['Personal', 'Create workspace', 'divider']);

    mocks.workspaces = [
      workspace({ id: 'ws-1', name: 'Acme' }),
      workspace({ id: 'ws-2', name: 'Design', slug: 'design' }),
    ];
    rerender();
    expect(labelsOf(result.current)).toEqual([
      'Personal',
      'Acme',
      'Design',
      'Create workspace',
      'divider',
    ]);

    mocks.workspaces = [];
    rerender();
    expect(labelsOf(result.current)).toEqual(['Personal', 'Create workspace', 'divider']);
  });
});
