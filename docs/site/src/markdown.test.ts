import { describe, expect, test } from 'bun:test';
import { counterpart, descriptionOf, headingsOf, nameLinks, rewriteLinks, siteLink, withAnchors, type Registry } from './markdown';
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

describe('nameLinks', () => {
  const titles = new Map([['docs/AUTH.md', 'Sign-in providers']]);

  test('calls a page by its title where the link names the file', () => {
    expect(nameLinks('See [AUTH.md](../AUTH.md#providers) and [`docs/AUTH.md`](../AUTH.md).', guide, titles)).toBe('See [Sign-in providers](../AUTH.md#providers) and [Sign-in providers](../AUTH.md).');
  });

  test('leaves other words, headings, code and files without a page alone', () => {
    for (const line of ['[how to sign in](../AUTH.md)', '## [AUTH.md](../AUTH.md)', '`[AUTH.md](../AUTH.md)`', '[SECURITY.md](../../SECURITY.md)']) expect(nameLinks(line, guide, titles)).toBe(line);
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

describe('counterpart', () => {
  const original = '# Deploy\n\n## Backup\n\nCopy it.\n\n## Upgrades\n\nRead the notes.';
  const translation = '# Instalar\n\n## Cópia\n\nCopie.\n\n## Atualizar\n\nLeia as notas.';

  test('finds the part of a translation by its place in the original', () => {
    expect(counterpart(original, translation, 2, 'Upgrades')).toBe('## Atualizar\n\nLeia as notas.');
  });

  test('finds nothing for a part the original does not have', () => {
    expect(counterpart(original, translation, 2, 'Remove')).toBeUndefined();
  });
});

describe('withAnchors', () => {
  test('gives the headings of a translation the addresses of the original', () => {
    const [start, line, open, comment, close, stop, last] = steps;
    expect(withAnchors(steps.join('\n'), ['start', 'stop'])).toBe([`${start} [#start]`, line, open, comment, close, `${stop} [#stop]`, last].join('\n'));
  });
});
