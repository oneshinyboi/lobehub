import { createStaticStyles, cx, keyframes } from '@lobehub/ui';

const localTextGroupStyles = createStaticStyles(({ css }) => ({
  // Rows of shimmering labels keep the same positioning context they had when
  // the sweep was an absolutely positioned overlay.
  shinyGroup: css`
    position: relative;
  `,
}));

// The band travels across a background twice the label's width:
// 37.5%–62.5% of that 200% gradient is a band half as wide as the label, the
// same size and phase the old mask-clipped overlay had (translate -100% → 100%
// over 1.5s), now driven by `background-position` instead.
const shinySweep = keyframes`
  from {
    background-position: 150% 0;
  }

  to {
    background-position: -50% 0;
  }
`;

/**
 * Inspector text style — ellipsis + secondary color + flex align
 */
export const inspectorTextStyles = createStaticStyles(({ css, cssVar }) => ({
  root: css`
    /* Groups a row of shimmering labels into one positioning context. */
    ${localTextGroupStyles.shinyGroup}

    overflow: hidden;
    display: flex;
    align-items: center;

    min-width: 0;

    color: ${cssVar.colorTextSecondary};
    text-overflow: ellipsis;
    white-space: nowrap;
  `,
}));

/**
 * Highlight underline effect using gradient background
 */
export const highlightTextStyles = createStaticStyles(({ css, cssVar }) => {
  const highlightBase = (highlightColor: string) => css`
    overflow: hidden;

    min-width: 0;
    margin-inline-start: 4px;
    padding-block-end: 1px;

    color: ${cssVar.colorText};
    text-overflow: ellipsis;

    background: linear-gradient(to top, ${highlightColor} 40%, transparent 40%);
  `;

  return {
    gold: highlightBase(cssVar.gold4),
    info: highlightBase(cssVar.colorInfoBg),
    primary: highlightBase(cssVar.colorPrimaryBgHover),
    warning: highlightBase(cssVar.colorWarningBg),
  };
});

/**
 * Shiny loading text animation, toned down to the secondary text color so a
 * shimmering label sits at the same visual weight as the static text next to it.
 *
 * The lighter band is a `background-clip: text` gradient whose
 * `background-position` sweeps left→right. Chromium repaints only the label
 * instead of running a mask-clipped overlay layer at display rate.
 */
const localShinyTextStyles = createStaticStyles(({ css, cssVar }) => ({
  shinyText: css`
    &&& {
      color: ${cssVar.colorTextSecondary};
      background-color: ${cssVar.colorTextSecondary};
      background-image: linear-gradient(
        90deg,
        transparent 37.5%,
        ${cssVar.colorText} 50%,
        transparent 62.5%
      );
      background-repeat: no-repeat;
      background-size: 200% 100%;
      background-position: 150% 0;
      -webkit-background-clip: text;
      background-clip: text;
      -webkit-text-fill-color: transparent;

      animation: ${shinySweep} 1.5s linear infinite;
    }

    @media (prefers-reduced-motion: reduce) {
      &&& {
        background-color: transparent;
        background-image: none;
        -webkit-text-fill-color: currentcolor;
        animation: none;
      }
    }
  `,
}));

export const shinyTextStyles = {
  shinyText: cx(localShinyTextStyles.shinyText),
};

export const shinyGroupStyles = {
  shinyGroup: localTextGroupStyles.shinyGroup,
};
