import { weakMapMemoize } from '@reduxjs/toolkit'
import { useCallback, useMemo } from 'react'
import { ahead, useAhead, type Aim, type Needed } from '../../api/ahead'
import { api } from '../../api/api'
import type { PrTab } from '../../app/route'
import type { RunView } from '../../model/types'
import { graphApi, graphArg } from '../run/canvas/graphApi'
import { filesOf, prsApi } from './api'
import { commitRuns, isPipelineTab, latestAttempt, pickRun } from './pipeline'
import type { PrRuns, PrSummary } from './types'

const on = (tab: PrTab) => ({ tab })

/** What the tabs of a pull request ask for: its files, the runs of its branch, and the run its pipeline opens with. All of it can cost a request to GitHub. */
export const prTabs = (pr: PrSummary): Needed => {
  const { repo, number } = pr
  const files = ahead(prsApi.endpoints.prFiles, filesOf(pr), on('files'))
  const runs = ahead(prsApi.endpoints.prRuns, { repo, number }, on('pipeline'))
  const runIn = weakMapMemoize((data: PrRuns | undefined) => {
    const picked = pickRun((data?.commits ?? []).map(commitRuns))
    return picked ? ahead(api.endpoints.run, latestAttempt(repo, picked.id), on('pipeline')) : null
  })
  const graphIn = weakMapMemoize((view: RunView | undefined) =>
    view ? ahead(graphApi.endpoints.runGraph, graphArg(view), on('pipeline')) : null,
  )
  return (state) => {
    const run = runIn(runs.answer(state).data)
    const graph = graphIn(run?.answer(state).data)
    return [runs, files, run, graph].filter((a) => a !== null)
  }
}

const nothing: Needed = () => []

/** Keeps what the other tabs of a pull request show ready while its page is open; both pictures of the pipeline ask for the same. */
export const useTabsAhead = (pr: PrSummary | undefined): Aim => {
  const aim = useAhead(useMemo(() => (pr ? prTabs(pr) : nothing), [pr]))
  return useCallback(
    (tabs, pressed) =>
      aim(
        tabs.map((t) => (isPipelineTab(t) ? 'pipeline' : t)),
        pressed,
      ),
    [aim],
  )
}
