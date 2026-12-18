import type { Finding, JobView, RunView, StepView } from '../../model/types'
import { jobs as jobsOf } from '../run/derive'
import type { SubFlowInput } from './layout'
import { profileHeight, profileOf } from './profile'
import { findingsForStep } from './stats'
import type { GraphNode, PipelineGraph, StepProfile, SubDir } from './types'

export type Path = { job: string | null; step: number | null }

export const NO_PATH: Path = { job: null, step: null }

export const QUICK_S = 1

export const stepId = (node: string, n: number): string => `step:${node}:${n}`

export const foldId = (node: string, n: number): string => `fold:${node}:${n}`

export type StepItem = {
  kind: 'step'
  id: string
  step: StepView
  findings: Finding[]
  profile: StepProfile | null
}

export type FoldItem = { kind: 'fold'; id: string; key: number; steps: StepView[] }

export type ChainItem = StepItem | FoldItem

const isQuick = (item: StepItem): boolean => {
  const s = item.step
  const failed = s.conclusion === 'failure' || s.conclusion === 'timed_out'
  return (
    s.status === 'completed' &&
    !failed &&
    s.duration_s <= QUICK_S &&
    item.findings.length === 0 &&
    item.profile === null
  )
}

export const chainOf = (
  node: string,
  job: JobView,
  all: Finding[],
  openFolds: ReadonlySet<number>,
): ChainItem[] => {
  const items: StepItem[] = (job.step_views ?? []).map((step) => ({
    kind: 'step',
    id: stepId(node, step.number),
    step,
    findings: findingsForStep(all, job, step),
    profile: profileOf(step),
  }))
  const chain: ChainItem[] = []
  let run: StepItem[] = []
  const flush = () => {
    const first = run[0]
    if (first && run.length > 1 && !openFolds.has(first.step.number))
      chain.push({
        kind: 'fold',
        id: foldId(node, first.step.number),
        key: first.step.number,
        steps: run.map((r) => r.step),
      })
    else chain.push(...run)
    run = []
  }
  for (const item of items) {
    if (isQuick(item)) run.push(item)
    else {
      flush()
      chain.push(item)
    }
  }
  flush()
  return chain
}

export const subFlowOf = (
  node: string,
  chain: ChainItem[],
  openStep: number | null,
  dir: SubDir,
): SubFlowInput => ({
  node,
  dir,
  steps: chain.map((c) =>
    c.kind === 'fold'
      ? { id: c.id, kind: 'fold', profileH: null }
      : {
          id: c.id,
          kind: 'step',
          profileH: c.step.number === openStep && c.profile ? profileHeight(c.profile) : null,
        },
  ),
})

export const stepLabel = (name: string): string => {
  const short = name
    .replace(/@[0-9a-f]{40}\b/g, '')
    .replace(/^Post Run\s+/, 'Post ')
    .replace(/^Run\s+/, '')
    .trim()
  return short || name
}

export type Sub = {
  chain: ChainItem[]
  input: SubFlowInput | null
  node: GraphNode | null
  job: JobView | null
}

export const subOf = (
  graph: PipelineGraph,
  view: RunView,
  path: Path,
  folds: ReadonlySet<number>,
  dir: SubDir,
): Sub => {
  const node = path.job ? graph.nodes.find((n) => n.id === path.job) : undefined
  const jobId = node?.job_ids[0]
  const job = jobId === undefined ? undefined : jobsOf(view).find((j) => j.id === jobId)
  if (!node || !job) return { chain: [], input: null, node: null, job: null }
  const chain = chainOf(node.id, job, view.analysis.findings ?? [], folds)
  return { chain, input: chain.length ? subFlowOf(node.id, chain, path.step, dir) : null, node, job }
}

export const foldsWith = (chain: ChainItem[], n: number, folds: ReadonlySet<number>): ReadonlySet<number> => {
  const hit = chain.find((c) => c.kind === 'fold' && c.steps.some((s) => s.number === n))
  return hit && hit.kind === 'fold' ? new Set([...folds, hit.key]) : folds
}
