import { describe, expect, it } from 'vite-plus/test'
import { pathOf, queryOf, sharedOf } from './address'
import { performanceHref, performanceRoute, type PerformanceRoute } from './performance'

const read = (address: string): PerformanceRoute | null =>
  performanceRoute(pathOf(address).slice(1), queryOf(address), sharedOf(address))

describe('performanceRoute', () => {
  it('opens every page for all repositories', () => {
    for (const name of ['trends', 'queue', 'cost', 'delivery', 'tuning'])
      expect(read(`/${name}`)).toEqual({ name })
    expect(read('/runs')).toBeNull()
  })

  it('is narrowed by a filter that holds one value, and not by one that holds several', () => {
    expect(read('/trends?var-repo=o/r')).toEqual({ name: 'trends', only: 'o/r' })
    expect(read('/trends?var-repo=o/r&var-repo=o/s')).toEqual({ name: 'trends' })
    expect(read('/trends?var-workflow=ci')).toEqual({ name: 'trends', workflow: 'ci' })
    expect(read('/trends?var-repo=o/r&var-workflow=ci&var-workflow=release')).toEqual({
      name: 'trends',
      only: 'o/r',
    })
    expect(read('/cost?by=jobs&var-repo=o/r&var-workflow=ci&var-ref=pr')).toEqual({
      name: 'cost',
      by: 'jobs',
      only: 'o/r',
      workflow: 'ci',
      ref: 'pr',
    })
  })

  it('leaves out a filter that its page does not obey', () => {
    expect(read('/queue?var-repo=o/r&var-workflow=ci')).toEqual({ name: 'queue', only: 'o/r' })
    expect(read('/trends?var-workflow=ci&var-ref=pr')).toEqual({ name: 'trends', workflow: 'ci' })
    expect(read('/tuning?var-actor=ana&var-branch=main')).toEqual({ name: 'tuning' })
  })

  it('keeps changes only on the page that uses them, and at most 32', () => {
    expect(read('/tuning?tab=waste&edit=cache:unit&var-repo=o/r&var-workflow=ci')).toEqual({
      name: 'tuning',
      tab: 'waste',
      only: 'o/r',
      workflow: 'ci',
    })
    const many = Array.from({ length: 50 }, (_, i) => `edit=cache:job-${i}`).join('&')
    const route = read(`/tuning?tab=what-if&${many}&var-workflow=ci`)
    expect(route?.name === 'tuning' && route.edits).toHaveLength(32)
  })

  it('takes a target in whole seconds of at most five digits', () => {
    expect(read('/queue?target=60')).toEqual({ name: 'queue', target: 60 })
    for (const target of ['0', '-5', '1e9', '100000', '60s', 'NaN', '<b>'])
      expect(read(`/queue?target=${encodeURIComponent(target)}`)).toEqual({ name: 'queue' })
  })

  it('ignores a tab, a list and a grouping it does not know', () => {
    expect(read('/tuning?tab=constructor')).toEqual({ name: 'tuning' })
    expect(read('/delivery?list=__proto__')).toEqual({ name: 'delivery' })
    expect(read('/cost?by=toString')).toEqual({ name: 'cost' })
  })
})

describe('performanceHref', () => {
  const routes: PerformanceRoute[] = [
    { name: 'trends', only: 'o/r', workflow: 'build & test' },
    { name: 'queue', only: 'o/r', label: 'linux 8', target: 300 },
    { name: 'cost', by: 'budgets' },
    { name: 'cost', only: 'o/r', workflow: 'build & test', ref: 'default' },
    { name: 'delivery', only: 'o/r', deploy: 'environment:eu/prod', list: 'failures' },
    {
      name: 'tuning',
      tab: 'what-if',
      only: 'o/r',
      workflow: 'ci',
      edits: ['shards:unit%20tests:4', 'undep:a%3Ab:c'],
    },
  ]
  it.each(routes.map((r) => [r.name, r] as const))(
    'writes an address of %s that reads back the same',
    (_, r) => {
      expect(read(performanceHref(r))).toEqual(r)
    },
  )

  it('leaves what is the default out of the address', () => {
    expect(performanceHref({ name: 'cost', by: 'repositories' })).toBe('/cost')
    expect(performanceHref({ name: 'tuning', tab: 'next' })).toBe('/tuning')
  })
})
