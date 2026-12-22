import type { RunCaches } from '../../performance/cacheUses'
import { groupLook, isFailed, isWaiting, jobDuration, queueOf } from '../derive'
import type { JobView } from '../../../model/types'
import type { Size } from './layout'
import type { Box } from './plan'
import { cacheCount } from './strip'

export const NODE_WIDTH = 264

export const HEAD = 34

export const LEG = 21

const ONE = 52

const NOTES = 22

const FOOT = 9

const MOST_LEGS = 16

const LONG_WAIT_S = 60

/** What is worth saying about a job besides its time; all zero when nothing is. */
export type Notes = { hit: number; miss: number; wait: number }

export const notesOf = (job: JobView, caches: RunCaches | undefined, drift: number): Notes => {
  const wait = queueOf(job, drift)
  return { ...cacheCount(caches, job.id), wait: wait > LONG_WAIT_S ? wait : 0 }
}

/** Whether a node keeps a line for its notes: it has one, or it still runs a step that will tell about a cache. */
export const hasNotes = (job: JobView, notes: Notes): boolean =>
  notes.hit + notes.miss + notes.wait > 0 ||
  (job.status !== 'completed' && (job.step_views ?? []).some((s) => s.kind === 'cache'))

/** How many columns the jobs of a matrix take, so that a big one stays wider than tall. */
export const legColumns = (legs: number): number =>
  legs <= MOST_LEGS ? 1 : Math.ceil(Math.sqrt((legs * LEG * 1.6) / NODE_WIDTH))

export const sizeOf = (box: Box, notes: boolean): Size => {
  if (box.legs.length === 1) return { id: box.id, width: NODE_WIDTH, height: ONE + (notes ? NOTES : 0) }
  const columns = legColumns(box.legs.length)
  return {
    id: box.id,
    width: NODE_WIDTH * columns,
    height: HEAD + Math.ceil(box.legs.length / columns) * LEG + FOOT,
  }
}

/** The time a node shows: of a matrix, that of its longest job. */
export const spentOf = (box: Box, drift: number): number =>
  Math.max(0, ...box.legs.map((l) => jobDuration(l.job, drift)))

export type NodeState = 'failed' | 'live' | 'waiting' | 'skipped' | 'done'

export const stateOf = (box: Box): NodeState => {
  const look = groupLook(box.legs.map((l) => l.job))
  if (box.legs.some((l) => isFailed(l.job))) return 'failed'
  if (look.status === 'in_progress') return 'live'
  if (look.status !== 'completed') return 'waiting'
  return look.conclusion === 'skipped' ? 'skipped' : 'done'
}

/** The job a click on the name of a matrix opens: one that failed, else one that runs, else the longest. */
export const speaker = (box: Box): JobView | undefined => {
  const all = box.legs.map((l) => l.job)
  return (
    all.find(isFailed) ??
    all.find((j) => j.status === 'in_progress') ??
    all.find(isWaiting) ??
    all.toSorted((a, b) => b.duration_s - a.duration_s)[0]
  )
}
