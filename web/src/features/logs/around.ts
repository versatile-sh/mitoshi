import { readable } from './derive'
import type { LinesAround, LogLine, NumberedLine } from './types'

const SPAN = 5

const TAB = '    '

/** A line of the log around an opened one, `own` for that one itself; `n` is 0 where its number is not known. */
export type NearLine = NumberedLine & { own: boolean }

/** What a line of a log is asked with: its job, and its number or else the moment it was written. */
export type LineAt = { repo: string; id: number; attempt: number; job: number } & (
  | { line: number }
  | { at: string }
)

/** The question for the lines around a line, or null for one whose job is not known. */
export const lineAt = ({ repo, run_id: id, attempt, job_id: job, n, t }: LogLine): LineAt | null =>
  job === undefined ? null : { repo, id, attempt, job, ...(n ? { line: n } : { at: t }) }

const DRAWN = /^[\s|+=_*#\-\u2010-\u2015\u2500-\u259F]*$/

const saysNothing = (text: string): boolean => DRAWN.test(readable(text))

/** The answer for the lines of a search that holds whole logs, as the sample data does. */
export const aroundIn = (lines: readonly LogLine[], at: LineAt): LinesAround => {
  const log = lines.filter((l) => l.run_id === at.id && l.attempt === at.attempt && l.job_id === at.job)
  const meant = (l: LogLine): boolean => ('line' in at ? l.n === at.line : l.t === at.at)
  const first = log.findIndex(meant)
  const last = log.findLastIndex(meant)
  if (first < 0) return { from: 0, to: 0, lines: [] }
  const numbered = log.map(({ n = 0, text }) => ({ n, text }))
  return {
    from: numbered[first]?.n ?? 0,
    to: numbered[last]?.n ?? 0,
    lines: numbered.slice(Math.max(0, first - SPAN), last + SPAN + 1),
  }
}

const starts = (a: string, b: string): boolean => a !== '' && b !== '' && (a.startsWith(b) || b.startsWith(a))

const ownIn = ({ n, text }: LogLine, { from, to, lines }: LinesAround): number => {
  const [head = ''] = text.split('\n')
  const at = (says: (l: NumberedLine) => boolean): number =>
    lines.findIndex((l) => l.n >= from && l.n <= to && says(l))
  const tries = [
    (l: NumberedLine) => n !== undefined && l.n === n,
    (l: NumberedLine) => l.text === text || l.text === head,
    (l: NumberedLine) => starts(l.text, head),
  ]
  return tries.map(at).find((i) => i >= 0) ?? -1
}

const blanksOf = (row: string): number => row.length - row.trimStart().length

/** Texts without the marks of the runner and without the blanks that all their rows begin with; a tab counts as four. */
export const flush = (texts: readonly string[]): string[] => {
  const all = texts.map((t) => readable(t).replaceAll('\t', TAB).split('\n'))
  const common = Math.min(...all.flat().flatMap((row) => (row.trim() === '' ? [] : [blanksOf(row)])))
  return all.map((rows) => rows.map((row) => row.slice(common)).join('\n'))
}

const saidIn = (l: NumberedLine): NearLine[] => (saysNothing(l.text) ? [] : [{ ...l, own: false }])

/** The lines to show for an opened line: up to five that say something on each side of it, and it alone when the log around it is not known. */
export const nearLines = (line: LogLine, around?: LinesAround): NearLine[] => {
  const found = around?.lines ?? []
  const own = around ? ownIn(line, around) : -1
  const self = { n: found[own]?.n ?? line.n ?? 0, text: line.text, own: true }
  const before = found.slice(0, Math.max(0, own)).flatMap(saidIn).slice(-SPAN)
  const after =
    own < 0
      ? []
      : found
          .slice(own + 1)
          .flatMap(saidIn)
          .slice(0, SPAN)
  const near = [...before, self, ...after]
  const texts = flush(near.map((l) => l.text))
  return near.map(({ n, own: is }, i) => ({ n, text: texts[i] ?? '', own: is }))
}
