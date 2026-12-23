import { Fragment } from 'react'
import { useRunAttemptsQuery } from '../../api/api'
import { runHref } from '../../app/route'
import { plural } from '../../lib/format'
import type { JobView, RunView } from '../../model/types'
import { RouteLink } from '../../ui'
import { keptJobs } from './derive'
import { fromEarlier, ranIn } from './kept'
import type { RunRoute } from './tabs'

type EarlierAttemptProps = { from: number | null; route: RunRoute; tab: 'jobs' | 'summary' }

const EarlierAttempt = ({ from, route, tab }: EarlierAttemptProps) =>
  from === null ? (
    fromEarlier(from)
  ) : (
    <RouteLink className="goes" to={runHref({ ...route, attempt: from }, { tab })}>
      {fromEarlier(from)}
    </RouteLink>
  )

type RanBeforeProps = { job: JobView; route: RunRoute; shown: number }

/** The line over a job that attempt `shown` did not run again: whose result this is, with the way to the attempt that ran it. */
export const RanBefore = ({ job, route, shown }: RanBeforeProps) => {
  const { currentData } = useRunAttemptsQuery({ repo: route.repo, id: route.id })
  const from = ranIn(job, shown, currentData?.attempts ?? [])
  return (
    <p className="job-before">
      Not run again: this is its result from <EarlierAttempt from={from} route={route} tab="jobs" />.
    </p>
  )
}

type NotAgainProps = { view: RunView; route: RunRoute }

/** How many jobs an attempt did not run again, with the way to the attempts that ran them; nothing where it ran all of them. */
export const NotAgain = ({ view, route }: NotAgainProps) => {
  const kept = keptJobs(view)
  const { currentData } = useRunAttemptsQuery({ repo: route.repo, id: route.id }, { skip: kept.length === 0 })
  if (kept.length === 0) return null
  const attempts = currentData?.attempts ?? []
  const from = [...new Set(kept.map((j) => ranIn(j, view.run.attempt, attempts)))].toSorted(
    (a, b) => (a ?? 0) - (b ?? 0),
  )
  return (
    <>
      {plural(kept.length, 'job')} did not run again;{' '}
      {kept.length === 1 ? 'its result is' : 'their results are'} from{' '}
      {from.map((attempt, i) => (
        <Fragment key={attempt}>
          {i > 0 ? ' and ' : null}
          <EarlierAttempt from={attempt} route={route} tab="summary" />
        </Fragment>
      ))}
      .
    </>
  )
}
