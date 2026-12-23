import { asRecord, list, num, str } from '../../../model/read'
import type { JobView } from '../../../model/types'

/** One node of the job graph: the jobs it stands for and, for a matrix, the workflow job they came from. */
export type GraphNode = { id: string; jobs: number[]; group: string }

/** `to` starts only after `from` ended. */
export type GraphEdge = { from: string; to: string }

export type RunGraph = { nodes: GraphNode[]; edges: GraphEdge[] }

export const NO_GRAPH: RunGraph = { nodes: [], edges: [] }

/** The jobs that the graph has a place for. */
export const jobsIn = ({ nodes }: RunGraph, jobs: readonly JobView[]): JobView[] => {
  const known = new Set(nodes.flatMap((n) => n.jobs))
  return jobs.filter((j) => known.has(j.id))
}

/** Reads `GET /api/run/graph`. */
export const readRunGraph = (body: unknown): RunGraph => {
  const r = asRecord(body)
  return {
    nodes: list(r.nodes).map((n) => ({
      id: str(n.id),
      jobs: Array.isArray(n.job_ids) ? n.job_ids.map((id) => num(id)) : [],
      group: str(asRecord(n.matrix).group),
    })),
    edges: list(r.edges).map((e) => ({ from: str(e.from), to: str(e.to) })),
  }
}
