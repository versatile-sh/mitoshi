import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import type { SpecRow } from './derive'
import { totals } from './testData'
import { SpecRows } from './TestRows'

const reason = 'stopped after 2 failed specs, as max-failures says'

const row = (over: Partial<SpecRow>): SpecRow => ({
  path: 'cart.cy.js',
  projects: ['electron'],
  duration_ms: 1200,
  totals: totals({ tests: 2, passed: 2 }),
  not_run: [],
  kept: [],
  ...over,
})

const draw = (specs: SpecRow[]) =>
  renderToStaticMarkup(<SpecRows specs={specs} to={(path) => `#/tests/${path}`} />)

describe('the rows of spec files', () => {
  it('open the tests of a file that ran', () => {
    const out = draw([row({})])
    expect(out).toContain('href="#/tests/cart.cy.js"')
    expect(out).toContain('1.2s')
  })

  it('say that a file never started and why, with nothing to open and no number', () => {
    const out = draw([row({ totals: totals(), duration_ms: 0, not_run: [{ project: 'electron', reason }] })])
    expect(out).toContain('aria-label="Not run"')
    expect(out).toContain(`Not run: ${reason}`)
    expect(out).not.toContain('href')
    expect(out).not.toContain('0ms')
    expect(out).not.toContain('no test')
  })

  it('say that the results of a file are from an earlier attempt of the run', () => {
    const out = draw([row({ kept: [{ project: 'electron', from_attempt: 1 }] })])
    expect(out).toMatch(/e2e-name-trail[^>]*> From attempt 1</)
    expect(out).toMatch(/e2e-name-rest[^>]*>2 passed\. From attempt 1</)
    expect(draw([row({})])).not.toContain('From attempt')
  })

  it('keep the result of a file that only one project never started', () => {
    const out = draw([row({ projects: ['electron', 'chrome'], not_run: [{ project: 'chrome', reason }] })])
    expect(out).toContain('aria-label="Passed"')
    expect(out).toContain(`2 passed. Not run in chrome: ${reason}`)
    expect(out).toContain('href="#/tests/cart.cy.js"')
  })
})
