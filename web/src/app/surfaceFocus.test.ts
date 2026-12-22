import { describe, expect, it } from 'vite-plus/test'
import { href, parseRoute, type Route } from './route'
import { readSurface, writeSurface, type SurfaceFocus } from './surfaceFocus'

const roundTrip = (focus: SurfaceFocus): SurfaceFocus => {
  const q = new URLSearchParams()
  writeSurface(focus, q)
  return readSurface(new URLSearchParams(q.toString()))
}

describe('the focus of the views about the interface', () => {
  it('survives the address, also with the signs of a hash route in a view', () => {
    const map = { page: '#/run/:owner/:repo?tab=tests&x=1', control: 'ab12', screen: '1', only: 'unused' }
    expect(roundTrip(map)).toEqual(map)
    const list = { list: 'controls', state: ['new', 'lost'], kind: ['button'], place: ['shared'] }
    expect(roundTrip(list)).toEqual(list)
    const access = { list: 'fixed', severity: ['serious'], rule: ['label', 'color-contrast'], problem: 'p1' }
    expect(roundTrip(access)).toEqual(access)
  })

  it('leaves out what is empty', () => {
    const q = new URLSearchParams()
    writeSurface({ list: '', state: [] }, q)
    expect(q.toString()).toBe('')
    expect(readSurface(new URLSearchParams('list=&state=&page='))).toEqual({})
  })
})

describe('the addresses of the interface', () => {
  it('open the fleet, and a repository only when the address names one', () => {
    expect(parseRoute('#/tests/interface')).toEqual({ name: 'interface' })
    expect(parseRoute('#/tests/interface/o/r')).toEqual({ name: 'interface', repo: 'o/r' })
    expect(href({ name: 'interface' })).toBe('#/tests/interface')
    expect(href({ name: 'interface', repo: 'o/r' })).toBe('#/tests/interface/o/r')
  })

  it('keep a view of the Tests tab with its open control', () => {
    const at: Route = {
      name: 'run',
      repo: 'o/r',
      id: 9,
      attempt: 1,
      tab: 'tests',
      tests: { tool: 'interface', page: '#/pr/:owner/:repo/:number', control: 'c1' },
    }
    expect(parseRoute(href(at))).toEqual(at)
  })
})
