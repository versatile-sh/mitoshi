import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { RunRows } from './StatRows'
import { runRow as row, totals } from './testData'

describe('the rows of runs with tests', () => {
  it('tell the two tools of one workflow run apart', () => {
    const out = renderToStaticMarkup(
      <RunRows runs={[row({ framework: 'cypress' }), row({ framework: 'playwright' })]} fleet />,
    )
    const cells = [...out.matchAll(/data-label="Stack"[^>]*><span[^>]*>([^<]+)</g)].map((m) => m[1])
    expect(cells).toEqual(['Cypress', 'Playwright'])
    expect(out).toContain('Cypress · 5 passed · main')
  })

  it('say how many tests keep the result of an earlier attempt of the run', () => {
    const out = renderToStaticMarkup(
      <RunRows runs={[row({ run_attempt: 2, totals: totals({ tests: 2, passed: 2 }), carried: 3 })]} fleet />,
    )
    expect(out).toContain('Playwright · 2 passed, 3 from before · main')
    expect(out).toContain('title="2 passed, 3 from an earlier attempt"')
  })
})
