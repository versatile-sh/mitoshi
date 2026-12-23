import { textWidth } from '../../../lib/chart/textWidth'
import { duration } from '../../../lib/format'
import { stepLabel } from '../../../model/read'
import type { JobView } from '../../../model/types'
import type { JobRow } from '../chart'
import type { Area, Mark } from './ink'
import { failedStep, type Piece, type Tone } from './strip'

/** Words of the drawing, the left edge and the middle of their line: the name of a step on its piece, or beside the bars how long a job waited, why it did not do its work, or the step that is broken. */
export type Word = {
  x: number
  y: number
  width: number
  tone: Tone | 'wait' | 'why' | 'broken'
  text: string
}

type Line = { from: number; to: number }

type Placed = { x: number; width: number; text: string }

const FONT = "11px 'Noto Sans'"

const LEAST = 44

const PAD = 6

const STUB = 10

const LONG_ENOUGH = 24

const SIDE = 16

/** From how many seconds on a wait is worth a word at any scale. */
export const LONG_WAIT_S = 30

const LEAST_BESIDE = 90

/** Half the height of the line a word stands in. */
export const HALF = 9

const widthOf = (text: string): number => Math.ceil(textWidth(text, FONT)) + 1

/** What a job waits or waited for. */
export const causeOfWait = ({ status }: JobView): string =>
  status === 'waiting' ? 'for approval' : status === 'pending' ? 'for its turn' : 'for a runner'

const waitTexts = (job: JobView, seconds: number): readonly string[] => {
  const waited = `${duration(seconds)} waiting`
  return [`${waited} ${causeOfWait(job)}`, waited]
}

const firstThatFits = (texts: readonly string[], room: number): { text: string; width: number } | null => {
  for (const text of texts) {
    const width = widthOf(text)
    if (width <= room) return { text, width }
  }
  return null
}

const inside = ({ from, to }: Line, texts: readonly string[]): Placed | null => {
  const found = firstThatFits(texts, to - from - (STUB + PAD) * 2)
  return found && { ...found, x: from + STUB + PAD }
}

const endingAt = (end: number, texts: readonly string[]): Placed | null => {
  const found = firstThatFits(texts, end)
  return found && { ...found, x: end - found.width }
}

const beginningAt = (start: number, texts: readonly string[], end: number): Placed | null => {
  const found = firstThatFits(texts, end - start)
  return found && { ...found, x: start }
}

type Told = { at: Placed; gap: Line | null }

const besideWait = (line: Line, texts: readonly string[]): Told | null => {
  const within = inside(line, texts)
  if (within) return { at: within, gap: { from: within.x - PAD, to: within.x + within.width + PAD } }
  const before = endingAt(line.from - PAD, texts)
  return before && { at: before, gap: null }
}

const cutAt = (start: number, text: string, end: number): Placed | null =>
  end - start < LEAST_BESIDE ? null : { text, x: start, width: Math.min(widthOf(text), end - start) }

type Place = { width: number; y: number; snap: (n: number) => number }

const nameOn = ({ steps }: Piece, width: number): string => {
  const [step, more] = steps
  return step && !more && width - PAD * 2 >= LEAST ? stepLabel(step.name).text : ''
}

/** The names of the steps that have the room for it on a strip of so many pixels, by piece; `left` is the time it still leaves open. */
export const namesOn = (
  pieces: readonly Piece[],
  left: number,
  room: number,
): ReadonlyMap<number, string> => {
  const all = Math.max(
    1,
    pieces.reduce((n, p) => n + p.seconds, left),
  )
  return new Map(pieces.map((p) => [p.key, nameOn(p, (p.seconds / all) * room)]))
}

const onPieces = (marks: readonly Mark[], { width, snap }: Place): Word[] =>
  marks.flatMap((m) => {
    if (m.on !== 'piece') return []
    const from = Math.max(0, m.x)
    const room = Math.min(width, m.x + m.width) - from
    const text = nameOn(m.piece, room)
    if (!text) return []
    return [{ x: from + PAD, y: snap(m.y + m.height / 2), width: room - PAD * 2, tone: m.tone, text }]
  })

const brokenIn = (job: JobView, words: readonly Word[]): string => {
  const step = words.some((w) => w.tone === 'fail') ? undefined : failedStep(job)
  return step ? `${stepLabel(step.name).text} failed` : ''
}

/** The words in the row of one job. Those of its wait stand in the line of the wait, which leaves `gap` free for them, or before it where it is too short; why it did not do its work stands before all it has, or at the left where it has nothing; the step that broke it stands behind, where its own piece is too narrow to name it. */
export const wordsOfRow = (
  row: JobRow,
  marks: readonly Mark[],
  why: string | undefined,
  place: Place,
): { words: Word[]; gap: Line | null } => {
  const { width, y } = place
  const words = onPieces(marks, place)
  const [first] = marks
  const last = marks.at(-1)
  let start = first?.x ?? 0
  let gap: Line | null = null
  if (first?.on === 'wait' && (first.width >= LONG_ENOUGH || first.seconds >= LONG_WAIT_S)) {
    const line = { from: Math.max(0, first.x), to: Math.min(width, first.x + first.width) }
    const told =
      besideWait(line, waitTexts(first.job, first.seconds)) ?? besideWait(line, [duration(first.seconds)])
    if (told) words.push({ ...told.at, y, tone: 'wait' })
    if (told && !told.gap) start = told.at.x - PAD
    gap = told?.gap ?? null
  }
  const before = start - PAD
  const behind = last ? last.x + last.width + PAD : SIDE
  const end = width - PAD
  if (why) {
    const at = last
      ? (endingAt(before, [why]) ?? beginningAt(behind, [why], end))
      : row.kind === 'ran'
        ? null
        : cutAt(behind, why, end)
    if (at) words.push({ ...at, y, tone: 'why' })
    return { words, gap }
  }
  const broken = last ? brokenIn(row.job, words) : ''
  const at = broken
    ? (beginningAt(behind, [broken], end) ?? endingAt(before, [broken]) ?? cutAt(behind, broken, end))
    : null
  if (at) words.push({ ...at, y, tone: 'broken' })
  return { words, gap }
}

const isBeside = ({ tone }: Word): boolean => tone === 'wait' || tone === 'why' || tone === 'broken'

/** The words beside the bars that a point is on. */
export const wordAt = (words: readonly Word[], at: { x: number; y: number }): Word | undefined =>
  words.find((w) => isBeside(w) && Math.abs(at.y - w.y) <= HALF && at.x >= w.x && at.x <= w.x + w.width)

/** The box of some words. */
export const areaOf = ({ x, y, width }: Word): Area => ({ x, y: y - HALF, width, height: HALF * 2 })

/** An upright line in the parts that no words stand in. */
export const linePast = (x: number, { from, to }: Line, words: readonly Word[]): Line[] => {
  const parts: Line[] = []
  let at = from
  for (const w of words
    .filter((o) => isBeside(o) && x > o.x - PAD && x < o.x + o.width + PAD)
    .toSorted((a, b) => a.y - b.y)) {
    if (w.y + HALF <= at || w.y - HALF >= to) continue
    if (w.y - HALF > at) parts.push({ from: at, to: w.y - HALF })
    at = w.y + HALF
  }
  if (at < to) parts.push({ from: at, to })
  return parts
}
