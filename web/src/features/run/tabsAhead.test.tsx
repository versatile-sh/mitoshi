import type { ReactNode } from 'react'
import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import { createStore, type AppStore } from '../../app/store'
import type { Footprint, JobView, RunView } from '../../model/types'
import { drawn, freeOf, placeholder, readAhead, serveSamples, stopSamples } from '../../testing/samples'
import { RunTests } from '../e2e/RunTests'
import { RunArtifacts } from './Artifacts'
import { useRunFacts } from './canvas/useRunFacts'
import { runTabs } from './tabsAhead'
import { job, view } from './testViews'
import { RunWorkflow } from './WorkflowFile'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '?demo',
}))

const run = { repo: 'versatile-sh/vtc', id: 50322554217, attempt: 0 }

const one = view([job({ id: 1 })])
const known: RunView = {
  ...one,
  run: {
    ...one.run,
    ...run,
    workflow: 'ci',
    workflow_path: '.github/workflows/ci.yml',
    created_at: '2026-12-20T00:00:00Z',
  },
}

const footprint: Footprint = {
  samples: 9,
  cpu_avg: 40,
  cpu_p95: 90,
  mem_peak: 1000,
  mem_peak_pct: 50,
  iowait_avg: 1,
  psi_cpu_max: 0,
  psi_mem_max: 0,
  psi_io_max: 0,
}

const measured = (over: Partial<JobView>): RunView => ({
  ...view([job({ id: 1, footprint, ...over })]),
  has_samples: true,
})

const tabsOf = (of: RunView) => runTabs(run, of)(createStore().getState()).map((a) => a.tab)

const samplesOf = (of: RunView) =>
  runTabs(run, of)(createStore().getState()).filter((a) => a.id.startsWith('samples '))

const Pipeline = () => (useRunFacts(known).ready ? 'drawn' : <span className="skeleton" />)

const tabs: Record<string, ReactNode> = {
  pipeline: <Pipeline />,
  tests: <RunTests run={run} state={known.run} route={{ name: 'run', ...run, tab: 'tests' }} jobs={[]} />,
  workflow: <RunWorkflow run={run} />,
  artifacts: <RunArtifacts run={run} />,
}

let store: AppStore

beforeAll(async () => {
  serveSamples()
  store = await readAhead(runTabs(run, known))
}, 30_000)

afterAll(stopSamples)

describe('a tab of a run', () => {
  for (const [tab, part] of Object.entries(tabs))
    it(`opens with its answer: ${tab}`, () => {
      expect(drawn(part, '')).toMatch(placeholder)
      expect(drawn(part, '', store)).not.toMatch(placeholder)
    })

  it('is never asked for without a look at what the server has at hand', () => {
    expect(freeOf(runTabs(run, measured({})), store)).toEqual([])
  })

  it('waits for the click when it asks GitHub once for each job, or downloads', () => {
    const costly = runTabs(run, known)(store.getState()).filter((a) => a.costly)
    expect(costly.map((a) => a.id.split(' ')[0])).toEqual([
      'runCache',
      'e2eReport',
      'runInterface',
      'runAnnotations',
    ])
  })

  it('has the samples of the job that Jobs opens with once that job has ended', () => {
    expect(samplesOf(measured({}))).toHaveLength(1)
    expect(samplesOf(measured({ status: 'in_progress', conclusion: '' }))).toEqual([])
  })

  it('asks for no artifacts of a run that has none on GitHub', () => {
    expect(tabsOf(one)).toContain('artifacts')
    expect(tabsOf({ ...one, run: { ...one.run, provider: 'local' } })).not.toContain('artifacts')
  })
})
