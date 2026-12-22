import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { isNarrowed, ResultFilters, withoutFilters, type ResultsRoute } from './ResultFilters'
import type { Facets } from './types'

const facets = (over: Partial<Facets> = {}): Facets => ({
  frameworks: ['go', 'playwright'],
  branches: ['feat/a', 'main'],
  projects: [],
  tags: ['@smoke'],
  os: ['linux', 'macos'],
  actors: ['ana'],
  ...over,
})

const chips = (route: ResultsRoute, of?: Facets): string[] =>
  [
    ...renderToStaticMarkup(<ResultFilters route={route} facets={of} />).matchAll(
      /chip-key">([^<]+)<\/span><span class="chip-value">([^<]+)</g,
    ),
  ].map(([, key, value]) => `${key} ${value}`)

describe('the filters of the results', () => {
  it('offer what can narrow them: a fact with one value for every run is not a choice', () => {
    expect(chips({ name: 'e2e' }, facets())).toEqual(['Stack All', 'Branch All', 'System All'])
  })

  it('keep their row while the runs are still being read', () => {
    expect(chips({ name: 'e2e' })).toEqual(['Stack All'])
  })

  it('show what the address narrows to, also when no run of the range has it any more', () => {
    const route: ResultsRoute = { name: 'e2e', framework: 'go', branch: 'gone', os: 'macos', actor: 'lee' }
    expect(chips(route, facets())).toEqual(['Stack Go', 'Branch gone', 'System macOS', 'Author lee'])
  })

  it('are cleared at once, in the same section of the same repository', () => {
    const route: ResultsRoute = { name: 'e2e', repo: 'o/r', tab: 'flaky', tag: '@smoke', severity: 'often' }
    expect(isNarrowed(route)).toBe(true)
    expect(withoutFilters(route)).toEqual({ name: 'e2e', repo: 'o/r', tab: 'flaky' })
    expect(isNarrowed(withoutFilters(route))).toBe(false)
  })
})
