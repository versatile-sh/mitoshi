import { describe, expect, it } from 'vite-plus/test'
import { buildChart } from '../chart'
import { job, view } from '../testViews'
import { momentsOf } from './moments'

const going = () => {
  const v = view([
    job({ id: 1, started_at: '2026-12-18T00:00:00Z', duration_s: 10 }),
    job({ id: 2, status: 'in_progress', started_at: '2026-12-18T00:00:10Z', duration_s: 20 }),
  ])
  v.at = '2026-12-18T00:00:30Z'
  return v
}

describe('the moments of a run that goes on', () => {
  it('grow the job that runs and the axis under it', () => {
    const at = momentsOf(going(), undefined, false)
    expect(at(0).chart.rows.get(2)?.runTo).toBe(30)
    expect(at(5).chart.rows.get(2)?.runTo).toBe(35)
    expect(at(5).chart.span).toBe(35)
    expect(at(5).strips.get(2)?.total).toBe(25)
  })

  it('take what ended as it was worked out once', () => {
    const at = momentsOf(going(), undefined, false)
    expect(at(5).chart.rows.get(1)).toBe(at(0).chart.rows.get(1))
    expect(at(5).strips.get(1)).toBe(at(0).strips.get(1))
    expect(at(0)).toBe(at(0))
  })
})

describe('a chart drawn after another', () => {
  it('takes no row from one whose axis starts elsewhere', () => {
    const v = view([
      job({ id: 1, created_at: '2026-12-18T00:00:00Z', started_at: '2026-12-18T00:00:08Z', duration_s: 10 }),
    ])
    const later = buildChart(v, 0, true, buildChart(v, 0, false))
    expect(later.rows.get(1)?.runFrom).toBe(8)
  })
})
