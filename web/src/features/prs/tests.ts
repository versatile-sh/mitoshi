import type { StatTone } from '../../ui'
import { plural } from '../../lib/format'
import { sum } from '../../lib/stats'
import { groupsOf, isLost, type GroupId } from '../e2e/compareDerive'
import type { PullTests } from '../e2e/compareTypes'

/** What the results of the tests come to, in the words of a tile; `words` is empty while nobody knows. */
export type TestsSum = { words: string; note: string; tone: StatTone }

type Said = { words: (n: number) => string; tone: StatTone; why?: string }

const said: Partial<Record<GroupId, Said>> = {
  new: { words: (n) => plural(n, 'new failure'), tone: 'danger' },
  unknown: { words: (n) => `${n} failing`, tone: 'danger', why: 'nothing to compare with' },
  flaky_new: { words: (n) => `${n} newly flaky`, tone: 'warn' },
  known: { words: () => 'No new failures', tone: 'ok', why: 'the others failed before' },
  quarantined: { words: () => 'No new failures', tone: 'ok' },
  fixed: { words: (n) => `${n} fixed`, tone: 'ok' },
}

const quiet = (words: string, note: string): TestsSum => ({ words, note, tone: 'neutral' })

/** The tests of a pull request in one line: the worst that its latest commit did to them, and how many passed. */
export const testsSum = (pull: PullTests | undefined, failed: boolean): TestsSum => {
  if (!pull) return quiet('', failed ? 'The results could not be read' : 'Reading the results')
  const tools = pull.runs.flatMap((c) => c.runs).filter((t) => !isLost(t))
  if (tools.length === 0) {
    if (pull.reading + pull.looking > 0) return quiet('', 'Reading the results')
    if (pull.runs.length === 0) return quiet('No results', 'No run of this commit has a test report')
    return pull.runs.some((c) => c.running)
      ? quiet('', 'The run has no report yet')
      : { words: 'No results', note: 'The run ended without a report', tone: 'warn' }
  }
  const worst = groupsOf(...tools).find((g) => said[g.id])
  const look = worst && said[worst.id]
  const passed = `${sum(tools.map((t) => t.totals.passed))} of ${sum(tools.map((t) => t.totals.tests))} passed`
  const more = pull.runs.some((c) => c.running) && 'so far'
  return {
    words: look ? look.words(worst.count) : 'No new failures',
    note: [passed, look?.why, more].filter(Boolean).join(' · '),
    tone: look ? look.tone : 'ok',
  }
}
