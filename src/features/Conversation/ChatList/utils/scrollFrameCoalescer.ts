/**
 * Coalesces repeated work into at most one animation frame. Scroll events can
 * fire more than once between paints (wheel plus a layout correction), and
 * running the scroll handler for every event repeats the same index lookups
 * and state writes. Scheduling through this holds a single rAF callback until
 * the frame runs; `flush` runs a pending callback immediately when a caller
 * needs the final state synchronously.
 */
export interface FrameCoalescer {
  cancel: () => void;
  flush: () => void;
  isPending: () => boolean;
  schedule: () => void;
}

export interface FrameCoalescerEnvironment {
  cancelAnimationFrame?: (handle: number) => void;
  requestAnimationFrame?: (callback: FrameRequestCallback) => number;
}

export const createFrameCoalescer = (
  run: () => void,
  env?: FrameCoalescerEnvironment,
): FrameCoalescer => {
  let handle: null | number = null;

  const request =
    env?.requestAnimationFrame ??
    (typeof globalThis.requestAnimationFrame === 'function'
      ? globalThis.requestAnimationFrame.bind(globalThis)
      : undefined);
  const cancelRequest =
    env?.cancelAnimationFrame ??
    (typeof globalThis.cancelAnimationFrame === 'function'
      ? globalThis.cancelAnimationFrame.bind(globalThis)
      : undefined);

  const fire = () => {
    handle = null;
    run();
  };

  return {
    cancel: () => {
      if (handle === null) return;
      cancelRequest?.(handle);
      handle = null;
    },
    flush: () => {
      if (handle === null) return;
      cancelRequest?.(handle);
      handle = null;
      run();
    },
    isPending: () => handle !== null,
    schedule: () => {
      if (handle !== null) return;
      if (!request) {
        run();
        return;
      }
      handle = request(() => {
        fire();
      });
    },
  };
};
