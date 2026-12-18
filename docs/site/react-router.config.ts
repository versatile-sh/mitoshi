import type { Config } from '@react-router/dev/config';
import { docsUrls } from './src/docs-urls';

export default {
  ssr: false,
  prerender({ getStaticPaths }) {
    return [...new Set([...getStaticPaths(), ...docsUrls(process.cwd())])];
  },
} satisfies Config;
