import { plural } from '../../../lib/format'
import { didRun, isKept, isWaiting } from '../derive'
import { notAgain } from '../kept'
import type { Box } from './plan'

const said = (...parts: string[]): string => parts.filter(Boolean).join(' ')

/** The one line beside the title: what went `wrong`, what still runs or waits, or else the jobs that set how long the run took; and how many jobs were not run again. */
export const headlineOf = (boxes: readonly Box[], wrong = ''): string => {
  const all = boxes.flatMap((b) =>
    b.legs.map((l) => ({ job: l.job, name: b.legs.length > 1 ? `${b.name} ${l.name}` : l.name })),
  )
  const again = notAgain(all.filter((l) => isKept(l.job)).length)
  const running = all.filter((l) => l.job.status === 'in_progress').length
  const waiting = all.filter((l) => isWaiting(l.job)).length
  if (running + waiting > 0) {
    const going = [
      running > 0 ? `${plural(running, 'job')} running` : '',
      waiting > 0 ? `${running > 0 ? waiting : plural(waiting, 'job')} waiting` : '',
    ]
    return said(wrong, `${going.filter(Boolean).join(', ')}${again ? '.' : ''}`, again)
  }
  const path = all
    .filter((l) => l.job.critical && didRun(l.job))
    .toSorted((a, b) => Date.parse(a.job.started_at ?? '') - Date.parse(b.job.started_at ?? ''))
  if (wrong || path.length < 2) return said(wrong, again)
  return said(again, `Longest path: ${path.map((l) => l.name).join(', then ')}`)
}
