import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { ErrorRows, ErrorTestRows } from './ErrorRows'
import type { ErrorRun, ErrorStat, ErrorTest } from './errorStats'

const run: ErrorRun = {
  run_id: 90,
  run_attempt: 2,
  run_number: 12,
  workflow: 'e2e',
  branch: 'main',
  sha: 'abcdef1234567',
}

const seen = { runs: 3, first_at: '2026-12-10T10:00:00Z', last_at: '2026-12-20T10:00:00Z', last_run: run }

const error = (over: Partial<ErrorStat> = {}): ErrorStat => ({
  ...seen,
  repo: 'o/r',
  id: '0123456789abcdef',
  frameworks: ['playwright'],
  message: "Error: expect(locator).toBeVisible() failed\nLocator: getByRole('row')",
  count: 9,
  tests: 2,
  duration_ms: null,
  ...over,
})

const test = (over: Partial<ErrorTest> = {}): ErrorTest => ({
  ...seen,
  id: 'fedcba9876543210',
  spec: 'tests/a.spec.ts',
  project: 'chromium',
  title_path: ['Cart', 'adds an item'],
  framework: 'cypress',
  ...over,
})

const hrefs = (out: string): string[] => [...out.matchAll(/href="([^"]+)"/g)].map((m) => m[1] ?? '')

const timeLost = (value: number | null): string =>
  /data-label="Time lost".*?<\/td>/.exec(
    renderToStaticMarkup(<ErrorRows errors={[error({ duration_ms: value })]} fleet={false} />),
  )?.[0] ?? ''

describe('a row of the most common errors', () => {
  it('opens the tests that had it, and the newest run from its last date', () => {
    const out = renderToStaticMarkup(<ErrorRows errors={[error()]} fleet={false} />)
    expect(hrefs(out)).toEqual([
      '#/tests/results/o/r?tab=errors&amp;error=0123456789abcdef',
      '#/run/o/r/90/2?tab=tests&amp;tool=playwright',
    ])
    expect(out).toContain('expect(locator).toBeVisible() failed')
    expect(out).toContain('Locator: getByRole(&#x27;row&#x27;)')
  })

  it('has a name and its counts for a reader who may not see the text', () => {
    const out = renderToStaticMarkup(<ErrorRows errors={[error({ message: '' })]} fleet />)
    expect(out).toContain('Error 01234567')
    expect(out).toContain('Playwright · 2 tests')
    expect(out).toMatch(/data-label="Failures"[^>]*>9</)
  })

  it('says that a time nothing measured is not available', () => {
    expect(timeLost(null)).toContain('n/a')
    expect(timeLost(61_000)).toContain('1m 01s')
  })
})

describe('a test that had an error', () => {
  it('opens in the newest run where it had the error, with the tool it ran in', () => {
    const out = renderToStaticMarkup(<ErrorTestRows repo="o/r" tests={[test()]} />)
    expect(hrefs(out)).toEqual(['#/run/o/r/90/2?tab=tests&amp;tool=cypress&amp;test=fedcba9876543210'])
    expect(out).toContain('adds an item')
  })

  it('is named by its id when the store kept no title', () => {
    const out = renderToStaticMarkup(<ErrorTestRows repo="o/r" tests={[test({ title_path: [] })]} />)
    expect(out).toContain('Test fedcba98')
  })
})
