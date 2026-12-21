import type { MintedSkillSyncCredential, SkillSyncCredentialSummary } from '@lobechat/types';
import { useCallback, useEffect, useRef, useState } from 'react';

import { agentSkillService } from '@/services/skill';

const errorMessage = (error: unknown) => (error instanceof Error ? error.message : String(error));

/**
 * The owner's sync tokens: the list, minting (which reveals a plaintext token
 * once, in memory only) and revocation. The minted token is component state,
 * never persisted, so leaving or reloading the view forgets it.
 */
export const useGitSyncCredentials = () => {
  const [credentials, setCredentials] = useState<SkillSyncCredentialSummary[]>([]);
  const [deleteError, setDeleteError] = useState<string>();
  const [deletingIds, setDeletingIds] = useState<string[]>([]);
  const [error, setError] = useState<string>();
  const [loading, setLoading] = useState(true);
  const [minted, setMinted] = useState<MintedSkillSyncCredential>();
  const [mintError, setMintError] = useState<string>();
  const [minting, setMinting] = useState(false);
  const [revokeError, setRevokeError] = useState<string>();
  const [revokingIds, setRevokingIds] = useState<string[]>([]);
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  const refresh = useCallback(async () => {
    setLoading(true);
    setError(undefined);
    try {
      const rows = await agentSkillService.listSyncCredentials();
      if (alive.current) setCredentials(rows);
      return rows;
    } catch (loadError) {
      if (alive.current) setError(errorMessage(loadError));
      return undefined;
    } finally {
      if (alive.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  const mint = useCallback(
    async (label: string) => {
      const trimmed = label.trim();
      if (!trimmed || minting) return undefined;

      setMinting(true);
      setMintError(undefined);
      try {
        const result = await agentSkillService.mintSyncCredential({ label: trimmed });
        if (alive.current) {
          setMinted(result);
          await refresh();
        }
        return result;
      } catch (mintFailure) {
        if (alive.current) setMintError(errorMessage(mintFailure));
        return undefined;
      } finally {
        if (alive.current) setMinting(false);
      }
    },
    [minting, refresh],
  );

  const revoke = useCallback(
    async (id: string) => {
      setRevokeError(undefined);
      setRevokingIds((ids) => (ids.includes(id) ? ids : [...ids, id]));
      try {
        await agentSkillService.revokeSyncCredential({ id });
        await refresh();
        return true;
      } catch (revokeFailure) {
        if (alive.current) setRevokeError(errorMessage(revokeFailure));
        return false;
      } finally {
        if (alive.current) setRevokingIds((ids) => ids.filter((item) => item !== id));
      }
    },
    [refresh],
  );

  const deleteCredential = useCallback(
    async (id: string) => {
      setDeleteError(undefined);
      setDeletingIds((ids) => (ids.includes(id) ? ids : [...ids, id]));
      try {
        const result = await agentSkillService.deleteSyncCredential({ id });
        await refresh();
        return result.deleted;
      } catch (deleteFailure) {
        if (alive.current) setDeleteError(errorMessage(deleteFailure));
        return false;
      } finally {
        if (alive.current) setDeletingIds((ids) => ids.filter((item) => item !== id));
      }
    },
    [refresh],
  );

  const dismissMinted = useCallback(() => setMinted(undefined), []);

  return {
    credentials,
    deleteCredential,
    deleteError,
    deletingIds,
    dismissMinted,
    error,
    loading,
    mint,
    minted,
    mintError,
    minting,
    refresh,
    revoke,
    revokeError,
    revokingIds,
  };
};

export type GitSyncCredentialsState = ReturnType<typeof useGitSyncCredentials>;
