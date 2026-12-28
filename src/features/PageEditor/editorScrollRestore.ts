/**
 * Pure decision logic for the page editor's per-document scroll restore.
 *
 * Every document keeps its own offset in the session-scoped
 * `editorScrollMemory`. Switching documents in place puts the reader back
 * where they left off — but a document's content arrives asynchronously, and an
 * HTML page's sandboxed frame starts at its default height before reporting
 * its measured height. For those first frames the remembered offset is
 * unreachable, so the browser clamps the scroll host to a smaller
 * `maxScrollTop`. That clamped offset is layout noise, not the reader scrolling:
 * the restore has to stay pending and never overwrite the remembered offset
 * until the target is actually reached, the document changes, or a real scroll
 * gesture cancels it.
 *
 * This module is independent of the DOM and layout so the decisions can be
 * unit-tested; `PageEditor` wires them to the scroll host.
 */

export interface PendingScrollRestore {
  /** Document the remembered offset belongs to; a document change re-arms this. */
  documentId: string | undefined;
  /** Remembered offset the restore is still aiming for. */
  target: number;
}

export interface EditorScrollState {
  /**
   * Height at which the pending restore last applied its clamped offset. While
   * content grows, the browser can scroll-anchor the viewport along with the
   * growth (e.g. a measured iframe pushing likes/comments down). Comparing the
   * event's `maxScrollTop` with this tells that jump apart from a reader scroll.
   */
  appliedMaxScrollTop: number | null;
  /**
   * Last offset the pending restore asked the scroll host to take. A late
   * scroll event for that programmatic move can arrive after the content has
   * grown; remembering the applied offset tells it apart from the reader
   * scrolling.
   */
  appliedScrollTop: number | null;
  /** Document whose offset this state describes. */
  documentId: string | undefined;
  /**
   * A real scroll gesture just cancelled or overrode the restore. The scroll
   * event it produces belongs to the reader — even when it lands at the top
   * (0) or on the transient max — so it is adopted instead of being treated as
   * the non-pending reset guard would.
   */
  fromUserGesture: boolean;
  /**
   * Last trusted offset for the document. While a restore is pending this stays
   * at the remembered target — a clamped transient offset never overwrites it.
   */
  lastScrollTop: number;
  /** Explicit pending restore, present until reached, cancelled or outdated. */
  pending: PendingScrollRestore | null;
}

export interface PendingScrollRestorePlan {
  /** True only when the remembered offset itself is reachable. */
  reached: boolean;
  /** Offset the scroll host can take right now: the target clamped to the content. */
  scrollTop: number;
}

export interface PendingScrollRestoreResult {
  /** Offset to write to the scroll host, or null when there is nothing to apply. */
  scrollTop: number | null;
  /** Offset a completed restore settled on, if the target was reached. */
  settledScrollTop: number | null;
  /** State after the restore attempt. */
  state: EditorScrollState;
}

export interface EditorScrollSample {
  maxScrollTop: number;
  scrollTop: number;
}

export type EditorScrollEvent =
  | ({ isUserInteracting?: boolean; type: 'scroll' } & EditorScrollSample)
  | { scrollTop: number; type: 'gesture' };

export interface EditorScrollTransition {
  /** Offset to write into the session scroll memory, if any. */
  rememberScrollTop: number | null;
  /** The caller should schedule another restore attempt on the next frame. */
  scheduleRestore: boolean;
  /** State after the event. */
  state: EditorScrollState;
}

/**
 * State for a document that just became active. A document with a remembered
 * offset gets a pending restore; a fresh one (offset 0) starts at the top.
 */
export const createDocumentScrollState = (
  documentId: string | undefined,
  rememberedScrollTop: number,
): EditorScrollState => {
  const lastScrollTop = Math.max(rememberedScrollTop, 0);

  return {
    appliedMaxScrollTop: null,
    appliedScrollTop: null,
    documentId,
    fromUserGesture: false,
    lastScrollTop,
    pending: lastScrollTop > 0 ? { documentId, target: lastScrollTop } : null,
  };
};

/**
 * What a pending restore should do at the current content height. A short
 * document clamps to its `maxScrollTop` (`reached: false`, pending stays); only
 * a document tall enough for the remembered offset reaches it.
 */
export const planPendingScrollRestore = (
  pending: PendingScrollRestore,
  maxScrollTop: number,
): PendingScrollRestorePlan => {
  const max = Math.max(maxScrollTop, 0);

  return {
    reached: max >= pending.target,
    scrollTop: Math.min(pending.target, max),
  };
};

/**
 * Apply the pending restore to the current layout. Never clears pending for a
 * short document, and never reports the clamped offset as settled.
 */
export const applyPendingScrollRestore = (
  state: EditorScrollState,
  maxScrollTop: number,
): PendingScrollRestoreResult => {
  const { pending } = state;

  if (!pending) return { scrollTop: null, settledScrollTop: null, state };

  if (pending.documentId !== state.documentId) {
    // A pending target from another document must never steer this one.
    return {
      scrollTop: null,
      settledScrollTop: null,
      state: { ...state, appliedMaxScrollTop: null, appliedScrollTop: null, pending: null },
    };
  }

  const max = Math.max(maxScrollTop, 0);
  const plan = planPendingScrollRestore(pending, max);

  if (plan.reached) {
    return {
      scrollTop: plan.scrollTop,
      settledScrollTop: pending.target,
      state: {
        ...state,
        appliedMaxScrollTop: null,
        appliedScrollTop: null,
        lastScrollTop: pending.target,
        pending: null,
      },
    };
  }

  return {
    scrollTop: plan.scrollTop > 0 ? plan.scrollTop : null,
    settledScrollTop: null,
    state: {
      ...state,
      appliedMaxScrollTop: max,
      appliedScrollTop: plan.scrollTop > 0 ? plan.scrollTop : null,
    },
  };
};

const sameOffset = (a: number, b: number) => Math.abs(a - b) < 1;

const adoptScrollTop = (state: EditorScrollState, scrollTop: number): EditorScrollTransition => ({
  rememberScrollTop: scrollTop,
  scheduleRestore: false,
  state: {
    ...state,
    appliedMaxScrollTop: null,
    appliedScrollTop: null,
    fromUserGesture: false,
    lastScrollTop: scrollTop,
    pending: null,
  },
});

/**
 * Existing guard for a lost scroll position on a rich-text document: content
 * re-rendering can drop the host to 0 while a user scroll to top should be
 * respected. Only used when no restore is pending.
 */
export const shouldRestoreEditorScroll = ({
  isUserInteractingWithEditor,
  maxScrollTop,
  nextScrollTop,
  previousScrollTop,
}: {
  isUserInteractingWithEditor: boolean;
  maxScrollTop: number;
  nextScrollTop: number;
  previousScrollTop: number;
}) =>
  previousScrollTop > 0 &&
  nextScrollTop === 0 &&
  maxScrollTop >= previousScrollTop &&
  !isUserInteractingWithEditor;

const SCROLL_GESTURE_KEYS = new Set([
  ' ',
  'ArrowDown',
  'ArrowUp',
  'End',
  'Home',
  'PageDown',
  'PageUp',
  'Spacebar',
]);

/** Keyboard keys that scroll the focused scroll host. */
export const isScrollGestureKey = (key: string) => SCROLL_GESTURE_KEYS.has(key);

/**
 * Decide what a scroll event or a real reader gesture does to the restore.
 *
 * While a restore is pending, only layout noise is ignored: the offset our own
 * restore applies, the browser clamping down to a shrinking `maxScrollTop`, a
 * late programmatic event, or the untouched top before anything was applied.
 * Any other move — including a reader scrolling all the way back to the top
 * after the clamped offset was applied (a wheel over the sandboxed HTML frame
 * surfaces only as this host scroll) — was the reader scrolling, so the offset
 * is adopted and pending is cancelled. An explicit `gesture` event always
 * cancels a pending restore and marks the scroll it produces as the reader's.
 */
export const reduceEditorScrollEvent = (
  state: EditorScrollState,
  event: EditorScrollEvent,
): EditorScrollTransition => {
  const scrollTop = Math.max(event.scrollTop, 0);

  if (event.type === 'gesture') {
    const adopted = state.pending
      ? adoptScrollTop(state, scrollTop)
      : { rememberScrollTop: null, scheduleRestore: false, state };

    // Whatever scroll this gesture produces is the reader's own position.
    return { ...adopted, state: { ...adopted.state, fromUserGesture: true } };
  }

  if (state.fromUserGesture) {
    return adoptScrollTop(state, scrollTop);
  }

  const maxScrollTop = Math.max(event.maxScrollTop, 0);
  const { pending } = state;

  if (pending && pending.documentId === state.documentId) {
    const clamped = Math.min(pending.target, maxScrollTop);
    const appliedOffset = state.appliedScrollTop ?? 0;
    const appliedMaxScrollTop = state.appliedMaxScrollTop;
    // Scroll anchoring moves the viewport by the same amount the content grew.
    // On a tall HTML page that lands on the new bottom right after the frame
    // reports its height; no reader gesture caused it.
    const anchoredWithGrowth =
      appliedMaxScrollTop !== null &&
      maxScrollTop > appliedMaxScrollTop &&
      sameOffset(scrollTop, appliedOffset + (maxScrollTop - appliedMaxScrollTop));
    const isLayoutNoise =
      // a late scroll event for the offset the restore itself applied
      (state.appliedScrollTop !== null && sameOffset(scrollTop, state.appliedScrollTop)) ||
      // the offset the restore aims for at the current height (the clamped
      // bottom while the content is short)
      sameOffset(scrollTop, clamped) ||
      // the browser clamping down to a shrinking maxScrollTop, or anchoring to
      // the bottom of content that just grew (e.g. the measured HTML frame)
      anchoredWithGrowth ||
      (sameOffset(scrollTop, maxScrollTop) &&
        (state.appliedScrollTop === null || scrollTop <= appliedOffset + 1)) ||
      // still at the top before anything was applied: reset/empty content
      (scrollTop <= 0 && (state.appliedScrollTop === null || state.appliedScrollTop <= 0));

    if (isLayoutNoise) {
      return { rememberScrollTop: null, scheduleRestore: true, state };
    }

    // The host moved to a position the restore did not ask for (including the
    // top when a wheel over the sandboxed frame chained through to the host):
    // the reader scrolled. Adopt it.
    return adoptScrollTop(state, scrollTop);
  }

  if (
    shouldRestoreEditorScroll({
      isUserInteractingWithEditor: event.isUserInteracting ?? false,
      maxScrollTop,
      nextScrollTop: scrollTop,
      previousScrollTop: state.lastScrollTop,
    })
  ) {
    return { rememberScrollTop: null, scheduleRestore: true, state };
  }

  return adoptScrollTop(state, scrollTop);
};
