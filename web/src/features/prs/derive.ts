import type { Tone } from '../../ui'
import { count, plural } from '../../lib/format'
import { sum } from '../../lib/stats'
import { isFailedItem } from '../../model/conclusion'
import type { Conclusion, RunSummary, Status } from '../../model/types'
import { elapsedAt } from '../runs/elapsed'
import {
  OPEN_PRS_LIMIT,
  type Check,
  type CheckTally,
  type PrDetail,
  type PrCounts,
  type PrState,
  type PrSummary,
} from './types'

export type PrView = 'open' | 'closed' | 'all'

export const matchesView = (state: PrState, view: PrView): boolean =>
  view === 'all' || (view === 'open' ? state === 'open' : state !== 'open')

/** An instant in milliseconds, 0 for one that cannot be read. */
export const stamp = (iso: string): number => {
  const t = Date.parse(iso)
  return Number.isFinite(t) ? t : 0
}

const byRecent = (a: PrSummary, b: PrSummary): number => stamp(b.updated_at) - stamp(a.updated_at)

/** Whether a pull request is going to change by itself: a run of its latest commit goes on, or a check while it is open. */
export const goesOn = ({ pr, runs, checks }: Pick<PrDetail, 'pr' | 'runs' | 'checks'>): boolean =>
  [...runs, ...(pr.state === 'open' ? checks : [])].some((c) => c.status !== 'completed')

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

/** One or two names, or two of them and how many more there are. */
export const someOf = (names: string[]): string =>
  names.length <= 2
    ? names.join(' and ')
    : `${names.slice(0, 2).join(', ')} and ${count(names.length - 2)} more`

/** What tells one pull request from another in a list. */
export const prKey = (p: PrSummary): string => `${p.repo}#${p.number}`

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

/** The pull requests of a view: those of its state, or the open and the closed ones together. One that changed between the two answers counts as the later one says. */
export const prsIn = (view: PrView, open: PrSummary[], closed: PrSummary[]): PrSummary[] => {
  if (view !== 'all') return view === 'open' ? open : closed
  return [
    ...new Map([...open, ...closed].toSorted((a, b) => byRecent(b, a)).map((p) => [p.number, p])).values(),
  ]
}

/** The head meta of a list: how many rows are loaded and, while others remain, of how many in all. Nothing when all of them are here, which the segments say. */
export const headMeta = (
  view: PrView,
  loaded: number,
  total: number | undefined,
  hasMore: boolean,
): string => {
  if (!hasMore) return total === loaded ? '' : `${count(loaded)} shown`
  if (view === 'all')
    return total === undefined ? `${count(loaded)} shown` : `${count(loaded)} of ${count(total)}`
  return total === undefined
    ? `${count(loaded)} most recent`
    : `${count(loaded)} most recent of ${count(total)}`
}

/** What a search covers: only the rows loaded so far, which the field says while older ones remain. */
export const searchHint = (loaded: number, hasMore: boolean): string =>
  hasMore ? `Search ${loaded} loaded` : 'Search title, author or number'

/** The segment label of a state: its real total once known. */
export const segmentLabel = (name: string, counts: PrCounts | undefined, view: PrView): string =>
  counts === undefined ? name : `${name} ${count(counts[view])}`

export type RollupPart = { tone: Tone; count: number; label: string }

/** How many checks count: a skipped one had nothing to do, so nobody waits for it. */
export const countedChecks = (r: CheckTally): number => r.total - r.skipped

/** The checks that count, by how they stand. */
export const rollupParts = (r: CheckTally): RollupPart[] => [
  { tone: 'ok', count: r.success, label: 'passed' },
  { tone: 'danger', count: r.failure, label: 'failed' },
  { tone: 'info', count: r.running, label: 'running' },
  { tone: 'warn', count: r.queued, label: 'queued' },
  { tone: 'neutral', count: r.cancelled, label: 'cancelled' },
]

export const rollupText = (r: CheckTally): string => `${r.success}/${countedChecks(r)}`

export const rollupSummary = (r: CheckTally): string => {
  if (r.total === 0) return 'No checks reported yet'
  const parts = [...rollupParts(r), { count: r.skipped, label: 'skipped' }]
    .filter((p) => p.count > 0)
    .map((p) => `${p.count} ${p.label}`)
  return `${plural(r.total, 'check')}: ${parts.join(', ')}`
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

/** When a check began, null for one that waits: GitHub gives that one a start too. */
const begunAt = (c: Check): string | null => (c.status === 'in_progress' ? (c.started_at ?? null) : null)

/** The time and the money that the runs of the latest commit took, with the longest wait of one of their jobs; null for what the server does not know. */
export type PullFigures = {
  wall: { seconds: number; run: number; workflow: string; runs: number }
  queue_s: number | null
  runner: { seconds: number; jobs: number } | null
  cost_usd: number | null
}

/** What the runs of the latest commit took, up to `now` for those that go on; null when nothing ran on it. */
export const figuresOf = (
  { runs, checks }: Pick<PrDetail, 'runs' | 'checks'>,
  now: number | null = null,
): PullFigures | null => {
  const longest = runs.toSorted((a, b) => elapsedAt(b, now) - elapsedAt(a, now))[0]
  if (!longest) return null
  const waits = runs.flatMap((r) => r.max_queue_s ?? [])
  const costs = runs.flatMap((r) => r.cost_usd ?? [])
  const jobs = checks.filter((c) => c.run_id !== undefined)
  const seconds = sum(jobs.map((c) => elapsedAt({ ...c, started_at: begunAt(c) }, now)))
  return {
    wall: {
      seconds: elapsedAt(longest, now),
      run: longest.id,
      workflow: longest.workflow,
      runs: runs.length,
    },
    queue_s: waits.length === 0 ? null : Math.max(...waits),
    runner: seconds === 0 ? null : { seconds, jobs: jobs.length },
    cost_usd: costs.length === 0 ? null : sum(costs),
  }
}

export type JobNode = {
  key: string
  jobId: number | null
  name: string
  status: Status
  conclusion: Conclusion | undefined
  duration_s: number
  started_at?: string | null
  required: boolean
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
  started_at?: string | null
  jobsDone: number
  jobsTotal: number
  failing: number
  jobs: JobNode[]
}

/** Whether a job keeps the branch from merging: it is required, and it failed or was cancelled. */
export const blocksMerge = (job: Pick<JobNode, 'required' | 'status' | 'conclusion'>): boolean =>
  job.required && (isFailingState(job.status, job.conclusion) || job.conclusion === 'cancelled')

const PASSING_RANK = 4

/** Display order of a job: failed 0, running 1, waiting 2, cancelled or other 3, passing 4. */
export const jobRank = (status: Status, conclusion?: Conclusion): number => {
  if (isFailingState(status, conclusion)) return 0
  if (status === 'in_progress') return 1
  if (status !== 'completed') return 2
  return conclusion === 'success' || conclusion === 'skipped' || conclusion === 'neutral' ? PASSING_RANK : 3
}

const byName = (a: string, b: string): number => a.localeCompare(b, undefined, { numeric: true })

const endOf = (c: Check): number => stamp(c.completed_at ?? '') || Number.POSITIVE_INFINITY

const brokeFirst = (a: Check, b: Check): number =>
  Number(b.required) - Number(a.required) || endOf(a) - endOf(b)

/** What needs a look first. Among the failed ones what broke first comes first, so a job that only waited for another stands after it. */
const byLook = (a: Check, b: Check): number =>
  jobRank(a.status, a.conclusion) - jobRank(b.status, b.conclusion) ||
  (isFailing(a) && brokeFirst(a, b)) ||
  byName(a.name, b.name)

const workflowRank = (w: WorkflowNode): number => {
  if (w.failing > 0) return 0
  if (w.status === 'in_progress') return 1
  return w.conclusion === 'skipped' ? 3 : 2
}

const sortWorkflows = (nodes: WorkflowNode[]): WorkflowNode[] =>
  nodes.toSorted((a, b) => workflowRank(a) - workflowRank(b) || byName(a.name, b.name))

const aggregateStatus = (checks: Check[]): Status => {
  if (checks.some((c) => c.status === 'in_progress')) return 'in_progress'
  return checks.every((c) => c.status === 'completed') ? 'completed' : 'queued'
}

const fromChecks = (detail: PrDetail): WorkflowNode[] =>
  groupChecks(detail.checks, detail.runs).map((g) => {
    const jobs = g.checks.toSorted(byLook).map((c) => ({
      key: `check:${c.id}`,
      jobId: c.job_id ?? null,
      name: c.name,
      status: c.status,
      conclusion: c.conclusion,
      duration_s: c.duration_s,
      started_at: begunAt(c),
      required: c.required,
      url: c.url || null,
    }))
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
      started_at: g.run ? startOf(g.run) : (g.checks.flatMap((c) => begunAt(c) ?? []).toSorted()[0] ?? null),
      jobsDone,
      jobsTotal: g.checks.length,
      failing: g.failing,
      jobs,
    }
  })

const startOf = (r: RunSummary): string => r.started_at ?? r.created_at

const jobless = (r: RunSummary): WorkflowNode => ({
  key: `run:${r.id}`,
  runId: r.id,
  number: r.number,
  attempt: r.attempt,
  name: r.workflow,
  status: r.status,
  conclusion: r.conclusion,
  duration_s: r.duration_s,
  started_at: startOf(r),
  jobsDone: 0,
  jobsTotal: 0,
  failing: isFailingState(r.status, r.conclusion) ? 1 : 0,
  jobs: [],
})

/** Workflow runs with their jobs, what needs a look first. A run without a job, because it waits or failed to start, has its place too. */
export const workflowTree = (detail: PrDetail): WorkflowNode[] => {
  const nodes = fromChecks(detail)
  const known = new Set(nodes.map((n) => n.runId))
  return sortWorkflows([...nodes, ...detail.runs.filter((r) => !known.has(r.id)).map(jobless)])
}

/** What the workflow list holds: the runs with their jobs, then the checks of other apps. */
export const treeSummary = (nodes: readonly WorkflowNode[]): string | undefined => {
  const runs = nodes.filter((n) => n.runId !== null)
  const jobsIn = (of: readonly WorkflowNode[]) => of.reduce((n, w) => n + w.jobsTotal, 0)
  const others = jobsIn(nodes.filter((n) => n.runId === null))
  const parts = [
    ...(runs.length > 0 ? [plural(runs.length, 'run'), plural(jobsIn(runs), 'job')] : []),
    ...(others > 0 ? [plural(others, 'other check')] : []),
  ]
  return parts.length > 0 ? parts.join(' · ') : undefined
}

/** The jobs that need a look, as sorted, and the passing ones, the longest first. */
export const splitPassing = (jobs: readonly JobNode[]): { open: JobNode[]; passing: JobNode[] } => {
  const open = jobs.filter((j) => jobRank(j.status, j.conclusion) !== PASSING_RANK)
  const passing = jobs.filter((j) => !open.includes(j))
  return { open, passing: passing.toSorted((a, b) => b.duration_s - a.duration_s || byName(a.name, b.name)) }
}

/** The workflows that are open at first: every one that failed or goes on, and when all is well the longest one. */
export const openAtFirst = (nodes: readonly WorkflowNode[]): string[] => {
  const look = nodes.filter((n) => n.failing > 0 || n.status !== 'completed')
  if (look.length > 0) return look.map((n) => n.key)
  const longest = nodes.toSorted((a, b) => b.duration_s - a.duration_s)[0]
  return longest ? [longest.key] : []
}
