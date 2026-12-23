import { plural } from '../../lib/format'
import { asRecord, list, num, numOrNull, str, type Json } from '../../model/read'
import { readReads, readSampled, type Reads, type Sampled } from '../performance/reads'

const verdicts = ['memory', 'smaller', 'larger', 'right', 'no_samples'] as const

/** What the samples say about the runner of a job. */
export type Verdict = (typeof verdicts)[number]

/** The processor and the memory a job used, over the runs that carried samples. */
export type Usage = {
  runs: number
  samples: number
  cores: number
  memTotal: number
  memPeak: number
  cpuAvgPct: number
  cpuP95Pct: number
  cpuHotPct: number
  memPeakPct: number
}

/** One job with the runner it has and the one that fits it; `class` is empty when it should stay or when no size is known. */
export type SizedJob = {
  repo: string
  workflow: string
  job: string
  runner: string
  runs: number
  machines: number
  runnerS: number
  usage: Usage | null
  verdict: Verdict
  class: string
  needCores: number
  needMemGb: number
  durationS: number
  afterS: number
  costMicros: number
  afterCostMicros: number
  bestCase: boolean
  monthCostMicros: number | null
}

export type RunnerReport = {
  jobs: SizedJob[]
  sampledRuns: number
  sizesAsOf: string
  sizesSource: string
  coverage: Sampled
  reads: Reads
}

const usage = (v: unknown): Usage | null => {
  if (!v) return null
  const r = asRecord(v)
  return {
    runs: num(r.runs),
    samples: num(r.samples),
    cores: num(r.cores),
    memTotal: num(r.mem_total),
    memPeak: num(r.mem_peak),
    cpuAvgPct: num(r.cpu_avg_pct),
    cpuP95Pct: num(r.cpu_p95_pct),
    cpuHotPct: num(r.cpu_hot_pct),
    memPeakPct: num(r.mem_peak_pct),
  }
}

const job = (r: Json): SizedJob => {
  const s = asRecord(r.sizing)
  return {
    repo: str(r.repo),
    workflow: str(r.workflow),
    job: str(r.job),
    runner: str(r.class),
    runs: num(r.runs),
    machines: num(r.legs, 1),
    runnerS: num(r.runner_s),
    usage: usage(r.usage),
    verdict: verdicts.find((v) => v === s.verdict) ?? 'no_samples',
    class: str(s.class),
    needCores: num(s.need_cores),
    needMemGb: num(s.need_mem_gb),
    durationS: num(s.duration_s),
    afterS: num(s.after_s),
    costMicros: num(s.cost_micros),
    afterCostMicros: num(s.after_cost_micros),
    bestCase: s.best_case === true,
    monthCostMicros: numOrNull(r.month_cost_micros),
  }
}

/** Reads `GET /api/tuning/runners`. */
export const readRunners = (body: unknown): RunnerReport => {
  const r = asRecord(body)
  return {
    jobs: list(r.jobs).map(job),
    sampledRuns: num(r.sampled_runs),
    sizesAsOf: str(r.sizes_as_of),
    sizesSource: str(r.sizes_source),
    coverage: readSampled(r.coverage),
    reads: readReads(r.reads),
  }
}

export const runnerFilters = ['all', 'change', 'sampled', 'unknown'] as const
export type RunnerFilter = (typeof runnerFilters)[number]

const sampled = (j: SizedJob): boolean => j.usage !== null

const moves = ({ verdict }: SizedJob): boolean => verdict !== 'right' && verdict !== 'no_samples'

/** The jobs of a filter: those to move to another runner, those that were measured, or those that never were. */
export const pickJobs = (jobs: readonly SizedJob[], filter: RunnerFilter): SizedJob[] => {
  switch (filter) {
    case 'change':
      return jobs.filter(moves)
    case 'sampled':
      return jobs.filter(sampled)
    case 'unknown':
      return jobs.filter((j) => !sampled(j))
    default:
      return [...jobs]
  }
}

/** How the runner fits a job, the runner to move it to when another one does, and why. */
export const verdictText = (
  j: SizedJob,
): { fit: string; to: string; why: string; tone: 'danger' | 'warn' | 'neutral' } => {
  const need = `It needs ${j.needCores} ${j.needCores === 1 ? 'core' : 'cores'} and ${j.needMemGb} GB: a quarter more memory than it ever used.`
  switch (j.verdict) {
    case 'memory':
      return {
        fit: 'Memory full',
        to: j.class || 'More memory',
        why: `Its memory was almost full, so it can be killed at any time. ${need}`,
        tone: 'danger',
      }
    case 'smaller':
      return {
        fit: 'Too large',
        to: j.class || 'A smaller one',
        why: `${need} A smaller runner keeps its time within a tenth.`,
        tone: 'neutral',
      }
    case 'larger':
      return {
        fit: 'CPU full',
        to: j.class || 'More cores',
        why: `Its processor was full for ${Math.round(j.usage?.cpuHotPct ?? 0)}% of the time, so more cores can make it faster. The time shown is the best case.`,
        tone: 'warn',
      }
    case 'right':
      return {
        fit: 'Right size',
        to: '',
        why: `${need} No other size is clearly faster or cheaper.`,
        tone: 'neutral',
      }
    default:
      return {
        fit: j.usage ? 'Too short to judge' : 'Not measured',
        to: '',
        why: j.usage
          ? `It was measured only ${plural(j.usage.samples, 'time')}: too few to say which runner fits it.`
          : 'The processor and the memory of this job were not measured yet.',
        tone: 'neutral',
      }
  }
}
