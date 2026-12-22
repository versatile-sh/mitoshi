import { legendText, type LegendKey } from './legend'
import './strip.css'

/** One line that names the colours on screen and nothing else. */
export const Legend = ({ marks }: { marks: readonly LegendKey[] }) => (
  <ul className="strip-legend" aria-label="Colours">
    {legendText.map(([key, text]) =>
      marks.includes(key) ? (
        <li key={key}>
          <i className={`strip-swatch is-${key}`} aria-hidden />
          {text}
        </li>
      ) : null,
    )}
  </ul>
)
