import type { ShareDatum, SparkPoint } from '../../ui'
import { plural } from '../../lib/format'
import type { CostCoverage, CostPoint, CostReport, CostRow } from './types'

/** Hosted and self-hosted cost of a row together, in micro-units. */
export const totalMicros = (r: CostRow): number => r.costMicros + r.selfHostedCostMicros

/** Whole minutes a row ran for, hosted and self-hosted. */
export const allMinutes = (r: CostRow): number => r.minutes + r.selfHostedMinutes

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

/** The share of the total a row spends, 0 to 100, for a meter. */
export const sharePct = (r: CostRow, totals: CostRow): number => {
  const total = totalMicros(totals)
  return total > 0 ? (100 * totalMicros(r)) / total : 0
}

/** The name a row is listed under for each roll-up. */
export const workflowName = (r: CostRow): string => r.workflow || '–'

/** Basis points as a percentage with one decimal under 10 percent. */
export const bps = (v: number): string => {
  const p = v / 100
  return `${p < 10 ? p.toFixed(1) : Math.round(p)}%`
}

/** The daily cost as bars, one per UTC day, each labelled with its day, cost and billable minutes. */
export const sparkOf = (trend: CostPoint[]): SparkPoint[] =>
  trend.map((p) => ({
    value: totalMicros(p),
    tone: 'accent',
    label: `${p.day}: ${money(totalMicros(p))}, ${plural(p.billableMinutes, 'billable minute')}`,
  }))

/** How the scan that fed a report was bounded, in one sentence. */
export const coverageLine = (c: CostCoverage): string => {
  const base = `Counted from the newest completed runs of the range: ${c.runsAnalysed} of ${c.runsConsidered} runs analysed`
  const unread = c.runsFailed > 0 ? `, ${c.runsFailed} could not be read` : ''
  const loading = c.pending > 0 ? `, ${c.pending} still loading` : ''
  return `${base}${unread}${loading}${c.truncated ? '. The scan hit its limit, so older runs of the range are left out.' : '.'}`
}

/** One share segment per cost row, in row order, sized by hosted and self-hosted cost together. */
export const costShares = (
  rows: readonly CostRow[],
  name: (r: CostRow) => { text: string; sub?: string },
): ShareDatum[] =>
  rows.map((r, i) => {
    const n = name(r)
    return { key: String(i), label: n.sub ? `${n.text} · ${n.sub}` : n.text, value: totalMicros(r) }
  })
