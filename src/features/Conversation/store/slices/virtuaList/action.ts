import { type StateCreator } from 'zustand';

import { type State } from '../../initialState';
import { type VirtuaScrollMethods, type VisibleItemMetrics } from './initialState';
import { createScrollViewStore, type ScrollViewStore } from './scrollViewStore';

export interface VirtuaListAction {
  /**
   * Register VList scroll methods
   */
  registerVirtuaScrollMethods: (methods: VirtuaScrollMethods | null) => void;

  /**
   * Remove visible item and recalculate active index
   */
  removeVisibleItem: (index: number) => void;

  /**
   * Reset the scroll-transient view state on context switch.
   */
  resetScrollViewState: () => void;

  /**
   * Reset all visible items (on unmount)
   */
  resetVisibleItems: () => void;

  /**
   * Scroll to bottom of the list
   */
  scrollToBottom: (smooth?: boolean) => void;

  /**
   * Scroll to specific index
   */
  scrollToIndex: (
    index: number,
    options?: { align?: 'start' | 'center' | 'end'; smooth?: boolean },
  ) => void;

  /**
   * Scroll to the row that renders a display message
   */
  scrollToMessage: (
    messageId: string,
    options?: { align?: 'start' | 'center' | 'end'; smooth?: boolean },
  ) => void;

  /**
   * Set active index directly (derived from scroll position)
   */
  setActiveIndex: (index: number | null) => void;

  /**
   * Update scroll state (activeIndex, atBottom, autoScrollDetached, isScrolling)
   */
  setScrollState: (state: {
    activeIndex?: number | null;
    atBottom?: boolean;
    autoScrollDetached?: boolean;
    isScrolling?: boolean;
  }) => void;

  /**
   * Reset the scroll-transient view state when the conversation context changes.
   */
  syncScrollViewContext: (contextKey: string) => void;

  /**
   * Update scroll-transient view state, plus activeIndex in the conversation
   * store when it changed. Keeps scroll ticks off the main store when only
   * atBottom / autoScrollDetached / isScrolling changed.
   */
  updateScrollViewState: (state: {
    activeIndex?: number | null;
    atBottom?: boolean;
    autoScrollDetached?: boolean;
    isScrolling?: boolean;
  }) => void;

  /**
   * Upsert visible item metrics and recalculate active index
   */
  upsertVisibleItem: (index: number, metrics: VisibleItemMetrics) => void;
}

/**
 * Recalculate active index based on visible items
 */
const calculateActiveIndex = (visibleItems: Map<number, VisibleItemMetrics>): number | null => {
  if (visibleItems.size === 0) return null;

  let candidate: number | null = null;
  let minTop = Infinity;
  let maxRatio = -Infinity;

  visibleItems.forEach(({ top, ratio }, index) => {
    const shouldUpdate =
      top < minTop ||
      (top === minTop &&
        (ratio > maxRatio || (ratio === maxRatio && index < (candidate ?? Infinity))));

    if (shouldUpdate) {
      candidate = index;
      minTop = top;
      maxRatio = ratio;
    }
  });

  return candidate;
};

export const virtuaListSlice: StateCreator<
  State & VirtuaListAction,
  [],
  [],
  VirtuaListAction & { scrollViewStore: ScrollViewStore }
> = (set, get) => {
  const scrollViewStore = createScrollViewStore();

  return {
    scrollViewStore,
    registerVirtuaScrollMethods: (methods) => {
      set({ virtuaScrollMethods: methods });
    },

    removeVisibleItem: (index) => {
      const { visibleItems } = get();
      if (!visibleItems.has(index)) return;

      const newVisibleItems = new Map(visibleItems);
      newVisibleItems.delete(index);

      const activeIndex = calculateActiveIndex(newVisibleItems);
      set({ activeIndex, visibleItems: newVisibleItems });
    },

    resetVisibleItems: () => {
      set({ activeIndex: null, visibleItems: new Map() });
    },

    resetScrollViewState: () => {
      scrollViewStore.reset();
    },

    syncScrollViewContext: (contextKey) => {
      scrollViewStore.syncContext(contextKey);
    },

    updateScrollViewState: (state) => {
      const { activeIndex, ...viewState } = state;
      scrollViewStore.update(viewState);
      if (activeIndex !== undefined && get().activeIndex !== activeIndex) {
        set({ activeIndex });
      }
    },

    scrollToBottom: (smooth = true) => {
      const { displayMessages, virtuaScrollMethods } = get();
      if (displayMessages.length === 0) return;
      if (!virtuaScrollMethods) return;

      if (!smooth) {
        virtuaScrollMethods.scrollToEnd();
        return;
      }

      // Target the true last item rather than the last message — VList may
      // append trailing items (spacer, SubAgent footer hint) that would
      // otherwise be left below the viewport and keep atBottom = false.
      const totalCount = virtuaScrollMethods.getTotalCount();
      const targetIndex = Math.max(totalCount - 1, displayMessages.length - 1);

      virtuaScrollMethods.scrollToIndex(targetIndex, {
        align: 'end',
        smooth,
      });
    },

    scrollToIndex: (index, options) => {
      const { virtuaScrollMethods } = get();
      virtuaScrollMethods?.scrollToIndex(index, options);
    },

    scrollToMessage: (messageId, options) => {
      get().virtuaScrollMethods?.scrollToMessage(messageId, options);
    },

    setActiveIndex: (index) => {
      // Scroll handlers call this on every scroll event; skipping equal values
      // keeps activeIndex subscribers (minimap) from waking up for nothing.
      if (get().activeIndex === index) return;
      set({ activeIndex: index });
    },

    setScrollState: (state) => {
      const current = get();
      const next: typeof state = {};

      if (state.activeIndex !== undefined && state.activeIndex !== current.activeIndex) {
        next.activeIndex = state.activeIndex;
      }
      if (state.atBottom !== undefined && state.atBottom !== current.atBottom) {
        next.atBottom = state.atBottom;
      }
      if (
        state.autoScrollDetached !== undefined &&
        state.autoScrollDetached !== current.autoScrollDetached
      ) {
        next.autoScrollDetached = state.autoScrollDetached;
      }
      if (state.isScrolling !== undefined && state.isScrolling !== current.isScrolling) {
        next.isScrolling = state.isScrolling;
      }

      // Keep the legacy/main-store view fields in step for consumers that read
      // the conversation store snapshot, while runtime scroll ticks use the
      // lightweight scroll view store instead.
      scrollViewStore.update({
        atBottom: state.atBottom,
        autoScrollDetached: state.autoScrollDetached,
        isScrolling: state.isScrolling,
      });

      if (
        next.activeIndex === undefined &&
        next.atBottom === undefined &&
        next.autoScrollDetached === undefined &&
        next.isScrolling === undefined
      ) {
        return;
      }

      set(next);
    },

    upsertVisibleItem: (index, metrics) => {
      const { visibleItems } = get();
      const newVisibleItems = new Map(visibleItems);
      newVisibleItems.set(index, metrics);

      const activeIndex = calculateActiveIndex(newVisibleItems);
      set({ activeIndex, visibleItems: newVisibleItems });
    },
  };
};
