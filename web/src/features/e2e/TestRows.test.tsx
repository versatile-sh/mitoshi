import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import type { SpecRow } from './derive'
import { e2eTest, totals } from './testData'
import { CauseRows, SpecRows, TestRows } from './TestRows'
import type { Framework } from './types'

const reason = 'stopped after 2 failed specs, as max-failures says'

const row = (over: Partial<SpecRow>): SpecRow => ({
  framework: 'cypress',
  path: 'cart.cy.js',
  projects: ['electron'],
  duration_ms: 1200,
  totals: totals({ tests: 2, passed: 2 }),
  not_run: [],
  kept: [],
  ...over,
})

const draw = (specs: SpecRow[], tools: readonly Framework[] = ['cypress']) =>
  renderToStaticMarkup(<SpecRows specs={specs} tools={tools} to={(path) => `#/tests/${path}`} />)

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

const pkg = (name: string): SpecRow =>
  row({ framework: 'go', path: `ex.com/vtc/internal/${name}`, projects: [''] })

describe('the rows of packages', () => {
  it('show what differs strong, after what every package starts with, and no column for projects', () => {
    const out = draw([pkg('net'), pkg('plan')], ['go'])
    expect(out).toContain('Packages of this run')
    expect(out).toContain('ex.com/vtc/internal/</span>')
    expect(out).toMatch(/e2e-name-own">net</)
    expect(out).not.toContain('Projects')
  })

  it('name their stack beside those of another tool', () => {
    const out = draw([pkg('net'), row({})], ['go', 'cypress'])
    expect(out).toContain('Groups of this run')
    expect(out).toMatch(/Stack<.*>Go<.*>Cypress · electron</s)
  })
})

const to = (t: { id: string }) => `#/${t.id}`

describe('the rows of tests', () => {
  const go = { framework: 'go', limited: false }
  const pytest = { framework: 'pytest', limited: true }
  const failed = e2eTest({ id: 'g', framework: 'go', project: '', spec: 'ex.com/net', outcome: 'failed' })
  const plain = e2eTest({ id: 'p', framework: 'pytest', project: '', spec: 'tests/a.py', retries: null })

  it('have a column for attempts only where a report tells them', () => {
    expect(renderToStaticMarkup(<TestRows tests={[failed]} to={to} tools={[go]} />)).toContain('Attempts')
    expect(renderToStaticMarkup(<TestRows tests={[plain]} to={to} tools={[pytest]} />)).not.toContain(
      'Attempts',
    )
    const both = renderToStaticMarkup(<TestRows tests={[failed, plain]} to={to} tools={[go, pytest]} />)
    expect(both).toContain('n/a')
    expect(both).toContain('Stack')
  })

  it('say how many there are when only the first came', () => {
    const many = Array.from({ length: 300 }, (_, i) => e2eTest({ id: `t${i}` }))
    const out = renderToStaticMarkup(<TestRows tests={many} total={50_000} to={to} tools={[go]} />)
    expect(out).toContain('Show 100 more of 49900')
  })

  it('show a quarantined failure without its red, and say what it is', () => {
    const aside = {
      repo: 'o/r',
      suite: 'ex.com/net',
      name: 'TestRetry',
      actor: 'ana',
      at: '2026-11-28T10:00:00Z',
    }
    const out = (expired: boolean) =>
      renderToStaticMarkup(
        <TestRows tests={[{ ...failed, quarantine: { ...aside, expired } }]} to={to} tools={[go]} />,
      )
    expect(out(false)).toContain('Quarantined')
    expect(out(false)).not.toContain('status-icon tone-danger')
    expect(out(true)).toContain('Quarantine ended')
    expect(out(true)).toContain('status-icon tone-danger')
  })

  it('count the tests of a cause that are not listed', () => {
    const cause = {
      id: 'x',
      framework: 'go',
      message: 'boom',
      age: null,
      tests: [failed],
      more: 41,
    }
    const out = renderToStaticMarkup(<CauseRows causes={[cause]} to={to} tools={[go]} />)
    expect(out).toContain('42 tests')
    expect(out).toContain('41 more tests with this error are not listed')
  })
})
