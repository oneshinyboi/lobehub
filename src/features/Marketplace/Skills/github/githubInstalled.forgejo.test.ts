import { describe, expect, it } from 'vitest';

import { githubSkillRepo, githubSkillUrl } from './githubInstalled';

const manifest = { name: 'pdf' } as any;

describe('githubSkillUrl for Forgejo skills', () => {
  it('is null for a market skill tracking a Forgejo upstream', () => {
    const skill = {
      manifest,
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
    expect(githubSkillUrl(skill)).toBeNull();
    expect(githubSkillRepo(skill)).toBeNull();
  });

  it('is null for a user skill whose upstream host is not github.com', () => {
    const skill = {
      manifest,
      source: 'user' as const,
      upstream: {
        host: 'forgejo.veryshiny.net',
        owner: 'o',
        path: '',
        ref: 'HEAD',
        repo: 'r',
      },
    };
    expect(githubSkillUrl(skill)).toBeNull();
  });

  it('is null when the only source of an untracked import is a Forgejo URL', () => {
    expect(
      githubSkillUrl({
        manifest: {
          ...manifest,
          sourceUrl: 'https://forgejo.veryshiny.net/o/r/src/commit/' + 'a'.repeat(40),
        },
        source: 'market',
      }),
    ).toBeNull();
    expect(
      githubSkillUrl({
        manifest: {
          ...manifest,
          sourceUrl: 'https://forgejo.veryshiny.net/o/r/src/branch/main/skills/pdf',
        },
        source: 'user',
      }),
    ).toBeNull();
  });

  it('still recognises GitHub upstreams that name their provider and host explicitly', () => {
    const skill = {
      manifest,
      source: 'market' as const,
      upstream: {
        host: 'github.com',
        owner: 'o',
        path: 'skills/pdf',
        provider: 'github' as const,
        ref: 'main',
        repo: 'r',
      },
    };
    expect(githubSkillUrl(skill)).toBe('https://github.com/o/r/tree/main/skills/pdf');
    expect(githubSkillRepo(skill)).toBe('o/r');
  });
});
