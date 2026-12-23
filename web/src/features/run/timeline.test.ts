import { describe, expect, it } from 'vite-plus/test'
import { planOf } from './canvas/plan'
import { buildChart } from './chart'
import {
  endOfGroup,
  entriesOf,
  foldedLines,
  jobKey,
  rowAt,
  rowOf,
  rowTowards,
  stopsOf,
  stretchOf,
  tabStopOf,
  topsOf,
  usualRow,
  widthOfNames,
} from './timeline'
import { job, view } from './testViews'

const NO_GRAPH = { nodes: [], edges: [] }

const namesOf = (...names: string[]): number =>
  widthOfNames(
    planOf(
      names.map((name, i) => job({ id: i + 1, name })),
      NO_GRAPH,
    ).boxes,
  )

describe('widthOfNames', () => {
  it('has room for the longest name of all, whichever row it is in', () => {
    expect(namesOf('lint', 'Browser tests', 'build')).toBe(namesOf('Browser tests'))
    expect(namesOf('Browser tests')).toBeGreaterThan(namesOf('lint'))
  })

  it('is the same with a matrix open and folded: its own name with the number of its jobs, or that of a job in it', () => {
    expect(namesOf('portability-check (a)', 'portability-check (b)')).toBeGreaterThan(
      namesOf('portability-check'),
    )
    expect(namesOf('e2e (a long name of a browser)', 'e2e (b)')).toBeGreaterThan(
      namesOf('a long name of a browser'),
    )
  })
})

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

const none = { groups: { open: [], shut: [] }, steps: new Set<number>() }

const matrix = (jobs: number, failed: readonly number[]) => {
  const v = view(
    Array.from({ length: jobs }, (_, i) =>
      job({
        id: i + 1,
        name: `test (${i + 1})`,
        group: 'test',
        started_at: '2026-12-18T00:00:00Z',
        duration_s: 5,
        conclusion: failed.includes(i + 1) ? 'failure' : 'success',
      }),
    ),
  )
  return { chart: buildChart(v, 0, false), boxes: planOf(v.jobs ?? [], NO_GRAPH).boxes }
}

const open = { ...none, groups: { open: ['race'], shut: [] } }

const keys = (entries: readonly { key: string }[]) => entries.map((e) => e.key)

describe('entriesOf', () => {
  it('lists one row for each job in the order they started and keeps a matrix folded', () => {
    const { chart, boxes } = run()
    expect(keys(entriesOf(chart, boxes, none))).toEqual(['j:1', 'g:race', 'j:5', 'j:4'])
  })

  it('shows the jobs of an open matrix', () => {
    const { chart, boxes } = run()
    expect(keys(entriesOf(chart, boxes, open))).toEqual(['j:1', 'g:race', 'j:2', 'j:3', 'j:5', 'j:4'])
  })

  it('opens a small matrix with a failure by itself, until the reader shuts it', () => {
    const { chart, boxes } = matrix(3, [2])
    expect(keys(entriesOf(chart, boxes, none))).toEqual(['g:test', 'j:1', 'j:2', 'j:3'])
    const shut = { ...none, groups: { open: [], shut: ['test'] } }
    expect(keys(entriesOf(chart, boxes, shut))).toEqual(['g:test'])
  })

  it('keeps a large matrix folded, says how many failed and shows only those', () => {
    const { chart, boxes } = matrix(256, [9, 200])
    const entries = entriesOf(chart, boxes, none)
    expect(keys(entries)).toEqual(['g:test', 'j:9', 'j:200'])
    expect(entries[0]).toMatchObject({ open: false, failed: 2 })
    expect(entriesOf(chart, boxes, { ...none, groups: { open: ['test'], shut: [] } })).toHaveLength(257)
  })

  it('shows no more than eight failures of a folded matrix', () => {
    const all = Array.from({ length: 100 }, (_, i) => i + 1)
    const { chart, boxes } = matrix(100, all)
    const entries = entriesOf(chart, boxes, none)
    expect(entries).toHaveLength(9)
    expect(entries[0]).toMatchObject({ failed: 100 })
  })

  it('names a job of a matrix by what tells it from the others', () => {
    const { chart, boxes } = run()
    const names = entriesOf(chart, boxes, open).flatMap((e) => (e.type === 'job' && e.nested ? [e.name] : []))
    expect(names).toEqual(['1', '2'])
  })

  it('gives a folded matrix its jobs, the time they cover and the longest of them', () => {
    const { chart, boxes } = run()
    const group = entriesOf(chart, boxes, none).find((e) => e.type === 'group')
    expect(group).toMatchObject({ open: false, span: { from: 5, to: 26 } })
    expect(group?.type === 'group' ? group.rows.map((r) => r.job.id) : []).toEqual([2, 3])
  })

  it('adds the steps of a job the reader opened, and only of a job that ran', () => {
    const { chart, boxes } = run()
    const e = entriesOf(chart, boxes, { ...none, steps: new Set([1, 4]) })
    expect(keys(e)).toEqual(['j:1', 's:1:1', 's:1:2', 'g:race', 'j:5', 'j:4'])
    expect(e.find((x) => x.key === 'j:4')).toMatchObject({ expandable: false, expanded: false })
  })
})

describe('rowOf', () => {
  it('finds a job in its own row, else in the folded matrix around it', () => {
    const { chart, boxes } = run()
    expect(rowOf(entriesOf(chart, boxes, open), 3)).toBe('j:3')
    expect(rowOf(entriesOf(chart, boxes, none), 3)).toBe('g:race')
    expect(rowOf(entriesOf(chart, boxes, none), null)).toBeNull()
    expect(rowOf(entriesOf(chart, boxes, none), 99)).toBeNull()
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
    expect(tabStopOf(e, null, 3)).toBe('g:race')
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

const plain = (rows: number) => Array.from({ length: rows }, () => 0)

describe('usualRow', () => {
  it('is as high as lets all rows fit, up to a comfortable one', () => {
    expect(usualRow(1000, plain(3), 30)).toBe(56)
    expect(usualRow(350, plain(10), 30)).toBe(35)
  })

  it('makes room for the lines of a folded matrix', () => {
    expect(usualRow(350, [150, ...plain(5)], 30)).toBe(40)
    expect(usualRow(310, [150, ...plain(5)], 30)).toBe(32)
  })

  it('never gets too low to say all it has to, and has a size without a room', () => {
    expect(usualRow(100, plain(50), 30)).toBe(30)
    expect(usualRow(0, plain(1), 44)).toBe(44)
  })
})

describe('where the rows are', () => {
  it('counts them in plain rows: steps are lower, a folded matrix has room for its lines', () => {
    const { chart, boxes } = run()
    const steps = topsOf(entriesOf(chart, boxes, { ...none, steps: new Set([1]) }), 40)
    expect(steps.map((t) => Math.round(t * 10) / 10)).toEqual([0, 1, 1.7, 2.4, 3.4, 4.4, 5.4])
    const many = matrix(256, [])
    const [, end = 0] = topsOf(entriesOf(many.chart, many.boxes, none), 40)
    expect(end * 40).toBeCloseTo(foldedLines(256).height)
  })

  it('finds the row at a height, and the first or the last one beyond them', () => {
    const tops = [0, 1, 1.7, 2.4, 3.4]
    expect([-3, 0, 0.9, 1, 2, 2.4, 3.3, 9].map((y) => rowAt(tops, y))).toEqual([0, 0, 0, 1, 2, 3, 3, 3])
    expect(rowAt([0], 5)).toBe(0)
  })

  it('knows where an open matrix ends, steps included', () => {
    const { chart, boxes } = run()
    const entries = entriesOf(chart, boxes, { ...open, steps: new Set([3]) })
    expect(keys(entries).slice(1, endOfGroup(entries, 1))).toEqual(['g:race', 'j:2', 'j:3'])
  })
})

describe('stopsOf', () => {
  it('goes from the end of one job of the longest path to the next, row by row', () => {
    const { chart, boxes } = run([1, 3, 5])
    expect(stopsOf(chart, entriesOf(chart, boxes, open))).toEqual([
      { row: 0, from: 0, to: 5 },
      { row: 3, from: 5, to: 26 },
      { row: 4, from: 26, to: 35 },
    ])
  })

  it('leads through a folded matrix to the job inside it', () => {
    const { chart, boxes } = run([1, 3])
    expect(stopsOf(chart, entriesOf(chart, boxes, none))).toEqual([
      { row: 0, from: 0, to: 5 },
      { row: 1, from: 5, to: 26 },
    ])
  })

  it('draws nothing for a path of one job', () => {
    const { chart, boxes } = run([3])
    expect(stopsOf(chart, entriesOf(chart, boxes, none))).toEqual([])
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
