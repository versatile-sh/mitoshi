import type { JobView, RunView, StepView } from '../../model/types'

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
  const sum = js.reduce((n, j) => n + (j.status === 'completed' ? 100 : j.progress ? j.progress.pct : 0), 0)
  return Math.min(99, sum / js.length)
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

export const runSpan = (view: RunView, d: number): number =>
  Math.max(
    1,
    ...jobs(view).map(
      (j) =>
        j.offset_s +
        j.queue_s +
        jobDuration(j, d) +
        (j.status === 'in_progress' && j.progress ? j.progress.eta_s : 0),
    ),
  )
