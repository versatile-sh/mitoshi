import { describe, expect, it } from 'vite-plus/test'
import { job } from '../testViews'
import { jobsIn, NO_GRAPH, readRunGraph } from './graph'

describe('jobsIn', () => {
  const graph = readRunGraph({
    nodes: [
      { id: 'build', job_ids: [1] },
      { id: 'test', job_ids: [2, 3], matrix: { group: 'test' } },
    ],
    edges: [{ from: 'build', to: 'test' }],
  })

  it('leaves out a job that the graph has no place for yet', () => {
    const jobs = [job({ id: 1 }), job({ id: 3 }), job({ id: 4 })]
    expect(jobsIn(graph, jobs).map((j) => j.id)).toEqual([1, 3])
  })

  it('has none of them before the graph is known', () => {
    expect(jobsIn(NO_GRAPH, [job({ id: 1 })])).toEqual([])
  })
})
