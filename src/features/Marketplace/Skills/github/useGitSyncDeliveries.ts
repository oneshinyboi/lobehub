import type { SkillSyncDeliverySummary } from '@lobechat/types';
import { useCallback, useEffect, useRef, useState } from 'react';

import { agentSkillService } from '@/services/skill';

const newestFirst = (rows: SkillSyncDeliverySummary[]) =>
  [...rows].sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime());

/** The owner's recent Git sync deliveries, newest first. */
export const useGitSyncDeliveries = () => {
  const [deliveries, setDeliveries] = useState<SkillSyncDeliverySummary[]>([]);
  const [error, setError] = useState<string>();
  const [loading, setLoading] = useState(true);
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
      const rows = await agentSkillService.listSyncDeliveries();
      if (alive.current) setDeliveries(newestFirst(rows));
      return rows;
    } catch (loadError) {
      if (alive.current)
        setError(loadError instanceof Error ? loadError.message : String(loadError));
      return undefined;
    } finally {
      if (alive.current) setLoading(false);
    }
  }, []);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  return { deliveries, error, loading, refresh };
};

export type GitSyncDeliveriesState = ReturnType<typeof useGitSyncDeliveries>;
