import type { Tone } from '../../ui'
import { bytes, duration, pct, plural, usd } from '../../lib/format'
import { isFailedItem } from '../../model/conclusion'
import type { Conclusion, Severity, RunSummary, Status } from '../../model/types'
import {
  OPEN_PRS_LIMIT,
  type Check,
  type CheckTally,
  type PrDetail,
  type PrFinding,
  type PrCounts,
  type PrState,
  type PrSummary,
} from './types'

export type PrView = 'open' | 'closed' | 'all'

export const matchesView = (state: PrState, view: PrView): boolean =>
  view === 'all' || (view === 'open' ? state === 'open' : state !== 'open')

const stamp = (iso: string): number => {
  const t = Date.parse(iso)
  return Number.isFinite(t) ? t : 0
}

const byRecent = (a: PrSummary, b: PrSummary): number => stamp(b.updated_at) - stamp(a.updated_at)

export const selectPrs = (prs: PrSummary[], repo: string, view: PrView): PrSummary[] =>
  prs.filter((p) => p.repo === repo && matchesView(p.state, view)).toSorted(byRecent)

/** What one repository answered when it was asked for its open pull requests. */
export type OpenPrsAnswer = { repo: string; prs: PrSummary[] | null; error?: unknown }

/** The open pull requests of several repositories, most recently updated first, with the repositories that have more of them than one answer holds and those without an answer. */
export type OpenPrs = { prs: PrSummary[]; truncated: string[]; unreachable: string[] }

/** The answers of the repositories as one, or what went wrong when none of them could be read. */
export const joinOpenPrs = (answers: readonly OpenPrsAnswer[]): { data: OpenPrs } | { error: unknown } => {
  const missing = answers.filter((a) => a.prs === null)
  const error = missing.length === answers.length ? missing[0]?.error : undefined
  if (error) return { error }
  return {
    data: {
      prs: answers
        .flatMap((a) => a.prs ?? [])
        .filter((p) => matchesView(p.state, 'open'))
        .toSorted((a, b) => byRecent(a, b) || a.repo.localeCompare(b.repo) || b.number - a.number),
      truncated: answers.filter((a) => (a.prs?.length ?? 0) >= OPEN_PRS_LIMIT).map((a) => a.repo),
      unreachable: missing.map((a) => a.repo),
    },
  }
}

/** What tells one pull request from another in a list. */
export const prKey = (p: PrSummary): string => `${p.repo}#${p.number}`

export type PrSortKey = 'updated' | 'repo' | 'title' | 'number' | 'author'
export type PrSort = { key: PrSortKey; dir: 'asc' | 'desc' }

export const DEFAULT_PR_SORT: PrSort = { key: 'updated', dir: 'desc' }

const compareBy = (key: PrSortKey, a: PrSummary, b: PrSummary): number => {
  switch (key) {
    case 'updated':
      return stamp(a.updated_at) - stamp(b.updated_at)
    case 'repo':
      return a.repo.localeCompare(b.repo)
    case 'title':
      return a.title.localeCompare(b.title, undefined, { sensitivity: 'base' })
    case 'author':
      return a.author.localeCompare(b.author, undefined, { sensitivity: 'base' })
    case 'number':
      return a.number - b.number
    default:
      return 0
  }
}

/** The pull requests ordered by one column; ties fall back to repository then number so the order is stable. */
export const sortPrs = (prs: readonly PrSummary[], sort: PrSort): PrSummary[] => {
  const sign = sort.dir === 'asc' ? 1 : -1
  return prs.toSorted(
    (a, b) => sign * compareBy(sort.key, a, b) || a.repo.localeCompare(b.repo) || b.number - a.number,
  )
}

/** The sort after a header press: the active column flips direction, another starts at its natural direction. */
export const toggleSort = (sort: PrSort, key: PrSortKey): PrSort => {
  if (sort.key === key) return { key, dir: sort.dir === 'asc' ? 'desc' : 'asc' }
  return { key, dir: key === 'updated' || key === 'number' ? 'desc' : 'asc' }
}

/** The pull requests whose title, repository, author, branch or number contains every word of the query. */
export const searchPrs = (prs: PrSummary[], query: string): PrSummary[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean)
  if (words.length === 0) return prs
  return prs.filter((p) => {
    const hay = `${p.title} ${p.repo} ${p.author} ${p.branch} #${p.number}`.toLowerCase()
    return words.every((w) => hay.includes(w))
  })
}

/** The newest page followed by the older pages loaded after it, without repeating a pull request that moved between pages. */
export const joinPages = (newest: PrSummary[], older: PrSummary[]): PrSummary[] => {
  const seen = new Set(newest.map((p) => p.number))
  return [...newest, ...older.filter((p) => !seen.has(p.number))]
}

/** The head meta of a list: how many rows are loaded and, while older ones remain, of how many in all. */
export const headMeta = (loaded: number, total: number | undefined, hasMore: boolean): string => {
  if (!hasMore) return `${loaded} shown`
  return total === undefined ? `${loaded} most recent` : `${loaded} most recent of ${total}`
}

/** What a search covers: only the rows loaded so far, which the field says while older ones remain. */
export const searchHint = (loaded: number, hasMore: boolean): string =>
  hasMore ? `Search ${loaded} loaded` : 'Search title, author or number'

/** The segment label of a state: its real total once known. */
export const segmentLabel = (name: string, counts: PrCounts | undefined, view: PrView): string =>
  counts === undefined ? name : `${name} ${counts[view]}`

export type RollupPart = { tone: Tone; count: number; label: string }

export const rollupParts = (r: CheckTally): RollupPart[] => [
  { tone: 'ok', count: r.success, label: 'passed' },
  { tone: 'danger', count: r.failure, label: 'failed' },
  { tone: 'info', count: r.running, label: 'running' },
  { tone: 'warn', count: r.queued, label: 'queued' },
  { tone: 'neutral', count: r.skipped + r.cancelled, label: 'skipped or cancelled' },
]

export const rollupText = (r: CheckTally): string => `${r.success}/${r.total}`

export const rollupSummary = (r: CheckTally): string => {
  if (r.total === 0) return 'No checks reported yet'
  const parts = rollupParts(r)
    .filter((p) => p.count > 0)
    .map((p) => `${p.count} ${p.label}`)
  return `${r.total} checks: ${parts.join(', ')}`
}

export type CheckGroup = {
  key: string
  label: string
  runId: number | null
  run: RunSummary | null
  checks: Check[]
  failing: number
}

/** True when a finished status and conclusion mean the job failed. */
export const isFailingState = (status: Status, conclusion?: Conclusion): boolean =>
  isFailedItem({ status, conclusion }) || (status === 'completed' && conclusion === 'startup_failure')

const isFailing = (c: Check): boolean => isFailingState(c.status, c.conclusion)

export const groupChecks = (checks: Check[], runs: RunSummary[]): CheckGroup[] => {
  const byRun = new Map(runs.map((r) => [r.id, r]))
  const groups = new Map<string, CheckGroup>()
  for (const c of checks) {
    const runId = c.run_id ?? null
    const run = runId === null ? null : (byRun.get(runId) ?? null)
    const key = runId === null ? `app:${c.app}` : `run:${runId}`
    const label = run ? run.workflow : c.app || 'Other checks'
    const g = groups.get(key) ?? { key, label, runId, run, checks: [], failing: 0 }
    g.checks.push(c)
    if (isFailing(c)) g.failing += 1
    groups.set(key, g)
  }
  const sorted = [...groups.values()]
  for (const g of sorted)
    g.checks.sort((a, b) => Number(isFailing(b)) - Number(isFailing(a)) || a.name.localeCompare(b.name))
  return sorted.toSorted((a, b) => Number(b.failing > 0) - Number(a.failing > 0))
}

export type StatKey = 'wall' | 'queue' | 'runner' | 'billed' | 'cpu' | 'memory' | 'disk'

export type StatCell = {
  key: StatKey
  label: string
  value: string
  detail: string | null
  hint: string
  group: 'time' | 'resource'
  quiet: boolean
}

const timeCell = (key: StatKey, label: string, hint: string, seconds: number | null): StatCell => ({
  key,
  label,
  value: duration(seconds),
  detail: null,
  hint,
  group: 'time',
  quiet: seconds === null,
})

/** The compact stat strip of a pull request: time cells first, then the sampled resource cells. */
export const statCells = (detail: PrDetail): StatCell[] => {
  const s = detail.summary
  const wall = s
    ? s.wall_s
    : detail.runs.length > 0
      ? Math.max(...detail.runs.map((r) => r.duration_s))
      : null
  const sampled = s?.has_samples === true
  const resource = (
    key: StatKey,
    label: string,
    hint: string,
    value: string,
    detailText: string,
  ): StatCell => ({
    key,
    label,
    value: sampled ? value : '–',
    detail: sampled ? detailText : null,
    hint,
    group: 'resource',
    quiet: !sampled,
  })
  return [
    timeCell('wall', 'Wall time', 'Longest of the latest workflow runs on the head commit', wall),
    timeCell('queue', 'Queue', 'Time jobs waited for a runner, summed', s ? s.queue_s : null),
    timeCell('runner', 'Runner time', 'Time jobs ran on runners, summed', s ? s.runner_s : null),
    {
      key: 'billed',
      label: 'Billed',
      value: s ? `${s.billed_min} min` : '–',
      detail: s && s.cost_usd !== null ? usd(s.cost_usd) : null,
      hint: 'Hosted runner minutes and their cost',
      group: 'time',
      quiet: s === undefined,
    },
    resource(
      'cpu',
      'CPU',
      'Average CPU use of the sampled jobs; the 95th percentile is the busiest job',
      pct(s?.cpu_avg),
      `p95 ${pct(s?.cpu_p95)}`,
    ),
    resource(
      'memory',
      'Memory peak',
      'Highest resident memory of any sampled job',
      bytes(s?.mem_peak),
      `${pct(s?.mem_peak_pct)} of total`,
    ),
    resource(
      'disk',
      'Disk I/O',
      'Bytes read from and written to disk by the sampled jobs',
      `${bytes(s?.read_bytes)} read`,
      `${bytes(s?.write_bytes)} written`,
    ),
  ]
}

export const hasQuietResources = (cells: StatCell[]): boolean =>
  cells.some((c) => c.group === 'resource' && c.quiet)

export type JobNode = {
  key: string
  jobId: number | null
  name: string
  status: Status
  conclusion: Conclusion | undefined
  duration_s: number
  progressPct: number | null
  url: string | null
}

export type WorkflowNode = {
  key: string
  runId: number | null
  number: number | undefined
  attempt: number
  name: string
  status: Status
  conclusion: Conclusion | undefined
  duration_s: number
  jobsDone: number
  jobsTotal: number
  progressPct: number | null
  failing: number
  jobs: JobNode[]
}

const PASSING_RANK = 4

/** Display order of a job: failed 0, running 1, waiting 2, cancelled or other 3, passing 4. */
export const jobRank = (status: Status, conclusion?: Conclusion): number => {
  if (isFailingState(status, conclusion)) return 0
  if (status === 'in_progress') return 1
  if (status !== 'completed') return 2
  return conclusion === 'success' || conclusion === 'skipped' || conclusion === 'neutral' ? PASSING_RANK : 3
}

const byName = (a: string, b: string): number => a.localeCompare(b, undefined, { numeric: true })

const sortJobs = (jobs: JobNode[]): JobNode[] =>
  jobs.toSorted(
    (a, b) => jobRank(a.status, a.conclusion) - jobRank(b.status, b.conclusion) || byName(a.name, b.name),
  )

const workflowRank = (w: WorkflowNode): number => {
  if (w.failing > 0) return 0
  if (w.status === 'in_progress') return 1
  return w.conclusion === 'skipped' ? 3 : 2
}

const sortWorkflows = (nodes: WorkflowNode[]): WorkflowNode[] =>
  nodes.toSorted((a, b) => workflowRank(a) - workflowRank(b) || byName(a.name, b.name))

const runPct = (status: Status, done: number, total: number, reported?: number): number | null => {
  if (reported !== undefined) return reported
  return status === 'in_progress' && total > 0 ? Math.round((done / total) * 100) : null
}

const aggregateStatus = (checks: Check[]): Status => {
  if (checks.some((c) => c.status === 'in_progress')) return 'in_progress'
  return checks.every((c) => c.status === 'completed') ? 'completed' : 'queued'
}

const fromChecks = (detail: PrDetail): WorkflowNode[] =>
  groupChecks(detail.checks, detail.runs).map((g) => {
    const jobs = sortJobs(
      g.checks.map((c) => ({
        key: `check:${c.id}`,
        jobId: c.job_id ?? null,
        name: c.name,
        status: c.status,
        conclusion: c.conclusion,
        duration_s: c.duration_s,
        progressPct: null,
        url: c.url || null,
      })),
    )
    const status = g.run?.status ?? aggregateStatus(g.checks)
    const jobsDone = g.checks.filter((c) => c.status === 'completed').length
    return {
      key: g.key,
      runId: g.runId,
      number: g.run?.number,
      attempt: g.run?.attempt ?? 0,
      name: g.label,
      status,
      conclusion: g.run ? g.run.conclusion : g.failing > 0 ? 'failure' : 'success',
      duration_s: g.run?.duration_s ?? Math.max(0, ...g.checks.map((c) => c.duration_s)),
      jobsDone,
      jobsTotal: g.checks.length,
      progressPct: runPct(status, jobsDone, g.checks.length),
      failing: g.failing,
      jobs,
    }
  })

const jobless = (r: RunSummary): WorkflowNode => ({
  key: `run:${r.id}`,
  runId: r.id,
  number: r.number,
  attempt: r.attempt,
  name: r.workflow,
  status: r.status,
  conclusion: r.conclusion,
  duration_s: r.duration_s,
  jobsDone: 0,
  jobsTotal: 0,
  progressPct: null,
  failing: isFailingState(r.status, r.conclusion) ? 1 : 0,
  jobs: [],
})

const withEveryRun = (nodes: WorkflowNode[], runs: RunSummary[]): WorkflowNode[] => {
  const known = new Set(nodes.map((n) => n.runId))
  return sortWorkflows([...nodes, ...runs.filter((r) => !known.has(r.id)).map(jobless)])
}

/** Workflow runs with their jobs, failing first; falls back to the checks when the server sends no tree. A run without a job, because it waits or failed to start, has its place too. */
export const workflowTree = (detail: PrDetail): WorkflowNode[] => {
  if (!detail.workflows) return withEveryRun(fromChecks(detail), detail.runs)
  return withEveryRun(
    detail.workflows.map((w) => {
      const jobs = sortJobs(
        w.jobs.map((j) => ({
          key: `job:${j.job_id}`,
          jobId: j.job_id,
          name: j.name,
          status: j.status,
          conclusion: j.conclusion,
          duration_s: j.duration_s,
          progressPct: j.status === 'in_progress' ? (j.progress_pct ?? null) : null,
          url: null,
        })),
      )
      return {
        key: `run:${w.run_id}`,
        runId: w.run_id,
        number: detail.runs.find((r) => r.id === w.run_id)?.number,
        attempt: w.attempt,
        name: w.workflow,
        status: w.status,
        conclusion: w.conclusion,
        duration_s: w.duration_s,
        jobsDone: w.jobs_done,
        jobsTotal: w.jobs_total,
        progressPct: runPct(w.status, w.jobs_done, w.jobs_total, w.progress_pct),
        failing: jobs.filter((j) => isFailingState(j.status, j.conclusion)).length,
        jobs,
      }
    }),
    detail.runs,
  )
}

/** What the workflow list holds: the runs with their jobs, then the checks of other apps. */
export const treeSummary = (nodes: WorkflowNode[]): string | undefined => {
  const runs = nodes.filter((n) => n.runId !== null)
  const count = (of: WorkflowNode[]) => of.reduce((n, w) => n + w.jobsTotal, 0)
  const others = count(nodes.filter((n) => n.runId === null))
  const parts = [
    ...(runs.length > 0 ? [plural(runs.length, 'run'), plural(count(runs), 'job')] : []),
    ...(others > 0 ? [plural(others, 'other check')] : []),
  ]
  return parts.length > 0 ? parts.join(' · ') : undefined
}

/** Splits sorted jobs into the rows always shown and the passing ones folded behind a button. */
export const capPassing = (jobs: JobNode[], cap: number): { head: JobNode[]; rest: JobNode[] } => {
  const first = jobs.findIndex((j) => jobRank(j.status, j.conclusion) === PASSING_RANK)
  if (first === -1) return { head: jobs, rest: [] }
  return { head: jobs.slice(0, first + cap), rest: jobs.slice(first + cap) }
}

const severityRank: Record<Severity, number> = { critical: 0, high: 1, medium: 2, low: 3, info: 4 }

/** The most severe findings across the runs, then the largest time savings first. */
export const topFindings = (detail: PrDetail, limit: number): PrFinding[] =>
  (detail.findings ?? [])
    .toSorted(
      (a, b) =>
        severityRank[a.severity] - severityRank[b.severity] ||
        (b.savings.seconds ?? 0) - (a.savings.seconds ?? 0) ||
        a.id.localeCompare(b.id),
    )
    .slice(0, limit)

const endedAt = (c: Check): number => (c.completed_at ? Date.parse(c.completed_at) : Infinity)

/** Failing checks of the head commit: required ones first, then in the order they ended, so one that only waited for another comes after it. */
export const failingChecks = (detail: PrDetail): Check[] =>
  detail.checks
    .filter(isFailing)
    .toSorted(
      (a, b) =>
        Number(b.required) - Number(a.required) || endedAt(a) - endedAt(b) || byName(a.name, b.name),
    )
