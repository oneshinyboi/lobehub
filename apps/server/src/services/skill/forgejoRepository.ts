import { type Forgejo, ForgejoNotFoundError, type ForgejoRepoInfo } from '@/server/modules/Forgejo';

/** Resolves the caller's Vault Forgejo token for one host, or undefined when none is saved. */
export type ForgejoTokenResolver = (host: string) => Promise<string | undefined>;

const RETRY_STATUSES = new Set([401, 403, 404]);

/**
 * Request-scoped Forgejo reader. A public repository costs one anonymous call;
 * after a 401/403/404 the owner's Vault token is tried once per host.
 */
export class ForgejoSkillRepository {
  private tokens = new Map<string, Promise<string | undefined>>();

  constructor(
    private readonly forgejo: Forgejo,
    private readonly vaultToken?: ForgejoTokenResolver,
  ) {}

  /** Read once per host per request; a token the host rejects is dropped for the rest of it. */
  private vaultForgejoToken(host: string) {
    if (!this.vaultToken) return Promise.resolve(undefined);
    let token = this.tokens.get(host);
    if (!token) {
      token = this.vaultToken(host).catch(() => undefined);
      this.tokens.set(host, token);
    }
    return token;
  }

  private async withVaultToken<T>(
    info: ForgejoRepoInfo,
    cause: unknown,
    run: (token: string) => Promise<T>,
  ): Promise<T | undefined> {
    if (
      !(cause instanceof ForgejoNotFoundError) ||
      !cause.status ||
      !RETRY_STATUSES.has(cause.status)
    )
      return;
    const token = await this.vaultForgejoToken(info.host);
    if (!token) return;
    try {
      return await run(token);
    } catch (error) {
      if (error instanceof ForgejoNotFoundError) {
        this.tokens.set(info.host, Promise.resolve(undefined));
        return;
      }
      throw error;
    }
  }

  async resolveDefaultBranch(info: ForgejoRepoInfo) {
    try {
      return await this.forgejo.resolveDefaultBranch(info);
    } catch (error) {
      const branch = await this.withVaultToken(info, error, (token) =>
        this.forgejo.resolveDefaultBranch(info, token),
      );
      if (branch) return branch;
      throw error;
    }
  }

  async resolveCommit(info: ForgejoRepoInfo) {
    try {
      const commit = await this.forgejo.resolveCommit(info);
      return { commit, public: true };
    } catch (error) {
      const commit = await this.withVaultToken(info, error, (token) =>
        this.forgejo.resolveCommit(info, token),
      );
      if (commit) return { commit, public: false };
      throw error;
    }
  }

  async downloadCommitZip(info: ForgejoRepoInfo, commit: string) {
    try {
      return await this.forgejo.downloadCommitZip(info, commit);
    } catch (error) {
      const archive = await this.withVaultToken(info, error, (token) =>
        this.forgejo.downloadCommitZip(info, commit, token),
      );
      if (archive) return archive;
      throw error;
    }
  }
}
