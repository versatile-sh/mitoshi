import { describe, expect, it } from 'bun:test';
import { languageOf, languages, pathIn, plainPath, wantedOf } from './languages';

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

describe('the language a browser asks for', () => {
  it('is the first one the site has, whatever the country', () => {
    expect(wantedOf(['de-DE', 'pt-PT', 'en'])?.id).toBe('pt-br');
    expect(wantedOf(['en-GB', 'pt-BR'])?.id).toBe('en');
  });

  it('is none when the site has none of them', () => {
    expect(wantedOf(['fr', 'de'])).toBeUndefined();
  });
});
