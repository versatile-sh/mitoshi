import { Badge } from '../../ui'
import { facetFields } from './derive'
import { hasTerm, type Field } from './query'
import type { FacetCount } from './types'

const TOP = 8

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
  return (
    <details className="logs-facet" open>
      <summary className="logs-facet-head">
        <span>{field}</span>
        <span className="mono muted">{values.length}</span>
      </summary>
      <ul className="logs-facet-list">
        {values.map((v) => {
          const on = hasTerm(query, field, v.value)
          return (
            <li key={v.value}>
              <button
                type="button"
                className={on ? 'logs-facet-item is-on' : 'logs-facet-item'}
                aria-pressed={on}
                title={v.value}
                onClick={() => onToggle(field, v.value)}
              >
                <span className="logs-facet-value">{v.value}</span>
                <Badge tone={on ? 'accent' : 'neutral'}>{v.count}</Badge>
              </button>
            </li>
          )
        })}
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
      <FacetGroup
        key={f}
        field={f}
        values={(facets[f] ?? []).slice(0, TOP)}
        query={query}
        onToggle={onToggle}
      />
    ))}
  </div>
)
