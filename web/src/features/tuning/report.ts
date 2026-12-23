import type { TreemapNode } from '../../lib/chart'
import { bytes, duration, microUsd, pct, signedDuration } from '../../lib/format'
import { asRecord, list, num, numOrNull, stepLabel, str, texts, type Json } from '../../model/read'
import type { RunRef, StepKind } from '../../model/types'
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
  lint: 'Lint and checks',
  upload: 'Uploads',
  other: 'Other steps',
}

export const kindColor = (kind: StepKind): string => `var(--kind-${kind})`

export type KindShare = { kind: StepKind; runnerS: number; pct: number }

/** A part of the machine time: a workflow, a job or a step. `repo` and `kinds`, its whole time by kind of step, are on workflows and `kind` on steps; `rest` is what is too small to show, together. */
export type TimeNode = {
  label: string
  repo: string
  kind: StepKind | null
  runnerS: number
  costMicros: number
  n: number
  medianS: number
  rest: boolean
  kinds: KindShare[]
  children: TimeNode[]
}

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

const readKinds = (v: unknown): KindShare[] =>
  list(v).flatMap((k) => {
    const kind = kindOf(k.kind)
    return kind ? [{ kind, runnerS: num(k.runner_s), pct: num(k.pct) }] : []
  })

const node = (r: Json): TimeNode => ({
  label: str(r.label),
  repo: str(r.repo),
  kind: kindOf(r.kind),
  runnerS: num(r.runner_s),
  costMicros: num(r.cost_micros),
  n: num(r.n),
  medianS: num(r.median_s),
  rest: r.rest === true,
  kinds: readKinds(r.kinds),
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
      kinds: readKinds(map.kinds),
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

/** The short name of a step: an action of the repository itself by its folder alone. */
export const stepName = (step: string): string =>
  stepLabel(step).text.replace(/^(Post )?\.\/(?:[\w.-]+\/)*([\w-]+)$/, '$1$2')

/** One repository, or one workflow of it, that a view is narrowed to. */
export type Scope = { repo?: string | undefined; workflow?: string | undefined }

/** Keeps what belongs to the scope; a row without a workflow belongs to its whole repository. */
export const inScope =
  ({ repo, workflow }: Scope) =>
  (row: { repo: string; workflow?: string }): boolean =>
    (!repo || row.repo === repo) && (!workflow || !row.workflow || row.workflow === workflow)

/** The workflows of the map that belong to the scope. What adds up the small ones stays when none of the others was left out, as it belongs to the scope then too. */
export const nodesIn = (workflows: readonly TimeNode[], { repo, workflow }: Scope): readonly TimeNode[] => {
  const named = workflows.filter((w) => !w.rest)
  const within = named.filter((w) => (!repo || w.repo === repo) && (!workflow || w.label === workflow))
  return within.length === named.length ? workflows : within
}

const totals = <K>(): { of: Map<K, number>; add: (key: K, s: number) => void } => {
  const of = new Map<K, number>()
  return { of, add: (key, s) => void of.set(key, (of.get(key) ?? 0) + s) }
}

/** The machine time of the nodes by kind of step, the largest first. */
export const kindsOf = (nodes: readonly TimeNode[]): KindShare[] => {
  const sums = totals<StepKind>()
  const walk = (n: TimeNode): void => {
    if (n.kinds.length > 0) for (const k of n.kinds) sums.add(k.kind, k.runnerS)
    else if (n.children.length > 0) n.children.forEach(walk)
    else sums.add(n.kind ?? 'other', n.runnerS)
  }
  nodes.forEach(walk)
  const whole = nodes.reduce((sum, n) => sum + n.runnerS, 0)
  return [...sums.of]
    .map(([kind, runnerS]) => ({ kind, runnerS, pct: whole > 0 ? (100 * runnerS) / whole : 0 }))
    .toSorted((a, b) => b.runnerS - a.runnerS)
}

const REST = 'var(--kind-other)'
const NAMED_SHARE = 0.03
const NAMED_MOST = 6

const namedOf = (workflow: TimeNode): [name: string, runnerS: number][] => {
  const sums = totals<string>()
  const walk = (n: TimeNode): void => {
    n.children.forEach(walk)
    if (n.kind === 'other' && !n.rest) sums.add(stepName(n.label), n.runnerS)
  }
  walk(workflow)
  return [...sums.of]
    .filter(([, s]) => s >= NAMED_SHARE * workflow.runnerS)
    .toSorted(([, a], [, b]) => b - a)
    .slice(0, NAMED_MOST)
}

const partsOf = (workflow: TimeNode, id: string): TreemapNode[] => {
  const named = namedOf(workflow)
  const known = named.reduce((sum, [, s]) => sum + s, 0)
  return named
    .map(([label, value], i) => ({ id: `${id}/step-${i}`, label, value, color: REST }))
    .concat(
      kindsOf([workflow]).map((k) => ({
        id: `${id}/${k.kind}`,
        label: kindName[k.kind],
        value: k.kind === 'other' ? Math.max(0, k.runnerS - known) : k.runnerS,
        color: kindColor(k.kind),
      })),
    )
}

/** The workflow a scope names in the map, or null while it names none. */
export const nodeOf = (workflows: readonly TimeNode[], scope: Scope): TimeNode | null =>
  scope.repo && scope.workflow
    ? (workflows.find((w) => w.repo === scope.repo && w.label === scope.workflow) ?? null)
    : null

const nameOf = (w: TimeNode, only: boolean): { label: string; short: string } => {
  const repo = w.repo.split('/').pop() ?? w.repo
  return { label: `${repo} · ${w.label}`, short: only ? w.label : repo }
}

/** The boxes of the time map: the workflows cut by kind of step, the large steps of no known kind by their own name, or one workflow cut into its jobs and their steps. */
export const boxesOf = (workflows: readonly TimeNode[], open: TimeNode | null): TreemapNode[] => {
  if (open)
    return open.children.map((job, i) => ({
      id: `${i}`,
      label: job.label,
      value: job.runnerS,
      color: REST,
      children: job.children.map((s, k) => ({
        id: `${i}/${k}`,
        label: stepName(s.label),
        value: s.runnerS,
        color: kindColor(s.kind ?? 'other'),
      })),
    }))
  const named = new Map<string, number>()
  for (const w of workflows) named.set(w.label, (named.get(w.label) ?? 0) + 1)
  return workflows.map((w, i) => ({
    id: `${i}`,
    ...(w.rest ? { label: w.label } : nameOf(w, named.get(w.label) === 1)),
    value: w.runnerS,
    color: REST,
    children: partsOf(w, `${i}`),
  }))
}

const plain = (name: string): string => name

/** A suggestion as a person says it, with the names of the repository in the words of the server; `mark` sets them apart. */
export const titleOf = (s: Suggestion, mark: (name: string) => string = plain): string => {
  const put = (text: string, word: string, name: string): string =>
    name ? text.replace(word, () => mark(name)) : text
  switch (s.kind) {
    case 'undep':
      return `Start ${mark(s.job)} without waiting for ${mark(s.subject)}`
    case 'split':
      return `Move ${mark(stepName(s.subject))} of ${mark(s.job)} to a job of its own`
    case 'merge':
      return `Run ${mark(s.job)} inside ${mark(s.subject)}`
    case 'share':
      return `Do ${mark(stepName(s.subject))} once and share what it makes`
    default:
      return put(put(s.title, 'this job', s.job), 'this artifact', s.subject)
  }
}

/** Where a row applies, for the line under its name. */
export const placeOf = (s: { repo: string; workflow: string }): string =>
  [s.repo, s.workflow].filter(Boolean).join(' · ')

export type Effect = {
  key: 'wall' | 'money' | 'storage' | 'runner'
  text: string
  worse: boolean
}

const CENT = 10_000

/** What a change gives, the figures that move only: time on each run first, then money, storage and machine time. */
export const effectsOf = (s: Saving): Effect[] => {
  const out: Effect[] = []
  if (Math.abs(s.wallS) >= 1)
    out.push({
      key: 'wall',
      text: `${duration(Math.abs(s.wallS))} ${s.wallS > 0 ? 'faster' : 'slower'}`,
      worse: s.wallS < 0,
    })
  const [micros, per] = s.monthCostMicros === null ? [s.costMicros, 'a run'] : [s.monthCostMicros, 'a month']
  if (Math.abs(micros) >= CENT)
    out.push({
      key: 'money',
      text: `${microUsd(Math.abs(micros))} ${micros > 0 ? 'less' : 'more'} ${per}`,
      worse: micros < 0,
    })
  if (s.storageBytes > 0)
    out.push({ key: 'storage', text: `${bytes(s.storageBytes)} less stored`, worse: false })
  if (Math.abs(s.runnerS) >= 1 && out.length < 2)
    out.push({
      key: 'runner',
      text: `${duration(Math.abs(s.runnerS))} ${s.runnerS > 0 ? 'less' : 'more'} machine time`,
      worse: s.runnerS < 0,
    })
  return out
}

export const figureColumns = [
  { key: 'run', name: 'Each run', tip: 'How much sooner a run ends.' },
  {
    key: 'month',
    name: 'In 30 days',
    tip: 'The waiting saved over all runs of 30 days, at the pace of the range. The list is in this order.',
  },
  {
    key: 'runners',
    name: 'Runner cost',
    tip: 'What the runners of 30 days cost less or more, or how much less or more they work when they have no price. A range too short for a month shows one run.',
  },
] as const

export type FigureKey = (typeof figureColumns)[number]['key']

export type SavedFigure = { text: string; worse: boolean }

const timeFigure = (s: number | null): SavedFigure | null =>
  s !== null && Math.abs(s) >= 1 ? { text: signedDuration(-s), worse: s < 0 } : null

const moneyFigure = (micros: number): SavedFigure | null =>
  Math.abs(micros) >= CENT
    ? { text: `${micros > 0 ? '−' : '+'}$${(Math.abs(micros) / 1_000_000).toFixed(2)}`, worse: micros < 0 }
    : null

const ofOneRun = (f: SavedFigure | null): SavedFigure | null => f && { ...f, text: `${f.text}/run` }

/** What a change moves, as signed figures: less is a saving; null where nothing moves. Where too few days were seen to speak of a month, the runners count for one run. */
export const figuresOf = (s: Saving): Record<FigureKey, SavedFigure | null> => ({
  run: timeFigure(s.wallS),
  month: timeFigure(s.monthWallS),
  runners:
    s.monthCostMicros === null
      ? ofOneRun(moneyFigure(s.costMicros) ?? timeFigure(s.runnerS))
      : (moneyFigure(s.monthCostMicros) ?? timeFigure(s.monthRunnerS)),
})

type Tried = { reason: Reason; rate: { perMonth: number }; check: { wallS: number } }

const waitingOf = (w: Tried): number => (w.reason ? -1 : w.rate.perMonth * w.check.wallS)

/** The workflows people wait for most first; the ones without a model last. */
export const byWaiting = <T extends Tried>(workflows: readonly T[]): T[] =>
  workflows.toSorted((a, b) => waitingOf(b) - waitingOf(a))

const reasonsText: Record<Exclude<Reason, ''>, string> = {
  no_runs: 'No run that succeeded in this range',
  few_runs: 'Fewer than three runs with the same jobs',
  too_large: 'More jobs than can be worked out here',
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
