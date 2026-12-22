import { stepLabel } from '../../../model/read'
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

/** What a pointer is on: a piece of a job, its wait for a runner, or the lines of a folded matrix; with its left and right edge. */
export type Hit = { left: number; right: number } & (
  | { on: 'piece'; job: number; piece: Piece }
  | { on: 'wait'; row: JobRow }
  | { on: 'group' }
)

const LEAST_WAIT_PX = 3

const REACH_PX = 4

const WORD_ROOM = 44

const WORD_PAD = 6

const WORD_BAR = 16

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

/** Some rows of a timeline as one path for each colour, so that hundreds of jobs cost as much to put on the screen as one, and the names that fit on their pieces. */
export const inkOf = (
  scene: Scene,
  tops: readonly number[],
  rows: { first: number; last: number },
  plot: Plot,
  piecesOf: PiecesOf,
): { paths: ReadonlyMap<InkTone, string>; words: Word[] } => {
  const { px, from, width, row, above, dot } = plot
  const paths = new Map<InkTone, string>()
  const words: Word[] = []
  const snap = (n: number): number => Math.round(n / dot) * dot
  const xOf = (at: number): number => (at - from) * px
  const put = (tone: InkTone, x: number, y: number, w: number, h: number): void => {
    paths.set(tone, `${paths.get(tone) ?? ''}${boxPath(x, y, w, h)}`)
  }
  const bar = (tone: InkTone, a: number, b: number, middle: number, height: number, thin = 1) => {
    const left = snap(xOf(a))
    const right = Math.max(snap(xOf(b)) - 1, left + thin)
    if (right < 0 || left > width) return null
    const x = Math.max(left, -REACH_PX)
    const end = Math.min(right, width + REACH_PX)
    const h = Math.max(dot, snap(height))
    put(tone, x, snap(middle - h / 2), end - x, h)
    return { left: Math.max(0, x), right: Math.min(width, end) }
  }
  const job = (r: JobRow, middle: number, size: { bar: number; loud: number; wait: number }): void => {
    if (scene.waits && waitShows(r, px)) bar('wait', r.queueFrom, r.queueTo, middle, size.wait)
    for (const p of piecesOf(r.job.id)) {
      const start = r.runFrom + p.from
      const height = isLoud(p.tone) ? size.loud : size.bar
      const seen = bar(p.tone, start, start + p.seconds, middle, height, least[p.tone])
      const [step] = p.steps
      if (!seen || size.bar < WORD_BAR || p.steps.length !== 1 || !step) continue
      const room = seen.right - seen.left - WORD_PAD * 2
      if (room >= WORD_ROOM)
        words.push({
          x: seen.left + WORD_PAD,
          y: snap(middle),
          width: room,
          tone: p.tone,
          text: stepLabel(step.name).text,
        })
    }
    if (r.etaTo > r.runTo) bar('left', r.runTo, r.etaTo, middle, size.bar)
  }

  const usual = { bar: barHeight(row - above), loud: loudHeight(row - above), wait: row < 12 ? 1 : 2 }
  for (let i = rows.first; i < rows.last; i++) {
    const entry = scene.entries[i]
    if (!entry) continue
    const top = (tops[i] ?? 0) * row + above
    const height = (tops[i + 1] ?? 0) * row - top
    const middle = top + (height - 1) / 2
    if (entry.type === 'job') job(entry.row, middle, usual)
    else if (entry.type === 'step') {
      const piece = scene.strips.get(entry.job.id)?.pieces.find((p) => p.key === entry.bar.number)
      const tone = piece?.tone ?? 'work'
      bar(tone, entry.bar.from, entry.bar.to, middle, barHeight(height), least[tone])
    } else if (!entry.open) {
      const lines = foldedLines(entry.rows.length)
      const scale = height / lines.height
      const line = Math.max(1, Math.min(lines.line * scale, lines.pitch * scale - 1))
      const loud = Math.max(line, Math.min(5, height - 1))
      entry.rows.forEach((r, k) => {
        const at = top + (lines.edge + (k + 0.5) * lines.pitch) * scale
        job(r, at, { bar: r.job.id === scene.picked ? loud : line, loud, wait: 1 })
      })
    } else if (entry.span) bar('span', entry.span.from, entry.span.to, middle, 1)
  }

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

/** What is under the pointer in one row, so many pixels from the left edge: the nearest piece, a failure or a miss before the others. */
export const hitIn = (scene: Scene, entry: Entry, x: number, plot: Plot, piecesOf: PiecesOf): Hit | null => {
  const { px, from, width } = plot
  const edges = (a: number, b: number, thin = 1): { left: number; right: number } => {
    const left = (a - from) * px
    return { left: Math.max(0, left), right: Math.min(width, Math.max(left + thin, (b - from) * px)) }
  }
  const far = (e: { left: number; right: number }): number => Math.max(e.left - x, x - e.right, 0)
  if (entry.type === 'group') {
    if (entry.open || !entry.span) return null
    const at = edges(entry.span.from, entry.span.to)
    return far(at) <= REACH_PX ? { on: 'group', ...at } : null
  }
  if (entry.type === 'step') {
    const piece = scene.strips.get(entry.job.id)?.pieces.find((p) => p.key === entry.bar.number)
    const at = edges(entry.bar.from, entry.bar.to)
    return piece && far(at) <= REACH_PX ? { on: 'piece', job: entry.job.id, piece, ...at } : null
  }
  const { row } = entry
  const hits = piecesOf(entry.job.id).map((piece): Hit => {
    const start = row.runFrom + piece.from
    const { left, right } = edges(start, start + piece.seconds, least[piece.tone])
    return { on: 'piece', job: entry.job.id, piece, left, right }
  })
  if (scene.waits && waitShows(row, px)) hits.push({ on: 'wait', row, ...edges(row.queueFrom, row.queueTo) })
  const weigh = (h: Hit): number => far(h) - (h.on === 'piece' && isLoud(h.piece.tone) ? 1.5 : 0)
  const best = hits.reduce<Hit | null>((a, b) => (a && weigh(a) <= weigh(b) ? a : b), null)
  return best && far(best) <= REACH_PX ? best : null
}
