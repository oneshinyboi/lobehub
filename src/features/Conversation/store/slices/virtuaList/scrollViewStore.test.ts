import { describe, expect, it, vi } from 'vitest';

import { createStore } from '../../index';
import { createScrollViewStore, getScrollViewStore } from './scrollViewStore';

const createTestStore = () =>
  createStore({ context: { agentId: 'agent', threadId: null, topicId: null } });

describe('createScrollViewStore', () => {
  it('notifies only when a view field actually changes', () => {
    const store = createScrollViewStore();
    const listener = vi.fn();
    const unsubscribe = store.subscribe(listener);

    expect(store.update({ atBottom: false, autoScrollDetached: true, isScrolling: true })).toBe(
      true,
    );
    expect(listener).toHaveBeenCalledTimes(1);
    expect(store.getSnapshot()).toEqual({
      atBottom: false,
      autoScrollDetached: true,
      isScrolling: true,
    });

    expect(store.update({ atBottom: false, autoScrollDetached: true })).toBe(false);
    expect(listener).toHaveBeenCalledTimes(1);

    store.reset();
    expect(store.getSnapshot()).toEqual({
      atBottom: true,
      autoScrollDetached: false,
      isScrolling: false,
    });
    expect(listener).toHaveBeenCalledTimes(2);

    unsubscribe();
  });

  it('resets only when the conversation context key changes', () => {
    const store = createScrollViewStore();
    store.syncContext('topic-a');
    store.update({ atBottom: false, autoScrollDetached: true });

    store.syncContext('topic-a');
    expect(store.getSnapshot().atBottom).toBe(false);

    store.syncContext('topic-b');
    expect(store.getSnapshot()).toEqual({
      atBottom: true,
      autoScrollDetached: false,
      isScrolling: false,
    });
  });
});

describe('updateScrollViewState', () => {
  it('keeps scroll-only ticks off the conversation store', () => {
    const store = createTestStore();
    const listener = vi.fn();
    const unsubscribe = store.subscribe(listener);
    const viewStore = getScrollViewStore(store);

    store.getState().updateScrollViewState({
      atBottom: false,
      autoScrollDetached: true,
      isScrolling: true,
    });

    expect(listener).not.toHaveBeenCalled();
    expect(viewStore.getSnapshot()).toEqual({
      atBottom: false,
      autoScrollDetached: true,
      isScrolling: true,
    });

    // The active index still belongs to the conversation store because the
    // minimap subscribes to it.
    store.getState().updateScrollViewState({ activeIndex: 3 });
    expect(listener).toHaveBeenCalledTimes(1);
    expect(store.getState().activeIndex).toBe(3);

    store.getState().updateScrollViewState({ activeIndex: 3 });
    expect(listener).toHaveBeenCalledTimes(1);

    store.getState().resetScrollViewState();
    expect(viewStore.getSnapshot().atBottom).toBe(true);
    unsubscribe();
  });
});
