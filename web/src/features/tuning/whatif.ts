import { asRecord, list, num, str, texts, type Json } from '../../model/read'
import type { RunRef, StepKind } from '../../model/types'
import { readReads, readSampled, type Reads, type Sampled } from '../performance/reads'
import {
  readCheck,
  readRate,
  readReason,
  stepKinds,
  stepName,
  type Check,
  type Rate,
  type Reason,
  type Saving,
} from './report'

export type ModelStep = { name: string; kind: StepKind; s: number }

export type RunnerSize = { class: string; cores: number; memGb: number; rateMicros: number }

/** One job of a model with what can be changed about it; `ceilingS` is the most the run could gain if the job took no time. */
export type ModelJob = {
  id: string
  name: string
  needs: string[]
  guessed: boolean
  class: string
  machines: number
  waitS: number
  durationS: number
  ceilingS: number
  critical: boolean
  steps: ModelStep[]
  shardable: boolean
  cacheGainS: number
  runners: RunnerSize[]
}

export type Leg = {
  job: string
  name: string
  class: string
  readyS: number
  startS: number
  endS: number
  critical: boolean
}

/** One planned run: how long it takes, what it costs and when each machine works. */
export type Plan = {
  wallS: number
  runnerS: number
  costMicros: number
  machines: number
  critical: string[]
  legs: Leg[]
}

export type Idea = {
  kind: string
  job: string
  arg: string
  n: number
  edits: string[]
  wallS: number
  runnerS: number
  costMicros: number
  bestCase: boolean
}

type Recorded = { edits: string[]; after: Plan | null; assumptions: string[] }

export type WhatIf = {
  repo: string
  workflow: string
  newest: RunRef | null
  reason: Reason
  check: Check
  jobs: ModelJob[]
  today: Plan | null
  after: Plan | null
  edits: string[]
  assumptions: string[]
  ideas: Idea[]
  rate: Rate
  coverage: Sampled
  reads: Reads
  recorded: Recorded[]
}

const kindOf = (v: unknown): StepKind => stepKinds.find((k) => k === v) ?? 'other'

const plan = (v: unknown): Plan | null => {
  if (!v) return null
  const r = asRecord(v)
  return {
    wallS: num(r.wall_s),
    runnerS: num(r.runner_s),
    costMicros: num(r.cost_micros),
    machines: num(r.machines_max),
    critical: texts(r.critical),
    legs: list(r.legs).map((l) => ({
      job: str(l.job),
      name: str(l.name),
      class: str(l.class),
      readyS: num(l.ready_s),
      startS: num(l.start_s),
      endS: num(l.end_s),
      critical: l.critical === true,
    })),
  }
}

const job = (r: Json): ModelJob => ({
  id: str(r.id),
  name: str(r.name) || str(r.id),
  needs: texts(r.needs),
  guessed: r.guessed === true,
  class: str(r.class),
  machines: num(r.machines),
  waitS: num(r.wait_s),
  durationS: num(r.duration_s),
  ceilingS: num(r.ceiling_s),
  critical: r.critical === true,
  steps: list(r.steps).map((s) => ({ name: str(s.name), kind: kindOf(s.kind), s: num(s.s) })),
  shardable: r.shardable === true,
  cacheGainS: num(r.cache_gain_s),
  runners: list(r.runners).map((s) => ({
    class: str(s.class),
    cores: num(s.cores),
    memGb: num(s.mem_gb),
    rateMicros: num(s.rate_micros),
  })),
})

const idea = (r: Json): Idea => ({
  kind: str(r.kind),
  job: str(r.job),
  arg: str(r.arg),
  n: num(r.n),
  edits: texts(r.edits),
  wallS: num(r.wall_s),
  runnerS: num(r.runner_s),
  costMicros: num(r.cost_micros),
  bestCase: r.best_case === true,
})

/** Reads `GET /api/tuning/whatif`; `recorded` is only in the sample data, which holds the answers of a few changes. */
export const readWhatIf = (body: unknown): WhatIf => {
  const r = asRecord(body)
  const newest = asRecord(r.newest)
  return {
    repo: str(r.repo),
    workflow: str(r.workflow),
    newest:
      num(newest.id) > 0
        ? {
            provider: str(newest.provider) || 'github',
            repo: str(newest.repo),
            id: num(newest.id),
            attempt: num(newest.attempt, 1),
          }
        : null,
    reason: readReason(r.reason),
    check: readCheck(r.check),
    jobs: list(r.jobs).map(job),
    today: plan(r.today),
    after: plan(r.after),
    edits: texts(r.edits),
    assumptions: texts(r.assumptions),
    ideas: list(r.ideas).map(idea),
    rate: readRate(r.rate),
    coverage: readSampled(r.coverage),
    reads: readReads(r.reads),
    recorded: list(r.recorded).map((x) => ({
      edits: texts(x.edits),
      after: plan(x.after),
      assumptions: texts(x.assumptions),
    })),
  }
}

/** One change to a workflow, as `kind:job:argument` in the address. */
export type Edit =
  | { kind: 'shards'; job: string; n: number }
  | { kind: 'cache'; job: string }
  | { kind: 'runner' | 'undep' | 'drop' | 'split' | 'merge'; job: string; arg: string }

const withArg = ['runner', 'undep', 'drop', 'split', 'merge'] as const

/** An edit as the address and the server write it. */
export const editText = (e: Edit): string => {
  const parts: string[] = [e.kind, encodeURIComponent(e.job)]
  if (e.kind === 'shards') parts.push(String(e.n))
  else if (e.kind !== 'cache') parts.push(encodeURIComponent(e.arg))
  return parts.join(':')
}

const plain = (part: string): string | null => {
  try {
    return decodeURIComponent(part)
  } catch {
    return null
  }
}

/** Reads an edit; null for anything that is not one. */
export const editOf = (text: string): Edit | null => {
  const [kind, ...rest] = text.split(':').map(plain)
  const [name, arg] = rest
  if (!name) return null
  if (kind === 'cache') return rest.length === 1 ? { kind, job: name } : null
  if (!arg || rest.length !== 2) return null
  if (kind === 'shards')
    return /^\d{1,2}$/.test(arg) && Number(arg) > 0 ? { kind, job: name, n: Number(arg) } : null
  const known = withArg.find((k) => k === kind)
  return known ? { kind: known, job: name, arg } : null
}

/** The changes an address or an answer lists; what is not one is left out. */
export const editsOf = (written: readonly string[]): Edit[] =>
  written.flatMap((t) => {
    const e = editOf(t)
    return e ? [e] : []
  })

const keyOf = (edits: readonly Edit[]): string =>
  [...new Set(edits.map((e) => JSON.stringify(e)))].toSorted().join('\n')

/** True when both hold the same changes, whatever their order and however their names are escaped. */
export const sameEdits = (a: readonly Edit[], b: readonly Edit[]): boolean => keyOf(a) === keyOf(b)

const once: ReadonlySet<Edit['kind']> = new Set(['shards', 'runner', 'cache', 'merge'])

const clash = (a: Edit, b: Edit): boolean => {
  if (a.job !== b.job) return false
  if (a.kind === b.kind && once.has(a.kind)) return true
  if (a.kind === 'undep' && b.kind === 'undep') return a.arg === b.arg
  const onStep = (e: Edit): string | null => (e.kind === 'drop' || e.kind === 'split' ? e.arg : null)
  return onStep(a) !== null && onStep(a) === onStep(b)
}

/** The changes with one added, in place of the one it contradicts. */
export const withEdit = (edits: readonly Edit[], e: Edit): Edit[] => [...edits.filter((x) => !clash(x, e)), e]

/** The changes without the one that `e` would take the place of. */
export const withoutEdit = (edits: readonly Edit[], e: Edit): Edit[] => edits.filter((x) => !clash(x, e))

/** True when every change of `part` is among `edits`. */
export const holds = (edits: readonly Edit[], part: readonly Edit[]): boolean =>
  part.every((p) => edits.some((e) => sameEdits([e], [p])))

/** The answer to these changes: the one the server gave or, in the sample data, the recorded one; null while there is none. */
export const answerOf = (
  data: WhatIf,
  edits: readonly Edit[],
): Pick<WhatIf, 'after' | 'assumptions'> | null => {
  if (edits.length === 0) return { after: null, assumptions: [] }
  if (data.recorded.length > 0 || data.edits.length === 0)
    return data.recorded.find((r) => sameEdits(editsOf(r.edits), edits)) ?? null
  return data
}

/** Whether these changes can be asked for: all of them on a server, the recorded ones in the sample data. */
export const offered = (data: WhatIf, edits: readonly Edit[], sample: boolean): boolean =>
  !sample || edits.length === 0 || data.recorded.some((r) => sameEdits(editsOf(r.edits), edits))

export type Span = { readyS: number; startS: number; endS: number; machines: number; critical: boolean }

/** One job of the timeline: when it runs today and with the changes; null where it does not exist. */
export type Lane = { id: string; now: Span | null; next: Span | null }

const spansOf = (p: Plan | null): Map<string, Span> => {
  const out = new Map<string, Span>()
  for (const l of p?.legs ?? []) {
    const s = out.get(l.job)
    out.set(
      l.job,
      s
        ? {
            readyS: Math.min(s.readyS, l.readyS),
            startS: Math.min(s.startS, l.startS),
            endS: Math.max(s.endS, l.endS),
            machines: s.machines + 1,
            critical: s.critical || l.critical,
          }
        : { readyS: l.readyS, startS: l.startS, endS: l.endS, machines: 1, critical: l.critical },
    )
  }
  return out
}

/** The jobs of both plans, in the order they start today, with those the changes add at the end. */
export const lanesOf = (today: Plan | null, after: Plan | null): Lane[] => {
  const now = spansOf(today)
  const next = spansOf(after)
  const ids = [...now.keys(), ...[...next.keys()].filter((id) => !now.has(id))]
  return ids
    .map((id) => ({ id, now: now.get(id) ?? null, next: next.get(id) ?? null }))
    .toSorted((a, b) => (a.now?.startS ?? Infinity) - (b.now?.startS ?? Infinity) || 0)
}

const STEPS = [5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14_400, 28_800, 86_400]

/** The marks of a time axis from zero to `max`: round numbers, at most six. */
export const axisTicks = (max: number): number[] => {
  const step = STEPS.find((s) => max / s <= 6) ?? Math.ceil(max / 6 / 86_400) * 86_400
  return Array.from({ length: Math.floor(max / step) + 1 }, (_, i) => i * step)
}

/** The numbers of machines worth offering, with those of today and of the ideas among them. */
export const machineCounts = (today: number, extra: readonly number[] = []): number[] =>
  [...new Set([1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12, 14, 16, 20, 24, 32, 40, 48, 64, today, ...extra])]
    .filter((n) => n >= 1 && n <= 64)
    .toSorted((a, b) => a - b)

/** An idea as a person says it. */
export const ideaTitle = (i: Idea): string => {
  switch (i.kind) {
    case 'shards':
      return `Run the tests of ${i.job} on ${i.n} machines`
    case 'cache':
      return `Make the cache of ${i.job} hit every time`
    case 'undep':
      return `Start ${i.job} without waiting for ${i.arg}`
    case 'split':
      return `Move “${stepName(i.arg)}” of ${i.job} to a job of its own`
    case 'merge':
      return `Run ${i.job} inside ${i.arg}`
    default:
      return `Run ${i.job} on ${i.arg}`
  }
}

/** A change in a few words, for the list of those that are made. */
export const editLabel = (e: Edit): string => {
  switch (e.kind) {
    case 'shards':
      return `${e.job} on ${e.n} ${e.n === 1 ? 'machine' : 'machines'}`
    case 'cache':
      return `${e.job} always hits its cache`
    case 'runner':
      return `${e.job} on ${e.arg}`
    case 'undep':
      return `${e.job} without waiting for ${e.arg}`
    case 'drop':
      return `${e.job} without “${stepName(e.arg)}”`
    case 'split':
      return `“${stepName(e.arg)}” in a job of its own`
    default:
      return `${e.job} inside ${e.arg}`
  }
}

/** The changes with an idea added, or without it when it is made already. */
export const toggled = (edits: readonly Edit[], own: readonly Edit[]): Edit[] =>
  holds(edits, own)
    ? edits.filter((e) => !own.some((i) => sameEdits([i], [e])))
    : own.reduce<Edit[]>((all, e) => withEdit(all, e), [...edits])

/** What an idea gives on each run, as a saving without the figures per month. */
export const savingOf = (i: Idea): Saving => ({
  wallS: i.wallS,
  runnerS: i.runnerS,
  costMicros: i.costMicros,
  monthWallS: null,
  monthRunnerS: null,
  monthCostMicros: null,
  storageBytes: 0,
  bestCase: i.bestCase,
})

const within = (pct: number): string => `${Math.max(1, Math.ceil(pct * 10)) / 10}%`

/** How exact the worked-out run is, against the runs it was made from, in two sentences. */
export const errorLine = (c: Check): string =>
  `Worked out from ${c.runs === 1 ? 'its jobs, the duration of 1 run comes' : `their jobs, the durations of ${c.runs} runs come`} within ${within(c.replayPct)} of the measured ${c.runs === 1 ? 'one' : 'ones'}, and within ${within(c.worstPct)} at worst. The run shown here is within ${within(c.typicalPct)} of the usual one, and real runs differ from it by ${within(c.spreadPct)}.`
