import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { RunSummary } from '../../model/types'
import { causesOf, readFailFilter, rowsOf, type FailFilter } from './fleetCauses'
import { readFailures } from './report'
import { WhyPanel } from './WhyPanel'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { pathname: '/failures', search: '' })

const run = (_: unknown, i: number): RunSummary => ({
  provider: 'github',
  repo: 'o/shop',
  id: i + 1,
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  conclusion: 'failure',
  created_at: '2026-12-18T00:00:00Z',
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
})

const drawn = (all: number, read: number, filter: Partial<FailFilter> = {}): string => {
  const runs = Array.from({ length: all }, run)
  const rows = rowsOf(
    runs,
    readFailures({
      causes: [{ kind: 'build', repo: 'o/shop', title: 'cannot find module' }],
      runs: runs.slice(0, read).map(({ repo, id, attempt }) => ({
        repo,
        id,
        attempt,
        read: true,
        hits: [{ cause: 0, jobs: ['lint'] }],
      })),
    }),
  )
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <WhyPanel
        rows={rows}
        shown={rows}
        causes={causesOf(rows)}
        reading={0}
        filter={{ ...readFailFilter(new URLSearchParams()), ...filter }}
        loading={false}
        room
        finished={all}
        why={{ isLoading: false, isError: false, error: undefined, refetch: vi.fn() }}
        onFilter={vi.fn()}
      />
    </Provider>,
  )
}

const TOP = 'class="fleet-top"'

describe('the line over the failures', () => {
  it('is not there when it would say nothing', () => {
    expect(drawn(3, 3)).not.toContain(TOP)
    expect(drawn(3, 3, { view: 'runs' })).not.toContain(TOP)
  })

  it('says how many runs were read, with their thousands apart, while some were not', () => {
    for (const view of ['causes', 'runs'] as const) {
      const html = drawn(1204, 3, { view })
      expect(html, view).toContain(TOP)
      expect(html, view).toContain('3 of 1,204 failed runs read.')
    }
  })

  it('names the filters that are on', () => {
    expect(drawn(3, 3, { red: true })).toContain('Show every failure')
  })
})
