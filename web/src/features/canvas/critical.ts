import type { JobView } from '../../model/types'
import type { GraphNode } from './types'

export type CriticalSet = { items: ReadonlySet<string>; edges: ReadonlySet<string> }

export const NO_CRITICAL: CriticalSet = { items: new Set(), edges: new Set() }

type ItemLike = { id: string; members: string[] }
type EdgeLike = { id: string; from: string; to: string; sub: boolean }

export const criticalOf = (
  items: ItemLike[],
  edges: EdgeLike[],
  nodes: ReadonlyMap<string, GraphNode>,
  jobs: ReadonlyMap<number, JobView>,
  path: number[] | null,
): CriticalSet => {
  const ordered = path ?? []
  const flagged = new Set<number>(ordered)
  if (ordered.length === 0) for (const j of jobs.values()) if (j.critical) flagged.add(j.id)
  if (flagged.size === 0) return NO_CRITICAL

  const itemOfNode = new Map<string, string>()
  for (const it of items) for (const m of it.members) itemOfNode.set(m, it.id)
  const itemOfJob = new Map<number, string>()
  for (const [nodeId, node] of nodes) {
    const item = itemOfNode.get(nodeId)
    if (item) for (const id of node.job_ids) itemOfJob.set(id, item)
  }

  const marked = new Set<string>()
  for (const id of flagged) {
    const item = itemOfJob.get(id)
    if (item) marked.add(item)
  }

  const links = new Set<string>()
  if (ordered.length > 1) {
    const chain: string[] = []
    for (const id of ordered) {
      const item = itemOfJob.get(id)
      if (item && chain[chain.length - 1] !== item) chain.push(item)
    }
    chain.forEach((from, i) => {
      const to = chain[i + 1]
      if (to) links.add(`${from}>${to}`)
    })
  }
  const edgeIds = new Set<string>()
  for (const e of edges) {
    if (e.sub) continue
    const hit = ordered.length > 1 ? links.has(e.id) : marked.has(e.from) && marked.has(e.to)
    if (hit) edgeIds.add(e.id)
  }
  return { items: marked, edges: edgeIds }
}
