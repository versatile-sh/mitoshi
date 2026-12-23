import type { JobView } from '../../../model/types'
import { didRun, isKept } from '../derive'
import type { GraphEdge, GraphNode, RunGraph } from './graph'
import { legNames } from './legNames'

/** One job inside a box, under the name that tells it from the other jobs of its matrix. */
export type Leg = { job: JobView; name: string }

/** What the canvas draws as one node: a job, or every job of one matrix. */
export type Box = { id: string; name: string; legs: Leg[] }

export type Plan = { boxes: Box[]; links: GraphEdge[] }

/** What is drawn while the page still asks how the jobs depend on each other. */
export const NO_PLAN: Plan = { boxes: [], links: [] }

const byName = new Intl.Collator('en', { numeric: true })

const stemOf = (node: GraphNode): string => {
  const at = node.id.lastIndexOf('#')
  return at > 0 && /^\d+$/.test(node.id.slice(at + 1)) ? node.id.slice(0, at) : node.group || node.id
}

const boxOf = (id: string, jobs: readonly JobView[]): Box => {
  const [first] = jobs
  if (jobs.length === 1 && first) return { id, name: first.name, legs: [{ job: first, name: first.name }] }
  const { shared, legs } = legNames(jobs.map((j) => j.name))
  return {
    id,
    name: shared || id,
    legs: jobs
      .map((job, i) => ({ job, name: legs[i] ?? job.name }))
      .toSorted((a, b) => byName.compare(a.name, b.name)),
  }
}

/** The links that say something: one that another way already implies is left out. */
export const withoutShortcuts = (links: readonly GraphEdge[]): GraphEdge[] => {
  const next = new Map<string, string[]>()
  for (const l of links) next.set(l.from, [...(next.get(l.from) ?? []), l.to])
  const below = new Map<string, Set<string>>()
  const reach = (id: string): Set<string> => {
    const known = below.get(id)
    if (known) return known
    const all = new Set<string>()
    below.set(id, all)
    for (const to of next.get(id) ?? []) {
      all.add(to)
      for (const far of reach(to)) all.add(far)
    }
    return all
  }
  return links.filter((l) => !(next.get(l.from) ?? []).some((via) => via !== l.to && reach(via).has(l.to)))
}

/** The boxes of a run and the links between them; a job the graph does not know yet stands alone or with its own matrix. */
export const planOf = (jobs: readonly JobView[], graph: RunGraph): Plan => {
  const nodeOfJob = new Map(graph.nodes.flatMap((n) => n.jobs.map((id) => [id, n] as const)))
  const members = new Map<string, JobView[]>()
  const boxOfNode = new Map<string, string>()
  for (const job of jobs) {
    const node = nodeOfJob.get(job.id)
    const id = node ? stemOf(node) : job.group || `job:${job.id}`
    members.set(id, [...(members.get(id) ?? []), job])
    if (node) boxOfNode.set(node.id, id)
  }
  const seen = new Set<string>()
  const links = graph.edges.flatMap((e) => {
    const from = boxOfNode.get(e.from)
    const to = boxOfNode.get(e.to)
    const key = `${from}\n${to}`
    if (from === undefined || to === undefined || from === to || seen.has(key)) return []
    seen.add(key)
    return [{ from, to }]
  })
  return { boxes: [...members].map(([id, of]) => boxOf(id, of)), links: withoutShortcuts(links) }
}

/** The plan of the jobs that an attempt ran itself, which are the ones with a place on its time axis; the whole `plan` when it ran all of them. */
export const ranPlanOf = (plan: Plan, jobs: readonly JobView[], graph: RunGraph): Plan =>
  jobs.some(isKept)
    ? planOf(
        jobs.filter((j) => !isKept(j)),
        graph,
      )
    : plan

const never = ({ legs }: Box): boolean => legs.every((l) => l.job.status === 'completed' && !didRun(l.job))

/** The boxes of the longest path, and between them the skipped ones that its links lead through. */
export const pathOf = ({ boxes, links }: Plan): ReadonlySet<string> => {
  const path = new Set(boxes.filter((b) => b.legs.some((l) => l.job.critical)).map((b) => b.id))
  const skipped = new Set(boxes.filter(never).map((b) => b.id))
  const beyond = (side: 'from' | 'to', other: 'from' | 'to'): ReadonlySet<string> => {
    const seen = new Set<string>()
    const next = [...path]
    for (let at = next.pop(); at !== undefined; at = next.pop())
      for (const l of links) {
        if (l[side] !== at || !skipped.has(l[other]) || seen.has(l[other])) continue
        seen.add(l[other])
        next.push(l[other])
      }
    return seen
  }
  const before = beyond('to', 'from')
  return new Set([...path, ...[...beyond('from', 'to')].filter((id) => before.has(id))])
}

/** Every box before and after one box, itself included. */
export const chainOf = (links: readonly GraphEdge[], id: string): ReadonlySet<string> => {
  const chain = new Set<string>()
  const follow = (side: 'from' | 'to', other: 'from' | 'to'): void => {
    const seen = new Set<string>()
    const next = [id]
    for (let at = next.pop(); at !== undefined; at = next.pop()) {
      if (seen.has(at)) continue
      seen.add(at)
      chain.add(at)
      for (const l of links) if (l[side] === at) next.push(l[other])
    }
  }
  follow('to', 'from')
  follow('from', 'to')
  return chain
}
