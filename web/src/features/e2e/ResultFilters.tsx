import { useState } from 'react'
import { currentTransport } from '../../api/api'
import { replacePlace } from '../../app/address'
import { go } from '../../app/navigate'
import {
  flakyBands,
  href,
  resultFilters,
  useCaughtUp,
  type FlakyBand,
  type ResultFilter,
} from '../../app/route'
import { SearchField, type FilterField } from '../../ui'
import { Narrow } from './ListBar'
import type { ResultsRoute } from './openIn'
import { stackName } from './stacks'
import { toFirstRow } from './StatList'
import type { Facets } from './types'

type Kind = {
  key: keyof ResultFilter
  label: string
  facet: keyof Facets
  text?: (value: string) => string
}

const systems: Readonly<Record<string, string>> = { linux: 'Linux', macos: 'macOS', windows: 'Windows' }

const kinds: readonly Kind[] = [
  { key: 'framework', label: 'Stack', facet: 'frameworks', text: stackName },
  { key: 'branch', label: 'Branch', facet: 'branches' },
  { key: 'project', label: 'Project', facet: 'projects' },
  { key: 'tag', label: 'Tag', facet: 'tags' },
  { key: 'os', label: 'System', facet: 'os', text: (v) => systems[v] ?? v },
  { key: 'actor', label: 'Author', facet: 'actors' },
]

const bandText: Record<FlakyBand, string> = {
  often: 'Often, 20% or more',
  sometimes: 'Sometimes, 5% or more',
  rarely: 'Rarely, under 5%',
}

/** The names of the filters that a ranking of the sample data cannot follow, because its rows do not say in which runs they were; empty on a server. */
export const unfollowed = (r: ResultFilter, followed: readonly (keyof ResultFilter)[]): string =>
  currentTransport().mode === 'demo'
    ? kinds
        .filter(({ key }) => r[key] && !followed.includes(key))
        .map(({ label }) => label.toLowerCase())
        .join(', ')
    : ''

/** Whether something narrows the results beside the repository and the time range. */
export const isNarrowed = (r: ResultsRoute): boolean =>
  resultFilters.some((k) => r[k]) || Boolean(r.spec) || Boolean(r.q) || Boolean(r.severity)

/** Opens the same section with other filters, from its first row. */
export const narrow = (to: ResultsRoute): void => {
  toFirstRow()
  go(href(to))
}

/** The same section without any filter. */
export const withoutFilters = ({ only, tab }: ResultsRoute): ResultsRoute => ({
  name: 'e2e',
  ...(only ? { only } : {}),
  ...(tab ? { tab } : {}),
})

/** The text that the names of the listed tests have in them. */
export const TestSearch = ({ route }: { route: ResultsRoute }) => {
  const caughtUp = useCaughtUp()
  const asked = route.q ?? ''
  const [text, setText] = useState(asked)
  if (caughtUp && asked !== text) setText(asked)
  return (
    <SearchField
      label="Search tests"
      placeholder="Search tests"
      value={text}
      onChange={(q) => {
        setText(q)
        toFirstRow()
        replacePlace(href({ ...route, open: '', q }))
      }}
    />
  )
}

const one = (key: string, label: string, options: string[], value: string | undefined): FilterField => ({
  key,
  label,
  options: value && !options.includes(value) ? [value, ...options] : options,
  value: value ? [value] : [],
  single: true,
})

/** What the results can be narrowed to: a fact once the runs of the time range have two values of it, how often a flaky test is flaky, and the file that was opened. */
export const fieldsOf = (route: ResultsRoute, facets: Facets | undefined): FilterField[] => [
  ...kinds.flatMap(({ key, label, facet, text }) => {
    const values = facets?.[facet] ?? []
    if (values.length < 2 && !route[key]) return []
    const field = one(key, label, values, route[key])
    if (text) field.labels = Object.fromEntries(field.options.map((v) => [v, text(v)]))
    return field
  }),
  ...(route.tab === 'flaky'
    ? [{ ...one('severity', 'How often', [...flakyBands], route.severity), labels: bandText }]
    : []),
  ...(route.spec ? [one('spec', 'File', [], route.spec)] : []),
]

/** The filters of the results behind one button, and what is on beside it where there is room. */
export const ResultFilters = ({ route, facets }: { route: ResultsRoute; facets: Facets | undefined }) => {
  const fields = fieldsOf(route, facets)
  if (fields.length === 0) return null
  return (
    <Narrow
      strip
      filters={fields}
      onFilter={(key, [value = '']) => narrow({ ...route, open: '', [key]: value })}
      onClear={() => narrow(withoutFilters(route))}
    />
  )
}
