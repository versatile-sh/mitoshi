import { weakMapMemoize } from '@reduxjs/toolkit'
import { useMemo } from 'react'
import { ahead, nearest, useAhead, type Aim, type Needed } from '../../api/ahead'
import { api } from '../../api/api'
import { useConfig } from '../../app/config'
import { timeQuery, useTimeRange, type TimeRange } from '../../app/range'
import type { RepoTab } from '../../app/route'
import { useVariables, type Variables } from '../../app/variables'
import { useMedia } from '../../lib/media'
import { pageTime } from '../../lib/now'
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
import { scopedQuery } from '../logs/scope'
import { pageOf, prsApi } from '../prs/api'
import { repoRunsApi } from '../trends/api'
import { workflowsApi } from '../workflows/api'
import { useActiveOrg, useAllRepos } from '../workspace/org'
import { inStrip, tabsOf } from './tabs'

type Place = {
  repo: string
  time: TimeRange
  org: string
  vars: Variables
  sample: boolean
  beside: boolean
}

const on = (tab: RepoTab) => ({ tab })

/** What the tabs of a repository ask for, with the log lines of the failure that stands open beside its list. The lists of runs and the failures cost no request to GitHub; the rest can, when nobody read it before. */
export const repoTabs = ({ repo, time, org, vars, sample, beside }: Place): Needed => {
  const runs = ahead(fleetApi.endpoints.fleet, { repos: [repo] })
  const why = ahead(fleetFailuresApi.endpoints.failures, failuresArg(time, org))
  const plain = [
    ahead(api.endpoints.runs, { repo }),
    ahead(workflowsApi.endpoints.repoWorkflows, { repo }, on('workflows')),
    ...(tabsOf(repo).includes('prs')
      ? [
          ahead(prsApi.endpoints.prsPage, pageOf(repo, 'open'), on('prs')),
          ahead(prsApi.endpoints.prCounts, { repo }, on('prs')),
        ]
      : []),
    runs,
    why,
    ahead(insightsApi.endpoints.findings, findingsArg(time, org, repo), on('insights')),
    ahead(repoRunsApi.endpoints.repoRuns, { repo, ...timeQuery(time) }),
    ahead(logsApi.endpoints.logSearch, logsArg(scopedQuery('', vars), time, org), on('logs')),
  ]
  const logIn = weakMapMemoize((data: FleetData | undefined, report: FailuresReport | undefined) => {
    if (!data || !report || !beside) return null
    const rows = rowsOf(scopeRuns(data.runs, vars, sample ? null : time, pageTime()), report)
    const run = causesOf(rows)[0]?.rows[0]?.run
    if (!run) return null
    const { id, attempt } = run
    return ahead(diagnosisApi.endpoints.diagnosis, { repo: run.repo, id, attempt }, on('failures'))
  })
  return (state) => {
    const log = logIn(runs.answer(state).data, why.answer(state).data)
    return log ? [...plain, log] : plain
  }
}

const nothing: Needed = () => []

/** Keeps what the other tabs of a repository show ready while its page is open on `tab`; the server holds nothing of one that nobody follows. */
export const useTabsAhead = (repo: string, tab: RepoTab): Aim => {
  const known = useAllRepos().includes(repo)
  const time = useTimeRange()
  const org = useActiveOrg()
  const vars = useVariables()
  const sample = useConfig().mode === 'demo'
  const beside = useMedia(BESIDE)
  return useAhead(
    useMemo(
      () => (known ? repoTabs({ repo, time, org, vars, sample, beside }) : nothing),
      [known, repo, time, org, vars, sample, beside],
    ),
    nearest(inStrip(repo), tab),
  )
}
