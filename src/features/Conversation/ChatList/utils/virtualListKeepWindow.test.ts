import { describe, expect, it } from 'vitest';

import {
  type KeepWindow,
  keepWindowMaxRows,
  nextKeepWindow,
  resolveKeepWindow,
} from './virtualListKeepWindow';

// Row offsets of a list whose rows have different heights.
const ROW_OFFSETS = [0, 100, 300, 800, 1200, 1600];
const findRowAtOffset = (offset: number) => {
  let row = 0;
  for (let i = 0; i < ROW_OFFSETS.length; i++) {
    if (ROW_OFFSETS[i] <= offset) row = i;
  }
  return row;
};

describe('resolveKeepWindow', () => {
  it('buffers below the viewport when scrolling down', () => {
    const window = resolveKeepWindow(findRowAtOffset, {
      bufferSize: 400,
      direction: 'down',
      scrollOffset: 500,
      totalRows: ROW_OFFSETS.length,
      viewportSize: 400,
    });

    // Top = 500 -> row 2; bottom = 500 + 400 + 400 = 1300 -> row 4.
    expect(window).toEqual({ end: 4, start: 2 });
  });

  it('buffers above the viewport when scrolling up', () => {
    const window = resolveKeepWindow(findRowAtOffset, {
      bufferSize: 400,
      direction: 'up',
      scrollOffset: 500,
      totalRows: ROW_OFFSETS.length,
      viewportSize: 400,
    });

    // Top = 500 - 400 = 100 -> row 1; bottom = 900 -> row 3.
    expect(window).toEqual({ end: 3, start: 1 });
  });

  it('buffers both sides while idle', () => {
    const window = resolveKeepWindow(findRowAtOffset, {
      bufferSize: 400,
      direction: 'none',
      scrollOffset: 500,
      totalRows: ROW_OFFSETS.length,
      viewportSize: 400,
    });

    // Top = 100 -> row 1; bottom = 1300 -> row 4.
    expect(window).toEqual({ end: 4, start: 1 });
  });

  it('uses the buffer length separately from the viewport height', () => {
    // Virtua buffers by the window height, which is taller than the scroll
    // viewport: the desired window must cover that whole buffer or rows it
    // mounts sit outside the kept window and unmount on the next reversal.
    const window = resolveKeepWindow(findRowAtOffset, {
      bufferSize: 600,
      direction: 'up',
      scrollOffset: 1000,
      totalRows: ROW_OFFSETS.length,
      viewportSize: 300,
    });

    // Top = 400 -> row 2; bottom = 1300 -> row 4.
    expect(window).toEqual({ end: 4, start: 2 });
  });

  it('clamps the range to the list bounds', () => {
    expect(
      resolveKeepWindow(findRowAtOffset, {
        bufferSize: 400,
        direction: 'down',
        scrollOffset: 0,
        totalRows: 3,
        viewportSize: 400,
      }),
    ).toEqual({ end: 2, start: 0 });

    expect(
      resolveKeepWindow(findRowAtOffset, {
        bufferSize: 400,
        direction: 'up',
        scrollOffset: 1600,
        totalRows: ROW_OFFSETS.length,
        viewportSize: 400,
      }),
    ).toEqual({ end: 5, start: 4 });
  });
});

describe('nextKeepWindow', () => {
  const windowOf = (start: number, end: number): KeepWindow => ({ end, start });

  it('starts from the desired window', () => {
    const desired = windowOf(2, 4);
    expect(nextKeepWindow(null, desired, 12)).toBe(desired);
  });

  it('grows to cover the desired window on either side', () => {
    expect(nextKeepWindow(windowOf(2, 4), windowOf(0, 3), 12)).toEqual(windowOf(0, 4));
    expect(nextKeepWindow(windowOf(2, 4), windowOf(3, 7), 12)).toEqual(windowOf(2, 7));
  });

  it('returns the same object when the desired window is already covered', () => {
    const previous = windowOf(2, 7);

    // Scroll handlers run on every scroll event; an unchanged window must not
    // schedule a React update.
    expect(nextKeepWindow(previous, windowOf(3, 5), 12)).toBe(previous);
  });

  it('recentres once the union would exceed the row cap', () => {
    const desired = windowOf(10, 12);

    // Union would be 0..12 = 13 rows, over the 12-row cap.
    expect(nextKeepWindow(windowOf(0, 9), desired, 12)).toBe(desired);
  });

  it('allows the full cap before recentring', () => {
    // 0..11 is 12 rows — exactly at the cap, so it grows instead of recentring.
    expect(nextKeepWindow(windowOf(0, 8), windowOf(4, 11), 12)).toEqual(windowOf(0, 11));
  });
});

describe('keepWindowMaxRows', () => {
  it('keeps at least enough slack for tall rows', () => {
    expect(keepWindowMaxRows({ end: 3, start: 2 })).toBe(12);
  });

  it('allows twice the desired range for short rows', () => {
    expect(keepWindowMaxRows({ end: 30, start: 1 })).toBe(60);
  });
});
