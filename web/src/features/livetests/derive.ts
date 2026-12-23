import type { JobTests, LiveTest, ProfileRow, RunTests, TestBatch, TestResult } from './types'

export const MAX_FINISHED = 2000
export const PAGE = 100

const isTest = (r: TestResult): boolean => r.name !== ''

/** Applies one live batch to the jobs of a run; `gap` is true when batches were missed and the snapshot should be fetched again. A lower number with a later clock is a sampler that was started again, which numbers its results anew. */
export const applyBatch = (
  jobs: JobTests[],
  b: TestBatch,
  now: number,
): { jobs: JobTests[]; gap: boolean } => {
  const have = jobs.find((j) => j.job_id === b.job_id)
  const again = have !== undefined && b.seq <= have.seq
  if (again && b.t <= have.t) return { jobs, gap: false }
  const before = again ? [] : (have?.finished ?? [])
  const last = before.reduce((m, r) => Math.max(m, r.seq), 0)
  const added = b.finished.filter((r) => r.seq > last)
  const next: JobTests = {
    ...b,
    finished: trim([...before, ...added], b.suite !== null),
    received_at: now,
  }
  const rest = jobs.filter((j) => j.job_id !== b.job_id)
  return {
    jobs: [...rest, next].toSorted((a, c) => a.job_id - c.job_id),
    gap: have !== undefined && !again && b.seq > have.seq + 1,
  }
}

const trim = (rs: TestResult[], suite: boolean): TestResult[] => {
  const over = rs.length - MAX_FINISHED
  if (over <= 0) return rs
  let left = over
  const kept = rs.filter((r) => {
    if (left > 0 && r.outcome !== 'fail' && !(suite && !isTest(r))) {
      left -= 1
      return false
    }
    return true
  })
  return kept.slice(left)
}

/** Applies a live batch of attempt `of` to the tests a page shows for attempt `asked`, where 0 follows the newest one. A batch of an older attempt changes nothing; the first one of a newer attempt asks for the snapshot, because every job starts over. */
export const applyEvent = (
  shown: RunTests,
  b: TestBatch,
  { of, asked, now }: { of: number; asked: number; now: number },
): { tests: RunTests; stale: boolean } => {
  const attempt = asked || shown.run_attempt || of
  if (of !== 0 && of !== attempt) return { tests: shown, stale: asked === 0 && of > attempt }
  const { jobs, gap } = applyBatch(shown.jobs, b, now)
  return { tests: { run_attempt: attempt, jobs }, stale: gap }
}

/** Seconds a running test has been going: frozen while paused, otherwise the batch value plus the time since it arrived. */
export const liveElapsed = (t: LiveTest, receivedAt: number, now: number): number =>
  t.paused ? t.elapsed_s : t.elapsed_s + Math.max(0, now - receivedAt) / 1000

export type FinishedSort = 'slowest' | 'recent' | 'failed'

/** The finished rows a job shows: its tests, or the spec files of a browser suite whose sampler sends no test. */
export const rowsOf = (job: Pick<JobTests, 'finished' | 'suite'>): TestResult[] => {
  const tests = job.finished.filter(isTest)
  return job.suite && tests.length === 0 ? job.finished : tests
}

export const sortFinished = (tests: TestResult[], by: FinishedSort): TestResult[] => {
  if (by === 'slowest') return tests.toSorted((a, b) => b.duration_s - a.duration_s || b.seq - a.seq)
  if (by === 'failed') return tests.filter((r) => r.outcome === 'fail').toSorted((a, b) => b.seq - a.seq)
  return tests.toSorted((a, b) => b.seq - a.seq)
}

export type Summary = {
  done: number
  total: number
  failed: number
  skipped: number
  slowest: TestResult | null
  pct: number
}

export const summarize = (job: JobTests): Summary => {
  const tests = rowsOf(job)
  const slowest = tests.reduce<TestResult | null>(
    (m, r) => (m === null || r.duration_s > m.duration_s ? r : m),
    null,
  )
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

/** The name of a test among those of every repository, as the address has it. */
export const speedKey = (r: Pick<ProfileRow, 'repo' | 'pkg' | 'name'>): string =>
  `${r.repo} ${r.pkg} ${r.name}`

/** A change against the runs before as whole percent with its sign, from a share such as 0.61. */
export const changeText = (share: number): string => {
  const pct = Math.round(share * 100)
  return `${pct > 0 ? '+' : pct < 0 ? '−' : ''}${Math.abs(pct)}%`
}

/** How many seconds the newest run of a test took more than the middle of its earlier runs. */
export const slowerBy = (r: Pick<ProfileRow, 'latest_s' | 'regression_pct'>): number =>
  r.latest_s - r.latest_s / (1 + r.regression_pct)
