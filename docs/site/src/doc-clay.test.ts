import { expect, it } from 'bun:test';
import { globSync } from 'node:fs';
import { join } from 'node:path';
import { clayByPlace, clayOf } from '../app/lib/doc-clay';

const pages = globSync('**/*.mdx', { cwd: join(import.meta.dir, '../content/docs') }).map((file) => `/docs/${file.replace(/\.mdx$/, '')}`.replace(/\/index$/, ''));

it('names only addresses that a page of the docs has', () => {
  expect(clayByPlace.map(([start]) => start).filter((start) => !pages.some((page) => page.startsWith(start)))).toEqual([]);
});

it('opens every page of the docs with a clay object', () => {
  expect(pages.filter((page) => !clayOf(page))).toEqual([]);
});
