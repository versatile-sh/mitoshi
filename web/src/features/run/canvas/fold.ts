import { isFailed } from '../derive'
import type { Box, Leg } from './plan'
import { EACH } from './useFilling'

/** The most jobs a matrix shows one by one without being asked. */
export const WHOLE = 16

/** The most failed jobs a folded matrix shows. */
export const FEW = 8

/** A box as the canvas draws it. `fold` says whether a matrix too large to show every job is open, null for any other box; `rows` are the jobs with a row of their own: none for a single job, nor for a folded matrix in which nothing failed; `why` it did not do its work, where that is known. */
export type Face = Box & { fold: 'open' | 'shut' | null; rows: readonly Leg[]; why: string }

const failed = ({ legs }: Box): Leg[] => legs.filter((l) => isFailed(l.job))

const rowsOf = (box: Box, fold: Face['fold']): readonly Leg[] => {
  if (box.legs.length === 1) return []
  return fold === 'shut' ? failed(box).slice(0, FEW) : box.legs
}

export const faceOf = (box: Box, open: boolean, why = ''): Face => {
  const fold = box.legs.length <= WHOLE ? null : open ? 'open' : 'shut'
  return { ...box, fold, rows: rowsOf(box, fold), why }
}

/** How many jobs of a folded matrix failed; none to tell of a box that shows all its jobs. */
export const failedIn = (face: Face): number => (face.fold === 'shut' ? failed(face).length : 0)

const stripsOf = ({ rows }: Face): number => Math.min(EACH, Math.max(1, rows.length))

/** How many strips the nodes draw together: one for each row, and one for a node without rows; of a large open matrix only the first, since it fills itself and what stands after it need not wait. */
export const stripsIn = (faces: readonly Face[]): number => faces.reduce((n, f) => n + stripsOf(f), 0)

/** How many of the nodes hold the first so many strips. */
export const nodesWith = (faces: readonly Face[], strips: number): number => {
  let seen = 0
  const last = faces.findIndex((f) => (seen += stripsOf(f)) >= strips)
  return last < 0 ? faces.length : last + 1
}
