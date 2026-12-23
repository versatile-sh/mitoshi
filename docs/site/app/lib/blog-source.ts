import { loader } from 'fumadocs-core/source';
import { pageSchema } from 'fumadocs-core/source/schema';
import { defineDocs } from 'fumadocs-mdx/macro';
import { z } from 'zod';
import { mdxOptions } from './mdx';

export const blogDocs = defineDocs({
  dir: 'content/blog',
  docs: {
    async: true,
    mdxOptions,
    schema: pageSchema.extend({ date: z.string(), author: z.string() }),
  },
});

export const blogSource = loader({ source: blogDocs.toFumadocsSource(), baseUrl: '/blog' });
