import { describe, expect, it } from 'vite-plus/test'
import type { Footprint, JobView, StepView } from '../../model/types'
import {
  PROC_CAP,
  PROFILE_BAR,
  PROFILE_FOOT,
  PROFILE_HEAD,
  PROFILE_PAD,
  PROFILE_ROW,
  TASK_CAP,
  jobMetrics,
  profileHeight,
  profileOf,
  stepMetrics,
  tabOf,
} from './profile'
import type { GraphNode } from './types'

const footprint = (over: Partial<Footprint>): Footprint => ({
  samples: 4,
  cpu_avg: 40,
  cpu_p95: 55,
  mem_peak: 2_000,
  mem_peak_pct: 60,
  iowait_avg: 1,
  psi_cpu_max: 0,
  psi_mem_max: 0,
  psi_io_max: 0,
  ...over,
})

const step = (extra: Record<string, unknown>, over: Partial<StepView> = {}): StepView =>
  Object.assign(
    {
      number: 1,
      name: 'Run tests',
      status: 'completed' as const,
      duration_s: 10,
      pct_of_job: 50,
      kind: 'test' as const,
    },
    over,
    extra,
  )

const node: GraphNode = {
  id: 'j',
  label: 'j',
  job_ids: [1],
  status: 'completed',
  pct: 100,
  duration_s: 10,
  queue_s: 0,
  cpu_avg: 12,
  mem_peak_pct: 34,
  findings: 0,
  lane: 'verify',
}

const job = (steps: StepView[], fp?: Footprint): JobView =>
  Object.assign(
    {
      id: 1,
      name: 'j',
      status: 'completed' as const,
      created_at: '2026-12-18T00:00:00Z',
      queue_s: 0,
      duration_s: 20,
      offset_s: 0,
      critical: false,
      billed_min: 1,
      step_views: steps,
    },
    fp ? { footprint: fp } : {},
  )

describe('profileOf', () => {
  it('reads processes and tasks and sorts each by weight', () => {
    const p = profileOf(
      step({
        profile: {
          procs: [
            { name: 'go', cmd_short: 'go test', cpu_s: 2, cpu_share_pct: 20 },
            { name: 'compile', cmd_short: 'go tool compile', cpu_s: 8, cpu_share_pct: 80, rss_peak: 5 },
          ],
          tasks: [
            { name: 'a', kind: 'package', duration_s: 1, status: 'success' },
            { name: 'b', kind: 'test', duration_s: 4, status: 'success' },
          ],
        },
      }),
    )
    expect(p?.procs.map((x) => x.name)).toEqual(['compile', 'go'])
    expect(p?.procs[1]?.rss_peak).toBe(0)
    expect(p?.tasks.map((x) => x.name)).toEqual(['b', 'a'])
  })

  it('drops malformed rows and an empty profile', () => {
    expect(profileOf(step({}))).toBeNull()
    expect(profileOf(step({ profile: 'nope' }))).toBeNull()
    expect(
      profileOf(
        step({
          profile: {
            procs: [{ name: '', cpu_s: 1 }, { name: 'x' }, 4],
            tasks: [{ name: 't', kind: 'banana', duration_s: 1 }],
          },
        }),
      ),
    ).toBeNull()
  })
})

describe('stepMetrics', () => {
  it('prefers the step fields over its footprint', () => {
    const m = stepMetrics(
      step(
        { cpu_avg: 71, mem_avg_pct: 55, disk_read: 10, disk_write: 20, saturation: 'io' },
        { footprint: footprint({ saturation: 'cpu' }) },
      ),
    )
    expect(m).toMatchObject({
      cpu: 71,
      mem: 55,
      memKind: 'avg',
      diskRead: 10,
      diskWrite: 20,
      saturation: 'io',
    })
    expect(m.sampled).toBe(true)
  })

  it('falls back to the footprint and labels memory as a peak', () => {
    const m = stepMetrics(step({}, { footprint: footprint({ saturation: 'memory' }) }))
    expect(m).toMatchObject({ cpu: 40, mem: 60, memKind: 'peak', saturation: 'memory', diskRead: 0 })
  })

  it('reports a step without samples as unsampled', () => {
    const m = stepMetrics(step({}))
    expect(m.sampled).toBe(false)
    expect(m.cpu).toBeNull()
    expect(m.mem).toBeNull()
  })
})

describe('jobMetrics', () => {
  it('averages the step memory weighted by duration', () => {
    const steps = [
      step({ mem_avg_pct: 40 }, { number: 1, duration_s: 10, footprint: footprint({}) }),
      step({ mem_avg_pct: 70 }, { number: 2, duration_s: 30, footprint: footprint({}) }),
    ]
    const m = jobMetrics(job(steps, footprint({ mem_peak_pct: 90 })), node)
    expect(m.mem).toBeCloseTo(62.5, 5)
    expect(m.memKind).toBe('avg')
    expect(m.memPeakPct).toBe(90)
  })

  it('keeps the peak, labelled as a peak, when no step has an average', () => {
    const m = jobMetrics(job([step({})], footprint({ mem_peak_pct: 90 })), node)
    expect(m).toMatchObject({ mem: 90, memKind: 'peak' })
  })

  it('reads the graph node when the job is not loaded', () => {
    const m = jobMetrics(undefined, node)
    expect(m).toMatchObject({ cpu: 12, mem: 34, memKind: 'peak', sampled: true })
  })
})

const rows = (n: number) =>
  Array.from({ length: n }, (_, i) => ({
    name: `t${i}`,
    kind: 'package' as const,
    duration_s: i,
    status: 'success',
  }))
const procs = (n: number) =>
  Array.from({ length: n }, (_, i) => ({
    name: `p${i}`,
    cmd_short: '',
    cpu_s: i,
    cpu_share_pct: 0,
    rss_peak: 0,
    io_read: 0,
    io_write: 0,
  }))

describe('profileHeight', () => {
  it('caps the rows so the card never grows past the cap', () => {
    const base = PROFILE_PAD * 2 + PROFILE_HEAD + PROFILE_FOOT
    expect(profileHeight({ procs: [], tasks: rows(40) })).toBe(base + TASK_CAP * PROFILE_ROW)
    expect(profileHeight({ procs: procs(40), tasks: [] })).toBe(base + PROFILE_BAR + PROC_CAP * PROFILE_ROW)
  })

  it('keeps one height whichever tab is showing', () => {
    const both = profileHeight({ procs: procs(3), tasks: rows(5) })
    const base = PROFILE_PAD * 2 + PROFILE_HEAD + PROFILE_FOOT
    expect(both).toBe(base + Math.max(5 * PROFILE_ROW, PROFILE_BAR + 3 * PROFILE_ROW))
  })
})

describe('tabOf', () => {
  it('falls back to the view that has data', () => {
    const only = {
      procs: [],
      tasks: [{ name: 't', kind: 'test' as const, duration_s: 1, status: 'success' }],
    }
    expect(tabOf(only, 'procs')).toBe('tasks')
    expect(tabOf(only, 'tasks')).toBe('tasks')
  })
})
