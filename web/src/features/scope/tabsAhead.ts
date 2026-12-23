import { weakMapMemoize } from '@reduxjs/toolkit'
import { useMemo } from 'react'
import { ahead, useAhead, type Needed } from '../../api/ahead'
import { api } from '../../api/api'
import { useConfig } from '../../app/config'
import { timeQuery, useTimeRange, type TimeRange } from '../../app/range'
import { useSearch } from '../../app/urlState'
import { useVariables, type Variables } from '../../app/variables'
import { useMedia } from '../../lib/media'
import { diagnosisApi } from '../diagnosis/api'
import { failuresArg, fleetFailuresApi } from '../failures/fleetApi'
import { causesOf, rowsOf } from '../failures/fleetCauses'
import type { FailuresReport } from '../failures/report'
import { fleetApi } from '../fleet/api'
import { scopeRuns } from '../fleet/derive'
import { BESIDE } from '../fleet/room'
import type { FleetData } from '../fleet/types'
import { findingsArg, insightsApi } from '../insights/api'
import { logsApi, logsArg } from '../logs/api'
import { queryIn, scopedQuery } from '../logs/scope'
import { pageOf, prsApi } from '../prs/api'
import { repoRunsApi } from '../trends/api'
import { useActiveOrg, useAllRepos } from '../workspace/org'
import { tabsOf } from './tabs'

type Place = {
  repo: string
  time: TimeRange
  org: string
  vars: Variables
  query: string
  sample: boolean
  beside: boolean
}

/** What the tabs of a repository ask for, with the log lines of the failure that stands open beside its list. */
export const repoTabs = ({ repo, time, org, vars, query, sample, beside }: Place): Needed => {
  const runs = ahead(fleetApi.endpoints.fleet, { repos: [repo] })
  const why = ahead(fleetFailuresApi.endpoints.failures, failuresArg(time, org))
  const plain = [
    ahead(api.endpoints.runs, { repo }),
    ...(tabsOf(repo).includes('prs')
      ? [
          ahead(prsApi.endpoints.prsPage, pageOf(repo, 'open'), { ofGitHub: true }),
          ahead(prsApi.endpoints.prCounts, { repo }, { ofGitHub: true }),
        ]
      : []),
    runs,
    why,
    ahead(insightsApi.endpoints.findings, findingsArg(time, org, repo)),
    ahead(repoRunsApi.endpoints.repoRuns, { repo, ...timeQuery(time) }),
    ahead(logsApi.endpoints.logSearch, logsArg(scopedQuery(query, vars), time, org)),
  ]
  const logIn = weakMapMemoize((data: FleetData | undefined, report: FailuresReport | undefined) => {
    if (!data || !report || !beside) return null
    const rows = rowsOf(scopeRuns(data.runs, vars, sample ? null : time, Date.now()), report)
    const run = causesOf(rows)[0]?.rows[0]?.run
    return run
      ? ahead(diagnosisApi.endpoints.diagnosis, { repo: run.repo, id: run.id, attempt: run.attempt })
      : null
  })
  return (state) => {
    const log = logIn(runs.answer(state).data, why.answer(state).data)
    return log ? [...plain, log] : plain
  }
}

const nothing: Needed = () => []

/** Keeps what the other tabs of a repository show ready while its page is open; the server holds nothing of one that nobody follows. */
export const useTabsAhead = (repo: string): void => {
  const known = useAllRepos().includes(repo)
  const time = useTimeRange()
  const org = useActiveOrg()
  const vars = useVariables()
  const query = queryIn(useSearch())
  const sample = useConfig().mode === 'demo'
  const beside = useMedia(BESIDE)
  useAhead(
    useMemo(
      () => (known ? repoTabs({ repo, time, org, vars, query, sample, beside }) : nothing),
      [known, repo, time, org, vars, query, sample, beside],
    ),
  )
}
