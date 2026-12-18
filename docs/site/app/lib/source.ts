import { loader } from 'fumadocs-core/source';
import { pageSchema } from 'fumadocs-core/source/schema';
import { defineDocs } from 'fumadocs-mdx/macro';
import { applyMdxPreset } from 'fumadocs-mdx/config';
import { docsRoute } from './shared';

const ink = '#0e1116';
const muted = '#5a6270';

const monochrome = (foreground: string, quiet: string) => ({
  name: foreground === ink ? 'mitoshi-light' : 'mitoshi-dark',
  type: foreground === ink ? ('light' as const) : ('dark' as const),
  colors: { 'editor.background': 'transparent', 'editor.foreground': foreground },
  tokenColors: [
    { scope: ['comment', 'punctuation.definition.comment'], settings: { foreground: quiet, fontStyle: 'italic' } },
    { scope: ['keyword', 'storage', 'entity.name.tag', 'support.type.property-name', 'entity.name.function'], settings: { foreground, fontStyle: 'bold' } },
    { scope: ['punctuation', 'meta.brace'], settings: { foreground: quiet } },
  ],
});

export const docs = defineDocs({
  dir: 'content/docs',
  docs: {
    async: true,
    mdxOptions: applyMdxPreset({
      rehypeCodeOptions: { themes: { light: monochrome(ink, muted), dark: monochrome('#f4f5f6', '#8a919c') } },
    }),
    schema: pageSchema,
  },
});

export const source = loader({ source: docs.toFumadocsSource(), baseUrl: docsRoute });
