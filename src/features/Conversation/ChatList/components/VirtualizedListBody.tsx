'use client';

import type { ReactElement, ReactNode, RefObject } from 'react';
import { useCallback, useMemo } from 'react';
import type { VListHandle } from 'virtua';

import WideScreenContainer from '../../../WideScreenContainer';
import {
  CONVERSATION_FOOTER_ID,
  CONVERSATION_HEADER_ID,
  LEADING_ROWS,
  VLIST_CLASS_NAME,
} from '../constants';
import {
  CONVERSATION_SPACER_ID,
  CONVERSATION_SPACER_TRANSITION_MS,
} from '../hooks/useConversationScroll';
import AutoScroll from './AutoScroll';
import HistoryPageError from './HistoryPageError';
import HistoryPageSkeleton from './HistoryPageSkeleton';
import { VirtualizedVList } from './VirtualizedVList';

export interface VirtualizedListBodyProps {
  data: string[];
  dataSourceLength: number;
  firstMessageId: string | undefined;
  footerSlot?: ReactNode;
  headerSlot?: ReactNode;
  isAutoScrollEnabled: boolean;
  isForward: boolean;
  isScrollShrinking: boolean;
  isSelectionMode: boolean;
  isSpacerMessage: (id: string) => boolean;
  itemContent: (index: number, id: string) => ReactNode;
  keepMounted: number[];
  onScroll: () => void;
  onScrollEnd: () => void;
  paddingBottom: number;
  registerSpacerNode: (node: HTMLElement | null) => void;
  shift: boolean;
  spacerActive: boolean;
  spacerHeight: number;
  virtuaRef: RefObject<VListHandle | null>;
}

const readOrCreateRow = (
  cache: Map<string, ReactElement>,
  key: string,
  create: () => ReactElement,
): ReactElement => {
  const cached = cache.get(key);
  if (cached) return cached;
  const node = create();
  cache.set(key, node);
  return node;
};

/**
 * The VList itself. It is the only consumer of the keep-window store, so a
 * scroll-driven keep-window change re-renders this subtree without waking the
 * outer scroll hooks, BackBottom or sibling store subscribers.
 */
export const VirtualizedListBody = ({
  data,
  dataSourceLength,
  firstMessageId,
  footerSlot,
  headerSlot,
  isAutoScrollEnabled,
  isForward,
  isScrollShrinking,
  isSelectionMode,
  isSpacerMessage,
  itemContent,
  keepMounted,
  onScroll,
  onScrollEnd,
  paddingBottom,
  registerSpacerNode,
  shift,
  spacerActive,
  spacerHeight,
  virtuaRef,
}: VirtualizedListBodyProps): ReactElement => {
  // Row elements are immutable descriptors. VList calls its children renderer
  // for every mounted row on every own-scroll render; returning the cached
  // element lets React bail out of the unchanged row subtrees instead of
  // rebuilding them, while the row's own store subscriptions still update it
  // when its message changes.
  const rowCache = useMemo(
    () => ({
      rows: new Map<string, ReactElement>(),
      scope: { dataSourceLength, isAutoScrollEnabled, isSelectionMode, itemContent, spacerActive },
    }),
    [dataSourceLength, isAutoScrollEnabled, isSelectionMode, itemContent, spacerActive],
  );

  const headerNode = useMemo(
    () => (
      <WideScreenContainer
        key={`${CONVERSATION_HEADER_ID}:${firstMessageId}`}
        style={{ position: 'relative' }}
      >
        {headerSlot}
        <HistoryPageSkeleton side={'earlier'} />
        <HistoryPageError side={'earlier'} />
      </WideScreenContainer>
    ),
    [firstMessageId, headerSlot],
  );

  const footerNode = useMemo(
    () => (
      <WideScreenContainer key={CONVERSATION_FOOTER_ID} style={{ position: 'relative' }}>
        {isForward && <HistoryPageSkeleton side={'later'} />}
        {isForward && <HistoryPageError side={'later'} />}
        {footerSlot}
      </WideScreenContainer>
    ),
    [footerSlot, isForward],
  );

  const spacerNode = useMemo(() => {
    // Only animate the collapse-to-zero (unmount). Any non-zero height change
    // (initial mount, shrink as assistant grows) is applied instantly so
    // virtua's scrollSize updates in a single frame and scrollToIndex can reach
    // the user message without trailing behind a 200ms transition.
    const shouldAnimate = !isScrollShrinking && spacerHeight === 0;
    return (
      <WideScreenContainer key={CONVERSATION_SPACER_ID} style={{ position: 'relative' }}>
        <div
          aria-hidden
          ref={registerSpacerNode}
          style={{
            height: spacerHeight,
            pointerEvents: 'none',
            transition: shouldAnimate
              ? `height ${CONVERSATION_SPACER_TRANSITION_MS}ms ease`
              : 'none',
            width: '100%',
          }}
        />
      </WideScreenContainer>
    );
  }, [isScrollShrinking, registerSpacerNode, spacerHeight]);

  const renderMessageRow = useCallback(
    (messageId: string, index: number): ReactElement => {
      const cacheKey = `${index}:${messageId}`;
      return readOrCreateRow(rowCache.rows, cacheKey, () => {
        const messageIndex = index - LEADING_ROWS;
        const isLastItem = messageIndex === dataSourceLength - 1;
        const content = itemContent(messageIndex, messageId);
        const isAgentCouncil = messageId.includes('agentCouncil');
        return isAgentCouncil ? (
          // AgentCouncil needs full width for horizontal scroll
          <div key={messageId} style={{ position: 'relative', width: '100%' }}>
            {content}
            {/* AutoScroll is placed inside the last Item so it only triggers when the last Item is visible */}
            {isLastItem && isAutoScrollEnabled && !spacerActive && <AutoScroll />}
          </div>
        ) : (
          <WideScreenContainer
            fullWidth={isSelectionMode}
            key={messageId}
            style={{ position: 'relative' }}
          >
            {content}
            {isLastItem && isAutoScrollEnabled && !spacerActive && <AutoScroll />}
          </WideScreenContainer>
        );
      });
    },
    [dataSourceLength, isAutoScrollEnabled, isSelectionMode, itemContent, rowCache, spacerActive],
  );

  const renderRow = useCallback(
    (messageId: string, index: number): ReactElement => {
      if (messageId === CONVERSATION_HEADER_ID) {
        return headerNode;
      }
      if (messageId === CONVERSATION_FOOTER_ID) {
        return footerNode;
      }
      if (isSpacerMessage(messageId)) {
        return spacerNode;
      }
      return renderMessageRow(messageId, index);
    },
    [footerNode, headerNode, isSpacerMessage, renderMessageRow, spacerNode],
  );

  return (
    <VirtualizedVList
      bufferSize={typeof window !== 'undefined' ? window.innerHeight : 0}
      className={VLIST_CLASS_NAME}
      data={data}
      itemSize={300}
      keepMounted={keepMounted}
      ref={virtuaRef}
      shift={shift}
      style={{ height: '100%', overflowAnchor: 'none', paddingBottom }}
      onScroll={onScroll}
      onScrollEnd={onScrollEnd}
    >
      {renderRow}
    </VirtualizedVList>
  );
};

VirtualizedListBody.displayName = 'ConversationVirtualizedListBody';
