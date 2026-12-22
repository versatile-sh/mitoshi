import { describe, expect, it } from 'vite-plus/test'
import { planOf } from './canvas/plan'
import { buildChart } from './chart'
import {
  entriesOf,
  foldedLines,
  jobKey,
  rowHeight,
  rowTowards,
  stretchOf,
  tabStopOf,
  tracesOf,
} from './timeline'
import { job, view } from './testViews'

const NO_GRAPH = { nodes: [], edges: [] }

const step = (n: number, duration_s: number) => ({
  number: n,
  name: `step ${n}`,
  status: 'completed' as const,
  duration_s,
  pct_of_job: 0,
  kind: 'build' as const,
})

const run = (critical: readonly number[] = []) => {
  const v = view([
    job({
      id: 1,
      name: 'lint',
      started_at: '2026-12-18T00:00:00Z',
      duration_s: 5,
      step_views: [step(1, 2), step(2, 3)],
      critical: critical.includes(1),
    }),
    job({
      id: 2,
      name: 'race (linux, 1)',
      group: 'race',
      index: 1,
      started_at: '2026-12-18T00:00:05Z',
      duration_s: 10,
      critical: critical.includes(2),
    }),
    job({
      id: 3,
      name: 'race (linux, 2)',
      group: 'race',
      index: 2,
      started_at: '2026-12-18T00:00:06Z',
      duration_s: 20,
      critical: critical.includes(3),
    }),
    job({ id: 4, name: 'deploy', status: 'queued', queue_s: 4 }),
    job({
      id: 5,
      name: 'report',
      started_at: '2026-12-18T00:00:30Z',
      duration_s: 5,
      critical: critical.includes(5),
    }),
  ])
  v.at = '2026-12-18T00:01:00Z'
  return { chart: buildChart(v, 0, false), boxes: planOf(v.jobs ?? [], NO_GRAPH).boxes }
}

const none = { groups: { open: [], shut: [] }, selected: null, steps: new Set<number>() }

const open = { ...none, groups: { open: ['race'], shut: [] } }

const keys = (entries: readonly { key: string }[]) => entries.map((e) => e.key)

describe('entriesOf', () => {
  it('lists one row for each job in the order they started and keeps a matrix folded', () => {
    const { chart, boxes } = run()
    expect(keys(entriesOf(chart, boxes, none))).toEqual(['j:1', 'g:race', 'j:5', 'j:4'])
  })

  it('shows the jobs of an open matrix and of the one that holds the selection', () => {
    const { chart, boxes } = run()
    expect(keys(entriesOf(chart, boxes, open))).toEqual(['j:1', 'g:race', 'j:2', 'j:3', 'j:5', 'j:4'])
    expect(keys(entriesOf(chart, boxes, { ...none, selected: 3 }))).toContain('j:3')
  })

  it('names a job of a matrix by what tells it from the others', () => {
    const { chart, boxes } = run()
    const names = entriesOf(chart, boxes, open).flatMap((e) => (e.type === 'job' && e.nested ? [e.name] : []))
    expect(names).toEqual(['1', '2'])
  })

  it('gives a folded matrix its jobs, the time they cover and the longest of them', () => {
    const { chart, boxes } = run()
    const group = entriesOf(chart, boxes, none).find((e) => e.type === 'group')
    expect(group).toMatchObject({ slowest_s: 20, open: false, span: { from: 5, to: 26 } })
    expect(group?.type === 'group' ? group.rows.map((r) => r.job.id) : []).toEqual([2, 3])
  })

  it('adds the steps of a job the reader opened, and only of a job that ran', () => {
    const { chart, boxes } = run()
    const e = entriesOf(chart, boxes, { ...none, steps: new Set([1, 4]) })
    expect(keys(e)).toEqual(['j:1', 's:1:1', 's:1:2', 'g:race', 'j:5', 'j:4'])
    expect(e.find((x) => x.key === 'j:4')).toMatchObject({ expandable: false, expanded: false })
  })
})

describe('tabStopOf', () => {
  it('enters on the remembered row while it is drawn', () => {
    const { chart, boxes } = run()
    expect(tabStopOf(entriesOf(chart, boxes, none), 'j:4', 1)).toBe('j:4')
  })

  it('falls back to the selected job, then to the first row', () => {
    const { chart, boxes } = run()
    const e = entriesOf(chart, boxes, none)
    expect(tabStopOf(e, 'j:3', 4)).toBe(jobKey(4))
    expect(tabStopOf(e, null, null)).toBe('j:1')
    expect(tabStopOf([], null, null)).toBeNull()
  })
})

describe('foldedLines', () => {
  it('gives every job a line of its own and thinner ones when there are many', () => {
    expect([4, 20, 256].map((n) => foldedLines(n).line)).toEqual([3, 2, 1])
    for (const n of [2, 8, 9, 40, 41, 256])
      expect(foldedLines(n).height).toBeGreaterThan(n * foldedLines(n).pitch)
  })
})

describe('rowHeight', () => {
  it('uses the room there is, up to a comfortable row', () => {
    expect(rowHeight(1000, [0, 0, 0])).toBe(40)
    expect(
      rowHeight(
        320,
        Array.from({ length: 10 }, () => 0),
      ),
    ).toBe(32)
  })

  it('counts a tall row with what it needs', () => {
    expect(rowHeight(200, [80, 0, 0, 0, 0])).toBe(30)
  })

  it('stays readable when the rows cannot all fit', () => {
    expect(
      rowHeight(
        100,
        Array.from({ length: 50 }, () => 0),
      ),
    ).toBe(24)
    expect(rowHeight(0, [0])).toBe(24)
  })
})

describe('tracesOf', () => {
  it('draws a line under each job of the longest path and an upright from the end of one to the next', () => {
    const { chart, boxes } = run([1, 3, 5])
    const traces = tracesOf(chart, entriesOf(chart, boxes, open))
    expect(traces.get('j:1')).toEqual({ lines: [{ from: 0, to: 5 }], turns: [{ at: 5, part: 'below' }] })
    expect(traces.get('j:2')).toEqual({ lines: [], turns: [{ at: 5, part: 'whole' }] })
    expect(traces.get('j:3')).toEqual({
      lines: [{ from: 5, to: 26 }],
      turns: [
        { at: 5, part: 'above' },
        { at: 26, part: 'below' },
      ],
    })
    expect(traces.get('j:5')).toEqual({ lines: [{ from: 26, to: 35 }], turns: [{ at: 26, part: 'above' }] })
  })

  it('leads through a folded matrix to the job inside it', () => {
    const { chart, boxes } = run([1, 3])
    const traces = tracesOf(chart, entriesOf(chart, boxes, none))
    expect(traces.get('g:race')?.lines).toEqual([{ from: 5, to: 26 }])
  })

  it('draws nothing for a path of one job', () => {
    const { chart, boxes } = run([3])
    expect(tracesOf(chart, entriesOf(chart, boxes, none)).size).toBe(0)
  })
})

describe('stretchOf', () => {
  it('is the time a row covers, and nothing for a job that did not start', () => {
    const { chart, boxes } = run()
    const e = entriesOf(chart, boxes, { ...none, steps: new Set([1]) })
    const at = (key: string) => stretchOf(e.find((x) => x.key === key))
    expect(at('j:1')).toEqual({ from: 0, to: 5 })
    expect(at('s:1:2')).toEqual({ from: 2, to: 5 })
    expect(at('g:race')).toMatchObject({ from: 5, to: 26 })
    expect(at('gone')).toBeNull()
  })
})

describe('rowTowards', () => {
  it('moves one row and stops at the ends', () => {
    expect(rowTowards('ArrowDown', 0, 3)).toBe(1)
    expect(rowTowards('ArrowDown', 2, 3)).toBe(2)
    expect(rowTowards('ArrowUp', 0, 3)).toBe(0)
    expect(rowTowards('Home', 2, 3)).toBe(0)
    expect(rowTowards('End', 0, 3)).toBe(2)
    expect(rowTowards('a', 0, 3)).toBeUndefined()
  })
})
