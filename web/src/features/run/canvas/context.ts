import { inRun, type RunKey } from '../../context/target'
import type { Entry } from '../timeline'
import type { Hit } from './ink'
import { stepOfPiece, type Piece } from './strip'

/** The step of a piece as `data-context` takes it, for the menu of the right button; nothing when it stands for several. */
export const contextOfPiece = (p: Piece, job: number, run?: RunKey): string | undefined => {
  const step = stepOfPiece(p)
  return step === undefined ? undefined : inRun({ job, step }, run)
}

/** What the menu on a row of the timeline is about: its job or its step. A matrix has no menu of its own, as in the list of the jobs. */
export const contextOfRow = (entry: Entry, run: RunKey): string | undefined => {
  switch (entry.type) {
    case 'group':
      return undefined
    case 'job':
      return inRun({ job: entry.job.id }, run)
    default:
      return inRun({ job: entry.job.id, step: entry.bar.number }, run)
  }
}

/** What the menu is about on something that is drawn there: the step of a piece, else the job. */
export const contextOfHit = (hit: Hit, run: RunKey): string | undefined => {
  if (hit.on === 'group') return undefined
  const step = hit.on === 'piece' ? contextOfPiece(hit.piece, hit.job.id, run) : undefined
  return step ?? inRun({ job: hit.job.id }, run)
}
