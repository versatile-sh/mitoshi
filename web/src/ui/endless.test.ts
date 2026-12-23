import { describe, expect, it } from 'vite-plus/test'

const sheets = import.meta.glob<string>('../**/*.css', { query: '?raw', import: 'default', eager: true })

const endless = Object.entries(sheets).flatMap(([file, css]) =>
  [...css.matchAll(/animation:([^;]*\binfinite\b[^;]*);/g)].map((m) => ({ file, rule: (m[1] ?? '').trim() })),
)

const roundsOf = (rule: string): number => Number(/calc\((\d+) \* var\(--duration-/.exec(rule)?.[1] ?? 1)

describe('an animation without an end', () => {
  it('is found in the sheets, so this test reads real rules', () => {
    expect(endless.length).toBeGreaterThan(5)
  })

  it('goes round at least ten times in one iteration: React hears the end of each, and that wakes the page', () => {
    expect(endless.filter((e) => roundsOf(e.rule) < 10).map((e) => `${e.file}: ${e.rule}`)).toEqual([])
  })
})
