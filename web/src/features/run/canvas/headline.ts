import { plural } from '../../../lib/format'
import { didRun, isWaiting } from '../derive'
import type { Box } from './plan'

/** The one line beside the title: what still runs or waits, or the jobs that set how long the run took. */
export const headlineOf = (boxes: readonly Box[]): string => {
  const all = boxes.flatMap((b) =>
    b.legs.map((l) => ({ job: l.job, name: b.legs.length > 1 ? `${b.name} ${l.name}` : l.name })),
  )
  const running = all.filter((l) => l.job.status === 'in_progress').length
  const waiting = all.filter((l) => isWaiting(l.job)).length
  if (running + waiting > 0)
    return [
      running > 0 ? `${plural(running, 'job')} running` : '',
      waiting > 0 ? `${running > 0 ? waiting : plural(waiting, 'job')} waiting` : '',
    ]
      .filter(Boolean)
      .join(', ')
  const path = all
    .filter((l) => l.job.critical && didRun(l.job))
    .toSorted((a, b) => Date.parse(a.job.started_at ?? '') - Date.parse(b.job.started_at ?? ''))
  return path.length < 2 ? '' : `Longest path: ${path.map((l) => l.name).join(', then ')}`
}
