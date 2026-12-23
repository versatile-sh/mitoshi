import { useCallback, useMemo } from 'react'
import { ahead, nearest, useAhead, type Aim, type Needed } from '../../api/ahead'
import { api, type RunKey } from '../../api/api'
import type { RunTab } from '../../app/route'
import type { RunView } from '../../model/types'
import { e2eApi } from '../e2e/e2eApi'
import { interfaceApi } from '../interface/interfaceApi'
import { runCacheApi } from '../performance/runCacheApi'
import { graphApi, graphArg } from './canvas/graphApi'
import { hasWorkflowFile, pickJob } from './derive'
import { runExtrasApi } from './runExtrasApi'
import { isPipelineView } from './tabs'
import { workflowApi } from './workflowApi'

const STRIP: RunTab[] = [
  'summary',
  'canvas',
  'jobs',
  'shards',
  'workflow',
  'failures',
  'insights',
  'tests',
  'artifacts',
]

const on = (tab: RunTab) => ({ tab })

const costly = (tab: RunTab) => ({ tab, costly: true })

const nothing: Needed = () => []

/** What the tabs of a run ask for: its graph, the samples of the job that Jobs opens with, its workflow file, and the list of its artifacts. All of it can cost a request to GitHub. What asks GitHub once for each job, or downloads, is only taken when the server has it at hand. */
export const runTabs = (key: RunKey, view: RunView): Needed => {
  const { run } = view
  const shown = { repo: run.repo, id: run.id, attempt: run.attempt }
  const job = pickJob(view, null)
  const charted = view.has_samples && job?.status === 'completed' && job.footprint ? job.id : null
  const needed = [
    ahead(graphApi.endpoints.runGraph, graphArg(view), on('canvas')),
    ahead(runCacheApi.endpoints.runCache, shown, costly('canvas')),
    ...(charted === null ? [] : [ahead(api.endpoints.samples, { ...shown, job: charted }, on('jobs'))]),
    ahead(api.endpoints.runTests, key, on('tests')),
    ahead(e2eApi.endpoints.e2eReport, key, costly('tests')),
    ahead(interfaceApi.endpoints.runInterface, key, costly('tests')),
    ...(hasWorkflowFile(run) ? [ahead(workflowApi.endpoints.runWorkflow, key, on('workflow'))] : []),
    ...(run.provider === 'github'
      ? [
          ahead(runExtrasApi.endpoints.runAnnotations, shown, costly('jobs')),
          ahead(runExtrasApi.endpoints.runArtifacts, key, on('artifacts')),
        ]
      : []),
  ]
  return () => needed
}

const asCanvas = (tab: string): string => (isPipelineView(tab) ? 'canvas' : tab)

/** Keeps what the other tabs of a run show ready while its page is open on `tab`; both pictures of the pipeline ask for the same. */
export const useTabsAhead = (
  { repo, id, attempt }: RunKey,
  view: RunView | undefined,
  tab: RunTab | undefined,
): Aim => {
  const aim = useAhead(
    useMemo(() => (view ? runTabs({ repo, id, attempt }, view) : nothing), [repo, id, attempt, view]),
    nearest(STRIP, asCanvas(tab ?? 'summary')),
  )
  return useCallback((tabs, pressed) => aim(tabs.map(asCanvas), pressed), [aim])
}
