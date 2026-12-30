export interface FollowScrollOptions {
  /** The scroll container, if mounted. */
  getScroller: () => HTMLElement | null | undefined;
  /** Jump the list to the bottom (never animated). */
  scrollToBottom: (animated: boolean) => void;
  /** False once the user scrolled away or is actively scrolling. */
  shouldFollow: () => boolean;
}

/** Scroll offsets within a pixel of the end count as already at the bottom. */
const AT_BOTTOM_EPSILON_PX = 1;

export const isScrollerAtBottom = (scroller: HTMLElement): boolean =>
  scroller.scrollHeight - scroller.scrollTop - scroller.clientHeight <= AT_BOTTOM_EPSILON_PX;

/**
 * Coalesces follow-to-bottom requests into at most one scroll per animation
 * frame. A streamed chunk grows the content in one commit and its row in the
 * next layout; both pass through here, so virtua runs a single scroll (and
 * scroll-handler pass) per frame instead of one per trigger. When the scroller
 * is already at the bottom there is nothing to do and the scroll is skipped.
 */
export const createFollowScroll = ({
  getScroller,
  scrollToBottom,
  shouldFollow,
}: FollowScrollOptions) => {
  let frame: number | null = null;

  const run = () => {
    frame = null;
    if (!shouldFollow()) return;

    const scroller = getScroller();
    if (scroller && isScrollerAtBottom(scroller)) return;

    scrollToBottom(false);
  };

  const schedule = () => {
    if (frame !== null) return;
    if (typeof requestAnimationFrame !== 'function') {
      run();
      return;
    }
    frame = requestAnimationFrame(run);
  };

  const cancel = () => {
    if (frame === null) return;
    if (typeof cancelAnimationFrame === 'function') cancelAnimationFrame(frame);
    frame = null;
  };

  return { cancel, schedule };
};
