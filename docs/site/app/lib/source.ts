import { createElement } from 'react';
import { loader } from 'fumadocs-core/source';
import { pageSchema } from 'fumadocs-core/source/schema';
import { z } from 'zod';
import { defineDocs } from 'fumadocs-mdx/macro';
import { applyMdxPreset } from 'fumadocs-mdx/config';
import { docsRoute } from './shared';
import { codeThemes } from './code-themes';
import * as docMarks from '@/components/doc-marks';
import * as marks from '@/components/marks';

export const docs = defineDocs({
  dir: 'content/docs',
  docs: {
    async: true,
    mdxOptions: applyMdxPreset({ rehypeCodeOptions: { themes: codeThemes } }),
    schema: pageSchema.extend({ updated: z.string().optional() }),
  },
});

const glyphs: Record<string, marks.Icon | undefined> = { ...marks, ...docMarks };

export const source = loader({
  source: docs.toFumadocsSource(),
  baseUrl: docsRoute,
  icon: (name) => {
    const Glyph = name ? glyphs[name] : undefined;
    return Glyph ? createElement(Glyph) : undefined;
  },
});
