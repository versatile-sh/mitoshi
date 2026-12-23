import { describe, expect, it } from 'vite-plus/test'
import { job } from '../testViews'
import { NO_GRAPH, readRunGraph, type RunGraph } from './graph'
import { boxesWith, chainOf, planOf, withoutShortcuts } from './plan'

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

  it('knows how many boxes hold the first jobs, the one they end in included', () => {
    const { boxes } = planOf(shards, graph)
    expect([1, 2, 3, 4, 40].map((jobs) => boxesWith(boxes, jobs))).toEqual([1, 2, 2, 3, 3])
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
