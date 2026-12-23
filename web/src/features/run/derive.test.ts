import { describe, expect, it } from 'vite-plus/test'
import type { Footprint } from '../../model/types'
import {
  didRun,
  drift,
  groupLook,
  hasWorkflowFile,
  jobOf,
  jobs,
  keptJobs,
  lanes,
  overallPct,
  pickJob,
  queueOf,
  resources,
  shareOfRun,
  longestQueue,
  totalQueue,
  wallOf,
} from './derive'
import { job, view } from './testViews'

const footprint = (over: Partial<Footprint>): Footprint => ({
  samples: 10,
  cpu_avg: 20,
  cpu_p95: 60,
  mem_peak: 1000,
  mem_peak_pct: 30,
  iowait_avg: 1,
  psi_cpu_max: 2,
  psi_mem_max: 1,
  psi_io_max: 3,
  ...over,
})

describe('the jobs of an attempt that ran only some of them', () => {
  const ran = job({ id: 2, name: 'test', conclusion: 'success', started_at: '2026-12-22T02:12:53Z' })
  const old = job({ id: 1, name: 'build', started_at: '2026-12-22T02:08:59Z', kept: true })
  const second = view([old, ran], 'completed')

  it('are those it ran itself', () => {
    expect(jobs(second)).toEqual([ran])
    expect(keptJobs(second)).toEqual([old])
    expect([old, ran].map(didRun)).toEqual([false, true])
  })

  it('are the list as it came when every job ran', () => {
    const first = view([ran], 'completed')
    expect(jobs(first)).toBe(first.jobs)
    expect(jobs({ ...first, jobs: null })).toEqual([])
  })

  it('are what opens beside the list, except when another job is asked for', () => {
    expect(pickJob(second, null)?.id).toBe(2)
    expect(pickJob(second, 1)?.id).toBe(1)
    expect(jobOf(second, 9)).toBeUndefined()
  })
})

describe('hasWorkflowFile', () => {
  it('knows the runs without a file: those of this machine and those that GitHub starts by itself', () => {
    const path = '.github/workflows/ci.yml'
    expect(hasWorkflowFile({ provider: 'github', workflow_path: path })).toBe(true)
    expect(hasWorkflowFile({ provider: 'local', workflow_path: path })).toBe(false)
    expect(hasWorkflowFile({ provider: 'github', workflow_path: 'dynamic/dependabot/updates' })).toBe(false)
    expect(hasWorkflowFile({ provider: 'github' })).toBe(false)
  })
})

describe('lanes', () => {
  it('groups shards and keeps single jobs apart', () => {
    const v = view([
      job({ id: 1, name: 'lint' }),
      job({ id: 3, group: 'race', index: 1 }),
      job({ id: 2, group: 'race', index: 0 }),
    ])
    const ls = lanes(v)
    expect(ls.map((l) => l.label)).toEqual(['lint', 'race'])
    expect(ls[1]?.jobs.map((j) => j.id)).toEqual([2, 3])
    expect(ls[1]?.balanced).toBe(false)
  })
})

describe('overallPct', () => {
  it('averages job progress and caps a running run below 100', () => {
    const v = view([
      job({}),
      job({ id: 2, status: 'in_progress', progress: { level: 'estimated', pct: 50, basis: '', eta_s: 5 } }),
    ])
    expect(overallPct(v)).toBe(75)
  })
})

describe('drift', () => {
  it('is capped so a stale snapshot does not run away', () => {
    expect(drift(view([]), Date.parse('2026-12-18T01:00:00Z'))).toBe(60)
    expect(drift(view([], 'completed'), Date.parse('2026-12-18T01:00:00Z'))).toBe(0)
  })
})

const waited = (jobsList: Parameters<typeof view>[0], queue_s: number) => {
  const v = view(jobsList)
  return { ...v, analysis: { ...v.analysis, totals: { ...v.analysis.totals, queue_s } } }
}

describe('totalQueue', () => {
  it('goes on for the jobs that still wait, so it is never less than the longest wait', () => {
    const v = waited(
      [job({ queue_s: 5, started_at: 'x' }), job({ id: 2, status: 'queued', queue_s: 300 })],
      305,
    )
    expect(totalQueue(v, 60)).toBe(365)
    expect(longestQueue(v, 60)).toBe(360)
  })

  it('rests when every job has a runner', () => {
    expect(totalQueue(waited([job({ queue_s: 5, started_at: 'x' })], 5), 60)).toBe(5)
  })
})

describe('queueOf', () => {
  it('is zero for a skipped job and grows for a job still waiting', () => {
    expect(queueOf(job({ conclusion: 'skipped', queue_s: 3 }), 5)).toBe(0)
    expect(queueOf(job({ status: 'queued', queue_s: 10 }), 5)).toBe(15)
    expect(queueOf(job({ started_at: '2026-12-18T00:00:09Z', queue_s: 9 }), 5)).toBe(9)
  })
})

describe('wallOf', () => {
  it('uses the analysis total once the run is done and elapsed plus drift while it runs', () => {
    const done = view([], 'completed')
    done.analysis.totals.wall_s = 207
    expect(wallOf(done, 0)).toBe(207)
    const live = view([])
    live.elapsed_s = 100
    expect(wallOf(live, 7)).toBe(107)
  })
})

describe('shareOfRun', () => {
  it('is the job time over the duration of the run, and zero for a job that never ran', () => {
    const ran = job({ started_at: '2026-12-18T00:00:00Z', duration_s: 4 })
    expect(shareOfRun(ran, 200, 0)).toBeCloseTo(2)
    expect(shareOfRun(job({ conclusion: 'skipped', started_at: '2026-12-18T00:00:00Z' }), 200, 0)).toBe(0)
  })
})

describe('groupLook', () => {
  it('lets a failure win over running, and success only when all passed', () => {
    expect(groupLook([job({ conclusion: 'success' }), job({ conclusion: 'failure' })]).conclusion).toBe(
      'failure',
    )
    expect(groupLook([job({ status: 'in_progress' }), job({ conclusion: 'success' })]).status).toBe(
      'in_progress',
    )
    expect(groupLook([job({ conclusion: 'success' }), job({ conclusion: 'success' })]).conclusion).toBe(
      'success',
    )
  })
})

describe('resources', () => {
  it('is null without samples', () => {
    expect(resources(view([job({})]))).toBeNull()
  })
  it('weights the averages by samples and keeps the worst peaks', () => {
    const v = view([
      job({
        id: 1,
        footprint: footprint({ samples: 10, cpu_avg: 10, cpu_p95: 50, mem_peak: 1000, mem_peak_pct: 20 }),
      }),
      job({
        id: 2,
        footprint: footprint({
          samples: 30,
          cpu_avg: 50,
          cpu_p95: 95,
          mem_peak: 4000,
          mem_peak_pct: 70,
          psi_io_max: 25,
        }),
      }),
    ])
    const r = resources(v)
    expect(r?.samples).toBe(40)
    expect(r?.cpuAvg).toBe(40)
    expect(r?.cpuP95).toBe(95)
    expect(r?.memPeak).toBe(4000)
    expect(r?.memPeakPct).toBe(70)
    expect(r?.psi).toBe(25)
    expect(r?.psiOf).toBe('io')
  })
})

describe('pickJob', () => {
  it('prefers the requested job, then running, failed and critical ones', () => {
    const v = view([
      job({ id: 1 }),
      job({ id: 2, critical: true }),
      job({ id: 3, conclusion: 'failure' }),
      job({ id: 4, status: 'in_progress' }),
    ])
    expect(pickJob(v, 2)?.id).toBe(2)
    expect(pickJob(v, null)?.id).toBe(4)
    expect(pickJob(view([job({ id: 1 }), job({ id: 3, conclusion: 'failure' })]), null)?.id).toBe(3)
  })
})
