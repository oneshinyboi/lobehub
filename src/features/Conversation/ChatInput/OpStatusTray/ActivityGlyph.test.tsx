import * as stylex from '@stylexjs/stylex';
import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import ActivityGlyph, { styles } from './ActivityGlyph';

const splitClasses = (className: string | undefined) =>
  (className ?? '').split(/\s+/).filter(Boolean);

const spinClassNames = splitClasses(stylex.props(styles.glyphSpin).className);
const pulseClassNames = splitClasses(stylex.props(styles.glyphCore).className);

const hasAllClasses = (element: Element, classNames: string[]) =>
  classNames.length > 0 && classNames.every((name) => element.classList.contains(name));

describe('ActivityGlyph', () => {
  it('keeps the orbit geometry and spins the svg root, not an SVG child', () => {
    const { container } = render(<ActivityGlyph />);

    expect(spinClassNames.length).toBeGreaterThan(0);
    expect(pulseClassNames.length).toBeGreaterThan(0);

    const svg = container.querySelector('svg');
    expect(svg).not.toBeNull();

    const orbit = svg!.querySelector('circle');
    expect(orbit).not.toBeNull();
    expect(orbit!.getAttribute('cx')).toBe('8');
    expect(orbit!.getAttribute('cy')).toBe('8');
    expect(orbit!.getAttribute('r')).toBe('6.1');
    expect(orbit!.getAttribute('stroke-width')).toBe('1.5');
    expect(orbit!.getAttribute('stroke-dasharray')).toBe('9 18');
    expect(orbit!.getAttribute('stroke-linecap')).toBe('round');

    // The spin class sits on the HTML-level `<svg>` root and covers the orbit.
    expect(hasAllClasses(svg!, spinClassNames)).toBe(true);
    expect(svg!.contains(orbit!)).toBe(true);

    // No SVG child carries the spin or pulse animation class.
    for (const child of svg!.querySelectorAll('circle, path, g')) {
      expect(hasAllClasses(child, spinClassNames)).toBe(false);
      expect(hasAllClasses(child, pulseClassNames)).toBe(false);
    }
  });

  it('pulses the core on an HTML element outside the SVG', () => {
    const { container } = render(<ActivityGlyph />);

    const svg = container.querySelector('svg');
    expect(svg).not.toBeNull();

    const pulsing = [...container.querySelectorAll('*')].filter((element) =>
      hasAllClasses(element, pulseClassNames),
    );
    expect(pulsing).toHaveLength(1);

    const [core] = pulsing;
    expect(core.tagName.toLowerCase()).toBe('span');
    expect(core.tagName.toLowerCase()).not.toBe('circle');
    expect(svg!.contains(core)).toBe(false);

    // Every animated element is an HTML-level box, never an SVG child.
    for (const child of container.querySelectorAll('svg *')) {
      expect(hasAllClasses(child, spinClassNames)).toBe(false);
      expect(hasAllClasses(child, pulseClassNames)).toBe(false);
    }
  });
});
