import { list, num, str, texts } from '../../model/read'
import type { Framework, Totals } from './types'

/** The part of a machine's report that one job also sent live. */
export type MachineJob = { job_id: number; specs: number; totals: Totals }

/** When a test of a report ended; null when the report has no times. */
export type Moment = { test: string; at: string | null }

/** One machine whose report arrived while its run still goes, with the jobs that sent the same results live and its newest failed and flaky tests. */
export type MachineReport = {
  framework: Framework
  machine: string
  shard: number
  projects: string[]
  specs: number
  totals: Totals
  jobs: MachineJob[]
  trouble: Moment[]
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
    trouble: list(m['trouble']).map((t) => ({ test: str(t['test']), at: str(t['at']) || null })),
  }))
}
