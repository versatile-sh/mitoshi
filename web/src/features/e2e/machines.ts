import { asRecord, list, num, numOrNull, str, texts } from '../../model/read'
import { outcomes, type Framework, type Outcome, type Totals } from './types'

/** The part of a machine's report that one job also sent live. */
export type MachineJob = { job_id: number; specs: number; totals: Totals }

/** When a test of a report ended; null when the report has no times. */
export type Moment = { test: string; at: string | null }

/** A spec file only a report tells of; its times are null when the report has none, and `from_attempt` is the earlier attempt that ran it, or 0. */
export type UnsentSpec = {
  spec: string
  outcome: Outcome
  duration_ms: number | null
  at: string | null
  from_attempt: number
}

/** The part of a report that no job sent live: `specs` and `totals` count all of it, `list` has its newest specs. */
export type Unsent = { specs: number; totals: Totals; list: UnsentSpec[] }

/** One machine whose report arrived while its run still goes, with the jobs that sent the same results live, what no job sent, and its newest failed and flaky tests; `from_attempt` is the earlier attempt all of it is from, or 0. */
export type MachineReport = {
  framework: Framework
  machine: string
  shard: number
  projects: string[]
  specs: number
  totals: Totals
  jobs: MachineJob[]
  unsent: Unsent | null
  trouble: Moment[]
  from_attempt: number
}

const unsentOf = (v: unknown, totals: (v: unknown) => Totals): Unsent | null => {
  const u = asRecord(v)
  if (num(u['specs']) <= 0) return null
  return {
    specs: num(u['specs']),
    totals: totals(u['totals']),
    list: list(u['list']).map((s) => ({
      spec: str(s['spec']),
      outcome: outcomes.find((o) => o === s['outcome']) ?? 'not_run',
      duration_ms: numOrNull(s['duration_ms']),
      at: str(s['at']) || null,
      from_attempt: num(s['from_attempt']),
    })),
  }
}

/** Reads the machines of a run that goes; undefined once the run ended, when its report has the last word. */
export const readMachines = (v: unknown, totals: (v: unknown) => Totals): MachineReport[] | undefined => {
  if (!Array.isArray(v)) return undefined
  return list(v).map((m) => ({
    framework: m['framework'] === 'cypress' ? 'cypress' : 'playwright',
    machine: str(m['machine']),
    shard: num(m['shard']),
    projects: texts(m['projects']),
    specs: num(m['specs']),
    totals: totals(m['totals']),
    jobs: list(m['jobs']).map((j) => ({
      job_id: num(j['job_id']),
      specs: num(j['specs']),
      totals: totals(j['totals']),
    })),
    unsent: unsentOf(m['unsent'], totals),
    trouble: list(m['trouble']).map((t) => ({ test: str(t['test']), at: str(t['at']) || null })),
    from_attempt: num(m['from_attempt']),
  }))
}
