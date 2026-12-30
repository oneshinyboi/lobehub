import { cssVar } from '@lobehub/ui/stylex/cssVar.stylex';
import * as stylex from '@stylexjs/stylex';
import { type CSSProperties, memo, type ReactNode } from 'react';

const REDUCED_MOTION = '@media (prefers-reduced-motion: reduce)';

// The sweep is the same geometry as the old `background-position: 150% -> -50%`
// gradient on a 200%-wide band: a highlight half as wide as the label whose
// centre travels from -0.5W to 1.5W in 1.5 s linear.
//
// Two copies of the label are painted, each behind its own moving mask:
//   - base copy:  mask `1 - m` (a 3W-wide window whose transparent dip is the
//                 band; it slides from -2W to 0 while the copy counter-moves
//                 2W -> 0, so the glyphs stay put and only the dip travels).
//   - band copy:  mask `m` (a 0.5W window with the soft band mask, sliding
//                 -0.75W -> 1.25W while its copy counter-moves the other way).
// The masks are complementary, so the two premultiplied layers add up with
// `plus-lighter` to exactly one glyph coverage: outside the band the base
// copy is fully covered, inside it the band copy is, and across the soft edge
// the coverage fractions sum back to 1 — the same single fill the original
// background-clip:text gradient produced, with no heavier antialiased edges.
//
// The root adopts its container's visible width (block box, 100%) instead of
// the text's intrinsic width, and every copy clips with `text-overflow:
// ellipsis` at that width: a label that overflows keeps the same "…" the old
// `text-overflow` on the label produced, and the sweep is measured on the
// visible box, exactly like the old gradient on the label itself.
const baseWindowSweep = stylex.keyframes({
  from: { transform: 'translateX(-66.6667%)' },
  to: { transform: 'translateX(0%)' },
});

const baseCopySweep = stylex.keyframes({
  from: { transform: 'translateX(200%)' },
  to: { transform: 'translateX(0%)' },
});

const bandSweep = stylex.keyframes({
  from: { transform: 'translateX(-150%)' },
  to: { transform: 'translateX(250%)' },
});

const bandCopySweep = stylex.keyframes({
  from: { transform: 'translateX(75%)' },
  to: { transform: 'translateX(-125%)' },
});

export const styles = stylex.create({
  root: {
    position: 'relative',
    display: 'block',
    width: '100%',
    whiteSpace: 'nowrap',
    isolation: 'isolate',
  },
  // Only establishes the line box height; clipped so the hidden text never
  // widens the visible label's scrollable overflow.
  sizer: {
    display: 'block',
    width: '100%',
    overflow: 'hidden',
    whiteSpace: 'nowrap',
    textOverflow: 'ellipsis',
    visibility: 'hidden',
  },
  baseWindow: {
    position: 'absolute',
    top: 0,
    left: 0,
    width: '300%',
    height: '100%',
    maskImage:
      'linear-gradient(90deg, #000 0%, #000 41.6667%, transparent 50%, #000 58.3333%, #000 100%)',
    maskRepeat: 'no-repeat',
    willChange: 'transform',
    animationName: { default: baseWindowSweep, [REDUCED_MOTION]: 'none' },
    animationDuration: { default: '1.5s', [REDUCED_MOTION]: '0s' },
    animationTimingFunction: { default: 'linear', [REDUCED_MOTION]: 'ease' },
    animationIterationCount: { default: 'infinite', [REDUCED_MOTION]: 1 },
  },
  baseCopy: {
    position: 'absolute',
    top: 0,
    left: 0,
    width: 'calc(100% / 3)',
    overflow: 'hidden',
    whiteSpace: 'nowrap',
    textOverflow: 'ellipsis',
    // Reduced motion paints the label as plain text (once) — no clipped fill.
    color: { default: cssVar.colorTextSecondary, [REDUCED_MOTION]: cssVar.colorTextSecondary },
    backgroundColor: { default: cssVar.colorTextSecondary, [REDUCED_MOTION]: 'transparent' },
    backgroundClip: { default: 'text', [REDUCED_MOTION]: 'border-box' },
    WebkitBackgroundClip: { default: 'text', [REDUCED_MOTION]: 'border-box' },
    WebkitTextFillColor: { default: 'transparent', [REDUCED_MOTION]: 'currentcolor' },
    willChange: 'transform',
    animationName: { default: baseCopySweep, [REDUCED_MOTION]: 'none' },
    animationDuration: { default: '1.5s', [REDUCED_MOTION]: '0s' },
    animationTimingFunction: { default: 'linear', [REDUCED_MOTION]: 'ease' },
    animationIterationCount: { default: 'infinite', [REDUCED_MOTION]: 1 },
  },
  bandWindow: {
    position: 'absolute',
    top: 0,
    left: 0,
    width: '50%',
    height: '100%',
    overflow: 'hidden',
    maskImage: 'linear-gradient(90deg, transparent 0%, #000 50%, transparent 100%)',
    maskRepeat: 'no-repeat',
    willChange: 'transform',
    opacity: { default: 1, [REDUCED_MOTION]: 0 },
    animationName: { default: bandSweep, [REDUCED_MOTION]: 'none' },
    animationDuration: { default: '1.5s', [REDUCED_MOTION]: '0s' },
    animationTimingFunction: { default: 'linear', [REDUCED_MOTION]: 'ease' },
    animationIterationCount: { default: 'infinite', [REDUCED_MOTION]: 1 },
  },
  bandCopy: {
    position: 'absolute',
    top: 0,
    left: 0,
    width: '200%',
    overflow: 'hidden',
    whiteSpace: 'nowrap',
    textOverflow: 'ellipsis',
    color: cssVar.colorTextSecondary,
    backgroundColor: cssVar.colorText,
    backgroundClip: 'text',
    WebkitBackgroundClip: 'text',
    WebkitTextFillColor: 'transparent',
    willChange: 'transform',
    animationName: { default: bandCopySweep, [REDUCED_MOTION]: 'none' },
    animationDuration: { default: '1.5s', [REDUCED_MOTION]: '0s' },
    animationTimingFunction: { default: 'linear', [REDUCED_MOTION]: 'ease' },
    animationIterationCount: { default: 'infinite', [REDUCED_MOTION]: 1 },
  },
  // Inline placement for labels that sit inside an inline formatting context
  // (e.g. a sentence with a following ": detail" span).
  inlineRoot: {
    position: 'relative',
    display: 'inline-block',
    maxWidth: '100%',
    whiteSpace: 'nowrap',
    isolation: 'isolate',
  },
  // Labels that wrap onto several lines (e.g. a long URL clamp or the goal
  // title) keep the same mask geometry but let the copies wrap at root width.
  wrapRoot: { whiteSpace: 'normal' },
  wrapSizer: { whiteSpace: 'normal', textOverflow: 'clip' },
  wrapCopy: { whiteSpace: 'normal', textOverflow: 'clip' },
});

export interface StatusShimmerProps {
  className?: string;
  /** Place the shimmer inline (inline-block, shrink to its text) instead of filling its container. */
  inline?: boolean;
  /** Clamp wrapped text to this many lines with an ellipsis (implies wrapping). */
  lineClamp?: number;
  /** Let the label wrap onto several lines instead of one nowrap line. */
  multiline?: boolean;
  style?: CSSProperties;
  text: ReactNode;
}

/**
 * Status phrase with the 1.5 s linear highlight sweep, built from two
 * complementary masked copies instead of an animated `background-position`
 * gradient — compositor-only transforms, no per-frame style recalc / repaint.
 */
const StatusShimmer = memo<StatusShimmerProps>(
  ({ text, className, inline, lineClamp, multiline, style }) => {
    const wrapped = !!multiline || lineClamp !== undefined;
    const rootProps = stylex.props(
      inline ? styles.inlineRoot : styles.root,
      wrapped && styles.wrapRoot,
    );
    const sizerProps = stylex.props(styles.sizer, wrapped && styles.wrapSizer);
    const baseCopyProps = stylex.props(styles.baseCopy, wrapped && styles.wrapCopy);
    const bandCopyProps = stylex.props(styles.bandCopy, wrapped && styles.wrapCopy);
    const clampStyle: CSSProperties | undefined = lineClamp
      ? {
          WebkitLineClamp: lineClamp,
          WebkitBoxOrient: 'vertical',
          display: '-webkit-box',
          textOverflow: 'ellipsis',
        }
      : undefined;
    const rootClassName = [rootProps.className, className].filter(Boolean).join(' ') || undefined;

    return (
      <span {...rootProps} className={rootClassName} style={{ ...rootProps.style, ...style }}>
        <span aria-hidden {...sizerProps} style={{ ...sizerProps.style, ...clampStyle }}>
          {text}
        </span>
        <span {...stylex.props(styles.baseWindow)}>
          <span {...baseCopyProps} style={{ ...baseCopyProps.style, ...clampStyle }}>
            {text}
          </span>
        </span>
        <span aria-hidden data-status-shimmer-band {...stylex.props(styles.bandWindow)}>
          <span {...bandCopyProps} style={{ ...bandCopyProps.style, ...clampStyle }}>
            {text}
          </span>
        </span>
      </span>
    );
  },
);

StatusShimmer.displayName = 'StatusShimmer';

export { StatusShimmer };
export default StatusShimmer;
