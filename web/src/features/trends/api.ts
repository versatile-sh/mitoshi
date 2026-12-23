import { useMemo, useState } from 'react'
import { api, narrow, pendingPoll, useRunsQuery } from '../../api/api'
import { useConfig } from '../../app/config'
import { timeQuery, useTimeRange, type TimeQuery } from '../../app/range'
import { useVariables, type Variables } from '../../app/variables'
import { useNow } from '../../lib/now'
import { askedWorkflow, underWorkflow, workflowOf } from '../../lib/workflow'
import { isQueueReport, isStatsReport } from '../../model/guards'
import type { QueueReport, RunSummary, StatsReport } from '../../model/types'
import { scopeRuns } from '../fleet/derive'

export const RUN_LIMIT = 200

const none: Variables = { repo: [], workflow: [], branch: [], event: [], actor: [], ref: [] }

type RepoRunsArg = TimeQuery & { repo: string }

type StatsArg = TimeQuery & { repo: string; workflow?: string | undefined; ref?: string | undefined }

export const repoRunsApi = api.injectEndpoints({
  endpoints: (b) => ({
    repoRuns: b.query<RunSummary[], RepoRunsArg>({
      query: ({ repo, since, until }) => ({ path: 'runs', params: { repo, since, until, limit: RUN_LIMIT } }),
      transformResponse: (runs: RunSummary[]) => runs.map(underWorkflow),
      providesTags: ['Live'],
    }),
    stats: b.query<StatsReport, StatsArg>({
      query: ({ repo, since, until, workflow, ref }) => ({
        path: 'stats',
        params: { repo, since, until, workflow, ref },
      }),
      transformResponse: narrow(isStatsReport, 'stats'),
    }),
    queue: b.query<QueueReport, TimeQuery & { repo: string }>({
      query: ({ repo, since, until }) => ({ path: 'queue', params: { repo, since, until } }),
      transformResponse: narrow(isQueueReport, 'queue'),
    }),
  }),
})

export const { useRepoRunsQuery, useStatsQuery, useQueueQuery } = repoRunsApi

/** Queue wait and saturation for the selected range: of one repository, or of every readable one when `repo` is empty. */
export const useQueue = (repo: string) => {
  const time = useTimeRange()
  const [pending, setPending] = useState(0)
  const result = useQueueQuery(
    { repo, ...timeQuery(time) },
    { refetchOnMountOrArgChange: 60, ...pendingPoll(pending) },
  )
  const reported = result.data?.coverage.pending ?? 0
  if (reported !== pending) setPending(reported)
  return result
}

/** Every run the server holds for the repository in the selected time range, narrowed by the URL variables unless `filtered` is off. */
export const useRepoRuns = (repo: string, filtered = true) => {
  const { mode } = useConfig()
  const time = useTimeRange()
  const vars = useVariables()
  const now = useNow(60_000)
  const result = useRepoRunsQuery({ repo, ...timeQuery(time) }, { skip: !repo })
  const data = result.data
  const runs = useMemo(
    () =>
      scopeRuns(data ?? [], filtered ? { ...vars, repo: [repo] } : none, mode === 'demo' ? null : time, now),
    [data, vars, repo, mode, time, filtered, now],
  )
  return { ...result, runs, held: data?.length ?? 0 }
}

const only = (values: string[]): string | undefined => (values.length === 1 ? values[0] : undefined)

/** Jobs and runners of the repository for the selected range, plus what the server could not narrow by the variables set. */
export const useStats = (repo: string) => {
  const time = useTimeRange()
  const vars = useVariables()
  const asked = askedWorkflow(vars.workflow)
  const [pending, setPending] = useState(0)
  const result = useStatsQuery(
    { repo, ...timeQuery(time), workflow: asked, ref: only(vars.ref) },
    { skip: !repo, refetchOnMountOrArgChange: 60, ...pendingPoll(pending) },
  )
  const reported = result.data?.coverage.pending ?? 0
  if (reported !== pending) setPending(reported)
  const report = useMemo(() => {
    const data = result.data
    if (!data) return undefined
    const wanted = vars.workflow
    return wanted.length > 0 && asked === undefined
      ? { ...data, jobs: data.jobs.filter((j) => wanted.includes(workflowOf(j.workflow))) }
      : data
  }, [result.data, vars.workflow, asked])
  const unnarrowed = useMemo(() => {
    const out: string[] = []
    if (vars.ref.length > 1) out.push('branch type')
    if (vars.branch.length > 0) out.push('branch')
    if (vars.event.length > 0) out.push('event')
    if (vars.actor.length > 0) out.push('actor')
    return out
  }, [vars.ref, vars.branch, vars.event, vars.actor])
  return { ...result, report, unnarrowed, runnersByWorkflow: vars.workflow.length > 0 }
}

/** Every run the server holds for the repository, whatever the time range: its oldest tells how far back the history reaches. */
export const useHeldRuns = (repo: string, skip: boolean) => useRunsQuery({ repo }, { skip: skip || !repo })
