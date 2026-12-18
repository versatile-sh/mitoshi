import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite-plus'

export default defineConfig({
  plugins: [react()],
  base: './',
  build: {
    outDir: 'static',
    emptyOutDir: true,
    sourcemap: false,
    chunkSizeWarningLimit: 300,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: 'react', test: /node_modules[\\/](react|react-dom|scheduler)[\\/]/, priority: 20 },
            { name: 'ui', test: /src[\\/]ui[\\/](?!sdk[\\/])[^\\/]+\.(tsx?|css)$/, priority: 5 },
            { name: 'state', test: /node_modules[\\/](@reduxjs|redux|react-redux|redux-thunk|reselect|immer|use-sync-external-store)[\\/]/, priority: 10 },
          ],
        },
      },
    },
  },
  server: {
    port: 5173,
    proxy: { '/api': 'http://127.0.0.1:7788' },
  },
  lint: {
    ignorePatterns: [
      'static/**',
      'public/**',
      'node_modules/**',
      'e2e/**',
      'scripts/**',
      'playwright.config.ts',
      'layout-report/**',
    ],
    categories: { correctness: 'error', suspicious: 'error', perf: 'error' },
    rules: {
      'no-console': 'error',
      'react/jsx-key': 'error',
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
    include: ['src/**/*.test.ts', 'src/**/*.test.tsx'],
  },
})
