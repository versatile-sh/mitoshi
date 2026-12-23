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

const ofTheRoot = (css: string): string[] =>
  [...css.matchAll(/:root[^{},]*\{([^{}]*)\}/g)].map((rule) => rule[1] ?? '')
const lengthOf = (rule: string, name: string) => new RegExp(`${name}:\\s*([^;]+);`).exec(rule)?.[1]

describe('the side space of a page', () => {
  it('is the one of its panels wherever one of the two is set, so that tabs and panels begin on one line', () => {
    const rules = Object.values(sheets)
      .flatMap(ofTheRoot)
      .filter((rule) => /--(?:gutter-page|pad-card):/.test(rule))
    expect(rules).toHaveLength(3)
    for (const rule of rules) expect(lengthOf(rule, '--pad-card')).toBe(lengthOf(rule, '--gutter-page'))
  })
})

describe('the green of what passed', () => {
  const PASSED = /[^{}]*(?:passed|(?:bar|seg)[\w-]*[.-](?:tone-)?ok)\b[^{}]*\{[^{}]*:\s*var\(--success\)/g
  const found = (css: string): number => [...css.matchAll(PASSED)].length

  it('is the quiet one on every bar and mark, so that a failure stands out beside it', () => {
    const bright = Object.entries(sheets).flatMap(([file, css]) =>
      [...css.matchAll(PASSED)].map((m) => `${file}: ${m[0].split('{')[0]?.trim() ?? ''}`),
    )
    expect(bright).toEqual([])
  })

  it('is known by the name of the bar, not by the tone of a figure', () => {
    expect(found('.strip.is-passed { color: var(--success); }')).toBe(1)
    expect(found('.rollup-seg.tone-ok { background: var(--success); }')).toBe(1)
    expect(found('.seg-ok { --seg: var(--success); }')).toBe(1)
    expect(found('.stat-gauge.tone-ok > span { background: var(--success); }')).toBe(0)
    expect(found('.is-passed { color: var(--chart-passed); }')).toBe(0)
  })
})

describe('the amber of the light theme', () => {
  const FILL =
    /(?:^|[\s{;])(?:background|background-color|fill|stroke|--piece|--seg|--spark):\s*var\(--(?:warn|queued)\)/g

  it('is a brown that reads as text, so an area takes the fill', () => {
    const wrong = Object.entries(sheets).flatMap(([file, css]) =>
      [...css.matchAll(FILL)].map((m) => `${file}: ${m[0].trim()}`),
    )
    expect(wrong).toEqual([])
    expect(tokens.match(/--warn-fill:/g)).toHaveLength(2)
  })
})
