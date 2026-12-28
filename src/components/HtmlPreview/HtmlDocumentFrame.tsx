import { HtmlPreviewIframe } from '@lobehub/ui';
import * as stylex from '@stylexjs/stylex';
import { useEffect, useMemo, useRef, useState } from 'react';

import { documentKvService } from '@/services/documentKv';

import { createDocumentKvMessageHandler, injectDocumentKvBridge } from './documentKvBridge';
import { nextWidenBaseline } from './widenRemount';

const styles = stylex.create({
  container: { width: '100%' },
  frame: { display: 'block', width: '100%', borderStyle: 'none' },
});

interface HtmlDocumentFrameProps {
  content: string;
  documentId?: string;
  title?: string;
}

/**
 * The body of an HTML page document. The page is model- or user-authored, so
 * it runs in the preview's default sandbox (scripts, no same origin) and grows
 * to its own height inside the surrounding scroll container. Its auto-height
 * cannot shrink, so the frame is remounted when the container widens (e.g. a
 * page opened from the narrow chat portal).
 *
 * With a `documentId` the frame gets a `window.storage` bridge backed by the
 * document's per-page KV store; without one nothing is injected or handled.
 */
const HtmlDocumentFrame = ({ content, documentId, title }: HtmlDocumentFrameProps) => {
  const containerRef = useRef<HTMLDivElement>(null);
  const iframeRef = useRef<HTMLIFrameElement>(null);
  const [frameKey, setFrameKey] = useState(0);

  const previewContent = useMemo(
    () => injectDocumentKvBridge(content, documentId),
    [content, documentId],
  );

  useEffect(() => {
    const node = containerRef.current;
    if (!node || typeof ResizeObserver === 'undefined') return;

    let baseline = node.clientWidth;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const observer = new ResizeObserver(() => {
      const next = nextWidenBaseline(baseline, node.clientWidth);
      baseline = next.baseline;
      if (!next.remount) return;
      // Wait for a layout transition to settle before measuring again.
      clearTimeout(timer);
      timer = setTimeout(() => setFrameKey((key) => key + 1), 150);
    });
    observer.observe(node);

    return () => {
      observer.disconnect();
      clearTimeout(timer);
    };
  }, []);

  useEffect(() => {
    if (!documentId) return;

    const handler = createDocumentKvMessageHandler({
      client: documentKvService,
      documentId,
      getFrameWindow: () => iframeRef.current?.contentWindow ?? null,
    });
    const onMessage = (event: MessageEvent) => {
      void handler(event);
    };

    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
  }, [documentId]);

  return (
    <div {...stylex.props(styles.container)} ref={containerRef}>
      <HtmlPreviewIframe
        className={stylex.props(styles.frame).className}
        content={previewContent}
        defaultHeight={480}
        key={frameKey}
        ref={iframeRef}
        title={title || undefined}
      />
    </div>
  );
};

/**  Superseded by Canvas (`lobe-canvas`); kept so existing conversations keep rendering. */
export default HtmlDocumentFrame;
