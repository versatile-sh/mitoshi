import type { RunCaches } from '../../performance/cacheUses'
import { groupLook, isFailed, isWaiting, jobDuration, queueOf } from '../derive'
import type { JobView } from '../../../model/types'
import type { Flow, Size } from './layout'
import type { Box } from './plan'
import { cacheCount, drawnPieces, stripOf, type CacheCount, type Piece } from './strip'

export const NODE_WIDTH = 264

export const HEAD = 34

export const LEG = 22

const EDGE = 11

const LEG_TIME = 52

const LEG_GAP = 6

const LEG_ICON = 13

const LEAST_STRIP = 12

const ONE = 52

const NOTES = 22

/** The room under the last job of a matrix for its notes, with the line above them. */
export const FOOT = 28

const FRAME = 2

const MOST_LEGS = 16

const LONG_WAIT_S = 60

/** What is worth saying about a node besides its time: its restores, and a wait that was long; of a matrix, the longest of its waits. */
export type Notes = CacheCount & { wait: number }

export const notesOf = (box: Box, caches: RunCaches | undefined, drift: number): Notes => {
  const wait = Math.max(0, ...box.legs.map((l) => queueOf(l.job, drift)))
  return {
    ...cacheCount(
      caches,
      box.legs.map((l) => l.job.id),
    ),
    wait: wait > LONG_WAIT_S ? wait : 0,
  }
}

export const hasNotes = ({ hit, miss, wait }: Notes): boolean => hit + miss + wait > 0

const mayTellMore = (job: JobView, caches: RunCaches | undefined): boolean =>
  job.status !== 'completed' ||
  (caches
    ? caches.jobs.find((j) => j.jobId === job.id)?.state === 'pending'
    : (job.step_views ?? []).some((s) => s.kind === 'cache'))

/** Whether a node keeps a line for its notes: it has one, or one can still come, so that nothing moves when it does. */
export const keepsNotes = (box: Box, caches: RunCaches | undefined): boolean =>
  hasNotes(notesOf(box, caches, 0)) || box.legs.some((l) => mayTellMore(l.job, caches))

const SHAPE: Record<Flow, number> = { across: 1.6, down: 0.8 }

/** How many columns the jobs of a matrix take, so that a big one keeps the shape of the screen. */
export const legColumns = (legs: number, flow: Flow = 'across'): number =>
  legs <= MOST_LEGS ? 1 : Math.ceil(Math.sqrt((legs * LEG * SHAPE[flow]) / NODE_WIDTH))

/** How wide the names of a matrix are drawn: as wide as the longest needs, and never so wide that the strips get lost. */
export const legNameWidth = (box: Box): number =>
  Math.min(104, Math.max(14, Math.ceil(Math.max(...box.legs.map((l) => l.name.length)) * 7.1) + 4))

/** The room for the strip of a job: the width of its node, or what the names and the times of a matrix leave. */
export const stripRoom = (box: Box): number =>
  box.legs.length === 1
    ? NODE_WIDTH - EDGE * 2
    : NODE_WIDTH - EDGE * 2 - LEG_ICON - LEG_TIME - LEG_GAP * 3 - legNameWidth(box)

/** How long the strip of one job of a matrix is, next to the longest of them. */
export const legWidth = (total: number, longest: number, room: number): number =>
  longest > 0 ? Math.max(LEAST_STRIP, (total / longest) * room) : LEAST_STRIP

/** The pieces a node draws for one of its jobs, as many as its strip has room for. */
export const nodePieces = (
  box: Box,
  job: JobView,
  caches: RunCaches | undefined,
  drift: number,
  longest = longestOf(box, drift),
): Piece[] => {
  const strip = stripOf(job, caches, drift)
  const room = stripRoom(box)
  return drawnPieces(strip, box.legs.length > 1 ? legWidth(strip.total, longest, room) : room)
}

const PACES = [1, 2, 5, 10, 30]

/** After how many seconds the strips of a node have moved enough to be seen: about a pixel of them. */
export const paceOf = (box: Box): number => PACES.find((s) => s >= longestOf(box, 0) / stripRoom(box)) ?? 30

/** The longest a job of the box takes, with what is still expected of one that runs. */
export const longestOf = (box: Box, drift: number): number =>
  Math.max(
    0,
    ...box.legs.map((l) => jobDuration(l.job, drift) + Math.max(0, (l.job.progress?.eta_s ?? 0) - drift)),
  )

export const sizeOf = (box: Box, notes: boolean, flow: Flow = 'across'): Size => {
  if (box.legs.length === 1) return { id: box.id, width: NODE_WIDTH, height: ONE + (notes ? NOTES : 0) }
  const columns = legColumns(box.legs.length, flow)
  return {
    id: box.id,
    width: NODE_WIDTH * columns,
    height: HEAD + Math.ceil(box.legs.length / columns) * LEG + (notes ? FOOT : 0) + FRAME,
  }
}

/** The time a node shows: of a matrix, that of its longest job. */
export const spentOf = (box: Box, drift: number): number =>
  Math.max(0, ...box.legs.map((l) => jobDuration(l.job, drift)))

/** Whether a job of the box runs now, also next to one that already failed. */
export const isMoving = (box: Box): boolean => box.legs.some((l) => l.job.status === 'in_progress')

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
