# 021 — Restore the remembered scroll offset for HTML Docs pages after an in-place switch

Status: accepted
Date: 2026-12-28

## Context

Every page remembers its own scroll offset for the tab's lifetime
(`editorScrollMemory`): switching documents in place (ResourceManager renders
PageEditor without a key) puts the reader back where they left off. The F-025
evaluator observed that for Docs HTML pages (`custom/html`) the restore lands at
~419px instead of the remembered 1200px after an in-place switch, while
rich-text pages restore correctly (1200 → away → back → 1200).

Two things compound:

1. `HtmlDocumentFrame` → `HtmlPreviewIframe` starts at `defaultHeight={480}`
   and only later reports its measured height (e.g. 3178px). In that first
   frame the artifact column plus likes/comments give `contentWrapper` a small
   `maxScrollTop` (419px in the evaluator's fixture), so the initial restore is
   clamped there.
2. The restore is disarmed instead of waiting for the growth:
   - `PageEditor.tsx` `handleEditorScroll`'s pending branch treats a scroll
     event as the user scrolling whenever `isUserInteractingWithEditor()` is
     true (pointer inside the pane or focus still inside it). The clamped
     419px scroll event then clears `pendingDocumentRestoreRef` and writes 419
     into `lastEditorScrollTopRef` and `rememberEditorScrollTop(docId, 419)`.
   - The `ResizeObserver` that retries the restore on content growth is
     attached once on mount to `editorContentRef.current`; switching
     rich-text ↔ HTML swaps that DOM node (two JSX branches), so the observer
     can watch a detached node exactly when the iframe reports its height.

## Decision

Fix it inside the page editor (no server/schema/data change, no `@lobehub/ui`
change; `HtmlDocumentFrame` may only gain a readiness/height callback if the
editor needs it — the `window.storage` bridge stays as it is):

- Make the pending restore explicit: `{ documentId, target }`. A clamped
  programmatic scroll never clears it and never writes the clamped offset into
  `lastEditorScrollTopRef` / `rememberEditorScrollTop`. It is cleared only when
  the scroll host reaches the remembered offset, the document changes, or a
  real user scroll gesture (wheel / touch / keyboard on the scroll host)
  cancels it — not by the pointer-inside/activeElement heuristic.
- Re-run the restore on every growth of the current content box: observe the
  live `editorContentRef` node (callback ref / state, re-armed per branch and
  document) so the iframe height message (480 → 3178) and late content
  (comments, likes) retrigger it.
- Once the target is reachable, restore to it and clear pending; a document
  that genuinely stays shorter lands at its `maxScrollTop` and pending never
  blocks later user scrolling (the first real gesture cancels it).
- Rich-text restore behaviour stays unchanged; fresh documents still start at
  the top and a reload still starts at the top.

## Consequences

- In-place switch to an HTML page with a remembered offset lands on that
  offset instead of near the top; the stored session offset is no longer
  overwritten by a clamped transient value.
- A reader who scrolls during the first frames of an HTML page keeps their
  own position (their gesture cancels the pending restore).
- The restore logic becomes gesture-based instead of pointer/focus-based; the
  pure decision can be unit-tested, while the layout timing still needs a
  real-browser check.

## Alternatives

- **Wait for `HtmlDocumentFrame` to signal measured height before restoring**
  — solves the clamp but still needs the pending state and the observer fix,
  and a rich-text page whose images load late has the same growth problem, so
  the content-box observer is the general fix; an optional ready callback may
  be added on top.
- **Re-key `PageEditor` on documentId so the editor remounts per document** —
  remounting would reset editor/collab state and is a much larger behavioural
  change than a scroll restore.
- **Drop scroll memory for HTML pages** — loses a useful behaviour for the
  pages where it matters most (long reports).

## Revisit if

- HTML frames report heights in several steps often enough that a short quiet
  period (or an explicit frame-ready signal) is needed to stop re-aiming.
- The gesture list misses a real scroll mechanism (e.g. accessibility
  scroll commands, scrollbar dragging) that readers use during load.
