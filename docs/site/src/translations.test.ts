import { describe, expect, it } from 'bun:test';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join, normalize } from 'node:path';
import { languages } from './languages';
import { titleOf } from './markdown';
import { groups, routeOf } from './nav';
import { isWritten, languagesOf, translationOf } from './translations';

const repo = join(import.meta.dir, '../../..');
const read = (path: string) => readFileSync(join(repo, path), 'utf8');

const fence = /^(?:```|~~~)[^\n]*\n([\s\S]*?)^(?:```|~~~)\s*$/gm;
const prose = (text: string) => text.replace(fence, '');

const levels = (text: string) => prose(text).split('\n').flatMap((line) => /^(#{1,6}) /.exec(line)?.[1]!.length ?? []);
const commands = (text: string) => Array.from(text.matchAll(fence), ([, code]) => code!.split('\n').map((line) => line.replace(/(^|\s+)# .*$/, '')));
const names = (text: string) => [...new Set(Array.from(prose(text).matchAll(/`([^`\n]+)`/g), ([, name]) => name!))].sort();
const rows = (text: string) => prose(text).split('\n').filter((line) => line.startsWith('|')).length;
const links = (path: string) =>
  Array.from(prose(read(path)).matchAll(/\]\(([^)\s]+)\)/g), ([, target]) => target!)
    .map((target) => (/^(#|[a-z]+:)/.test(target) ? target : normalize(join(dirname(path), target))))
    .map((target) => languages.slice(1).reduce((all, { id }) => all.replace(`docs/${id}/`, 'docs/'), target))
    .sort();

/** Pages of the product whose English name a text may use as the words of a link. */
const productPages = ['Alerting', 'Settings'];

const englishNames = new Map(
  groups.flatMap(({ entries }) => entries.filter(({ kind, section }) => !kind && !section).map(({ source, title }) => [source, [title, titleOf(read(source))]] as const)),
);
const linksWithEnglishNames = (path: string) =>
  Array.from(prose(read(path)).matchAll(/\[([^\]]+)\]\(([^)\s#]+)[^)]*\)/g))
    .filter(([, , target]) => !/^[a-z]+:/.test(target!))
    .filter(([, words, target]) => {
      const own = normalize(join(dirname(path), target!));
      const source = languages.slice(1).reduce((all, { id }) => all.replace(`docs/${id}/`, 'docs/'), own);
      return own !== source && existsSync(join(repo, own)) && englishNames.get(source)?.includes(words) && words !== titleOf(read(own)) && !productPages.includes(words!);
    })
    .map(([link]) => link);

const translated = languages
  .slice(1)
  .flatMap((language) => groups.flatMap((group) => group.entries.filter((entry) => isWritten(language, entry)).map((entry) => ({ language, route: routeOf(group, entry), source: entry.source, path: translationOf(language, entry.source) }))));

describe('a page of the docs in another language', () => {
  it('stands beside its original, under the id of the language', () => {
    expect(translated.map(({ path }) => path)).toContain('docs/pt-br/guide/02-quick-start-local.md');
    expect(translated.every(({ path }) => existsSync(join(repo, path)))).toBe(true);
  });

  for (const { path, source } of translated) {
    describe(path, () => {
      it('has the headings of its original', () => {
        expect(levels(read(path))).toEqual(levels(read(source)));
      });

      it('gives the same commands, with its own comments', () => {
        expect(commands(read(path))).toEqual(commands(read(source)));
      });

      it('names the same options, files and keys', () => {
        expect(names(read(path))).toEqual(names(read(source)));
      });

      it('leads to the same pages', () => {
        expect(links(path)).toEqual(links(source));
      });

      it('calls a translated page by its name in this language', () => {
        expect(linksWithEnglishNames(path)).toEqual([]);
      });

      it('has every row of its tables', () => {
        expect(rows(read(path))).toBe(rows(read(source)));
      });
    });
  }
});

describe('the languages of a page', () => {
  it('are all of them for the landing page, the first page of the docs and the list of the blog', () => {
    expect(['/', '/docs', '/blog'].map((path) => languagesOf(path).length)).toEqual([languages.length, languages.length, languages.length]);
  });

  it('are those somebody wrote it in for a page of the docs', () => {
    expect(translated.every(({ route, language }) => languagesOf(route).includes(language))).toBe(true);
    expect(languagesOf('/docs/reference/contract').map(({ id }) => id)).toEqual(['en']);
  });

  it('is English for a post', () => {
    expect(languagesOf('/blog/a-post').map(({ id }) => id)).toEqual(['en']);
  });
});
