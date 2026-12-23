import { useState } from 'react'
import { RankBars, type RankRow } from '../../lib/chart'
import { nameOf } from '../../lib/repo'
import { Button } from '../../ui'
import { splitFacet, type FacetField } from './derive'
import { hasTerm, valuesOf } from './query'
import type { FacetCount } from './types'

const names: Record<FacetField, string> = {
  level: 'Level',
  repo: 'Repository',
  workflow: 'Workflow',
  job: 'Job',
  step: 'Step',
}

const levelColor: Readonly<Record<string, string>> = {
  error: 'var(--failure)',
  warn: 'var(--warn-fill)',
  info: 'var(--muted)',
}

type Shared = { query: string; onToggle: (field: FacetField, value: string) => void }

type GroupProps = Shared & { field: FacetField; values: FacetCount[] }

const rowOf = (field: FacetField, { value, count }: FacetCount): RankRow => {
  const color = field === 'level' ? levelColor[value] : undefined
  return {
    id: value,
    label: field === 'repo' ? nameOf(value) : value,
    value: count,
    ...(color ? { color } : {}),
  }
}

const Group = ({ field, values, query, onToggle }: GroupProps) => {
  const [all, setAll] = useState(false)
  const { shown, more } = splitFacet(values, all)
  const name = names[field]
  return (
    <section className="lf-group">
      <h3 className="lf-name">{name}</h3>
      <div className="lf-values">
        <RankBars
          label={`Lines by ${name.toLowerCase()}`}
          kind="count"
          rows={shown.map((v) => rowOf(field, v))}
          picked={shown.map((v) => v.value).filter((v) => hasTerm(query, field, v))}
          onPick={(value) => onToggle(field, value)}
        />
        {more > 0 ? (
          <Button variant="ghost" aria-expanded={all} onClick={() => setAll((was) => !was)}>
            {all ? 'Show fewer' : `Show ${more} more`}
          </Button>
        ) : null}
      </div>
    </section>
  )
}

export type FacetsProps = Shared & {
  fields: readonly FacetField[]
  facets: Readonly<Record<string, FacetCount[]>>
}

/** The most frequent values of each field among the matching lines, each with a box that puts it in the query; without a line only what the query names is left, to take it out again. */
export const Facets = ({ fields, facets, query, onToggle }: FacetsProps) => {
  const groups = fields.flatMap((field): GroupProps[] => {
    const found = facets[field] ?? []
    const values = found.length > 0 ? found : valuesOf(query, field).map((value) => ({ value, count: 0 }))
    return values.length > 0 ? [{ field, values, query, onToggle }] : []
  })
  return groups.length > 0 ? (
    <div className="lf">
      {groups.map((g) => (
        <Group key={g.field} {...g} />
      ))}
    </div>
  ) : (
    <p className="muted">No line matches, so there is no field to narrow by.</p>
  )
}
