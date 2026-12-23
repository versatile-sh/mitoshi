import { mean } from '../../lib/stats'
import { isFailedConclusion } from '../../model/conclusion'
import type { Conclusion, JobView, Run, RunView, ShardSet, Status, StepView } from '../../model/types'
import { workflowFile } from '../actions/derive'

export const STALE_CAP_S = 60

export const drift = (view: RunView, now: number): number => {
  if (view.run.status === 'completed') return 0
  return Math.min(STALE_CAP_S, Math.max(0, (now - Date.parse(view.at)) / 1000))
}

/** Whether an attempt only took a job over from an earlier one: after "Run failed jobs again" GitHub lists every other job once more. */
export const isKept = (j: JobView): boolean => j.kept === true

/** The jobs of this attempt, without those that only an earlier one ran. */
export const jobs = (view: RunView): JobView[] => {
  const all = view.jobs ?? []
  return all.some(isKept) ? all.filter((j) => !isKept(j)) : all
}

/** The jobs an earlier attempt ran and this one did not run again. */
export const keptJobs = (view: RunView): JobView[] => (view.jobs ?? []).filter(isKept)

/** Whether a run has a workflow file to show: a run of this machine has none, nor has what GitHub starts by itself, such as Dependabot. */
export const hasWorkflowFile = (run: Pick<Run, 'provider' | 'workflow_path'>): boolean =>
  run.provider === 'github' && workflowFile(run.workflow_path) !== null

export const jobDuration = (j: JobView, d: number): number =>
  j.status === 'in_progress' ? j.duration_s + d : j.duration_s

export const stepDuration = (s: StepView, d: number): number =>
  s.status === 'in_progress' ? s.duration_s + d : s.duration_s

export const overallPct = (view: RunView): number => {
  const js = jobs(view)
  if (!js.length) return 0
  if (view.run.status === 'completed') return 100
  return Math.min(99, mean(js.map((j) => (j.status === 'completed' ? 100 : j.progress ? j.progress.pct : 0))))
}

export type Lane = { key: string; label: string; ratio?: number; balanced?: boolean; jobs: JobView[] }

/** Jobs as a list shows them: those of one group together, a split one with how even its parts are. */
export const lanesOf = (all: readonly JobView[], sets: readonly ShardSet[]): Lane[] => {
  const byGroup = new Map<string, JobView[]>()
  const order: string[] = []
  for (const j of all) {
    const key = j.group || `job:${j.id}`
    if (!byGroup.has(key)) {
      byGroup.set(key, [])
      order.push(key)
    }
    byGroup.get(key)?.push(j)
  }
  const shards = new Map(sets.map((s) => [s.group, s]))
  return order.map((key) => {
    const js = (byGroup.get(key) ?? []).toSorted((a, b) => (a.index ?? 0) - (b.index ?? 0))
    const set = shards.get(key)
    const label = key.startsWith('job:') ? (js[0]?.name ?? key) : key
    return set ? { key, label, ratio: set.ratio, balanced: set.balanced, jobs: js } : { key, label, jobs: js }
  })
}

/** The jobs of this attempt, those of one group together. */
export const lanes = (view: RunView): Lane[] => lanesOf(jobs(view), view.shards ?? [])

/** Whether a job ran or runs in this attempt. */
export const didRun = (j: JobView): boolean =>
  Boolean(j.started_at) && j.conclusion !== 'skipped' && !isKept(j)

export const isWaiting = (j: JobView): boolean => !j.started_at && j.status !== 'completed'

export const queueOf = (j: JobView, d: number): number =>
  j.conclusion === 'skipped' ? 0 : isWaiting(j) ? j.queue_s + d : j.queue_s

/** The time all jobs waited for a runner, with the seconds since the report for each one that still waits. */
export const totalQueue = (view: RunView, d: number): number =>
  view.analysis.totals.queue_s + d * jobs(view).filter(isWaiting).length

export const wallOf = (view: RunView, d: number): number =>
  view.run.status === 'completed' ? view.analysis.totals.wall_s || view.elapsed_s : view.elapsed_s + d

export const longestQueue = (view: RunView, d: number): number =>
  Math.max(0, ...jobs(view).map((j) => queueOf(j, d)))

export const shareOfRun = (j: JobView, wall: number, d: number): number =>
  wall > 0 && didRun(j) ? Math.min(100, (jobDuration(j, d) / wall) * 100) : 0

export type Look = { status: Status; conclusion?: Conclusion }

export const groupLook = (members: JobView[]): Look => {
  const failed = members.find((j) => isFailedConclusion(j.conclusion))
  if (failed) return { status: 'completed', conclusion: failed.conclusion ?? 'failure' }
  if (members.some((j) => j.status === 'in_progress')) return { status: 'in_progress' }
  if (members.some((j) => j.status !== 'completed')) return { status: 'queued' }
  if (members.some((j) => j.conclusion === 'cancelled'))
    return { status: 'completed', conclusion: 'cancelled' }
  if (members.every((j) => j.conclusion === 'skipped')) return { status: 'completed', conclusion: 'skipped' }
  return { status: 'completed', conclusion: 'success' }
}

export const isFailed = (j: JobView): boolean => isFailedConclusion(j.conclusion)

export type Resources = {
  samples: number
  cpuAvg: number
  cpuP95: number
  memPeak: number
  memPeakPct: number
  iowait: number
  psi: number
  psiOf: 'cpu' | 'memory' | 'io'
}

export const resources = (view: RunView): Resources | null => {
  const fps = jobs(view).flatMap((j) => (j.footprint && j.footprint.samples > 0 ? [j.footprint] : []))
  const samples = fps.reduce((n, f) => n + f.samples, 0)
  if (samples === 0) return null
  const weighted = (pick: (f: (typeof fps)[number]) => number): number =>
    fps.reduce((n, f) => n + pick(f) * f.samples, 0) / samples
  const peak = fps.reduce(
    (a, f) => (f.mem_peak > a.mem_peak ? f : a),
    fps[0] ?? { mem_peak: 0, mem_peak_pct: 0 },
  )
  const psis = [
    { v: Math.max(...fps.map((f) => f.psi_cpu_max)), k: 'cpu' as const },
    { v: Math.max(...fps.map((f) => f.psi_mem_max)), k: 'memory' as const },
    { v: Math.max(...fps.map((f) => f.psi_io_max)), k: 'io' as const },
  ]
  const worst = psis.reduce((a, p) => (p.v > a.v ? p : a), psis[0] ?? { v: 0, k: 'cpu' as const })
  return {
    samples,
    cpuAvg: weighted((f) => f.cpu_avg),
    cpuP95: Math.max(...fps.map((f) => f.cpu_p95)),
    memPeak: peak.mem_peak,
    memPeakPct: peak.mem_peak_pct,
    iowait: weighted((f) => f.iowait_avg),
    psi: worst.v,
    psiOf: worst.k,
  }
}

/** A job of the run by its id, also one that this attempt did not run again. */
export const jobOf = (view: RunView, id: number | null | undefined): JobView | undefined =>
  view.jobs?.find((j) => j.id === id)

/** The job that is open beside a list: the one asked for, else the one of this attempt that tells most. */
export const pickJob = (view: RunView, id: number | null | undefined): JobView | undefined => {
  const all = jobs(view)
  return (
    jobOf(view, id) ??
    all.find((j) => j.status === 'in_progress') ??
    all.find(isFailed) ??
    all.find((j) => j.critical) ??
    all[0]
  )
}
