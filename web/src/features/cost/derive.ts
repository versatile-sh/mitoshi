import type { CostReport, CostRow } from './types'

/** Hosted and self-hosted cost of a row together, in micro-units. */
export const totalMicros = (r: CostRow): number => r.costMicros + r.selfHostedCostMicros

/** The report total in whole currency units, or null when no run was priced. */
export const reportUsd = (r: CostReport): number | null => {
  const micros = totalMicros(r.totals)
  return r.microsPerUnit > 0 && (micros > 0 || r.totals.jobs > 0) ? micros / r.microsPerUnit : null
}

/** Micro-units as dollars, the one place they become money: cents from a dollar up, and up to four decimals below it with no trailing zeros past the cents. */
export const money = (micros: number): string => {
  const v = micros / 1_000_000
  if (v >= 1) return `$${v.toFixed(2)}`
  const fixed = v.toFixed(4)
  return `$${fixed.replace(/(\.\d\d)0+$/, '$1').replace(/(\.\d\d\d)0$/, '$1')}`
}

/** Basis points as a percentage with one decimal under 10 percent. */
export const bps = (v: number): string => {
  const p = v / 100
  return `${p < 10 ? p.toFixed(1) : Math.round(p)}%`
}
