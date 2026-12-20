import type { GitHubSkillCheck } from '@lobechat/types';
import { ActionIcon, Button, DropdownMenu, Icon, Text } from '@lobehub/ui';
import * as stylex from '@stylexjs/stylex';
import { ExternalLinkIcon, MoreHorizontalIcon, Trash2Icon } from 'lucide-react';
import { memo } from 'react';
import { useTranslation } from 'react-i18next';

import type { AgentSkillListItem } from '@/store/tool/slices/agentSkills/projection';

import SkillIcon from '../SkillIcon';
import { useSkillsNav } from '../useSkillsNav';
import { useUninstallLibrarySkill } from '../useUninstallLibrarySkill';
import { forgejoSkillRepo } from './githubInstalled';
import { Row } from './GithubRows';
import { useApplyGithubUpdate, useGithubSkillUpdates } from './useGithubSkillUpdates';

const styles = stylex.create({
  grid: {
    display: 'grid',
    gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    columnGap: 16,
    rowGap: 4,
  },
});

export interface ForgejoSkillItem {
  skill: AgentSkillListItem;
  url: string;
}

/**
 * A skill installed from Forgejo: its repository under the name, and an Update
 * button when Forgejo has a newer version. Its menu opens it on Forgejo or
 * uninstalls it; the row itself opens the import view on its repository URL.
 */
export const ForgejoSkillRow = memo<{
  check?: GitHubSkillCheck;
  onOpen: () => void;
  skill: AgentSkillListItem;
}>(({ check, onOpen, skill }) => {
  const { t } = useTranslation('setting');
  const { error, pending, update } = useApplyGithubUpdate(skill.id, check);
  const { failed: uninstallFailed, removing, uninstall } = useUninstallLibrarySkill(skill.id);
  const repo = forgejoSkillRepo(skill);
  const sourceUrl = skill.manifest?.sourceUrl ?? (repo ? `https://${repo}` : undefined);

  return (
    <Row
      icon={(size) => <SkillIcon size={size} />}
      title={skill.name}
      action={
        <>
          {check?.status === 'update' && (
            <Button loading={pending} variant={'secondary'} onClick={update}>
              {t('market.skills.github.updateOne')}
            </Button>
          )}
          <DropdownMenu
            placement={'bottomRight'}
            items={[
              ...(sourceUrl
                ? [
                    {
                      icon: <Icon icon={ExternalLinkIcon} />,
                      key: 'open',
                      label: t('market.skills.forgejo.openOnForgejo'),
                      onClick: () => window.open(sourceUrl, '_blank', 'noopener,noreferrer'),
                    },
                  ]
                : []),
              {
                danger: true,
                icon: <Icon icon={Trash2Icon} />,
                key: 'uninstall',
                label: t('market.skills.uninstall'),
                onClick: () => void uninstall(),
              },
            ]}
          >
            <ActionIcon icon={MoreHorizontalIcon} loading={removing} />
          </DropdownMenu>
        </>
      }
      subtitle={
        <Text ellipsis fontSize={12} type={error || uninstallFailed ? 'danger' : 'secondary'}>
          {uninstallFailed
            ? t('market.skills.uninstallFailed')
            : error
              ? t('market.skills.github.updateFailed')
              : [repo, skill.description].filter(Boolean).join(' · ')}
        </Text>
      }
      onOpen={onOpen}
    />
  );
});

ForgejoSkillRow.displayName = 'MarketForgejoSkillRow';

/**
 * The installed Forgejo skills as rows. Opening the group checks Forgejo once for
 * newer versions; a row with one offers Update.
 */
export const InstalledForgejoSkills = memo<{ items: ForgejoSkillItem[] }>(({ items }) => {
  const { setGithubUrl } = useSkillsNav();
  const { data: checks } = useGithubSkillUpdates(items.length > 0);
  return (
    <div {...stylex.props(styles.grid)}>
      {items.map(({ skill, url }) => (
        <ForgejoSkillRow
          check={checks?.[skill.id]}
          key={skill.id}
          skill={skill}
          onOpen={() => setGithubUrl(url)}
        />
      ))}
    </div>
  );
});

InstalledForgejoSkills.displayName = 'MarketInstalledForgejoSkills';
