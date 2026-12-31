/** `--config <json>`: a JSON object deep-merged into the task's config. */
export const parseTaskConfigOption = (
  value: string | undefined,
): Record<string, unknown> | undefined => {
  if (value === undefined) return undefined;
  let parsed: unknown;
  try {
    parsed = JSON.parse(value);
  } catch {
    throw new Error('--config must be valid JSON');
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    throw new Error('--config must be a JSON object');
  }
  return parsed as Record<string, unknown>;
};
