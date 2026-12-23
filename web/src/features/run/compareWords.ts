import { duration, plural } from '../../lib/format'
import { isFailedConclusion } from '../../model/conclusion'
import type { RunView } from '../../model/types'
import { statusLook } from '../../ui'
import type { RunDiff } from './compare'
import { sentence } from './insight'

const MIN_WAIT_S = 10
const SOME = 0.2
const MOST = 0.8
const NAMED = 2

const named = (view: RunView): string => `attempt\u00a0${view.run.attempt}`

const isOver = ({ run }: RunView): boolean => run.status === 'completed'

const endOf = ({ run }: RunView): string => {
  if (isFailedConclusion(run.conclusion)) return 'failed'
  if (run.conclusion === 'success') return 'passed'
  return `was ${statusLook(run.status, run.conclusion).label.toLowerCase()}`
}

const resultWords = (a: RunView, b: RunView): string => {
  const [x, y] = [endOf(a), endOf(b)]
  return x === y
    ? `Both attempts ${x.replace(/^was /, 'were ')}.`
    : `${sentence(named(a))} ${x}, ${named(b)} ${y}.`
}

const tookWords = (view: RunView, ran: number, kept: number, wall: number): string => {
  const over = isOver(view)
  if (kept === 0)
    return `${sentence(named(view))} ${over ? 'took' : 'still runs, for'} ${duration(wall)}${over ? '' : ' so far'}.`
  const again = `${sentence(named(view))} ${over ? 'ran' : 'runs'} only ${ran} of the ${ran + kept} jobs again`
  return `${again}, ${over ? 'in' : 'for'} ${duration(wall)}${over ? '' : ' so far'}.`
}

const partWords = (a: RunView, b: RunView, diff: RunDiff): string =>
  [
    { view: a, ran: diff.ranA, kept: diff.keptA, wall: diff.wallA },
    { view: b, ran: diff.ranB, kept: diff.keptB, wall: diff.wallB },
  ]
    .toSorted((x, y) => x.view.run.attempt - y.view.run.attempt)
    .map(({ view, ran, kept, wall }) => tookWords(view, ran, kept, wall))
    .join(' ')

const timeWords = (a: RunView, b: RunView, { wallA, wallB }: RunDiff): string => {
  const off = Math.round(wallB) - Math.round(wallA)
  if (off === 0) return `Both took ${duration(wallB)}.`
  const by = `${duration(Math.abs(off))} ${off < 0 ? 'less' : 'more'}`
  return `${sentence(named(b))} took ${duration(wallB)}, ${by} than ${named(a)}.`
}

const waitWords = ({ wallA, wallB, waitA, waitB }: RunDiff): string => {
  const waited = waitB - waitA
  const share = wallB === wallA ? 0 : waited / (wallB - wallA)
  if (share < SOME || Math.abs(waited) < MIN_WAIT_S) return ''
  return share >= MOST
    ? 'Nearly all of that is waiting for a machine.'
    : `Of that, ${duration(Math.abs(waited))} is waiting for a machine.`
}

const liveWords = (a: RunView, b: RunView, { wallA, wallB }: RunDiff): string =>
  [[a, wallA] as const, [b, wallB] as const]
    .toSorted(([x], [y]) => Number(isOver(x)) - Number(isOver(y)))
    .map(([v, wall]) =>
      isOver(v)
        ? `${sentence(named(v))} took ${duration(wall)} in all.`
        : `${sentence(named(v))} still runs, for ${duration(wall)} so far.`,
    )
    .join(' ')

const namesOf = (names: string[]): string =>
  names.length <= NAMED ? names.join(' and ') : plural(names.length, 'job')

const turnedWords = (a: RunView, b: RunView, { jobs }: RunDiff): string => {
  const flaky = jobs.filter((j) => j.flaky)
  if (flaky.length === 0) return ''
  const said = [[b, 'b'] as const, [a, 'a'] as const]
    .map(([view, side]) => ({ view, names: flaky.filter((j) => j.passedOnly === side).map((j) => j.name) }))
    .filter(({ names }) => names.length > 0)
    .map(({ view, names }) => `Passed only in ${named(view)}: ${namesOf(names)}.`)
  return `${said.join(' ')} The code was the same both times, so something else decided (${flaky.length === 1 ? 'a flaky job' : 'flaky jobs'}).`
}

const spentWords = (a: RunView, b: RunView, diff: RunDiff): string[] =>
  diff.keptA + diff.keptB > 0 ? [partWords(a, b, diff)] : [timeWords(a, b, diff), waitWords(diff)]

/** What a second attempt changed, in words: the result, the time and how much of it was waiting, and the jobs that passed only once. */
export const compareWords = (a: RunView, b: RunView, diff: RunDiff): string =>
  (isOver(a) && isOver(b)
    ? [resultWords(a, b), ...spentWords(a, b, diff), turnedWords(a, b, diff)]
    : [diff.keptA + diff.keptB > 0 ? partWords(a, b, diff) : liveWords(a, b, diff), turnedWords(a, b, diff)]
  )
    .filter(Boolean)
    .join(' ')
