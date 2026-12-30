import { describe, expect, it, vi } from 'vitest';

import { createFrameCoalescer, type FrameCoalescerEnvironment } from './scrollFrameCoalescer';

const manualFrames = () => {
  let nextHandle = 1;
  const callbacks = new Map<number, FrameRequestCallback>();
  const requestAnimationFrame = vi.fn((callback: FrameRequestCallback) => {
    const handle = nextHandle++;
    callbacks.set(handle, callback);
    return handle;
  });
  const cancelAnimationFrame = vi.fn((handle: number) => {
    callbacks.delete(handle);
  });
  const environment: FrameCoalescerEnvironment = { cancelAnimationFrame, requestAnimationFrame };
  const step = (timestamp = 16) => {
    const pending = [...callbacks.entries()];
    callbacks.clear();
    for (const [, callback] of pending) callback(timestamp);
  };
  return { callbacks, cancelAnimationFrame, environment, requestAnimationFrame, step };
};

describe('createFrameCoalescer', () => {
  it('runs many schedules once in the next animation frame', () => {
    const frames = manualFrames();
    const run = vi.fn();
    const coalescer = createFrameCoalescer(run, frames.environment);

    coalescer.schedule();
    coalescer.schedule();
    coalescer.schedule();

    expect(frames.requestAnimationFrame).toHaveBeenCalledTimes(1);
    expect(run).not.toHaveBeenCalled();
    expect(coalescer.isPending()).toBe(true);

    frames.step();
    expect(run).toHaveBeenCalledTimes(1);
    expect(coalescer.isPending()).toBe(false);

    // A new tick can schedule the following frame again.
    coalescer.schedule();
    expect(frames.requestAnimationFrame).toHaveBeenCalledTimes(2);
    frames.step();
    expect(run).toHaveBeenCalledTimes(2);
  });

  it('cancels a pending callback so it never runs', () => {
    const frames = manualFrames();
    const run = vi.fn();
    const coalescer = createFrameCoalescer(run, frames.environment);

    coalescer.schedule();
    const [handle] = [...frames.callbacks.keys()];
    coalescer.cancel();

    expect(frames.cancelAnimationFrame).toHaveBeenCalledWith(handle);
    expect(coalescer.isPending()).toBe(false);
    frames.step();
    expect(run).not.toHaveBeenCalled();
  });

  it('flushes a pending callback immediately and clears the frame', () => {
    const frames = manualFrames();
    const run = vi.fn();
    const coalescer = createFrameCoalescer(run, frames.environment);

    coalescer.schedule();
    coalescer.flush();

    expect(run).toHaveBeenCalledTimes(1);
    expect(coalescer.isPending()).toBe(false);
    frames.step();
    expect(run).toHaveBeenCalledTimes(1);
  });

  it('runs synchronously when animation frames are unavailable', () => {
    vi.stubGlobal('requestAnimationFrame', undefined);
    vi.stubGlobal('cancelAnimationFrame', undefined);
    try {
      const run = vi.fn();
      const coalescer = createFrameCoalescer(run);

      coalescer.schedule();
      expect(run).toHaveBeenCalledTimes(1);
      expect(coalescer.isPending()).toBe(false);
    } finally {
      vi.unstubAllGlobals();
    }
  });
});
