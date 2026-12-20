import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { useSkillsNav } from '../useSkillsNav';
import { type ForgejoSkillItem, InstalledForgejoSkills } from './ForgejoSkillGroups';

const mocks = vi.hoisted(() => ({
  applyGitHubUpdate: vi.fn(),
  checkGitHubUpdates: vi.fn(),
  deleteAgentSkill: vi.fn(),
  refreshAgentSkills: vi.fn(),
}));

vi.mock('@/services/skill', () => ({
  agentSkillService: {
    applyGitHubUpdate: mocks.applyGitHubUpdate,
    checkGitHubUpdates: mocks.checkGitHubUpdates,
  },
}));

vi.mock('@/store/tool', () => ({
  useToolStore: (selector: (s: unknown) => unknown) =>
    selector({
      deleteAgentSkill: mocks.deleteAgentSkill,
      refreshAgentSkills: mocks.refreshAgentSkills,
    }),
}));

vi.mock('@lobehub/ui', async (importOriginal) => {
  const actual = (await importOriginal()) as Record<string, unknown>;
  return {
    ...actual,
    // Menu items surface as plain buttons so row actions are reachable in jsdom.
    Button: ({ children, onClick }: { children?: ReactNode; onClick?: () => void }) => (
      <button type={'button'} onClick={onClick}>
        {children}
      </button>
    ),
    DropdownMenu: ({
      children,
      items = [],
    }: {
      children?: ReactNode;
      items?: { key?: string; label?: ReactNode; onClick?: () => void }[];
    }) => (
      <span>
        {children}
        {items.map((item) => (
          <button key={item.key} type={'button'} onClick={item.onClick}>
            {item.label}
          </button>
        ))}
      </span>
    ),
  };
});

const host = 'forgejo.veryshiny.net';
const branchUrl = `https://${host}/o/r/src/branch/main/skills/pdf`;
const manifest = {
  name: 'pdf',
  sourceUrl: `https://${host}/o/r/src/commit/${'b'.repeat(40)}/skills/pdf`,
} as any;

const skill = (overrides: Record<string, unknown> = {}) =>
  ({
    description: 'Install PDFs',
    id: 'forgejo-1',
    identifier: 'forgejo-1',
    manifest,
    name: 'PDF Skill',
    source: 'market',
    upstream: {
      host,
      owner: 'o',
      path: 'skills/pdf',
      provider: 'forgejo',
      ref: 'main',
      repo: 'r',
    },
    ...overrides,
  }) as any;

const item = (overrides: Record<string, unknown> = {}): ForgejoSkillItem => ({
  skill: skill(overrides),
  url: branchUrl,
});

const NavProbe = () => {
  const { githubUrl } = useSkillsNav();
  return <div data-testid={'github-url'}>{githubUrl ?? ''}</div>;
};

const renderGroup = (items: ForgejoSkillItem[]) => {
  const queryClient = new QueryClient({
    defaultOptions: { mutations: { retry: false }, queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={['/marketplace/skill']}>
        <InstalledForgejoSkills items={items} />
        <NavProbe />
      </MemoryRouter>
    </QueryClientProvider>,
  );
};

beforeEach(() => {
  vi.clearAllMocks();
  mocks.checkGitHubUpdates.mockResolvedValue({});
  mocks.applyGitHubUpdate.mockResolvedValue(undefined);
  mocks.deleteAgentSkill.mockResolvedValue(undefined);
  mocks.refreshAgentSkills.mockResolvedValue(undefined);
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('InstalledForgejoSkills', () => {
  it('renders the skill name, the host/owner/repo · description subtitle, Open on Forgejo and Uninstall', async () => {
    renderGroup([item()]);

    expect(screen.getByText('PDF Skill')).toBeTruthy();
    expect(screen.getByText(`${host}/o/r · Install PDFs`)).toBeTruthy();
    expect(screen.queryByText(/github\.com/)).toBeNull();
    expect(
      screen.getByRole('button', { name: 'market.skills.forgejo.openOnForgejo' }),
    ).toBeTruthy();
    expect(screen.getByRole('button', { name: 'market.skills.uninstall' })).toBeTruthy();

    await waitFor(() => expect(mocks.checkGitHubUpdates).toHaveBeenCalledTimes(1));
    expect(screen.queryByRole('button', { name: 'market.skills.github.updateOne' })).toBeNull();
  });

  it('shows Update on an update check and applies it through the GitHub update path', async () => {
    const check = {
      commit: 'c'.repeat(40),
      localChanges: false,
      revision: 'rev-1',
      status: 'update' as const,
    };
    mocks.checkGitHubUpdates.mockResolvedValue({ 'forgejo-1': check });
    renderGroup([item()]);

    const update = await screen.findByRole('button', { name: 'market.skills.github.updateOne' });
    fireEvent.click(update);

    await waitFor(() =>
      expect(mocks.applyGitHubUpdate).toHaveBeenCalledWith({
        commit: check.commit,
        id: 'forgejo-1',
        overwriteLocal: false,
        revision: check.revision,
      }),
    );
  });

  it('opens manifest.sourceUrl in a new tab from Open on Forgejo, and the repository URL without one', async () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null);

    renderGroup([item()]);
    fireEvent.click(screen.getByRole('button', { name: 'market.skills.forgejo.openOnForgejo' }));
    expect(open).toHaveBeenCalledWith(manifest.sourceUrl, '_blank', 'noopener,noreferrer');

    cleanup();
    open.mockClear();
    renderGroup([
      item({
        id: 'forgejo-2',
        identifier: 'forgejo-2',
        manifest: { name: 'pdf' },
        name: 'Root Skill',
      }),
    ]);
    fireEvent.click(screen.getByRole('button', { name: 'market.skills.forgejo.openOnForgejo' }));
    expect(open).toHaveBeenCalledWith(`https://${host}/o/r`, '_blank', 'noopener,noreferrer');
  });

  it('opens the import view on the Forgejo url when the row is clicked', async () => {
    renderGroup([item()]);

    fireEvent.click(screen.getByText('PDF Skill'));

    await waitFor(() => expect(screen.getByTestId('github-url').textContent).toBe(branchUrl));
  });
});
