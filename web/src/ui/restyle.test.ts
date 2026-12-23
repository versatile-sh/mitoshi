import { describe, expect, it } from 'vite-plus/test'

const sheets = import.meta.glob<string>('../**/*.css', { query: '?raw', import: 'default', eager: true })

const GROUP = /:(?:is|where|not|has)\([^()]*\)/g
const EVERYTHING = /(?:^|[\s>+~,])\*?:(?:hover|focus-within)(?![\w-])/

const selectors = Object.entries(sheets).flatMap(([file, css]) =>
  [...css.matchAll(/([^{}]+)\{/g)].map((m) => ({ file, selector: (m[1] ?? '').trim() })),
)

describe('a rule for what holds the pointer or the focus', () => {
  it('is found in the sheets, so this test reads real rules', () => {
    expect(selectors.filter((s) => s.selector.includes(':hover')).length).toBeGreaterThan(50)
  })

  it('names its elements: one for every element restyles the whole page each time the focus moves', () => {
    const wrong = selectors.filter((s) => EVERYTHING.test(s.selector.replace(GROUP, '[group]')))
    expect(wrong.map((s) => `${s.file}: ${s.selector}`)).toEqual([])
  })
})
