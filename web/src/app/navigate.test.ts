import { describe, expect, it } from 'vite-plus/test'
import { wayTo } from './navigate'
import { parseRoute } from './route'

const way = (from: string, to: string) => wayTo(parseRoute(from), parseRoute(to))

const REPO = '#/r/versatile-sh/vtc'
const RUN = '#/run/versatile-sh/vtc/1/0'

describe('wayTo', () => {
  it('goes in from the fleet to a repository and from there to a run', () => {
    expect(way('#/', REPO)).toBe('in')
    expect(way(REPO, RUN)).toBe('in')
    expect(way('#/runs', RUN)).toBe('in')
  })

  it('goes out on the way back', () => {
    expect(way(RUN, REPO)).toBe('out')
    expect(way(REPO, '#/')).toBe('out')
  })

  it('goes over between pages of the same level', () => {
    expect(way('#/', '#/repos')).toBe('over')
    expect(way(RUN, '#/pr/versatile-sh/vtc/7')).toBe('over')
  })
})
