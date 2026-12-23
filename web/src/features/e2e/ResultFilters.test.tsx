import { renderToStaticMarkup } from 'react-dom/server'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { filterSummary } from '../../ui/Filters'
import type { ResultsRoute } from './openIn'
import { fieldsOf, isNarrowed, ResultFilters, withoutFilters } from './ResultFilters'
import type { Facets } from './types'

const screen = vi.hoisted(() => ({ roomy: false }))

vi.mock('../../lib/media', async (original) => ({
  ...(await original<typeof import('../../lib/media')>()),
  useMedia: () => screen.roomy,
}))

afterEach(() => {
  screen.roomy = false
})

const facets = (over: Partial<Facets> = {}): Facets => ({
  frameworks: ['go', 'playwright'],
  branches: ['feat/a', 'main'],
  projects: [],
  tags: ['@smoke'],
  os: ['linux', 'macos'],
  actors: ['ana'],
  ...over,
})

const said = (route: ResultsRoute, of?: Facets): string[] =>
  fieldsOf(route, of).map((f) => `${f.label} ${filterSummary(f) || 'any'}`)

const draw = (route: ResultsRoute, roomy: boolean): string => {
  screen.roomy = roomy
  return renderToStaticMarkup(<ResultFilters route={route} facets={facets()} />)
}

const chips = (out: string): string[] =>
  [...out.matchAll(/chip-key">([^<]+)<\/span>(?:<span class="chip-value">([^<]+)<)?/g)].map(
    ([, key, value]) => [key, value].filter(Boolean).join(' '),
  )

describe('the filters of the results', () => {
  it('offer what can narrow them: a fact with one value for every run is not a choice', () => {
    expect(said({ name: 'e2e' }, facets())).toEqual(['Stack any', 'Branch any', 'System any'])
  })

  it('take one answer each, because a list follows one', () => {
    expect(fieldsOf({ name: 'e2e', tab: 'flaky' }, facets()).every((f) => f.single)).toBe(true)
  })

  it('show nothing to choose while the runs are still being read', () => {
    expect(said({ name: 'e2e' })).toEqual([])
    expect(renderToStaticMarkup(<ResultFilters route={{ name: 'e2e' }} facets={undefined} />)).toBe('')
  })

  it('show what the address narrows to, also when no run of the range has it any more', () => {
    const route: ResultsRoute = { name: 'e2e', framework: 'go', branch: 'gone', os: 'macos', actor: 'lee' }
    expect(said(route, facets())).toEqual(['Stack Go', 'Branch gone', 'System macOS', 'Author lee'])
    expect(said(route)).toEqual(['Stack Go', 'Branch gone', 'System macOS', 'Author lee'])
    expect(fieldsOf(route, facets()).find((f) => f.key === 'branch')?.options).toContain('gone')
  })

  it('ask how often only of the flaky tests, and have the file that was opened', () => {
    expect(said({ name: 'e2e', tab: 'flaky', severity: 'often' })).toEqual(['How often Often, 20% or more'])
    expect(said({ name: 'e2e', tab: 'tests', spec: 'a.spec.ts' })).toEqual(['File a.spec.ts'])
  })

  it('are one button with a count, and chips of what is on where the strip has room', () => {
    const two: ResultsRoute = { name: 'e2e', framework: 'go', branch: 'main' }
    expect(chips(draw({ name: 'e2e' }, false))).toEqual(['Filters'])
    expect(chips(draw(two, false))).toEqual(['Filters 2'])
    expect(chips(draw(two, true))).toEqual(['Filters', 'Stack Go', 'Branch main'])
    expect(chips(draw({ ...two, os: 'linux' }, true))).toEqual(['Filters 3'])
  })

  it('are cleared at once, in the same section of the same repository', () => {
    const route: ResultsRoute = { name: 'e2e', only: 'o/r', tab: 'flaky', tag: '@smoke', severity: 'often' }
    expect(isNarrowed(route)).toBe(true)
    expect(withoutFilters(route)).toEqual({ name: 'e2e', only: 'o/r', tab: 'flaky' })
    expect(isNarrowed(withoutFilters(route))).toBe(false)
  })
})
