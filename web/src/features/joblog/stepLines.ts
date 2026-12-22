import type { StepView } from '../../model/types'
import type { LogLine, LogSection, ParsedLog } from './types'

export type LineRange = { from: number; to: number }

const stamp = /^\uFEFF?\d{4}-\d\d-\d\dT[\d:.]+Z ?/
const starts = /^(?:##\[group\]Run |Post job cleanup\.$|Cleaning up orphan processes)/

const wrote = (s: StepView): boolean =>
  s.conclusion !== 'skipped' && !(s.conclusion === 'cancelled' && !s.started_at)

/** The numbers of the log lines each step wrote, by step number: steps follow each other in the log, and each starts at its command or at the clean-up of the job. */
export const stepRanges = (text: string, steps: readonly StepView[]): Map<number, LineRange> => {
  const ran = steps.filter(wrote).toSorted((a, b) => a.number - b.number)
  const ranges = new Map<number, LineRange>()
  const rows = text.split('\n')
  if (rows.at(-1) === '') rows.pop()
  let at = 0
  let from = 1
  let grouped = false
  let inAction = false
  const close = (to: number): void => {
    const step = ran[at]
    if (step && to >= from) ranges.set(step.number, { from, to })
  }
  for (const [i, row] of rows.entries()) {
    const body = row.replace(/\r$/, '').replace(stamp, '')
    if (i + 1 > from && !grouped && !inAction && at < ran.length - 1 && starts.test(body)) {
      close(i)
      at += 1
      from = i + 1
    }
    if (body.startsWith('##[group]')) grouped = true
    else if (body.startsWith('##[endgroup]')) grouped = false
    else if (body.startsWith('##[start-action')) inAction = true
    else if (body.startsWith('##[end-action')) inAction = false
  }
  close(rows.length)
  return ranges
}

/** The part of a parsed log inside `range`, with its own sections and the line numbers of the whole log. */
export const cutLog = (parsed: ParsedLog, range: LineRange): ParsedLog => {
  const lines: LogLine[] = []
  const sections: LogSection[] = []
  for (const s of parsed.sections) {
    const kept = parsed.lines.slice(s.from, s.to).filter((l) => l.n >= range.from && l.n <= range.to)
    if (kept.length === 0) continue
    const index = sections.length
    const from = lines.length
    for (const l of kept) lines.push({ ...l, section: index })
    sections.push({ index, title: s.title, from, to: lines.length })
  }
  return { lines, sections }
}
