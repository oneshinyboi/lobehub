import type { GitHubSkillUpstream, SkillListItem } from '@lobechat/types';

import { isGithubSourceUrl, parseGithubSource } from './githubSource';

type InstalledSkill = Pick<SkillListItem, 'manifest' | 'source' | 'upstream'>;

const isGithubUpstream = (upstream: GitHubSkillUpstream) =>
  (upstream.provider ?? 'github') === 'github' &&
  (!upstream.host || upstream.host.toLowerCase() === 'github.com');

const COMMIT_SHA = /^[a-f0-9]{40}$/i;

/** The Forgejo upstream of a tracked skill, when it names its host. */
const forgejoUpstream = (skill: InstalledSkill) => {
  const upstream: GitHubSkillUpstream | null | undefined = skill.upstream;
  const host = upstream?.host?.trim().toLowerCase();
  if (upstream?.provider !== 'forgejo' || !host) return null;
  return { ...upstream, host };
};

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

/**
 * The `https://<host>/<owner>/<repo>` folder a skill installed from Forgejo
 * tracks, or `null` for GitHub-tracked and untracked skills.
 */
export const forgejoSkillUrl = (skill: InstalledSkill): string | null => {
  const upstream = forgejoUpstream(skill);
  if (!upstream) return null;
  const base = `https://${upstream.host}/${upstream.owner}/${upstream.repo}`;
  if (!upstream.path) return base;
  const ref = upstream.ref || 'HEAD';
  const route = COMMIT_SHA.test(ref) ? 'commit' : 'branch';
  return `${base}/src/${route}/${ref}/${upstream.path}`;
};

/** `host/owner/repo` of a skill installed from Forgejo, for its row. */
export const forgejoSkillRepo = (skill: InstalledSkill): string | null => {
  const upstream = forgejoUpstream(skill);
  return upstream ? `${upstream.host}/${upstream.owner}/${upstream.repo}` : null;
};
