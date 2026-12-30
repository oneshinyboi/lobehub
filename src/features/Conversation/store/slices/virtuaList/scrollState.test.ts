import { describe, expect, it, vi } from 'vitest';

import { createStore } from '../../index';

const createTestStore = () =>
  createStore({ context: { agentId: 'agent', threadId: null, topicId: null } });

describe('setScrollState', () => {
  it('does not notify subscribers when every reported value matches the current state', () => {
    // Scroll handlers call this on every scroll event; publishing equal values
    // woke every subscriber and re-ran their selectors for nothing.
    const store = createTestStore();
    const listener = vi.fn();
    const unsubscribe = store.subscribe(listener);

    store.getState().setScrollState({
      atBottom: true,
      autoScrollDetached: false,
      isScrolling: false,
    });

    expect(listener).not.toHaveBeenCalled();
    unsubscribe();
  });

  it('ignores fields left undefined by a partial update', () => {
    const store = createTestStore();
    const listener = vi.fn();
    const unsubscribe = store.subscribe(listener);

    store.getState().setScrollState({ isScrolling: undefined, atBottom: true });

    expect(listener).not.toHaveBeenCalled();
    expect(store.getState().atBottom).toBe(true);
    unsubscribe();
  });

  it('publishes only changed fields and notifies once', () => {
    const store = createTestStore();
    const listener = vi.fn();
    const unsubscribe = store.subscribe(listener);

    store.getState().setScrollState({ atBottom: false, isScrolling: false });

    expect(listener).toHaveBeenCalledTimes(1);
    expect(store.getState().atBottom).toBe(false);
    expect(store.getState().isScrolling).toBe(false);
    unsubscribe();
  });

  it('publishes activeIndex together with scroll state in one notification', () => {
    const store = createTestStore();
    const listener = vi.fn();
    const unsubscribe = store.subscribe(listener);

    store.getState().setScrollState({
      activeIndex: 4,
      atBottom: false,
      autoScrollDetached: true,
    });

    expect(listener).toHaveBeenCalledTimes(1);
    expect(store.getState().activeIndex).toBe(4);
    expect(store.getState().atBottom).toBe(false);
    expect(store.getState().autoScrollDetached).toBe(true);

    // Re-reporting the same combined tick is a no-op.
    store.getState().setScrollState({
      activeIndex: 4,
      atBottom: false,
      autoScrollDetached: true,
    });
    expect(listener).toHaveBeenCalledTimes(1);
    unsubscribe();
  });

  it('does not re-issue an identical update on repeated scroll input', () => {
    // Wheel/pointer input calls markUserScrolling on every event while the list
    // is already scrolling; only the first one may write to the store.
    const store = createTestStore();
    const listener = vi.fn();
    const unsubscribe = store.subscribe(listener);

    store.getState().setScrollState({ isScrolling: true });
    store.getState().setScrollState({ isScrolling: true });
    store.getState().setScrollState({ isScrolling: true });

    expect(listener).toHaveBeenCalledTimes(1);
    expect(store.getState().isScrolling).toBe(true);

    store.getState().setScrollState({ isScrolling: false });
    store.getState().setScrollState({ isScrolling: false });

    expect(listener).toHaveBeenCalledTimes(2);
    expect(store.getState().isScrolling).toBe(false);
    unsubscribe();
  });
});
