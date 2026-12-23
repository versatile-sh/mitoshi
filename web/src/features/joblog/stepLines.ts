import { stepLabel } from '../../model/read'
import type { StepView } from '../../model/types'

/** The rows `from` to `to` of a log that one step wrote; without a step the name comes from the row that starts it. */
export type Cut = { from: number; to: number; title: string; step?: StepView | undefined }

const GROUP = '##[group]'
const RUN = '##[group]Run '
const CLEANUP = 'Post job cleanup.'
const SETUP = 'Set up job'
const END = 'Complete job'
const SLACK_MS = 1000

const wrote = (s: StepView): boolean =>
  s.conclusion !== 'skipped' && !(s.conclusion === 'cancelled' && !s.started_at)

const isEnd = (row: string): boolean => row.startsWith('Cleaning up orphan processes')

const isStop = (row: string): boolean => row.startsWith('Stop and remove container:')

const mayStart = (row: string): boolean =>
  row.startsWith(GROUP) || row === CLEANUP || isStop(row) || isEnd(row)

const msOf = (iso: string | undefined): number => (iso ? Date.parse(`${iso.slice(0, 19)}Z`) : Number.NaN)

const kindFits = (row: string, step: StepView, names: ReadonlySet<string>): boolean => {
  if (step.name === SETUP) return false
  if (step.name === END) return isEnd(row)
  if (step.name === 'Initialize containers') return row.startsWith(`${GROUP}Checking docker version`)
  if (step.name === 'Stop containers') return isStop(row)
  if (step.name.startsWith('Post ') && names.has(step.name.slice(5))) return row === CLEANUP
  return row.startsWith(RUN)
}

const withoutSteps = (rows: readonly string[]): Cut[] => {
  const cuts: Cut[] = []
  for (const [i, row] of rows.entries()) {
    const title = row.startsWith(RUN)
      ? stepLabel(row.slice(GROUP.length)).text
      : row === CLEANUP
        ? 'Clean up'
        : isEnd(row)
          ? END
          : ''
    if (title === '' && i > 0) continue
    const last = cuts.at(-1)
    if (last) last.to = i
    cuts.push({ from: i, to: rows.length, title: title || SETUP })
  }
  return cuts
}

/**
 * Which rows of a log each step wrote. Steps follow each other; a step starts at the row with its name, else at the
 * next command that ran at its time. `times` are the first 19 characters of each row's stamp.
 */
export const cutSteps = (
  rows: readonly string[],
  times: readonly string[],
  steps: readonly StepView[],
  headless = false,
): Cut[] => {
  const ran = steps.filter(wrote).toSorted((a, b) => a.number - b.number)
  if (ran.length === 0) return withoutSteps(rows)
  const names = new Set(steps.map((s) => s.name))
  const late = (i: number, step: StepView): boolean =>
    msOf(times[i]) + SLACK_MS < msOf(step.started_at ?? undefined)
  const next = (i: number, at: number): number => {
    const row = rows[i] ?? ''
    const own = row.startsWith(GROUP)
      ? ran.findIndex((s, k) => k > at && s.name === row.slice(GROUP.length).trim())
      : -1
    const fits = ran.findIndex((s, k) => k > at && kindFits(row, s, names) && !late(i, s))
    return own >= 0 && (fits < 0 || own <= fits || ran[fits]?.name.startsWith('Run ')) ? own : fits
  }
  const first = headless
    ? Math.max(
        0,
        ran.findLastIndex((s) => !late(0, s)),
      )
    : 0
  const cuts: Cut[] = []
  const open = (from: number, at: number): void => {
    const last = cuts.at(-1)
    if (last) last.to = from
    const step = ran[at]
    cuts.push({ from, to: rows.length, title: stepLabel(step?.name ?? SETUP).text, step })
  }
  open(0, first)
  let at = first
  let nested = 0
  for (const [i, row] of rows.entries()) {
    if (row.startsWith('##[start-action')) nested += 1
    else if (row.startsWith('##[end-action')) nested = Math.max(0, nested - 1)
    else if (i > 0 && nested === 0 && at < ran.length - 1 && mayStart(row)) {
      const to = next(i, at)
      if (to < 0) continue
      at = to
      open(i, at)
    }
  }
  return cuts.filter((c) => c.to > c.from)
}
