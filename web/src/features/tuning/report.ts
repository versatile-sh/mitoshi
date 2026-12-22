import type { TreemapNode } from '../../lib/chart'
import { bytes, duration, pct } from '../../lib/format'
import { asRecord, list, num, numOrNull, str, texts, type Json } from '../../model/read'
import type { RunRef, StepKind } from '../../model/types'
import { money } from '../cost/derive'
import { readReads, readSampled, type Reads, type Sampled } from '../performance/reads'

export const stepKinds = [
  'test',
  'build',
  'install',
  'setup',
  'checkout',
  'cache',
  'lint',
  'upload',
  'other',
] as const satisfies readonly StepKind[]

/** What a kind of step is called on these pages. */
export const kindName: Record<StepKind, string> = {
  test: 'Tests',
  build: 'Builds',
  install: 'Installs',
  setup: 'Tool setup',
  checkout: 'Checkout',
  cache: 'Cache',
  lint: 'Lint',
  upload: 'Uploads',
  other: 'Other steps',
}

export const kindColor = (kind: StepKind): string => `var(--kind-${kind})`

/** A part of the runner time: a workflow, a job or a step. `repo` is on workflows and `kind` on steps; `rest` is what is too small to show, together. */
export type TimeNode = {
  label: string
  repo: string
  kind: StepKind | null
  runnerS: number
  costMicros: number
  n: number
  medianS: number
  rest: boolean
  children: TimeNode[]
}

export type KindShare = { kind: StepKind; runnerS: number; pct: number }

/** What a change saves on each run, negative when it costs more; a figure per month is null when too few days were seen. */
export type Saving = {
  wallS: number
  runnerS: number
  costMicros: number
  monthWallS: number | null
  monthRunnerS: number | null
  monthCostMicros: number | null
  storageBytes: number
  bestCase: boolean
}

export type Confidence = 'high' | 'medium' | 'low'

export type Suggestion = {
  id: string
  kind: string
  repo: string
  workflow: string
  job: string
  subject: string
  title: string
  saving: Saving
  method: string
  confidence: Confidence
  caution: string
  yaml: string
  edits: string[]
}

export const lossKinds = ['superseded', 'retries', 'docs', 'repeated', 'preparation'] as const
export type LossKind = (typeof lossKinds)[number]

export type Loss = {
  kind: LossKind
  repo: string
  workflow: string
  step: string
  detector: string
  runs: number
  of: number
  jobs: number
  runnerS: number
  costMicros: number
  pct: number
  examples: RunRef[]
}

export type Rate = { runs: number; days: number; perMonth: number }

/** How well a model explains the runs it was made from; `errorPct` is the larger of the two ways it was measured. */
export type Check = {
  considered: number
  runs: number
  wallS: number
  replayPct: number
  worstPct: number
  typicalPct: number
  spreadPct: number
  errorPct: number
}

export type Reason = '' | 'no_runs' | 'few_runs' | 'too_large' | 'unexplained'

export type Tuned = { repo: string; workflow: string; rate: Rate; reason: Reason; check: Check }

export type TuningReport = {
  since: string
  until: string
  map: {
    runnerS: number
    costMicros: number
    jobs: number
    runs: number
    analysed: number
    workflows: TimeNode[]
    kinds: KindShare[]
  }
  suggestions: Suggestion[]
  losses: Loss[]
  workflows: Tuned[]
  partialBefore: string | null
  coverage: Sampled
  reads: Reads
  pullReads: Reads
}

/** How many reads of GitHub the report still waits for; while there are any, an empty list may fill. */
export const stillReading = (r: Pick<TuningReport, 'reads' | 'coverage'>): number =>
  r.reads.pending + r.coverage.pending

const kindOf = (v: unknown): StepKind | null => stepKinds.find((k) => k === v) ?? null

const node = (r: Json): TimeNode => ({
  label: str(r.label),
  repo: str(r.repo),
  kind: kindOf(r.kind),
  runnerS: num(r.runner_s),
  costMicros: num(r.cost_micros),
  n: num(r.n),
  medianS: num(r.median_s),
  rest: r.rest === true,
  children: list(r.children).map(node),
})

const saving = (v: unknown): Saving => {
  const r = asRecord(v)
  return {
    wallS: num(r.wall_s),
    runnerS: num(r.runner_s),
    costMicros: num(r.cost_micros),
    monthWallS: numOrNull(r.month_wall_s),
    monthRunnerS: numOrNull(r.month_runner_s),
    monthCostMicros: numOrNull(r.month_cost_micros),
    storageBytes: num(r.storage_bytes),
    bestCase: r.best_case === true,
  }
}

const levels: readonly Confidence[] = ['high', 'medium', 'low']

export const readSuggestion = (r: Json): Suggestion => ({
  id: str(r.id),
  kind: str(r.kind),
  repo: str(r.repo),
  workflow: str(r.workflow),
  job: str(r.job),
  subject: str(r.subject),
  title: str(r.title),
  saving: saving(r.saving),
  method: str(r.method),
  confidence: levels.find((l) => l === r.confidence) ?? 'low',
  caution: str(r.caution),
  yaml: str(r.yaml),
  edits: texts(r.edits),
})

export const readRate = (v: unknown): Rate => {
  const r = asRecord(v)
  return { runs: num(r.runs), days: num(r.days), perMonth: num(r.per_month) }
}

export const readCheck = (v: unknown): Check => {
  const r = asRecord(v)
  return {
    considered: num(r.considered),
    runs: num(r.runs),
    wallS: num(r.wall_s),
    replayPct: num(r.replay_pct),
    worstPct: num(r.worst_pct),
    typicalPct: num(r.typical_pct),
    spreadPct: num(r.spread_pct),
    errorPct: num(r.error_pct),
  }
}

const reasons: readonly Reason[] = ['no_runs', 'few_runs', 'too_large', 'unexplained']

export const readReason = (v: unknown): Reason => reasons.find((r) => r === v) ?? ''

const loss = (r: Json): Loss[] => {
  const kind = lossKinds.find((k) => k === r.kind)
  return kind
    ? [
        {
          kind,
          repo: str(r.repo),
          workflow: str(r.workflow),
          step: str(r.step),
          detector: str(r.detector),
          runs: num(r.runs),
          of: num(r.of),
          jobs: num(r.jobs),
          runnerS: num(r.runner_s),
          costMicros: num(r.cost_micros),
          pct: num(r.pct),
          examples: list(r.examples).map((e) => ({
            provider: str(e.provider) || 'github',
            repo: str(e.repo),
            id: num(e.id),
            attempt: num(e.attempt, 1),
          })),
        },
      ]
    : []
}

/** Reads `GET /api/tuning`. */
export const readTuning = (body: unknown): TuningReport => {
  const r = asRecord(body)
  const map = asRecord(r.map)
  return {
    since: str(r.since),
    until: str(r.until),
    map: {
      runnerS: num(map.runner_s),
      costMicros: num(map.cost_micros),
      jobs: num(map.jobs),
      runs: num(map.runs),
      analysed: num(map.analysed),
      workflows: list(map.workflows).map(node),
      kinds: list(map.kinds).flatMap((k) => {
        const kind = kindOf(k.kind)
        return kind ? [{ kind, runnerS: num(k.runner_s), pct: num(k.pct) }] : []
      }),
    },
    suggestions: list(r.suggestions).map(readSuggestion),
    losses: list(r.losses).flatMap(loss),
    workflows: list(r.workflows).map((w) => ({
      repo: str(w.repo),
      workflow: str(w.workflow),
      rate: readRate(w.rate),
      reason: readReason(w.reason),
      check: readCheck(w.check),
    })),
    partialBefore: str(r.partial_before) || null,
    coverage: readSampled(r.coverage),
    reads: readReads(r.reads),
    pullReads: readReads(r.pull_reads),
  }
}

/** One repository, or one workflow of it, that a view is narrowed to. */
export type Scope = { repo?: string | undefined; workflow?: string | undefined }

/** Keeps what belongs to the scope; a row without a workflow belongs to its whole repository. */
export const inScope =
  ({ repo, workflow }: Scope) =>
  (row: { repo: string; workflow?: string }): boolean =>
    (!repo || row.repo === repo) && (!workflow || !row.workflow || row.workflow === workflow)

/** The runner time of a node by kind of step, the largest first; what is too small to show counts as other. */
export const kindsOf = (n: TimeNode): KindShare[] => {
  const sums = new Map<StepKind, number>()
  const walk = (x: TimeNode): void => {
    if (x.children.length > 0) x.children.forEach(walk)
    else sums.set(x.kind ?? 'other', (sums.get(x.kind ?? 'other') ?? 0) + x.runnerS)
  }
  walk(n)
  return [...sums]
    .map(([kind, runnerS]) => ({ kind, runnerS, pct: n.runnerS > 0 ? (100 * runnerS) / n.runnerS : 0 }))
    .toSorted((a, b) => b.runnerS - a.runnerS)
}

const REST = 'var(--kind-other)'

/** The workflow a scope names in the map, or null while it names none. */
export const nodeOf = (workflows: readonly TimeNode[], scope: Scope): TimeNode | null =>
  scope.repo && scope.workflow
    ? (workflows.find((w) => w.repo === scope.repo && w.label === scope.workflow) ?? null)
    : null

/** The boxes of the time map: the workflows cut by kind of step, or one workflow cut into its jobs and their steps. */
export const boxesOf = (workflows: readonly TimeNode[], open: TimeNode | null): TreemapNode[] => {
  if (open)
    return open.children.map((job, i) => ({
      id: `${i}`,
      label: job.label,
      value: job.runnerS,
      color: REST,
      children: job.children.map((s, k) => ({
        id: `${i}/${k}`,
        label: s.label,
        value: s.runnerS,
        color: kindColor(s.kind ?? 'other'),
      })),
    }))
  return workflows.map((w, i) => ({
    id: `${i}`,
    label: w.rest ? w.label : `${w.repo.split('/').pop() ?? w.repo} · ${w.label}`,
    value: w.runnerS,
    color: REST,
    children: kindsOf(w).map((k) => ({
      id: `${i}/${k.kind}`,
      label: kindName[k.kind],
      value: k.runnerS,
      color: kindColor(k.kind),
    })),
  }))
}

const named = (text: string, word: string, name: string): string =>
  name ? text.replace(word, () => name) : text

/** A suggestion as a person says it, with the names of the repository in the words of the server. */
export const titleOf = (s: Suggestion): string => {
  switch (s.kind) {
    case 'undep':
      return `Start ${s.job} without waiting for ${s.subject}`
    case 'split':
      return `Move \u201c${s.subject}\u201d of ${s.job} to a job of its own`
    case 'merge':
      return `Run ${s.job} inside ${s.subject}`
    case 'share':
      return `Do \u201c${s.subject}\u201d once and share what it makes`
    default:
      return named(named(s.title, 'this job', s.job), 'this artifact', s.subject)
  }
}

/** Where a row applies, for the line under its name. */
export const placeOf = (s: { repo: string; workflow: string }): string =>
  [s.repo, s.workflow].filter(Boolean).join(' · ')

export type Effect = {
  key: 'wall' | 'money' | 'storage' | 'runner'
  text: string
  tone: 'ok' | 'danger' | 'neutral'
}

const CENT = 10_000

/** What a change gives, the figures that move only: time on each run first, then money, storage and runner time. */
export const effectsOf = (s: Saving): Effect[] => {
  const out: Effect[] = []
  if (Math.abs(s.wallS) >= 1)
    out.push({
      key: 'wall',
      text: `${duration(Math.abs(s.wallS))} ${s.wallS > 0 ? 'faster' : 'slower'}`,
      tone: s.wallS > 0 ? 'ok' : 'danger',
    })
  const [micros, per] = s.monthCostMicros === null ? [s.costMicros, 'a run'] : [s.monthCostMicros, 'a month']
  if (Math.abs(micros) >= CENT)
    out.push({
      key: 'money',
      text: `${money(Math.abs(micros))} ${micros > 0 ? 'less' : 'more'} ${per}`,
      tone: micros > 0 ? 'ok' : 'danger',
    })
  if (s.storageBytes > 0)
    out.push({ key: 'storage', text: `${bytes(s.storageBytes)} less stored`, tone: 'ok' })
  if (Math.abs(s.runnerS) >= 1 && out.length < 2)
    out.push({
      key: 'runner',
      text: `${duration(Math.abs(s.runnerS))} ${s.runnerS > 0 ? 'less' : 'more'} runner time`,
      tone: s.runnerS > 0 ? 'ok' : 'neutral',
    })
  return out
}

const reasonsText: Record<Exclude<Reason, ''>, string> = {
  no_runs: 'No run that succeeded in this range',
  few_runs: 'Fewer than three runs with the same jobs',
  too_large: 'More jobs than the model takes',
  unexplained: 'Its jobs do not explain the time its runs took',
}

/** Why a workflow has no model, in words. */
export const reasonText = (r: Reason): string => (r ? reasonsText[r] : '')

const reasonsBrief: Record<Exclude<Reason, ''>, string> = {
  no_runs: 'No run that succeeded',
  few_runs: 'Too few runs with these jobs',
  too_large: 'Too many jobs',
  unexplained: 'Not explained by its jobs',
}

/** The same in the width of a column. */
export const reasonBrief = (r: Reason): string => (r ? reasonsBrief[r] : '')

/** A share as text: one that rounds to nothing is less than a percent, not none. */
export const shareText = (p: number): string => (p > 0 && p < 0.5 ? '<1%' : pct(p))
