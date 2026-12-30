'use client';

import { memo, useEffect, useLayoutEffect, useMemo } from 'react';

import {
  dataSelectors,
  messageStateSelectors,
  useConversationStore,
  useConversationStoreApi,
  virtuaListSelectors,
} from '../../../store';
import { followRowGrowth } from '../../utils/followRowGrowth';
import { createFollowScroll } from './followScroll';
import { useReplySettling } from './useReplySettling';

/**
 * AutoScroll component - handles auto-scrolling logic during AI generation.
 * Should be placed inside the last item of VList so it only triggers when visible.
 *
 * This component has no visual output - it only contains the auto-scroll logic.
 * Debug UI and BackBottom button are rendered separately outside VList.
 */
const AutoScroll = memo(() => {
  const atBottom = useConversationStore(virtuaListSelectors.atBottom);
  const autoScrollDetached = useConversationStore(virtuaListSelectors.autoScrollDetached);
  const isScrolling = useConversationStore(virtuaListSelectors.isScrolling);
  const isGenerating = useConversationStore(messageStateSelectors.isAIGenerating);
  const storeApi = useConversationStoreApi();
  const dbMessages = useConversationStore(dataSelectors.dbMessages);

  const shouldAutoScroll = atBottom && !autoScrollDetached && isGenerating && !isScrolling;

  // Get the content length of the last message to monitor streaming output
  const lastMessage = dbMessages.at(-1);
  const lastMessageContentLength =
    typeof lastMessage?.content === 'string' ? lastMessage.content.length : 0;

  // One rAF-coalesced follow per frame: the content-length effect and every
  // row-growth observation share it, and it skips the scroll when the list is
  // already at the bottom.
  const followScroll = useMemo(
    () =>
      createFollowScroll({
        getScroller: () => storeApi.getState().virtuaScrollMethods?.getScrollElement?.() ?? null,
        scrollToBottom: (animated) => storeApi.getState().scrollToBottom(animated),
        shouldFollow: () => {
          const { autoScrollDetached, isScrolling } = storeApi.getState();
          return !autoScrollDetached && !isScrolling;
        },
      }),
    [storeApi],
  );

  useEffect(() => () => followScroll.cancel(), [followScroll]);

  // Layout effect: the new chunk is already in the DOM; schedule the jump for
  // this frame's animation frame so the newest lines land before paint.
  useLayoutEffect(() => {
    if (shouldAutoScroll) {
      followScroll.schedule();
    }
  }, [shouldAutoScroll, followScroll, dbMessages.length, lastMessageContentLength]);

  // A finished reply keeps growing (a card's charts lay out after the last chunk): keep following
  // the rows until they stay still.
  const { settle, settling } = useReplySettling(isGenerating);

  const shouldFollowGrowth =
    atBottom && !autoScrollDetached && !isScrolling && (isGenerating || settling);

  // Rows also grow outside the content-length change above (e.g. markdown
  // rendering a chunk in a later commit), and virtua only resizes the list
  // after measuring them. Follow every rendered row's growth before paint so
  // the newest lines never sit below the fold. Unlike virtua's own imperative
  // scroll, this stops as soon as the user scrolls away (`shouldFollowGrowth`
  // turns false).
  useEffect(() => {
    if (!shouldFollowGrowth) return;

    const content = storeApi
      .getState()
      .virtuaScrollMethods?.getScrollElement?.()?.firstElementChild;
    if (!content) return;

    return followRowGrowth(content, {
      // The user may have started scrolling since this effect last ran; the
      // scheduler re-reads the store state when the frame runs.
      onGrow: () => followScroll.schedule(),
      onSettled: isGenerating ? undefined : settle,
    });
  }, [followScroll, isGenerating, settle, shouldFollowGrowth, storeApi, dbMessages.length]);

  // No visual output - this component only handles auto-scroll logic
  return null;
});

AutoScroll.displayName = 'ConversationAutoScroll';

export default AutoScroll;
