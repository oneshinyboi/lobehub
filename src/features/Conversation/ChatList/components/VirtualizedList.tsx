'use client';

import isEqual from 'fast-deep-equal';
import type {
  KeyboardEvent,
  PointerEvent,
  ReactNode,
  TouchEvent,
  WheelEvent as ReactWheelEvent,
} from 'react';
import {
  lazy,
  memo,
  Suspense,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
} from 'react';
import type { VListHandle } from 'virtua';
import { useShallow } from 'zustand/react/shallow';

import { useDevDockMounted } from '@/hooks/useDevDockMounted';
import { messageMapKey } from '@/store/chat/utils/messageMapKey';

import WideScreenContainer from '../../../WideScreenContainer';
import { MessageForwardSelectToHere } from '../../MessageForward';
import {
  dataSelectors,
  inputSelectors,
  messageStateSelectors,
  type State,
  useConversationStore,
  useConversationStoreApi,
} from '../../store';
import {
  getScrollViewStore,
  useScrollViewField,
} from '../../store/slices/virtuaList/scrollViewStore';
import {
  CONVERSATION_FOOTER_ID,
  CONVERSATION_HEADER_ID,
  LEADING_ROWS,
  VLIST_CLASS_NAME,
} from '../constants';
import { useConversationScroll } from '../hooks/useConversationScroll';
import { useEarlierHistoryTrigger } from '../hooks/useEarlierHistoryTrigger';
import { useLaterHistoryTrigger } from '../hooks/useLaterHistoryTrigger';
import { useReadingAnchor } from '../hooks/useReadingAnchor';
import { useSelectionMessageIds } from '../hooks/useSelectionMessageIds';
import { type InitialScrollPosition, useTopicScrollPersist } from '../hooks/useTopicScrollPersist';
import { resolveAutoScrollDetached } from '../utils/autoScrollFollow';
import type { ResolvedMessageDeepLink } from '../utils/messageDeepLink';
import { createFrameCoalescer, type FrameCoalescer } from '../utils/scrollFrameCoalescer';
import {
  createScrollIndexLookup,
  getScrollDirection,
  type ScrollAnchorLookup,
} from '../utils/scrollIndexLookup';
import {
  buildKeepMountedIndices,
  getKeepWindowOffsets,
  keepWindowFromRows,
  keepWindowMaxRows,
  type KeepWindowSnapshot,
  nextKeepWindow,
  writeKeepMountedIndices,
} from '../utils/virtualListKeepWindow';
import { AT_BOTTOM_THRESHOLD } from './AutoScroll/const';
import { useAutoScrollEnabled } from './AutoScroll/useAutoScrollEnabled';
import BackBottom from './BackBottom';
import PrintTranscript from './PrintTranscript';
import { VirtualizedListBody } from './VirtualizedListBody';

const DebugInspector = lazy(() => import('./AutoScroll/DebugInspector'));

const USER_SCROLL_INTENT_TTL_MS = 500;
const SCROLL_END_DEBOUNCE_MS = 150;
const SCROLL_KEYS = new Set(['ArrowDown', 'ArrowUp', 'End', 'Home', 'PageDown', 'PageUp', ' ']);
const EMPTY_SELECTION_IDS: ReadonlySet<string> = new Set();

interface BackBottomSectionProps {
  bottomOffset: number;
}

const BackBottomSection = memo<BackBottomSectionProps>(({ bottomOffset }) => {
  const storeApi = useConversationStoreApi();
  const atBottom = useScrollViewField(storeApi, 'atBottom');
  const hasLaterMessages = useConversationStore(dataSelectors.hasLaterMessages);
  const scrollToBottom = useConversationStore((s) => s.scrollToBottom);

  // BackBottom is an explicit request to follow again. While streaming, a
  // smooth scroll aims at the bottom measured at click time and lands short
  // once the reply has grown, so jump instead and let auto-scroll take over.
  const handleBackBottom = useCallback(() => {
    storeApi.getState().updateScrollViewState({ autoScrollDetached: false });
    scrollToBottom(!messageStateSelectors.isAIGenerating(storeApi.getState()));
  }, [scrollToBottom, storeApi]);

  return (
    <WideScreenContainer style={{ position: 'relative' }}>
      <BackBottom
        atBottom={atBottom}
        bottomOffset={bottomOffset}
        visible={!atBottom && !hasLaterMessages}
        onScrollToBottom={handleBackBottom}
      />
    </WideScreenContainer>
  );
});

BackBottomSection.displayName = 'ConversationBackBottomSection';

interface VirtualizedListProps {
  dataSource: string[];
  footerSlot?: ReactNode;
  headerSlot?: ReactNode;
  initialScrollPosition?: InitialScrollPosition;
  itemContent: (index: number, data: string) => ReactNode;
  messageDeepLink?: ResolvedMessageDeepLink;
  paging?: 'backward' | 'forward';
  /** Print the loaded transcript, without the app chrome, when the page prints. */
  printable?: boolean;
  /** Reopen at the message the reader last had at the top of the viewport. */
  rememberReadingPosition?: boolean;
  /** Row index of the row rendering a display message, or -1 when none does. */
  resolveMessageRow?: (messageId: string) => number;
}

/**
 * VirtualizedList for Conversation
 *
 * Based on ConversationStore data flow, no dependency on global ChatStore.
 */
const VirtualizedList = memo<VirtualizedListProps>(
  ({
    dataSource,
    footerSlot,
    headerSlot,
    initialScrollPosition,
    itemContent,
    messageDeepLink,
    paging,
    printable,
    rememberReadingPosition,
    resolveMessageRow,
  }) => {
    const isForward = paging === 'forward';
    const storeApi = useConversationStoreApi();
    const virtuaRef = useRef<VListHandle>(null);
    const containerRef = useRef<HTMLDivElement>(null);
    const scrollEndTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const lastUserScrollIntentAtRef = useRef(0);
    // Plain clicks also mark `lastUserScrollIntentAtRef` (scrollbar track
    // clicks), but a click that collapses a block makes the browser correct the
    // offset upward — so detaching auto-scroll only trusts actual scroll input.
    const lastActiveScrollInputAtRef = useRef(0);
    const lastScrollOffsetRef = useRef<number | null>(null);
    const keepWindowDataSourceRef = useRef(dataSource);
    keepWindowDataSourceRef.current = dataSource;
    const totalRowsRef = useRef(0);
    // Rows kept mounted after virtua's own render range moves past them. Virtua
    // buffers only on the side the scroll heads toward, so a direction reversal
    // otherwise unmounts and remounts the same heavy rows (and re-runs style
    // recalc for the whole list). The window lives in a ref, and the mounted
    // array is rewritten in place: a scroll tick updates the next VList render
    // without scheduling a React render for the outer list or its siblings.
    const keepWindowRef = useRef<KeepWindowSnapshot | null>(null);
    const keepMountedArrayRef = useRef<number[]>([]);
    const keepMountedBaseRef = useRef<{
      firstRowId: string | undefined;
      isForward: boolean;
      keepMountedIndices: number[];
    }>({ firstRowId: dataSource[0], isForward, keepMountedIndices: [] });
    // Only the minimap reads activeIndex. Skip a write that lands on the same
    // user-message indicator so row changes inside one turn don't notify every
    // conversation subscriber twice per tick.
    const publishedActiveIndexRef = useRef<number | null>(storeApi.getState().activeIndex);
    const minimapUserIndicesRef = useRef<{
      indices: number[];
      messages: State['displayMessages'];
    } | null>(null);

    // Per-topic scroll restoration. Provider does not remount on topic switch,
    // so we key the scroll snapshot by the message-map key derived from
    // ConversationStore's `context`.
    const contextKey = useConversationStore((s) => messageMapKey(s.context));
    const getScroller = useCallback(
      () =>
        containerRef.current?.querySelector<HTMLElement>(`:scope > .${VLIST_CLASS_NAME}`) ?? null,
      [],
    );
    const { recordScroll } = useTopicScrollPersist({
      contextKey,
      containerRef,
      dataSource,
      getScroller,
      headerOffset: LEADING_ROWS,
      initialPosition: isForward ? 'top' : initialScrollPosition,
      messageDeepLink,
      virtuaRef,
    });

    // Second-to-last message is the user turn when sending (user + assistant pair)
    const isSecondLastMessageFromUser = useConversationStore(
      dataSelectors.isSecondLastMessageFromUser,
    );

    const {
      isScrollShrinking,
      isSpacerMessage,
      listData,
      onScrollOffset,
      registerSpacerNode,
      spacerActive,
      spacerHeight,
    } = useConversationScroll({
      contextKey,
      dataSource,
      headerOffset: LEADING_ROWS,
      isSecondLastMessageFromUser,
      virtuaRef,
    });

    const isAutoScrollEnabled = useAutoScrollEnabled();
    const devDockMounted = useDevDockMounted();

    // While multi-selecting, let message rows span the full stream width so the
    // clickable/highlight band fills the available space instead of the centered
    // reading column.
    const isSelectionMode = useConversationStore(messageStateSelectors.isSelectionMode);

    // Store actions
    const loadEarlierMessages = useConversationStore((s) => s.loadEarlierMessages);
    const loadLaterMessages = useConversationStore((s) => s.loadLaterMessages);
    const registerVirtuaScrollMethods = useConversationStore((s) => s.registerVirtuaScrollMethods);
    const resetVisibleItems = useConversationStore((s) => s.resetVisibleItems);
    const setActiveIndex = useConversationStore((s) => s.setActiveIndex);

    useLayoutEffect(() => {
      publishedActiveIndexRef.current = null;
      storeApi.getState().syncScrollViewContext(contextKey);
    }, [contextKey, storeApi]);

    const resolveMinimapIndicator = useCallback(
      (index: null | number): null | number => {
        if (index === null) return null;
        const messages = storeApi.getState().displayMessages;
        let cache = minimapUserIndicesRef.current;
        if (!cache || cache.messages !== messages) {
          const indices: number[] = [];
          for (let i = 0; i < messages.length; i += 1) {
            if (messages[i]?.role === 'user') indices.push(i);
          }
          cache = { indices, messages };
          minimapUserIndicesRef.current = cache;
        }
        let position: null | number = null;
        for (let i = 0; i < cache.indices.length; i += 1) {
          if (cache.indices[i] <= index) position = i;
          else break;
        }
        return position;
      },
      [storeApi],
    );

    const earlierHistory = useEarlierHistoryTrigger({ loadEarlierMessages, virtuaRef });
    const laterHistory = useLaterHistoryTrigger({
      enabled: isForward,
      loadLaterMessages,
      virtuaRef,
    });
    const historyTrigger = isForward ? laterHistory : earlierHistory;

    const { onScroll: recordReadingAnchor } = useReadingAnchor({
      contextKey,
      dataSource,
      enabled: !!rememberReadingPosition && !messageDeepLink,
      getScroller,
      headerOffset: LEADING_ROWS,
      loadPage: isForward ? loadLaterMessages : loadEarlierMessages,
      virtuaRef,
    });

    const markUserScrollIntent = useCallback(() => {
      lastUserScrollIntentAtRef.current = Date.now();
    }, []);

    // `isScrolling` pauses streaming auto-scroll, so it tracks the user's own
    // scrolling only. Auto-scroll's jumps also fire scroll events; counting
    // them would hold the flag and throttle following to one jump per
    // scroll-end debounce, leaving the newest lines below the fold.
    const markUserScrolling = useCallback(() => {
      // Every wheel/pointer move and every scroll event inside the intent
      // window reports scrolling; only the first transition needs a write.
      if (!getScrollViewStore(storeApi).getSnapshot().isScrolling) {
        storeApi.getState().updateScrollViewState({ isScrolling: true });
      }
      if (scrollEndTimerRef.current) return;
      const checkScrollEnd = () => {
        scrollEndTimerRef.current = null;
        const lastInputAt = Math.max(
          lastUserScrollIntentAtRef.current,
          lastActiveScrollInputAtRef.current,
        );
        const remaining = SCROLL_END_DEBOUNCE_MS - (Date.now() - lastInputAt);
        if (remaining > 0) {
          scrollEndTimerRef.current = setTimeout(checkScrollEnd, remaining);
          return;
        }
        storeApi.getState().updateScrollViewState({ isScrolling: false });
      };
      scrollEndTimerRef.current = setTimeout(checkScrollEnd, SCROLL_END_DEBOUNCE_MS);
    }, [storeApi]);

    const markActiveScrollInput = useCallback(() => {
      const now = Date.now();
      lastUserScrollIntentAtRef.current = now;
      lastActiveScrollInputAtRef.current = now;
      // Mark before the resulting scroll event so a streaming chunk landing in
      // between cannot jump over the user's input.
      markUserScrolling();
    }, [markUserScrolling]);

    const handlePointerDown = useCallback(
      (event: PointerEvent<HTMLDivElement>) => {
        // A press on the scroller's own scrollbar (track click or drag start)
        // is scroll input; presses on message content are just clicks.
        const target = event.target as HTMLElement;
        const isScroller = target.clientWidth > 0 && target.scrollHeight > target.clientHeight;
        if (isScroller && event.nativeEvent.offsetX > target.clientWidth) {
          markActiveScrollInput();
        } else {
          markUserScrollIntent();
        }
      },
      [markActiveScrollInput, markUserScrollIntent],
    );

    const handlePointerMove = useCallback(
      (event: PointerEvent<HTMLDivElement>) => {
        if (event.buttons > 0) {
          markActiveScrollInput();
        }
      },
      [markActiveScrollInput],
    );

    const handleKeyDown = useCallback(
      (event: KeyboardEvent<HTMLDivElement>) => {
        if (SCROLL_KEYS.has(event.key)) {
          markActiveScrollInput();
        }
        historyTrigger.onKeyDown(event);
      },
      [historyTrigger, markActiveScrollInput],
    );

    // Keep the high-frequency wheel listener native so the browser doesn't pay
    // React's synthetic event dispatch for every tick; the callback still only
    // marks intent and lets the coalesced scroll tick do the work.
    useEffect(() => {
      const node = containerRef.current;
      if (!node) return;
      const onWheel = (event: globalThis.WheelEvent) => {
        markActiveScrollInput();
        historyTrigger.onWheel(event as unknown as ReactWheelEvent<HTMLElement>);
      };
      node.addEventListener('wheel', onWheel, { capture: true, passive: true });
      return () => node.removeEventListener('wheel', onWheel, { capture: true });
    }, [historyTrigger, markActiveScrollInput]);

    const handleTouchMove = useCallback(
      (event: TouchEvent<HTMLDivElement>) => {
        markActiveScrollInput();
        historyTrigger.onTouchMove(event);
      },
      [historyTrigger, markActiveScrollInput],
    );

    // Handle scroll events: coalesce every scroll notification in a frame and
    // resolve the shared metrics/index pass once, then fan the result out to
    // keep-window, active index, reading anchor and scroll persistence.
    const processScrollTick = useCallback((): void => {
      const ref = virtuaRef.current;
      const now = Date.now();
      const hasUserScrollIntent =
        now - lastUserScrollIntentAtRef.current <= USER_SCROLL_INTENT_TTL_MS;

      if (!ref) {
        if (hasUserScrollIntent) markUserScrolling();
        if (publishedActiveIndexRef.current !== null) {
          publishedActiveIndexRef.current = null;
          storeApi.getState().updateScrollViewState({ activeIndex: null, atBottom: false });
        } else {
          storeApi.getState().updateScrollViewState({ atBottom: false });
        }
        return;
      }

      const lookup = createScrollIndexLookup(ref);
      const { scrollOffset, scrollSize, viewportSize } = lookup.metrics;
      const previousOffset = lastScrollOffsetRef.current;

      // Keep the rows around the viewport mounted while the list moves. Runs
      // before virtua re-renders with its new range so rows dropped on a
      // direction switch stay mounted.
      if (
        viewportSize > 0 &&
        totalRowsRef.current > 0 &&
        (previousOffset === null || previousOffset !== scrollOffset)
      ) {
        const direction = getScrollDirection(previousOffset, scrollOffset);
        const { bottomOffset, topOffset } = getKeepWindowOffsets({
          bufferSize: typeof window !== 'undefined' ? window.innerHeight : 0,
          direction,
          scrollOffset,
          viewportSize,
        });
        const desired = keepWindowFromRows(
          lookup.rowAt(topOffset),
          lookup.rowAt(bottomOffset),
          totalRowsRef.current,
        );
        const maxRows = keepWindowMaxRows(desired);
        const firstRowId = keepWindowDataSourceRef.current[0];
        const previousSnapshot = keepWindowRef.current;
        const current =
          previousSnapshot && previousSnapshot.firstRowId === firstRowId
            ? previousSnapshot.window
            : null;
        const next = nextKeepWindow(current, desired, maxRows);
        if (next !== current) {
          const snapshot: KeepWindowSnapshot = { firstRowId, window: next };
          keepWindowRef.current = snapshot;
          writeKeepMountedIndices(keepMountedArrayRef.current, {
            ...keepMountedBaseRef.current,
            totalRows: totalRowsRef.current,
            window: snapshot,
          });
        }
      }

      const activeFromFindRaw =
        typeof ref.findItemIndex === 'function'
          ? lookup.rowAt(scrollOffset + viewportSize * 0.25)
          : null;
      // findItemIndex returns a virtua row index — translate to message space
      // (the header row clamps to the first message).
      const activeFromFind =
        typeof activeFromFindRaw === 'number' && activeFromFindRaw >= 0
          ? Math.max(0, activeFromFindRaw - LEADING_ROWS)
          : null;

      // One top-row lookup and one item offset serve both the reading anchor
      // and scroll persistence.
      const topRow = lookup.rowAt(scrollOffset);
      const anchorLookup: ScrollAnchorLookup = {
        row: topRow,
        rowOffset: lookup.itemOffset(topRow),
      };

      if (hasUserScrollIntent) markUserScrolling();

      const distanceToBottom = scrollSize - scrollOffset - viewportSize;
      const isAtBottom = distanceToBottom <= AT_BOTTOM_THRESHOLD;

      // Shrink spacer on scroll up when not streaming
      onScrollOffset(scrollOffset, hasUserScrollIntent);

      // Programmatic mount/restore scrolls carry no intent and never fetch.
      if (hasUserScrollIntent) historyTrigger.onUserScroll(lookup.metrics);
      recordReadingAnchor(hasUserScrollIntent, scrollOffset, anchorLookup);

      const autoScrollDetached = resolveAutoScrollDetached({
        detached: getScrollViewStore(storeApi).getSnapshot().autoScrollDetached,
        distanceToBottom,
        hasActiveScrollInput: now - lastActiveScrollInputAtRef.current <= USER_SCROLL_INTENT_TTL_MS,
        offset: scrollOffset,
        prevOffset: previousOffset,
      });
      lastScrollOffsetRef.current = scrollOffset;
      const lastPublishedActiveIndex = publishedActiveIndexRef.current;
      const minimapIndicatorChanged =
        activeFromFind !== lastPublishedActiveIndex &&
        (activeFromFind === null ||
          lastPublishedActiveIndex === null ||
          resolveMinimapIndicator(activeFromFind) !==
            resolveMinimapIndicator(lastPublishedActiveIndex));
      let publishedActiveIndex: null | number | undefined;
      if (minimapIndicatorChanged) {
        publishedActiveIndex = activeFromFind;
        publishedActiveIndexRef.current = activeFromFind;
      }
      storeApi.getState().updateScrollViewState({
        ...(publishedActiveIndex !== undefined ? { activeIndex: publishedActiveIndex } : {}),
        atBottom: isAtBottom,
        autoScrollDetached,
      });
      recordScroll(scrollOffset, isAtBottom, anchorLookup);
    }, [
      historyTrigger,
      markUserScrolling,
      onScrollOffset,
      recordReadingAnchor,
      recordScroll,
      resolveMinimapIndicator,
      storeApi,
    ]);

    const processScrollTickRef = useRef(processScrollTick);
    processScrollTickRef.current = processScrollTick;
    const scrollCoalescerRef = useRef<FrameCoalescer | null>(null);
    if (!scrollCoalescerRef.current) {
      scrollCoalescerRef.current = createFrameCoalescer(() => processScrollTickRef.current());
    }

    const handleScroll = useCallback(() => {
      scrollCoalescerRef.current?.schedule();
    }, []);

    // Sending a message is an explicit request to follow the new reply, so it
    // re-attaches auto-scroll even if the user had scrolled away earlier.
    // Keyed on the last id: loading earlier history prepends rows and leaves it
    // unchanged, so it must not count as a send.
    const lastMessageId = dataSource.at(-1);
    const prevLastMessageIdRef = useRef(lastMessageId);
    useEffect(() => {
      const lastChanged = lastMessageId !== prevLastMessageIdRef.current;
      prevLastMessageIdRef.current = lastMessageId;
      if (lastChanged && isSecondLastMessageFromUser) {
        storeApi.getState().updateScrollViewState({ autoScrollDetached: false });
      }
    }, [isSecondLastMessageFromUser, lastMessageId, storeApi]);

    const handleScrollEnd = useCallback(() => {
      scrollCoalescerRef.current?.flush();
      storeApi.getState().updateScrollViewState({ isScrolling: false });
    }, [storeApi]);

    // Read by the scroll methods registered once on mount.
    const resolveMessageRowRef = useRef(resolveMessageRow);
    const dataSourceRef = useRef(dataSource);
    useEffect(() => {
      resolveMessageRowRef.current = resolveMessageRow;
      dataSourceRef.current = dataSource;
    });

    // Register scroll methods to store on mount
    useEffect(() => {
      const ref = virtuaRef.current;
      if (ref) {
        // Index-based methods accept MESSAGE indices; the header slot row is a
        // private implementation detail translated away right here.
        registerVirtuaScrollMethods({
          getItemOffset: (index) => ref.getItemOffset(index + LEADING_ROWS),
          getItemSize: (index) => ref.getItemSize(index + LEADING_ROWS),
          getScrollElement: getScroller,
          getScrollOffset: () => ref.scrollOffset,
          getScrollSize: () => ref.scrollSize,
          getTotalCount: () => totalCountRef.current,
          getViewportSize: () => ref.viewportSize,
          scrollTo: (offset) => ref.scrollTo(offset),
          scrollToEnd: () => {
            const scroller = getScroller();
            if (scroller) scroller.scrollTop = scroller.scrollHeight;
          },
          scrollToIndex: (index, options) => ref.scrollToIndex(index + LEADING_ROWS, options),
          scrollToMessage: (messageId, options) => {
            const index =
              resolveMessageRowRef.current?.(messageId) ?? dataSourceRef.current.indexOf(messageId);
            if (index >= 0) ref.scrollToIndex(index + LEADING_ROWS, options);
          },
        });

        // Seed active index once on mount (avoid requiring user scroll)
        const initialActiveRaw = ref.findItemIndex(ref.scrollOffset + ref.viewportSize * 0.25);
        const initialActive =
          typeof initialActiveRaw === 'number' && initialActiveRaw >= 0
            ? Math.max(0, initialActiveRaw - LEADING_ROWS)
            : null;
        setActiveIndex(initialActive);
        publishedActiveIndexRef.current = initialActive;
      }

      return () => {
        registerVirtuaScrollMethods(null);
      };
    }, [getScroller, registerVirtuaScrollMethods, setActiveIndex]);

    // Cleanup on unmount
    useEffect(() => {
      return () => {
        scrollCoalescerRef.current?.cancel();
        resetVisibleItems();
        if (scrollEndTimerRef.current) {
          clearTimeout(scrollEndTimerRef.current);
        }
      };
    }, [resetVisibleItems]);

    // Keep currently-streaming items mounted so vlist recycling never triggers
    // Markdown animation replay when the user scrolls them back into view.
    // Recomputing this scans the whole conversation, so cache it on the inputs
    // that can change which row is generating; activeIndex/atBottom scroll
    // writes leave all three references unchanged.
    const streamingCacheRef = useRef<{
      dataSource: string[];
      displayMessages: State['displayMessages'];
      indices: number[];
      operationState: State['operationState'];
    } | null>(null);
    const streamingIndices = useConversationStore((s) => {
      const cached = streamingCacheRef.current;
      if (
        cached &&
        cached.dataSource === dataSource &&
        cached.displayMessages === s.displayMessages &&
        cached.operationState === s.operationState
      ) {
        return cached.indices;
      }

      const indices: number[] = [];
      for (let i = 0; i < dataSource.length; i++) {
        const id = dataSource[i];
        if (!id) continue;
        if (messageStateSelectors.isRowGenerating(id)(s)) indices.push(i);
      }
      streamingCacheRef.current = {
        dataSource,
        displayMessages: s.displayMessages,
        indices,
        operationState: s.operationState,
      };
      return indices;
    });

    // Also keep items that host the active text selection — unmounting a node
    // containing a Selection endpoint would silently drop the user's highlight.
    const selectedNodeIds = useSelectionMessageIds();
    const selectionMessageIds = useConversationStore(
      useShallow((s) => {
        if (selectedNodeIds.size === 0) return EMPTY_SELECTION_IDS;
        return new Set([...selectedNodeIds].map((id) => dataSelectors.hostRowOf(id)(s)));
      }),
    );

    const keepMountedIndices = useMemo(() => {
      if (selectionMessageIds.size === 0) return streamingIndices;
      const merged = new Set<number>(streamingIndices);
      for (let i = 0; i < dataSource.length; i++) {
        const id = dataSource[i];
        if (id && selectionMessageIds.has(id)) merged.add(i);
      }
      if (merged.size === streamingIndices.length) return streamingIndices;
      return [...merged].sort((a, b) => a - b);
    }, [dataSource, streamingIndices, selectionMessageIds]);

    // The ChatInput's floating overlay (TodoProgress + QueueTray) covers the
    // bottom of this scroll viewport like a layer. Extend VList's internal
    // padding-bottom by the overlay height so the last message can still be
    // scrolled into view *above* the overlay; the +12 compensates for the
    // ChatInput's `marginTop: -12` (skipScrollMarginWithList) so the last
    // message lands exactly on the overlay's top edge.
    const overlayHeight = useConversationStore(inputSelectors.chatInputOverlayHeight);
    const paddingBottom = Math.max(24, overlayHeight + 12);

    // A forward list always ends in the footer row: it hosts the later-page
    // skeleton and retry row, kept before the footer slot.
    const hasFooterRow = !!footerSlot || isForward;
    const dataWithSlots = useMemo(
      () => [
        CONVERSATION_HEADER_ID,
        ...listData,
        ...(hasFooterRow ? [CONVERSATION_FOOTER_ID] : []),
      ],
      [hasFooterRow, listData],
    );

    // Prepend detection for virtua: when pre-window history loads, the former
    // first message moves down the list. Passing `shift` for exactly that
    // render keeps the viewport anchored on the rows the user was reading
    // instead of snapping to the (new) top. Removals and topic switches drop
    // the previous first id from the list entirely and stay unshifted.
    const firstMessageId = listData[0] as string | undefined;
    const prevFirstMessageIdRef = useRef(firstMessageId);
    const prevFirstMessageId = prevFirstMessageIdRef.current;
    const shift =
      prevFirstMessageId !== undefined &&
      firstMessageId !== prevFirstMessageId &&
      listData.includes(prevFirstMessageId);
    useEffect(() => {
      prevFirstMessageIdRef.current = firstMessageId;
    });

    totalRowsRef.current = dataWithSlots.length;
    keepMountedBaseRef.current = {
      firstRowId: dataSource[0],
      isForward,
      keepMountedIndices,
    };
    const keepMountedIndicesWithSlots = useMemo(
      () =>
        buildKeepMountedIndices({
          ...keepMountedBaseRef.current,
          totalRows: dataWithSlots.length,
          window: keepWindowRef.current,
        }),
      // The kept window is mutable through the tick; rebuild here only when the
      // surrounding rows change.
      // oxlint-disable-next-line react-hooks/exhaustive-deps
      [dataSource, dataWithSlots.length, isForward, keepMountedIndices],
    );
    keepMountedArrayRef.current = keepMountedIndicesWithSlots;

    // Mirror the latest data length into a ref so the scroll-methods registered
    // once on mount can read the current total count (including spacer/footer,
    // but excluding the leading header row — the count stays in the same
    // message-index space as the registered scrollToIndex) without
    // re-registering on every render.
    const totalCountRef = useRef(dataWithSlots.length - LEADING_ROWS);
    totalCountRef.current = dataWithSlots.length - LEADING_ROWS;

    return (
      <div
        ref={containerRef}
        style={{ height: '100%', position: 'relative' }}
        onKeyDownCapture={handleKeyDown}
        onPointerDownCapture={handlePointerDown}
        onPointerMoveCapture={handlePointerMove}
        onTouchMoveCapture={handleTouchMove}
        onTouchStartCapture={historyTrigger.onTouchStart}
      >
        {/* Pinned to the list viewport top; only renders while multi-selecting */}
        <MessageForwardSelectToHere />
        {/* Debug Inspector - placed outside VList so it won't be recycled by the virtual list */}
        {devDockMounted && (
          <Suspense fallback={null}>
            <DebugInspector />
          </Suspense>
        )}
        {/* Without a hint virtua sizes unmeasured rows at 40px, so the first frame
            of a topic mounts every row that fits viewport + buffer at 40px —
            ~20 rows of long replies, each a full markdown parse, for 1–2 visible. */}
        <VirtualizedListBody
          data={dataWithSlots}
          dataSourceLength={dataSource.length}
          firstMessageId={firstMessageId}
          footerSlot={footerSlot}
          headerSlot={headerSlot}
          isAutoScrollEnabled={isAutoScrollEnabled}
          isForward={isForward}
          isScrollShrinking={isScrollShrinking}
          isSelectionMode={isSelectionMode}
          isSpacerMessage={isSpacerMessage}
          itemContent={itemContent}
          keepMounted={keepMountedIndicesWithSlots}
          paddingBottom={paddingBottom}
          registerSpacerNode={registerSpacerNode}
          shift={shift}
          spacerActive={spacerActive}
          spacerHeight={spacerHeight}
          virtuaRef={virtuaRef}
          onScroll={handleScroll}
          onScrollEnd={handleScrollEnd}
        />
        {/* BackBottom is placed outside VList so it remains visible regardless of scroll position */}
        <BackBottomSection bottomOffset={overlayHeight} />
        {printable && <PrintTranscript dataSource={dataSource} itemContent={itemContent} />}
      </div>
    );
  },
  isEqual,
);

VirtualizedList.displayName = 'ConversationVirtualizedList';

export default VirtualizedList;
