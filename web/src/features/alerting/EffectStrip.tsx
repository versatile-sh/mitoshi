import type { RunSummary } from '../../model/types'
import type { Counts } from './types'
import './effect.css'

const stateOf = (n: number | null | undefined): string => (n == null ? 'unread' : n > 0 ? 'flagged' : 'clean')

/** The last runs as a strip, the oldest first: a filled mark is a run that is flagged, a hollow one could not be judged. With `now`, a mark that the draft changes is ringed. */
export const EffectStrip = ({
  runs,
  counts,
  now,
  label,
}: {
  runs: RunSummary[]
  counts: Counts
  now?: Counts | undefined
  label: string
}) => (
  <div className="fx-strip" role="img" aria-label={label}>
    {runs
      .map((r, i) => ({ r, n: counts[i], was: now?.[i] }))
      .toReversed()
      .map(({ r, n, was }) => (
        <span
          key={`${r.repo}#${r.id}#${r.attempt}`}
          className="fx-mark"
          data-state={stateOf(n)}
          data-changed={now !== undefined && stateOf(n) !== stateOf(was) ? '' : undefined}
          title={`${r.workflow} ${r.number ? `#${r.number}` : r.id}: ${n == null ? 'not judged' : n === 0 ? 'nothing found' : `${n} found`}`}
        />
      ))}
  </div>
)
