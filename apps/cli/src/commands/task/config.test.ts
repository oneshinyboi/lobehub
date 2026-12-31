import { describe, expect, it } from 'vitest';

import { parseTaskConfigOption } from './config';

describe('parseTaskConfigOption', () => {
  it('returns undefined when --config is not given', () => {
    expect(parseTaskConfigOption(undefined)).toBeUndefined();
  });

  it('parses a JSON object', () => {
    expect(parseTaskConfigOption('{"autoContinue":{"enabled":true}}')).toEqual({
      autoContinue: { enabled: true },
    });
  });

  it('rejects invalid JSON', () => {
    expect(() => parseTaskConfigOption('nope')).toThrow('--config must be valid JSON');
  });

  it('rejects JSON values that are not an object', () => {
    expect(() => parseTaskConfigOption('[1,2]')).toThrow('--config must be a JSON object');
    expect(() => parseTaskConfigOption('"text"')).toThrow('--config must be a JSON object');
  });
});
