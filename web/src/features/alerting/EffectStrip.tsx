import type { RunSummary } from '../../model/types'
import type { Counts } from './types'
import './effect.css'

const stateOf = (n: number | null | undefined): string => (n == null ? 'unread' : n > 0 ? 'flagged' : 'clean')

export type EffectStripProps = {
  runs: readonly RunSummary[]
  counts: Counts
  now?: Counts | undefined
  label: string
}

/** The last runs as a strip, the oldest first: a filled mark is a run that is flagged, a hollow one could not be judged. With `now`, a mark that the draft changes is ringed. */
export const EffectStrip = ({ runs, counts, now, label }: EffectStripProps) => (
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
        />
      ))}
  </div>
)
