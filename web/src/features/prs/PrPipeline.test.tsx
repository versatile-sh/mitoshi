import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import view from '../../../public/demo/run.json'
import { createStore } from '../../app/store'
import { NO_GRAPH } from '../run/canvas/graph'
import { graphApi } from '../run/canvas/graphApi'
import { PrPipeline } from './PrPipeline'
import { inConflictContext, listedRun, prCommit, prSummary, sha } from './testData'
import type { PrRuns } from './types'

const answer = vi.hoisted(() => ({ runs: undefined as unknown, failed: false, view: undefined as unknown }))

vi.mock('./api', async (original) => ({
  ...(await original<typeof import('./api')>()),
  usePrRunsQuery: () => ({
    currentData: answer.runs,
    isError: answer.failed,
    error: { status: 502, data: { error: 'GitHub did not answer' } },
    refetch: () => undefined,
  }),
}))

vi.mock('../../api/api', async (original) => ({
  ...(await original<typeof import('../../api/api')>()),
  useRunQuery: () => ({ currentData: answer.view, isError: false, refetch: () => undefined }),
}))

vi.mock('../../api/live', () => ({ useLiveRun: () => 'closed' }))

vi.mock('../../app/route', async (original) => ({
  ...(await original<typeof import('../../app/route')>()),
  usePlace: () => '/',
}))

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const pr = prSummary()
const now = Date.parse('2026-12-18T12:00:00Z')

const draw = (
  runs: PrRuns | undefined,
  over: { wanted?: number; failed?: boolean; jobs?: unknown } = {},
): string => {
  answer.runs = runs
  answer.failed = over.failed ?? false
  answer.view = over.jobs === undefined ? undefined : over.jobs
  const store = createStore()
  const { repo, id, attempt } = view.run
  store.dispatch(
    graphApi.util.upsertQueryEntries([
      { endpointName: 'runGraph', arg: { repo, id, attempt, jobs: view.jobs.length }, value: NO_GRAPH },
    ]),
  )
  return renderToStaticMarkup(
    <Provider store={store}>
      <PrPipeline pr={pr} context={inConflictContext} wanted={over.wanted} now={now} />
    </Provider>,
  )
}

const last = prCommit(
  [
    listedRun(515, 'ci', { conclusion: 'failure' }),
    listedRun(514, 'ci', { conclusion: 'cancelled' }),
    listedRun(513, 'lint'),
    listedRun(512, 'bench', { conclusion: 'skipped' }),
    listedRun(511, 'bench', { conclusion: 'cancelled' }),
  ],
  { sha: sha('2090f39'), subject: 'Retry a job that lost its runner' },
)

const runs: PrRuns = {
  branch: pr.branch,
  more: false,
  commits: [
    prCommit([], { sha: pr.head_sha, head: true }),
    last,
    prCommit([listedRun(502, 'ci')], { sha: sha('a15c02e') }),
  ],
}

const many = (n: number): PrRuns => ({
  branch: 'feat/x',
  more: true,
  commits: Array.from({ length: n }, (_, i) => ({
    ...last,
    sha: String(i).padStart(40, 'a'),
    head: i === 0,
  })),
})

describe('PrPipeline', () => {
  describe('on a branch whose latest commit has no run', () => {
    const out = draw(runs)

    it('says why under that commit and marks it as the latest', () => {
      expect(out).toContain('latest')
      expect(out).toContain('No CI run on this commit')
      expect(out).toContain('The branch conflicts with main')
    })
    it('opens on the newest run that did something and lists one run for each workflow', () => {
      expect(out).toMatch(/run=515" class="[^"]*is-selected"/)
      expect(out.match(/aria-current="true"/g)).toHaveLength(1)
      expect(out).toContain('Show 2 other runs')
      expect(out).not.toContain('run=514')
    })
    it('shows the folded runs when the address asks for one of them', () => {
      const folded = draw(runs, { wanted: 514 })
      expect(folded).toMatch(/run=514" class="[^"]*is-selected"/)
      expect(folded).not.toContain('Show 2 other runs')
    })
  })

  describe('with the jobs of the selected run', () => {
    it('draws them on the time axis under the name of the run, with the way to its page', () => {
      const out = draw(runs, { jobs: view })
      expect(out).toContain('ci #1117')
      expect(out).toContain('Open run')
      expect(out).toContain('portability-check (windows)')
    })
    it('does not promise jobs to a run that ended without one', () => {
      const ended = { ...view, jobs: [], run: { ...view.run, status: 'completed', conclusion: 'cancelled' } }
      const out = draw(runs, { jobs: ended })
      expect(out).toContain('This run ended before a job started.')
      expect(out).not.toContain('No jobs yet')
    })
  })

  describe('on a branch without a run', () => {
    it('says why in one panel and leads to the host', () => {
      const out = draw({
        branch: 'feat/x',
        more: false,
        commits: [prCommit([], { head: true })],
      })
      expect(out).toContain('No CI run on this branch')
      expect(out).toContain('The branch conflicts with main')
      expect(out).toContain('https://github.com/o/r/actions?query=')
      expect(out).not.toContain('id="timeline"')
    })
  })

  describe('while the branch is read', () => {
    it('holds the place of both panels', () => {
      const out = draw(undefined)
      expect(out).toContain('id="pr-runs"')
      expect(out).toContain('id="timeline"')
    })
    it('still shows the run of the address when the list of runs cannot be read', () => {
      const out = draw(undefined, { failed: true, wanted: 515, jobs: view })
      expect(out).toContain('error-state')
      expect(out).toContain('ci #1117')
    })
  })

  describe('with more commits than fit', () => {
    it('folds the older ones', () => {
      const out = draw(many(12))
      expect(out.match(/class="pr-commit"/g)).toHaveLength(8)
      expect(out).toContain('Show 4 older commits')
    })
    it('never folds a single one', () => {
      expect(draw(many(9)).match(/class="pr-commit"/g)).toHaveLength(9)
    })
    it('leads to the host for the runs beyond the ones it reads', () => {
      expect(draw(many(3))).toContain('Older runs on GitHub')
    })
  })
})
