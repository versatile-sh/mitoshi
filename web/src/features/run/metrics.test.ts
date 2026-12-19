import { describe, expect, it } from 'vite-plus/test'
import type { Footprint, StepView } from '../../model/types'
import { jobMetrics, stepMetrics } from './metrics'
import { job } from './testViews'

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
    const m = jobMetrics(job({ step_views: steps, footprint: footprint({ mem_peak_pct: 90 }) }))
    expect(m.mem).toBeCloseTo(62.5, 5)
    expect(m.memKind).toBe('avg')
    expect(m.memPeakPct).toBe(90)
  })

  it('keeps the peak, labelled as a peak, when no step has an average', () => {
    const m = jobMetrics(job({ step_views: [step({})], footprint: footprint({ mem_peak_pct: 90 }) }))
    expect(m).toMatchObject({ mem: 90, memKind: 'peak' })
  })

  it('reports a job without a footprint as unsampled', () => {
    expect(jobMetrics(job({}))).toMatchObject({ cpu: null, mem: null, sampled: false })
  })
})
