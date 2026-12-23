import { Tooltip } from '../../../ui/Tooltip'
import type { LegendEntry, Switched } from './Legend'
import { NAME_GAP, PITCH, type LineEnd } from './lineEnds'

type LineNamesProps = { label: string; entries: LegendEntry[]; ends: LineEnd[] } & Switched

/** The names of the lines of a chart beside their ends, each a switch as in a legend; without `ends` they only keep their room. */
export const LineNames = ({ label, entries, ends, off, toggle }: LineNamesProps) => (
  <ul
    className={`ch-names${ends.length === 0 ? ' is-waiting' : ''}`}
    aria-label={`${label}, lines`}
    style={{ paddingInlineStart: `${NAME_GAP}px` }}
  >
    {entries.map((e, i) => (
      <li key={e.key} style={{ blockSize: `${PITCH}px`, transform: `translateY(${ends[i]?.top ?? 0}px)` }}>
        <Tooltip
          title={e.label}
          description={e.tip}
          placement={i * 2 < entries.length ? 'above' : 'below'}
          whenCut={e.tip === undefined}
        >
          {(bind) => (
            <button
              type="button"
              className="ch-key"
              aria-pressed={!off.has(e.key)}
              onClick={() => toggle(e.key)}
              {...bind}
            >
              <span className="clip">{e.label}</span>
              {e.total ? <span className="ch-key-total mono">{e.total}</span> : null}
            </button>
          )}
        </Tooltip>
      </li>
    ))}
  </ul>
)
