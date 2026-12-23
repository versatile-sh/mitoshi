import type { ComponentProps } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { compareBase, comparedTest, delta, runComparison, toolComparison } from './compareData'
import type { RunComparison, ToolComparison } from './compareTypes'
import { CompareView } from './CompareView'
import { e2eRun, e2eTest, totals } from './testData'

vi.stubGlobal('location', { pathname: '/', search: '' })

type Props = ComponentProps<typeof CompareView>

const report = e2eRun({
  tests: [
    e2eTest({ id: 'a', outcome: 'failed', failure: 'new', tags: ['smoke'] }),
    e2eTest({ id: 'c', title_path: ['Cart', 'opens'] }),
  ],
})

const draw = (c: RunComparison | undefined, over: Partial<Props> = {}, answer: object = {}): string =>
  renderToStaticMarkup(
    <CompareView
      report={report}
      answer={{
        currentData: c,
        isError: false,
        error: undefined,
        reading: false,
        refetch: vi.fn(),
        ...answer,
      }}
      focus={{}}
      to={(id) => `/test/${id}`}
      none={<p>none matches</p>}
      {...over}
    />,
  )
    .replaceAll('&quot;', '"')
    .replaceAll('&#x27;', "'")

const broken = comparedTest({
  id: 'a',
  outcome: 'failed',
  failure: 'new',
  error: 'Error: got <b>2</b>',
})
const fixed = comparedTest({ id: 'c', title_path: ['Cart', 'opens'], base_outcome: 'failed' })
const gone = comparedTest({ id: 'z', title_path: ['Cart', 'old name'], outcome: null, duration_ms: null })

const changed = (over: Partial<ToolComparison> = {}): ToolComparison =>
  toolComparison({
    failed: { new: delta([broken]), known: delta(), unknown: delta(), fixed: delta([fixed]) },
    removed: delta([gone]),
    ...over,
  })

const lone = comparedTest({ id: 'n', title_path: ['Cart', 'pays'], outcome: 'failed', failure: 'unknown' })

const many = (name: string) =>
  Array.from({ length: 60 }, (_, i) => comparedTest({ id: `${name}${i}`, title_path: [`${name} ${i}.`] }))

const order = (html: string, ...texts: string[]): number[] => texts.map((t) => html.indexOf(t))

describe('the comparison of a run', () => {
  it('lists what broke first, with its error, and opens each test in this run', () => {
    const html = draw(runComparison([changed()]))
    const at = order(html, 'New failures', 'adds an item', 'Fixed', 'opens', 'Removed', 'old name')
    expect(at).not.toContain(-1)
    expect(at).toEqual(at.toSorted((a, b) => a - b))
    expect(html).toContain('href="/test/a"')
    expect(html).toContain('got &lt;b&gt;2&lt;/b&gt;')
  })

  it('opens a test that is gone in the base run, where it still is', () => {
    const html = draw(runComparison([changed()]))
    expect(html).toContain('/run/o/r/70/1?tab=tests&amp;tool=playwright&amp;test=z')
    expect(html).not.toContain('/test/z')
  })

  it('names the base run and what it had', () => {
    const c = toolComparison({
      base: compareBase({ totals: totals({ tests: 9, failed: 1, flaky: null }), duration_ms: null }),
      totals: totals({ tests: 12, failed: 2, flaky: null }),
    })
    const html = draw(runComparison([c])).replaceAll(/<[^>]*>/g, '')
    expect(html).toContain('main #41')
    expect(html).toContain('Tests9 → 12')
    expect(html).toContain('Failed1 → 2')
    expect(html).toContain('Flakynot available')
    expect(html).toContain('Durationnot available → 34s')
  })

  it('marks a failed test that the base does not have, once, and never without a base', () => {
    const tag = '>Not on main<'
    expect(draw(runComparison([toolComparison({ changed: delta([lone]) })]))).toContain(tag)
    expect(draw(runComparison([toolComparison({ added: delta([lone]) })]))).not.toContain(tag)
    const alone = toolComparison({ base: null, no_base: 'no_run', changed: delta([lone]) })
    expect(draw(runComparison([alone]))).not.toContain(tag)
  })

  it('says that nothing differs only when there is a base', () => {
    expect(draw(runComparison())).toContain('No difference')
    const alone = toolComparison({ base: null, no_base: 'no_run' })
    const html = draw(runComparison([alone]))
    expect(html).toContain('Nothing to compare with. main has no earlier run of this workflow.')
    expect(html).not.toContain('No difference')
  })

  it('says why the errors are not there to a reader who may not see them', () => {
    const c = runComparison([changed({ totals: totals({ failed: 1 }) })], { can_read_detail: false })
    expect(draw(c)).toContain('The text of errors needs the export permission.')
    expect(draw({ ...c, can_read_detail: true })).not.toContain('export permission')
  })

  it('counts the rows that pass the filters and drops the lists without one', () => {
    const html = draw(runComparison([changed()]), { focus: { tag: ['smoke'] } })
    expect(html).toContain('1 of 1')
    expect(html).not.toContain('Fixed')
    expect(draw(runComparison([changed()]), { focus: { q: 'zzz' } })).toContain('none matches')
  })

  it('never says that no test matches while a list is longer than its rows', () => {
    const long = changed({
      failed: { new: delta([broken], { count: 240 }), known: null, unknown: null, fixed: null },
    })
    expect(draw(runComparison([long]))).toContain('Only the first 1 of 240 can be listed.')
    const filtered = draw(runComparison([long]), { focus: { q: 'zzz' } })
    expect(filtered).toContain('The filters look at the first 1 of 240.')
    expect(filtered).not.toContain('none matches')
  })

  it('shows a long list a step at a time, and starts with the other long lists folded', () => {
    const html = draw(
      runComparison([
        changed({
          failed: {
            new: delta(many('broke')),
            known: delta(many('knew').slice(0, 10)),
            unknown: delta(),
            fixed: delta(many('mended').slice(0, 11)),
          },
        }),
      ]),
    )
    expect(html).toContain('broke 24.')
    expect(html).not.toContain('broke 25.')
    expect(html).toContain('Show 25 more of 35')
    expect(html).not.toContain('can be listed')
    expect(html).toContain('knew 9.')
    expect(html).not.toContain('mended')
  })

  it('waits while the reports are read, and tells a failure from a wait', () => {
    const waiting = draw(undefined, {}, { reading: true, isError: true, error: { status: 503 } })
    expect(waiting).toContain('of the runs before it')
    expect(waiting).toContain('aria-busy="true"')
    const failed = draw(undefined, {}, { isError: true, error: { status: 500, data: {} } })
    expect(failed).not.toContain('aria-busy')
    expect(failed).toContain('Retry')
  })
})
