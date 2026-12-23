import { stepLabel } from '../../../model/read'
import type { JobView } from '../../../model/types'
import type { JobRow } from '../chart'
import { foldedLines, type Entry, type Stop } from '../timeline'
import type { Piece, Strip, Tone } from './strip'

/** What is drawn on a timeline, each with a colour of its own, from the back to the front. */
export const INKS = [
  'rule',
  'now',
  'crit',
  'span',
  'wait',
  'left',
  'idle',
  'work',
  'part',
  'hit',
  'live',
  'miss',
  'fail',
] as const

export type InkTone = (typeof INKS)[number]

/** Everything a timeline has to draw, whatever the reader zoomed to: its rows, the strips of their jobs, the longest path. */
export type Scene = {
  entries: readonly Entry[]
  atFirst: readonly number[]
  strips: ReadonlyMap<number, Strip>
  path: readonly Stop[]
  span: number
  now: number | null
  waits: boolean
  picked: number | null
}

/** The scale of a drawing: pixels to a second, the second at the left edge, its width, the height of a plain row, what is free above the bars for a name, and one point of the screen. */
export type Plot = {
  px: number
  from: number
  width: number
  row: number
  above: number
  dot: number
}

/** The name of a step on its piece. */
export type Word = { x: number; y: number; width: number; tone: Tone; text: string }

/** A box of the drawing, in its pixels. */
export type Area = { x: number; y: number; width: number; height: number }

/** What a pointer can be on: a piece of a job, its wait for a runner, or a folded matrix where none of its jobs has anything. */
export type Hit = Area &
  (
    | { on: 'piece'; tone: Tone; job: JobView; piece: Piece }
    | { on: 'wait'; tone: 'wait'; job: JobView; seconds: number }
    | { on: 'group' }
  )

type Mark = Exclude<Hit, { on: 'group' }> | (Area & { on: 'line'; tone: InkTone })

const LEAST_WAIT_PX = 3

const REACH_PX = 4

const WORD_ROOM = 44

const WORD_PAD = 6

const WORD_BAR = 16

const LEAST_LINE = 3

const least: Partial<Record<Tone, number>> = { miss: 5, fail: 5 }

const isLoud = (tone: Tone): boolean => tone === 'miss' || tone === 'fail'

/** How high the bar of a job is in a row: all but a gap in a low one, about a third in a usual one, and enough for a name in a tall one. */
export const barHeight = (row: number): number =>
  Math.max(2, Math.min(Math.floor(row) - 1, row <= 40 ? 4 + row / 5 : 12 + (row - 40) / 2))

const loudHeight = (row: number): number =>
  Math.max(2, Math.min(Math.floor(row) - 1, barHeight(row) + 6 * Math.min(1, row / 40)))

const trim = (n: number): number => Math.round(n * 100) / 100

/** A box as a part of a path, with round corners when it is large enough to show them. */
export const boxPath = (x: number, y: number, width: number, height: number): string => {
  const w = trim(width)
  const h = trim(height)
  const r = h < 6 || w < 4 ? 0 : Math.min(3, 1 + h / 16)
  if (r === 0) return `M${trim(x)} ${trim(y)}h${w}v${h}h${-w}z`
  const [a, b, c] = [trim(r), trim(w - r * 2), trim(h - r * 2)]
  return `M${trim(x + r)} ${trim(y)}h${b}q${a} 0 ${a} ${a}v${c}q0 ${a} ${-a} ${a}h${-b}q${-a} 0 ${-a} ${-a}v${-c}q0 ${-a} ${a} ${-a}z`
}

/** Whether a job waited long enough for a runner to be seen at so many pixels to a second. */
export const waitShows = (row: JobRow, px: number): boolean =>
  (row.kind === 'ran' || row.kind === 'waiting') && (row.queueTo - row.queueFrom) * px >= LEAST_WAIT_PX

type PiecesOf = (job: number) => readonly Piece[]

type Tops = readonly number[]

const snapTo =
  (dot: number) =>
  (n: number): number =>
    Math.round(n / dot) * dot

const boxIn = (
  { px, from, width, dot }: Plot,
  time: { from: number; to: number },
  middle: number,
  high: number,
  thin = 1,
): Area | null => {
  const snap = snapTo(dot)
  const left = snap((time.from - from) * px)
  const right = Math.max(snap((time.to - from) * px) - 1, left + thin)
  if (right < 0 || left > width) return null
  const x = Math.max(left, -REACH_PX)
  const height = Math.max(dot, snap(high))
  return { x, y: snap(middle - height / 2), width: Math.min(right, width + REACH_PX) - x, height }
}

const bandOf = (tops: Tops, i: number, { row, above }: Plot): { top: number; height: number } => {
  const top = (tops[i] ?? 0) * row + above
  return { top, height: (tops[i + 1] ?? 0) * row - top }
}

const linesIn = ({ top, height }: { top: number; height: number }, jobs: number) => {
  const { edge, line, pitch, height: whole } = foldedLines(jobs)
  const scale = height / whole
  const bar = Math.max(1, Math.min(line * scale, pitch * scale - 1))
  return {
    pitch: pitch * scale,
    bar,
    loud: Math.max(bar, Math.min(5, height - 1)),
    middle: (k: number): number => top + (edge + (k + 0.5) * pitch) * scale,
    at: (y: number): number => Math.floor(((y - top) / scale - edge) / pitch),
  }
}

const marksIn = (scene: Scene, tops: Tops, i: number, plot: Plot, piecesOf: PiecesOf): Mark[] => {
  const entry = scene.entries[i]
  if (!entry) return []
  const { px, row, above } = plot
  const band = bandOf(tops, i, plot)
  const middle = band.top + (band.height - 1) / 2
  const marks: Mark[] = []
  const job = (r: JobRow, at: number, size: { bar: number; loud: number; wait: number }): void => {
    const waited = { from: r.queueFrom, to: r.queueTo }
    const wait = scene.waits && waitShows(r, px) ? boxIn(plot, waited, at, size.wait) : null
    if (wait) marks.push({ on: 'wait', tone: 'wait', job: r.job, seconds: waited.to - waited.from, ...wait })
    for (const piece of piecesOf(r.job.id)) {
      const from = r.runFrom + piece.from
      const high = isLoud(piece.tone) ? size.loud : size.bar
      const box = boxIn(plot, { from, to: from + piece.seconds }, at, high, least[piece.tone])
      if (box) marks.push({ on: 'piece', tone: piece.tone, job: r.job, piece, ...box })
    }
    const left = r.etaTo > r.runTo ? boxIn(plot, { from: r.runTo, to: r.etaTo }, at, size.bar) : null
    if (left) marks.push({ on: 'line', tone: 'left', ...left })
  }
  if (entry.type === 'job') {
    const free = row - above
    job(entry.row, middle, { bar: barHeight(free), loud: loudHeight(free), wait: row < 12 ? 1 : 2 })
  } else if (entry.type === 'step') {
    const piece = scene.strips.get(entry.job.id)?.pieces.find((p) => p.key === entry.bar.number)
    const tone = piece?.tone ?? 'work'
    const box = boxIn(plot, entry.bar, middle, barHeight(band.height), least[tone])
    if (box)
      marks.push(piece ? { on: 'piece', tone, job: entry.job, piece, ...box } : { on: 'line', tone, ...box })
  } else if (!entry.open) {
    const { bar, loud, middle: of } = linesIn(band, entry.rows.length)
    entry.rows.forEach((r, k) =>
      job(r, of(k), { bar: r.job.id === scene.picked ? loud : bar, loud, wait: 1 }),
    )
  } else {
    const span = entry.span ? boxIn(plot, entry.span, middle, 1) : null
    if (span) marks.push({ on: 'line', tone: 'span', ...span })
  }
  return marks
}

/** Some rows of a timeline as one path for each colour, so that hundreds of jobs cost as much to put on the screen as one, and the names that fit on their pieces. */
export const inkOf = (
  scene: Scene,
  tops: Tops,
  rows: { first: number; last: number },
  plot: Plot,
  piecesOf: PiecesOf,
): { paths: ReadonlyMap<InkTone, string>; words: Word[] } => {
  const { px, from, width, row, above, dot } = plot
  const paths = new Map<InkTone, string>()
  const words: Word[] = []
  const snap = snapTo(dot)
  const put = (tone: InkTone, x: number, y: number, w: number, h: number): void => {
    paths.set(tone, `${paths.get(tone) ?? ''}${boxPath(x, y, w, h)}`)
  }
  const named = barHeight(row - above) >= WORD_BAR
  for (let i = rows.first; i < rows.last; i++)
    for (const m of marksIn(scene, tops, i, plot, piecesOf)) {
      put(m.tone, m.x, m.y, m.width, m.height)
      if (!named || m.on !== 'piece' || scene.entries[i]?.type !== 'job') continue
      const [step] = m.piece.steps
      const left = Math.max(0, m.x)
      const room = Math.min(width, m.x + m.width) - left - WORD_PAD * 2
      if (!step || m.piece.steps.length > 1 || room < WORD_ROOM) continue
      const { text } = stepLabel(step.name)
      words.push({ x: left + WORD_PAD, y: snap(m.y + m.height / 2), width: room, tone: m.tone, text })
    }

  const xOf = (at: number): number => (at - from) * px
  const under = (i: number): number => {
    const height = ((tops[i + 1] ?? 0) - (tops[i] ?? 0)) * row
    return snap((tops[i + 1] ?? 0) * row - 1.5 - Math.min(4, height * 0.15))
  }
  scene.path.forEach((stop, i) => {
    const y = under(stop.row)
    const left = Math.max(-REACH_PX, snap(xOf(stop.from)))
    const right = Math.min(width + REACH_PX, snap(xOf(stop.to)) + 1)
    if (right > left) put('crit', left, y, right - left, 1)
    const before = scene.path[i - 1]
    if (!before || before.row === stop.row || above > 0) return
    const other = under(before.row)
    put('crit', snap(xOf(before.to)), Math.min(y, other), 1, Math.abs(y - other) + 1)
  })
  return { paths, words }
}

const isThing = (m: Mark): m is Exclude<Mark, { on: 'line' }> => m.on !== 'line'

/** What is under a point of row `i`: the nearest piece, a failure or a miss before the others. In a folded matrix it is one of the job whose line is there, while the lines are far enough apart to tell. */
export const hitIn = (
  scene: Scene,
  tops: Tops,
  i: number,
  at: { x: number; y: number },
  plot: Plot,
  piecesOf: PiecesOf,
): Hit | null => {
  const entry = scene.entries[i]
  const band = bandOf(tops, i, plot)
  if (!entry || at.y < band.top) return null
  const far = (m: Area): number => Math.max(m.x - at.x, at.x - m.x - m.width, 0)
  const weigh = (h: Hit): number => far(h) - (h.on === 'piece' && isLoud(h.tone) ? 1.5 : 0)
  const things = marksIn(scene, tops, i, plot, piecesOf).filter(isThing)
  const nearest = (hits: readonly Hit[]): Hit | null => {
    const best = hits.reduce<Hit | null>((a, b) => (a && weigh(a) <= weigh(b) ? a : b), null)
    return best && far(best) <= REACH_PX ? best : null
  }
  if (entry.type !== 'group') return nearest(things)
  if (entry.open || !entry.span) return null
  const lines = linesIn(band, entry.rows.length)
  const leg = lines.pitch < LEAST_LINE ? undefined : entry.rows[lines.at(at.y)]?.job
  const box = boxIn(plot, entry.span, band.top + band.height / 2, band.height)
  return (
    (leg ? nearest(things.filter((h) => h.job === leg)) : null) ??
    (box ? nearest([{ on: 'group', ...box }]) : null)
  )
}

/** Where a piece is drawn in row `i` now, for the line around it while its menu is open; null once it is no longer there. */
export const boxOfPiece = (
  scene: Scene,
  tops: Tops,
  i: number,
  piece: { job: number; key: number },
  plot: Plot,
  piecesOf: PiecesOf,
): Area | null =>
  marksIn(scene, tops, i, plot, piecesOf).find(
    (m) => m.on === 'piece' && m.job.id === piece.job && m.piece.key === piece.key,
  ) ?? null
