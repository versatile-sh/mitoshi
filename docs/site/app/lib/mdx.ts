import { applyMdxPreset } from 'fumadocs-mdx/config';
import { rehypeCodeDefaultOptions } from 'fumadocs-core/mdx-plugins';
import { codeBreaks, lineIndent } from '../../src/code-breaks';
import { tableWidths } from '../../src/table-widths';
import { codeThemes } from './code-themes';

/** How a text of the docs or the blog becomes a page: the colours of code, where long code goes on, and tables that fit. Only a function, so nothing of it reaches the browser. */
export const mdxOptions: ReturnType<typeof applyMdxPreset> = () =>
  applyMdxPreset({
    rehypeCodeOptions: { themes: codeThemes, transformers: [...(rehypeCodeDefaultOptions.transformers ?? []), lineIndent] },
    rehypePlugins: (plugins) => [...plugins, tableWidths, codeBreaks],
  })();
