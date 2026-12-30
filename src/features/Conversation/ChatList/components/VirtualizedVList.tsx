'use client';

import type { CSSProperties, ReactElement, ReactNode, Ref } from 'react';
import { memo, useImperativeHandle, useLayoutEffect, useMemo, useReducer, useRef } from 'react';
import { flushSync } from 'react-dom';
import type { VListHandle } from 'virtua';
import {
  ACTION_ITEMS_LENGTH_CHANGE,
  createResizer,
  createScroller,
  createVirtualStore,
  getScrollSize,
  sort,
  UPDATE_SCROLL_END_EVENT,
  UPDATE_SCROLL_EVENT,
  UPDATE_VIRTUAL_STATE,
} from 'virtua/unstable_core';

export interface VirtualizedVListProps {
  bufferSize?: number;
  children: (data: string, index: number) => ReactElement;
  className?: string;
  data: string[];
  itemSize?: number;
  keepMounted?: readonly number[];
  onScroll?: (offset: number) => void;
  onScrollEnd?: () => void;
  ref?: Ref<VListHandle>;
  shift?: boolean;
  style?: CSSProperties;
}

const getKey = (element: ReactElement, index: number): string | number =>
  (element as { key?: string | null }).key ?? `_${index}`;

const VirtualListItem = memo(
  ({
    children,
    hide,
    index,
    isSSR,
    offset,
    resizer,
  }: {
    children: ReactNode;
    hide: boolean;
    index: number;
    isSSR: boolean | undefined;
    offset: number;
    resizer: (el: HTMLElement, index: number) => () => void;
  }): ReactElement => {
    const ref = useRef<HTMLDivElement>(null);

    useLayoutEffect(() => resizer(ref.current!, index), [index, resizer]);

    const style = useMemo<CSSProperties>(
      () => ({
        contain: 'layout style',
        left: 0,
        position: 'absolute',
        top: offset,
        visibility: !hide || isSSR ? undefined : 'hidden',
        width: '100%',
      }),
      [hide, isSSR, offset],
    );

    return (
      <div ref={ref} style={style}>
        {children}
      </div>
    );
  },
);

VirtualListItem.displayName = 'ConversationVirtualizedListItem';

const resolveMountedIndices = (
  store: ReturnType<typeof createVirtualStore>,
  bufferSize: number | undefined,
  keepMounted: readonly number[] | undefined,
): number[] => {
  if (keepMounted) {
    const mounted = new Set(keepMounted);
    const [start, end] = store.$getRange(bufferSize);
    for (let index = start; index <= end; index += 1) mounted.add(index);
    return sort([...mounted]);
  }
  const [start, end] = store.$getRange(bufferSize);
  const indices: number[] = [];
  for (let index = start; index <= end; index += 1) indices.push(index);
  return indices;
};

interface RenderedSnapshot {
  hides: boolean[];
  indices: number[];
  isNegative: boolean;
  keepMounted: number[];
  offsets: number[];
  rangeEnd: number;
  rangeStart: number;
  totalSize: number;
}

/**
 * A VList-compatible virtualizer that only asks React to render again when the
 * mounted rows or their offsets actually change. Virtua's stock React
 * subscription re-renders the list on every scroll event, although scrolling
 * within the same buffered range changes no item style or visibility.
 */
export const VirtualizedVList = ({
  bufferSize,
  children,
  className,
  data,
  itemSize,
  keepMounted,
  onScroll,
  onScrollEnd,
  ref,
  shift,
  style,
}: VirtualizedVListProps): ReactElement => {
  const renderElement = useMemo(
    () => (index: number) => children(data[index]!, index),
    [children, data],
  );
  const count = data.length;

  const containerRef = useRef<HTMLDivElement>(null);
  const staticRef = useRef<ReturnType<typeof buildVirtualizer> | null>(null);
  if (!staticRef.current) staticRef.current = buildVirtualizer(count, itemSize);
  const [store, resizer, scroller] = staticRef.current;

  if (count !== store.$getItemsLength()) {
    store.$update(ACTION_ITEMS_LENGTH_CHANGE, [count, shift]);
  }

  const [renderTick, forceRender] = useReducer((tick: number) => tick + 1, 0);

  const onScrollRef = useRef(onScroll);
  const onScrollEndRef = useRef(onScrollEnd);
  const bufferSizeRef = useRef(bufferSize);
  const keepMountedRef = useRef(keepMounted);
  useLayoutEffect(() => {
    onScrollRef.current = onScroll;
    onScrollEndRef.current = onScrollEnd;
    bufferSizeRef.current = bufferSize;
    keepMountedRef.current = keepMounted;
  }, [bufferSize, keepMounted, onScroll, onScrollEnd]);

  const totalSize = store.$getTotalSize();
  const isNegative = scroller.$isNegative();
  const [rangeStart, rangeEnd] = store.$getRange(bufferSize);

  const mountedIndices = resolveMountedIndices(store, bufferSize, keepMounted);
  const offsets: number[] = [];
  const hides: boolean[] = [];
  const items: ReactElement[] = [];
  for (const index of mountedIndices) {
    const offset = store.$getItemOffset(index, isNegative);
    const hide = store.$isUnmeasuredItem(index);
    const child = renderElement(index);
    offsets.push(offset);
    hides.push(hide);
    items.push(
      <VirtualListItem
        hide={hide}
        index={index}
        isSSR={false}
        key={getKey(child, index)}
        offset={offset}
        resizer={resizer.$observeItem}
      >
        {child}
      </VirtualListItem>,
    );
  }

  const renderedSnapshotRef = useRef<RenderedSnapshot | null>(null);
  renderedSnapshotRef.current = {
    hides,
    indices: mountedIndices,
    isNegative,
    keepMounted: keepMounted ? [...keepMounted] : [],
    offsets,
    rangeEnd,
    rangeStart,
    totalSize,
  };

  useLayoutEffect(() => {
    const needsRender = () => {
      const previous = renderedSnapshotRef.current;
      if (!previous) return true;

      const nextTotalSize = store.$getTotalSize();
      const nextIsNegative = scroller.$isNegative();
      if (previous.totalSize !== nextTotalSize || previous.isNegative !== nextIsNegative) {
        return true;
      }

      const [nextRangeStart, nextRangeEnd] = store.$getRange(bufferSizeRef.current);
      if (nextRangeStart !== previous.rangeStart || nextRangeEnd !== previous.rangeEnd) {
        return true;
      }

      const nextKeepMounted = keepMountedRef.current;
      if ((nextKeepMounted?.length ?? 0) !== previous.keepMounted.length) return true;
      if (nextKeepMounted) {
        for (let i = 0; i < nextKeepMounted.length; i += 1) {
          if (nextKeepMounted[i] !== previous.keepMounted[i]) return true;
        }
      }

      for (let i = 0; i < previous.indices.length; i += 1) {
        const index = previous.indices[i];
        if (
          store.$getItemOffset(index, nextIsNegative) !== previous.offsets[i] ||
          store.$isUnmeasuredItem(index) !== previous.hides[i]
        ) {
          return true;
        }
      }
      return false;
    };

    store.$subscribe(UPDATE_VIRTUAL_STATE, (sync?: boolean) => {
      if (!needsRender()) return;
      if (sync) {
        // Match virtua's large scroll jump: apply the new item offsets before
        // the browser paints the skipped frame.
        // eslint-disable-next-line @eslint-react/dom-no-flush-sync
        flushSync(forceRender);
      } else {
        forceRender();
      }
    });
    store.$subscribe(UPDATE_SCROLL_EVENT, () => {
      onScrollRef.current?.(store.$getScrollOffset());
    });
    store.$subscribe(UPDATE_SCROLL_END_EVENT, () => {
      onScrollEndRef.current?.();
    });

    const container = containerRef.current!;
    const viewport = container.parentElement!;
    resizer.$observeRoot(viewport);
    scroller.$observe(container, viewport);

    return () => {
      store.$dispose();
      resizer.$dispose();
      scroller.$dispose();
    };
  }, [scroller, store, resizer]);

  useLayoutEffect(() => {
    scroller.$fixScrollJump();
  }, [renderTick, scroller]);

  useImperativeHandle(
    ref,
    () => ({
      get cache() {
        return store.$getCacheSnapshot();
      },
      get scrollOffset() {
        return store.$getScrollOffset();
      },
      get scrollSize() {
        return getScrollSize(store);
      },
      get viewportSize() {
        return store.$getViewportSize();
      },
      findItemIndex: store.$findItemIndex,
      getItemOffset: store.$getItemOffset,
      getItemSize: store.$getItemSize,
      scrollToIndex: scroller.$scrollToIndex,
      scrollTo: scroller.$scrollTo,
      scrollBy: scroller.$scrollBy,
    }),
    [scroller, store],
  );

  return (
    <div
      className={className}
      style={{
        contain: 'strict',
        display: 'block',
        height: '100%',
        overflowY: 'auto',
        width: '100%',
        ...style,
      }}
    >
      <div
        ref={containerRef}
        // Deliberately no `pointerEvents: none` while scrolling. That style is
        // inherited, so toggling it invalidates every mounted message node and
        // makes hit-testing walk the whole virtualized subtree; keeping content
        // pointer-interactive keeps scroll hit-tests at the content node.
        style={{
          contain: 'size style',
          flex: 'none',
          height: totalSize,
          overflowAnchor: 'none',
          position: 'relative',
          width: '100%',
        }}
      >
        {items}
      </div>
    </div>
  );
};

VirtualizedVList.displayName = 'ConversationVirtualizedVList';

const buildVirtualizer = (count: number, itemSize: number | undefined) => {
  const store = createVirtualStore(count, itemSize, 0, undefined, !itemSize);
  const resizer = createResizer(store, false);
  const scroller = createScroller(store, false);
  return [store, resizer, scroller] as const;
};
