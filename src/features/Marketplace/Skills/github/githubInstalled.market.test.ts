import { describe, expect, it } from 'vitest';

import { githubSkillRepo, githubSkillUrl } from './githubInstalled';

const manifest = { name: 'pdf' } as any;

describe('githubSkillUrl for market skills', () => {
  it('recognises a market skill that tracks a GitHub upstream', () => {
    const skill = {
      manifest,
      source: 'market' as const,
      upstream: { owner: 'o', path: 'skills/pdf', ref: 'main', repo: 'r' },
    };
    expect(githubSkillUrl(skill)).toBe('https://github.com/o/r/tree/main/skills/pdf');
    expect(githubSkillRepo(skill)).toBe('o/r');
  });

  it('recognises a market skill from its GitHub sourceUrl', () => {
    expect(
      githubSkillUrl({
        manifest: { ...manifest, sourceUrl: 'https://github.com/o/r/tree/dev/a' },
        source: 'market',
      }),
    ).toBe('https://github.com/o/r/tree/dev/a');
  });

  it('is null for a plain market skill with no GitHub address', () => {
    expect(githubSkillUrl({ manifest, source: 'market' })).toBeNull();
    expect(
      githubSkillUrl({
        manifest: { ...manifest, sourceUrl: 'https://example.com/skill.zip' },
        source: 'market',
      }),
    ).toBeNull();
  });
});
