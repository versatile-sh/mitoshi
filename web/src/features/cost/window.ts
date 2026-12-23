import type { CostBy } from '../../app/performance'
import type { Series } from '../../lib/chart'
import { shortRepo } from '../../lib/repo'
import { asRecord, list, num, numOrNull, str, texts, type Json } from '../../model/read'
import { colorsOf, REST_COLOR } from '../performance/colors'
import { readReads, readSampled, type Reads, type Sampled } from '../performance/reads'

/** What one repository, workflow or runner class cost on each day; a band with `other` is the rest together. */
export type Band = { name: string; other: number; micros: number[]; total: number }

export type Share = {
  repo: string
  workflow: string
  runner: string
  runs: number
  minutes: number
  micros: number
  estimated: number
}

export type LostPart = { runs: number; jobs: number; micros: number; shareBps: number }

export type JobCost = {
  repo: string
  workflow: string
  job: string
  jobs: number
  micros: number
  shareBps: number
}

export type RepoPulls = { repo: string; merged: number; perPull: number | null }

export type CostWindow = {
  since: string
  until: string
  microsPerUnit: number
  days: string[]
  runs: number
  estimatedRuns: number
  total: number
  estimated: number
  minutes: number
  bands: Record<CostBy, Band[]>
  tables: Record<CostBy, Share[]>
  jobs: JobCost[]
  lost: { reruns: LostPart; cancelled: LostPart; rounding: LostPart; micros: number; shareBps: number }
  pulls: { merged: number; perPull: number | null; repositories: RepoPulls[] }
  pullReads: Reads
  unpriced: number
  partialBefore: string | null
  coverage: Sampled
  reads: Reads
}

const numbers = (v: unknown): number[] => (Array.isArray(v) ? v.map((x) => num(x)) : [])

/** The name of a row whatever it stands for: a repository, a workflow with its repository, or a runner class. */
export const nameOfShare = (r: { repo: string; workflow: string; runner: string }): string =>
  r.runner || [r.repo, r.workflow].filter(Boolean).join(' · ')

const band = (r: Json): Band => {
  const other = num(r.other)
  const named = { repo: str(r.repo), workflow: str(r.workflow), runner: str(r.runner) }
  return {
    name: other > 0 ? `${other} others` : nameOfShare(named),
    other,
    micros: numbers(r.micros),
    total: num(r.total_micros),
  }
}

const share = (r: Json): Share => ({
  repo: str(r.repo),
  workflow: str(r.workflow),
  runner: str(r.runner),
  runs: num(r.runs),
  minutes: num(r.billed_minutes),
  micros: num(r.cost_micros),
  estimated: num(r.estimated_micros),
})

const lostPart = (v: unknown): LostPart => {
  const r = asRecord(v)
  return { runs: num(r.runs), jobs: num(r.jobs), micros: num(r.cost_micros), shareBps: num(r.share_bps) }
}

export const readCostWindow = (body: unknown): CostWindow => {
  const r = asRecord(body)
  const tables = asRecord(r.tables)
  const lost = asRecord(r.lost)
  const pulls = asRecord(r.pulls)
  return {
    since: str(r.since),
    until: str(r.until),
    microsPerUnit: num(r.micros_per_unit) || 1_000_000,
    days: texts(r.days),
    runs: num(r.runs),
    estimatedRuns: num(r.estimated_runs),
    total: num(r.total_micros),
    estimated: num(r.estimated_total_micros),
    minutes: num(r.billed_minutes),
    bands: {
      repositories: list(r.repositories).map(band),
      workflows: list(r.workflows).map(band),
      runners: list(r.runners).map(band),
    },
    tables: {
      repositories: list(tables.repositories).map(share),
      workflows: list(tables.workflows).map(share),
      runners: list(tables.runners).map(share),
    },
    jobs: list(r.jobs).map((j) => ({
      repo: str(j.repo),
      workflow: str(j.workflow),
      job: str(j.job),
      jobs: num(j.jobs),
      micros: num(j.cost_micros),
      shareBps: num(j.share_bps),
    })),
    lost: {
      reruns: lostPart(lost.reruns),
      cancelled: lostPart(lost.cancelled),
      rounding: lostPart(lost.rounding),
      micros: num(lost.cost_micros),
      shareBps: num(lost.share_bps),
    },
    pulls: {
      merged: num(pulls.merged),
      perPull: numOrNull(pulls.per_pull_micros),
      repositories: list(pulls.repositories).map((p) => ({
        repo: str(p.repo),
        merged: num(p.merged),
        perPull: numOrNull(p.per_pull_micros),
      })),
    },
    pullReads: readReads(r.pull_reads),
    unpriced: num(r.unpriced),
    partialBefore: str(r.partial_before) || null,
    coverage: readSampled(r.coverage),
    reads: readReads(r.reads),
  }
}

/** Whether the runs of a window have no price because none of their jobs was read, so that its sums say nothing. */
export const noJobRead = (w: CostWindow): boolean => w.runs > 0 && w.coverage.analysed === 0

/** How many parts one stack may have before its colours stop telling them apart. */
export const STACK_PARTS = 5

/** At most `most` bands: the largest by name, and the others together as the last one. */
export const foldBands = (bands: readonly Band[], most = STACK_PARTS): Band[] => {
  if (bands.length <= most) return [...bands]
  const rest = bands.slice(most - 1)
  const other = rest.reduce((n, b) => n + Math.max(1, b.other), 0)
  const days = Math.max(...rest.map((b) => b.micros.length))
  return [
    ...bands.slice(0, most - 1),
    {
      name: `${other} others`,
      other,
      micros: Array.from({ length: days }, (_, i) => rest.reduce((sum, b) => sum + (b.micros[i] ?? 0), 0)),
      total: rest.reduce((sum, b) => sum + b.total, 0),
    },
  ]
}

/** The daily bands as stacked series in dollars, each name with its own colour and the rest grey; the names leave out the owner inside `org`. */
export const costSeries = (w: CostWindow, by: CostBy, org = ''): Series[] => {
  const bands = foldBands(w.bands[by])
  const colors = colorsOf(bands.filter((b) => b.other === 0).map((b) => b.name))
  return bands.map((b) => ({
    key: b.other > 0 ? 'other' : b.name,
    label: shortRepo(b.name, org),
    color: colors.get(b.name) ?? REST_COLOR,
    values: b.micros.map((v) => v / w.microsPerUnit),
  }))
}

export type Forecast = {
  micros: number
  low: number
  high: number
  days: number
  widthPct: number
  confidence: 'high' | 'medium' | 'low'
  expected: number[]
}

export type BudgetState = {
  micros: number
  usedPct: number
  chance: 'over' | 'possible' | 'within' | null
  crossesOn: string | null
}

export type Spend = { repo: string; soFar: number; forecast: Forecast | null; budget: BudgetState | null }

export type CostMonth = Spend & {
  month: string
  microsPerUnit: number
  days: string[]
  spent: number[]
  estimated: number
  today: number
  noForecast: string
  repositories: Spend[]
  coverage: Sampled
  reads: Reads
}

const forecast = (v: unknown): Forecast | null => {
  if (!v) return null
  const r = asRecord(v)
  const c = str(r.confidence)
  return {
    micros: num(r.cost_micros),
    low: num(r.low_micros),
    high: num(r.high_micros),
    days: num(r.days),
    widthPct: num(r.width_pct),
    confidence: c === 'high' || c === 'medium' ? c : 'low',
    expected: numbers(r.expected_micros),
  }
}

const budget = (v: unknown): BudgetState | null => {
  if (!v) return null
  const r = asRecord(v)
  const chance = str(r.chance)
  return {
    micros: num(r.budget_micros),
    usedPct: num(r.used_pct),
    chance: chance === 'over' || chance === 'possible' || chance === 'within' ? chance : null,
    crossesOn: str(r.crosses_on) || null,
  }
}

const spend = (r: Json): Spend => ({
  repo: str(r.repo),
  soFar: num(r.so_far_micros),
  forecast: forecast(r.forecast),
  budget: budget(r.budget),
})

/** The month as the server says it; `repo` is the one repository it was asked for. */
export const readCostMonth = (body: unknown, repo = ''): CostMonth => {
  const r = asRecord(body)
  const measured = numbers(r.measured_micros)
  const guessed = numbers(r.estimated_micros)
  return {
    ...spend(r),
    repo,
    month: str(r.month),
    microsPerUnit: num(r.micros_per_unit) || 1_000_000,
    days: texts(r.days),
    spent: measured.map((v, i) => v + (guessed[i] ?? 0)),
    estimated: num(r.estimated_total_micros),
    today: num(r.today),
    noForecast: str(r.no_forecast),
    repositories: list(r.repositories).map(spend),
    coverage: readSampled(r.coverage),
    reads: readReads(r.reads),
  }
}

/** The budgets of a month: the one for everything that was asked for first, then the repositories by the part of theirs that is used. */
export const budgetsOf = (m: CostMonth): Spend[] => [
  ...(m.budget ? [m] : []),
  ...m.repositories.toSorted((a, b) => (b.budget?.usedPct ?? 0) - (a.budget?.usedPct ?? 0)),
]

/** The month as two running totals in dollars: what was spent up to today, and what is expected from today to the last day. */
export const monthLines = (m: CostMonth): { spent: (number | null)[]; expected: (number | null)[] } => {
  let total = 0
  const spent: (number | null)[] = m.days.map((_, i) => {
    if (i > m.today) return null
    total += m.spent[i] ?? 0
    return total / m.microsPerUnit
  })
  if (!m.forecast) return { spent, expected: m.days.map(() => null) }
  let ahead = total
  const expected = m.days.map((_, i) => {
    if (i < m.today) return null
    ahead += m.forecast?.expected[i] ?? 0
    return ahead / m.microsPerUnit
  })
  return { spent, expected }
}
