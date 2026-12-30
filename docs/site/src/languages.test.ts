import { describe, expect, it } from 'bun:test';
import { dayIn, languageOf, languages, linkIn, missingFor, missingPages, pathIn, plainPath, searchFile, versionsOf, wantedOf } from './languages';
import { siteUrl } from './site';

const [english, portuguese] = languages;

describe('the language of an address', () => {
  it('is English at the root and in every page without a prefix', () => {
    expect(['/', '/docs', '/blog/why', '/pt-brx', '/pt'].map((path) => languageOf(path).id)).toEqual(['en', 'en', 'en', 'en', 'en']);
  });

  it('is the one of the prefix, with or without a page behind it', () => {
    expect(['/pt-br', '/pt-br/docs', '/pt-br#system'].map((path) => languageOf(path).id)).toEqual(['pt-br', 'pt-br', 'pt-br']);
  });
});

describe('the address of a page in another language', () => {
  it('keeps the page and the place in it', () => {
    const pages = ['/', '/#system', '/docs', '/docs/start/faq#cost'];
    expect(pages.map((path) => pathIn(portuguese, path))).toEqual(['/pt-br', '/pt-br#system', '/pt-br/docs', '/pt-br/docs/start/faq#cost']);
    expect(pages.map((path) => pathIn(english, pathIn(portuguese, path)))).toEqual(pages);
  });

  it('is the same address when the page is in that language already', () => {
    expect(pathIn(portuguese, '/pt-br/docs')).toBe('/pt-br/docs');
    expect(plainPath('/pt-br')).toBe('/');
  });
});

describe('the addresses that a page names for a search engine', () => {
  it('are one for each language, and the English one for a reader of any other', () => {
    expect(versionsOf('/pt-br/docs', true)).toEqual({ en: `${siteUrl}/docs`, 'pt-BR': `${siteUrl}/pt-br/docs`, 'x-default': `${siteUrl}/docs` });
  });

  it('end in a slash only at the root', () => {
    expect(versionsOf('/', true)).toEqual({ en: `${siteUrl}/`, 'pt-BR': `${siteUrl}/pt-br`, 'x-default': `${siteUrl}/` });
  });

  it('are none for a page that nobody translated', () => {
    expect(versionsOf('/pt-br/docs/start/faq', false)).toEqual({});
  });
});

describe('a link of a page', () => {
  it('stays in the language of the page', () => {
    expect(['/', '/#system', '/docs', '/docs/start/faq#cost', '/blog/why'].map((to) => linkIn(portuguese, to))).toEqual(['/pt-br', '/pt-br#system', '/pt-br/docs', '/pt-br/docs/start/faq#cost', '/pt-br/blog/why']);
  });

  it('leads to a file or to another site as it is', () => {
    const others = ['/install', '/llms.txt', '/docsearch', 'https://github.com/versatile-sh/mitoshi', '#main'];
    expect(others.map((to) => linkIn(portuguese, to))).toEqual(others);
  });
});

describe('what stands once for each language', () => {
  it('is the index of the search', () => {
    expect(languages.map(searchFile)).toEqual(['/api/search', '/api/search-pt-br']);
  });

  it('is the way a day is written', () => {
    expect(languages.map((language) => dayIn(language, '2026-12-03'))).toEqual(['December 3, 2026', '3 de dezembro de 2026']);
  });
});

describe('the page for an address that does not exist', () => {
  it('comes from the route that the browser finds for the address', () => {
    expect(['/nada', '/docs/nada', '/docs/start/nada', '/blog/nada', '/blog/2026/nada'].map(missingFor)).toEqual(['/404', '/docs/404', '/docs/404', '/blog/404', '/404']);
  });

  it('is in the language of the address', () => {
    expect(['/pt-br/nada', '/pt-br/docs/nada', '/pt-br/blog/nada'].map(missingFor)).toEqual(['/pt-br/404', '/pt-br/docs/404', '/pt-br/blog/404']);
  });

  it('is drawn in advance', () => {
    expect(missingPages).toEqual(['/404', '/docs/404', '/blog/404', '/pt-br/404', '/pt-br/docs/404', '/pt-br/blog/404']);
  });
});

describe('the language a browser asks for', () => {
  it('is the first one the site has, whatever the country', () => {
    expect(wantedOf(['de-DE', 'pt-PT', 'en'])?.id).toBe('pt-br');
    expect(wantedOf(['en-GB', 'pt-BR'])?.id).toBe('en');
  });

  it('is none when the site has none of them', () => {
    expect(wantedOf(['fr', 'de'])).toBeUndefined();
  });
});
