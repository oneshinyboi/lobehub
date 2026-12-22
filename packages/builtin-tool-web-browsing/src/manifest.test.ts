import { expect, it } from 'vitest';

import { WebBrowsingManifest } from './manifest';
import { WebBrowsingApiName } from './types';

it('leaves web search without a per-operation call budget', () => {
  const search = WebBrowsingManifest.api.find((api) => api.name === WebBrowsingApiName.search);

  expect(search?.maxCallsPerOperation).toBeUndefined();
  expect(search?.parameters.additionalProperties).toBe(false);
});

it('exposes 1-based offset paging on crawlSinglePage and forbids extra parameters', () => {
  const crawlSingle = WebBrowsingManifest.api.find(
    (api) => api.name === WebBrowsingApiName.crawlSinglePage,
  );

  expect(crawlSingle?.parameters.additionalProperties).toBe(false);
  expect(crawlSingle?.parameters.properties?.offset).toMatchObject({
    minimum: 1,
    type: 'integer',
  });
});
