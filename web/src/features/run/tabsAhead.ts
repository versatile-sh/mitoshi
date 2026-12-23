import { useMemo } from 'react'
import { ahead, useAhead, type Aim, type Needed } from '../../api/ahead'
import { api, type RunKey } from '../../api/api'
import type { RunTab } from '../../app/route'
import type { RunView } from '../../model/types'
import { pickJob } from './derive'
import { runExtrasApi } from './runExtrasApi'

const on = (tab: RunTab) => ({ tab })

const nothing: Needed = () => []

/** What the tabs of a run ask for: its earlier runs, the samples of the job that Jobs opens with, and the list of its artifacts. All of it can cost a request to GitHub. What asks GitHub once for each job, or downloads, waits until its tab is open. */
export const runTabs = (key: RunKey, view: RunView): Needed => {
  const { run } = view
  const job = pickJob(view, null)
  const charted = view.has_samples && job?.status === 'completed' && job.footprint ? job.id : null
  const needed = [
    ahead(api.endpoints.trends, { repo: run.repo, workflow: run.workflow }, on('summary')),
    ...(charted === null
      ? []
      : [
          ahead(
            api.endpoints.samples,
            { repo: run.repo, id: run.id, attempt: run.attempt, job: charted },
            on('jobs'),
          ),
        ]),
    ...(run.provider === 'github' ? [ahead(runExtrasApi.endpoints.runArtifacts, key, on('artifacts'))] : []),
  ]
  return () => needed
}

/** Keeps what the other tabs of a run show ready while its page is open. */
export const useTabsAhead = ({ repo, id, attempt }: RunKey, view: RunView | undefined): Aim =>
  useAhead(useMemo(() => (view ? runTabs({ repo, id, attempt }, view) : nothing), [repo, id, attempt, view]))
