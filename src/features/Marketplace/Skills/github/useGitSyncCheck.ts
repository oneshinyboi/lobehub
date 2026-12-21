import type { SkillSyncCheckSummary } from '@lobechat/types';
import { useCallback, useEffect, useRef, useState } from 'react';

import { agentSkillService } from '@/services/skill';

const errorMessage = (error: unknown) => (error instanceof Error ? error.message : String(error));

/**
 * The manual "Check for changes now" action: one catch-up check across every
 * tracked repository + branch. Never runs on mount; after a successful check
 * it awaits `onSettled` (the page refreshes the delivery list there).
 */
export const useGitSyncCheck = (onSettled?: () => unknown) => {
  const [checking, setChecking] = useState(false);
  const [error, setError] = useState<string>();
  const [result, setResult] = useState<SkillSyncCheckSummary>();
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
    };
  }, []);

  const check = useCallback(async () => {
    setChecking(true);
    setError(undefined);
    setResult(undefined);
    try {
      const summary = await agentSkillService.checkSyncNow();
      if (alive.current) setResult(summary);
      await onSettled?.();
      return summary;
    } catch (checkError) {
      if (alive.current) setError(errorMessage(checkError));
      return undefined;
    } finally {
      if (alive.current) setChecking(false);
    }
  }, [onSettled]);

  return { check, checking, error, result };
};

export type GitSyncCheckState = ReturnType<typeof useGitSyncCheck>;
