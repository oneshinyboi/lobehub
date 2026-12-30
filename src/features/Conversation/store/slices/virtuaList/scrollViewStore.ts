import { useCallback, useSyncExternalStore } from 'react';

export interface ScrollViewState {
  atBottom: boolean;
  autoScrollDetached: boolean;
  isScrolling: boolean;
}

export interface ScrollViewStore {
  getInitialSnapshot: () => ScrollViewState;
  getSnapshot: () => ScrollViewState;
  reset: () => void;
  subscribe: (listener: () => void) => () => void;
  syncContext: (contextKey: string) => void;
  update: (patch: Partial<ScrollViewState>) => boolean;
}

const DEFAULT_SCROLL_VIEW_STATE: ScrollViewState = {
  atBottom: true,
  autoScrollDetached: false,
  isScrolling: false,
};

/**
 * Scroll-transient state lives off the conversation store so a scroll tick
 * updates only the few components that read it. Publishing these values on
 * the conversation store woke every selector in the app (and re-ran its
 * whole-transcript selectors) several times per scroll gesture.
 */
export const createScrollViewStore = (): ScrollViewStore => {
  let snapshot: ScrollViewState = DEFAULT_SCROLL_VIEW_STATE;
  let contextKey: string | undefined;
  const listeners = new Set<() => void>();

  const emit = () => {
    for (const listener of listeners) listener();
  };

  const isDefault = () =>
    snapshot.atBottom === DEFAULT_SCROLL_VIEW_STATE.atBottom &&
    snapshot.autoScrollDetached === DEFAULT_SCROLL_VIEW_STATE.autoScrollDetached &&
    snapshot.isScrolling === DEFAULT_SCROLL_VIEW_STATE.isScrolling;

  return {
    getInitialSnapshot: () => DEFAULT_SCROLL_VIEW_STATE,
    getSnapshot: () => snapshot,
    reset: () => {
      if (isDefault()) return;
      snapshot = DEFAULT_SCROLL_VIEW_STATE;
      emit();
    },
    subscribe: (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    syncContext: (nextContextKey) => {
      if (contextKey === nextContextKey) return;
      const hadContext = contextKey !== undefined;
      contextKey = nextContextKey;
      if (!hadContext || isDefault()) return;
      snapshot = DEFAULT_SCROLL_VIEW_STATE;
      emit();
    },
    update: (patch) => {
      let changed = false;
      const next = { ...snapshot };
      if (patch.atBottom !== undefined && patch.atBottom !== snapshot.atBottom) {
        next.atBottom = patch.atBottom;
        changed = true;
      }
      if (
        patch.autoScrollDetached !== undefined &&
        patch.autoScrollDetached !== snapshot.autoScrollDetached
      ) {
        next.autoScrollDetached = patch.autoScrollDetached;
        changed = true;
      }
      if (patch.isScrolling !== undefined && patch.isScrolling !== snapshot.isScrolling) {
        next.isScrolling = patch.isScrolling;
        changed = true;
      }
      if (!changed) return false;
      snapshot = next;
      emit();
      return true;
    },
  };
};

interface ScrollViewStoreOwner {
  getState: () => { scrollViewStore?: ScrollViewStore };
}

export const getScrollViewStore = (owner: ScrollViewStoreOwner): ScrollViewStore => {
  const store = owner.getState().scrollViewStore;
  if (!store) throw new Error('Conversation scroll view store is not registered');
  return store;
};

export const useScrollViewSnapshot = (owner: ScrollViewStoreOwner): ScrollViewState => {
  const store = getScrollViewStore(owner);
  return useSyncExternalStore(store.subscribe, store.getSnapshot, store.getInitialSnapshot);
};

export const useScrollViewField = <K extends keyof ScrollViewState>(
  owner: ScrollViewStoreOwner,
  field: K,
): ScrollViewState[K] => {
  const store = getScrollViewStore(owner);
  const getSnapshot = useCallback(() => store.getSnapshot()[field], [field, store]);
  const getServerSnapshot = useCallback(() => store.getInitialSnapshot()[field], [field, store]);
  return useSyncExternalStore(store.subscribe, getSnapshot, getServerSnapshot);
};

/** Subscribe to a derived primitive so unrelated scroll field changes don't render. */
export const useScrollViewSelector = <T>(
  owner: ScrollViewStoreOwner,
  selector: (state: ScrollViewState) => T,
): T => {
  const store = getScrollViewStore(owner);
  return useSyncExternalStore(
    store.subscribe,
    () => selector(store.getSnapshot()),
    () => selector(store.getInitialSnapshot()),
  );
};
