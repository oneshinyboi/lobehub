import type { GitHubSkillUpstream, SkillListItem } from '@lobechat/types';

import { isGithubSourceUrl, parseGithubSource } from './githubSource';

type InstalledSkill = Pick<SkillListItem, 'manifest' | 'source' | 'upstream'>;

const isGithubUpstream = (upstream: GitHubSkillUpstream) =>
  (upstream.provider ?? 'github') === 'github' &&
  (!upstream.host || upstream.host.toLowerCase() === 'github.com');

/** The `https://github.com/…` folder a skill installed from GitHub tracks, or `null`. */
export const githubSkillUrl = (skill: InstalledSkill): string | null => {
  if (skill.source !== 'user' && skill.source !== 'market') return null;
  const upstream: GitHubSkillUpstream | null | undefined = skill.upstream;
  if (upstream) {
    if (!isGithubUpstream(upstream)) return null;
    const base = `https://github.com/${upstream.owner}/${upstream.repo}`;
    return upstream.path ? `${base}/tree/${upstream.ref || 'HEAD'}/${upstream.path}` : base;
  }
  // Imports from before tracking only kept the address they came from.
  const sourceUrl = skill.manifest?.sourceUrl;
  if (!sourceUrl) return null;
  const parsed = parseGithubSource(sourceUrl);
  return parsed && isGithubSourceUrl(parsed.url) ? parsed.url : null;
};

/** `owner/repo` of a skill installed from GitHub, for its row. */
export const githubSkillRepo = (skill: InstalledSkill): string | null => {
  const url = githubSkillUrl(skill);
  const source = url && parseGithubSource(url);
  return source ? `${source.owner}/${source.repo}` : null;
};
