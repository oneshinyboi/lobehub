/**
 * Rows kept mounted around the virtual list viewport.
 *
 * Virtua only buffers on the side the scroll is heading toward, and drops the
 * buffer on the other side. Alternating direction therefore unmounts and
 * remounts the same heavy message rows, and every mount/remount re-runs style
 * recalculation for the list. A window that grows as the viewport moves and
 * only recentres once it gets too large keeps those rows mounted across small
 * scrolls and direction reversals, while still bounding how many rows stay
 * mounted during a long scroll.
 */
export interface KeepWindow {
  /** Virtual-list row index of the last kept row, inclusive. */
  end: number;
  /** Virtual-list row index of the first kept row (0 is the leading slot row). */
  start: number;
}

export type ScrollDirection = 'down' | 'none' | 'up';

const clamp = (value: number, min: number, max: number) => Math.min(Math.max(value, min), max);

/**
 * Resolve the row range virtua's own buffer covers for the current scroll
 * position, so the kept window starts out matching what virtua already mounts
 * instead of pre-mounting extra rows. `findRowAtOffset` maps a px offset in the
 * list to a row index (virtua's `findItemIndex`).
 *
 * - `down`: the viewport plus the buffer below it.
 * - `up`: the buffer above the viewport plus the viewport itself.
 * - `none`: symmetric, like virtua's idle range.
 */
export const resolveKeepWindow = (
  findRowAtOffset: (offset: number) => number,
  {
    bufferSize,
    direction,
    scrollOffset,
    totalRows,
    viewportSize,
  }: {
    bufferSize: number;
    direction: ScrollDirection;
    scrollOffset: number;
    totalRows: number;
    viewportSize: number;
  },
): KeepWindow => {
  const maxRow = Math.max(totalRows - 1, 0);
  const topOffset = direction === 'down' ? scrollOffset : Math.max(0, scrollOffset - bufferSize);
  const bottomOffset =
    direction === 'up' ? scrollOffset + viewportSize : scrollOffset + viewportSize + bufferSize;
  const first = clamp(findRowAtOffset(topOffset), 0, maxRow);
  const last = clamp(findRowAtOffset(bottomOffset), 0, maxRow);

  return first <= last ? { end: last, start: first } : { end: first, start: last };
};

/**
 * Grow a window toward the desired range, keeping the previous object when the
 * desired range is already covered so scroll events that do not change the
 * window schedule no render. Once the union would exceed `maxRows`, recentre on
 * the desired range instead of letting the kept rows grow without bound.
 */
export const nextKeepWindow = (
  previous: KeepWindow | null,
  desired: KeepWindow,
  maxRows: number,
): KeepWindow => {
  if (!previous) return desired;

  const start = Math.min(previous.start, desired.start);
  const end = Math.max(previous.end, desired.end);

  if (end - start + 1 > maxRows) return desired;
  if (start === previous.start && end === previous.end) return previous;

  return { end, start };
};

/**
 * How many rows the keep window may cover before it recentres. A tall-row
 * conversation has a small desired range, so the floor keeps a few rows of
 * slack; short rows get twice the viewport range, which is enough to cover a
 * direction reversal without dropping rows.
 */
export const keepWindowMaxRows = (desired: KeepWindow) => {
  const desiredRows = desired.end - desired.start + 1;

  return Math.max(12, desiredRows * 2);
};
