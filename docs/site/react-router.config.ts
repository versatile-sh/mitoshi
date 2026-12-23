import type { Config } from '@react-router/dev/config';
import { readPosts } from './src/blog';
import { docsUrls } from './src/docs-urls';
import { languages, missingIn, pathIn } from './src/languages';

export default {
  ssr: false,
  prerender({ getStaticPaths }) {
    const blog = ['/blog', ...readPosts(process.cwd()).map((post) => post.url)];
    return [...new Set([...getStaticPaths(), ...docsUrls(), ...languages.map(missingIn), ...languages.flatMap((language) => blog.map((path) => pathIn(language, path)))])];
  },
} satisfies Config;
