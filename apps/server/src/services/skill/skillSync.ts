import type { SkillSyncDeliveryStatus } from '@lobechat/types';
import debug from 'debug';

import { AgentSkillModel } from '@/database/models/agentSkill';
import type { ResolvedSkillSyncToken } from '@/database/models/skillSyncCredential';
import { SkillSyncDeliveryModel } from '@/database/models/skillSyncDelivery';
import type { LobeChatDatabase } from '@/database/type';
import { resolveMarketUserContext } from '@/libs/trpc/lambda/middleware';
import { MarketService } from '@/server/services/market';

import { SkillImportError } from './errors';
import { installedFingerprint, isCommit, revisionOf } from './githubUpdates';
import { SkillImporter } from './importer';
import { resolveVaultGitHubToken, workspaceOwned } from './vaultGitHubToken';

const log = debug('lobe-chat:service:skill-sync');

const BRANCH_REF_PREFIX = 'refs/heads/';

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

export interface SkillSyncResult {
  skillId: string;
  status: SkillSyncDeliveryStatus;
}

export interface ApplySkillSyncPushParams {
  credential: ResolvedSkillSyncToken;
  db: LobeChatDatabase;
  push: GitHubPushPayload;
}

/**
 * Build the importer for the credential owner, without a session:
 * - the Market GitHub OAuth proxy, using the owner's Market context;
 * - the owner's Vault GitHub token for private repositories, resolved the same
 *   way the TRPC import procedures resolve it (personal creds first, then
 *   workspace-shared creds in a workspace).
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

  const githubToken = async () => {
    const market = new MarketService({
      accessToken: marketAccessToken,
      userInfo: marketUserInfo,
    }).market;

    return resolveVaultGitHubToken([
      market.creds,
      ...(workspaceId ? [workspaceOwned(market.organizations.creds({ workspaceId }))] : []),
    ]);
  };

  return new SkillImporter(db, credential.userId, workspaceId, { githubProxy, githubToken });
};

/**
 * Apply one GitHub push to the installed skills tracking its repository and
 * branch, recording one delivery row per skill outcome.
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

  const owner = push.owner.toLowerCase();
  const name = push.name.toLowerCase();
  // GitHub pushes only apply to GitHub-tracked skills: a Forgejo skill with the
  // same owner/repo/ref has its own upstream provider and host and must stay untouched.
  const isGitHubTracked = (upstream: NonNullable<(typeof skills)[number]['upstream']>) =>
    (upstream.provider ?? 'github') === 'github' &&
    (!upstream.host || upstream.host.toLowerCase() === 'github.com');
  const matched = skills.filter((skill) => {
    const upstream = skill.upstream;
    return (
      !!upstream &&
      isGitHubTracked(upstream) &&
      upstream.owner.toLowerCase() === owner &&
      upstream.repo.toLowerCase() === name &&
      upstream.ref === push.branch
    );
  });
  if (matched.length === 0) return [];

  const branch = push.branch;
  const repo = `${push.owner}/${push.name}`.toLowerCase();
  const deliveries = new SkillSyncDeliveryModel(db, credential.userId, workspaceId);
  const results: SkillSyncResult[] = [];

  let importer: SkillImporter | undefined;
  const getImporter = async () => {
    importer ??= await createSkillSyncImporter(db, credential);
    return importer;
  };

  for (const skill of matched) {
    const key = { commit: push.after, ref: branch, repo, skillId: skill.id };
    if (await deliveries.findByKey(key)) continue;

    let error: string | null = null;
    let status: SkillSyncDeliveryStatus;

    if (push.deleted || !isCommit(push.after)) {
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

  return results;
};
