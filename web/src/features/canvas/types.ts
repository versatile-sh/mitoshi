import type { Conclusion, Severity, Status } from '../../model/types'

export type GraphMatrix = { group: string; index: number; total: number }

export type GraphNode = {
  id: string
  label: string
  job_ids: number[]
  status: Status
  conclusion?: Conclusion
  pct: number | null
  duration_s: number
  queue_s: number
  cpu_avg: number | null
  mem_peak_pct: number | null
  findings: number
  top_severity?: Severity
  lane: string
  matrix?: GraphMatrix
}

export type GraphEdge = { from: string; to: string }

export type GraphLane = { id: string; label: string }

export type PipelineGraph = { nodes: GraphNode[]; edges: GraphEdge[]; lanes: GraphLane[] }

export const emptyGraph: PipelineGraph = { nodes: [], edges: [], lanes: [] }

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null

export const isPipelineGraph = (v: unknown): v is PipelineGraph =>
  isRecord(v) && Array.isArray(v['nodes']) && Array.isArray(v['edges'])

export type TaskKind = 'package' | 'test' | 'target'

export type ProcRow = {
  name: string
  cmd_short: string
  cpu_s: number
  cpu_share_pct: number
  rss_peak: number
  io_read: number
  io_write: number
}

export type TaskRow = { name: string; kind: TaskKind; duration_s: number; status: string }

export type StepProfile = { procs: ProcRow[]; tasks: TaskRow[] }

export type SubDir = 'right' | 'down'

export type Rect = { x: number; y: number; w: number; h: number }
