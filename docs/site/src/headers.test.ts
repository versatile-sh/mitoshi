import { describe, expect, it } from 'bun:test';
import { edgeCache } from './headers';

describe('edgeCache', () => {
  it('keeps pages and route data a day at the edge, so a tab never waits on the origin between deploys', () => {
    expect(edgeCache('/docs/start/sampler', 200)).toBe('public, max-age=86400, stale-while-revalidate=86400');
    expect(edgeCache('/docs/start/sampler.data', 200)).toBe('public, max-age=86400, stale-while-revalidate=86400');
  });

  it('keeps a missing page only a minute', () => {
    expect(edgeCache('/docs/nope', 404)).toBe('public, max-age=60');
  });

  it('leaves hashed assets to their immutable browser policy', () => {
    expect(edgeCache('/assets/entry.client-abc.js', 200)).toBeNull();
  });
});
