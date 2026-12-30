import { describe, expect, it } from 'bun:test';
import { languages, pathIn } from './languages';
import { starts } from './nav';
import { markdown } from './pages';

describe('the Markdown of the first page of the docs', () => {
  for (const language of languages) {
    it(`lists in ${language.name} the starting points that the page shows as cards`, () => {
      const text = markdown({ slug: '', url: pathIn(language, '/docs'), title: 'Docs', description: 'Where to begin.', updated: '2026-12-29', body: '<StartCards />\n\n## More' });
      expect(text).toStartWith('# Docs\n\n> Where to begin.\n\n- [');
      expect(text).toEndWith('\n\n## More\n');
      const links = Array.from(text.matchAll(/^- \[[^\]]+\]\(([^)]+)\): \S/gm), ([, to]) => to!);
      expect(links).toHaveLength(starts.length);
      expect(links.filter((to) => !to.startsWith(language.prefix))).toEqual([]);
    });
  }
});
