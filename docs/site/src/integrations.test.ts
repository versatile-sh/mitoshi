import { describe, expect, it } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { groups } from '../app/components/works-with';
import { groups as docs } from './nav';

const read = (path: string) => readFileSync(join(import.meta.dir, '..', path), 'utf8');

const marksIn = (path: string) => new Set([...read(path).matchAll(/ id="([^"]+)"/g)].map((match) => match[1]!));

const documented = docs
  .flatMap(({ entries }) => entries.map(({ source }) => read(`../../${source}`)))
  .join('\n')
  .toLowerCase();

describe('the tools of "Works with"', () => {
  it('are named in the docs', () => {
    const missing = groups.flatMap(({ tools }) => Object.values(tools).filter((name) => !documented.includes(name.toLowerCase())));
    expect(missing).toEqual([]);
  });

  it('have a mark each', () => {
    const marks = marksIn('public/marks.svg');
    expect(groups.flatMap(({ tools }) => Object.keys(tools)).filter((mark) => !marks.has(mark))).toEqual([]);
  });
});
