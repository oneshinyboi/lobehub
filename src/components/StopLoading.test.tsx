import * as stylex from '@stylexjs/stylex';
import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { spinnerSpinStyles } from './spinnerSpin';
import StopLoadingIcon from './StopLoading';

const spinClassNames = (stylex.props(spinnerSpinStyles.spin).className ?? '')
  .split(/\s+/)
  .filter(Boolean);

const SMIL_TAGS = new Set(['animate', 'animatetransform', 'animatemotion', 'set']);

const hasSpinClass = (element: Element) =>
  spinClassNames.length > 0 && spinClassNames.every((name) => element.classList.contains(name));

describe('StopLoadingIcon', () => {
  it('renders no SMIL animation element', () => {
    const { container } = render(<StopLoadingIcon />);

    const smil = [...container.querySelectorAll('*')].filter((element) =>
      SMIL_TAGS.has(element.localName.toLowerCase()),
    );
    expect(smil).toHaveLength(0);
  });

  it('spins an svg holding the ring and arc while the centre square stays static', () => {
    const { container } = render(<StopLoadingIcon />);
    const svgs = [...container.querySelectorAll('svg')];
    const spinning = svgs.filter((svg) => hasSpinClass(svg));

    expect(spinClassNames.length).toBeGreaterThan(0);
    expect(spinning).toHaveLength(1);

    const spinSvg = spinning[0];
    expect(spinSvg.parentElement?.tagName.toLowerCase()).not.toBe('svg');
    expect(spinSvg.querySelector('circle')).not.toBeNull();
    expect(spinSvg.querySelector('path')).not.toBeNull();

    const square = container.querySelector('rect');
    expect(square).not.toBeNull();
    expect(spinSvg.contains(square)).toBe(false);

    const squareSvg = square!.closest('svg');
    expect(squareSvg).not.toBeNull();
    expect(hasSpinClass(squareSvg!)).toBe(false);
  });
});
