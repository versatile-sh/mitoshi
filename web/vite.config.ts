import { replacesModules } from './scripts/testFiles'
import react from '@vitejs/plugin-react'
import { defineConfig, type Plugin } from 'vite-plus'

const SCAN_PARAM = 'scan'
const SCAN_URL = '/scripts/react-scan/node_modules/react-scan/dist/auto.global.js'
const SCAN_INSTALL = 'pnpm --dir scripts/react-scan install --frozen-lockfile --ignore-scripts'

const reactScan = (): Plugin => ({
  name: 'mitoshi-react-scan',
  apply: 'serve',
  transformIndexHtml: {
    order: 'pre',
    handler: async (_html, ctx) => {
      if (!new URL(ctx.originalUrl ?? ctx.path, 'http://localhost').searchParams.has(SCAN_PARAM)) return []
      const installed = (await ctx.server?.pluginContainer.resolveId(SCAN_URL)) != null
      return [
        installed
          ? { tag: 'script', attrs: { src: SCAN_URL }, injectTo: 'head-prepend' }
          : {
              tag: 'script',
              children: `console.warn(${JSON.stringify(`React Scan is not installed. Run: ${SCAN_INSTALL}`)})`,
              injectTo: 'head-prepend',
            },
      ]
    },
  },
})

const SHEET = /[ \t]*<link rel="stylesheet"[^>]*>\n?/g

const firstPaint = (): Plugin => ({
  name: 'mitoshi-first-paint',
  apply: 'build',
  transformIndexHtml: {
    order: 'post',
    handler: (html) => {
      const sheets = (html.match(SHEET) ?? []).map((link) =>
        link.replace('<link ', '<link fetchpriority="low" '),
      )
      return html
        .replace(SHEET, '')
        .replace('<script type="module" ', '<script type="module" fetchpriority="low" ')
        .replace(/[ \t]*<\/body>/, `${sheets.join('')}$&`)
    },
  },
})

const tests = ['src/**/*.test.ts', 'src/**/*.test.tsx', 'scripts/**/*.test.ts']
const alone = process.env['VITEST'] === undefined ? [] : replacesModules(tests, import.meta.dirname)

export default defineConfig({
  plugins: [react(), reactScan(), firstPaint()],
  build: {
    outDir: 'static',
    emptyOutDir: true,
    sourcemap: false,
    chunkSizeWarningLimit: 300,
    modulePreload: false,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: 'react', test: /node_modules[\\/](react|react-dom|scheduler)[\\/]/, priority: 20 },
            { name: 'ui', test: /src[\\/]ui[\\/](?!sdk[\\/])[^\\/]+\.(tsx?|css)$/, priority: 5 },
            {
              name: 'state',
              test: /node_modules[\\/](@reduxjs|redux|react-redux|redux-thunk|reselect|immer|use-sync-external-store)[\\/]/,
              priority: 10,
            },
          ],
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://127.0.0.1:7788',
      '/badge': 'http://127.0.0.1:7788',
      '/card': 'http://127.0.0.1:7788',
    },
  },
  lint: {
    ignorePatterns: [
      'static/**',
      'public/**',
      'node_modules/**',
      'e2e/**',
      'scripts/**',
      'playwright.*.ts',
      'layout-report/**',
    ],
    plugins: ['react', 'typescript', 'unicorn', 'oxc'],
    categories: { correctness: 'error', suspicious: 'error', perf: 'error' },
    rules: {
      'no-console': 'error',
      'react/jsx-key': 'error',
      'react/no-unstable-nested-components': ['error', { allowAsProps: true }],
      'react/react-in-jsx-scope': 'off',
      'react/no-array-index-key': 'off',
      'react/purity': 'off',
      'react/refs': 'off',
      'react/exhaustive-effect-dependencies': 'off',
      'react-hooks/rules-of-hooks': 'error',
      'react-hooks/exhaustive-deps': 'error',
      'typescript/no-explicit-any': 'error',
      'typescript/consistent-type-definitions': ['error', 'type'],
      'typescript/no-floating-promises': 'error',
    },
    overrides: [
      {
        files: ['src/shell/useOverflowGuard.ts'],
        rules: { 'no-console': ['error', { allow: ['warn'] }] },
      },
    ],
    options: { typeAware: true, typeCheck: true },
  },
  fmt: {
    semi: false,
    singleQuote: true,
    printWidth: 110,
    ignorePatterns: ['static/**', 'public/**', 'node_modules/**'],
  },
  test: {
    environment: 'node',
    pool: 'threads',
    css: { include: [/\.css\?raw$/] },
    projects: [
      { extends: true, test: { name: 'shared', isolate: false, include: tests, exclude: alone } },
      { extends: true, test: { name: 'alone', isolate: true, include: alone } },
    ],
  },
})
