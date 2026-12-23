import { afterAll, beforeAll, describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import type { Footprint, JobView, RunView } from '../../model/types'
import { drawn, placeholder, readAhead, serveSamples, stopSamples } from '../../testing/samples'
import { RunArtifacts } from './Artifacts'
import { RunStats } from './RunStats'
import { runTabs } from './tabsAhead'
import { job, view } from './testViews'

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '?demo',
}))

const run = { repo: 'versatile-sh/vtc', id: 50322554217, attempt: 0 }

const one = view([job({ id: 1 })])
const known: RunView = {
  ...one,
  run: { ...one.run, ...run, workflow: 'ci', created_at: '2026-12-20T00:00:00Z' },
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

beforeAll(serveSamples)

afterAll(stopSamples)

describe('a tab of a run', () => {
  it('opens with its answer: artifacts', async () => {
    expect(drawn(<RunArtifacts run={run} />, '')).toMatch(placeholder)
    const store = await readAhead(runTabs(run, known), ['artifacts'])
    expect(drawn(<RunArtifacts run={run} />, '', store)).not.toMatch(placeholder)
  })

  it('opens with its answer: the curve of the earlier runs on the Summary', async () => {
    const curve = 'Wall time of'
    const drawnWith = (store = createStore()) => drawn(<RunStats view={known} />, '', store)
    expect(drawnWith()).not.toContain(curve)
    expect(drawnWith(await readAhead(runTabs(run, known), ['summary']))).toContain(curve)
  })

  it('costs GitHub nothing before somebody is about to open it', () => {
    expect(tabsOf(measured({}))).toEqual(['summary', 'jobs', 'artifacts'])
  })

  it('has the samples of the job that Jobs opens with once that job has ended', () => {
    expect(tabsOf(measured({}))).toContain('jobs')
    expect(tabsOf(measured({ status: 'in_progress', conclusion: '' }))).not.toContain('jobs')
  })

  it('asks for no artifacts of a run that has none on GitHub', () => {
    expect(tabsOf(one)).toContain('artifacts')
    expect(tabsOf({ ...one, run: { ...one.run, provider: 'local' } })).not.toContain('artifacts')
  })
})
