import type {
  SkillSyncCheckOutcome,
  SkillSyncCheckSummary,
  SkillSyncDeliveryStatus,
} from '@lobechat/types';
import debug from 'debug';

import { AgentSkillModel } from '@/database/models/agentSkill';
import type { ResolvedSkillSyncToken } from '@/database/models/skillSyncCredential';
import { SkillSyncDeliveryModel } from '@/database/models/skillSyncDelivery';
import type { LobeChatDatabase } from '@/database/type';
import { resolveMarketUserContext } from '@/libs/trpc/lambda/middleware';
import { MarketService } from '@/server/services/market';

import { SkillImportError } from './errors';
import { installedFingerprint, isCommit, revisionOf } from './githubUpdates';
import { type RepoSkillSource, SkillImporter } from './importer';
import { resolveVaultForgejoToken } from './vaultForgejoToken';
import { resolveVaultGitHubToken, workspaceOwned } from './vaultGitHubToken';

const log = debug('lobe-chat:service:skill-sync');

const BRANCH_REF_PREFIX = 'refs/heads/';
/**
 * A push whose `after` is 40 zeros is treated as a deletion defensively.
 * Forgejo 17.0.2 sends branch deletion as a separate `delete` event (which
 * has no `after`), not as a push with a zero sha; this fallback stays for
 * payloads shaped like GitHub's deleted-branch push.
 */
const ZERO_SHA = '0'.repeat(40);

const isRecord = (value: unknown): value is Record<string, unknown> =>
  !!value && typeof value === 'object' && !Array.isArray(value);

export interface GitHubPushPayload {
  /** The received `after` value, kept verbatim even when it is not a sha. */
  after: string;
  /** The branch name for a `refs/heads/<branch>` ref; null for any other ref. */
  branch: string | null;
  deleted: boolean;
  /** Repository name, without the owner prefix. */
  name: string;
  owner: string;
}

export type SkillSyncProvider = 'github' | 'forgejo';

export interface SkillSyncPushPayload extends GitHubPushPayload {
  /** Bare lowercase hostname for a Forgejo push; absent for GitHub. */
  host?: string;
  /** `forgejo` for a Forgejo push; absent or `github` means GitHub on github.com. */
  provider?: SkillSyncProvider;
}

export interface ForgejoPushPayload extends SkillSyncPushPayload {
  host: string;
  provider: 'forgejo';
}

/**
 * Read the parts of a GitHub push payload this endpoint acts on. Returns null
 * for a body that is not a valid push payload, so the route can answer 400.
 */
export const parseGitHubPushPayload = (body: unknown): GitHubPushPayload | null => {
  if (!isRecord(body)) return null;

  const { after, deleted, ref, repository } = body;
  if (typeof ref !== 'string' || typeof after !== 'string') return null;
  if (deleted !== undefined && typeof deleted !== 'boolean') return null;
  if (!isRecord(repository)) return null;

  let owner = '';
  let name = '';

  if (typeof repository.full_name === 'string') {
    const [rawOwner, rawName, ...rest] = repository.full_name.trim().split('/');
    if (rawOwner && rawName && rest.length === 0) {
      owner = rawOwner.trim();
      name = rawName.trim();
    }
  }

  if (!owner || !name) {
    const repoOwner = repository.owner;
    if (
      isRecord(repoOwner) &&
      typeof repoOwner.login === 'string' &&
      typeof repository.name === 'string'
    ) {
      owner = repoOwner.login.trim();
      name = repository.name.trim();
    }
  }

  if (!owner || !name) return null;

  const branch = ref.startsWith(BRANCH_REF_PREFIX) ? ref.slice(BRANCH_REF_PREFIX.length) : '';

  return {
    after,
    branch: branch || null,
    deleted: deleted === true,
    name,
    owner,
  };
};

/** Hostname from a Forgejo repository html_url, lowercased; null when not an https Forgejo host. */
const repositoryHost = (htmlUrl: unknown): string | null => {
  if (typeof htmlUrl !== 'string' || !htmlUrl.trim()) return null;
  try {
    const url = new URL(htmlUrl.trim());
    if (url.protocol !== 'https:') return null;
    const host = url.hostname.toLowerCase();
    if (!host || host === 'github.com') return null;
    return host;
  } catch {
    return null;
  }
};

/**
 * Read the parts of a native Forgejo repository push payload this endpoint
 * acts on: ref, after, repository owner/name and the host from
 * repository.html_url. A payload whose `after` is 40 zeros is marked deleted
 * defensively — Forgejo 17.0.2 actually sends branch deletion as a separate
 * `delete` event payload with no `after`, which is rejected here like any
 * other non-push payload. Returns null for a body that is not a valid push
 * payload with a host, so the route can answer 400.
 */
export const parseForgejoPushPayload = (body: unknown): ForgejoPushPayload | null => {
  if (!isRecord(body)) return null;

  const { after, ref, repository } = body;
  if (typeof ref !== 'string' || typeof after !== 'string') return null;
  if (!isRecord(repository)) return null;

  const host = repositoryHost(repository.html_url);
  if (!host) return null;

  let owner = '';
  let name = '';

  if (typeof repository.full_name === 'string') {
    const [rawOwner, rawName, ...rest] = repository.full_name.trim().split('/');
    if (rawOwner && rawName && rest.length === 0) {
      owner = rawOwner.trim();
      name = rawName.trim();
    }
  }

  if (!owner || !name) {
    const repoOwner = repository.owner;
    if (
      isRecord(repoOwner) &&
      typeof repoOwner.login === 'string' &&
      typeof repository.name === 'string'
    ) {
      owner = repoOwner.login.trim();
      name = repository.name.trim();
    }
  }

  if (!owner || !name) return null;

  const branch = ref.startsWith(BRANCH_REF_PREFIX) ? ref.slice(BRANCH_REF_PREFIX.length) : '';

  return {
    after,
    branch: branch || null,
    deleted: after === ZERO_SHA,
    host,
    name,
    owner,
    provider: 'forgejo',
  };
};

export interface SkillSyncResult {
  skillId: string | null;
  status: SkillSyncDeliveryStatus;
}

export interface ApplySkillSyncPushParams {
  credential: ResolvedSkillSyncToken;
  db: LobeChatDatabase;
  push: SkillSyncPushPayload;
}

/**
 * Build the importer for the credential owner, without a session:
 * - the Market GitHub OAuth proxy, using the owner's Market context;
 * - the owner's Vault token for private repositories, resolved the same way
 *   the TRPC import procedures resolve it (personal creds first, then
 *   workspace-shared creds in a workspace): without a host it answers the
 *   Vault GitHub token; with a Forgejo host it answers that host's Forgejo
 *   token, so a GitHub token is never sent to a Forgejo host.
 */
export const createSkillSyncImporter = async (
  db: LobeChatDatabase,
  credential: ResolvedSkillSyncToken,
): Promise<SkillImporter> => {
  const workspaceId = credential.workspaceId ?? undefined;
  const { marketAccessToken, marketUserInfo } = await resolveMarketUserContext({
    serverDB: db,
    userId: credential.userId,
    workspaceId: credential.workspaceId,
  });

  const githubProxy: MarketService['proxyOAuthRequest'] = async (request) =>
    new MarketService({
      accessToken: workspaceId ? undefined : marketAccessToken,
      userInfo: marketUserInfo,
    }).proxyOAuthRequest(request);

  const githubToken = async (host?: string) => {
    const market = new MarketService({
      accessToken: marketAccessToken,
      userInfo: marketUserInfo,
    }).market;

    const readers = [
      market.creds,
      ...(workspaceId ? [workspaceOwned(market.organizations.creds({ workspaceId }))] : []),
    ];
    return host ? resolveVaultForgejoToken(readers, host) : resolveVaultGitHubToken(readers);
  };

  return new SkillImporter(db, credential.userId, workspaceId, { githubProxy, githubToken });
};

/**
 * Apply one push (GitHub or Forgejo) to the installed skills tracking its
 * repository and branch, recording one delivery row per skill outcome.
 *
 * A push matches only skills tracked on the same provider: GitHub pushes
 * apply only to GitHub-tracked skills, and a Forgejo push requires
 * `upstream.provider === 'forgejo'` with the same host plus owner/repo/ref,
 * never to a GitHub-tracked skill with the same owner/repo/ref (and vice
 * versa). A legacy skill whose `upstream.ref` is still `'HEAD'` matches only
 * when the pushed branch is the repository's default branch, resolved on the
 * same provider, host and token path. The delivery row's repo is
 * `host/owner/name` (lowercase) for Forgejo and `owner/name` for GitHub.
 *
 * Auto-apply never overwrites local edits: a skill whose current content no
 * longer matches its recorded installed fingerprint is recorded as
 * `skipped_local_changes` and left untouched.
 */
export const applySkillSyncPush = async ({
  credential,
  db,
  push,
}: ApplySkillSyncPushParams): Promise<SkillSyncResult[]> => {
  if (!push.branch) return [];

  const workspaceId = credential.workspaceId ?? undefined;
  const skillModel = new AgentSkillModel(db, credential.userId, workspaceId);
  const skills = await skillModel.findGitHubInstalls();

  const isForgejo = push.provider === 'forgejo';
  const forgejoHost = isForgejo ? (push.host ?? '').trim().toLowerCase() : '';
  if (isForgejo && !forgejoHost) return [];

  const owner = push.owner.toLowerCase();
  const name = push.name.toLowerCase();
  // Pushes only apply to skills tracked on the same provider: a Forgejo skill
  // with the same owner/repo/ref has its own upstream provider and host and
  // must stay untouched by a GitHub push, and a GitHub skill must stay
  // untouched by a Forgejo push.
  const isGitHubTracked = (upstream: NonNullable<(typeof skills)[number]['upstream']>) =>
    (upstream.provider ?? 'github') === 'github' &&
    (!upstream.host || upstream.host.toLowerCase() === 'github.com');
  const isForgejoTracked = (upstream: NonNullable<(typeof skills)[number]['upstream']>) =>
    upstream.provider === 'forgejo' &&
    !!upstream.host &&
    upstream.host.trim().toLowerCase() === forgejoHost;
  const matchesProvider = isForgejo ? isForgejoTracked : isGitHubTracked;
  const matchesRepo = (upstream: NonNullable<(typeof skills)[number]['upstream']>) =>
    matchesProvider(upstream) &&
    upstream.owner.toLowerCase() === owner &&
    upstream.repo.toLowerCase() === name;

  let importer: SkillImporter | undefined;
  const getImporter = async () => {
    importer ??= await createSkillSyncImporter(db, credential);
    return importer;
  };

  // Legacy bare-URL imports recorded `ref: 'HEAD'`. Match those only on the
  // repository's default branch, resolved on the same provider, host and
  // token path as the import uses.
  let defaultBranch: string | undefined;
  const hasHeadRef = skills.some(
    (skill) => !!skill.upstream && matchesRepo(skill.upstream) && skill.upstream.ref === 'HEAD',
  );
  if (hasHeadRef) {
    try {
      defaultBranch = await (
        await getImporter()
      ).resolveDefaultBranch({
        host: isForgejo ? forgejoHost : undefined,
        owner: push.owner,
        provider: isForgejo ? 'forgejo' : 'github',
        repo: push.name,
      });
    } catch (error) {
      log(
        'could not resolve the default branch of %s/%s: %s',
        push.owner,
        push.name,
        (error as Error).message,
      );
    }
  }

  const matched = skills.filter((skill) => {
    const upstream = skill.upstream;
    if (!upstream || !matchesRepo(upstream)) return false;
    if (upstream.ref === push.branch) return true;
    return upstream.ref === 'HEAD' && !!defaultBranch && defaultBranch === push.branch;
  });
  if (matched.length === 0) return [];

  const branch = push.branch;
  const repo = (
    isForgejo ? `${forgejoHost}/${push.owner}/${push.name}` : `${push.owner}/${push.name}`
  ).toLowerCase();
  const deliveries = new SkillSyncDeliveryModel(db, credential.userId, workspaceId);
  const results: SkillSyncResult[] = [];

  for (const skill of matched) {
    const key = { commit: push.after, ref: branch, repo, skillId: skill.id };
    if (await deliveries.findByKey(key)) continue;

    let error: string | null = null;
    let status: SkillSyncDeliveryStatus;

    if (push.deleted || (isForgejo && push.after === ZERO_SHA) || !isCommit(push.after)) {
      status = 'ignored';
    } else if (skill.upstream?.installedCommit === push.after) {
      status = 'unchanged';
    } else if (skill.upstream?.installedFingerprint !== installedFingerprint(skill)) {
      status = 'skipped_local_changes';
    } else {
      try {
        const applied = await (
          await getImporter()
        ).applyGitHubUpdate({
          commit: push.after,
          id: skill.id,
          revision: revisionOf(skill),
        });
        status = applied.status === 'unchanged' ? 'unchanged' : 'applied';
      } catch (cause) {
        status =
          cause instanceof SkillImportError && cause.code === 'CONFLICT' ? 'conflict' : 'failed';
        error = cause instanceof Error ? cause.message : String(cause);
        log('skill %s failed to apply commit %s: %s', skill.id, push.after, error);
      }
    }

    const { inserted } = await deliveries.record({
      commit: push.after,
      credentialId: credential.credentialId,
      error,
      ref: branch,
      repo,
      skillId: skill.id,
      status,
    });
    if (inserted) results.push({ skillId: skill.id, status });
  }

  // A push to a tracked repository and branch also installs skill folders it
  // adds: scan the whole repository at the pushed commit (never resolving the
  // branch) and import only candidates discovery marks as new. A scan failure
  // still keeps the matched skills' deliveries and records one failed row.
  if (!push.deleted && !(isForgejo && push.after === ZERO_SHA) && isCommit(push.after)) {
    const source: RepoSkillSource = {
      branch,
      commit: push.after,
      owner: push.owner,
      provider: isForgejo ? 'forgejo' : 'github',
      repo: push.name,
      ...(isForgejo ? { host: forgejoHost } : {}),
    };
    try {
      const scanImporter = await getImporter();
      const scan = await scanImporter.discoverRepoSkillsAtCommit(source);
      const paths = scan.candidates
        .filter((candidate) => candidate.status === 'new')
        .map((candidate) => candidate.path)
        .sort((a, b) => a.localeCompare(b));
      if (paths.length > 0) {
        const outcomes = await scanImporter.importRepoSkillsAtCommit(source, paths);
        const ordered = [...outcomes].sort((a, b) => a.path.localeCompare(b.path));
        for (const outcome of ordered) {
          let status: SkillSyncDeliveryStatus;
          let skillId: string | null = null;
          let error: string | null = null;
          if (outcome.status === 'created' || outcome.status === 'updated') {
            status = 'applied';
            skillId = outcome.skillId ?? null;
          } else if (outcome.status === 'unchanged') {
            status = 'unchanged';
            skillId = outcome.skillId ?? null;
          } else if (outcome.status === 'conflict' || outcome.status === 'forbidden') {
            status = 'conflict';
            error = `${outcome.path}: ${outcome.error ?? outcome.status}`;
          } else {
            status = 'failed';
            error = `${outcome.path}: ${outcome.error ?? outcome.status}`;
          }
          const { inserted } = await deliveries.record({
            commit: push.after,
            credentialId: credential.credentialId,
            error,
            ref: branch,
            repo,
            skillId,
            status,
          });
          if (inserted) results.push({ skillId, status });
        }
      }
    } catch (cause) {
      const error = cause instanceof Error ? cause.message : String(cause);
      log('skill scan for %s at commit %s failed: %s', repo, push.after, error);
      const { inserted } = await deliveries.record({
        commit: push.after,
        credentialId: credential.credentialId,
        error,
        ref: branch,
        repo,
        skillId: null,
        status: 'failed',
      });
      if (inserted) results.push({ skillId: null, status: 'failed' });
    }
  }

  return results;
};

export interface CheckSkillSyncNowParams {
  credential: ResolvedSkillSyncToken;
  db: LobeChatDatabase;
}

interface TrackedRepoBranch {
  host?: string;
  owner: string;
  provider: SkillSyncProvider;
  ref: string;
  repo: string;
  /** The delivery log's repo string: `host/owner/name` or `owner/name`, lowercased. */
  repoKey: string;
}

/**
 * Check every tracked repository + branch of the caller's scope now: resolve
 * each branch head and apply it as a non-deleted push (matched skills plus
 * new skill folders, through the same apply path a webhook uses). A group
 * whose default branch, head or apply fails records an error outcome and the
 * remaining groups still run.
 */
export const checkSkillSyncNow = async ({
  credential,
  db,
}: CheckSkillSyncNowParams): Promise<SkillSyncCheckSummary> => {
  const workspaceId = credential.workspaceId ?? undefined;
  const skills = await new AgentSkillModel(db, credential.userId, workspaceId).findGitHubInstalls();

  const groups = new Map<string, TrackedRepoBranch>();
  for (const skill of skills) {
    const upstream = skill.upstream;
    if (!upstream || isCommit(upstream.ref)) continue;

    const provider: SkillSyncProvider = upstream.provider === 'forgejo' ? 'forgejo' : 'github';
    const host = provider === 'forgejo' ? upstream.host?.trim().toLowerCase() : undefined;
    if (provider === 'forgejo' && !host) continue;

    const key = JSON.stringify([
      provider,
      host ?? '',
      upstream.owner.toLowerCase(),
      upstream.repo.toLowerCase(),
      upstream.ref,
    ]);
    if (groups.has(key)) continue;
    groups.set(key, {
      ...(host ? { host } : {}),
      owner: upstream.owner,
      provider,
      ref: upstream.ref,
      repo: upstream.repo,
      repoKey: (provider === 'forgejo'
        ? `${host}/${upstream.owner}/${upstream.repo}`
        : `${upstream.owner}/${upstream.repo}`
      ).toLowerCase(),
    });
  }

  const ordered = [...groups.values()].sort(
    (a, b) => a.repoKey.localeCompare(b.repoKey) || a.ref.localeCompare(b.ref),
  );
  if (ordered.length === 0) return { checked: 0, outcomes: [] };

  const importer = await createSkillSyncImporter(db, credential);
  const outcomes: SkillSyncCheckOutcome[] = [];

  for (const { host, owner, provider, ref: trackedRef, repo, repoKey } of ordered) {
    let ref = trackedRef;
    let commit: string | undefined;

    try {
      if (ref === 'HEAD') {
        ref = await importer.resolveDefaultBranch({
          ...(host ? { host } : {}),
          owner,
          provider,
          repo,
        });
      }
      const branch = ref;
      const head = await importer.resolveBranchHead({
        branch,
        ...(host ? { host } : {}),
        owner,
        provider,
        repo,
      });
      commit = head;
      const deliveries = await applySkillSyncPush({
        credential,
        db,
        push: {
          after: head,
          branch,
          deleted: false,
          name: repo,
          owner,
          provider,
          ...(host ? { host } : {}),
        },
      });
      outcomes.push({ commit: head, deliveries, repo: repoKey, ref: branch });
    } catch (error) {
      const message = error instanceof Error ? error.message : String(error);
      log('could not check %s at %s: %s', repoKey, ref, message);
      outcomes.push({
        ...(commit ? { commit } : {}),
        deliveries: [],
        error: message,
        repo: repoKey,
        ref,
      });
    }
  }

  return { checked: outcomes.length, outcomes };
};
