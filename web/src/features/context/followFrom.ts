import type { RunView } from '../../model/types'
import { followOf } from '../follow/derive'
import type { Follow } from '../follow/types'
import type { RunFacts } from './held'

/** A run as a follow until the server answers: from its own page when that was read, else from the row of a list. */
export const followFrom = (run: RunFacts, view: RunView | undefined): Follow =>
  view
    ? followOf(view)
    : {
        repo: run.repo,
        id: run.id,
        attempt: run.attempt,
        number: run.number ?? 0,
        workflow: run.workflow,
        title: run.title ?? '',
        branch: run.branch ?? '',
        status: run.status,
        conclusion: run.conclusion ?? '',
        startedAt: run.created_at,
        endedAt: '',
        jobsDone: run.jobs_done ?? 0,
        jobsTotal: run.jobs_total ?? 0,
        jobsFailed: 0,
        expectedS: 0,
        sinks: [],
        note: '',
      }
