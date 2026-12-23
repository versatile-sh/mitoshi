import { timeQuery, useTimeRange } from '../../app/range'
import { runHref } from '../../app/route'
import { plural, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import { runIdLabel } from '../../lib/runName'
import {
  Badge,
  Drawer,
  DrawerHead,
  Empty,
  ErrorState,
  RelativeTime,
  RouteLink,
  Skeleton,
  Sparkline,
} from '../../ui'
import { OutcomeIcon } from '../e2e/parts'
import { useFlakyHistoryQuery } from './api'
import {
  commitsOf,
  historyPoints,
  impactOf,
  observationsOf,
  runsOf,
  type FlakyCommit,
  type FlakyRun,
} from './derive'
import { quarantineText } from './quarantine'
import type { FlakyTest } from './types'
import type { ReactNode } from 'react'

const TREND_RUNS = 6

const aboutRun = (run: FlakyRun, test: FlakyTest): string =>
  [
    run.outcome === 'flaky' ? 'failed, then passed' : '',
    run.attempt > 1 ? `attempt ${run.attempt}` : '',
    runIdLabel(run.id),
    test.project ? '' : run.project,
  ]
    .filter(Boolean)
    .join(' · ')

type CommitsProps = { test: FlakyTest; commits: readonly FlakyCommit[]; now: number }

/** The runs of a test under the commit they ran on, each with its result and a link to its tests. */
export const Commits = ({ test, commits, now }: CommitsProps) => (
  <div className="fk-commits">
    {commits.map((c) => (
      <section key={c.sha || c.runs[0]?.id} className="fk-commit">
        <h3 className="fk-commit-head">
          <span className="mono">{shortSha(c.sha) || 'No commit'}</span>
          {c.branch ? <span className="fk-branch clip">{c.branch}</span> : null}
          {c.flip ? <Badge tone="warn">{c.both ? 'Failed and passed' : 'Passed on a retry'}</Badge> : null}
        </h3>
        <ul>
          {c.runs.map((run) => (
            <li key={`${run.id}-${run.project}`} className="fk-run">
              <OutcomeIcon outcome={run.outcome} />
              <span className="fk-run-id">
                <RouteLink
                  className="row-link"
                  to={runHref({ repo: test.repo, id: run.id, attempt: run.attempt }, { tab: 'tests' })}
                >
                  {run.workflow || 'Run'}
                </RouteLink>
                <span className="fk-run-about">{aboutRun(run, test)}</span>
              </span>
              <span className="fk-run-at mono">{run.at ? <RelativeTime at={run.at} now={now} /> : null}</span>
            </li>
          ))}
        </ul>
      </section>
    ))}
  </div>
)

type HistoryProps = { test: FlakyTest; actions: ReactNode; onClose: () => void }

/** The sheet of a flaky test: how often it changed its mind, and every run it was seen in by commit. */
export const History = ({ test, actions, onClose }: HistoryProps) => {
  const time = useTimeRange()
  const now = useNow(RELATIVE_TICK_MS)
  const { data, isLoading, isError, error, refetch } = useFlakyHistoryQuery({
    repo: test.repo,
    suite: test.suite,
    name: test.name,
    ...timeQuery(time),
  })
  const seen = data ? observationsOf(test, data.observations) : []
  const runs = runsOf(seen)
  const impact = data ? impactOf(runs) : null
  return (
    <Drawer open onClose={onClose} label={`History of ${test.name}`} side="end" className="fk-drawer">
      <div className="drawer-frame">
        <DrawerHead
          title={test.name}
          closeLabel="Close history"
          onClose={onClose}
          sub={[nameOf(test.repo), test.suite, test.project].filter(Boolean).join(' · ')}
          actions={actions}
        />
        <dl className="drawer-facts">
          <div>
            <dt>Failed, then passed</dt>
            <dd>
              <strong>{test.flips}</strong> of {plural(test.shas, 'commit')}
            </dd>
          </div>
          <div>
            <dt>Still failed at the end</dt>
            <dd>
              <strong>{impact ? impact.failed : '–'}</strong>
              {impact ? ` of ${plural(impact.total, 'run')}` : ''}
            </dd>
          </div>
          <div>
            <dt>Last seen</dt>
            <dd>
              <strong>{test.last_seen ? <RelativeTime at={test.last_seen} now={now} short /> : '–'}</strong>
              {test.last_seen ? ' ago' : ''}
            </dd>
          </div>
        </dl>
        <div className="drawer-body">
          {test.quarantine ? <p className="muted">{quarantineText(test.quarantine)}</p> : null}
          {isLoading ? <Skeleton lines={6} /> : null}
          {isError && data === undefined ? <ErrorState error={error} onRetry={() => void refetch()} /> : null}
          {data && seen.length === 0 ? <Empty title="No run of this test in this time range" /> : null}
          {runs.length < TREND_RUNS ? null : (
            <div className="fk-trend">
              <Sparkline points={historyPoints(runs)} label={`Outcomes of ${test.name}, oldest first`} />
            </div>
          )}
          {seen.length === 0 ? null : <Commits test={test} commits={commitsOf(seen)} now={now} />}
        </div>
      </div>
    </Drawer>
  )
}
