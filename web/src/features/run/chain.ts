import { stepLabel } from '../../model/read'
import type { JobView, RunView } from '../../model/types'
import { buildChart, type JobRow } from './chart'
import { stepDuration } from './derive'

/** The step to name for a job: the one it is in now, else the one that took longest. */
export type StepOf = { name: string; seconds: number; now: boolean }

/** One job of the longest path on the time axis of its run, in seconds: since when the run waited for it, and when it ran. */
export type Link = {
  job: JobView
  waitFrom: number
  runFrom: number
  runTo: number
  step: StepOf | null
}

export type Chain = { links: Link[]; span: number; work_s: number; wait_s: number }

const stepOf = (job: JobView, d: number): StepOf | null => {
  const steps = job.step_views ?? []
  const running = steps.find((s) => s.status === 'in_progress')
  if (running) return { name: stepLabel(running.name).text, seconds: stepDuration(running, d), now: true }
  const [longest] = steps.toSorted((a, b) => b.duration_s - a.duration_s)
  return longest && longest.duration_s > 0
    ? { name: stepLabel(longest.name).text, seconds: longest.duration_s, now: false }
    : null
}

const waitsLongest = (rows: readonly JobRow[]): JobRow | undefined =>
  rows.filter((r) => r.kind === 'waiting').toSorted((a, b) => b.queue_s - a.queue_s)[0]

/** The jobs that set how long a run takes, one after the other, `d` seconds after its report, each with the time the run waited for it. While none of them runs, the job that waits longest for a runner is the last. */
export const chainOf = (view: RunView, d: number): Chain => {
  const all = [...buildChart(view, d, true).rows.values()]
  const path = all.filter((r) => r.critical && r.kind === 'ran').toSorted((a, b) => a.runFrom - b.runFrom)
  const next = path.some((r) => r.job.status !== 'completed') ? undefined : waitsLongest(all)
  const links: Link[] = []
  let end = 0
  for (const r of next ? [...path, next] : path) {
    const runFrom = Math.max(end, r.kind === 'ran' ? r.runFrom : r.queueTo)
    const runTo = Math.max(runFrom, r.runTo)
    links.push({ job: r.job, waitFrom: end, runFrom, runTo, step: stepOf(r.job, d) })
    end = runTo
  }
  return {
    links,
    span: end,
    work_s: links.reduce((n, l) => n + l.runTo - l.runFrom, 0),
    wait_s: links.reduce((n, l) => n + l.runFrom - l.waitFrom, 0),
  }
}

const lengthOf = (l: Link): number => l.runTo - l.waitFrom

/** The longest `limit` links, still in the order of time. */
export const longestLinks = (links: readonly Link[], limit: number): Link[] => {
  const kept = new Set(links.toSorted((a, b) => lengthOf(b) - lengthOf(a)).slice(0, limit))
  return links.filter((l) => kept.has(l))
}
