import { describe, expect, test } from 'bun:test';
import { descriptionOf, headingsOf, rewriteLinks, siteLink, withAnchors, type Registry } from './markdown';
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

const steps = ['## Start', 'A line.', '```sh', '# a comment, no heading', '```', '### Stop', 'Another line.'];

describe('headingsOf', () => {
  test('names every heading below the title and none in code', () => {
    expect(headingsOf(['# Title', ...steps].join('\n'))).toEqual(['Start', 'Stop']);
  });
});

describe('descriptionOf', () => {
  test('reads the comment under the title', () => {
    expect(descriptionOf('# Title\n\n<!-- description: What it says. -->\n\nText.')).toBe('What it says.');
    expect(descriptionOf('# Title\n\nText.')).toBeUndefined();
  });
});

describe('withAnchors', () => {
  test('gives the headings of a translation the addresses of the original', () => {
    const [start, line, open, comment, close, stop, last] = steps;
    expect(withAnchors(steps.join('\n'), ['start', 'stop'])).toBe([`${start} [#start]`, line, open, comment, close, `${stop} [#stop]`, last].join('\n'));
  });
});
