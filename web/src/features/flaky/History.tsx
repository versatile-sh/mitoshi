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
import { commitsOf, historyPoints, impactOf, observationsOf, type FlakyCommit } from './derive'
import { quarantineText } from './quarantine'
import type { FlakyTest, Observation } from './types'
import type { ReactNode } from 'react'

const TREND_RUNS = 6

const aboutRun = (o: Observation, test: FlakyTest): string =>
  [`attempt ${o.attempt || 1}`, runIdLabel(o.run_id), test.project ? '' : o.project]
    .filter(Boolean)
    .join(' · ')

type CommitsProps = { test: FlakyTest; commits: readonly FlakyCommit[]; now: number }

/** The runs of a test under the commit they ran on, each with its result and a link to its tests. */
export const Commits = ({ test, commits, now }: CommitsProps) => (
  <div className="fk-commits">
    {commits.map((c) => (
      <section key={c.sha || c.runs[0]?.run_id} className="fk-commit">
        <h3 className="fk-commit-head">
          <span className="mono">{shortSha(c.sha) || 'No commit'}</span>
          {c.branch ? <span className="fk-branch clip">{c.branch}</span> : null}
          {c.flip ? <Badge tone="warn">{c.both ? 'Failed and passed' : 'Passed on a retry'}</Badge> : null}
        </h3>
        <ul>
          {c.runs.map((o) => (
            <li key={`${o.run_id}-${o.attempt}-${o.project ?? ''}`} className="fk-run">
              <OutcomeIcon outcome={o.status === 'error' ? 'failed' : o.status} />
              <span className="fk-run-id">
                <RouteLink
                  className="row-link"
                  to={runHref({ repo: test.repo, id: o.run_id, attempt: o.attempt }, { tab: 'tests' })}
                >
                  {o.workflow || 'Run'}
                </RouteLink>
                <span className="fk-run-about">{aboutRun(o, test)}</span>
              </span>
              <span className="fk-run-at mono">{o.at ? <RelativeTime at={o.at} now={now} /> : null}</span>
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
  const impact = data ? impactOf(seen) : null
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
          {seen.length < TREND_RUNS ? null : (
            <div className="fk-trend">
              <Sparkline points={historyPoints(seen)} label={`Outcomes of ${test.name}, oldest first`} />
            </div>
          )}
          {seen.length === 0 ? null : <Commits test={test} commits={commitsOf(seen)} now={now} />}
        </div>
      </div>
    </Drawer>
  )
}
