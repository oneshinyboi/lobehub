/**
 * @vitest-environment happy-dom
 */
import { cleanup, render } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';

import { StatusShimmer, statusShimmerStyles } from '../index';

describe('shared StatusShimmer export', () => {
  afterEach(cleanup);

  it('renders the composited three-copy label through the components entry', () => {
    const { container } = render(<StatusShimmer text="Working..." />);

    expect(container.textContent).toBe('Working...Working...Working...');
    expect(container.querySelectorAll('[data-status-shimmer-band]')).toHaveLength(1);
    expect(container.querySelectorAll('[aria-hidden="true"]')).toHaveLength(2);
    expect(statusShimmerStyles).toBeTruthy();
  });

  it('offers inline and multiline clamp modes on the same implementation', () => {
    const { container, rerender } = render(<StatusShimmer inline text="Inline" />);
    const inlineClass = (container.firstElementChild as HTMLElement).className;
    expect(inlineClass).not.toBe('');

    rerender(<StatusShimmer text="Block" />);
    const blockClass = (container.firstElementChild as HTMLElement).className;
    expect(blockClass).not.toBe(inlineClass);

    rerender(<StatusShimmer multiline text="Wrapped" />);
    const multilineSizer = container.firstElementChild?.firstElementChild as HTMLElement;
    expect(multilineSizer.className).toContain('wrapSizer');

    rerender(<StatusShimmer lineClamp={2} text="A long wrapped URL" />);
    const sizer = container.firstElementChild?.firstElementChild as HTMLElement;
    expect(sizer.className).toContain('wrapSizer');
    expect(sizer.getAttribute('style')).toContain('text-overflow: ellipsis');
  });
});
