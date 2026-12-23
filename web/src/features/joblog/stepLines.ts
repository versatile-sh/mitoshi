import { stepLabel } from '../../model/read'
import type { StepView } from '../../model/types'

/** The rows `from` to `to` of a log that one step wrote; without a step the name comes from the row that starts it. */
export type Cut = { from: number; to: number; title: string; step?: StepView | undefined }

type Part = { from: number; step: number }

const GROUP = '##[group]'
const RUN = '##[group]Run '
const ERROR = '##[error]'
const CLEANUP = 'Post job cleanup.'
const SETUP = 'Set up job'
const END = 'Complete job'
const DOCKER_CHECK = '##[group]Checking docker version'
const ACTION_IMAGE = '##[group]Pull down action image '
const ACTION_DOCKER = '##[group]Build container for action use: '
const ACTION_STEP = /^Run (?:[\w.-]+\/[\w./-]+@\S+|\.{1,2}\/\S*)$/
const STOP_ROWS = [
  'Print service container logs: ',
  'Stop and remove container: ',
  'Remove container network: ',
] as const
const END_ROWS = [
  'Evaluate and set job outputs',
  'Evaluate and set environment url',
  'Uploading runner diagnostic logs',
  'Cleaning up orphan processes',
] as const

const beginsWith = (row: string, starts: readonly string[]): boolean => starts.some((s) => row.startsWith(s))

const isEnd = (row: string): boolean => beginsWith(row, END_ROWS)

const mayStart = (row: string): boolean =>
  row.startsWith(GROUP) || row === CLEANUP || beginsWith(row, STOP_ROWS) || isEnd(row)

const wrote = (s: StepView): boolean =>
  s.conclusion !== 'skipped' && !(s.conclusion === 'cancelled' && !s.started_at)

const failed = (s: StepView): boolean =>
  s.conclusion === 'failure' || s.conclusion === 'timed_out' || s.conclusion === 'cancelled'

const msOf = (iso: string | null | undefined): number =>
  iso ? Date.parse(`${iso.slice(0, 19)}Z`) : Number.NaN

const begun = (s: StepView, ms: number): boolean => msOf(s.started_at) <= ms

const over = (s: StepView, ms: number): boolean => msOf(s.completed_at) < ms

const isTitleOf = (row: string, name: string): boolean => {
  if (!row.startsWith(GROUP)) return false
  const title = row.slice(GROUP.length).trim()
  return title.endsWith('...') ? name.startsWith(title.slice(0, -3)) : title === name
}

const withoutSteps = (rows: readonly string[]): Cut[] => {
  const cuts: Cut[] = []
  for (const [i, row] of rows.entries()) {
    const title = row.startsWith(RUN)
      ? stepLabel(row.slice(GROUP.length)).text
      : row === CLEANUP
        ? 'Clean up'
        : isEnd(row) && cuts.at(-1)?.title !== END
          ? END
          : ''
    if (title === '' && i > 0) continue
    const last = cuts.at(-1)
    if (last) last.to = i
    cuts.push({ from: i, to: rows.length, title: title || SETUP })
  }
  return cuts
}

const partsOf = (
  rows: readonly string[],
  times: readonly string[],
  ran: readonly StepView[],
  names: ReadonlySet<string>,
  headless: boolean,
): Part[] => {
  const closes = (name: string): boolean =>
    name.startsWith('Post ') && (names.has(name.slice(5)) || name.startsWith('Post Run '))

  const shows = (row: string, { name }: StepView): boolean => {
    if (name === SETUP) return false
    if (name === END) return isEnd(row)
    if (name === 'Initialize containers') return row.startsWith(DOCKER_CHECK)
    if (name === 'Stop containers') return beginsWith(row, STOP_ROWS)
    if (closes(name)) return row === CLEANUP
    if (row.startsWith(ACTION_IMAGE)) return name.startsWith('Pull ')
    if (row.startsWith(ACTION_DOCKER)) return name.startsWith('Build ')
    return row.startsWith(RUN) && !ACTION_STEP.test(name)
  }

  const startedBy = (i: number, at: number, inGroup: boolean): number => {
    const row = rows[i] ?? ''
    const ms = msOf(times[i])
    let titled = -1
    let fits = -1
    for (const [k, step] of ran.entries()) {
      if (k <= at || msOf(step.started_at) > ms || over(step, ms)) continue
      if (titled < 0 && isTitleOf(row, step.name)) titled = k
      if (fits < 0 && (!inGroup || begun(step, ms)) && shows(row, step)) fits = k
    }
    return titled >= 0 && (fits < 0 || titled <= fits || ran[fits]?.name.startsWith('Run ')) ? titled : fits
  }

  const errorOf = (step: StepView, before: Part, to: number): number => {
    const prev = ran[before.step]
    if (!failed(step) || !prev) return -1
    for (let i = before.from + 1; i < to; i++) {
      if (!rows[i]?.startsWith(ERROR)) continue
      const ms = msOf(times[i])
      if (begun(step, ms) && (!failed(prev) || over(prev, ms))) return i
    }
    return -1
  }

  const ms = msOf(times[0])
  let last = headless
    ? Math.max(
        0,
        ran.findLastIndex((s) => begun(s, ms)),
      )
    : 0
  let first = last
  for (let prev = ran[first - 1]; prev && !over(prev, ms); prev = ran[first - 1]) first -= 1

  const parts: Part[] = [{ from: 0, step: first }]
  let at = first
  let nested = 0
  let inGroup = false
  for (const [i, row] of rows.entries()) {
    if (i > 0 && nested === 0 && at < ran.length - 1 && mayStart(row)) {
      const to = startedBy(i, at, inGroup)
      if (to > at) {
        if (parts.length === 1) last = Math.min(last, to - 1)
        parts.push({ from: i, step: to })
        at = to
      }
    }
    if (row.startsWith(GROUP)) inGroup = true
    else if (row.startsWith('##[endgroup]')) inGroup = false
    else if (row.startsWith('##[start-action')) nested += 1
    else if (row.startsWith('##[end-action')) nested = Math.max(0, nested - 1)
  }
  parts[0] = { from: 0, step: Math.max(first, last) }

  return parts.flatMap((part, n) => {
    const next = parts[n + 1] ?? { from: rows.length, step: ran.length }
    for (let k = part.step + 1; k < next.step; k++) {
      const step = ran[k]
      const from = step ? errorOf(step, part, next.from) : -1
      if (from >= 0) return [part, { from, step: k }]
    }
    return [part]
  })
}

/**
 * Which rows of a log each step wrote, by the rules of the server (`internal/diag/cutter.go`): the rows of a step start
 * where the runner shows its command, while that step ran. `times` are the first 19 characters of each row's stamp.
 */
export const cutSteps = (
  rows: readonly string[],
  times: readonly string[],
  steps: readonly StepView[],
  headless = false,
): Cut[] => {
  const ran = steps.filter(wrote).toSorted((a, b) => a.number - b.number)
  if (ran.length === 0) return withoutSteps(rows)
  const parts = partsOf(rows, times, ran, new Set(steps.map((s) => s.name)), headless)
  return parts
    .map(({ from, step }, n) => ({
      from,
      to: parts[n + 1]?.from ?? rows.length,
      title: stepLabel(ran[step]?.name ?? SETUP).text,
      step: ran[step],
    }))
    .filter((c) => c.to > c.from)
}
