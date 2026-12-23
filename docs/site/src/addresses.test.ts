import { Glob } from 'bun';
import { expect, it } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const docs = join(import.meta.dir, '../..');
const written = ['*.md', 'guide/*.md', 'pt-br/**/*.md', 'site/content/pages/*.mdx', 'site/content/blog/*.mdx', 'site/app/messages/*.ts', 'site/app/lib/shot-files.ts'];
const before = /(?<![\w$])#\/(?![/!$])/;

it('writes every address of the app as a path, without a hash', () => {
  const files = written.flatMap((pattern) => [...new Glob(pattern).scanSync(docs)]);
  expect(files.length).toBeGreaterThan(50);
  expect(files.filter((file) => before.test(readFileSync(join(docs, file), 'utf8')))).toEqual([]);
});
