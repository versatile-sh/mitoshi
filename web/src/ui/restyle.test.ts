import { describe, expect, it } from 'vite-plus/test'
import { namesNothing, oneByOne, partsOf } from '../testing/selectors'

const sheets = import.meta.glob<string>('../**/*.css', { query: '?raw', import: 'default', eager: true })

const GROUP = /:(?:is|where|not|has)\([^()]*\)/g
const EVERYTHING = /(?:^|[\s>+~,])\*?:(?:hover|focus-within)(?![\w-])/

const selectors = Object.entries(sheets).flatMap(([file, css]) =>
  [...css.matchAll(/([^{}]+)\{/g)].map((m) => ({ file, selector: (m[1] ?? '').trim() })),
)

const looksInside = (selector: string): boolean =>
  oneByOne(selector).some(
    (one) =>
      partsOf(one)
        .slice(0, -1)
        .some((p) => p.includes(':has(')) && namesNothing(one),
  )

describe('a rule under an element that is judged by what it holds', () => {
  const rules = selectors.filter((s) => !s.selector.startsWith('@'))

  it('is told from one that names what it changes', () => {
    expect(looksInside('.page:has(.open) :not(.open, :has(.open))')).toBe(true)
    expect(looksInside('.page:has(.open) > *')).toBe(true)
    expect(looksInside('.page:has(.open) :is(.cell > a, .cell > :not(b))')).toBe(true)
    expect(looksInside('.page:has(.open) > :is(.cell, a):hover')).toBe(false)
    expect(looksInside('.page .cell:not(:has(.open))')).toBe(false)
  })

  it('names what it changes: one for every element restyles the whole page each time anything is drawn', () => {
    expect(rules.filter((s) => looksInside(s.selector)).map((s) => `${s.file}: ${s.selector}`)).toEqual([])
  })
})

describe('a rule for what holds the pointer or the focus', () => {
  it('is found in the sheets, so this test reads real rules', () => {
    expect(selectors.filter((s) => s.selector.includes(':hover')).length).toBeGreaterThan(50)
  })

  it('names its elements: one for every element restyles the whole page each time the focus moves', () => {
    const wrong = selectors.filter((s) => EVERYTHING.test(s.selector.replace(GROUP, '[group]')))
    expect(wrong.map((s) => `${s.file}: ${s.selector}`)).toEqual([])
  })
})
