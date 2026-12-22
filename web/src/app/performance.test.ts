import { describe, expect, it } from 'vite-plus/test'
import { performanceHref, performanceRoute, type PerformanceRoute } from './performance'

const read = (address: string): PerformanceRoute | null => {
  const [head = '', query = ''] = address.replace('#/', '').split('?')
  return performanceRoute(head, new URLSearchParams(query))
}

describe('performanceRoute', () => {
  it('opens every page for all repositories', () => {
    for (const name of ['trends', 'queue', 'cost', 'delivery', 'tuning'])
      expect(read(`#/${name}`)).toEqual({ name })
    expect(read('#/runs')).toBeNull()
  })

  it('drops a workflow, a deploy and changes that have no repository to belong to', () => {
    expect(read('#/trends?workflow=ci')).toEqual({ name: 'trends' })
    expect(read('#/delivery?deploy=workflow:ci')).toEqual({ name: 'delivery' })
    expect(read('#/tuning?tab=what-if&workflow=ci&edit=cache:unit')).toEqual({
      name: 'tuning',
      tab: 'what-if',
    })
  })

  it('keeps changes only on the page that uses them, and at most 32', () => {
    expect(read('#/tuning?tab=waste&repo=o/r&workflow=ci&edit=cache:unit')).toEqual({
      name: 'tuning',
      tab: 'waste',
      only: 'o/r',
      workflow: 'ci',
    })
    const many = Array.from({ length: 50 }, (_, i) => `edit=cache:job-${i}`).join('&')
    const route = read(`#/tuning?tab=what-if&repo=o/r&workflow=ci&${many}`)
    expect(route?.name === 'tuning' && route.edits).toHaveLength(32)
  })

  it('takes a target in whole seconds of at most five digits', () => {
    expect(read('#/queue?target=60')).toEqual({ name: 'queue', target: 60 })
    for (const target of ['0', '-5', '1e9', '100000', '60s', 'NaN', '<b>'])
      expect(read(`#/queue?target=${encodeURIComponent(target)}`)).toEqual({ name: 'queue' })
  })

  it('ignores a tab, a list and a grouping it does not know', () => {
    expect(read('#/tuning?tab=constructor')).toEqual({ name: 'tuning' })
    expect(read('#/delivery?list=__proto__')).toEqual({ name: 'delivery' })
    expect(read('#/cost?by=toString')).toEqual({ name: 'cost' })
  })
})

describe('performanceHref', () => {
  const routes: PerformanceRoute[] = [
    { name: 'trends', only: 'o/r', workflow: 'build & test' },
    { name: 'queue', only: 'o/r', label: 'linux 8', target: 300 },
    { name: 'cost', by: 'runners' },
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
    expect(performanceHref({ name: 'cost', by: 'repositories' })).toBe('#/cost')
    expect(performanceHref({ name: 'delivery', list: 'deploys' })).toBe('#/delivery')
    expect(performanceHref({ name: 'tuning', tab: 'next' })).toBe('#/tuning')
  })
})
