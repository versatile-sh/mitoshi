import type { StepView } from '../../model/types'
import type { LogLine, LogSection, ParsedLog } from './types'

export type LineRange = { from: number; to: number }

const stamp = /^\uFEFF?\d{4}-\d\d-\d\dT[\d:.]+Z ?/
const starts = /^(?:##\[group\]Run |Post job cleanup\.$|Cleaning up orphan processes)/

const wrote = (s: StepView): boolean =>
  s.conclusion !== 'skipped' && !(s.conclusion === 'cancelled' && !s.started_at)

type Start = { row: number; title: string; opens: boolean }

const GROUP = '##[group]'

/** The rows outside of any group and composite action that may start a step; `opens` marks the ones GitHub writes for a step. */
const startsIn = (rows: readonly string[]): Start[] => {
  const found: Start[] = []
  let grouped = false
  let inAction = false
  for (const [row, raw] of rows.entries()) {
    const body = raw.replace(/\r$/, '').replace(stamp, '')
    const group = body.startsWith(GROUP)
    const opens = starts.test(body)
    if (row > 0 && !grouped && !inAction && (group || opens))
      found.push({ row, title: group ? body.slice(GROUP.length) : body, opens })
    if (group) grouped = true
    else if (body.startsWith('##[endgroup]')) grouped = false
    else if (body.startsWith('##[start-action')) inAction = true
    else if (body.startsWith('##[end-action')) inAction = false
  }
  return found
}

type Placed = { step: StepView; row: number }

const inOrder = (found: readonly Start[], later: readonly StepView[]): Placed[] =>
  later.flatMap((step, i) => {
    const start = found[i]
    return start ? [{ step, row: start.row }] : []
  })

const byName = (found: readonly Start[], later: readonly StepView[]): Placed[] => {
  const placed: Placed[] = []
  let at = 0
  for (const s of found) {
    const next = later.findIndex((step, i) => i >= at && step.name === s.title)
    const step = later[next]
    if (!step) continue
    placed.push({ step, row: s.row })
    at = next + 1
  }
  return placed
}

/** The numbers of the log lines each step wrote, by step number: the steps in their order when the log starts as many as ran, by their names when it does not. */
export const stepRanges = (text: string, steps: readonly StepView[]): Map<number, LineRange> => {
  const [first, ...later] = steps.filter(wrote).toSorted((a, b) => a.number - b.number)
  const rows = text.split('\n')
  if (rows.at(-1) === '') rows.pop()
  if (!first || rows.length === 0) return new Map()
  const found = startsIn(rows)
  const opened = found.filter((s) => s.opens)
  const placed = opened.length === later.length ? inOrder(opened, later) : byName(found, later)
  const all = [{ step: first, row: 0 }, ...placed]
  return new Map(all.map((p, i) => [p.step.number, { from: p.row + 1, to: all[i + 1]?.row ?? rows.length }]))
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
