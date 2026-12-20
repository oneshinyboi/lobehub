import { renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useInstalledSkills } from './useInstalledSkills';

const useFetchAgentSkills = vi.fn();
let agentSkills: any[] = [];

vi.mock('@/store/tool', () => ({
  useToolStore: (selector: (s: unknown) => unknown) =>
    selector({
      agentSkillListMap: { all: agentSkills },
      useFetchAgentSkills,
    }),
}));

const manifest = { name: 'skill' } as any;

const plain = {
  description: 'A store skill',
  id: 'plain',
  identifier: 'plain',
  manifest,
  name: 'Plain Store Skill',
  source: 'market' as const,
};

const fromUpstream = {
  description: 'Installed from GitHub',
  id: 'upstream',
  identifier: 'upstream',
  manifest,
  name: 'Tracked GitHub Skill',
  source: 'market' as const,
  upstream: { owner: 'o', path: 'skills/pdf', ref: 'main', repo: 'r' },
};

const fromSourceUrl = {
  ...plain,
  description: 'Imported from GitHub before tracking',
  id: 'source-url',
  identifier: 'source-url',
  manifest: { ...manifest, sourceUrl: 'https://github.com/o/r/tree/dev/a' },
  name: 'Legacy GitHub Skill',
};

const fromForgejo = {
  description: 'Installed from Forgejo',
  id: 'forgejo',
  identifier: 'forgejo',
  manifest,
  name: 'Tracked Forgejo Skill',
  source: 'market' as const,
  upstream: {
    host: 'forgejo.veryshiny.net',
    owner: 'o',
    path: 'skills/pdf',
    provider: 'forgejo' as const,
    ref: 'main',
    repo: 'r',
  },
};

describe('useInstalledSkills', () => {
  beforeEach(() => {
    agentSkills = [];
    useFetchAgentSkills.mockReset();
  });

  it('leaves out market skills that track a GitHub upstream', () => {
    agentSkills = [plain, fromUpstream];
    const { result } = renderHook(() => useInstalledSkills());

    expect(result.current).toEqual([
      { description: plain.description, identifier: plain.identifier, name: plain.name },
    ]);
    expect(useFetchAgentSkills).toHaveBeenCalledWith(true);
  });

  it('leaves out market skills with a GitHub sourceUrl', () => {
    agentSkills = [fromSourceUrl];
    const { result } = renderHook(() => useInstalledSkills());

    expect(result.current).toEqual([]);
  });

  it('leaves out market skills that track a Forgejo upstream', () => {
    agentSkills = [plain, fromForgejo];
    const { result } = renderHook(() => useInstalledSkills());

    expect(result.current).toEqual([
      { description: plain.description, identifier: plain.identifier, name: plain.name },
    ]);
  });

  it('keeps market skills with no GitHub address', () => {
    agentSkills = [plain];
    const { result } = renderHook(() => useInstalledSkills());

    expect(result.current).toEqual([
      { description: plain.description, identifier: plain.identifier, name: plain.name },
    ]);
  });
});
