import { describe, expect, it } from 'vite-plus/test'
import tokens from './tokens.css?raw'

const raw = (glob: Record<string, unknown>): Record<string, string> =>
  Object.fromEntries(Object.entries(glob).map(([file, text]) => [file, String(text)]))

const sheets = raw(import.meta.glob('../**/*.css', { query: '?raw', import: 'default', eager: true }))
const modules = raw(
  import.meta.glob(['../**/*.ts', '../**/*.tsx', '!../**/*.test.*'], {
    query: '?raw',
    import: 'default',
    eager: true,
  }),
)

const texts = (): [string, string][] => [...Object.entries(sheets), ...Object.entries(modules)]

const definitions = (): Set<string> => {
  const found = new Set<string>()
  for (const text of Object.values(sheets))
    for (const m of text.matchAll(/(--[\w-]+)\s*:/g)) found.add(m[1] ?? '')
  for (const text of Object.values(modules)) {
    for (const m of text.matchAll(/['"`](--[\w-]+)['"`]/g)) found.add(m[1] ?? '')
    for (const m of text.matchAll(/(--[\w-]+)\s*:/g)) found.add(m[1] ?? '')
  }
  return found
}

describe('custom properties', () => {
  it('every var() without a fallback names a property that is defined somewhere', () => {
    const defined = definitions()
    const missing = texts().flatMap(([file, text]) =>
      [...text.matchAll(/var\(\s*(--[\w-]+)\s*\)/g)]
        .map((m) => m[1] ?? '')
        .filter((name) => !defined.has(name))
        .map((name) => `${file}: ${name}`),
    )
    expect(missing).toEqual([])
  })

  it('defines the shared sizes the features read', () => {
    for (const name of [
      '--icon-pick',
      '--icon-status',
      '--spark-height',
      '--chip-height',
      '--item-height',
      '--radius-card',
      '--control-height-lg',
      '--nav-icon',
    ])
      expect(tokens).toContain(`${name}:`)
  })
})
