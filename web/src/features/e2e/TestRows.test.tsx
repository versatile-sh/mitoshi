import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { SpecRow } from './derive'
import { e2eTest, totals } from './testData'
import { CauseRows, SpecRows, TestRows } from './TestRows'
import type { E2ETest, Framework } from './types'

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

const to = (t: { id: string }) => `/${t.id}`

type Drawn = { tools?: readonly Framework[]; tests?: E2ETest[]; narrowed?: boolean; open?: string }

const draw = (specs: SpecRow[], { tools = ['cypress'], tests = [], narrowed = false, open }: Drawn = {}) =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <SpecRows
        specs={specs}
        source={{ cut: false, tests }}
        narrowed={narrowed}
        tools={tools.map((framework) => ({ framework, limited: false }))}
        to={to}
        open={open}
      />
    </Provider>,
  )

const inCart = e2eTest({ id: 'c', framework: 'cypress', spec: 'cart.cy.js', title_path: ['keeps items'] })
const inShop = e2eTest({ id: 's', framework: 'cypress', spec: 'shop.cy.js', title_path: ['finds seeds'] })

describe('the rows of spec files', () => {
  const both = [row({}), row({ path: 'shop.cy.js' })]

  it('open the tests of the first file under it, and leave the list where it is', () => {
    const out = draw(both, { tests: [inCart, inShop] })
    expect(out.match(/aria-expanded="true"/g)).toHaveLength(1)
    expect(out.match(/aria-expanded="false"/g)).toHaveLength(1)
    expect(out).toContain('href="/c"')
    expect(out).not.toContain('href="/s"')
    expect(out).toContain('1.2s')
  })

  it('open every file that is left once a filter leaves few', () => {
    const out = draw(both, { tests: [inCart, inShop], narrowed: true })
    expect(out).not.toContain('aria-expanded="false"')
    expect(out).toContain('href="/s"')
  })

  it('mark the test that is open beside the list', () => {
    const out = draw(both, { tests: [inCart], open: 'c' })
    expect(out).toMatch(/class="e2e-row-test is-open"/)
    expect(out).toContain('aria-current="page"')
  })

  it('say that a file never started and why, with nothing to open and no number', () => {
    const out = draw([row({ totals: totals(), duration_ms: 0, not_run: [{ project: 'electron', reason }] })])
    expect(out).toContain('aria-label="Not run"')
    expect(out).toContain(`Not run: ${reason}`)
    expect(out).not.toContain('<button')
    expect(out).not.toContain('0ms')
    expect(out).not.toContain('no test')
  })

  it('say that the results of a file are from an earlier attempt of the run', () => {
    const out = draw([row({ kept: [{ project: 'electron', from_attempt: 1 }] })])
    expect(out).toContain('>electron · From attempt 1<')
    expect(draw([row({})])).not.toContain('From attempt')
  })

  it('keep the result of a file that only one project never started', () => {
    const out = draw([row({ projects: ['electron', 'chrome'], not_run: [{ project: 'chrome', reason }] })])
    expect(out).toContain('aria-label="Passed"')
    expect(out).toContain('aria-expanded="true"')
  })
})

const pkg = (name: string): SpecRow =>
  row({ framework: 'go', path: `ex.com/vtc/internal/${name}`, projects: [''] })

describe('the rows of packages', () => {
  it('show what differs, without what every package starts with', () => {
    const out = draw([pkg('net'), pkg('plan')], { tools: ['go'] })
    expect(out).toContain('Packages of this run')
    expect(out).toMatch(/ln-name clip">net</)
    expect(out).not.toMatch(/ln-name clip">ex\.com/)
  })

  it('name their tool beside those of another one', () => {
    const out = draw([pkg('net'), row({})], { tools: ['go', 'cypress'] })
    expect(out).toContain('Groups of this run')
    expect(out).toMatch(/>Go<.*>Cypress · electron</s)
  })
})

describe('the rows of tests', () => {
  const go = { framework: 'go', limited: false }
  const pytest = { framework: 'pytest', limited: true }
  const failed = e2eTest({ id: 'g', framework: 'go', project: '', spec: 'ex.com/net', outcome: 'failed' })
  const plain = e2eTest({ id: 'p', framework: 'pytest', project: '', spec: 'tests/a.py', retries: null })
  const list = (tests: E2ETest[], tools = [go]) =>
    renderToStaticMarkup(<TestRows tests={tests} to={to} tools={tools} />)

  it('count the attempts of a test only when it had several', () => {
    expect(list([{ ...failed, retries: 2 }])).toContain('3 attempts')
    expect(list([{ ...failed, retries: 0 }])).not.toContain('attempt')
    expect(list([plain], [pytest])).not.toContain('attempt')
  })

  it('name the tool of each test when a list has several', () => {
    const both = list([failed, plain], [go, pytest])
    expect(both).toContain('Go · net')
    expect(both).toContain('pytest · tests/a.py')
  })

  it('say of a failure that the base branch has no such test, when there is one to compare with', () => {
    const lone = { ...failed, failure: 'unknown' as const }
    const drawn = (base: string) =>
      renderToStaticMarkup(<TestRows tests={[lone]} to={to} tools={[go]} base={base} />)
    expect(drawn('main')).toContain('Not on main')
    expect(drawn('')).not.toMatch(/Not on|No history/)
  })

  it('do not repeat on each row what is true of every test of the list', () => {
    const doubled = [
      { ...failed, duplicate: true },
      { ...plain, duplicate: true },
    ]
    expect(list(doubled, [go, pytest])).not.toContain('2+ machines')
    expect(list([doubled[0]!, plain], [go, pytest])).toContain('2+ machines')
  })

  it('say how many there are when only the first came', () => {
    const many = Array.from({ length: 300 }, (_, i) => e2eTest({ id: `t${i}` }))
    const out = renderToStaticMarkup(<TestRows tests={many} total={50_000} to={to} tools={[go]} />)
    expect(out).toContain('Show 100 more of 49,900')
  })

  it('show a quarantined failure without its red, and say what it is', () => {
    const aside = {
      repo: 'o/r',
      suite: 'ex.com/net',
      name: 'TestRetry',
      actor: 'ana',
      at: '2026-11-28T10:00:00Z',
    }
    const out = (expired: boolean) => list([{ ...failed, quarantine: { ...aside, expired } }])
    expect(out(false)).toContain('Quarantined')
    expect(out(false)).not.toContain('status-icon tone-danger')
    expect(out(true)).toContain('Quarantine ended')
    expect(out(true)).toContain('status-icon tone-danger')
  })
})

describe('the rows of causes', () => {
  const go = { framework: 'go', limited: false }
  const failed = e2eTest({ id: 'g', framework: 'go', project: '', spec: 'ex.com/net', outcome: 'failed' })
  const cause = { id: 'x', framework: 'go', message: 'boom', own: {}, age: null, tests: [failed], more: 0 }
  const list = (over: Partial<typeof cause>) =>
    renderToStaticMarkup(<CauseRows causes={[{ ...cause, ...over }]} to={to} tools={[go]} />)

  it('are one row for a cause with one test: the test, with its error under it', () => {
    const out = list({})
    expect(out.match(/<tr/g)).toHaveLength(2)
    expect(out).toMatch(/e2e-line-error[^>]*>.*boom/s)
    expect(out).not.toContain('1 test<')
  })

  it('name an error once over the tests it broke', () => {
    const out = list({ tests: [failed, { ...failed, id: 'h' }] })
    expect(out.match(/e2e-cause-text/g)).toHaveLength(1)
    expect(out).toContain('2 tests')
    expect(out).not.toContain('e2e-line-error')
  })

  it('show under a test of a shared error only the text that differs', () => {
    const out = list({
      message: 'waited 5 s',
      own: { h: 'waited 7 s' },
      tests: [failed, { ...failed, id: 'h' }],
    })
    expect(out).toMatch(/e2e-cause-text.*waited 5 s/s)
    expect(out.match(/e2e-line-error/g)).toHaveLength(1)
    expect(out).toMatch(/e2e-line-error[^>]*>waited 7 s/)
  })

  it('count the tests that are not listed', () => {
    const out = list({ more: 41 })
    expect(out).toContain('42 tests')
    expect(out).toContain('41 more tests with this error are not listed')
  })
})
