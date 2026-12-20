import debug from 'debug';

import type { GitHubRepoInfo } from '@/server/modules/GitHub';

const log = debug('lobe-chat:module:forgejo');

/** Forgejo repository information parsed from a `https://<host>/<owner>/<repo>` URL. */
export interface ForgejoRepoInfo extends GitHubRepoInfo {
  host: string;
  provider: 'forgejo';
}

/**
 * A repository address the skill importer can read. `provider` and `host` are
 * absent for GitHub on github.com, which keeps every GitHub code path unchanged.
 */
export type SkillRepoInfo = GitHubRepoInfo & {
  host?: string;
  provider?: 'github' | 'forgejo';
};

export const isForgejoInfo = (info: SkillRepoInfo): info is ForgejoRepoInfo =>
  info.provider === 'forgejo' && !!info.host;

/** Any https host other than github.com is treated as a Forgejo host. */
export const isForgejoUrl = (input: string) => {
  try {
    const url = new URL(input);
    return url.protocol === 'https:' && url.hostname.toLowerCase() !== 'github.com';
  } catch {
    return false;
  }
};

export class ForgejoError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'ForgejoError';
  }
}

export class ForgejoParseError extends ForgejoError {
  constructor(message: string) {
    super(message);
    this.name = 'ForgejoParseError';
  }
}

export class ForgejoNotFoundError extends ForgejoError {
  constructor(
    message: string,
    readonly status?: number,
  ) {
    super(message);
    this.name = 'ForgejoNotFoundError';
  }
}

export class ForgejoDownloadError extends ForgejoError {
  constructor(message: string) {
    super(message);
    this.name = 'ForgejoDownloadError';
  }
}

const MAX_ARCHIVE_BYTES = 32 * 1024 * 1024;
const RESOLVE_TIMEOUT_MS = 15_000;
const DOWNLOAD_TIMEOUT_MS = 30_000;
const COMMIT_SHA = /^[a-f0-9]{40}$/i;

export class Forgejo {
  private readonly userAgent: string;

  constructor(options?: { userAgent?: string }) {
    this.userAgent = options?.userAgent || 'LobeHub';
  }

  /**
   * Parse a Forgejo repository URL:
   * - https://<host>/<owner>/<repo>
   * - https://<host>/<owner>/<repo>/src/branch/<ref>[/<path>]
   * - https://<host>/<owner>/<repo>/src/tag/<tag>[/<path>]
   * - https://<host>/<owner>/<repo>/src/commit/<sha>[/<path>]
   *
   * The path after the ref is the skill folder. The host is the bare lowercase
   * hostname and any branch, tag or commit is kept in `branch` as the ref.
   */
  parseRepoUrl(input: string, defaultBranch = 'main'): ForgejoRepoInfo {
    let url: URL;
    try {
      url = new URL(input);
    } catch {
      throw new ForgejoParseError(`Invalid Forgejo URL format: ${input}`);
    }
    if (url.protocol !== 'https:') {
      throw new ForgejoParseError(`Invalid Forgejo URL format: ${input}`);
    }
    const host = url.hostname.toLowerCase();
    if (!host || host === 'github.com') {
      throw new ForgejoParseError(`Invalid Forgejo URL format: ${input}`);
    }

    let segments: string[];
    try {
      segments = url.pathname.split('/').filter(Boolean).map(decodeURIComponent);
    } catch {
      throw new ForgejoParseError('Invalid Forgejo path encoding');
    }
    if (segments.length < 2) {
      throw new ForgejoParseError(`Invalid Forgejo URL format: ${input}`);
    }

    const [owner, rawRepo, kind, refKind, ref, ...rest] = segments;
    const repo = rawRepo.replace(/\.git$/i, '');
    if (!owner || !repo) {
      throw new ForgejoParseError(`Invalid Forgejo URL format: ${input}`);
    }

    let branch = defaultBranch;
    let path: string | undefined;
    if (kind !== undefined) {
      if (
        kind !== 'src' ||
        (refKind !== 'branch' && refKind !== 'tag' && refKind !== 'commit') ||
        !ref
      ) {
        throw new ForgejoParseError(`Invalid Forgejo URL format: ${input}`);
      }
      branch = ref;
      const rawPath = rest
        .join('/')
        .replace(/\/+$/, '')
        .replace(/(?:^|\/)SKILL\.md$/i, '');
      if (rawPath) path = rawPath;
    }

    const result: ForgejoRepoInfo = {
      branch,
      host,
      owner,
      provider: 'forgejo',
      repo,
    };
    if (path) result.path = path;
    log('parseRepoUrl: host=%s repo=%s/%s ref=%s path=%s', host, owner, repo, branch, path);
    return result;
  }

  /** `forgejo-<host-dashed>-<owner>-<repo>[-<last path segment>]`, lowercased. */
  generateIdentifier(info: ForgejoRepoInfo): string {
    const parts = [
      'forgejo',
      this.normalizeIdentifierPart(info.host),
      this.normalizeIdentifierPart(info.owner),
      this.normalizeIdentifierPart(info.repo),
    ];
    if (info.path) {
      const lastSegment = info.path.split('/').findLast(Boolean);
      if (lastSegment) parts.push(this.normalizeIdentifierPart(lastSegment));
    }
    return parts.join('-').toLowerCase();
  }

  private normalizeIdentifierPart(part: string): string {
    return part
      .replaceAll(/[^\w-]/g, '-')
      .replaceAll(/-+/g, '-')
      .replaceAll(/^-|-$/g, '');
  }

  private apiRepoUrl(info: ForgejoRepoInfo) {
    return `https://${info.host}/api/v1/repos/${encodeURIComponent(info.owner)}/${encodeURIComponent(info.repo)}`;
  }

  /**
   * Resolve HEAD, a branch, a tag or a commit sha to its commit sha through
   * Forgejo API v1. A rejected request throws `ForgejoNotFoundError` so the
   * repository can retry with the owner's Vault token.
   */
  async resolveCommit(info: ForgejoRepoInfo, token?: string): Promise<string> {
    log('resolveCommit: host=%s repo=%s/%s ref=%s', info.host, info.owner, info.repo, info.branch);
    const response = await fetch(
      `${this.apiRepoUrl(info)}/git/commits/${encodeURIComponent(info.branch)}`,
      {
        headers: {
          'Accept': 'application/json',
          'User-Agent': this.userAgent,
          ...(token && { Authorization: `token ${token}` }),
        },
        signal: AbortSignal.timeout(RESOLVE_TIMEOUT_MS),
      },
    );
    if (response.status === 401 || response.status === 403 || response.status === 404) {
      await response.body?.cancel().catch(() => {});
      throw new ForgejoNotFoundError('Forgejo repository or ref not found', response.status);
    }
    if (response.status === 422) {
      await response.body?.cancel().catch(() => {});
      throw new ForgejoNotFoundError('Forgejo repository or ref not found', 422);
    }
    if (!response.ok) {
      await response.body?.cancel().catch(() => {});
      throw new ForgejoDownloadError(
        `Could not resolve Forgejo revision (HTTP ${response.status})`,
      );
    }

    const text = await response.text();
    let body: unknown;
    try {
      body = JSON.parse(text);
    } catch {
      // An HTML page (a host that is not Forgejo) reaches a typed NOT_FOUND error.
      throw new ForgejoNotFoundError('Forgejo API did not return a JSON revision', response.status);
    }
    const sha = (body as { sha?: unknown } | null)?.sha;
    if (typeof sha !== 'string' || !COMMIT_SHA.test(sha.trim())) {
      throw new ForgejoNotFoundError('Invalid Forgejo revision', response.status);
    }
    return sha.trim().toLowerCase();
  }

  /**
   * Read the repository's default branch name through Forgejo API v1. A
   * rejected request throws `ForgejoNotFoundError` so the repository can retry
   * with the owner's Vault token.
   */
  async resolveDefaultBranch(info: ForgejoRepoInfo, token?: string): Promise<string> {
    log('resolveDefaultBranch: host=%s repo=%s/%s', info.host, info.owner, info.repo);
    let response: Response;
    try {
      response = await fetch(this.apiRepoUrl(info), {
        headers: {
          'Accept': 'application/json',
          'User-Agent': this.userAgent,
          ...(token && { Authorization: `token ${token}` }),
        },
        signal: AbortSignal.timeout(RESOLVE_TIMEOUT_MS),
      });
    } catch (error) {
      throw new ForgejoDownloadError(
        `Could not read Forgejo repository: ${(error as Error).message}`,
      );
    }
    if (
      response.status === 401 ||
      response.status === 403 ||
      response.status === 404 ||
      response.status === 422
    ) {
      await response.body?.cancel().catch(() => {});
      throw new ForgejoNotFoundError('Forgejo repository not found', response.status);
    }
    if (!response.ok) {
      await response.body?.cancel().catch(() => {});
      throw new ForgejoDownloadError(`Could not read Forgejo repository (HTTP ${response.status})`);
    }

    const text = await response.text();
    let body: unknown;
    try {
      body = JSON.parse(text);
    } catch {
      // An HTML page (a host that is not Forgejo) reaches a typed NOT_FOUND error.
      throw new ForgejoNotFoundError(
        'Forgejo API did not return a JSON repository',
        response.status,
      );
    }
    const branch = (body as { default_branch?: unknown } | null)?.default_branch;
    if (typeof branch !== 'string' || !branch.trim()) {
      throw new ForgejoNotFoundError(
        'Forgejo repository did not name its default branch',
        response.status,
      );
    }
    return branch.trim();
  }

  /** Download the ZIP archive of a commit: one wrapper directory, like GitHub's. */
  async downloadCommitZip(info: ForgejoRepoInfo, commit: string, token?: string): Promise<Buffer> {
    if (!COMMIT_SHA.test(commit)) throw new ForgejoParseError('Invalid commit SHA');
    log(
      'downloadCommitZip: host=%s repo=%s/%s commit=%s',
      info.host,
      info.owner,
      info.repo,
      commit,
    );
    const response = await fetch(`${this.apiRepoUrl(info)}/archive/${commit}.zip`, {
      headers: {
        'User-Agent': this.userAgent,
        ...(token && { Authorization: `token ${token}` }),
      },
      signal: AbortSignal.timeout(DOWNLOAD_TIMEOUT_MS),
    });
    if (response.status === 401 || response.status === 403 || response.status === 404) {
      await response.body?.cancel().catch(() => {});
      throw new ForgejoNotFoundError(
        'Forgejo repository or commit is inaccessible',
        response.status,
      );
    }
    if (!response.ok || !response.body) {
      await response.body?.cancel().catch(() => {});
      throw new ForgejoDownloadError(
        `Could not download Forgejo repository (HTTP ${response.status})`,
      );
    }
    if (response.headers.get('content-type')?.toLowerCase().includes('text/html')) {
      await response.body.cancel().catch(() => {});
      throw new ForgejoNotFoundError(
        'Forgejo host did not return a repository archive',
        response.status,
      );
    }
    const reader = response.body.getReader();
    const chunks: Uint8Array[] = [];
    let size = 0;
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > MAX_ARCHIVE_BYTES) {
        await reader.cancel();
        throw new ForgejoDownloadError('Repository exceeds the 32 MiB download limit');
      }
      chunks.push(value);
    }
    const buffer = Buffer.concat(chunks, size);
    // A ZIP starts with `PK`; a JSON/HTML answer is not a Forgejo archive.
    if (buffer.length < 2 || buffer[0] !== 0x50 || buffer[1] !== 0x4b) {
      throw new ForgejoNotFoundError(
        'Forgejo host did not return a repository archive',
        response.status,
      );
    }
    return buffer;
  }
}

export const forgejo = new Forgejo();
