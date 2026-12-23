import { describe, expect, it } from 'vite-plus/test'
import { comparedTest, delta, pullTests, runComparison, toolComparison } from '../e2e/compareData'
import type { ToolComparison } from '../e2e/compareTypes'
import { totals } from '../e2e/testData'
import { testsSum } from './tests'

const tool = (failed: Partial<ToolComparison['failed']>, more: Partial<ToolComparison> = {}) =>
  toolComparison({
    totals: totals({ tests: 9, passed: 6, failed: 3 }),
    failed: { new: null, known: null, unknown: null, fixed: null, ...failed },
    flaky: { new: null, known: null, unknown: null, gone: null },
    ...more,
  })

const of = (...tools: ToolComparison[]) => testsSum(pullTests([runComparison(tools)]), false)

describe('testsSum', () => {
  it('names the worst that the change did to the tests of every tool', () => {
    const known = tool({ known: delta([comparedTest()]) })
    const broke = tool({ new: delta([comparedTest(), comparedTest({ id: 'b' })]) })
    expect(of(known, broke)).toEqual({ words: '2 new failures', note: '12 of 18 passed', tone: 'danger' })
    expect(of(tool({ new: delta([comparedTest()]) })).words).toBe('1 new failure')
  })

  it('does not blame the change for what failed before', () => {
    expect(of(tool({ known: delta([comparedTest()]) }))).toEqual({
      words: 'No new failures',
      note: '6 of 9 passed · the others failed before',
      tone: 'ok',
    })
  })

  it('says that nobody can tell when there is nothing to compare with', () => {
    expect(of(tool({ unknown: delta([comparedTest()]) }))).toMatchObject({
      words: '1 failing',
      note: '6 of 9 passed · nothing to compare with',
    })
  })

  it('has no words while the results are read or could not be read, and never calls that a pass', () => {
    expect(testsSum(undefined, false)).toMatchObject({ words: '', note: 'Reading the results' })
    expect(testsSum(undefined, true)).toMatchObject({ words: '', note: 'The results could not be read' })
    expect(testsSum(pullTests([], { looking: 2 }), false)).toMatchObject({ words: '', tone: 'neutral' })
    expect(testsSum(pullTests([runComparison([], { running: true })]), false).words).toBe('')
  })

  it('tells a commit without reports from a run that lost its report', () => {
    expect(testsSum(pullTests([]), false)).toMatchObject({ words: 'No results', tone: 'neutral' })
    expect(testsSum(pullTests([runComparison([])]), false)).toMatchObject({
      words: 'No results',
      tone: 'warn',
    })
  })
})
