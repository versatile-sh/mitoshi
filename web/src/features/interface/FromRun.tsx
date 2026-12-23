import type { ReactNode } from 'react'
import { runHref, type TestsFocus } from '../../app/route'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { RelativeTime, RouteLink } from '../../ui'
import type { FleetView } from './types'

type FromRunProps = {
  of: Pick<FleetView, 'repo' | 'workflow' | 'run_id' | 'run_attempt' | 'run_number' | 'at'>
  says: string
  tests: TestsFocus
  children?: ReactNode
}

/** The line under the head of what a list of the fleet opened: which run it speaks of and how old that is. The name opens the run; `children` end the line. */
export const FromRun = ({ of, says, tests, children }: FromRunProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  const run = { repo: of.repo, id: of.run_id, attempt: of.run_attempt }
  return (
    <p className="e2e-past">
      <span>
        {says}{' '}
        <RouteLink className="goes" to={runHref(run, { tab: 'tests', tests })}>
          {[of.workflow, `#${of.run_number}`].filter(Boolean).join(' ')}
        </RouteLink>
      </span>
      {of.at ? (
        <span className="muted">
          <RelativeTime at={of.at} now={now} />
        </span>
      ) : null}
      {children}
    </p>
  )
}
