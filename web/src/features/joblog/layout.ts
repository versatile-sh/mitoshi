import type { Annotation } from '../diagnosis/types'
import type { LogLine, ParsedLog } from './types'

export type Row =
  | { kind: 'head'; section: number }
  | { kind: 'line'; idx: number }
  | { kind: 'note'; idx: number; note: Annotation }
  | { kind: 'gap'; section: number }

export type Metrics = { cpl: number; lineH: number; headH: number; wrap: boolean }

export type Built = {
  rows: Row[]
  rowOfLine: Int32Array
  rowOfSection: Int32Array
}

export type RowsInput = {
  parsed: ParsedLog
  isOpen: (section: number) => boolean
  heads: boolean
  anchored: ReadonlyMap<number, Annotation[]>
  loose: readonly Annotation[]
}

/** What a note says, in one line of text. */
export const noteText = (a: Annotation): string => `${a.title ? `${a.title}. ` : ''}${a.message}`

/** The rows of a log from top to bottom: the notes about the whole job, then each step with its lines while it is open. */
export const buildRows = ({ parsed, isOpen, heads, anchored, loose }: RowsInput): Built => {
  const rows: Row[] = loose.map((note) => ({ kind: 'note', idx: -1, note }))
  const rowOfLine = new Int32Array(parsed.lines.length).fill(-1)
  const rowOfSection = new Int32Array(parsed.sections.length).fill(-1)
  for (const s of parsed.sections) {
    rowOfSection[s.index] = rows.length
    if (heads) rows.push({ kind: 'head', section: s.index })
    if (heads && !isOpen(s.index)) continue
    rows.push({ kind: 'gap', section: s.index })
    for (let i = s.from; i < s.to; i++) {
      rowOfLine[i] = rows.length
      rows.push({ kind: 'line', idx: i })
      for (const note of anchored.get(i) ?? []) rows.push({ kind: 'note', idx: i, note })
    }
    rows.push({ kind: 'gap', section: s.index })
  }
  return { rows, rowOfLine, rowOfSection }
}

/** Where a long line goes on in the next one: after the last space that fits, or in the middle of a word that is wider than the line. */
export const breaksOf = (text: string, cpl: number): number[] => {
  const out: number[] = []
  let from = 0
  while (text.length - from > cpl) {
    const space = text.lastIndexOf(' ', from + cpl)
    const whole = space > from && text.slice(from, space).trim() !== ''
    from = whole ? space + 1 : from + cpl
    if (from < text.length) out.push(from)
  }
  return out
}

const rowsHigh = (text: string, m: Metrics): number => (m.wrap ? breaksOf(text, m.cpl).length + 1 : 1)

export const rowHeight = (row: Row, lines: readonly LogLine[], m: Metrics): number => {
  if (row.kind === 'head') return m.headH
  if (row.kind === 'gap') return m.lineH / 4
  if (row.kind === 'line') return rowsHigh(lines[row.idx]?.text ?? '', m) * m.lineH
  return rowsHigh(noteText(row.note), m) * m.lineH + m.lineH / 2
}

export const offsetsOf = (rows: readonly Row[], lines: readonly LogLine[], m: Metrics): Float64Array => {
  const out = new Float64Array(rows.length + 1)
  rows.forEach((row, i) => {
    out[i + 1] = (out[i] ?? 0) + rowHeight(row, lines, m)
  })
  return out
}

export const rowAt = (offsets: Float64Array, y: number): number => {
  let lo = 0
  let hi = offsets.length - 2
  while (lo < hi) {
    const mid = (lo + hi) >> 1
    if ((offsets[mid + 1] ?? 0) <= y) lo = mid + 1
    else hi = mid
  }
  return Math.max(0, lo)
}

export type Part = { section: number; rows: number[] }

/** The rows in view, step by step, so that the head of a step can stay while its lines pass under it. */
export const partsOf = (built: Built, lines: readonly LogLine[], from: number, to: number): Part[] => {
  const parts: Part[] = []
  for (let i = from; i < to; i++) {
    const row = built.rows[i]
    if (!row) break
    const section = row.kind === 'head' || row.kind === 'gap' ? row.section : (lines[row.idx]?.section ?? -1)
    const last = parts.at(-1)
    if (last?.section === section) last.rows.push(i)
    else parts.push({ section, rows: [i] })
  }
  return parts
}

const firstLine = (text: string): string => text.split('\n')[0]?.trim() ?? ''

/** Puts each note under the line it is about; a note the log says itself is left out, one without a line stands above the log. */
export const anchorNotes = (
  lines: readonly LogLine[],
  annotations: readonly Annotation[],
): { anchored: Map<number, Annotation[]>; loose: Annotation[] } => {
  const anchored = new Map<number, Annotation[]>()
  const loose: Annotation[] = []
  for (const a of annotations) {
    const said = firstLine(a.message)
    if (said !== '' && lines.some((l) => l.text.includes(said))) continue
    const place = a.path ? (a.start_line ? `${a.path}:${a.start_line}` : a.path) : ''
    const at = place ? lines.findIndex((l) => l.text.includes(place)) : -1
    if (at < 0) loose.push(a)
    else anchored.set(at, [...(anchored.get(at) ?? []), a])
  }
  return { anchored, loose }
}

export const searchLines = (lines: readonly LogLine[], query: string): number[] => {
  const q = query.trim().toLowerCase()
  if (q.length < 2) return []
  const hits: number[] = []
  for (let i = 0; i < lines.length; i++) if ((lines[i]?.text.toLowerCase() ?? '').includes(q)) hits.push(i)
  return hits
}

/** The next entry of a sorted list after `here`, or before it; past the end it starts again. */
export const nextIn = (list: readonly number[], here: number, dir: 1 | -1): number =>
  dir === 1
    ? (list.find((x) => x > here) ?? list[0] ?? -1)
    : (list.findLast((x) => x < here) ?? list.at(-1) ?? -1)

export const bucketed = (ys: readonly number[], buckets: number): number[] => [
  ...new Set(ys.map((y) => Math.round(y * buckets))),
]
