import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { createFollowScroll, isScrollerAtBottom } from './followScroll';

const makeScroller = (metrics: { clientHeight: number; scrollHeight: number; scrollTop: number }) =>
  metrics as unknown as HTMLElement;

describe('createFollowScroll', () => {
  let frames: Array<FrameRequestCallback>;
  let nextId: number;

  beforeEach(() => {
    frames = [];
    nextId = 1;
    vi.stubGlobal('requestAnimationFrame', (callback: FrameRequestCallback) => {
      frames.push(callback);
      return nextId++;
    });
    vi.stubGlobal('cancelAnimationFrame', (id: number) => {
      frames[id - 1] = () => {};
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const flushFrames = () => {
    const pending = frames;
    frames = [];
    for (const frame of pending) frame(0);
  };

  it('coalesces several requests into one scroll per frame', () => {
    const scrollToBottom = vi.fn();
    const follow = createFollowScroll({
      getScroller: () => makeScroller({ clientHeight: 500, scrollHeight: 2000, scrollTop: 1200 }),
      scrollToBottom,
      shouldFollow: () => true,
    });

    follow.schedule();
    follow.schedule();
    follow.schedule();

    expect(frames).toHaveLength(1);
    expect(scrollToBottom).not.toHaveBeenCalled();

    flushFrames();
    expect(scrollToBottom).toHaveBeenCalledTimes(1);
    expect(scrollToBottom).toHaveBeenCalledWith(false);

    // The next frame can schedule again.
    follow.schedule();
    flushFrames();
    expect(scrollToBottom).toHaveBeenCalledTimes(2);
  });

  it('skips the scroll work when the scroller is already at the bottom', () => {
    const scrollToBottom = vi.fn();
    const follow = createFollowScroll({
      getScroller: () => makeScroller({ clientHeight: 500, scrollHeight: 2000, scrollTop: 1500 }),
      scrollToBottom,
      shouldFollow: () => true,
    });

    follow.schedule();
    flushFrames();

    expect(scrollToBottom).not.toHaveBeenCalled();
  });

  it('does not scroll after the user scrolled away', () => {
    const scrollToBottom = vi.fn();
    let shouldFollow = true;
    const follow = createFollowScroll({
      getScroller: () => makeScroller({ clientHeight: 500, scrollHeight: 2000, scrollTop: 1200 }),
      scrollToBottom,
      shouldFollow: () => shouldFollow,
    });

    follow.schedule();
    shouldFollow = false;
    flushFrames();

    expect(scrollToBottom).not.toHaveBeenCalled();
  });

  it('cancels a pending frame without scrolling', () => {
    const scrollToBottom = vi.fn();
    const follow = createFollowScroll({
      getScroller: () => makeScroller({ clientHeight: 500, scrollHeight: 2000, scrollTop: 1200 }),
      scrollToBottom,
      shouldFollow: () => true,
    });

    follow.schedule();
    follow.cancel();
    flushFrames();

    expect(scrollToBottom).not.toHaveBeenCalled();
  });

  it('treats offsets within a pixel of the end as bottom', () => {
    expect(
      isScrollerAtBottom(makeScroller({ clientHeight: 500, scrollHeight: 2000, scrollTop: 1500 })),
    ).toBe(true);
    expect(
      isScrollerAtBottom(makeScroller({ clientHeight: 500, scrollHeight: 2000, scrollTop: 1498 })),
    ).toBe(false);
  });
});
