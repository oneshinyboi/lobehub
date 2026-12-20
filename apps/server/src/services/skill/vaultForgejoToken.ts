import type { UserCredSummary } from '@lobechat/types';
import debug from 'debug';

import type { VaultCredsReader } from './vaultGitHubToken';

const log = debug('lobe-chat:service:skill-vault-forgejo-token');

/** Value names read as a Forgejo token, in order of preference. */
export const FORGEJO_TOKEN_NAMES = ['FORGEJO_TOKEN', 'FORGEJO_ACCESS_TOKEN', 'FORGEJO_PAT'];

/** At most this many credentials are decrypted while looking for the token. */
const MAX_DECRYPTS = 5;

const mentionsForgejo = (cred: UserCredSummary, host: string) => {
  const needle = host.trim().toLowerCase();
  return [cred.key, cred.name].some((text) => {
    const value = (text ?? '').toLowerCase();
    return value.includes('forgejo') || (!!needle && value.includes(needle));
  });
};

/**
 * Rank a KV credential as a Forgejo token holder: key `forgejo` first, then a
 * key or name mentioning Forgejo or the host.
 */
const rank = (cred: UserCredSummary, host: string) => {
  if (cred.type !== 'kv-env' && cred.type !== 'kv-header') return 0;
  if (cred.key.toLowerCase() === 'forgejo') return 3;
  if (mentionsForgejo(cred, host)) return 2;
  return 0;
};

/** The token in a decrypted credential, by value name, else its only value. */
export const tokenFromForgejo = (plaintext?: Record<string, string>) => {
  if (!plaintext) return;
  const entries = Object.entries(plaintext);
  const byName = new Map(entries.map(([name, value]) => [name.toUpperCase(), value?.trim()]));
  for (const name of FORGEJO_TOKEN_NAMES) {
    const value = byName.get(name);
    if (value) return value;
  }
  if (entries.length !== 1) return;
  const value = entries[0][1]?.trim();
  return value || undefined;
};

/** The first Forgejo token for `host` found among a Vault's KV credentials. */
export const findForgejoToken = async (reader: VaultCredsReader, host: string) => {
  const { data = [] } = await reader.list();
  const candidates = data
    .map((cred) => ({ cred, rank: rank(cred, host) }))
    .filter(({ rank }) => rank > 0)
    .sort((a, b) => b.rank - a.rank)
    .slice(0, MAX_DECRYPTS);
  for (const { cred } of candidates) {
    try {
      const { plaintext } = await reader.get(cred.id, { decrypt: true });
      const token = tokenFromForgejo(plaintext);
      if (token) {
        log('using Vault credential key=%s', cred.key);
        return token;
      }
    } catch (error) {
      log('could not read Vault credential key=%s: %s', cred.key, (error as Error).message);
    }
  }
};

/**
 * The caller's Forgejo token for `host` from their Vault: personal credentials
 * first, then (in a workspace) the workspace's own credentials that are not
 * kept private. A Vault that cannot be read is treated as holding no token.
 */
export const resolveVaultForgejoToken = async (readers: VaultCredsReader[], host: string) => {
  for (const reader of readers) {
    try {
      const token = await findForgejoToken(reader, host);
      if (token) return token;
    } catch (error) {
      log('could not list Vault credentials: %s', (error as Error).message);
    }
  }
};
