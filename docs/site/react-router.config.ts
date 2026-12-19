import type { Config } from '@react-router/dev/config';
import { readPosts } from './src/blog';
import { docsUrls } from './src/docs-urls';

export default {
  ssr: false,
  prerender({ getStaticPaths }) {
    const root = process.cwd();
    return [...new Set([...getStaticPaths(), ...docsUrls(root), '/blog', ...readPosts(root).map((p) => p.url)])];
  },
} satisfies Config;
