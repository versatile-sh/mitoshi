import { describe, expect, it } from 'vite-plus/test'
import { comparedTest, compareBase, delta, runComparison, toolComparison } from './compareData'
import {
  amount,
  closedText,
  comparedWith,
  doubtsOf,
  groupInfo,
  groupsOf,
  isOutdated,
  keptRows,
  noBaseText,
  quietText,
  tallyOf,
} from './compareDerive'
import type { ToolComparison } from './compareTypes'
import type { E2EReport } from './types'
import { e2eRun, e2eTest, totals } from './testData'

const one = (id: string) => delta([comparedTest({ id })])

describe('groupsOf', () => {
  it('puts what the run broke before what was broken, and that before what is better', () => {
    const all = toolComparison({
      failed: { new: one('a'), known: one('b'), unknown: one('c'), fixed: one('d') },
      flaky: { new: one('e'), known: one('f'), unknown: one('g'), gone: one('h') },
      added: one('i'),
      removed: one('j'),
      changed: one('k'),
    })
    expect(groupsOf(all).map((g) => g.id)).toEqual([
      'new',
      'unknown',
      'flaky_new',
      'known',
      'fixed',
      'flaky_known',
      'flaky_unknown',
      'flaky_gone',
      'added',
      'removed',
      'changed',
    ])
  })

  it('leaves out a list that is empty and one that nobody knows', () => {
    const some = toolComparison({ removed: null, added: one('a') })
    expect(groupsOf(some).map((g) => g.id)).toEqual(['added'])
  })
})

describe('amount', () => {
  it('says at least when the report lacks tests', () => {
    expect(amount(one('a'))).toBe('1')
    expect(amount(delta([], { count: 3, partial: true }))).toBe('at least 3')
  })
})

describe('groupInfo', () => {
  it('names the base branch, and has words for one that nobody knows', () => {
    expect(groupInfo('fixed', { base_branch: 'release/2' })).toBe('Failed on release/2 and passed here.')
    expect(groupInfo('fixed', { base_branch: '' })).toBe('Failed on the base branch and passed here.')
  })
})

describe('comparedWith', () => {
  it('names the base run, by its branch alone when it has no number', () => {
    expect(comparedWith(runComparison(), 'playwright')).toBe('main #41')
    const unnumbered = toolComparison({ base: compareBase({ run_number: 0 }) })
    expect(comparedWith(runComparison([unnumbered]), 'playwright')).toBe('main')
  })

  it('says that there is no base, and nothing before the answer is there', () => {
    expect(comparedWith(runComparison([toolComparison({ base: null })]), 'playwright')).toBe('no base')
    expect(comparedWith(undefined, 'playwright')).toBe('')
    expect(comparedWith(runComparison(), 'cypress')).toBe('')
  })
})

const why = (no_base: string, looked = 0, base_branch = 'main') =>
  noBaseText(toolComparison({ base: null, no_base, looked }), { base_branch })

describe('noBaseText', () => {
  it('gives each reason its own sentence', () => {
    const said = [
      why('no_run'),
      why('no_report', 10),
      why('unread', 2),
      why('other_format', 1),
      why('not_listed'),
      why('no_run', 0, ''),
    ]
    expect(new Set(said).size).toBe(said.length)
    expect(said[1]).toBe('No report of Playwright in 10 earlier runs of this workflow on main.')
    expect(said[5]).toBe('The base branch is not known.')
  })
})

describe('doubtsOf', () => {
  it('has none when both reports are whole', () => {
    expect(doubtsOf(runComparison(), 'playwright')).toEqual([])
  })

  it('tells a run that is still going from one that lost a part', () => {
    const going = runComparison([toolComparison({ gaps: ['still_running'], removed: null })])
    expect(doubtsOf(going, 'playwright')).toEqual([
      'This run is still going: more tests may fail, and the tests that are gone are not known before it is over.',
    ])
    const lost = runComparison([toolComparison({ gaps: ['still_running', 'missing_shard', 'too_large'] })], {
      coverage: [
        {
          reason: 'missing_shard',
          artifact: '',
          framework: 'playwright',
          shard: 2,
          count: 1,
          names: [],
          patterns: [],
        },
        {
          reason: 'missing_shard',
          artifact: '',
          framework: 'playwright',
          shard: 5,
          count: 1,
          names: [],
          patterns: [],
        },
        {
          reason: 'missing_shard',
          artifact: '',
          framework: 'cypress',
          shard: 9,
          count: 1,
          names: [],
          patterns: [],
        },
      ],
    })
    expect(doubtsOf(lost, 'playwright')[0]).toBe(
      'This run may lack tests: it is still going, shards 2, 5 left no report, an artifact is too large to read. Every list may be longer, and the tests that are gone are not known.',
    )
    expect(doubtsOf(lost, 'playwright', 'run')[0]).toBe(
      'This run may lack tests, so every list may be longer and the tests that are gone are not known.',
    )
  })

  it('says what a base that lacks tests cannot prove', () => {
    const c = runComparison([toolComparison({ base: compareBase({ gaps: ['expired'] }), added: null })])
    expect(doubtsOf(c, 'playwright')).toEqual([
      'main #41 may lack tests: an artifact has expired. More tests may be fixed, and the tests that were added are not known.',
    ])
  })

  it('names the report that does not tell retries', () => {
    const here = toolComparison({ totals: totals({ flaky: null }) })
    const there = toolComparison({ base: compareBase({ totals: totals({ flaky: null }) }) })
    expect(doubtsOf(runComparison([here]), 'playwright')[0]).toMatch(
      /^The report of this run does not tell retries/,
    )
    expect(doubtsOf(runComparison([there]), 'playwright')[0]).toMatch(/^The report of main #41 does not tell/)
  })

  it('says when the changed files are not all known, and is silent for a run of no pull request', () => {
    const unknown = toolComparison({ changed: null })
    const cut = toolComparison({ changed: delta([], { partial: true }) })
    expect(doubtsOf(runComparison([unknown]), 'playwright')[0]).toBe(
      'The files that pull request #7 changes could not be read.',
    )
    expect(doubtsOf(runComparison([cut]), 'playwright')[0]).toMatch(/changes more files than are read/)
    expect(doubtsOf(runComparison([unknown], { pull_request: 0 }), 'playwright')).toEqual([])
  })

  it('tells of a tool that left nothing here, whichever tool is on screen', () => {
    const gone = toolComparison({
      framework: 'cypress',
      gaps: ['no_report'],
      totals: totals(),
      changed: null,
    })
    expect(doubtsOf(runComparison([toolComparison(), gone]), 'playwright')).toEqual([
      'Cypress left no report in this run, and a job failed. main #41 has 5 tests of it.',
    ])
  })

  it('does not hide a reason it has no words for', () => {
    const c = runComparison([toolComparison({ gaps: ['constructor'] })])
    expect(doubtsOf(c, 'playwright')[0]).toContain('a part of the report is missing')
  })
})

const quiet = (over: Partial<ToolComparison>) => quietText(toolComparison(over), { base_branch: 'main' })

describe('quietText', () => {
  it('claims that nothing changed only when both reports are whole', () => {
    expect(quiet({})).toEqual({
      title: 'No difference',
      text: 'No test failed or needed a retry, and none was fixed, added or removed since main.',
    })
    const lacking = {
      title: 'No difference found',
      text: 'No test failed or needed a retry in the results that were read.',
    }
    expect(quiet({ gaps: ['missing_shard'] })).toEqual(lacking)
    expect(quiet({ base: compareBase({ gaps: ['expired'] }) })).toEqual(lacking)
    expect(quiet({ base: null })).toEqual({
      title: 'Nothing failed',
      text: 'No test failed or needed a retry.',
    })
  })

  it('does not say that no test needed a retry when the report cannot tell', () => {
    expect(quiet({ base: null, totals: totals({ flaky: null }) }).text).toBe(
      'No test failed. Whether a retry was needed is not available.',
    )
  })
})

describe('closedText', () => {
  it('is there only when an error is held back', () => {
    const failed = toolComparison({ totals: totals({ failed: 1 }) })
    expect(closedText(runComparison([failed], { can_read_detail: false }), failed)).not.toBe('')
    expect(closedText(runComparison([failed]), failed)).toBe('')
    expect(closedText(runComparison([], { can_read_detail: false }), toolComparison())).toBe('')
  })
})

describe('tallyOf', () => {
  it('counts what decides a review and nothing else', () => {
    const c = toolComparison({
      failed: {
        new: delta([], { count: 2 }),
        known: one('b'),
        unknown: null,
        fixed: delta([], { count: 3, partial: true }),
      },
      flaky: { new: one('e'), known: one('f'), unknown: null, gone: one('h') },
      added: one('i'),
    })
    expect(tallyOf(c).map((t) => [t.text, t.partial])).toEqual([
      ['2 new failures', false],
      ['1 newly flaky', false],
      ['1 known failure', false],
      ['3 fixed', true],
    ])
  })

  it('is empty when nothing failed and nothing got better', () => {
    expect(tallyOf(toolComparison())).toEqual([])
  })
})

describe('keptRows', () => {
  const here = new Map([['a', e2eTest({ id: 'a', tags: ['smoke'], outcome: 'failed' })]])
  const mine = comparedTest({ id: 'a', outcome: 'failed' })
  const gone = comparedTest({ id: 'z', outcome: null, title_path: ['Cart', 'old name'] })

  it('reads the tags of a test from the report of the run', () => {
    expect(keptRows([mine], { tag: ['smoke'] }, here)).toEqual([mine])
    expect(keptRows([mine], { tag: ['visual'] }, here)).toEqual([])
  })

  it('finds a test that only the base has by its name, its file and its project', () => {
    expect(keptRows([mine, gone], { q: 'OLD name' }, here)).toEqual([gone])
    expect(keptRows([mine, gone], { project: ['chromium'] }, here)).toEqual([mine, gone])
    expect(keptRows([mine, gone], { spec: ['tests/other.spec.ts'] }, here)).toEqual([])
  })

  it('leaves it out of a filter on what it cannot have', () => {
    expect(keptRows([gone], { outcome: ['passed'] }, here)).toEqual([])
    expect(keptRows([gone], { tag: ['smoke'] }, here)).toEqual([])
  })
})

const reportWith = (failure: 'new' | 'unknown'): E2EReport => ({
  repo: 'o/r',
  run_id: 71,
  run_attempt: 1,
  runs: [e2eRun({ tests: [e2eTest({ id: 'a', outcome: 'failed', failure })] })],
  coverage: [],
  base_branch: '',
  can_read_detail: true,
  jira: null,
})

describe('isOutdated', () => {
  const judged = runComparison([
    toolComparison({
      failed: {
        new: delta([comparedTest({ id: 'a', failure: 'new' })]),
        known: delta(),
        unknown: delta(),
        fixed: null,
      },
    }),
  ])

  it('is true for a report whose failures were judged before the base was read', () => {
    expect(isOutdated(reportWith('unknown'), judged)).toBe(true)
    expect(isOutdated(reportWith('new'), judged)).toBe(false)
  })

  it('is false when there is no report to compare', () => {
    expect(isOutdated(undefined, judged)).toBe(false)
  })
})

const failing = (framework: string, id: string) =>
  toolComparison({
    framework,
    failed: {
      new: delta([comparedTest({ id, framework })]),
      known: delta(),
      unknown: delta(),
      fixed: delta(),
      ...(framework === 'go' ? { quarantined: delta([comparedTest({ id: 'q', framework })]) } : {}),
    },
  })

const same = (framework: string, flaky: number | null) =>
  toolComparison({ framework, totals: totals({ tests: 1, passed: 1, flaky }) })

describe('several tools together', () => {
  const go = failing('go', 'g')
  const pytest = {
    ...failing('pytest', 'p'),
    totals: totals({ tests: 2, passed: 1, failed: 1, flaky: null }),
  }
  const c = runComparison([go, pytest])

  it('have one list of each kind, with the tests of all', () => {
    const groups = groupsOf(go, pytest)
    expect(groups.map((g) => [g.id, g.count, g.tests.map((t) => t.id)])).toEqual([
      ['new', 2, ['g', 'p']],
      ['quarantined', 1, ['q']],
    ])
    expect(tallyOf(go, pytest).map((t) => t.text)).toEqual(['2 new failures', '1 quarantined'])
  })

  it('name the base once when it is the same, and name whose doubt a sentence is', () => {
    expect(comparedWith(c, 'all')).toBe('main #41')
    expect(doubtsOf(c, 'all')).toEqual([
      'pytest: The report of this run does not tell retries, so flaky tests cannot be compared.',
    ])
    const other = runComparison([go, { ...pytest, base: null }])
    expect(comparedWith(other, 'all')).toBe('several bases')
  })

  it('say who cannot tell a retry when nothing differs', () => {
    expect(quietText([same('go', 0), same('pytest', null)], c).text).toContain(
      'Whether a retry was needed is not available for pytest.',
    )
  })
})
