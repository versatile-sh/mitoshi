import { useState } from 'react'
import { api, pendingPoll } from '../../api/api'
import { timeQuery, useTimeRange, type TimeQuery } from '../../app/range'
import { sameOrg } from '../../lib/workspace'
import { ownerOf } from '../../lib/repo'
import { onPage } from '../../lib/now'
import { underWorkflow, workflowOf } from '../../lib/workflow'
import { isLocalRepo } from '../fleet/derive'
import type { Answer } from '../fleet/firstRead'
import { useActiveOrg } from '../workspace/org'
import { readPanels } from './panelConfig'
import type { Overview, PanelSpec, RepoCardData } from './types'

const underOwnWorkflow = (card: RepoCardData): RepoCardData => ({
  ...card,
  ...(card.last_run ? { last_run: underWorkflow(card.last_run) } : {}),
  ...(card.reason?.workflow
    ? { reason: { ...card.reason, workflow: workflowOf(card.reason.workflow) } }
    : {}),
  ...(card.history ? { history: { ...card.history, main: underWorkflow(card.history.main) } } : {}),
})

const overviewApi = api.injectEndpoints({
  endpoints: (b) => ({
    overview: b.query<Overview, TimeQuery & { org: string }>({
      query: ({ since, until, org }) => ({ path: 'overview', params: { since, until, org } }),
      transformResponse: (body: Overview) => ({ ...body, repos: body.repos.map(underOwnWorkflow) }),
      providesTags: ['Live'],
    }),
    panels: b.query<readonly PanelSpec[], void>({
      query: () => ({ path: 'config' }),
      transformResponse: (body: unknown) => readPanels(body),
    }),
  }),
})

export const { useOverviewQuery, usePanelsQuery } = overviewApi

const scopes = new WeakMap<Overview, Map<string, Overview>>()

const scoped = (data: Overview, org: string): Overview => {
  const known = scopes.get(data)?.get(org)
  if (known) return known
  const next = { ...data, repos: data.repos.filter((r) => sameOrg(ownerOf(r.repo), org)) }
  const byOrg = scopes.get(data) ?? new Map<string, Overview>()
  byOrg.set(org, next)
  scopes.set(data, byOrg)
  return next
}

/** The overview of the organization the portal is working in; the server already scopes it, and a server that does not is scoped here. */
export const useOverview = () => {
  const org = useActiveOrg()
  const [pending, setPending] = useState(0)
  const result = useOverviewQuery({ ...timeQuery(useTimeRange()), org }, { ...pendingPoll(pending) })
  const reported = result.data?.pending ?? 0
  if (reported !== pending) setPending(reported)
  return { ...result, data: result.data ? scoped(result.data, org) : result.data }
}

/** When the overview on screen was asked for, whether a newer one is on its way, and whether it knows a repository that was read. */
export const useOverviewProgress = (): Answer => {
  const org = useActiveOrg()
  return useOverviewQuery(
    { ...timeQuery(useTimeRange()), org },
    {
      selectFromResult: (r) => ({
        started: r.startedTimeStamp ?? 0,
        fetching: r.isFetching,
        holds: (r.currentData?.repos ?? []).some((card) => !card.unread && !isLocalRepo(card.repo)),
      }),
    },
  )
}

/** When the overview on screen was read, in the time of the page. */
export const useOverviewReadAt = (): number | undefined => {
  const org = useActiveOrg()
  const { at } = useOverviewQuery(
    { ...timeQuery(useTimeRange()), org },
    { selectFromResult: (r) => ({ at: r.fulfilledTimeStamp }) },
  )
  return at === undefined ? undefined : onPage(at)
}

/** Only the overview data: a reader that never shows the fetch state does not render again when a refetch starts or ends. */
export const useOverviewData = (): Overview | undefined => {
  const org = useActiveOrg()
  const [pending, setPending] = useState(0)
  const { data } = useOverviewQuery(
    { ...timeQuery(useTimeRange()), org },
    { selectFromResult: (result) => ({ data: result.data }), ...pendingPoll(pending) },
  )
  const reported = data?.pending ?? 0
  if (reported !== pending) setPending(reported)
  return data ? scoped(data, org) : data
}

/** Whether it is known that the reader follows no repository. */
export const useNoneFollowed = (): boolean => useOverviewData()?.repos.length === 0
