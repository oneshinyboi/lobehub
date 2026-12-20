import type { SkillSyncDeliveryStatus, SkillSyncDeliverySummary } from '@lobechat/types';
import { SKILL_SYNC_DELIVERY_STATUSES } from '@lobechat/types';

/** The endpoint a repository's GitHub Action posts push events to. */
export const GIT_SYNC_ENDPOINT = 'POST /api/webhooks/skills/github';

/** The endpoint a Forgejo repository's push webhook posts events to. */
export const GIT_SYNC_FORGEJO_ENDPOINT = 'POST /api/webhooks/skills/forgejo';

/** The commit a delivery tried, shortened for the row. */
export const shortCommit = (commit: string) => commit.slice(0, 7);

export const formatGitSyncTime = (value: Date | string | null | undefined): string => {
  if (!value) return '';
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);

  return date.toLocaleString();
};

export interface GitSyncDeliveryStatusCount {
  count: number;
  status: SkillSyncDeliveryStatus;
}

/** One push's deliveries: every row sharing a repo, ref and commit. */
export interface GitSyncDeliveryGroup {
  commit: string;
  deliveries: SkillSyncDeliverySummary[];
  newestAt: Date;
  ref: string;
  repo: string;
  /** Counts of the statuses present, in SKILL_SYNC_DELIVERY_STATUSES order. */
  statusCounts: GitSyncDeliveryStatusCount[];
}

const timestamp = (value: Date | string): number => {
  const date = value instanceof Date ? value : new Date(value);
  const time = date.getTime();

  return Number.isNaN(time) ? 0 : time;
};

const countStatuses = (deliveries: SkillSyncDeliverySummary[]): GitSyncDeliveryStatusCount[] => {
  const counts = new Map<SkillSyncDeliveryStatus, number>();
  for (const delivery of deliveries) {
    counts.set(delivery.status, (counts.get(delivery.status) ?? 0) + 1);
  }

  return SKILL_SYNC_DELIVERY_STATUSES.flatMap((status) => {
    const count = counts.get(status);

    return count ? [{ count, status }] : [];
  });
};

/**
 * Groups deliveries by push — `(repo, ref, commit)` — keeping every delivery row.
 * Groups are ordered by their newest delivery (newest first); rows inside a
 * group keep the order they were received in.
 */
export const groupDeliveriesByPush = (
  deliveries: SkillSyncDeliverySummary[],
): GitSyncDeliveryGroup[] => {
  const pushes = new Map<string, SkillSyncDeliverySummary[]>();

  for (const delivery of deliveries) {
    const key = JSON.stringify([delivery.repo, delivery.ref, delivery.commit]);
    const rows = pushes.get(key);
    if (rows) rows.push(delivery);
    else pushes.set(key, [delivery]);
  }

  return [...pushes.values()]
    .map((rows) => {
      const newest = rows.reduce((latest, row) =>
        timestamp(row.createdAt) > timestamp(latest.createdAt) ? row : latest,
      );

      return {
        commit: newest.commit,
        deliveries: rows,
        newestAt: newest.createdAt,
        ref: newest.ref,
        repo: newest.repo,
        statusCounts: countStatuses(rows),
      };
    })
    .sort((a, b) => timestamp(b.newestAt) - timestamp(a.newestAt));
};
