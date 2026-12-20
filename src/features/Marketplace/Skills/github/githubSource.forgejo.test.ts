import { describe, expect, it } from 'vitest';

import { isGithubSourceUrl, parseGithubSource } from './githubSource';

const host = 'forgejo.veryshiny.net';

describe('parseGithubSource Forgejo URLs', () => {
  it('reads a bare Forgejo repository URL as the whole repository', () => {
    expect(parseGithubSource(`https://${host}/oneshinyboi/agent-loop-kit`)).toEqual({
      owner: 'oneshinyboi',
      repo: 'agent-loop-kit',
      url: `https://${host}/oneshinyboi/agent-loop-kit`,
    });
    expect(isGithubSourceUrl(`https://${host}/oneshinyboi/agent-loop-kit`)).toBe(false);
  });

  it('normalizes the host, strips .git and keeps the canonical https URL', () => {
    expect(
      parseGithubSource(`https://Forgejo.Veryshiny.Net/oneshinyboi/agent-loop-kit.git`)?.url,
    ).toBe(`https://${host}/oneshinyboi/agent-loop-kit`);
  });

  it('keeps the ref and folder of a branch URL', () => {
    expect(
      parseGithubSource(`https://${host}/oneshinyboi/agent-loop-kit/src/branch/main/skills/foo`),
    ).toMatchObject({
      owner: 'oneshinyboi',
      path: 'skills/foo',
      ref: 'main',
      repo: 'agent-loop-kit',
      url: `https://${host}/oneshinyboi/agent-loop-kit/src/branch/main/skills/foo`,
    });
  });

  it('keeps the tag route and folder of a tag URL', () => {
    expect(parseGithubSource(`https://${host}/o/r/src/tag/v1.0.0/skills/foo`)).toMatchObject({
      owner: 'o',
      path: 'skills/foo',
      ref: 'v1.0.0',
      repo: 'r',
      url: `https://${host}/o/r/src/tag/v1.0.0/skills/foo`,
    });
  });

  it('keeps the commit route and folder of a commit URL', () => {
    const sha = 'a'.repeat(40);
    expect(parseGithubSource(`https://${host}/o/r/src/commit/${sha}/skills/foo`)).toMatchObject({
      owner: 'o',
      path: 'skills/foo',
      ref: sha,
      repo: 'r',
      url: `https://${host}/o/r/src/commit/${sha}/skills/foo`,
    });
  });

  it('turns a SKILL.md path into its folder and follows HEAD as the default branch', () => {
    expect(
      parseGithubSource(`https://${host}/o/r/src/branch/HEAD/skills/foo/SKILL.md`),
    ).toMatchObject({
      path: 'skills/foo',
      ref: undefined,
      url: `https://${host}/o/r/src/branch/HEAD/skills/foo`,
    });
  });

  it('reads a Forgejo URL out of an `npx skills add` command', () => {
    expect(
      parseGithubSource(`npx skills add https://${host}/o/r/src/branch/dev/skills/x --skill x`)
        ?.url,
    ).toBe(`https://${host}/o/r/src/branch/dev/skills/x`);
  });

  it('rejects http hosts, incomplete addresses and unknown Forgejo routes', () => {
    expect(parseGithubSource(`http://${host}/o/r`)).toBeNull();
    expect(parseGithubSource(`https://${host}/o`)).toBeNull();
    expect(parseGithubSource(`https://${host}/o/r/issues/1`)).toBeNull();
    expect(parseGithubSource(`https://${host}/o/r/src/branch`)).toBeNull();
    expect(parseGithubSource(`https://${host}/o/r/src/pull/main/x`)).toBeNull();
    expect(parseGithubSource(`https://${host}`)).toBeNull();
  });

  it('reports GitHub URLs as GitHub sources', () => {
    expect(isGithubSourceUrl('https://github.com/o/r')).toBe(true);
    expect(isGithubSourceUrl('not a url')).toBe(false);
  });
});
