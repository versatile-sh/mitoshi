import { mean } from '../../lib/stats'
import { isFailedConclusion } from '../../model/conclusion'
import type { Conclusion, JobView, RunView, Status, StepView } from '../../model/types'

export const STALE_CAP_S = 60

export const drift = (view: RunView, now: number): number => {
  if (view.run.status === 'completed') return 0
  return Math.min(STALE_CAP_S, Math.max(0, (now - Date.parse(view.at)) / 1000))
}

export const jobs = (view: RunView): JobView[] => view.jobs ?? []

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

export const lanes = (view: RunView): Lane[] => {
  const byGroup = new Map<string, JobView[]>()
  const order: string[] = []
  for (const j of jobs(view)) {
    const key = j.group || `job:${j.id}`
    if (!byGroup.has(key)) {
      byGroup.set(key, [])
      order.push(key)
    }
    byGroup.get(key)?.push(j)
  }
  const shards = new Map((view.shards ?? []).map((s) => [s.group, s]))
  return order.map((key) => {
    const js = (byGroup.get(key) ?? []).toSorted((a, b) => (a.index ?? 0) - (b.index ?? 0))
    const set = shards.get(key)
    const label = key.startsWith('job:') ? (js[0]?.name ?? key) : key
    return set ? { key, label, ratio: set.ratio, balanced: set.balanced, jobs: js } : { key, label, jobs: js }
  })
}

export const didRun = (j: JobView): boolean => Boolean(j.started_at) && j.conclusion !== 'skipped'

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

export const pickJob = (view: RunView, id: number | null | undefined): JobView | undefined => {
  const all = jobs(view)
  return (
    all.find((j) => j.id === id) ??
    all.find((j) => j.status === 'in_progress') ??
    all.find(isFailed) ??
    all.find((j) => j.critical) ??
    all[0]
  )
}
