import { describe, expect, it, vi } from 'vitest';

import { cacheScope } from '@/libs/replica';

import { aiModelListResource } from './projection';

describe('aiModelListResource scope', () => {
  it('keeps the model list per workspace', () => {
    const get = vi.spyOn(cacheScope, 'get').mockReturnValue('user-1:workspace-a');
    expect(aiModelListResource.scope.get()).toBe('user-1:workspace-a');

    get.mockReturnValue('user-1:workspace-b');
    expect(aiModelListResource.scope.get()).toBe('user-1:workspace-b');

    vi.restoreAllMocks();
  });
});
