import * as stylex from '@stylexjs/stylex';
import { render } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { spinnerSpinStyles } from '@/components/spinnerSpin';

import TopicStatusIcon from './TopicStatusIcon';

const spinClassNames = (stylex.props(spinnerSpinStyles.spin).className ?? '')
  .split(/\s+/)
  .filter(Boolean);

const SMIL_TAGS = new Set(['animate', 'animatetransform', 'animatemotion', 'set']);

const hasSpinClass = (element: Element) =>
  spinClassNames.length > 0 && spinClassNames.every((name) => element.classList.contains(name));

describe('TopicStatusIcon', () => {
  it('renders the running glyph without SMIL and spins its svg root', () => {
    const { container } = render(<TopicStatusIcon status={'running'} />);

    const smil = [...container.querySelectorAll('*')].filter((element) =>
      SMIL_TAGS.has(element.localName.toLowerCase()),
    );
    expect(smil).toHaveLength(0);

    const svg = container.querySelector('svg');
    expect(svg).not.toBeNull();
    expect(spinClassNames.length).toBeGreaterThan(0);
    expect(hasSpinClass(svg!)).toBe(true);
    expect(svg!.parentElement?.tagName.toLowerCase()).not.toBe('svg');

    for (const child of svg!.querySelectorAll('path, circle, g')) {
      expect(hasSpinClass(child)).toBe(false);
    }
  });

  it('keeps the non-running glyph static', () => {
    const { container } = render(<TopicStatusIcon status={'completed'} />);

    const smil = [...container.querySelectorAll('*')].filter((element) =>
      SMIL_TAGS.has(element.localName.toLowerCase()),
    );
    expect(smil).toHaveLength(0);

    for (const element of container.querySelectorAll('*')) {
      expect(hasSpinClass(element)).toBe(false);
    }
  });
});
