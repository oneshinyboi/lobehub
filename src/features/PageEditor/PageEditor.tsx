'use client';

import { DEFAULT_BLOCK_ANCHOR_PADDING, EditorProvider } from '@lobehub/editor/react';
import { cssVar, Flexbox } from '@lobehub/ui';
import type { FC, MouseEvent, ReactNode, UIEvent } from 'react';
import { memo, useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';

import PageEditorSkeleton from '@/components/Skeleton/PageEditor';
import type { ComposerTarget } from '@/features/Conversation/types';
import CharLimitBanner from '@/features/EditorCanvas/CharLimitBanner';
import DiffAllToolbar from '@/features/EditorCanvas/DiffAllToolbar';
import PageMetaBar from '@/features/PageEditor/PageMetaBar';
import WideScreenContainer from '@/features/WideScreenContainer';
import { useRegisterFilesHotkeys } from '@/hooks/useHotkeys';
import { usePermission } from '@/hooks/usePermission';
import { pageActions } from '@/store/page';
import { isMobileSurface } from '@/utils/mobileSurface';
import { StyleSheet } from '@/utils/styles';

import { focusEditorAtBlankPoint } from './blankAreaClick';
import CollabBlockedBanner from './collab/CollabBlockedBanner';
import { usePageCollabEligible, usePageCollabEnabled } from './collab/usePageCollab';
import DocumentComments from './DocumentComments';
import BlockCommentMarker from './DocumentComments/BlockCommentMarker';
import { DocumentCommentsProvider } from './DocumentComments/context';
import DocumentCommentsPanel from './DocumentComments/Gutter';
import { GUTTER_COLUMN_ATTRIBUTE } from './DocumentComments/Gutter/useGutterLayout';
import DocumentLikes from './DocumentLikes';
import EditorCanvas from './EditorCanvas';
import { recallEditorScrollTop, rememberEditorScrollTop } from './editorScrollMemory';
import type { EditorScrollState } from './editorScrollRestore';
import {
  applyPendingScrollRestore,
  createDocumentScrollState,
  isScrollGestureKey,
  reduceEditorScrollEvent,
} from './editorScrollRestore';
import Header from './Header';
import HtmlPageBody, { useIsHtmlPage } from './HtmlPageBody';
import LockedAlert from './LockedAlert';
import LockStatusBanner from './LockStatusBanner';
import { PageAgentProvider } from './PageAgentProvider';
import { PageEditorProvider } from './PageEditorProvider';
import RightPanel from './RightPanel';
import { usePageAgentPanelControl } from './RightPanel/OverrideContext';
import { usePageEditorStore } from './store';
import TableOfContents from './TableOfContents';
import TitleSection from './TitleSection';
import { usePageBodyInteractions } from './usePageBodyInteractions';
import { usePageEditable } from './usePageEditable';

/**
 * Header slot for PageEditor.
 * - `undefined` (default): render the built-in `<Header />`
 * - `null`: render no header
 * - any other ReactNode: render the provided node in place of the built-in header
 *
 * Custom headers are rendered inside the PageEditor provider tree, so they can
 * call hooks like `usePageEditorStore` and reuse internal pieces such as `useMenu`.
 */
type PageEditorHeader = ReactNode | null;

const getMaxScrollTop = (node: HTMLElement) => Math.max(node.scrollHeight - node.clientHeight, 0);

// Never mutated in place: every scroll event/restore replaces the ref's state.
const INITIAL_EDITOR_SCROLL_STATE: EditorScrollState = {
  appliedMaxScrollTop: null,
  appliedScrollTop: null,
  documentId: undefined,
  fromUserGesture: false,
  lastScrollTop: 0,
  pending: null,
};

const styles = StyleSheet.create({
  artifactContent: {
    // The row (contentWrapper) is the scroll host. Stretching this column to the
    // row's viewport height would make its `overflow: hidden` frame wrapper
    // shrink to fit and clip the auto-height HTML frame, leaving the scroll host
    // nothing to scroll. Keeping the column at its content height lets the frame
    // grow to its full measured height and the likes + comments follow below it.
    alignSelf: 'flex-start',
    minWidth: 0,
    paddingBlock: 24,
    paddingInline: 24,
  },
  contentWrapper: {
    containerType: 'inline-size',
    display: 'flex',
    flex: 1,
    minHeight: 0,
    overflowY: 'auto',
    position: 'relative',
  },
  editorContainer: {
    minHeight: 0,
    minWidth: 0,
    overflow: 'hidden',
    position: 'relative',
  },
  editorContent: {
    paddingInline: DEFAULT_BLOCK_ANCHOR_PADDING,
    position: 'relative',
  },
  // Touch has no hover, so no block handle or line comment marker needs the
  // side gutters; on a phone they would take a third of the width.
  editorContentMobile: {
    position: 'relative',
  },
});

interface PageEditorProps {
  /** Composer that receives selections created by the Ask Copilot toolbar item. */
  askCopilotTarget?: ComposerTarget;
  emoji?: string;
  /**
   * When true, the header spans the full editor width above the body and the
   * right panel only fills the body area. Defaults to false (header sits in
   * the left column only, right panel runs floor-to-ceiling).
   */
  fullWidthHeader?: boolean;
  header?: PageEditorHeader;
  knowledgeBaseId?: string;
  /**
   * Make the page title/emoji read-only while keeping the body editable. Set for
   * managed docs whose identity lives elsewhere (e.g. a skill's `SKILL.md`
   * index — see {@link PublicState.metaReadOnly}).
   */
  metaReadOnly?: boolean;
  onBack?: () => void;
  onDelete?: () => void;
  onDocumentIdChange?: (newId: string) => void;
  onEmojiChange?: (emoji: string | undefined) => void;
  onSave?: () => void;
  onTitleChange?: (title: string) => void;
  pageId?: string;
  /**
   * Render the built-in right panel (page copilot / history). Defaults to true.
   * Set false when an outer layout supplies its own right panel (e.g. the
   * agent-document route keeps the agent working sidebar instead).
   */
  rightPanel?: boolean;
  /**
   * Whether PageEditor should sync its page-copilot agent into the global
   * agent/chat stores. Defaults to true for normal Pages. Set false when the
   * editor is embedded under an existing agent layout that must preserve its
   * own active agent and topic state.
   */
  syncPageAgentActiveState?: boolean;
  title?: string;
}

interface PageEditorCanvasProps {
  askCopilotTarget?: ComposerTarget;
  fullWidthHeader?: boolean;
  header?: PageEditorHeader;
  rightPanel?: boolean;
}

const PageEditorCanvas = memo<PageEditorCanvasProps>((props) => {
  const { askCopilotTarget, header, fullWidthHeader, rightPanel } = props;
  const showRightPanel = rightPanel !== false;
  const mobile = isMobileSurface();
  const editable = usePageEditable();
  const editor = usePageEditorStore((s) => s.editor);
  const documentId = usePageEditorStore((s) => s.documentId);
  const isHtmlPage = useIsHtmlPage(documentId);
  const resizeFrameRef = useRef<number | undefined>(undefined);
  const restoreScrollFrameRef = useRef<number | undefined>(undefined);
  const isRestoringScrollRef = useRef(false);
  const isPointerInsideEditorPaneRef = useRef(false);
  // Explicit pending restore: { documentId, target }. A clamped programmatic
  // scroll never clears it and never overwrites the remembered offset; only
  // reaching the target, a document change, or a real scroll gesture resolves
  // it (see editorScrollRestore.ts).
  const editorScrollStateRef = useRef<EditorScrollState>(INITIAL_EDITOR_SCROLL_STATE);
  const editorPaneRef = useRef<HTMLDivElement>(null);
  const contentWrapperRef = useRef<HTMLDivElement>(null);
  const editorContentRef = useRef<HTMLDivElement>(null);
  // Scroll anchoring stays enabled normally (panel/resize widen-remounts rely
  // on it to recover the reader's offset); only while a restore is pending do
  // we disable it so measured-frame growth cannot jump the viewport to the new
  // bottom before the restore aims at the remembered offset.
  const setEditorScrollState = useCallback((state: EditorScrollState) => {
    editorScrollStateRef.current = state;

    const node = contentWrapperRef.current;
    if (!node) return;

    if (state.pending) {
      node.style.setProperty('overflow-anchor', 'none');
    } else {
      node.style.removeProperty('overflow-anchor');
    }
  }, []);
  // In a workspace, DocumentCommentsProvider keys its subtree by documentId,
  // so an in-place switch remounts the scroll host and the pane as well as the
  // content node. Track every live DOM node through a callback ref + state so
  // observers and gesture listeners re-arm on the current nodes instead of
  // staying attached to detached ones.
  const [editorPaneNode, setEditorPaneNode] = useState<HTMLDivElement | null>(null);
  const [contentWrapperNode, setContentWrapperNode] = useState<HTMLDivElement | null>(null);
  const [editorContentNode, setEditorContentNode] = useState<HTMLDivElement | null>(null);
  const handleEditorPaneRef = useCallback((node: HTMLDivElement | null) => {
    editorPaneRef.current = node;
    setEditorPaneNode(node);
  }, []);
  const handleContentWrapperRef = useCallback(
    (node: HTMLDivElement | null) => {
      contentWrapperRef.current = node;
      setContentWrapperNode(node);
      setEditorScrollState(editorScrollStateRef.current);
    },
    [setEditorScrollState],
  );
  const handleEditorContentRef = useCallback((node: HTMLDivElement | null) => {
    editorContentRef.current = node;
    setEditorContentNode(node);
  }, []);

  const isUserInteractingWithEditor = useCallback(() => {
    if (isPointerInsideEditorPaneRef.current) return true;

    const activeElement = document.activeElement;
    return !!activeElement && !!editorPaneRef.current?.contains(activeElement);
  }, []);

  const applyProgrammaticScroll = useCallback((node: HTMLDivElement, scrollTop: number) => {
    isRestoringScrollRef.current = true;
    node.scrollTop = scrollTop;

    if (typeof window === 'undefined') {
      isRestoringScrollRef.current = false;
      return;
    }

    window.requestAnimationFrame(() => {
      isRestoringScrollRef.current = false;
    });
  }, []);

  const restoreEditorScrollPosition = useCallback(() => {
    const node = contentWrapperRef.current;
    if (!node || typeof window === 'undefined') return;

    const maxScrollTop = getMaxScrollTop(node);
    const state = editorScrollStateRef.current;

    if (state.pending) {
      const restored = applyPendingScrollRestore(state, maxScrollTop);
      setEditorScrollState(restored.state);

      if (restored.settledScrollTop !== null) {
        rememberEditorScrollTop(restored.state.documentId, restored.settledScrollTop);
      }

      const targetScrollTop = restored.scrollTop;
      if (targetScrollTop === null || targetScrollTop <= 0 || node.scrollTop === targetScrollTop) {
        return;
      }

      applyProgrammaticScroll(node, targetScrollTop);
      return;
    }

    // No pending restore: hold the settled offset across layout changes while
    // the content still allows it (rich-text restore behaviour).
    const targetScrollTop = Math.min(state.lastScrollTop, maxScrollTop);
    if (targetScrollTop <= 0 || node.scrollTop === targetScrollTop) return;

    applyProgrammaticScroll(node, targetScrollTop);
  }, [applyProgrammaticScroll, setEditorScrollState]);

  const scheduleRestoreEditorScrollPosition = useCallback(() => {
    if (typeof window === 'undefined') return;

    if (restoreScrollFrameRef.current) {
      window.cancelAnimationFrame(restoreScrollFrameRef.current);
    }

    restoreScrollFrameRef.current = window.requestAnimationFrame(() => {
      restoreScrollFrameRef.current = undefined;
      restoreEditorScrollPosition();
    });
  }, [restoreEditorScrollPosition]);

  const handleEditorScroll = useCallback(
    (event: UIEvent<HTMLDivElement>) => {
      if (isRestoringScrollRef.current) return;

      const node = event.currentTarget;
      const transition = reduceEditorScrollEvent(editorScrollStateRef.current, {
        isUserInteracting: isUserInteractingWithEditor(),
        maxScrollTop: getMaxScrollTop(node),
        scrollTop: node.scrollTop,
        type: 'scroll',
      });

      setEditorScrollState(transition.state);

      if (transition.rememberScrollTop !== null) {
        rememberEditorScrollTop(transition.state.documentId, transition.rememberScrollTop);
      }

      if (transition.scheduleRestore) scheduleRestoreEditorScrollPosition();
    },
    [isUserInteractingWithEditor, scheduleRestoreEditorScrollPosition, setEditorScrollState],
  );

  const handleUserScrollGesture = useCallback(() => {
    const state = editorScrollStateRef.current;
    if (!state.pending) return;

    const node = contentWrapperRef.current;
    const transition = reduceEditorScrollEvent(state, {
      scrollTop: node?.scrollTop ?? state.lastScrollTop,
      type: 'gesture',
    });

    setEditorScrollState(transition.state);
    if (transition.rememberScrollTop !== null) {
      rememberEditorScrollTop(transition.state.documentId, transition.rememberScrollTop);
    }

    // The reader's own scrolling wins over a restore that was still queued.
    if (restoreScrollFrameRef.current && typeof window !== 'undefined') {
      window.cancelAnimationFrame(restoreScrollFrameRef.current);
      restoreScrollFrameRef.current = undefined;
    }
  }, [setEditorScrollState]);

  // A real scroll gesture cancels a pending restore; the pointer-inside and
  // activeElement heuristic must not. Listen on the live scroll host itself
  // (in a workspace a document switch remounts it, so re-arm with the node).
  useLayoutEffect(() => {
    const node = contentWrapperNode;
    if (!node) return;

    const onWheel = (event: WheelEvent) => {
      if (event.deltaY === 0) return;
      handleUserScrollGesture();
    };
    const onTouch = () => handleUserScrollGesture();
    const onKeyDown = (event: KeyboardEvent) => {
      if (isScrollGestureKey(event.key)) handleUserScrollGesture();
    };

    node.addEventListener('wheel', onWheel, { passive: true });
    node.addEventListener('touchstart', onTouch, { passive: true });
    node.addEventListener('touchmove', onTouch, { passive: true });
    node.addEventListener('keydown', onKeyDown);

    return () => {
      node.removeEventListener('wheel', onWheel);
      node.removeEventListener('touchstart', onTouch);
      node.removeEventListener('touchmove', onTouch);
      node.removeEventListener('keydown', onKeyDown);
    };
  }, [contentWrapperNode, handleUserScrollGesture]);

  // Every document keeps its own scroll offset. Switching documents in place
  // (ResourceManager renders PageEditor without a key) must not carry the
  // previous document's offset over: a never-opened document starts at the
  // top, a revisited one returns to where the reader left off once its
  // content has loaded.
  useLayoutEffect(() => {
    if (editorScrollStateRef.current.documentId === documentId) return;

    const rememberedScrollTop = recallEditorScrollTop(documentId);
    const nextState = createDocumentScrollState(documentId, rememberedScrollTop);
    setEditorScrollState(nextState);

    const node = contentWrapperRef.current;
    if (!node) return;

    if (node.scrollTop !== 0) {
      isRestoringScrollRef.current = true;
      node.scrollTop = 0;
      if (typeof window !== 'undefined') {
        window.requestAnimationFrame(() => {
          isRestoringScrollRef.current = false;
        });
      } else {
        isRestoringScrollRef.current = false;
      }
    }

    if (editorScrollStateRef.current.pending) scheduleRestoreEditorScrollPosition();
  }, [documentId, scheduleRestoreEditorScrollPosition, setEditorScrollState]);

  // Document content arrives asynchronously (SWR), and an HTML frame reports
  // its measured height only after the first frames; the pane itself doesn't
  // resize when the content grows, so watch the live content box to know when
  // the remembered offset becomes reachable. `editorContentNode` changes when
  // the rich-text ↔ HTML branch switch swaps the DOM node.
  useEffect(() => {
    const node = editorContentNode;
    if (!node || typeof ResizeObserver === 'undefined') return;

    const observer = new ResizeObserver(() => {
      if (editorScrollStateRef.current.pending) scheduleRestoreEditorScrollPosition();
    });
    observer.observe(node);

    return () => {
      observer.disconnect();
    };
  }, [editorContentNode, scheduleRestoreEditorScrollPosition]);

  const notifyEditorLayoutChange = useCallback(() => {
    if (typeof window === 'undefined') return;

    if (resizeFrameRef.current) {
      window.cancelAnimationFrame(resizeFrameRef.current);
    }

    resizeFrameRef.current = window.requestAnimationFrame(() => {
      resizeFrameRef.current = undefined;
      window.dispatchEvent(new Event('resize'));
      scheduleRestoreEditorScrollPosition();
    });
  }, [scheduleRestoreEditorScrollPosition]);

  useEffect(() => {
    const node = editorPaneNode;
    if (!node || typeof ResizeObserver === 'undefined') return;

    const observer = new ResizeObserver(() => notifyEditorLayoutChange());
    observer.observe(node);

    return () => {
      observer.disconnect();
    };
  }, [editorPaneNode, notifyEditorLayoutChange]);

  useEffect(
    () => () => {
      if (resizeFrameRef.current && typeof window !== 'undefined') {
        window.cancelAnimationFrame(resizeFrameRef.current);
      }
      if (restoreScrollFrameRef.current && typeof window !== 'undefined') {
        window.cancelAnimationFrame(restoreScrollFrameRef.current);
      }
    },
    [],
  );

  // Register Files scope and save document hotkey
  useRegisterFilesHotkeys();

  // ArrowUp / Backspace from the top of the body into the title, and a click
  // below the last block to keep writing.
  usePageBodyInteractions(editor, editorContentRef);

  // A click on the column's blank space (page margins, below the body). Only
  // clicks that land on a layout wrapper of the content count: anything inside
  // it — the title, banners, the line comment marker, likes, comments — is a
  // control of its own and must keep its focus.
  const handleBlankAreaClick = useCallback(
    (event: MouseEvent<HTMLDivElement>) => {
      if (!editable) return;

      const content = editorContentRef.current;
      const target = event.target;
      if (!content || !(target instanceof Node) || !target.contains(content)) return;

      focusEditorAtBlankPoint(editor, event);
    },
    [editable, editor],
  );

  const headerSlot = header === undefined ? <Header /> : header;

  const editorPane = (
    <Flexbox
      flex={1}
      height={'100%'}
      ref={handleEditorPaneRef}
      style={styles.editorContainer}
      onPointerEnter={() => {
        isPointerInsideEditorPaneRef.current = true;
      }}
      onPointerLeave={() => {
        isPointerInsideEditorPaneRef.current = false;
      }}
    >
      {!fullWidthHeader && headerSlot}
      <Flexbox
        horizontal
        height={'100%'}
        ref={handleContentWrapperRef}
        style={styles.contentWrapper}
        width={'100%'}
        onScroll={handleEditorScroll}
      >
        {isHtmlPage ? (
          // An artifact is a finished, self-styled page: it gets the pane's full
          // width instead of the reading column, and no editable title above it
          // (the header carries the title; the HTML has its own heading).
          <Flexbox flex={1} gap={24} ref={handleEditorContentRef} style={styles.artifactContent}>
            <HtmlPageBody />
            <WideScreenContainer>
              {documentId && <DocumentLikes documentId={documentId} key={documentId} />}
              <DocumentComments />
            </WideScreenContainer>
          </Flexbox>
        ) : (
          <WideScreenContainer
            wrapperStyle={{ cursor: editable ? 'text' : 'default' }}
            onChange={notifyEditorLayoutChange}
            onClick={handleBlankAreaClick}
          >
            <Flexbox
              flex={1}
              ref={handleEditorContentRef}
              style={mobile ? styles.editorContentMobile : styles.editorContent}
              {...{ [GUTTER_COLUMN_ATTRIBUTE]: true }}
            >
              <TitleSection />
              <PageMetaBar />
              {/* Surfaces local heartbeat health (unstable/lost) for the holder.
                  Suppressed when LockedAlert is showing — see LockStatusBanner. */}
              <LockStatusBanner />
              {/* Prominent in-body notice when another member holds the lock; the
                  compact status badge lives in the Header (EditingIndicator). */}
              <LockedAlert />
              {/* Plan page-size limit: refused-save notice and near-limit warning. */}
              <CharLimitBanner sticky documentId={documentId} />
              <CollabBlockedBanner />
              <EditorCanvas askCopilotTarget={askCopilotTarget} />
              {!mobile && <BlockCommentMarker hostRef={editorContentRef} />}
              {documentId && <DocumentLikes documentId={documentId} key={documentId} />}
              <DocumentComments />
            </Flexbox>
          </WideScreenContainer>
        )}
      </Flexbox>
      {!isHtmlPage && (
        <TableOfContents contentRef={editorContentRef} scrollRef={contentWrapperRef} />
      )}
      {documentId && <DiffAllToolbar documentId={documentId} editor={editor} />}
    </Flexbox>
  );

  // Comment state is hosted above every surface that reads it: the header's
  // toggle, the list below the body and the panel beside it share one set of
  // caches, and the panel's cards follow the body pane's scroll.
  const withComments = (node: ReactNode) => (
    <DocumentCommentsProvider
      documentId={documentId}
      paneRef={contentWrapperRef}
      panelAvailable={showRightPanel}
    >
      {node}
    </DocumentCommentsProvider>
  );

  if (fullWidthHeader) {
    return withComments(
      <Flexbox height={'100%'} style={{ backgroundColor: cssVar.colorBgContainer }} width={'100%'}>
        {headerSlot}
        <Flexbox horizontal flex={1} style={{ minHeight: 0 }} width={'100%'}>
          {editorPane}
          {showRightPanel && <DocumentCommentsPanel />}
          {showRightPanel && <RightPanel />}
        </Flexbox>
      </Flexbox>,
    );
  }

  return withComments(
    <Flexbox
      horizontal
      height={'100%'}
      style={{ backgroundColor: cssVar.colorBgContainer }}
      width={'100%'}
    >
      {editorPane}
      {showRightPanel && <DocumentCommentsPanel />}
      {showRightPanel && <RightPanel />}
    </Flexbox>,
  );
});

/**
 * Edit a page
 *
 * A reusable component. Should NOT depend on context.
 */
export const PageEditor: FC<PageEditorProps> = ({
  askCopilotTarget,
  pageId,
  header,
  fullWidthHeader,
  knowledgeBaseId,
  metaReadOnly,
  onDocumentIdChange,
  onEmojiChange,
  onSave,
  onTitleChange,
  onBack,
  title,
  emoji,
  rightPanel,
  syncPageAgentActiveState,
}) => {
  const { allowed: canEdit } = usePermission('edit_own_content');
  // Resolved like the editor's own panel (a modal overrides the global
  // preference), so the loading skeleton reserves exactly the panel that opens.
  const { expand: panelExpand } = usePageAgentPanelControl();
  const collabEnabled = usePageCollabEnabled();
  // Known once the document loads; a SKILL.md then leaves the room path.
  const collabEligible = usePageCollabEligible(pageId);
  const [collabEpoch, setCollabEpoch] = useState(0);
  const handleCollabReset = useCallback(() => setCollabEpoch((epoch) => epoch + 1), []);

  return (
    <PageAgentProvider
      fallback={<PageEditorSkeleton panelOpen={rightPanel !== false && panelExpand} />}
      pageId={pageId}
      syncActiveAgent={syncPageAgentActiveState}
    >
      {/* A collaboration binding lives for the editor kernel's lifetime, so each room gets a
          fresh kernel, and a document that leaves the room path drops the binding. */}
      <EditorProvider
        key={collabEnabled ? `${pageId}:${collabEligible ? collabEpoch : 'stored'}` : undefined}
      >
        <PageEditorProvider
          emoji={emoji}
          knowledgeBaseId={knowledgeBaseId}
          metaReadOnly={metaReadOnly}
          pageId={pageId}
          title={title}
          onBack={onBack}
          onCollabReset={collabEnabled ? handleCollabReset : undefined}
          onDocumentIdChange={onDocumentIdChange}
          onDelete={() => {
            if (!canEdit) return;

            pageActions.deletePage(pageId || '');
          }}
          onEmojiChange={(emoji) => {
            if (!canEdit) return;

            onEmojiChange?.(emoji);
          }}
          onSave={() => {
            if (!canEdit) return;

            onSave?.();
          }}
          onTitleChange={(nextTitle) => {
            if (!canEdit) return;

            onTitleChange?.(nextTitle);
          }}
        >
          <PageEditorCanvas
            askCopilotTarget={askCopilotTarget}
            fullWidthHeader={fullWidthHeader}
            header={header}
            rightPanel={rightPanel}
          />
        </PageEditorProvider>
      </EditorProvider>
    </PageAgentProvider>
  );
};
