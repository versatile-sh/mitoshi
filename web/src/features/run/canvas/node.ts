import type { RunCaches } from '../../performance/cacheUses'
import { groupLook, isFailed, isWaiting, jobDuration, queueOf } from '../derive'
import type { JobView } from '../../../model/types'
import { failedIn, WHOLE, type Face } from './fold'
import type { Flow, Size } from './layout'
import type { Box } from './plan'
import { cacheCount, cachesOfJob, drawnPieces, stripOf, type CacheCount, type Piece } from './strip'

const WIDTH = 264

const WIDE = 330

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

const LONGEST_NAME = { usual: 104, wide: 150 }

const LONG_WAIT_S = 60

/** What is worth saying about a node besides its time: how many jobs of a folded matrix failed, its restores, and a wait that was long; of a matrix, the longest of its waits. There is room for three of them: the hits give way. */
export type Notes = CacheCount & { failed: number; wait: number }

export const notesOf = (box: Face, caches: RunCaches | undefined, drift: number): Notes => {
  const longest = Math.max(0, ...box.legs.map((l) => queueOf(l.job, drift)))
  const wait = longest > LONG_WAIT_S ? longest : 0
  const failed = failedIn(box)
  const count = cacheCount(
    caches,
    box.legs.map((l) => l.job.id),
  )
  return { ...count, hit: failed > 0 && count.miss > 0 && wait > 0 ? 0 : count.hit, failed, wait }
}

export const hasNotes = ({ failed, hit, miss, wait }: Notes): boolean => failed + hit + miss + wait > 0

const mayTellMore = (job: JobView, caches: RunCaches | undefined): boolean =>
  job.status !== 'completed' ||
  (caches
    ? cachesOfJob(caches, job.id)?.state === 'pending'
    : (job.step_views ?? []).some((s) => s.kind === 'cache'))

/** Whether a node keeps a line for its notes: it has one, or one can still come, so that nothing moves when it does. */
export const keepsNotes = (box: Face, caches: RunCaches | undefined): boolean =>
  hasNotes(notesOf(box, caches, 0)) || box.legs.some((l) => mayTellMore(l.job, caches))

const SHAPE: Record<Flow, number> = { across: 1.6, down: 0.8 }

const longestName = ({ rows }: Face): number =>
  Math.max(14, Math.ceil(Math.max(0, ...rows.map((l) => l.name.length)) * 7.1) + 4)

const isWide = (box: Face): boolean =>
  box.fold === 'shut' || (box.fold === 'open' && longestName(box) > LONGEST_NAME.usual)

/** How wide a node is, or each column of an open matrix: a folded one needs the room for its number and the names of those that failed, an open one for long names. */
export const columnWidth = (box: Face): number => (isWide(box) ? WIDE : WIDTH)

const legColumns = (box: Face, flow: Flow): number =>
  box.rows.length <= WHOLE
    ? 1
    : Math.ceil(Math.sqrt((box.rows.length * LEG * SHAPE[flow]) / columnWidth(box)))

/** How wide the names of a matrix are drawn: as wide as the longest needs, and never so wide that the strips get lost. */
export const legNameWidth = (box: Face): number =>
  Math.min(LONGEST_NAME[isWide(box) ? 'wide' : 'usual'], longestName(box))

/** The room for the strip of a job: the width of its node, or what the names and the times of a matrix leave. */
export const stripRoom = (box: Face): number => {
  const inside = columnWidth(box) - EDGE * 2
  return box.rows.length === 0 ? inside : inside - LEG_ICON - LEG_TIME - LEG_GAP * 3 - legNameWidth(box)
}

/** How long the strip of one job of a matrix is, next to the longest of them. */
export const legWidth = (total: number, longest: number, room: number): number =>
  longest > 0 ? Math.max(LEAST_STRIP, (total / longest) * room) : LEAST_STRIP

/** The pieces a node draws for one of its jobs, as many as its strip has room for. */
export const nodePieces = (
  box: Face,
  job: JobView,
  caches: RunCaches | undefined,
  drift: number,
  longest = longestOf(box, drift),
): Piece[] => {
  const strip = stripOf(job, caches, drift)
  const room = stripRoom(box)
  return drawnPieces(strip, box.rows.length > 0 ? legWidth(strip.total, longest, room) : room)
}

const PACES = [1, 2, 5, 10, 30]

/** After how many seconds the strips of a node have moved enough to be seen: about a pixel of them. */
export const paceOf = (box: Face): number => PACES.find((s) => s >= longestOf(box, 0) / stripRoom(box)) ?? 30

/** The longest a job of the box takes, with what is still expected of one that runs. */
export const longestOf = (box: Box, drift: number): number =>
  Math.max(
    0,
    ...box.legs.map((l) => jobDuration(l.job, drift) + Math.max(0, (l.job.progress?.eta_s ?? 0) - drift)),
  )

/** The room a node takes. A folded matrix always has the line under its strip: far out its number stands there. A large open one takes as many columns as give it the shape of the screen. */
export const sizeOf = (box: Face, notes: boolean, flow: Flow = 'across'): Size => {
  const columns = legColumns(box, flow)
  return {
    id: box.id,
    width: columnWidth(box) * columns,
    height:
      box.rows.length === 0
        ? ONE + (notes || box.fold === 'shut' ? NOTES : 0)
        : HEAD + Math.ceil(box.rows.length / columns) * LEG + (notes ? FOOT : 0) + FRAME,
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

const longest = (all: readonly JobView[]): JobView | undefined =>
  all.toSorted((a, b) => b.duration_s - a.duration_s)[0]

/** The job that stands for a matrix, whose strip a folded one shows and which a click on its name opens: one that failed, else the longest of those that run, else one that waits, else the longest. */
export const speaker = (box: Box): JobView | undefined => {
  const all = box.legs.map((l) => l.job)
  return (
    all.find(isFailed) ??
    longest(all.filter((j) => j.status === 'in_progress')) ??
    all.find(isWaiting) ??
    longest(all)
  )
}

/** A name in two: what is cut first where the room is short, and its last word, which often is all that tells a job of a matrix from the next. */
export const splitName = (name: string): [start: string, end: string] => {
  const at = name.lastIndexOf(' ')
  return at > 0 ? [name.slice(0, at), name.slice(at + 1)] : ['', name]
}
