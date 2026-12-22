import { describe, expect, it } from 'vite-plus/test'
import { atStep, besideAttempt, type ReplayFocus } from './replayFocus'
import { href, parseRoute, type Route } from './route'

const opened = (query: string) => {
  const route = parseRoute(`#/run/o/r/9/1?tab=tests&${query}`)
  return route.name === 'run' ? route.tests?.replay : undefined
}

describe('the address of a replay', () => {
  const run = { name: 'run', repo: 'o/r', id: 9, attempt: 1, tab: 'tests' } as const

  it('keeps the step, the side, the list and the other attempt, with the test it belongs to', () => {
    const states: ReplayFocus[] = [
      { step: 0 },
      { step: 1999, before: true },
      { step: 4, pane: 'network' },
      { step: 4, before: true, pane: 'differences', against: 0 },
    ]
    for (const replay of states) {
      const route: Route = { ...run, tests: { outcome: ['failed'], test: 'ab12', retry: 2, replay } }
      expect(parseRoute(href(route))).toEqual(route)
    }
  })

  it('opens no replay without a test, and none for a step that is not a small whole number', () => {
    expect(parseRoute('#/run/o/r/9/1?tab=tests&replay=3')).toEqual(run)
    for (const step of ['-1', '1.5', 'x', '1234567', ''])
      expect(opened(`test=a&replay=${step}`), step).toBeUndefined()
  })

  it('shares no name with the open page of the interface, so each keeps its own', () => {
    for (const replay of [{ step: 4 }, { step: 4, before: true }] satisfies ReplayFocus[]) {
      const route: Route = {
        ...run,
        tests: { tool: 'interface', list: 'controls', page: '#/orders/:id', test: 'ab12', replay },
      }
      expect(parseRoute(href(route))).toEqual(route)
    }
    expect(opened('test=a&replay=4&page=before')).toEqual({ step: 4 })
  })

  it('leaves out what it does not know', () => {
    expect(opened('test=a&replay=3&side=nope&show=nope&with=9999')).toEqual({ step: 3 })
  })
})

describe('a change of the replay in its address', () => {
  const now: ReplayFocus = { step: 4, before: true, pane: 'network' }

  it('goes to a step and to its side, and keeps the list', () => {
    expect(atStep(now, 5, false)).toEqual({ step: 5, pane: 'network' })
    expect(atStep({ step: 1 }, 5, true)).toEqual({ step: 5, before: true })
  })

  it('opens the differences with a second attempt and leaves them without it', () => {
    const both = besideAttempt(now, 0)
    expect(both).toEqual({ step: 4, before: true, pane: 'differences', against: 0 })
    expect(besideAttempt(both, null)).toEqual({ step: 4, before: true })
    expect(besideAttempt({ ...both, pane: 'console' }, null)).toEqual({
      step: 4,
      before: true,
      pane: 'console',
    })
  })
})
