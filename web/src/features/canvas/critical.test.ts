import { describe, expect, it } from 'vite-plus/test'
import type { JobView } from '../../model/types'
import { criticalOf, NO_CRITICAL } from './critical'
import type { GraphNode } from './types'

const node = (id: string, jobs: number[]): GraphNode => ({
  id,
  label: id,
  job_ids: jobs,
  status: 'completed',
  pct: null,
  duration_s: 10,
  queue_s: 0,
  cpu_avg: null,
  mem_peak_pct: null,
  findings: 0,
  lane: 'verify',
})

const job = (id: number, critical: boolean): JobView => ({
  id,
  name: `j${id}`,
  status: 'completed',
  created_at: '2026-12-18T00:00:00Z',
  queue_s: 0,
  duration_s: 10,
  offset_s: 0,
  critical,
  billed_min: 1,
  step_views: null,
})

const nodes = new Map([
  ['a', node('a', [1])],
  ['b', node('b', [2])],
  ['c', node('c', [3])],
  ['d', node('d', [4])],
  ['e', node('e', [5])],
])

const items = [
  { id: 'a', members: ['a'] },
  { id: 'b', members: ['b'] },
  { id: 'group:m', members: ['c', 'd'] },
  { id: 'e', members: ['e'] },
]

const edges = [
  { id: 'a>b', from: 'a', to: 'b', sub: false },
  { id: 'a>group:m', from: 'a', to: 'group:m', sub: false },
  { id: 'group:m>e', from: 'group:m', to: 'e', sub: false },
  { id: 'b>e', from: 'b', to: 'e', sub: false },
]

describe('criticalOf', () => {
  it('marks the items and the edges along the ordered path', () => {
    const r = criticalOf(items, edges, nodes, new Map(), [1, 3, 5])
    expect([...r.items].toSorted()).toEqual(['a', 'e', 'group:m'])
    expect([...r.edges].toSorted()).toEqual(['a>group:m', 'group:m>e'])
  })

  it('folds a collapsed matrix into one marked item', () => {
    const r = criticalOf(items, edges, nodes, new Map(), [1, 4, 5])
    expect(r.items.has('group:m')).toBe(true)
  })

  it('falls back to the per job flags when the run has no path', () => {
    const jobs = new Map([
      [1, job(1, true)],
      [2, job(2, true)],
      [5, job(5, true)],
    ])
    const r = criticalOf(items, edges, nodes, jobs, null)
    expect([...r.items].toSorted()).toEqual(['a', 'b', 'e'])
    expect([...r.edges].toSorted()).toEqual(['a>b', 'b>e'])
  })

  it('marks nothing when no job is on the path', () => {
    expect(criticalOf(items, edges, nodes, new Map(), null)).toBe(NO_CRITICAL)
    expect(criticalOf(items, edges, nodes, new Map([[1, job(1, false)]]), [])).toBe(NO_CRITICAL)
  })

  it('does not mark an edge whose two ends are not both on the path', () => {
    const r = criticalOf(items, edges, nodes, new Map(), [1, 2])
    expect([...r.edges]).toEqual(['a>b'])
  })
})
