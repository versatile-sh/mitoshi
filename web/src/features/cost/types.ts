import { asRecord, list, num, str, type Json } from '../../model/read'

export type CostRow = {
  repo: string
  workflow: string
  job: string
  runner: string
  jobs: number
  minutes: number
  billableMinutes: number
  costMicros: number
  selfHostedMinutes: number
  selfHostedCostMicros: number
}

export type CostPoint = CostRow & { day: string }

export type CostDriver = CostRow & { shareBps: number }

export type CostCoverage = {
  runsConsidered: number
  runsAnalysed: number
  runsFailed: number
  truncated: boolean
  pending: number
}

/** The answer of `GET /api/cost`; every money field is an integer count of micro-units of the currency. */
export type CostReport = {
  currency: string
  microsPerUnit: number
  pricesVersion: number
  totals: CostRow
  repositories: CostRow[]
  workflows: CostRow[]
  runners: CostRow[]
  trend: CostPoint[]
  drivers: CostDriver[]
  coverage: CostCoverage
}

const rowOf = (v: Json): CostRow => ({
  repo: str(v['repo']),
  workflow: str(v['workflow']),
  job: str(v['job']),
  runner: str(v['runner']),
  jobs: num(v['jobs']),
  minutes: num(v['minutes']),
  billableMinutes: num(v['billable_minutes']),
  costMicros: num(v['cost_micros']),
  selfHostedMinutes: num(v['self_hosted_minutes']),
  selfHostedCostMicros: num(v['self_hosted_cost_micros']),
})

/** Reads the cost report; a body that is not an object is an error, and a missing list reads as empty. */
export const readCost = (body: unknown): CostReport => {
  if (typeof body !== 'object' || body === null || Array.isArray(body))
    throw new Error('Unexpected cost payload from the server')
  const v = asRecord(body)
  const cov = asRecord(v['coverage'])
  return {
    currency: str(v['currency']) || 'USD',
    microsPerUnit: num(v['micros_per_unit'], 1_000_000),
    pricesVersion: num(v['prices_version']),
    totals: rowOf(asRecord(v['totals'])),
    repositories: list(v['repositories']).map(rowOf),
    workflows: list(v['workflows']).map(rowOf),
    runners: list(v['runners']).map(rowOf),
    trend: list(v['trend']).map((p) => Object.assign(rowOf(p), { day: str(p['day']) })),
    drivers: list(v['drivers']).map((d) => Object.assign(rowOf(d), { shareBps: num(d['share_bps']) })),
    coverage: {
      runsConsidered: num(cov['runs_considered']),
      runsAnalysed: num(cov['runs_analysed']),
      runsFailed: num(cov['runs_failed']),
      truncated: cov['truncated'] === true,
      pending: num(cov['pending']),
    },
  }
}
