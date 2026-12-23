import { useState } from 'react'
import { currentTransport } from '../../api/api'
import { replacePlace } from '../../app/address'
import { go } from '../../app/navigate'
import { href, resultFilters, useCaughtUp, type ResultFilter, type Route } from '../../app/route'
import { Button, SearchField } from '../../ui'
import { ChipPicker } from './ChipPicker'
import { stackName } from './stacks'
import { toFirstRow } from './StatList'
import type { Facets } from './types'

export type ResultsRoute = Extract<Route, { name: 'e2e' }>

type Kind = {
  key: keyof ResultFilter
  label: string
  all: string
  facet: keyof Facets
  text?: (value: string) => string
}

const systems: Readonly<Record<string, string>> = { linux: 'Linux', macos: 'macOS', windows: 'Windows' }

const kinds: readonly Kind[] = [
  { key: 'framework', label: 'Stack', all: 'All stacks', facet: 'frameworks', text: stackName },
  { key: 'branch', label: 'Branch', all: 'All branches', facet: 'branches' },
  { key: 'project', label: 'Project', all: 'All projects', facet: 'projects' },
  { key: 'tag', label: 'Tag', all: 'All tags', facet: 'tags' },
  { key: 'os', label: 'System', all: 'All systems', facet: 'os', text: (v) => systems[v] ?? v },
  { key: 'actor', label: 'Author', all: 'All authors', facet: 'actors' },
]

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
export const withoutFilters = ({ repo, tab }: ResultsRoute): ResultsRoute => ({
  name: 'e2e',
  ...(repo ? { repo } : {}),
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
        replacePlace(href({ ...route, q }))
      }}
    />
  )
}

/** What the results are narrowed to, in one row that keeps its height: the stack always, and each other fact once the runs of the time range have two values of it. */
export const ResultFilters = ({ route, facets }: { route: ResultsRoute; facets: Facets | undefined }) => {
  return (
    <div className="e2e-filters e2e-results-by" role="group" aria-label="Filters">
      {kinds.map(({ key, label, all, facet, text = String }) => {
        const value = route[key] ?? ''
        const values = facets?.[facet] ?? []
        if (key !== 'framework' && values.length < 2 && !value) return null
        const listed = value && !values.includes(value) ? [value, ...values] : values
        return (
          <ChipPicker
            key={key}
            label={label}
            all={all}
            value={value}
            options={listed.map((v) => ({ value: v, text: text(v) }))}
            onSelect={(v) => narrow({ ...route, [key]: v })}
          />
        )
      })}
      {isNarrowed(route) ? (
        <Button variant="ghost" icon="x" onClick={() => narrow(withoutFilters(route))}>
          Clear
        </Button>
      ) : null}
    </div>
  )
}
