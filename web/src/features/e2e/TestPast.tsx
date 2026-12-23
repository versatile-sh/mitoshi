import type { RunKey } from '../../api/api'
import { href, runHref } from '../../app/route'
import { count, plural, relative, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { RouteLink } from '../../ui'
import { outcomeLabel } from './derive'
import { isGone, useE2eHistoryQuery } from './e2eApi'
import type { E2EHistory, E2ETest, PastResult } from './types'

const SHOWN = 20

const newest = (results: readonly PastResult[]): PastResult[] => results.slice(0, SHOWN).toReversed()

const marksText = (shown: readonly PastResult[]): string => {
  const bad = (['failed', 'flaky'] as const)
    .map((o) => ({ o, n: shown.filter((r) => r.outcome === o).length }))
    .filter(({ n }) => n > 0)
    .map(({ o, n }) => `${n} ${outcomeLabel[o].toLowerCase()}`)
  return `The newest ${plural(shown.length, 'result')}, the last one at the end: ${bad.join(', ') || 'none failed'}`
}

/** The newest results of a test as one mark each, the last one at the end. */
export const PastMarks = ({ results }: { results: readonly PastResult[] }) => {
  const shown = newest(results)
  return (
    <span className="e2e-past-marks" role="img" aria-label={marksText(shown)}>
      {shown.map((r) => (
        <i key={`${r.run_id}/${r.run_attempt}`} className={`is-${r.outcome}`} />
      ))}
    </span>
  )
}

const often = ({ test: t }: E2EHistory): string =>
  [
    t.failed > 0
      ? `failed in ${count(t.failed)} of ${plural(t.runs, 'run')}`
      : `never failed in ${plural(t.runs, 'run')}`,
    t.flaky ? `flaky in ${count(t.flaky)}` : '',
  ]
    .filter(Boolean)
    .join(', ')

const Since = ({ run, test, past }: { run: RunKey; test: E2ETest; past: E2EHistory }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const first = past.first_failing
  if (!first) return test.outcome === 'failed' ? <>Passes again in the newest run, </> : null
  if (first.run_id === run.id) return <>First failed in this run, </>
  const to = runHref(
    { repo: run.repo, id: first.run_id, attempt: first.run_attempt },
    { tab: 'tests', tests: { test: test.id } },
  )
  return (
    <>
      Failing since{' '}
      <RouteLink to={to} className="e2e-last">
        {relative(first.at, now)}
      </RouteLink>{' '}
      at <span className="mono">{shortSha(first.sha)}</span>,{' '}
    </>
  )
}

/** In place of the history of a test: that nothing is stored, or that it could not be read. */
export const NoPast = ({ error }: { error: unknown }) => (
  <span>{isGone(error) ? 'No earlier result is stored.' : 'The earlier results could not be read.'}</span>
)

/** When a test began to fail and how often it does, beside its newest results, with the way to all of them. */
export const TestPast = ({ run, test }: { run: RunKey; test: E2ETest }) => {
  const { currentData: past, isError, error } = useE2eHistoryQuery({ repo: run.repo, test: test.id })
  const all = (
    <RouteLink to={href({ name: 'e2e', repo: run.repo, test: test.id })} className="e2e-last">
      History
    </RouteLink>
  )
  if (!past) return <p className="e2e-past">{isError ? <NoPast error={error} /> : null}</p>
  return (
    <p className="e2e-past">
      <PastMarks results={past.results} />
      <span className="e2e-past-text">
        <Since run={run} test={test} past={past} />
        {often(past)}
      </span>
      {all}
    </p>
  )
}
