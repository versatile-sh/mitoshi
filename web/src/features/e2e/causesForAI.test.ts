import { describe, expect, it } from 'vite-plus/test'
import { causesForAI, type Cause } from './derive'
import { e2eTest } from './testData'

const tool = { framework: 'playwright', version: '1.61.0' } as const
const page = 'https://app.example/#/run/o/r/7/1?tab=tests'

const cause = (over: Partial<Cause> = {}): Cause => ({
  id: 'c1',
  framework: 'playwright',
  message: 'expect(locator).toBeVisible() failed',
  own: {},
  age: 'new',
  more: 0,
  tests: [
    e2eTest({ id: 'a', title_path: ['Checkout', 'pays'], outcome: 'failed', failure: 'new', line: 12 }),
  ],
  ...over,
})

describe('causesForAI', () => {
  it('names the run once and each error once with the tests it broke', () => {
    const flaky = e2eTest({
      id: 'b',
      title_path: ['Cart', 'adds'],
      spec: 'tests/cart.spec.ts',
      line: 0,
      project: '',
      outcome: 'flaky',
      flaky_reasons: ['retry_in_run'],
    })
    const text = causesForAI(
      [cause(), cause({ id: 'c2', message: 'Timeout of 30000 ms', tests: [cause().tests[0]!, flaky] })],
      [tool],
      { repo: 'o/r', branch: 'main', sha: 'abc' },
      page,
    )
    const [head, first, second, ...rest] = text.split('\n\n---\n\n')
    expect(rest).toEqual([])
    expect(head).toMatch(/^# 2 tests to fix\n/)
    expect(head).toContain('- Repository: o/r')
    expect(head).toContain(`- Page: ${page}`)
    expect(first).toMatch(
      /^## Cause 1 of 2, 1 test\n\n```\nexpect\(locator\)\.toBeVisible\(\) failed\n```\n\n- Checkout › pays \(/,
    )
    expect(second).toMatch(/^## Cause 2 of 2, 2 tests\n\n```\nTimeout of 30000 ms\n```\n\n/)
    expect(second).toContain(
      '- Cart › adds (tests/cart.spec.ts): flaky (it failed, then passed on a retry of the same run)',
    )
  })

  it('gives a test whose error says something else its own words', () => {
    const [first] = cause().tests
    const other = e2eTest({
      id: 'b',
      title_path: ['Cart', 'adds'],
      spec: 'a.ts',
      line: 0,
      project: '',
      outcome: 'failed',
    })
    const text = causesForAI(
      [
        cause({
          message: 'expected 5 to be 6',
          own: { b: 'expected 4 to be 6\nin a.ts' },
          tests: [first!, other],
        }),
      ],
      [tool],
      { repo: 'o/r' },
      page,
    )
    expect(text).toMatch(/\n- Cart › adds \(a\.ts\): failed.*, expected 4 to be 6 in a\.ts$/)
    expect(text.match(/expected 5 to be 6/g)).toHaveLength(1)
  })

  it('says so when the tests failed without a message', () => {
    expect(causesForAI([cause({ message: '' })], [tool], { repo: 'o/r' }, page)).toContain(
      '## Cause, 1 test\n\nThe report has no error text for these tests.\n\n- Checkout › pays',
    )
  })

  it('counts the tests that a big run does not list', () => {
    const text = causesForAI([cause({ more: 90 })], [tool], { repo: 'o/r' }, page)
    expect(text).toContain('## Cause, 91 tests\n')
    expect(text).toMatch(/\n- 81 more tests with this error$/)
  })

  it('names every tool and says where a test is in the words of its own', () => {
    const go = e2eTest({ id: 'g', framework: 'go', spec: 'o/r/net', project: '', outcome: 'failed' })
    const text = causesForAI(
      [cause(), cause({ id: 'g', framework: 'go', tests: [go] })],
      [tool, { framework: 'go', version: '' }],
      { repo: 'o/r' },
      page,
    )
    expect(text).toContain('- Tools: Playwright 1.61.0, Go')
    expect(text).toContain('(o/r/net:4): failed')
  })

  it('counts what it leaves out of a long list', () => {
    const many = Array.from({ length: 14 }, (_, i) => e2eTest({ id: `t${i}`, outcome: 'failed' }))
    const text = causesForAI(
      Array.from({ length: 23 }, (_, i) => cause({ id: `c${i}`, tests: many })),
      [tool],
      { repo: 'o/r' },
      page,
    )
    expect(text).toMatch(/^# 14 tests to fix\n/)
    expect(text.match(/^## Cause /gm)).toHaveLength(20)
    expect(text.match(/^- 4 more tests with this error$/gm)).toHaveLength(20)
    expect(text.endsWith('\n\n---\n\n3 more causes left out.')).toBe(true)
  })
})
