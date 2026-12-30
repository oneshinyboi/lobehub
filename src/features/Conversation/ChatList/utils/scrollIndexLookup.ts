import type { ScrollDirection } from './virtualListKeepWindow';

export interface ScrollMetrics {
  scrollOffset: number;
  scrollSize: number;
  viewportSize: number;
}

export interface ScrollIndexSource extends ScrollMetrics {
  findItemIndex: (offset: number) => number;
  getItemOffset: (index: number) => number;
}

/** Row lookup shared by every scroll-driven consumer of one frame's position. */
export interface ScrollIndexLookup {
  itemOffset: (row: number) => number;
  metrics: ScrollMetrics;
  rowAt: (offset: number) => number;
}

/** Virtua row and its top offset, resolved once for reading anchor and persistence. */
export interface ScrollAnchorLookup {
  row: number;
  rowOffset: number;
}

/**
 * Reads the list's scroll metrics once and deduplicates `findItemIndex` /
 * `getItemOffset` calls by argument. Keep-window bounds, the active row and the
 * reading-anchor row all resolve through this one object per tick, so a tick
 * never repeats a binary search for an offset another handler already resolved.
 */
export const createScrollIndexLookup = (source: ScrollIndexSource): ScrollIndexLookup => {
  const metrics: ScrollMetrics = {
    scrollOffset: source.scrollOffset,
    scrollSize: source.scrollSize,
    viewportSize: source.viewportSize,
  };
  const rowCache = new Map<number, number>();
  const offsetCache = new Map<number, number>();

  return {
    itemOffset: (row) => {
      let offset = offsetCache.get(row);
      if (offset === undefined) {
        offset = source.getItemOffset(row);
        offsetCache.set(row, offset);
      }
      return offset;
    },
    metrics,
    rowAt: (offset) => {
      let row = rowCache.get(offset);
      if (row === undefined) {
        row = source.findItemIndex(offset);
        rowCache.set(offset, row);
      }
      return row;
    },
  };
};

export const getScrollDirection = (
  previousOffset: null | number,
  scrollOffset: number,
): ScrollDirection => {
  if (previousOffset === null) return scrollOffset > 0 ? 'down' : 'none';
  if (scrollOffset < previousOffset) return 'up';
  if (scrollOffset > previousOffset) return 'down';
  return 'none';
};
