import { useState } from 'react'
import { nameOf } from '../../lib/repo'
import { Badge, Tooltip } from '../../ui'
import { facetFields, formatCount, splitFacet } from './derive'
import { hasTerm, type Field } from './query'
import type { FacetCount } from './types'

const FacetGroup = ({
  field,
  values,
  query,
  onToggle,
}: {
  field: Field
  values: FacetCount[]
  query: string
  onToggle: (field: Field, value: string) => void
}) => {
  const [expanded, setExpanded] = useState(false)
  const { shown, more } = splitFacet(values, expanded)
  return (
    <details className="logs-facet" open>
      <summary className="logs-facet-head">
        <span>{field}</span>
        <span className="mono muted">{values.length}</span>
      </summary>
      <ul className="logs-facet-list">
        {shown.map((v) => {
          const on = hasTerm(query, field, v.value)
          return (
            <li key={v.value}>
              <Tooltip title={v.value}>
                {(bind) => (
                  <button
                    type="button"
                    {...bind}
                    className={on ? 'logs-facet-item is-on' : 'logs-facet-item'}
                    aria-pressed={on}
                    onClick={() => onToggle(field, v.value)}
                  >
                    <span className="logs-facet-value">{field === 'repo' ? nameOf(v.value) : v.value}</span>
                    <Badge tone={on ? 'accent' : 'neutral'}>{formatCount(v.count)}</Badge>
                  </button>
                )}
              </Tooltip>
            </li>
          )
        })}
        {more > 0 ? (
          <li>
            <button
              type="button"
              className="logs-facet-more"
              aria-expanded={expanded}
              onClick={() => setExpanded((v) => !v)}
            >
              {expanded ? 'Show fewer' : `Show ${more} more`}
            </button>
          </li>
        ) : null}
      </ul>
    </details>
  )
}

export const Facets = ({
  facets,
  query,
  onToggle,
}: {
  facets: Record<string, FacetCount[]>
  query: string
  onToggle: (field: Field, value: string) => void
}) => (
  <div className="logs-facets">
    {facetFields.map((f) => (
      <FacetGroup key={f} field={f} values={facets[f] ?? []} query={query} onToggle={onToggle} />
    ))}
  </div>
)
