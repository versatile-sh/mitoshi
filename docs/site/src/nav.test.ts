import { describe, expect, it } from 'bun:test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { groups, routeOf, starts } from './nav';

describe('the menu of the docs', () => {
  it('has a line for each page, so that git knows the day on which its words changed', () => {
    const lines = readFileSync(join(import.meta.dir, 'nav.ts'), 'utf8').split('\n');
    const slugs = lines.flatMap((line) => /^ +\{ slug: '([^']+)', .*description: '[^']+' \},$/.exec(line)?.[1] ?? []);
    expect(slugs).toEqual(groups.flatMap(({ entries }) => entries.map(({ slug }) => slug)));
    expect(new Set(slugs).size).toBe(slugs.length);
  });
});

describe('the starting points of the first page', () => {
  it('lead to a page of the docs or to a part of the landing page', () => {
    const routes = groups.flatMap((group) => group.entries.map((entry) => routeOf(group, entry)));
    expect(starts.map(([, to]) => to).filter((to) => !to.startsWith('/#') && !routes.includes(to))).toEqual([]);
  });
});
