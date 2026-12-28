import { describe, expect, it } from 'vitest';

import {
  applyPendingScrollRestore,
  createDocumentScrollState,
  isScrollGestureKey,
  planPendingScrollRestore,
  reduceEditorScrollEvent,
  shouldRestoreEditorScroll,
} from './editorScrollRestore';

describe('editorScrollRestore', () => {
  it('keeps pending for a clamped scroll event even with the pointer inside and no gesture', () => {
    // Switching back to a tall HTML page remembered at 1200px: the iframe is
    // still at its default height, so the host clamps to 419px. The reader has
    // not scrolled, even though the pointer sits inside the pane.
    const pending = createDocumentScrollState('doc-html', 1200);
    const clamped = applyPendingScrollRestore(pending, 419);

    expect(clamped.scrollTop).toBe(419);
    expect(clamped.settledScrollTop).toBeNull();
    expect(clamped.state.pending).toEqual({ documentId: 'doc-html', target: 1200 });

    const transition = reduceEditorScrollEvent(clamped.state, {
      isUserInteracting: true,
      maxScrollTop: 419,
      scrollTop: 419,
      type: 'scroll',
    });

    expect(transition.state.pending).toEqual({ documentId: 'doc-html', target: 1200 });
    expect(transition.state.lastScrollTop).toBe(1200);
    expect(transition.rememberScrollTop).toBeNull();
    expect(transition.scheduleRestore).toBe(true);

    // A late event from that programmatic move, arriving after the content has
    // grown, is still not the reader scrolling.
    const lateEvent = reduceEditorScrollEvent(clamped.state, {
      isUserInteracting: true,
      maxScrollTop: 3178,
      scrollTop: 419,
      type: 'scroll',
    });

    expect(lateEvent.state.pending).toEqual({ documentId: 'doc-html', target: 1200 });
    expect(lateEvent.state.lastScrollTop).toBe(1200);
    expect(lateEvent.rememberScrollTop).toBeNull();

    // A browser clamp after the content shrinks is layout noise as well.
    const shrunk = reduceEditorScrollEvent(clamped.state, {
      isUserInteracting: true,
      maxScrollTop: 300,
      scrollTop: 300,
      type: 'scroll',
    });

    expect(shrunk.state.pending).toEqual({ documentId: 'doc-html', target: 1200 });
    expect(shrunk.state.lastScrollTop).toBe(1200);
    expect(shrunk.rememberScrollTop).toBeNull();
  });

  it('does not adopt a scroll-anchor jump when the measured frame grows the content', () => {
    const pending = createDocumentScrollState('doc-tall', 1200);
    const clamped = applyPendingScrollRestore(pending, 519);

    expect(clamped.scrollTop).toBe(519);
    expect(clamped.state.appliedMaxScrollTop).toBe(519);

    // The iframe measures 3178px: browser scroll anchoring moves the viewport
    // by the growth (519 → 3217), which happens to be the new bottom. This is
    // layout noise, not the reader scrolling.
    const anchorJump = reduceEditorScrollEvent(clamped.state, {
      isUserInteracting: true,
      maxScrollTop: 3217,
      scrollTop: 3217,
      type: 'scroll',
    });

    expect(anchorJump.state.pending).toEqual({ documentId: 'doc-tall', target: 1200 });
    expect(anchorJump.state.lastScrollTop).toBe(1200);
    expect(anchorJump.rememberScrollTop).toBeNull();
    expect(anchorJump.scheduleRestore).toBe(true);

    // Once the frame has measured, the pending restore reaches the remembered
    // offset and clears itself.
    const restored = applyPendingScrollRestore(anchorJump.state, 3217);

    expect(restored.scrollTop).toBe(1200);
    expect(restored.settledScrollTop).toBe(1200);
    expect(restored.state.pending).toBeNull();
    expect(restored.state.lastScrollTop).toBe(1200);

    // A move that does not match the growth shift is still the reader.
    const userScroll = reduceEditorScrollEvent(clamped.state, {
      isUserInteracting: false,
      maxScrollTop: 3217,
      scrollTop: 700,
      type: 'scroll',
    });

    expect(userScroll.state.pending).toBeNull();
    expect(userScroll.state.lastScrollTop).toBe(700);
    expect(userScroll.rememberScrollTop).toBe(700);
  });

  it('adopts a scroll to the top while pending (wheel over the sandboxed frame chains to the host)', () => {
    const pending = createDocumentScrollState('doc-delayed', 1200);
    const clamped = applyPendingScrollRestore(pending, 1035);
    expect(clamped.scrollTop).toBe(1035);
    expect(clamped.state.appliedScrollTop).toBe(1035);

    const scrolledToTop = reduceEditorScrollEvent(clamped.state, {
      isUserInteracting: false,
      maxScrollTop: 1035,
      scrollTop: 0,
      type: 'scroll',
    });

    expect(scrolledToTop.state.pending).toBeNull();
    expect(scrolledToTop.state.lastScrollTop).toBe(0);
    expect(scrolledToTop.rememberScrollTop).toBe(0);
    expect(scrolledToTop.scheduleRestore).toBe(false);
  });

  it('adopts the scroll produced by a real gesture even when it lands at the top', () => {
    const pending = createDocumentScrollState('doc-html', 1200);
    const clamped = applyPendingScrollRestore(pending, 1035).state;

    const gesture = reduceEditorScrollEvent(clamped, { scrollTop: 1035, type: 'gesture' });
    expect(gesture.state.fromUserGesture).toBe(true);

    // The pointer heuristic says "not interacting"; the gesture already decided.
    const afterGesture = reduceEditorScrollEvent(gesture.state, {
      isUserInteracting: false,
      maxScrollTop: 1035,
      scrollTop: 0,
      type: 'scroll',
    });

    expect(afterGesture.state.pending).toBeNull();
    expect(afterGesture.state.fromUserGesture).toBe(false);
    expect(afterGesture.state.lastScrollTop).toBe(0);
    expect(afterGesture.rememberScrollTop).toBe(0);
    expect(afterGesture.scheduleRestore).toBe(false);
  });

  it('cancels pending and adopts/remembers the offset on a real scroll gesture', () => {
    const pending = createDocumentScrollState('doc-html', 1200);
    const applied = applyPendingScrollRestore(pending, 419).state;

    const gesture = reduceEditorScrollEvent(applied, { scrollTop: 250, type: 'gesture' });

    expect(gesture.state.pending).toBeNull();
    expect(gesture.state.appliedScrollTop).toBeNull();
    expect(gesture.state.lastScrollTop).toBe(250);
    expect(gesture.rememberScrollTop).toBe(250);
    expect(gesture.scheduleRestore).toBe(false);

    // A scroll event that moved the host away from both the clamped position
    // and our programmatic move is the reader scrolling too (e.g. a wheel over
    // the sandboxed frame never reaches the host's own listener).
    const scrolled = reduceEditorScrollEvent(applied, {
      isUserInteracting: true,
      maxScrollTop: 419,
      scrollTop: 200,
      type: 'scroll',
    });

    expect(scrolled.state.pending).toBeNull();
    expect(scrolled.state.lastScrollTop).toBe(200);
    expect(scrolled.rememberScrollTop).toBe(200);
    expect(scrolled.scheduleRestore).toBe(false);

    // Once pending is cancelled, later normal scrolling keeps remembering.
    const next = reduceEditorScrollEvent(scrolled.state, {
      maxScrollTop: 419,
      scrollTop: 120,
      type: 'scroll',
    });

    expect(next.rememberScrollTop).toBe(120);
    expect(next.state.lastScrollTop).toBe(120);
  });

  it('restores to the remembered offset and clears pending once the target is reached', () => {
    const pending = createDocumentScrollState('doc-html', 1200);
    const clamped = applyPendingScrollRestore(pending, 419);

    expect(clamped.state.pending).not.toBeNull();

    const restored = applyPendingScrollRestore(clamped.state, 3178);

    expect(restored.scrollTop).toBe(1200);
    expect(restored.settledScrollTop).toBe(1200);
    expect(restored.state.pending).toBeNull();
    expect(restored.state.appliedScrollTop).toBeNull();
    expect(restored.state.lastScrollTop).toBe(1200);

    // The scroll event caused by that restore is no longer a pending target;
    // it simply confirms the settled offset.
    const settled = reduceEditorScrollEvent(restored.state, {
      isUserInteracting: true,
      maxScrollTop: 3178,
      scrollTop: 1200,
      type: 'scroll',
    });

    expect(settled.state.pending).toBeNull();
    expect(settled.rememberScrollTop).toBe(1200);
    expect(settled.scheduleRestore).toBe(false);
  });

  it('clamps a genuinely short document to its maxScrollTop and keeps pending until a gesture', () => {
    const pending = { documentId: 'doc-short', target: 1200 };

    expect(planPendingScrollRestore(pending, 419)).toEqual({
      reached: false,
      scrollTop: 419,
    });

    const state = createDocumentScrollState('doc-short', 1200);
    const clamped = applyPendingScrollRestore(state, 419);

    expect(clamped.scrollTop).toBe(419);
    expect(clamped.settledScrollTop).toBeNull();
    expect(clamped.state.pending).toEqual(pending);
    expect(clamped.state.lastScrollTop).toBe(1200);

    // Empty content has nothing to apply yet; pending simply waits for growth.
    expect(applyPendingScrollRestore(state, 0)).toEqual({
      scrollTop: null,
      settledScrollTop: null,
      state: { ...state, appliedMaxScrollTop: 0, appliedScrollTop: null },
    });

    // Pending never blocks later user scrolling: the first real gesture
    // cancels it and adopts where the reader is now.
    const gesture = reduceEditorScrollEvent(clamped.state, { scrollTop: 419, type: 'gesture' });

    expect(gesture.state.pending).toBeNull();
    expect(gesture.state.lastScrollTop).toBe(419);
    expect(gesture.rememberScrollTop).toBe(419);
  });

  it('resets or re-arms pending when the document changes', () => {
    const pendingHtml = createDocumentScrollState('doc-html', 1200);
    expect(pendingHtml.pending).toEqual({ documentId: 'doc-html', target: 1200 });

    const applied = applyPendingScrollRestore(pendingHtml, 419).state;
    expect(applied.appliedScrollTop).toBe(419);

    const fresh = createDocumentScrollState('doc-fresh', 0);

    expect(fresh).toEqual({
      appliedMaxScrollTop: null,
      appliedScrollTop: null,
      documentId: 'doc-fresh',
      fromUserGesture: false,
      lastScrollTop: 0,
      pending: null,
    });

    const revisiting = createDocumentScrollState('doc-revisited', 800);

    expect(revisiting.pending).toEqual({ documentId: 'doc-revisited', target: 800 });
    expect(revisiting.lastScrollTop).toBe(800);
    expect(revisiting.appliedScrollTop).toBeNull();
  });

  it('keeps the rich-text reset guard for non-pending scrolls', () => {
    expect(
      shouldRestoreEditorScroll({
        isUserInteractingWithEditor: false,
        maxScrollTop: 2000,
        nextScrollTop: 0,
        previousScrollTop: 1200,
      }),
    ).toBe(true);

    expect(
      shouldRestoreEditorScroll({
        isUserInteractingWithEditor: true,
        maxScrollTop: 2000,
        nextScrollTop: 0,
        previousScrollTop: 1200,
      }),
    ).toBe(false);
  });

  it('recognises the keyboard keys that scroll the host', () => {
    expect(isScrollGestureKey('PageDown')).toBe(true);
    expect(isScrollGestureKey('ArrowUp')).toBe(true);
    expect(isScrollGestureKey(' ')).toBe(true);
    expect(isScrollGestureKey('a')).toBe(false);
  });
});
