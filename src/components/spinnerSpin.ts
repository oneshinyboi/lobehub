import * as stylex from '@stylexjs/stylex';

const spinKeyframes = stylex.keyframes({
  from: { transform: 'rotate(0deg)' },
  to: { transform: 'rotate(360deg)' },
});

/**
 * The shared spin for loading spinners.
 *
 * Applied to an HTML-level element (the `<svg>` root, or an `<svg>` that is a
 * sibling of any static part) so Chromium can composite the transform instead
 * of running style, layout, paint and layerize on the main thread every frame.
 * SMIL `<animateTransform>` cannot be composited, and a CSS transform on an SVG
 * child (`path`/`g`) stays main-thread in Chromium.
 */
export const spinnerSpinStyles = stylex.create({
  spin: {
    animationName: {
      'default': spinKeyframes,
      '@media (prefers-reduced-motion: reduce)': 'none',
    },
    animationDuration: {
      'default': '1s',
      '@media (prefers-reduced-motion: reduce)': '0s',
    },
    animationTimingFunction: {
      'default': 'linear',
      '@media (prefers-reduced-motion: reduce)': 'ease',
    },
    animationIterationCount: {
      'default': 'infinite',
      '@media (prefers-reduced-motion: reduce)': 1,
    },
  },
});
