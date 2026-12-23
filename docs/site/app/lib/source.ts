import { createElement } from 'react';
import { loader } from 'fumadocs-core/source';
import { pageSchema } from 'fumadocs-core/source/schema';
import { z } from 'zod';
import { defineDocs } from 'fumadocs-mdx/macro';
import { applyMdxPreset } from 'fumadocs-mdx/config';
import { docsRoute } from './shared';
import { codeThemes } from './code-themes';
import { SpriteGlyph, glyphs } from '@/components/glyph-sprite';
import { tableWidths } from '../../src/table-widths';

export const docs = defineDocs({
  dir: 'content/docs',
  docs: {
    async: true,
    mdxOptions: applyMdxPreset({ rehypeCodeOptions: { themes: codeThemes }, rehypePlugins: (plugins) => [...plugins, tableWidths] }),
    schema: pageSchema.extend({ updated: z.string().optional() }),
  },
});

export const source = loader({
  source: docs.toFumadocsSource(),
  baseUrl: docsRoute,
  icon: (name) => {
    return name && glyphs[name] ? createElement(SpriteGlyph, { name }) : undefined;
  },
});
