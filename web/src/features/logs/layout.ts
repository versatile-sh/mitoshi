import type { Annotation } from '../diagnosis/types'
import type { LogLine, ParsedLog } from './types'

export type Row =
  | { kind: 'head'; section: number }
  | { kind: 'line'; idx: number }
  | { kind: 'note'; idx: number; note: Annotation }

export type Metrics = { cpl: number; lineH: number; headH: number; wrap: boolean }

export type Built = {
  rows: Row[]
  rowOfLine: Int32Array
  rowOfSection: Int32Array
}

export const noteText = (a: Annotation): string => `${a.level}: ${a.title ? `${a.title}. ` : ''}${a.message}`

export const buildRows = (
  parsed: ParsedLog,
  isOpen: (section: number) => boolean,
  notes: ReadonlyMap<number, Annotation[]>,
): Built => {
  const rows: Row[] = []
  const rowOfLine = new Int32Array(parsed.lines.length).fill(-1)
  const rowOfSection = new Int32Array(parsed.sections.length).fill(-1)
  for (const s of parsed.sections) {
    rowOfSection[s.index] = rows.length
    rows.push({ kind: 'head', section: s.index })
    if (!isOpen(s.index)) continue
    for (let i = s.from; i < s.to; i++) {
      rowOfLine[i] = rows.length
      rows.push({ kind: 'line', idx: i })
      for (const note of notes.get(i) ?? []) rows.push({ kind: 'note', idx: i, note })
    }
  }
  return { rows, rowOfLine, rowOfSection }
}

const wrapped = (len: number, m: Metrics): number => Math.max(1, Math.ceil(len / m.cpl))

export const rowHeight = (row: Row, lines: readonly LogLine[], m: Metrics): number => {
  if (row.kind === 'head') return m.headH
  if (row.kind === 'line') return m.wrap ? wrapped(lines[row.idx]?.text.length ?? 0, m) * m.lineH : m.lineH
  return wrapped(noteText(row.note).length, m) * m.lineH + m.lineH / 2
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

export const anchorNotes = (
  lines: readonly LogLine[],
  annotations: readonly Annotation[],
): { anchored: Map<number, Annotation[]>; loose: Annotation[] } => {
  const anchored = new Map<number, Annotation[]>()
  const loose: Annotation[] = []
  for (const a of annotations) {
    const needle = a.path ? (a.start_line ? `${a.path}:${a.start_line}` : a.path) : ''
    const at = needle ? lines.findIndex((l) => l.text.includes(needle)) : -1
    if (at < 0) {
      loose.push(a)
      continue
    }
    anchored.set(at, [...(anchored.get(at) ?? []), a])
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

export const bucketed = (ys: readonly number[], buckets: number): number[] => [
  ...new Set(ys.map((y) => Math.round(y * buckets))),
]
