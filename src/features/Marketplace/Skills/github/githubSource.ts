/** A GitHub or Forgejo repository, optionally narrowed to a ref and a folder, as the importer reads it. */
export interface GithubSource {
  owner: string;
  /** Folder inside the repository; absent for the whole repository. */
  path?: string;
  /** Branch, tag or commit; absent for the default branch. */
  ref?: string;
  repo: string;
  /** The `https://…` address the server's importer takes. */
  url: string;
}

const NAME = /^[\w.-]+$/;

/** `npx skills add owner/repo --skill x`, and the same through bunx, pnpm dlx, yarn dlx. */
const SKILLS_COMMAND =
  /^(?:npx|bunx|pnpx|pnpm\s+dlx|yarn\s+dlx|bun\s+x)\s+(?:-y\s+)?skills(?:@\S+)?\s+add\s+(\S+)/i;

const validName = (value: string) => NAME.test(value) && value !== '.' && value !== '..';

const cleanFolder = (path?: string) =>
  path?.replace(/\/SKILL\.md$/i, '').replaceAll(/^\/+|\/+$/g, '') || undefined;

/** Whether a canonical source URL points at GitHub rather than a Forgejo host. */
export const isGithubSourceUrl = (url: string) => {
  try {
    return new URL(url).hostname.toLowerCase() === 'github.com';
  } catch {
    return false;
  }
};

const build = (owner: string, repo: string, ref?: string, path?: string): GithubSource | null => {
  const name = repo.replace(/\.git$/i, '');
  if (!validName(owner) || !validName(name)) return null;
  const folder = cleanFolder(path);
  const branch = ref && ref !== 'HEAD' ? ref : undefined;
  const base = `https://github.com/${owner}/${name}`;
  const url = folder
    ? `${base}/tree/${branch ?? 'HEAD'}/${folder}`
    : branch
      ? `${base}/tree/${branch}`
      : base;
  return { owner, path: folder, ref: branch, repo: name, url };
};

const buildForgejo = (
  host: string,
  owner: string,
  repo: string,
  route?: 'branch' | 'tag' | 'commit',
  ref?: string,
  path?: string,
): GithubSource | null => {
  const name = repo.replace(/\.git$/i, '');
  if (!validName(owner) || !validName(name)) return null;
  const base = `https://${host}/${owner}/${name}`;
  if (!route || !ref) return { owner, repo: name, url: base };
  const folder = cleanFolder(path);
  const branch = route === 'branch' && ref === 'HEAD' ? undefined : ref;
  return {
    owner,
    path: folder,
    ref: branch,
    repo: name,
    url: `${base}/src/${route}/${ref}${folder ? `/${folder}` : ''}`,
  };
};

/**
 * Reads what a person pastes or types as a skill source: `owner/repo`,
 * `github.com/owner/repo`, a full GitHub URL down to a `/tree/<ref>/<folder>` or
 * a `/blob/<ref>/<folder>/SKILL.md`, `git@github.com:owner/repo.git`, an
 * `npx skills add owner/repo` command, or an `https://<host>/owner/repo` URL
 * with optional `/src/branch|tag|commit/<ref>[/<folder>]` on a Forgejo host
 * (any https host other than github.com). Anything else is `null`.
 */
export const parseGithubSource = (input: string): GithubSource | null => {
  let text = input.trim();
  if (!text) return null;

  const command = text.match(SKILLS_COMMAND);
  if (command) text = command[1];

  const ssh = text.match(/^git@github\.com:([^/\s]+)\/([^/\s]+?)\/?$/i);
  if (ssh) return build(ssh[1], ssh[2]);

  // Bare `owner/repo`. A third segment would be ambiguous with a search phrase.
  const short = text.match(/^([\w.-]+)\/([\w.-]+)$/);
  if (short) return build(short[1], short[2]);

  let address = text;
  if (/^(?:www\.)?github\.com\//i.test(address)) address = 'https://' + address;
  let url: URL;
  try {
    url = new URL(address);
  } catch {
    return null;
  }

  let parts: string[];
  try {
    parts = url.pathname.split('/').filter(Boolean).map(decodeURIComponent);
  } catch {
    return null;
  }
  const host = url.hostname.toLowerCase();

  if (/^(?:www\.)?github\.com$/.test(host)) {
    if (!/^https?:$/.test(url.protocol)) return null;
    if (parts.length < 2) return null;
    const [owner, repo, kind, ref, ...rest] = parts;
    if (kind === 'tree' || kind === 'blob')
      return ref ? build(owner, repo, ref, rest.join('/')) : null;
    return build(owner, repo);
  }

  // Any other https host is a Forgejo host; http:// hosts are out of scope.
  if (url.protocol !== 'https:') return null;
  if (parts.length < 2) return null;
  const [owner, repo, kind, route, ref, ...rest] = parts;
  if (kind === undefined) return buildForgejo(host, owner, repo);
  if (kind === 'src' && (route === 'branch' || route === 'tag' || route === 'commit') && ref)
    return buildForgejo(host, owner, repo, route, ref, rest.join('/'));
  return null;
};
