import * as stylex from '@stylexjs/stylex';
import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import StatusShimmer, { styles } from './StatusShimmer';

const shimmerSource = Object.values(
  import.meta.glob<string>('./StatusShimmer.tsx', {
    eager: true,
    import: 'default',
    query: '?raw',
  }),
)[0];

const splitClasses = (className: string | undefined) =>
  (className ?? '').split(/\s+/).filter(Boolean);

const rootClassNames = splitClasses(stylex.props(styles.root).className);
const sizerClassNames = splitClasses(stylex.props(styles.sizer).className);
const baseWindowClassNames = splitClasses(stylex.props(styles.baseWindow).className);
const baseCopyClassNames = splitClasses(stylex.props(styles.baseCopy).className);
const bandWindowClassNames = splitClasses(stylex.props(styles.bandWindow).className);
const bandCopyClassNames = splitClasses(stylex.props(styles.bandCopy).className);

const hasAllClasses = (element: Element, classNames: string[]) =>
  classNames.length > 0 && classNames.every((name) => element.classList.contains(name));

describe('StatusShimmer', () => {
  it('paints the label with two complementary masked copies on compositor-only layers', () => {
    const { container } = render(<StatusShimmer text="Polishing the prose..." />);
    const root = container.firstElementChild!;
    expect(hasAllClasses(root, rootClassNames)).toBe(true);

    const [sizer, baseWindow, bandWindow] = [...root.children];
    expect(sizer.textContent).toBe('Polishing the prose...');
    expect(hasAllClasses(sizer, sizerClassNames)).toBe(true);
    expect(sizer.getAttribute('aria-hidden')).toBe('true');

    // Base copy: visible through the complement of the band mask.
    expect(hasAllClasses(baseWindow, baseWindowClassNames)).toBe(true);
    expect(baseWindow.children).toHaveLength(1);
    const baseCopy = baseWindow.firstElementChild!;
    expect(baseCopy.textContent).toBe('Polishing the prose...');
    expect(hasAllClasses(baseCopy, baseCopyClassNames)).toBe(true);

    // Highlight copy: masked to the band, hidden from assistive tech.
    expect(bandWindow.getAttribute('aria-hidden')).toBe('true');
    expect(hasAllClasses(bandWindow, bandWindowClassNames)).toBe(true);
    expect(bandWindow.children).toHaveLength(1);
    const bandCopy = bandWindow.firstElementChild!;
    expect(bandCopy.textContent).toBe('Polishing the prose...');
    expect(hasAllClasses(bandCopy, bandCopyClassNames)).toBe(true);

    // The moving layers animate their own transform; the static sizer does not.
    expect(baseWindowClassNames.length).toBeGreaterThan(0);
    expect(bandWindowClassNames.length).toBeGreaterThan(0);
    expect(hasAllClasses(sizer, baseWindowClassNames)).toBe(false);
    expect(hasAllClasses(sizer, bandWindowClassNames)).toBe(false);
    expect(hasAllClasses(baseCopy, bandCopyClassNames)).toBe(false);
    expect(hasAllClasses(bandCopy, baseCopyClassNames)).toBe(false);
  });

  it('keeps the band copy the only aria-hidden text layer besides the sizer', () => {
    const { container } = render(<StatusShimmer text="Working..." />);
    const hidden = [...container.querySelectorAll('[aria-hidden]')];
    expect(hidden).toHaveLength(2);
    const root = container.firstElementChild!;
    expect(hidden[0]).toBe(root.children[0]);
    expect(hidden[1]).toBe(root.children[2]);
  });

  // jsdom has no layout, so guard the declarations that make the label adopt
  // its container width: without them the band is measured on the full
  // intrinsic text width and an overflowing label loses its ellipsis.
  it('adopts the container width and ellipsizes every copy at that width', () => {
    const root = shimmerSource.slice(
      shimmerSource.indexOf('root: {'),
      shimmerSource.indexOf('sizer: {'),
    );
    expect(root).toContain("display: 'block'");
    expect(root).toContain("width: '100%'");
    expect(root).not.toContain("'inline-block'");

    const baseCopy = shimmerSource.slice(
      shimmerSource.indexOf('baseCopy: {'),
      shimmerSource.indexOf('bandWindow: {'),
    );
    const bandCopy = shimmerSource.slice(shimmerSource.indexOf('bandCopy: {'));
    for (const block of [baseCopy, bandCopy]) {
      expect(block).toContain("overflow: 'hidden'");
      expect(block).toContain("textOverflow: 'ellipsis'");
      expect(block).toContain("whiteSpace: 'nowrap'");
    }
  });
});
