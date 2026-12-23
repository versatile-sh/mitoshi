import { setPref, usePrefs } from '../../../lib/prefs'
import { Tooltip } from '../../../ui'
import { afterPress, legendText, type LegendKey } from './legend'
import './strip.css'

/** The hits of a run: how many so far, null while nobody knows, and whether logs are still to be read. */
export type Hits = { count: number | null; pending: boolean }

const HitsToggle = ({ count, pending }: Hits) => {
  const { cacheHits } = usePrefs()
  return (
    <Tooltip title={pending ? 'No cache hit so far' : 'No cache hit in this run'} disabled={count !== 0}>
      {(bind) => (
        <button
          type="button"
          className="strip-toggle"
          aria-pressed={cacheHits === 'shown'}
          aria-disabled={count === 0}
          onClick={() => setPref('cacheHits', afterPress(cacheHits, count))}
          {...bind}
        >
          <i className="strip-swatch is-hit" aria-hidden />
          Cache hit
          {count === null ? null : <span className="mono">{count}</span>}
        </button>
      )}
    </Tooltip>
  )
}

/** One line that names the colours on screen and nothing else; with `hits`, a button colours the steps that found their cache. */
export const Legend = ({ marks, hits }: { marks: readonly LegendKey[]; hits?: Hits | undefined }) => {
  const { cacheHits } = usePrefs()
  return (
    <ul className="strip-legend" aria-label="Colours">
      {legendText.map(([key, text]) => {
        if (key === 'hit')
          return hits ? (
            <li key={key}>
              <HitsToggle {...hits} />
            </li>
          ) : null
        if (!marks.includes(key) || (key === 'part' && cacheHits === 'hidden')) return null
        return (
          <li key={key}>
            <i className={`strip-swatch is-${key}`} aria-hidden />
            {text}
          </li>
        )
      })}
    </ul>
  )
}
