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
  it('open the fleet, and one repository only when the filter names it', () => {
    expect(parseRoute('/tests/interface')).toEqual({ name: 'interface' })
    expect(parseRoute('/tests/interface?var-repo=o/r')).toEqual({ name: 'interface', only: 'o/r' })
    expect(href({ name: 'interface' })).toBe('/tests/interface')
    expect(href({ name: 'interface', only: 'o/r' })).toBe('/tests/interface?var-repo=o/r')
  })

  it('keep what the overview draws and what is open in a list, each in its own section', () => {
    const at: Route[] = [
      { name: 'interface', top: 'workflows', chart: 'problems' },
      { name: 'interface', only: 'o/r', tab: 'workflows' },
      {
        name: 'interface',
        only: 'o/r',
        tab: 'views',
        open: 'o/r e2e #/run/:id?tab=x&y=1',
        picked: { control: 'c1', only: 'unused' },
      },
      { name: 'interface', tab: 'accessibility', open: 'o/r e2e axe color-contrast' },
    ]
    for (const route of at) expect(parseRoute(href(route)), href(route)).toEqual(route)
    expect(parseRoute('/tests/interface?tab=accessibility&open=r&control=c1&top=workflows')).toEqual({
      name: 'interface',
      tab: 'accessibility',
      open: 'r',
    })
    expect(parseRoute('/tests/interface?tab=views&control=c1')).toEqual({ name: 'interface', tab: 'views' })
    expect(href({ name: 'interface', tab: 'overview' })).toBe('/tests/interface')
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
