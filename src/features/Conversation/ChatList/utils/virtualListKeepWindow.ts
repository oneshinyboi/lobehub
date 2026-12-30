import { LEADING_ROWS } from '../constants';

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

/** Pixel bounds of the range virtua buffers for a scroll direction. */
export const getKeepWindowOffsets = ({
  bufferSize,
  direction,
  scrollOffset,
  viewportSize,
}: {
  bufferSize: number;
  direction: ScrollDirection;
  scrollOffset: number;
  viewportSize: number;
}): { bottomOffset: number; topOffset: number } => ({
  bottomOffset:
    direction === 'up' ? scrollOffset + viewportSize : scrollOffset + viewportSize + bufferSize,
  topOffset: direction === 'down' ? scrollOffset : Math.max(0, scrollOffset - bufferSize),
});

/** Build a keep window from already-resolved rows, clamped to the list bounds. */
export const keepWindowFromRows = (
  firstRow: number,
  lastRow: number,
  totalRows: number,
): KeepWindow => {
  const maxRow = Math.max(totalRows - 1, 0);
  const first = clamp(firstRow, 0, maxRow);
  const last = clamp(lastRow, 0, maxRow);

  return first <= last ? { end: last, start: first } : { end: first, start: last };
};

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
  options: {
    bufferSize: number;
    direction: ScrollDirection;
    scrollOffset: number;
    totalRows: number;
    viewportSize: number;
  },
): KeepWindow => {
  const { bottomOffset, topOffset } = getKeepWindowOffsets(options);

  return keepWindowFromRows(
    findRowAtOffset(topOffset),
    findRowAtOffset(bottomOffset),
    options.totalRows,
  );
};

/**
 * Grow a window toward the desired range, keeping the previous object when the
 * desired range is already covered so scroll events that do not change the
 * window schedule no render. Once the union would exceed `maxRows`, slide the
 * window one edge at a time toward the side it is extending, keeping the rows
 * at the far end that still fit. A direction reversal therefore keeps its
 * mounted rows moving instead of dropping the old edge and recentring; a jump
 * with no overlap with the previous window still recenters on the destination.
 */
export const nextKeepWindow = (
  previous: KeepWindow | null,
  desired: KeepWindow,
  maxRows: number,
): KeepWindow => {
  if (!previous) return desired;

  const start = Math.min(previous.start, desired.start);
  const end = Math.max(previous.end, desired.end);

  if (end - start + 1 <= maxRows) {
    if (start === previous.start && end === previous.end) return previous;
    return { end, start };
  }

  const overlaps = desired.start <= previous.end && desired.end >= previous.start;
  const extendsUp = desired.start < previous.start;
  const extendsDown = desired.end > previous.end;

  if (!overlaps || (extendsUp && extendsDown)) return desired;

  if (extendsUp) {
    const nextStart = desired.start;
    return {
      end: Math.max(desired.end, Math.min(previous.end, nextStart + maxRows - 1)),
      start: nextStart,
    };
  }

  if (extendsDown) {
    const nextEnd = desired.end;
    return {
      end: nextEnd,
      start: Math.min(desired.start, Math.max(previous.start, nextEnd - maxRows + 1)),
    };
  }

  return desired;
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

export interface KeepWindowSnapshot {
  firstRowId: string | undefined;
  window: KeepWindow;
}

export interface KeepMountedInputs {
  firstRowId: string | undefined;
  isForward: boolean;
  /** Streaming / selection rows, in message-index space. */
  keepMountedIndices: number[];
  totalRows: number;
  window: KeepWindowSnapshot | null;
}

/**
 * Build virtua's `keepMounted` list: the pinned leading row, the kept scroll
 * window (while its first-row key still matches), streaming/selection rows and
 * the forward footer row. Kept as a plain list so the VList body can hold one
 * stable array and have a scroll tick rewrite it in place without scheduling a
 * React render.
 */
export const buildKeepMountedIndices = ({
  firstRowId,
  isForward,
  keepMountedIndices,
  totalRows,
  window,
}: KeepMountedInputs): number[] => {
  const mounted = new Set<number>([0]);

  if (window && window.firstRowId === firstRowId) {
    const maxRow = totalRows - 1;
    const start = Math.max(LEADING_ROWS, Math.min(window.window.start, maxRow));
    const end = Math.min(window.window.end, maxRow);
    if (start <= end) {
      for (let row = start; row <= end; row += 1) mounted.add(row);
    }
  }

  for (const index of keepMountedIndices) mounted.add(index + LEADING_ROWS);
  if (isForward && totalRows > 0) mounted.add(totalRows - 1);

  return [...mounted].sort((a, b) => a - b);
};

/** Rewrites the stable array prop in place so a tick needs no React render. */
export const writeKeepMountedIndices = (target: number[], inputs: KeepMountedInputs) => {
  const next = buildKeepMountedIndices(inputs);
  target.length = 0;
  for (const row of next) target.push(row);
};
