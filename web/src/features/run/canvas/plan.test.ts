import { describe, expect, it } from 'vite-plus/test'
import { job } from '../testViews'
import { NO_GRAPH, readRunGraph, type RunGraph } from './graph'
import { chainOf, pathOf, planOf, ranPlanOf, withoutShortcuts } from './plan'

const node = (id: string, jobs: number[], group = '') => ({ id, jobs, group })
const edge = (from: string, to: string) => ({ from, to })

describe('the plan of a canvas', () => {
  const shards = [
    job({ id: 1, name: 'build' }),
    job({ id: 2, name: 'test (10)' }),
    job({ id: 3, name: 'test (2)' }),
    job({ id: 4, name: 'gate' }),
  ]
  const graph: RunGraph = {
    nodes: [node('build', [1]), node('test#0', [2], 'test'), node('test#1', [3], 'test'), node('gate', [4])],
    edges: [
      edge('build', 'test#0'),
      edge('build', 'test#1'),
      edge('test#0', 'gate'),
      edge('test#1', 'gate'),
      edge('build', 'gate'),
    ],
  }

  it('puts the jobs of a matrix in one box, in the order a person counts', () => {
    const { boxes } = planOf(shards, graph)
    expect(boxes.map((b) => b.name)).toEqual(['build', 'test', 'gate'])
    expect(boxes[1]?.legs.map((l) => l.name)).toEqual(['2', '10'])
  })

  it('draws one link between two boxes and leaves out the one another way implies', () => {
    expect(planOf(shards, graph).links).toEqual([edge('build', 'test'), edge('test', 'gate')])
  })

  it('keeps one box for a matrix whose jobs run on different systems', () => {
    const jobs = [job({ id: 1, name: 'port (mac, 0)' }), job({ id: 2, name: 'port (win, 0)' })]
    const nodes = [node('port#0', [1], 'port (mac)'), node('port#1', [2], 'port (win)')]
    const { boxes } = planOf(jobs, { nodes, edges: [] })
    expect(boxes).toHaveLength(1)
    expect(boxes[0]?.legs.map((l) => l.name)).toEqual(['mac', 'win'])
  })

  it('shows a job the graph does not know yet', () => {
    const late = [...shards, job({ id: 9, name: 'late' })]
    expect(planOf(late, graph).boxes.map((b) => b.name)).toEqual(['build', 'test', 'gate', 'late'])
  })

  it('groups by matrix with no graph at all', () => {
    const jobs = [
      job({ id: 1, name: 'e2e (1)', group: 'e2e' }),
      job({ id: 2, name: 'e2e (2)', group: 'e2e' }),
      job({ id: 3, name: 'lint' }),
    ]
    const plan = planOf(jobs, NO_GRAPH)
    expect(plan.boxes.map((b) => [b.name, b.legs.length])).toEqual([
      ['e2e', 2],
      ['lint', 1],
    ])
    expect(plan.links).toEqual([])
  })
})

describe('the longest path', () => {
  const started_at = '2026-12-18T00:00:10Z'
  const jobs = [
    job({ id: 1, name: 'build', started_at, critical: true }),
    job({ id: 2, name: 'image', started_at }),
    job({ id: 3, name: 'e2e', started_at, critical: true, conclusion: 'failure' }),
    job({ id: 4, name: 'preview', conclusion: 'skipped' }),
    job({ id: 5, name: 'notes', conclusion: 'skipped' }),
    job({ id: 6, name: 'gate', started_at, critical: true }),
  ]
  const nodes = jobs.map((j) => node(j.name, [j.id]))
  const edges = [
    edge('build', 'image'),
    edge('build', 'e2e'),
    edge('image', 'preview'),
    edge('e2e', 'preview'),
    edge('e2e', 'notes'),
    edge('preview', 'gate'),
  ]
  const path = (of = jobs) => [...pathOf(planOf(of, { nodes, edges }))].toSorted()

  it('leads on through a job that was skipped, and through none beside it', () => {
    expect(path()).toEqual(['build', 'e2e', 'gate', 'preview'])
  })

  it('does not lead through a job that ran, nor through one that still waits', () => {
    const ran = jobs.map((j) => (j.id === 4 ? job({ id: 4, name: 'preview', started_at }) : j))
    const waits = jobs.map((j) => (j.id === 4 ? job({ id: 4, name: 'preview', status: 'queued' }) : j))
    expect(path(ran)).toEqual(['build', 'e2e', 'gate'])
    expect(path(waits)).toEqual(['build', 'e2e', 'gate'])
  })
})

describe('links', () => {
  it('drops every shortcut of a chain', () => {
    const links = [edge('a', 'b'), edge('b', 'c'), edge('c', 'd'), edge('a', 'c'), edge('a', 'd')]
    expect(withoutShortcuts(links)).toEqual([edge('a', 'b'), edge('b', 'c'), edge('c', 'd')])
  })

  it('ends on a loop, which a workflow cannot have but an answer could', () => {
    expect(withoutShortcuts([edge('a', 'b'), edge('b', 'a')])).toHaveLength(2)
  })

  it('finds what ran before and after a box, and not its neighbours', () => {
    const links = [edge('a', 'b'), edge('b', 'c'), edge('a', 'x'), edge('y', 'c')]
    expect([...chainOf(links, 'b')].toSorted()).toEqual(['a', 'b', 'c'])
  })
})

describe('the plan of what an attempt ran', () => {
  const jobs = [job({ id: 1, name: 'build', kept: true }), job({ id: 2, name: 'test' })]
  const graph: RunGraph = {
    nodes: [node('build', [1]), node('test', [2])],
    edges: [edge('build', 'test')],
  }

  it('leaves out the jobs that were not run again, which have no place on its time axis', () => {
    const plan = planOf(jobs, graph)
    expect(plan.boxes.map((b) => b.name)).toEqual(['build', 'test'])
    expect(ranPlanOf(plan, jobs, graph)).toMatchObject({ boxes: [{ name: 'test' }], links: [] })
  })

  it('is the same plan when every job ran', () => {
    const all = [job({ id: 1, name: 'build' }), job({ id: 2, name: 'test' })]
    const plan = planOf(all, graph)
    expect(ranPlanOf(plan, all, graph)).toBe(plan)
  })
})

describe('the graph of a run', () => {
  it('reads nodes, their matrix and the links', () => {
    const body = {
      nodes: [{ id: 'race#0', job_ids: [7], matrix: { group: 'race', index: 0, total: 2 } }, { id: 'a' }],
      edges: [{ from: 'a', to: 'race#0' }],
    }
    expect(readRunGraph(body)).toEqual({
      nodes: [node('race#0', [7], 'race'), node('a', [])],
      edges: [edge('a', 'race#0')],
    })
  })

  it('is empty for an answer that is none', () => {
    expect(readRunGraph(null)).toEqual(NO_GRAPH)
  })
})
