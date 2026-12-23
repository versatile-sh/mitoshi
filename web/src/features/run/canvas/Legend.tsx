import { setPref, usePrefs } from '../../../lib/prefs'
import { legendText, type LegendKey } from './legend'
import './strip.css'

/** How many steps of a run found their cache so far, null while nobody knows. */
export type Hits = number | null

const HitsText = ({ hits }: { hits: Hits }) => (
  <>
    <i className="strip-swatch is-hit" aria-hidden />
    Cache hit
    {hits === null ? null : <span className="mono">{hits}</span>}
  </>
)

const HitsToggle = ({ hits }: { hits: Hits }) => {
  const { cacheHits } = usePrefs()
  const isShown = cacheHits === 'shown'
  return (
    <button
      type="button"
      className="strip-toggle"
      aria-pressed={isShown}
      onClick={() => setPref('cacheHits', isShown ? 'hidden' : 'shown')}
    >
      <HitsText hits={hits} />
    </button>
  )
}

/** One line that names the colours on screen and nothing else; with `hits`, a button colours the steps that found their cache. A run without any has nothing to colour and says so in plain text. */
export const Legend = ({ marks, hits }: { marks: readonly LegendKey[]; hits?: Hits | undefined }) => {
  const { cacheHits } = usePrefs()
  return (
    <ul className="strip-legend" aria-label="Colours">
      {legendText.map(([key, text]) => {
        if (key === 'hit')
          return hits === undefined ? null : (
            <li key={key} className={hits === 0 ? 'strip-none' : undefined}>
              {hits === 0 ? <HitsText hits={hits} /> : <HitsToggle hits={hits} />}
            </li>
          )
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
