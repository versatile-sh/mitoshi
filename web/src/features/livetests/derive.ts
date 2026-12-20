import type { SparkPoint } from '../../ui/Sparkline'
import type { HistoryPoint, JobTests, LiveTest, ProfileRow, TestBatch, TestResult } from './types'

export const MAX_FINISHED = 2000
export const PAGE = 100

/** Applies one live batch to the jobs of a run; `gap` is true when batches were missed and the snapshot should be fetched again. */
export const applyBatch = (jobs: JobTests[], b: TestBatch, now: number): { jobs: JobTests[]; gap: boolean } => {
  const have = jobs.find((j) => j.job_id === b.job_id)
  if (have && b.seq <= have.seq) return { jobs, gap: false }
  const last = have?.finished.reduce((m, r) => Math.max(m, r.seq), 0) ?? 0
  const added = b.finished.filter((r) => r.seq > last)
  const next: JobTests = {
    ...b,
    finished: trim([...(have?.finished ?? []), ...added]),
    received_at: now,
  }
  const rest = jobs.filter((j) => j.job_id !== b.job_id)
  return { jobs: [...rest, next].toSorted((a, c) => a.job_id - c.job_id), gap: have !== undefined && b.seq > have.seq + 1 }
}

const trim = (rs: TestResult[]): TestResult[] => {
  let over = rs.length - MAX_FINISHED
  if (over <= 0) return rs
  return rs.filter((r) => {
    if (over > 0 && r.outcome !== 'fail') {
      over -= 1
      return false
    }
    return true
  })
}

/** Seconds a running test has been going: frozen while paused, otherwise the batch value plus the time since it arrived. */
export const liveElapsed = (t: LiveTest, receivedAt: number, now: number): number =>
  t.paused ? t.elapsed_s : t.elapsed_s + Math.max(0, now - receivedAt) / 1000

export type FinishedSort = 'slowest' | 'recent' | 'failed'

const isTest = (r: TestResult): boolean => r.name !== ''

export const sortFinished = (rs: TestResult[], by: FinishedSort): TestResult[] => {
  const tests = rs.filter(isTest)
  if (by === 'slowest') return tests.toSorted((a, b) => b.duration_s - a.duration_s || b.seq - a.seq)
  if (by === 'failed') return tests.filter((r) => r.outcome === 'fail').toSorted((a, b) => b.seq - a.seq)
  return tests.toSorted((a, b) => b.seq - a.seq)
}

export type Summary = { done: number; total: number; failed: number; skipped: number; slowest: TestResult | null; pct: number }

export const summarize = (job: JobTests): Summary => {
  const tests = job.finished.filter(isTest)
  const slowest = tests.reduce<TestResult | null>((m, r) => (m === null || r.duration_s > m.duration_s ? r : m), null)
  const total = Math.max(job.total, job.done)
  return {
    done: job.done,
    total,
    failed: job.failed,
    skipped: tests.filter((r) => r.outcome === 'skip').length,
    slowest,
    pct: total > 0 ? Math.min(100, (job.done / total) * 100) : 0,
  }
}

/** The last two segments of a package path, enough to tell packages apart in a narrow list. */
export const shortPkg = (pkg: string): string => {
  const parts = pkg.split('/')
  return parts.length <= 2 ? pkg : `…/${parts.slice(-2).join('/')}`
}

/** Whether the job's tests come from a sampler still pushing, not from stored results or an artifact. */
export const isLive = (job: JobTests): boolean => job.runner !== 'stored' && job.runner !== 'artifact'

export const sparkOf = (h: HistoryPoint[]): SparkPoint[] =>
  h.map((p) => ({
    value: p.duration_s,
    tone: p.outcome === 'fail' ? 'danger' : 'accent',
    label: `run ${p.run_id}: ${p.duration_s.toFixed(2)}s ${p.outcome}`,
  }))

export const rowKey = (r: ProfileRow): string => `${r.repo}\u0000${r.pkg}\u0000${r.name}`

export const regressionLabel = (pct: number): string => `${pct >= 0 ? '+' : ''}${Math.round(pct * 100)}%`
