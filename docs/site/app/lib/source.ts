import { loader } from 'fumadocs-core/source';
import { pageSchema } from 'fumadocs-core/source/schema';
import { defineDocs } from 'fumadocs-mdx/macro';
import { applyMdxPreset } from 'fumadocs-mdx/config';
import { docsRoute } from './shared';
import { codeThemes } from './code-themes';

export const docs = defineDocs({
  dir: 'content/docs',
  docs: {
    async: true,
    mdxOptions: applyMdxPreset({ rehypeCodeOptions: { themes: codeThemes } }),
    schema: pageSchema,
  },
});

export const source = loader({ source: docs.toFumadocsSource(), baseUrl: docsRoute });
