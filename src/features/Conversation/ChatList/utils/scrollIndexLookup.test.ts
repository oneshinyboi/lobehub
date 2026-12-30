import { describe, expect, it, vi } from 'vitest';

import {
  createScrollIndexLookup,
  getScrollDirection,
  type ScrollIndexSource,
} from './scrollIndexLookup';

const createSource = (overrides: Partial<ScrollIndexSource> = {}) => {
  const findItemIndex = vi.fn((offset: number) => Math.floor(offset / 100));
  const getItemOffset = vi.fn((row: number) => row * 100);
  const source: ScrollIndexSource = {
    findItemIndex,
    getItemOffset,
    scrollOffset: 350,
    scrollSize: 5000,
    viewportSize: 800,
    ...overrides,
  };
  return { findItemIndex, getItemOffset, source };
};

describe('createScrollIndexLookup', () => {
  it('reads scroll metrics from the source once', () => {
    const { source } = createSource();
    let scrollOffsetReads = 0;
    let scrollSizeReads = 0;
    let viewportReads = 0;
    const measured = {
      ...source,
      get scrollOffset() {
        scrollOffsetReads += 1;
        return source.scrollOffset;
      },
      get scrollSize() {
        scrollSizeReads += 1;
        return source.scrollSize;
      },
      get viewportSize() {
        viewportReads += 1;
        return source.viewportSize;
      },
    };

    const lookup = createScrollIndexLookup(measured);

    expect(lookup.metrics).toEqual({
      scrollOffset: 350,
      scrollSize: 5000,
      viewportSize: 800,
    });
    expect(scrollOffsetReads).toBe(1);
    expect(scrollSizeReads).toBe(1);
    expect(viewportReads).toBe(1);
  });

  it('shares one row search across keep-window, active and anchor offsets', () => {
    const { findItemIndex, source } = createSource();
    const lookup = createScrollIndexLookup(source);

    // Keep-window down bound, active row near the top, reading anchor at top.
    expect(lookup.rowAt(350)).toBe(3);
    expect(lookup.rowAt(350 + 800 + 100)).toBe(12);
    expect(lookup.rowAt(350 + 800 * 0.25)).toBe(5);
    expect(lookup.rowAt(350)).toBe(3);

    expect(findItemIndex).toHaveBeenCalledTimes(3);
  });

  it('reuses the item offset for the reading anchor and scroll persistence', () => {
    const { getItemOffset, source } = createSource();
    const lookup = createScrollIndexLookup(source);

    expect(lookup.itemOffset(3)).toBe(300);
    expect(lookup.itemOffset(3)).toBe(300);

    expect(getItemOffset).toHaveBeenCalledTimes(1);
  });
});

describe('getScrollDirection', () => {
  it('maps offset movement onto keep-window directions', () => {
    expect(getScrollDirection(null, 0)).toBe('none');
    expect(getScrollDirection(null, 10)).toBe('down');
    expect(getScrollDirection(100, 50)).toBe('up');
    expect(getScrollDirection(100, 150)).toBe('down');
    expect(getScrollDirection(100, 100)).toBe('none');
  });
});
