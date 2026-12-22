import { describe, expect, it } from 'vite-plus/test'

const sheets = import.meta.glob<string>('../**/*.css', { query: '?raw', import: 'default', eager: true })
const scripts = import.meta.glob<string>(['../**/*.{ts,tsx}', '!../**/*.test.{ts,tsx}'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

const FOCUS = /:focus(?:-visible)?(?![\w-])/
const RING =
  /(?:^|[;\s])(?:outline(?:-color|-width|-style)?\s*:(?!\s*(?:none|0\b))|box-shadow\s*:|border(?:-color)?\s*:[^;]*--(?:accent|focus|brand))/

type Rule = { file: string; selector: string; body: string }

const rules: Rule[] = Object.entries(sheets).flatMap(([file, css]) =>
  [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m) => ({
    file,
    selector: (m[1] ?? '').trim(),
    body: m[2] ?? '',
  })),
)

const ringed = rules.filter((r) => FOCUS.test(r.selector) && RING.test(r.body))

describe('the ring around a focused control', () => {
  it('is drawn somewhere, so this test reads real rules', () => {
    expect(ringed.length).toBeGreaterThan(10)
  })

  it('shows for the keyboard alone: no rule draws it on plain focus, which a click also gives', () => {
    const wrong = ringed.filter((r) => !r.selector.includes('[data-keyboard-focus]'))
    expect(wrong.map((r) => `${r.file}: ${r.selector}`)).toEqual([])
  })

  it('has one test in code too, not the one of the browser, which turns true when a window comes back', () => {
    const wrong = Object.entries(scripts).filter(([, code]) => /matches\([^)]*:focus-visible/.test(code))
    expect(wrong.map(([file]) => file)).toEqual([])
  })
})
