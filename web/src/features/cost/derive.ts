import type { Scope } from '../../app/narrow'
import { costLists, type CostList } from '../../app/performance'
import { microUsd } from '../../lib/format'
import type { CostReport, CostRow } from './types'
import type { BudgetState, CostMonth } from './window'

/** Hosted and self-hosted cost of a row together, in micro-units. */
export const totalMicros = (r: CostRow): number => r.costMicros + r.selfHostedCostMicros

/** The report total in whole currency units, or null when no run was priced. */
export const reportUsd = (r: CostReport): number | null => {
  const micros = totalMicros(r.totals)
  return r.microsPerUnit > 0 && (micros > 0 || r.totals.jobs > 0) ? micros / r.microsPerUnit : null
}

const saysNothingOf: Readonly<Record<CostList, readonly (keyof Scope)[]>> = {
  repositories: ['only'],
  workflows: ['workflow'],
  runners: [],
  jobs: [],
  budgets: ['workflow', 'ref'],
}

/** The lists that say something of what the page is narrowed to, the one to start on first: one repository is not compared with others, and a budget is for all of its runs. */
export const listsOf = (scope: Scope): CostList[] =>
  costLists.filter((list) => !saysNothingOf[list].some((key) => scope[key]))

/** Basis points as a percentage with one decimal under 10 percent. */
export const bps = (v: number): string => {
  const p = v / 100
  return `${p < 10 ? p.toFixed(1) : Math.round(p)}%`
}

/** How a budget stands, in words and as a colour. */
export type BudgetLook = { text: string; tone: 'ok' | 'warn' | 'danger' }

const chances: Record<'within' | 'possible' | 'over', BudgetLook> = {
  within: { text: 'Within budget', tone: 'ok' },
  possible: { text: 'May go over', tone: 'warn' },
  over: { text: 'Going over', tone: 'danger' },
}

/** How a budget stands now and by the end of the month; null while nothing lets expect it. */
export const stateOf = (b: BudgetState | null): BudgetLook | null => {
  if (b === null) return null
  if (b.usedPct >= 100) return { text: 'Over budget', tone: 'danger' }
  return b.chance ? chances[b.chance] : null
}

/** What the month is expected to cost, or why nobody can say yet, without a full stop. */
export const forecastText = (m: CostMonth): string => {
  if (m.forecast)
    return `Expected ${microUsd(m.forecast.micros)} by the end, between ${microUsd(m.forecast.low)} and ${microUsd(m.forecast.high)}`
  return m.noForecast === 'unread_days'
    ? 'No forecast: some days of the month were not read'
    : 'No forecast before five whole days are known'
}

/** A day of the month as the page writes dates: `2026-12-22` as `Dec 22`. */
export const monthDay = (iso: string): string =>
  new Date(`${iso}T00:00:00Z`).toLocaleDateString('en-US', {
    day: 'numeric',
    month: 'short',
    timeZone: 'UTC',
  })
