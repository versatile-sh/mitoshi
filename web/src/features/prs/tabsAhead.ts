import { weakMapMemoize } from '@reduxjs/toolkit'
import { useCallback, useMemo } from 'react'
import { ahead, nearest, useAhead, type Aim, type Needed } from '../../api/ahead'
import { api } from '../../api/api'
import type { PrTab } from '../../app/route'
import type { RunView } from '../../model/types'
import { runCacheApi } from '../performance/runCacheApi'
import { graphApi, graphArg } from '../run/canvas/graphApi'
import { filesOf, prsApi } from './api'
import { commitRuns, isPipelineTab, latestAttempt, pickRun } from './pipeline'
import type { PrRuns, PrSummary } from './types'

const STRIP = ['overview', 'pipeline', 'tests', 'files']

const on = (tab: PrTab) => ({ tab })

const pipelineOf = (repo: string, number: number): Needed => {
  const runs = ahead(prsApi.endpoints.prRuns, { repo, number }, on('pipeline'))
  const runIn = weakMapMemoize((data: PrRuns | undefined) => {
    const picked = pickRun((data?.commits ?? []).map(commitRuns))
    return picked ? ahead(api.endpoints.run, latestAttempt(repo, picked.id), on('pipeline')) : null
  })
  const factsIn = weakMapMemoize((view: RunView | undefined) => {
    if (!view) return []
    const { id, attempt } = view.run
    return [
      ahead(graphApi.endpoints.runGraph, graphArg(view), on('pipeline')),
      ahead(runCacheApi.endpoints.runCache, { repo, id, attempt }, { ...on('pipeline'), costly: true }),
    ]
  })
  return (state) => {
    const run = runIn(runs.answer(state).data)
    return [runs, ...(run ? [run] : []), ...factsIn(run?.answer(state).data)]
  }
}

/** What the tabs of a pull request ask for: its files, the runs of its branch, and the run its pipeline opens with, with what its caches did. All of it can cost a request to GitHub, the caches one for each job. */
export const prTabs = (pr: PrSummary): Needed => {
  const files = ahead(prsApi.endpoints.prFiles, filesOf(pr), on('files'))
  const pipeline = pipelineOf(pr.repo, pr.number)
  return (state) => [files, ...pipeline(state)]
}

/** What somebody sees first who opens a pull request from a list: its overview and its pipeline. */
export const prFirst = ({ repo, number }: Pick<PrSummary, 'repo' | 'number'>): Needed => {
  const overview = [
    ahead(prsApi.endpoints.pr, { repo, number }, { tab: 'overview' }),
    ahead(prsApi.endpoints.prContext, { repo, number }, { tab: 'overview' }),
  ]
  const pipeline = pipelineOf(repo, number)
  return (state) => [...overview, ...pipeline(state)]
}

const nothing: Needed = () => []

const asPipeline = (tab: string): string => (isPipelineTab(tab) ? 'pipeline' : tab)

/** Keeps what the other tabs of a pull request show ready while its page is open on `tab`; both pictures of the pipeline ask for the same. */
export const useTabsAhead = (pr: PrSummary | undefined, tab: string): Aim => {
  const aim = useAhead(
    useMemo(() => (pr ? prTabs(pr) : nothing), [pr]),
    nearest(STRIP, asPipeline(tab)),
  )
  return useCallback((tabs, pressed) => aim(tabs.map(asPipeline), pressed), [aim])
}
