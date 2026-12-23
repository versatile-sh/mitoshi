import { Glob } from 'bun';
import { expect, it } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const docs = join(import.meta.dir, '../..');
const written = ['*.md', 'guide/*.md', 'pt-br/**/*.md', 'site/content/pages/*.mdx', 'site/content/blog/*.mdx', 'site/app/messages/*.ts', 'site/app/lib/shot-files.ts'];
const files = written.flatMap((pattern) => [...new Glob(pattern).scanSync(docs)]);
const having = (what: RegExp): string[] => files.filter((file) => what.test(readFileSync(join(docs, file), 'utf8')));

it('writes every address of the app as a path, without a hash', () => {
  expect(files.length).toBeGreaterThan(50);
  expect(having(/(?<![\w$])#\/\w/)).toEqual([]);
});

it('calls no page by the number of its file', () => {
  expect(having(/\[\d\d [^\]]*\]\(/)).toEqual([]);
});
