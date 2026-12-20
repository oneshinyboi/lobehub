import { useMemo } from 'react';

import { useToolStore } from '@/store/tool';
import { agentSkillsSelectors } from '@/store/tool/selectors';

import { forgejoSkillUrl, githubSkillUrl } from './github/githubInstalled';
import type { SkillSummary } from './SkillRow';

/**
 * The market skills already in the library, as rows. GitHub- and Forgejo-tracked
 * skills are left out: they are listed under From GitHub and From Forgejo instead.
 */
export const useInstalledSkills = () => {
  const useFetchAgentSkills = useToolStore((s) => s.useFetchAgentSkills);
  useFetchAgentSkills(true);
  const installed = useToolStore(agentSkillsSelectors.getMarketAgentSkills);
  return useMemo<SkillSummary[]>(
    () =>
      installed
        .filter((skill) => !githubSkillUrl(skill) && !forgejoSkillUrl(skill))
        .map((skill) => ({
          description: skill.description,
          identifier: skill.identifier,
          name: skill.name,
        })),
    [installed],
  );
};
