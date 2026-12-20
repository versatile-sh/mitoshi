import { useTimeRange, rangeLabel } from '../../app/range'
import { relative } from '../../lib/format'
import type { RunSummary } from '../../model/types'
import { NothingInRange } from '../onboarding/empty'

/** The empty state of a repository that has runs, none inside the time range: when the last one ran and a wider range. */
export const RunsOutOfRange = ({ runs, now }: { runs: RunSummary[]; now: number }) => {
  const time = useTimeRange()
  const latest = runs.reduce((newest, r) => Math.max(newest, Date.parse(r.created_at)), 0)
  const where = time.kind === 'preset' ? `the ${rangeLabel[time.preset].toLowerCase()}` : 'the selected range'
  return (
    <NothingInRange
      title={`No runs in ${where}`}
      why={latest > 0 ? `The last run was ${relative(new Date(latest).toISOString(), now)}.` : ''}
    />
  )
}
