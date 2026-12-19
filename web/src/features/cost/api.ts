import { useState } from 'react'
import { api, currentTransport, pendingPoll } from '../../api/api'
import { timeQuery, useTimeRange, type TimeQuery } from '../../app/range'
import { useVariables } from '../../app/variables'
import { useActiveOrg } from '../workspace/org'
import { readCost, type CostReport } from './types'

type CostArg = TimeQuery & {
  org: string
  repo?: string | undefined
  workflow?: string | undefined
  ref?: string | undefined
}

const costApi = api.injectEndpoints({
  endpoints: (b) => ({
    cost: b.query<CostReport, CostArg>({
      query: ({ since, until, org, repo, workflow, ref }) => ({
        path: 'cost',
        params: { since, until, org, repo, workflow, ref },
      }),
      transformResponse: (body: unknown) => readCost(body),
      providesTags: ['Live'],
    }),
  }),
})

export const { useCostQuery } = costApi

const only = (values: string[]): string | undefined => (values.length === 1 ? values[0] : undefined)

/** The cost of the selected range and organization, narrowed by the repository, workflow and branch-type variables when each names one value. */
export const useCost = () => {
  const time = useTimeRange()
  const vars = useVariables()
  const org = useActiveOrg()
  const arg: CostArg = {
    ...timeQuery(time),
    org,
    repo: only(vars.repo),
    workflow: only(vars.workflow),
    ref: only(vars.ref),
  }
  const [pending, setPending] = useState(0)
  const result = useCostQuery(arg, { refetchOnMountOrArgChange: 60, ...pendingPoll(pending) })
  const reported = result.data?.coverage.pending ?? 0
  if (reported !== pending) setPending(reported)
  const unnarrowed = [
    vars.repo.length > 1 ? 'repository' : '',
    vars.workflow.length > 1 ? 'workflow' : '',
    vars.ref.length > 1 ? 'branch type' : '',
    vars.branch.length > 0 ? 'branch' : '',
    vars.event.length > 0 ? 'event' : '',
    vars.actor.length > 0 ? 'actor' : '',
  ].filter(Boolean)
  return { ...result, arg, unnarrowed }
}

/** URL of the CSV export for the arguments of a report. */
export const csvUrl = ({ since, until, org, repo, workflow, ref }: CostArg): string =>
  currentTransport().url({ path: 'cost', params: { since, until, org, repo, workflow, ref, format: 'csv' } })
