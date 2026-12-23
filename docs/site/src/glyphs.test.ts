import { expect, it } from 'bun:test';
import { globSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const folder = join(import.meta.dir, '../app/components');
const glyphs = globSync('*.tsx', { cwd: folder }).flatMap((file) => [...readFileSync(join(folder, file), 'utf8').matchAll(/(\w+) = icon\('([^']+)'\)/g)].map(([, name, path]) => ({ name: `${file}: ${name}`, path: path! })));

it('writes the path of a glyph with one decimal, because every visit of a page loads it', () => {
  expect(glyphs.length).toBeGreaterThan(60);
  expect(glyphs.filter(({ path }) => /\.\d\d/.test(path)).map(({ name }) => name)).toEqual([]);
});
