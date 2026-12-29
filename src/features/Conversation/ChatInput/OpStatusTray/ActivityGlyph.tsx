import { cssVar } from '@lobehub/ui/stylex/cssVar.stylex';
import * as stylex from '@stylexjs/stylex';

const REDUCED_MOTION = '@media (prefers-reduced-motion: reduce)';

const glyphSpin = stylex.keyframes({
  to: { transform: 'rotate(360deg)' },
});

const glyphPulse = stylex.keyframes({
  '0%, 100%': { transform: 'scale(0.86)', opacity: 0.9 },
  '50%': { transform: 'scale(1)', opacity: 1 },
});

export const styles = stylex.create({
  activityGlyph: {
    position: 'relative',
    overflow: 'visible',
    flex: 'none',
    width: '16px',
    height: '16px',
    color: cssVar.colorPrimary,
  },
  // The rotation lives on the HTML-level `<svg>` root: a CSS transform on an
  // SVG child (`circle`) stays on the main thread in Chromium and forces a
  // layout every frame. The glyph is a centred orbit, so spinning the whole
  // `<svg>` looks identical.
  glyphSpin: {
    display: 'block',
    overflow: 'visible',
    width: '16px',
    height: '16px',
    animationName: { default: glyphSpin, [REDUCED_MOTION]: 'none' },
    animationDuration: { default: '2s', [REDUCED_MOTION]: '0s' },
    animationTimingFunction: { default: 'linear', [REDUCED_MOTION]: 'ease' },
    animationIterationCount: { default: 'infinite', [REDUCED_MOTION]: 1 },
  },
  glyphOrbit: {
    fill: 'none',
    stroke: `color-mix(in srgb, ${cssVar.colorPrimary} 76%, transparent)`,
  },
  // The core is a centred HTML dot (diameter 5.4px = 2 × the 2.7 radius), so
  // its scale/opacity pulse composites instead of animating an SVG child.
  glyphCore: {
    position: 'absolute',
    inset: 0,
    margin: 'auto',
    width: '5.4px',
    height: '5.4px',
    backgroundColor: cssVar.colorPrimary,
    borderRadius: '50%',
    animationName: { default: glyphPulse, [REDUCED_MOTION]: 'none' },
    animationDuration: { default: '1.5s', [REDUCED_MOTION]: '0s' },
    animationTimingFunction: { default: 'ease-in-out', [REDUCED_MOTION]: 'ease' },
    animationIterationCount: { default: 'infinite', [REDUCED_MOTION]: 1 },
  },
});

const ActivityGlyph = () => (
  <span aria-hidden {...stylex.props(styles.activityGlyph)}>
    <svg {...stylex.props(styles.glyphSpin)} viewBox="0 0 16 16">
      <circle
        {...stylex.props(styles.glyphOrbit)}
        cx="8"
        cy="8"
        r="6.1"
        strokeDasharray="9 18"
        strokeLinecap="round"
        strokeWidth="1.5"
      />
    </svg>
    <span {...stylex.props(styles.glyphCore)} />
  </span>
);

export default ActivityGlyph;
