import type { RunSummary } from '../../model/types'
import { percentile } from '../trends/derive'

export type CommandGroup = {
  name: string
  runs: number
  finished: number
  failed: number
  p50: number | null
  latest: RunSummary
}

const failedOf = (r: RunSummary): boolean => r.conclusion === 'failure' || r.conclusion === 'timed_out'

/** Groups the runs of one local directory by the command name they were recorded under, most recent command first. */
export const groupCommands = (runs: RunSummary[]): CommandGroup[] => {
  const groups = new Map<string, RunSummary[]>()
  for (const r of runs) groups.set(r.workflow, [...(groups.get(r.workflow) ?? []), r])
  const out: CommandGroup[] = []
  for (const [name, list] of groups) {
    const latest = list.toSorted((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))[0]
    if (!latest) continue
    const done = list.filter(
      (r) => r.status === 'completed' && r.conclusion !== 'cancelled' && r.conclusion !== 'skipped',
    )
    out.push({
      name,
      runs: list.length,
      finished: done.length,
      failed: done.filter(failedOf).length,
      p50: percentile(
        done.map((r) => r.duration_s).toSorted((a, b) => a - b),
        50,
      ),
      latest,
    })
  }
  return out.toSorted((a, b) => Date.parse(b.latest.created_at) - Date.parse(a.latest.created_at))
}
