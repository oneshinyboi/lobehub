import * as stylex from '@stylexjs/stylex';
import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import RingLoadingIcon from './RingLoading';
import { spinnerSpinStyles } from './spinnerSpin';

const spinClassNames = (stylex.props(spinnerSpinStyles.spin).className ?? '')
  .split(/\s+/)
  .filter(Boolean);

const SMIL_TAGS = new Set(['animate', 'animatetransform', 'animatemotion', 'set']);

const hasSpinClass = (element: Element) =>
  spinClassNames.length > 0 && spinClassNames.every((name) => element.classList.contains(name));

describe('RingLoadingIcon', () => {
  it('renders no SMIL animation element', () => {
    const { container } = render(<RingLoadingIcon />);

    const smil = [...container.querySelectorAll('*')].filter((element) =>
      SMIL_TAGS.has(element.localName.toLowerCase()),
    );
    expect(smil).toHaveLength(0);
  });

  it('puts the shared CSS spin class on the svg root, not on an SVG child', () => {
    const { container } = render(<RingLoadingIcon />);
    const svg = container.querySelector('svg');

    expect(svg).not.toBeNull();
    expect(spinClassNames.length).toBeGreaterThan(0);
    expect(hasSpinClass(svg!)).toBe(true);
    expect(svg!.parentElement?.tagName.toLowerCase()).not.toBe('svg');

    for (const child of svg!.querySelectorAll('path, circle, g')) {
      expect(hasSpinClass(child)).toBe(false);
    }
  });
});
