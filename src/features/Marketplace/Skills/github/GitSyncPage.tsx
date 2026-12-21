import type { SkillSyncCredentialSummary, SkillSyncDeliveryStatus } from '@lobechat/types';
import {
  Button,
  confirmModal,
  copyToClipboard,
  Flexbox,
  Input,
  Skeleton,
  Tag,
  Text,
} from '@lobehub/ui';
import { cssVar } from '@lobehub/ui/stylex/cssVar.stylex';
import * as stylex from '@stylexjs/stylex';
import { Copy } from 'lucide-react';
import { memo, useState } from 'react';
import { useTranslation } from 'react-i18next';

import BackLink from '../BackLink';
import MarketCard from '../MarketCard';
import {
  formatGitSyncTime,
  GIT_SYNC_ENDPOINT,
  GIT_SYNC_FORGEJO_ENDPOINT,
  groupDeliveriesByPush,
  shortCommit,
} from './gitSyncFormat';
import { type GitSyncCheckState, useGitSyncCheck } from './useGitSyncCheck';
import { type GitSyncCredentialsState, useGitSyncCredentials } from './useGitSyncCredentials';
import { type GitSyncDeliveriesState, useGitSyncDeliveries } from './useGitSyncDeliveries';

const styles = stylex.create({
  code: {
    fontFamily: 'monospace',
    wordBreak: 'break-all',
  },
  group: {
    display: 'flex',
    flexDirection: 'column',
    gap: 4,
    paddingBlock: 10,
    borderBlockStartWidth: { 'default': 1, ':first-child': 0 },
    borderBlockStartStyle: 'solid',
    borderBlockStartColor: cssVar.colorBorderSecondary,
  },
  row: {
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: 12,
    paddingBlock: 10,
    borderBlockStartWidth: { 'default': 1, ':first-child': 0 },
    borderBlockStartStyle: 'solid',
    borderBlockStartColor: cssVar.colorBorderSecondary,
  },
  rowBlock: {
    display: 'flex',
    flexDirection: 'column',
    gap: 4,
    paddingBlock: 6,
    borderBlockStartWidth: { 'default': 1, ':first-child': 0 },
    borderBlockStartStyle: 'solid',
    borderBlockStartColor: cssVar.colorBorderSecondary,
  },
  token: {
    paddingBlock: 10,
    paddingInline: 12,
    borderWidth: 1,
    borderStyle: 'solid',
    borderColor: cssVar.colorBorderSecondary,
    borderRadius: cssVar.borderRadiusSM,
    backgroundColor: cssVar.colorFillTertiary,
  },
});

const STATUS_COLOR: Record<SkillSyncDeliveryStatus, string | undefined> = {
  applied: 'success',
  conflict: 'warning',
  failed: 'error',
  ignored: undefined,
  skipped_local_changes: 'warning',
  unchanged: undefined,
};

const SetupCard = memo(() => {
  const { t } = useTranslation('setting');

  return (
    <MarketCard gap={10}>
      <Text weight={600}>{t('market.skills.gitSync.setup.title')}</Text>
      <Flexbox gap={6}>
        <Text weight={500}>{t('market.skills.gitSync.setup.github')}</Text>
        <Flexbox horizontal align={'center'} gap={8} wrap={'wrap'}>
          <Text type={'secondary'}>{t('market.skills.gitSync.setup.endpoint')}</Text>
          <Text {...stylex.props(styles.code)}>{GIT_SYNC_ENDPOINT}</Text>
        </Flexbox>
        <Flexbox gap={6}>
          <Text>1. {t('market.skills.gitSync.setup.step1')}</Text>
          <Text>2. {t('market.skills.gitSync.setup.step2')}</Text>
        </Flexbox>
      </Flexbox>
      <Flexbox gap={6}>
        <Text weight={500}>{t('market.skills.gitSync.setup.forgejo')}</Text>
        <Flexbox horizontal align={'center'} gap={8} wrap={'wrap'}>
          <Text type={'secondary'}>{t('market.skills.gitSync.setup.endpoint')}</Text>
          <Text {...stylex.props(styles.code)}>{GIT_SYNC_FORGEJO_ENDPOINT}</Text>
        </Flexbox>
        <Flexbox gap={6}>
          <Text>1. {t('market.skills.gitSync.setup.forgejoStep1')}</Text>
          <Text>2. {t('market.skills.gitSync.setup.forgejoStep2')}</Text>
          <Text>3. {t('market.skills.gitSync.setup.forgejoStep3')}</Text>
          <Text>4. {t('market.skills.gitSync.setup.forgejoStep4')}</Text>
        </Flexbox>
      </Flexbox>
    </MarketCard>
  );
});

SetupCard.displayName = 'GitSyncSetupCard';

/** The token is kept only in this mounted view: it is never written anywhere. */
const MintedToken = memo<{ token: string }>(({ token }) => {
  const { t } = useTranslation('setting');
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    await copyToClipboard(token);
    setCopied(true);
  };

  return (
    <div {...stylex.props(styles.token)}>
      <Flexbox gap={6}>
        <Text weight={500}>{t('market.skills.gitSync.minted.title')}</Text>
        <Text {...stylex.props(styles.code)}>{token}</Text>
        <Flexbox horizontal align={'center'} gap={8} wrap={'wrap'}>
          <Button icon={Copy} size={'small'} variant={'secondary'} onClick={() => void copy()}>
            {copied ? t('market.skills.gitSync.copied') : t('market.skills.gitSync.copy')}
          </Button>
          <Text fontSize={12} type={'warning'}>
            {t('market.skills.gitSync.minted.once')}
          </Text>
        </Flexbox>
      </Flexbox>
    </div>
  );
});

MintedToken.displayName = 'GitSyncMintedToken';

const MintCard = memo<{ state: GitSyncCredentialsState }>(({ state }) => {
  const { t } = useTranslation('setting');
  const { mint, minted, mintError, minting } = state;
  const [label, setLabel] = useState('');

  const submit = async () => {
    const trimmed = label.trim();
    if (!trimmed || minting) return;
    const result = await mint(trimmed);
    if (result) setLabel('');
  };

  return (
    <MarketCard gap={10}>
      <Text weight={600}>{t('market.skills.gitSync.mint.title')}</Text>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <Flexbox gap={8}>
          <Flexbox gap={4}>
            <Text fontSize={12} weight={500}>
              {t('market.skills.gitSync.mint.label')}
            </Text>
            <Input
              aria-label={t('market.skills.gitSync.mint.label')}
              placeholder={t('market.skills.gitSync.mint.placeholder')}
              value={label}
              variant={'filled'}
              onChange={(event) => setLabel(event.target.value)}
            />
          </Flexbox>
          <Flexbox horizontal align={'center'} gap={8}>
            <Button
              disabled={!label.trim()}
              htmlType={'submit'}
              loading={minting}
              variant={'primary'}
            >
              {t('market.skills.gitSync.mint.submit')}
            </Button>
          </Flexbox>
        </Flexbox>
      </form>
      {mintError && (
        <Text type={'danger'}>
          {t('market.skills.gitSync.mint.failed')} {mintError}
        </Text>
      )}
      {minted && <MintedToken token={minted.token} />}
    </MarketCard>
  );
});

MintCard.displayName = 'GitSyncMintCard';

const CredentialsCard = memo<{ onDeleted?: () => void; state: GitSyncCredentialsState }>(
  ({ onDeleted, state }) => {
    const { t } = useTranslation('setting');
    const {
      credentials,
      deleteCredential,
      deleteError,
      deletingIds,
      error,
      loading,
      refresh,
      revoke,
      revokeError,
      revokingIds,
    } = state;

    const confirmDelete = (credential: SkillSyncCredentialSummary) => {
      confirmModal({
        content: t('market.skills.gitSync.credentials.deleteConfirmContent'),
        okButtonProps: { danger: true },
        okText: t('market.skills.gitSync.credentials.delete'),
        onOk: async () => {
          const deleted = await deleteCredential(credential.id);
          if (deleted) onDeleted?.();
        },
        title: t('market.skills.gitSync.credentials.deleteConfirmTitle'),
      });
    };

    return (
      <MarketCard gap={10}>
        <Text weight={600}>{t('market.skills.gitSync.credentials.title')}</Text>
        {error && (
          <Flexbox horizontal align={'center'} gap={8} justify={'space-between'}>
            <Text type={'danger'}>
              {t('market.skills.gitSync.credentials.loadFailed')} {error}
            </Text>
            <Button size={'small'} variant={'secondary'} onClick={() => void refresh()}>
              {t('market.skills.gitSync.retry')}
            </Button>
          </Flexbox>
        )}
        {revokeError && (
          <Text type={'danger'}>
            {t('market.skills.gitSync.credentials.revokeFailed')} {revokeError}
          </Text>
        )}
        {deleteError && (
          <Text type={'danger'}>
            {t('market.skills.gitSync.credentials.deleteFailed')} {deleteError}
          </Text>
        )}
        {loading && credentials.length === 0 ? (
          <Skeleton.Text rows={2} />
        ) : credentials.length === 0 ? (
          <Text type={'secondary'}>{t('market.skills.gitSync.empty')}</Text>
        ) : (
          <Flexbox gap={0}>
            {credentials.map((credential) => {
              const revoked = !!credential.revokedAt;
              return (
                <div key={credential.id} {...stylex.props(styles.row)}>
                  <Flexbox flex={1} gap={4}>
                    <Flexbox horizontal align={'center'} gap={8} wrap={'wrap'}>
                      <Text weight={500}>{credential.label}</Text>
                      <Tag color={revoked ? undefined : 'success'} size={'small'}>
                        {revoked
                          ? t('market.skills.gitSync.credentials.revoked')
                          : t('market.skills.gitSync.credentials.active')}
                      </Tag>
                    </Flexbox>
                    <Flexbox horizontal align={'center'} gap={12} wrap={'wrap'}>
                      <Text fontSize={12} type={'secondary'}>
                        {t('market.skills.gitSync.credentials.created')}:{' '}
                        {formatGitSyncTime(credential.createdAt)}
                      </Text>
                      <Text fontSize={12} type={'secondary'}>
                        {t('market.skills.gitSync.credentials.lastUsed')}:{' '}
                        {credential.lastUsedAt
                          ? formatGitSyncTime(credential.lastUsedAt)
                          : t('market.skills.gitSync.credentials.neverUsed')}
                      </Text>
                    </Flexbox>
                  </Flexbox>
                  <Flexbox horizontal align={'center'} gap={8}>
                    {!revoked && (
                      <Button
                        loading={revokingIds.includes(credential.id)}
                        size={'small'}
                        variant={'secondary'}
                        onClick={() => void revoke(credential.id)}
                      >
                        {t('market.skills.gitSync.credentials.revoke')}
                      </Button>
                    )}
                    <Button
                      danger
                      loading={deletingIds.includes(credential.id)}
                      size={'small'}
                      variant={'secondary'}
                      onClick={() => confirmDelete(credential)}
                    >
                      {t('market.skills.gitSync.credentials.delete')}
                    </Button>
                  </Flexbox>
                </div>
              );
            })}
          </Flexbox>
        )}
      </MarketCard>
    );
  },
);

CredentialsCard.displayName = 'GitSyncCredentialsCard';

const DeliveriesCard = memo<{
  check: GitSyncCheckState;
  hasActiveToken: boolean;
  state: GitSyncDeliveriesState;
}>(({ check, hasActiveToken, state }) => {
  const { t } = useTranslation('setting');
  const { deliveries, error, loading, refresh } = state;
  const pushes = groupDeliveriesByPush(deliveries);
  const summary = check.result;
  const failedOutcomes = summary?.outcomes.filter((outcome) => !!outcome.error) ?? [];
  const applied =
    summary?.outcomes.reduce(
      (total, outcome) =>
        total + outcome.deliveries.filter((delivery) => delivery.status === 'applied').length,
      0,
    ) ?? 0;

  return (
    <MarketCard gap={10}>
      <Flexbox horizontal align={'center'} gap={8} justify={'space-between'} wrap={'wrap'}>
        <Text weight={600}>{t('market.skills.gitSync.deliveries.title')}</Text>
        <Flexbox horizontal align={'center'} gap={8} wrap={'wrap'}>
          {!hasActiveToken && (
            <Text fontSize={12} type={'secondary'}>
              {t('market.skills.gitSync.check.needsToken')}
            </Text>
          )}
          <Button
            disabled={!hasActiveToken}
            loading={check.checking}
            size={'small'}
            variant={'secondary'}
            onClick={() => void check.check()}
          >
            {t('market.skills.gitSync.check.button')}
          </Button>
        </Flexbox>
      </Flexbox>
      {check.error && (
        <Text type={'danger'}>
          {t('market.skills.gitSync.check.failed')} {check.error}
        </Text>
      )}
      {summary && summary.checked === 0 && (
        <Text type={'secondary'}>{t('market.skills.gitSync.check.empty')}</Text>
      )}
      {summary && summary.checked > 0 && failedOutcomes.length > 0 && (
        <Flexbox gap={4}>
          {failedOutcomes.map((outcome) => (
            <Text key={`${outcome.repo}:${outcome.ref}`} type={'danger'}>
              {t('market.skills.gitSync.check.repoFailed', {
                error: outcome.error,
                ref: outcome.ref,
                repo: outcome.repo,
              })}
            </Text>
          ))}
        </Flexbox>
      )}
      {summary && summary.checked > 0 && failedOutcomes.length === 0 && applied > 0 && (
        <Text type={'success'}>
          {t('market.skills.gitSync.check.summary', {
            applied,
            repos: summary.checked,
          })}
        </Text>
      )}
      {summary && summary.checked > 0 && failedOutcomes.length === 0 && applied === 0 && (
        <Text type={'secondary'}>
          {t('market.skills.gitSync.check.upToDate', { repos: summary.checked })}
        </Text>
      )}
      {error && (
        <Flexbox horizontal align={'center'} gap={8} justify={'space-between'}>
          <Text type={'danger'}>
            {t('market.skills.gitSync.deliveries.loadFailed')} {error}
          </Text>
          <Button size={'small'} variant={'secondary'} onClick={() => void refresh()}>
            {t('market.skills.gitSync.retry')}
          </Button>
        </Flexbox>
      )}
      {loading && deliveries.length === 0 ? (
        <Skeleton.Text rows={2} />
      ) : deliveries.length === 0 ? (
        <Text type={'secondary'}>{t('market.skills.gitSync.deliveries.empty')}</Text>
      ) : (
        <Flexbox gap={0}>
          {pushes.map((push) => (
            <div
              data-testid={'git-sync-delivery-group'}
              key={`${push.repo}:${push.ref}:${push.commit}`}
              {...stylex.props(styles.group)}
            >
              <Flexbox horizontal align={'center'} gap={8} wrap={'wrap'}>
                <Text weight={500}>{push.repo}</Text>
                <Text type={'secondary'}>{push.ref}</Text>
                <Text title={push.commit} {...stylex.props(styles.code)}>
                  {shortCommit(push.commit)}
                </Text>
                <Text fontSize={12} type={'secondary'}>
                  {formatGitSyncTime(push.newestAt)}
                </Text>
                <Text fontSize={12} type={'secondary'}>
                  {push.statusCounts
                    .map(
                      ({ count, status }) =>
                        `${count} ${t(`market.skills.gitSync.deliveryStatus.${status}`)}`,
                    )
                    .join(' · ')}
                </Text>
              </Flexbox>
              <Flexbox gap={0}>
                {push.deliveries.map((delivery) => (
                  <div
                    data-testid={'git-sync-delivery-row'}
                    key={delivery.id}
                    {...stylex.props(styles.rowBlock)}
                  >
                    <Flexbox horizontal align={'center'} gap={8} wrap={'wrap'}>
                      <Text weight={500}>{delivery.skillName ?? '—'}</Text>
                      <Tag color={STATUS_COLOR[delivery.status]} size={'small'}>
                        {t(`market.skills.gitSync.deliveryStatus.${delivery.status}`)}
                      </Tag>
                    </Flexbox>
                    {delivery.error && (
                      <Text fontSize={12} type={'danger'}>
                        {delivery.error}
                      </Text>
                    )}
                  </div>
                ))}
              </Flexbox>
            </div>
          ))}
        </Flexbox>
      )}
    </MarketCard>
  );
});

DeliveriesCard.displayName = 'GitSyncDeliveriesCard';

/**
 * The Skills page's Git sync view: the endpoint and wiring, token minting and
 * revocation, and the recent push deliveries. Addressed in the URL by the
 * Skills page like the GitHub import view, so reload and Back keep it open.
 */
const GitSyncPage = memo<{ onBack: () => void }>(({ onBack }) => {
  const { t } = useTranslation('setting');
  const credentials = useGitSyncCredentials();
  const deliveries = useGitSyncDeliveries();
  const check = useGitSyncCheck(() => deliveries.refresh());
  const hasActiveToken = credentials.credentials.some((credential) => !credential.revokedAt);

  return (
    <Flexbox gap={20}>
      <Flexbox gap={12}>
        <BackLink onClick={onBack} />
        <Flexbox gap={4}>
          <Text fontSize={20} weight={600}>
            {t('market.skills.gitSync.title')}
          </Text>
          <Text type={'secondary'}>{t('market.skills.gitSync.desc')}</Text>
        </Flexbox>
      </Flexbox>
      <SetupCard />
      <MintCard state={credentials} />
      <CredentialsCard state={credentials} onDeleted={() => void deliveries.refresh()} />
      <DeliveriesCard check={check} hasActiveToken={hasActiveToken} state={deliveries} />
    </Flexbox>
  );
});

GitSyncPage.displayName = 'MarketGitSyncPage';

export default GitSyncPage;
