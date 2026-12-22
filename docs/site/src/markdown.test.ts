import { describe, expect, test } from 'bun:test';
import { rewriteLinks, siteLink, type Registry } from './markdown';
import { repoBlob } from './site';

const guide = 'docs/guide/01-what-is-mitoshi.md';
const registry: Registry = new Map([['docs/guide/04-sampler-action.md', '/docs/sampler']]);

describe('siteLink', () => {
  test('sends a guide to its page and keeps the anchor', () => {
    expect(siteLink('04-sampler-action.md#cost', guide, registry)).toBe('/docs/sampler#cost');
  });

  test('sends a file the site serves to its own address', () => {
    expect(siteLink('../site/public/shots/failures-dark-1080.webp', guide, registry)).toBe('/shots/failures-dark-1080.webp');
  });

  test('sends any other file of the repository to GitHub', () => {
    expect(siteLink('../CONTRACT.md', guide, registry)).toBe(`${repoBlob}docs/CONTRACT.md`);
  });

  test('leaves an address and a link inside the page alone', () => {
    expect(siteLink('https://example.com/a', guide, registry)).toBe('https://example.com/a');
    expect(siteLink('#modes', guide, registry)).toBe('#modes');
  });
});

describe('rewriteLinks', () => {
  test('points a picture of the guide at the copy the site serves', () => {
    expect(rewriteLinks('![Why](../site/public/shots/a.webp)', guide, registry)).toBe('![Why](/shots/a.webp)');
  });

  test('leaves code alone', () => {
    expect(rewriteLinks('`[a](../CONTRACT.md)`', guide, registry)).toBe('`[a](../CONTRACT.md)`');
  });
});
