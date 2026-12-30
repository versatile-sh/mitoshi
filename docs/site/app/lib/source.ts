import { createElement } from 'react';
import { loader } from 'fumadocs-core/source';
import { pageSchema } from 'fumadocs-core/source/schema';
import { z } from 'zod';
import { defineDocs } from 'fumadocs-mdx/macro';
import { docsRoute } from './shared';
import { mdxOptions } from './mdx';
import { SpriteGlyph, glyphs } from '@/components/glyph-sprite';
import { pathIn, type Language } from '../../src/languages';

const english = defineDocs({
  dir: 'content/docs',
  docs: {
    async: true,
    mdxOptions,
    schema: pageSchema.extend({ seoTitle: z.string().optional(), updated: z.string(), newer: z.string().optional() }),
  },
});

const translated = defineDocs({
  dir: 'content/translations',
  docs: {
    async: true,
    mdxOptions,
    schema: pageSchema.extend({ seoTitle: z.string().optional(), updated: z.string(), newer: z.string().optional() }),
  },
});

/** The document of a page, in English when nobody translated it. */
export const documentOf = ({ id }: Language, path: string) => translated.getPage(`${id}/${path}`) ?? english.getPage(path);

/** Whether a page is written in a language that is not English. */
export const isTranslated = ({ id }: Language, path: string): boolean => translated.getPage(`${id}/${path}`) !== undefined;

function load(language: Language) {
  const own = new Map(translated.toFumadocsSource().files.map((file) => [file.path, file]));
  const source = english.toFumadocsSource();
  const files: typeof source.files = source.files.map((file) => ({ ...(own.get(`${language.id}/${file.path}`) ?? file), path: file.path }));
  return loader({
    source: { ...source, files },
    baseUrl: pathIn(language, docsRoute),
    icon: (name) => (name && glyphs[name] ? createElement(SpriteGlyph, { name }) : undefined),
  });
}

const loaded = new Map<string, ReturnType<typeof load>>();

/** The docs as one language shows them: its menu, its addresses, and each page in it or else in English. */
export function sourceIn(language: Language) {
  const source = loaded.get(language.id) ?? load(language);
  loaded.set(language.id, source);
  return source;
}
