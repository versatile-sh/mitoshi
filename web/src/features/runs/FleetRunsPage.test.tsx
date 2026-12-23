import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import { count } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { IdleScope } from '../fleet/firstRead'
import type { RunsPage } from '../fleet/runsPage'
import { Rows } from './FleetRunsPage'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.mock('../../lib/externalStore', async (original) => ({
  ...(await original<typeof import('../../lib/externalStore')>()),
  useExternalStore: <T,>(store: { get: () => T }) => store.get(),
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const run = (over: Partial<RunSummary>): RunSummary => ({
  provider: 'github',
  repo: 'o/r',
  id: 1,
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  conclusion: 'success',
  created_at: new Date().toISOString(),
  duration_s: 10,
  jobs_done: 1,
  jobs_total: 1,
  findings: 0,
  ...over,
})

type Props = Parameters<typeof Rows>[0]

const pageWith = (runs: RunSummary[], over: Partial<RunsPage> = {}): RunsPage => ({
  runs,
  total: runs.length,
  found: runs.length,
  in_range: runs.length,
  running: 0,
  failed: 0,
  passed: runs.length,
  repos: 9,
  cut: 0,
  kept: 0,
  newest: runs[0]?.created_at ?? null,
  ...over,
})

const render = (over: Partial<Props>, idle: string[] | null = null): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode: 'server', repos: ['o/r'] }}>
        <IdleScope value={idle}>
          <Rows
            waiting={false}
            page={undefined}
            missing={0}
            beyond={0}
            filtered={false}
            failure={null}
            onMore={() => {}}
            onRetry={() => {}}
            onClear={() => {}}
            {...over}
          />
        </IdleScope>
      </ConfigProvider>
    </Provider>,
  )

const update = (id: number, name: string): RunSummary =>
  run({ id, workflow: 'Dependabot', title: `${name} - Update #${id}` })

const many = (n: number): RunSummary[] => Array.from({ length: n }, (_, i) => run({ id: i + 1 }))

describe('FleetRunsPage rows', () => {
  describe('before the first answer', () => {
    const html = render({ waiting: true, missing: 2 })

    it('shows the skeleton', () => {
      expect(html).toContain('class="skeleton"')
      expect(html).not.toContain('<tr')
    })

    it('says nothing of repositories yet, so no note can push the skeleton down', () => {
      expect(html).not.toContain('could not be read')
    })
  })

  describe('with the runs of every repository', () => {
    it('shows the rows and no word on what is missing', () => {
      const html = render({ page: pageWith([run({ repo: 'o/a' }), run({ repo: 'o/b', id: 2 })]) })
      expect(html).toContain('<tr')
      expect(html).not.toContain('class="skeleton"')
      expect(html).not.toContain('runs-end')
    })

    it('puts the updates of Dependabot in one repository on one line that opens', () => {
      const html = render({ page: pageWith([update(1, 'pip in /.'), update(2, 'npm_and_yarn in /web')]) })
      expect(html).toMatch(/<button[^>]*aria-expanded="false"[^>]*><b>Dependabot<\/b> 2 updates/)
      expect(html).toContain('npm, pip')
      expect(html).not.toContain('npm in /web')
    })
  })

  describe('when some repositories could not be read', () => {
    it('says how many above the runs of the others', () => {
      const html = render({ missing: 1, page: pageWith([run({ repo: 'o/a' })]) })
      expect(html).toContain('The runs of 1 repository could not be read just now.')
      expect(html).toContain('<tr')
    })
  })

  describe('in a repository in which no workflow ever ran', () => {
    it('says so, where a push would change nothing', () => {
      expect(render({ page: pageWith([]) }, ['o/r'])).toContain('GitHub has no run of o/r.')
    })

    it('leads back to the other repositories where the filter shows only that one', () => {
      const html = render({ page: pageWith([]), filtered: true }, ['o/r'])
      expect(html).toContain('GitHub has no run of o/r.')
      expect(html).toContain('Clear the filters')
      expect(html).not.toContain('No run matches the filters')
    })
  })

  describe('with a long list', () => {
    it('draws the first rows at once and keeps the room of the others', () => {
      const html = render({ page: pageWith(many(80)) })
      expect(html.match(/<tr/g)).toHaveLength(31)
      expect(html).toContain('<tbody style="padding-block-end:calc(50 * var(--row))"')
    })

    it('keeps the room of the runs that were not asked for yet, and does not call them left out', () => {
      const html = render({ page: pageWith(many(20), { total: 1400 }), beyond: 980 })
      expect(html).toMatch(
        /<tr class="runs-beyond" aria-hidden="true" style="block-size:calc\(980 \* var\(--row\)\)"/,
      )
      expect(html).not.toContain('runs-end')
    })
  })

  describe('at the end of a list that leaves something out', () => {
    it('says how many runs there are and how to reach them', () => {
      const html = render({ page: pageWith(many(20), { total: 38_211 }) })
      expect(html).toContain(
        `The first 20 of ${count(38_211)} runs are shown. Search or filter to reach the rest.`,
      )
    })

    it('says of how many repositories older runs are missing', () => {
      const html = render({ page: pageWith(many(20), { cut: 212, kept: 30 }) })
      expect(html).toContain('212 repositories ran more in this range than the newest 30 runs')
    })
  })

  describe('without a run to show', () => {
    it('names the range when the last run is older', () => {
      const html = render({ page: pageWith([], { newest: '2026-01-02T00:00:00Z' }) })
      expect(html).toContain('No runs in the last 24 hours')
    })

    it('names the filters when there are runs in the range', () => {
      const html = render({ page: pageWith([], { newest: new Date().toISOString() }) })
      expect(html).toContain('No run matches the filters')
    })

    it('says that there are none when no repository ever ran', () => {
      expect(render({ page: pageWith([]) })).toContain('No runs yet')
    })
  })
})
