import { describe, expect, it } from 'vite-plus/test'
import { causesInPage, firstRows, type CausePart } from './causesInPage'
import type { Cause } from './derive'
import { e2eTest } from './testData'

const cause = (id: string, tests: number): Cause => ({
  id,
  framework: 'playwright',
  message: `Error ${id}`,
  own: {},
  age: 'new',
  more: 0,
  tests: Array.from({ length: tests }, (_, i) => e2eTest({ id: `${id}${i}` })),
})

const brief = (parts: readonly CausePart[]): string[] =>
  parts.map((p) => `${p.cause.id}: ${p.tests.length}${p.left ? ` and ${p.left} more` : ''}`)

const none = new Set<string>()

describe('the causes in the page', () => {
  it('shows ten tests of a cause that broke thousands, and the causes after it', () => {
    const { parts, rows } = causesInPage([cause('a', 3000), cause('b', 2)], none)
    expect(brief(parts)).toEqual(['a: 10 and 2990 more', 'b: 2'])
    expect(rows).toBe(15)
  })

  it('has no row for one test that is left', () => {
    expect(brief(causesInPage([cause('a', 11)], none).parts)).toEqual(['a: 11'])
  })

  it('has every test of a cause that the reader opened', () => {
    const { parts, rows } = causesInPage([cause('a', 3000), cause('b', 12)], new Set(['playwright|a']))
    expect(brief(parts)).toEqual(['a: 3000', 'b: 10 and 2 more'])
    expect(rows).toBe(3001 + 12)
  })

  it('cuts the list at a number of rows, in the middle of a cause too', () => {
    const { parts } = causesInPage([cause('a', 3), cause('b', 50), cause('c', 1)], none)
    expect(brief(firstRows(parts, 100))).toEqual(brief(parts))
    expect(brief(firstRows(parts, 8))).toEqual(['a: 3', 'b: 3'])
    expect(brief(firstRows(parts, 4))).toEqual(['a: 3'])
  })

  it('keeps a row for the tests that a big run does not list', () => {
    expect(causesInPage([{ ...cause('a', 2), more: 900 }], none).rows).toBe(4)
  })
})
