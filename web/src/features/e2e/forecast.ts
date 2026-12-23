import { duration, plural } from '../../lib/format'
import { own } from '../../lib/own'
import { asRecord, list, num, str, type Json } from '../../model/read'
import { ms } from './derive'
import type { Framework } from './types'

/** One number of machines: how long the run would take, and the time of all its machines together. */
export type MachineChoice = { machines: number; duration_ms: number; machine_ms: number }

/** What alone keeps a run of `machines` machines or more from being shorter: a `job` beside them, or a file; `title` is set when only `tests` of its tests stay together. */
export type MachineLimit = {
  machines: number
  duration_ms: number
  job: string
  spec: string
  title: string
  tests: number
}

/** What a run took on its present number of machines, `idle` of them with nothing to run, and each choice with the files divided by their measured times. */
export type Forecast = {
  machines: number
  idle: number
  workers: number
  others: number
  duration_ms: number
  machine_ms: number
  overhead_ms: number
  model_ms: number
  best: number
  limit: MachineLimit | null
  choices: MachineChoice[]
}

/** The answer for one tool: a forecast, or the reason why there is none. */
export type ForecastAnswer = { framework: Framework; reason: string; forecast: Forecast | null }

const choice = (v: unknown): MachineChoice => {
  const o = asRecord(v)
  return {
    machines: num(o['machines']),
    duration_ms: num(o['duration_ms']),
    machine_ms: num(o['machine_ms']),
  }
}

const limit = (v: unknown): MachineLimit | null => {
  if (v === null || v === undefined) return null
  const o = asRecord(v)
  return {
    machines: num(o['machines']),
    duration_ms: num(o['duration_ms']),
    job: str(o['job']),
    spec: str(o['spec']),
    title: str(o['title']),
    tests: num(o['tests']),
  }
}

/** Reads the forecast of one tool; an answer without choices counts as none. */
export const readForecast = (framework: Framework, o: Json): ForecastAnswer => {
  const f = asRecord(o['forecast'])
  const choices = list(f['choices']).map(choice)
  const forecast = choices.length
    ? {
        ...choice(f),
        idle: num(f['idle']),
        workers: num(f['workers']),
        others: num(f['others']),
        overhead_ms: num(f['overhead_ms']),
        model_ms: num(f['model_ms']),
        best: num(f['best']),
        limit: limit(f['limit']),
        choices,
      }
    : null
  return { framework, reason: str(o['reason']), forecast }
}

const reasons: Record<string, string> = {
  no_times: 'its report has no start times',
  partial: 'a shard left no report or stopped early',
  rerun: 'this attempt kept results of an earlier one',
  unclear: 'its machines did not share one list of tests',
  no_jobs: 'the job of each machine was not found in the run',
  off_truth: 'its test and start-up times do not add up to the time it took',
}

/** Why a run has no forecast, in one sentence. */
export const noForecastText = (reason: string): string =>
  `What another number of machines would change is not available: ${own(reasons, reason) ?? 'its times are not known'}.`

const change = (delta: number): string =>
  Math.abs(delta) < 1000 ? 'the same time' : `${ms(Math.abs(delta))} ${delta < 0 ? 'less' : 'more'}`

const paid = (delta: number): string => {
  const minutes = Math.round(Math.abs(delta) / 60_000)
  if (minutes === 0) return 'about the same machine time'
  return `${minutes} ${delta > 0 ? 'more' : 'fewer'} machine ${minutes === 1 ? 'minute' : 'minutes'}`
}

const fileName = (path: string): string => path.split('/').at(-1) || path

const limitText = ({ limit: l, machines }: Forecast, name = fileName): string => {
  if (!l) return ''
  const more = l.machines > machines ? `More than ${l.machines}` : 'More machines'
  const what = l.job
    ? `the job ${l.job} ends ${ms(l.duration_ms)} after the start`
    : !l.title
      ? `${name(l.spec)} alone takes ${ms(l.duration_ms)}`
      : l.tests > 1
        ? `${plural(l.tests, 'test')} of ${name(l.spec)} wait for each other and take ${ms(l.duration_ms)}`
        : `one test of ${name(l.spec)} takes ${ms(l.duration_ms)}`
  return ` ${more} do not help: ${what}.`
}

const about = (part: number, whole: number): boolean => Math.abs(part) < whole / 10

const idleText = ({ idle, machines }: Forecast): string =>
  idle ? `${idle} of the ${machines} machines had nothing to run. ` : ''

/** The best number of machines beside the present one, in plain words, and what keeps more of them from helping. */
export const forecastText = (f: Forecast): string => {
  const at = (n: number): MachineChoice => f.choices.find((c) => c.machines === n) ?? f
  const best = at(f.best)
  const took = `files divided by time: ${ms(best.duration_ms)}, ${change(best.duration_ms - f.duration_ms)}`
  if (f.best !== f.machines)
    return `${idleText(f)}${plural(f.best, 'machine')} instead of ${f.machines}, ${took}, ${paid(best.machine_ms - f.machine_ms)}.${limitText(f)}`
  const enough = `${idleText(f)}${plural(f.machines, 'machine')} ${f.machines === 1 ? 'is' : 'are'} enough`
  if (!about(best.duration_ms - f.duration_ms, f.duration_ms)) return `${enough}, ${took}.${limitText(f)}`
  const fastest = f.choices.reduce((a, b) => (b.duration_ms < a.duration_ms ? b : a), best)
  const saved = f.duration_ms - fastest.duration_ms
  const more = `${fastest.machines} would save ${ms(saved)}`
  return `${enough}: ${saved < 1000 || fastest.machines <= f.machines ? 'no other number is faster' : more}.${limitText(f)}`
}

/** How the numbers come about, one fact a line; the last says how far the same arithmetic is from the time the run really took. */
export const howText = (f: Forecast): string[] => {
  const off = Math.round((1000 * (f.model_ms - f.duration_ms)) / f.duration_ms) / 10
  const beside = f.others === 1 ? '1 machine runs tests' : `${f.others} machines run tests`
  return [
    limitText(f, (path) => path).trim(),
    `The files are divided by their times: the longest first, each to the machine with the least work${f.workers > 1 ? `, with ${f.workers} workers on a machine` : ''}.`,
    `A machine also costs ${duration(f.overhead_ms / 1000)} outside its tests, the mean of this run.${f.others ? ` ${beside} beside them and ${f.others === 1 ? 'stays' : 'stay'} the same.` : ''}`,
    `For the files as this run divided them, the same arithmetic gives ${ms(f.model_ms)}, ${off === 0 ? 'the time it took' : `${Math.abs(off)}% ${off > 0 ? 'more' : 'less'} than it took`}.`,
  ].filter(Boolean)
}

const steps = [2, 5, 10, 20, 50, 100, 200, 500]

/** The choices that show the curve in about `most` rows: all of them when they are few, else round numbers with the present one, the best one and the one where the limit begins. */
export const someChoices = (f: Forecast, most = 10): MachineChoice[] => {
  if (f.choices.length <= 1.6 * most) return f.choices
  const step = steps.find((s) => f.choices.length / s <= most) ?? 1000
  const named = new Set([1, f.machines, f.best, f.limit?.machines])
  return f.choices.filter((c) => c.machines % step === 0 || named.has(c.machines))
}
