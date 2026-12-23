import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import view from '../../../public/demo/run.json'
import type { PrFocus } from '../../app/route'
import { createStore } from '../../app/store'
import { NO_GRAPH } from '../run/canvas/graph'
import { graphApi } from '../run/canvas/graphApi'
import { PrPipeline } from './PrPipeline'
import { inConflictContext, listedRun, prCommit, prSummary, sha } from './testData'
import type { PrRuns } from './types'

const answer = vi.hoisted(() => ({
  runs: undefined as unknown,
  failed: false,
  view: undefined as unknown,
  narrow: false,
}))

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

vi.mock('../../lib/media', async (original) => ({
  ...(await original<typeof import('../../lib/media')>()),
  useMedia: () => answer.narrow,
}))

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
  over: { at?: PrFocus; failed?: boolean; jobs?: unknown; narrow?: boolean } = {},
): string => {
  answer.runs = runs
  answer.failed = over.failed ?? false
  answer.view = over.jobs
  answer.narrow = over.narrow ?? false
  const store = createStore()
  const { repo, id, attempt } = view.run
  store.dispatch(
    graphApi.util.upsertQueryEntries([
      { endpointName: 'runGraph', arg: { repo, id, attempt, jobs: view.jobs.length }, value: NO_GRAPH },
    ]),
  )
  return renderToStaticMarkup(
    <Provider store={store}>
      <PrPipeline
        pr={pr}
        context={inConflictContext}
        route={{ name: 'pr', repo: pr.repo, number: pr.number, tab: 'timeline', ...over.at }}
        now={now}
      />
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

const failedJob = view.jobs.find((j) => j.name === 'portability-check (windows)')?.id ?? 0

describe('PrPipeline', () => {
  describe('on a branch whose latest commit has no run', () => {
    const out = draw(runs)

    it('says why under that commit and marks it as the latest', () => {
      expect(out).toContain('latest')
      expect(out).toContain('No CI run')
      expect(out).toContain('The branch conflicts with main')
    })
    it('opens on the newest run that did something and lists one run for each workflow', () => {
      expect(out.match(/<li class="fold-row is-picked">/g)).toHaveLength(1)
      expect(out).toMatch(/run=515"[^>]*aria-current="page"/)
      expect(out).toContain('Show 2 other runs')
      expect(out).not.toContain('run=514')
    })
    it('shows the folded runs when the address asks for one of them', () => {
      const folded = draw(runs, { at: { run: 514 } })
      expect(folded).toMatch(/run=514"[^>]*aria-current="page"/)
      expect(folded).not.toContain('Show 2 other runs')
    })
  })

  describe('with the jobs of the selected run', () => {
    it('draws them on the time axis under the name of the run, with the way to its page', () => {
      const out = draw(runs, { jobs: view })
      expect(out).toContain('ci #515')
      expect(out).toContain('Open run')
      expect(out).toContain('id="timeline"')
    })
    it('opens the job of the address beside them, on the same page', () => {
      const out = draw(runs, { jobs: view, at: { run: 515, job: failedJob } })
      expect(out).toContain('has-detail')
      expect(out).toContain('aria-label="Job portability-check (windows)"')
      expect(out).toContain('id="timeline"')
    })
    it('names the run around its jobs, so that a menu on one of them knows which run it is of', () => {
      expect(draw(runs, { jobs: view })).toContain(`data-context-run="/run/${view.run.repo}/${view.run.id}/`)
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
      expect(out).toContain('id="run-canvas"')
    })
    it('names the run that opens before its jobs are there', () => {
      expect(draw(runs)).toMatch(/id="run-canvas-title"[^>]*>ci #515</)
    })
    it('still shows the run of the address when the list of runs cannot be read', () => {
      const out = draw(undefined, { failed: true, at: { run: 515 }, jobs: view })
      expect(out).toContain('error-state')
      expect(out).toContain('ci #1117')
    })
  })

  describe('on a branch with many commits', () => {
    it('lists every one, since the list scrolls, and says how many runs there are', () => {
      const out = draw(many(12))
      expect(out.match(/<li class="fold">/g)).toHaveLength(12)
      expect(out).toContain('60 on 12 commits')
    })
    it('leads to the host for the runs beyond the ones it reads', () => {
      expect(draw(many(3))).toContain('Older runs on GitHub')
    })
  })

  describe('in a narrow window', () => {
    it('lists the runs first, without one of them open', () => {
      const out = draw(runs, { narrow: true, jobs: view })
      expect(out).toContain('id="pr-runs"')
      expect(out).not.toContain('id="timeline"')
      expect(out).not.toContain('is-picked')
    })
    it('puts the pipeline of the run that was picked in the place of the list, with the way back', () => {
      const out = draw(runs, { narrow: true, jobs: view, at: { run: 515 } })
      expect(out).not.toContain('id="pr-runs"')
      expect(out).toContain('id="timeline"')
      expect(out).toMatch(/href="\/pr\/o\/r\/7\?tab=timeline"[^>]*>All runs</)
    })
    it('names that run once, in the link to its page', () => {
      for (const jobs of [view, undefined]) {
        const out = draw(runs, { narrow: true, jobs, at: { run: 515 } })
        expect(out.match(/ci #515/g)).toHaveLength(1)
      }
    })
  })
})
