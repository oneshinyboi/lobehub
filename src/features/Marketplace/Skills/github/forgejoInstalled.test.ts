import type { GitHubSkillUpstream } from '@lobechat/types';
import { renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import {
  forgejoSkillRepo,
  forgejoSkillUrl,
  githubSkillRepo,
  githubSkillUrl,
} from './githubInstalled';
import { useInstalledForgejoSkills } from './GithubSkillGroups';

let agentSkills: any[] = [];

vi.mock('@/store/tool', () => ({
  useToolStore: (selector: (s: unknown) => unknown) =>
    selector({ agentSkillListMap: { all: agentSkills } }),
}));

const manifest = { name: 'pdf' } as any;
const host = 'forgejo.veryshiny.net';

const forgejo = {
  description: 'Install PDFs from Forgejo',
  id: 'forgejo-1',
  identifier: 'forgejo-1',
  manifest,
  name: 'PDF Skill',
  source: 'market' as const,
  upstream: {
    host,
    owner: 'o',
    path: 'skills/pdf',
    provider: 'forgejo' as const,
    ref: 'main',
    repo: 'r',
  },
};

const skillWithUpstream = (upstream: Record<string, unknown>) => ({
  manifest,
  source: 'market' as const,
  upstream: upstream as unknown as GitHubSkillUpstream,
});

describe('forgejoSkillUrl / forgejoSkillRepo', () => {
  it('points at the tracked branch folder and labels the row host/owner/repo', () => {
    expect(forgejoSkillUrl(forgejo)).toBe(`https://${host}/o/r/src/branch/main/skills/pdf`);
    expect(forgejoSkillRepo(forgejo)).toBe(`${host}/o/r`);
    expect(githubSkillUrl(forgejo)).toBeNull();
    expect(githubSkillRepo(forgejo)).toBeNull();
  });

  it('points at the commit route when the ref is a 40-hex commit sha', () => {
    const sha = 'a'.repeat(40);
    const pinned = skillWithUpstream({ ...forgejo.upstream, ref: sha });

    expect(forgejoSkillUrl(pinned)).toBe(`https://${host}/o/r/src/commit/${sha}/skills/pdf`);
    expect(forgejoSkillRepo(pinned)).toBe(`${host}/o/r`);
  });

  it('points at the repository itself when the skill is at its root', () => {
    const root = skillWithUpstream({ ...forgejo.upstream, path: '', ref: 'HEAD' });

    expect(forgejoSkillUrl(root)).toBe(`https://${host}/o/r`);
    expect(forgejoSkillRepo(root)).toBe(`${host}/o/r`);
  });

  it('follows HEAD when a root-folder skill has no ref', () => {
    const noRef = skillWithUpstream({ ...forgejo.upstream, ref: '' });

    expect(forgejoSkillUrl(noRef)).toBe(`https://${host}/o/r/src/branch/HEAD/skills/pdf`);
  });

  it('is null for GitHub-tracked skills and untracked skills', () => {
    const github = skillWithUpstream({
      host: 'github.com',
      owner: 'o',
      path: 'skills/pdf',
      provider: 'github',
      ref: 'main',
      repo: 'r',
    });
    expect(forgejoSkillUrl(github)).toBeNull();
    expect(forgejoSkillRepo(github)).toBeNull();

    const legacyGithub = skillWithUpstream({
      owner: 'o',
      path: 'skills/pdf',
      ref: 'main',
      repo: 'r',
    });
    expect(forgejoSkillUrl(legacyGithub)).toBeNull();
    expect(forgejoSkillRepo(legacyGithub)).toBeNull();

    expect(forgejoSkillUrl({ manifest, source: 'market' })).toBeNull();
    expect(forgejoSkillRepo({ manifest, source: 'market' })).toBeNull();
    expect(
      forgejoSkillUrl({
        manifest: {
          ...manifest,
          sourceUrl: `https://${host}/o/r/src/branch/main/skills/pdf`,
        },
        source: 'market',
      }),
    ).toBeNull();
  });

  it('is null for a Forgejo provider without a host', () => {
    const noHost = skillWithUpstream({ ...forgejo.upstream, host: '' });

    expect(forgejoSkillUrl(noHost)).toBeNull();
    expect(forgejoSkillRepo(noHost)).toBeNull();
  });
});

describe('useInstalledForgejoSkills', () => {
  beforeEach(() => {
    agentSkills = [];
  });

  it('returns installed Forgejo skills with their addresses and leaves out GitHub and plain skills', () => {
    const github = {
      ...forgejo,
      id: 'github-1',
      identifier: 'github-1',
      name: 'GitHub Skill',
      upstream: { owner: 'o', path: 'skills/foo', ref: 'main', repo: 'r' },
    };
    const plain = {
      description: 'Plain',
      id: 'plain',
      identifier: 'plain',
      manifest,
      name: 'Plain Skill',
      source: 'market' as const,
    };
    agentSkills = [forgejo, github, plain];

    const { result } = renderHook(() => useInstalledForgejoSkills());

    expect(result.current).toEqual([
      { skill: forgejo, url: `https://${host}/o/r/src/branch/main/skills/pdf` },
    ]);
  });

  it('filters on name, description and url', () => {
    agentSkills = [forgejo];

    const { result, rerender } = renderHook(
      ({ query }: { query: string }) => useInstalledForgejoSkills(query),
      { initialProps: { query: '' } },
    );
    expect(result.current).toHaveLength(1);

    for (const query of ['pdf skill', 'install pdfs', `${host}/o/r`, '  BRANCH/MAIN  ']) {
      rerender({ query });
      expect(result.current).toHaveLength(1);
    }

    rerender({ query: 'something else' });
    expect(result.current).toEqual([]);
  });
});
