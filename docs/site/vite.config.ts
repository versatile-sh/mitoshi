import { reactRouter } from '@react-router/dev/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';
import { fumadocsMdx } from 'fumadocs-mdx/vite';

export default defineConfig({
  plugins: [fumadocsMdx(), tailwindcss(), reactRouter()],
  build: { assetsInlineLimit: (file: string) => (file.endsWith('.webp') ? false : undefined) },
  resolve: { tsconfigPaths: true },
  server: { fs: { allow: ['../..'] } },
});
