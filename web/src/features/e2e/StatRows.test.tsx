import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { RunRows } from './StatRows'
import { totals } from './testData'
import type { RunRow } from './types'

const row = (over: Partial<RunRow>): RunRow => ({
  repo: 'o/r',
  run_id: 7,
  run_attempt: 1,
  framework: 'playwright',
  workflow: 'examples',
  run_number: 33,
  branch: 'main',
  sha: 'abc',
  at: '',
  limited: false,
  duration_ms: 1000,
  totals: totals({ tests: 5, passed: 5 }),
  projects: [],
  shards: null,
  ...over,
})

describe('the rows of browser test runs', () => {
  it('tell the two tools of one workflow run apart', () => {
    const out = renderToStaticMarkup(
      <RunRows runs={[row({ framework: 'cypress' }), row({ framework: 'playwright' })]} fleet />,
    )
    const cells = [...out.matchAll(/data-label="Tool"[^>]*><span[^>]*>([^<]+)</g)].map((m) => m[1])
    expect(cells).toEqual(['Cypress', 'Playwright'])
    expect(out).toContain('Cypress · 5 passed · main')
  })
})
