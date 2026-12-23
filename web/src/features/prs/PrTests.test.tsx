import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { comparedTest, delta, pullTests, runComparison, toolComparison } from '../e2e/compareData'
import type { PullTests, ToolComparison } from '../e2e/compareTypes'
import { totals } from '../e2e/testData'
import { PrTests, type PrTestsProps } from './PrTests'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const NOW = Date.parse('2026-12-20T12:00:00Z')

const draw = (pull: PullTests | undefined, over: Partial<PrTestsProps['answer']> = {}): string =>
  renderToStaticMarkup(
    <PrTests
      answer={{
        currentData: pull,
        isError: false,
        error: undefined,
        reading: false,
        refetch: vi.fn(),
        ...over,
      }}
      now={NOW}
    />,
  )
    .replaceAll('&quot;', '"')
    .replaceAll('&#x27;', "'")

const words = (html: string): string => html.replaceAll(/<[^>]*>/g, ' ').replaceAll(/\s+/g, ' ')

const failure = (id: string, mark: 'new' | 'known' | 'unknown') =>
  comparedTest({
    id,
    title_path: ['Cart', `${mark} ${id}`],
    outcome: 'failed',
    failure: mark,
    error: `Error: ${id} <b>broke</b>`,
  })

const changed = (over: Partial<ToolComparison> = {}): ToolComparison =>
  toolComparison({
    totals: totals({ tests: 9, passed: 6, failed: 3 }),
    failed: {
      new: delta([failure('a', 'new')]),
      known: delta([failure('b', 'known')]),
      unknown: delta([failure('c', 'unknown')]),
      fixed: delta([comparedTest({ id: 'd', title_path: ['Cart', 'fixed d'], base_outcome: 'failed' })]),
    },
    flaky: {
      new: delta([comparedTest({ id: 'e', title_path: ['Cart', 'flaky e'], outcome: 'flaky' })]),
      known: delta(),
      unknown: delta(),
      gone: delta([comparedTest({ id: 'f', title_path: ['Cart', 'calm f'], base_outcome: 'flaky' })]),
    },
    ...over,
  })

const one = (tool: ToolComparison, over = {}): PullTests => pullTests([runComparison([tool], over)])

const lacking = (framework: string): ToolComparison => toolComparison({ framework, gaps: ['failed'] })

const stateOf = (tool: Partial<ToolComparison>, running: boolean) =>
  /status-icon [^"]*" role="img" aria-label="([^"]*)"/.exec(draw(one(toolComparison(tool), { running })))?.[1]

const incomplete = (known: boolean): Partial<ToolComparison> => ({
  failed: {
    new: delta([failure('a', 'new')], { partial: true }),
    known: delta([failure('b', 'known')], { partial: known }),
    unknown: null,
    fixed: null,
  },
  flaky: { new: null, known: null, unknown: null, gone: delta([comparedTest()], { partial: known }) },
  added: delta([comparedTest(), comparedTest()], { partial: true }),
})

describe('the tests of a pull request', () => {
  it('wait while nobody knows whether there are any', () => {
    for (const out of [
      draw(undefined),
      draw(pullTests([], { looking: 3, not_read: 4 })),
      draw(undefined, { isError: true, reading: true, error: { status: 503 } }),
    ]) {
      expect(out).toContain('aria-busy="true"')
      expect(out).not.toContain('No test report')
    }
  })

  it('say how to send a report when the commit has none', () => {
    const out = words(draw(pullTests()))
    expect(out).toContain('No test report on this commit')
    expect(out).not.toContain('could not be looked into')
    expect(words(draw(pullTests([], { not_read: 2 })))).toContain('2 runs of it could not be looked into.')
  })

  it('say of a failure that the base has no such test, and nothing when there is no base', () => {
    const lone = changed({
      failed: { new: null, known: null, unknown: delta([failure('c', 'unknown')]), fixed: null },
      flaky: { new: null, known: null, unknown: null, gone: null },
    })
    expect(words(draw(one(lone)))).toContain('Not on main')
    const without = words(draw(one({ ...lone, base: null, no_base: 'no_run' })))
    expect(without).toContain('unknown c')
    expect(without).not.toMatch(/Not on|No history/)
  })

  it('come with what broke first, then what the base does not have, is newly flaky, was broken or is fixed', () => {
    const html = draw(one(changed()))
    const at = ['new a', 'unknown c', 'flaky e', 'known b', 'fixed d'].map((name) => html.indexOf(name))
    expect(at).not.toContain(-1)
    expect(at).toEqual(at.toSorted((a, b) => a - b))
    expect(html.match(/<li class="pr-test"/g)).toHaveLength(5)
    expect(words(html)).toContain('6 of 9 passed · 34s')
    expect(html).not.toContain('calm f')
    expect(words(html)).toContain('1 no longer flaky.')
  })

  it('open each test in the run it belongs to, and the base in its own', () => {
    const html = draw(one(changed()))
    expect(html).toContain('href="/run/o/r/71/1?tab=tests&amp;tool=playwright&amp;view=compare&amp;test=a"')
    expect(html).toContain('href="/run/o/r/70/1?tab=tests&amp;tool=playwright"')
    expect(words(html)).toContain('Compared with main #41')
  })

  it('show an error as text, and say why when it is held back', () => {
    expect(draw(one(changed()))).toContain('a &lt;b&gt;broke&lt;/b&gt;')
    const closed = draw(one(changed(), { can_read_detail: false }))
    expect(closed).toContain('The text of errors needs the export permission.')
  })

  it('say first what a test expected and what came instead, then what failed', () => {
    const error =
      'Error: expect(locator).toHaveText(expected) failed\n\nLocator:  getByRole(\'heading\')\nExpected: "Order confirmed"\nReceived: "Card declined"'
    const html = draw(
      one(changed({ failed: { ...changed().failed, new: delta([{ ...failure('a', 'new'), error }]) } })),
    )
    expect(html).toContain(
      '>Expected "Order confirmed", received "Card declined" · expect(locator).toHaveText(expected) failed · Locator:  getByRole(\'heading\')<',
    )
  })

  it('list six tests, fold the rest, and count the ones that did not come', () => {
    const many = Array.from({ length: 9 }, (_, i) => failure(`n${i}`, 'new'))
    const long = changed({
      failed: { new: delta(many, { count: 30 }), known: null, unknown: null, fixed: null },
      flaky: { new: null, known: null, unknown: null, gone: null },
    })
    const html = draw(one(long))
    expect(html.match(/<li class="pr-test"/g)).toHaveLength(6)
    expect(html).toContain('3 more tests')
    expect(html).toContain('30 new failures')
    expect(html).toContain('21 more tests are not listed.')
  })

  it('count the tests past fifty as not listed, for the comparison of the run has them', () => {
    const many = Array.from({ length: 60 }, (_, i) => failure(`n${i}`, 'new'))
    const html = draw(
      one(
        changed({
          failed: { new: delta(many), known: null, unknown: null, fixed: null },
          flaky: { new: null, known: null, unknown: null, gone: null },
        }),
      ),
    )
    expect(html).toContain('44 more tests')
    expect(words(html)).toContain('10 more tests are not listed. Open the comparison')
  })

  it('say once what several tools of a run lack, and name the others', () => {
    const pull = pullTests([
      runComparison([toolComparison(), lacking('go'), lacking('pytest'), lacking('vitest')]),
    ])
    const out = words(draw(pull))
    expect(out.split('This run may lack tests')).toHaveLength(2)
    expect(out).toContain('The same goes for pytest and Vitest.')
  })

  it('say why there is nothing to compare with', () => {
    const alone = changed({ base: null, no_base: 'no_run' })
    const text = words(draw(one(alone)))
    expect(text).toContain('Nothing to compare with. main has no earlier run of this workflow.')
    expect(text).not.toContain('Compared with')
  })

  it('claim no difference only when both reports are whole', () => {
    expect(words(draw(one(toolComparison())))).toContain('No difference from main #41')
    const partly = draw(one(toolComparison({ gaps: ['missing_shard'] })))
    expect(words(partly)).toContain('Compared with main #41')
    expect(partly).toContain('aria-label="Results are missing"')
    expect(partly).not.toContain('No difference')
  })

  it('never count the tests of a tool that left no report as zero', () => {
    const lost = toolComparison({
      framework: 'cypress',
      gaps: ['no_report'],
      totals: totals({ tests: 0 }),
      duration_ms: null,
      failed: { new: null, known: null, unknown: null, fixed: null },
      flaky: { new: null, known: null, unknown: null, gone: null },
      added: null,
      removed: null,
      changed: null,
    })
    const text = words(draw(one(lost)))
    expect(text).toContain(
      'Cypress left no report in this run, and a job failed. main #41 has 5 tests of it.',
    )
    expect(text).not.toContain('0 of 0')
    expect(text).not.toContain('Compared with')
    expect(text).not.toContain('Open the comparison')
  })

  it('call a run failed as soon as one test failed, and going before it is called incomplete', () => {
    const gaps = ['still_running' as const]
    expect(stateOf({ gaps, totals: totals({ failed: 1 }) }, true)).toBe('Tests failed')
    expect(stateOf({ gaps }, true)).toBe('Still going')
    expect(stateOf({ gaps: ['missing_shard'] }, false)).toBe('Results are missing')
    expect(stateOf({}, false)).toBe('No test failed')
  })

  it('show a quarantined failure and stay green for it, and go red for any other one', () => {
    const aside = comparedTest({ id: 'q', title_path: ['Cart', 'aside q'], outcome: 'failed' })
    const failed = (count: number): Partial<ToolComparison> => ({
      totals: totals({ failed: count }),
      failed: { new: null, known: null, unknown: null, fixed: null, quarantined: delta([aside]) },
    })
    expect(stateOf(failed(1), false)).toBe('Only quarantined tests failed')
    expect(stateOf(failed(2), false)).toBe('Tests failed')
    const html = draw(one(toolComparison(failed(1))))
    expect(html).toContain('aside q')
    expect(words(html)).toContain('1 quarantined')
  })

  it('say once that all the counts may be higher, or beside each one that may', () => {
    const all = words(draw(one(changed(incomplete(true)))))
    expect(all).toContain('at least 1 new failure 1 known failure')
    expect(all).toContain('At least 1 no longer flaky, 2 added.')
    const some = words(draw(one(changed(incomplete(false)))))
    expect(some).toContain('at least 1 new failure 1 known failure')
    expect(some).toContain('1 no longer flaky, at least 2 added.')
  })

  it('tell a run that is still going from one that failed without a report', () => {
    const going = draw(pullTests([runComparison([], { running: true })]))
    expect(words(going)).toContain('This run is still going and has no test report yet.')
    expect(going).toContain('aria-label="Still going"')
    const failed = draw(pullTests([runComparison([])]))
    expect(words(failed)).toContain('This run failed and left no test report.')
    expect(failed).toContain('aria-label="Results are missing"')
    expect(failed).not.toContain('Copy for AI')
  })

  it('say what is still being read and what nobody looked at', () => {
    const waiting = draw(pullTests([], { reading: 1 }))
    expect(waiting).toContain('Reading the test reports of 1 run')
    expect(waiting).toContain('aria-busy="true"')
    const partly = draw({ ...one(changed()), reading: 2, not_read: 1 })
    expect(partly).toContain('Reading the test reports of 2 runs')
    expect(partly).not.toContain('aria-busy')
    expect(words(partly)).toContain('1 more run of this commit was not checked for tests.')
  })

  it('offer another try when the request failed', () => {
    expect(draw(undefined, { isError: true, error: { status: 500, data: {} } })).toContain('Retry')
  })
})
