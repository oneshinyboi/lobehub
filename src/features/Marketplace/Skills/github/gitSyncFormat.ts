/** The endpoint a repository's GitHub Action posts push events to. */
export const GIT_SYNC_ENDPOINT = 'POST /api/webhooks/skills/github';

/** The commit a delivery tried, shortened for the row. */
export const shortCommit = (commit: string) => commit.slice(0, 7);

export const formatGitSyncTime = (value: Date | string | null | undefined): string => {
  if (!value) return '';
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);

  return date.toLocaleString();
};
