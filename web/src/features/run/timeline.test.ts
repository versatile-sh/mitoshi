import { describe, expect, it } from 'vite-plus/test'
import { buildChart, orderedLanes } from './chart'
import { lanes } from './derive'
import { entriesOf, jobKey, readSide, tabStopOf } from './timeline'
import { job, view } from './testViews'

const step = (n: number, duration_s: number) => ({
  number: n,
  name: `step ${n}`,
  status: 'completed' as const,
  duration_s,
  pct_of_job: 0,
  kind: 'build' as const,
})

const run = () => {
  const v = view([
    job({
      id: 1,
      name: 'lint',
      started_at: '2026-12-18T00:00:00Z',
      duration_s: 5,
      step_views: [step(1, 2), step(2, 3)],
    }),
    job({
      id: 2,
      name: 'race 1',
      group: 'race',
      index: 1,
      started_at: '2026-12-18T00:00:05Z',
      duration_s: 10,
    }),
    job({
      id: 3,
      name: 'race 2',
      group: 'race',
      index: 2,
      started_at: '2026-12-18T00:00:06Z',
      duration_s: 20,
    }),
    job({ id: 4, name: 'deploy', status: 'queued', queue_s: 4 }),
  ])
  v.at = '2026-12-18T00:01:00Z'
  const chart = buildChart(v, 0, false)
  return { chart, ordered: orderedLanes(chart, lanes(v)) }
}

const none = { groups: { open: [], shut: [] }, selected: null, steps: new Set<number>() }

describe('entriesOf', () => {
  it('lists a lane per job and keeps a matrix collapsed behind its header', () => {
    const { chart, ordered } = run()
    const e = entriesOf(chart, ordered, none)
    expect(e.map((x) => x.key)).toEqual(['j:1', 'g:race', 'j:4'])
  })

  it('marks every lane start but the first, so a rule separates lanes', () => {
    const { chart, ordered } = run()
    expect(entriesOf(chart, ordered, none).map((x) => x.laneStart)).toEqual([false, true, true])
  })

  it('shows the shards of an open group and of the group holding the selection', () => {
    const { chart, ordered } = run()
    const open = entriesOf(chart, ordered, { ...none, groups: { open: ['race'], shut: [] } })
    expect(open.map((x) => x.key)).toEqual(['j:1', 'g:race', 'j:2', 'j:3', 'j:4'])
    const picked = entriesOf(chart, ordered, { ...none, selected: 3 })
    expect(picked.map((x) => x.key)).toContain('j:3')
  })

  it('summarises a group by its slowest shard and longest queue', () => {
    const { chart, ordered } = run()
    const group = entriesOf(chart, ordered, none).find((x) => x.type === 'group')
    expect(group).toMatchObject({ slowest_s: 20, open: false })
  })

  it('adds the steps of a job the reader opened, and only of a job that ran', () => {
    const { chart, ordered } = run()
    const e = entriesOf(chart, ordered, { ...none, steps: new Set([1, 4]) })
    expect(e.map((x) => x.key)).toEqual(['j:1', 's:1:1', 's:1:2', 'g:race', 'j:4'])
    expect(e.find((x) => x.key === 'j:4')).toMatchObject({ expandable: false, expanded: false })
  })
})

describe('tabStopOf', () => {
  it('enters on the remembered row while it is drawn', () => {
    const { chart, ordered } = run()
    const e = entriesOf(chart, ordered, none)
    expect(tabStopOf(e, 'j:4', 1)).toBe('j:4')
  })

  it('falls back to the selected job, then to the first row', () => {
    const { chart, ordered } = run()
    const e = entriesOf(chart, ordered, none)
    expect(tabStopOf(e, 'j:3', 4)).toBe(jobKey(4))
    expect(tabStopOf(e, null, null)).toBe('j:1')
    expect(tabStopOf([], null, null)).toBeNull()
  })
})

describe('readSide', () => {
  it('reads to the right of a bar that ends early, to the left of one that starts late, over one that spans', () => {
    expect(readSide(0.1, 0.4)).toBe('after')
    expect(readSide(0.5, 1)).toBe('before')
    expect(readSide(0, 1)).toBe('over')
  })
})
