import { describe, expect, it } from 'vite-plus/test'
import { readFleetInterface, readPullInterface, readRunAccess, readRunInterface, readViewMap } from './read'

describe('the answer about the controls of a run', () => {
  it('keeps what nobody can know apart from zero', () => {
    const none = readRunInterface({ total: null, change: null, views: [{ view: '/', controls: 2, used: 0 }] })
    expect([none.total, none.change, none.base, none.shards]).toEqual([null, null, null, null])
    expect(none.views[0]).toMatchObject({ fresh: null, untested: null, problems: null, used: 0 })
    const some = readRunInterface({
      total: { controls: 0, used: 0 },
      change: { new: 0, untested: 0, lost: 0 },
      views: [{ view: '/', new: 0, untested: 0, problems: 0 }],
    })
    expect(some.total).toEqual({ controls: 0, used: 0 })
    expect(some.change).toEqual({ fresh: 0, untested: 0, lost: 0 })
    expect(some.views[0]).toMatchObject({ fresh: 0, untested: 0, problems: 0 })
  })

  it('survives a body that is not what it should be', () => {
    for (const body of [
      null,
      [],
      'text',
      7,
      { views: 'x', controls: [null, 3], unopened: {}, gaps: [1, 'a'] },
    ]) {
      const read = readRunInterface(body)
      expect(read.views).toEqual([])
      expect(read.unopened).toEqual([])
    }
    expect(
      readRunInterface({ controls: [{ state: 'fancy', tests: 'x', lost: 1 }] }).controls[0],
    ).toMatchObject({
      state: null,
      tests: 0,
      lost: false,
    })
  })
})

describe('the answer about a view', () => {
  it('drops a box that is no box and keeps the control', () => {
    const { controls, screens } = readViewMap({
      screens: [{ screen: 2, viewport: [390, 844], page: [390, -4] }],
      controls: [
        {
          id: 'a',
          places: [
            { screen: 0, box: [1, 2, 3, 4], look: true },
            { screen: 1, box: [1, 2, 3] },
            { screen: 2, box: [1, 2, -3, 4] },
            { screen: 3, box: null },
          ],
          used_by: [0, 'x', Infinity],
        },
      ],
    })
    expect(controls[0]?.places).toEqual([{ screen: 0, box: [1, 2, 3, 4], look: true }])
    expect(controls[0]?.used_by).toEqual([0])
    expect(screens).toEqual([{ screen: 2, viewport: [390, 844], page: [390, 0] }])
  })

  it('tells the problems of a control from what a person has to judge', () => {
    const { controls } = readViewMap({
      controls: [{ id: 'a', problems: [1, 0, 7] }],
      problems: [{ id: 'sure' }, { id: 'unsure', review: true }],
    })
    expect(controls[0]).toMatchObject({ problems: [0], doubts: [1] })
  })
})

const helpOf = (help_url: string) => readRunAccess({ rules: [{ id: 'r', help_url }] }).rules[0]?.help_url

describe('the answer about accessibility', () => {
  it('orders the severities from the worst and keeps those without one', () => {
    expect(readRunAccess({ total: { minor: 1, critical: 2, '': 3, moderate: 0 } }).total).toEqual([
      { severity: 'critical', count: 2 },
      { severity: 'minor', count: 1 },
      { severity: null, count: 3 },
    ])
    expect(readRunAccess({ total: {} }).total).toEqual([])
    expect(readRunAccess({}).total).toBeNull()
  })

  it('never makes a link of an address that is not one', () => {
    expect(helpOf('https://dequeuniversity.com/rules/axe/4.10/label')).toBe(
      'https://dequeuniversity.com/rules/axe/4.10/label',
    )
    expect(helpOf(['java', 'script:alert(1)'].join(''))).toBe('')
  })
})

describe('the answers about a pull request and over time', () => {
  it('leave a part without files at null', () => {
    const { runs, reading } = readPullInterface({
      runs: [
        { run_id: 4, total: null, problems: 2, accessibility: { new: 1, known: 1, unknown: 0, fixed: 3 } },
      ],
      reading: 1,
    })
    expect(runs[0]).toMatchObject({
      total: null,
      change: null,
      problems: 2,
      accessibility: { fresh: 1, known: 1, unknown: 0, fixed: 3 },
    })
    expect(reading).toBe(1)
  })

  it('keep the problems of a run by severity, null when nothing checked it', () => {
    const { repos, trend, counts, stored_history } = readFleetInterface({
      repos: [
        { repo: 'o/a', latest: { problems: { serious: 2, minor: 1 }, total: null } },
        { repo: 'o/b', latest: { problems: null, total: { controls: 2, used: 1 } } },
        { repo: 'o/c', latest: null },
      ],
      trend: [{ day: '2026-12-18', share: 0, problems: null }],
      coverage: { stored_history: true, views: 812, views_untouched: 40, rules: 7 },
    })
    expect(repos.map((r) => r.latest?.problems)).toEqual([
      [
        { severity: 'serious', count: 2 },
        { severity: 'minor', count: 1 },
      ],
      null,
      undefined,
    ])
    expect(trend[0]).toMatchObject({ share: 0, problems: null })
    expect(counts).toEqual({ views: 812, untouched: 40, rules: 7 })
    expect(stored_history).toBe(true)
  })
})
