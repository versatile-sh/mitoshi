import { useId, useState } from 'react'
import { duration, plural, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { runName, runWorkflowLine } from '../../lib/runName'
import { Badge, Button, Collapse, Icon, RelativeTime, RepoName, Tooltip } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { FailureLog, OpenRun, ReadingLog, Said, useRunLog } from './FailureLog'
import { causeName, failKindLabel, failKindTone, reasonOf, type FailedRow } from './fleetCauses'
import { causeOf } from './logLines'
import type { Cause } from './report'

const LOGS = 3

type Why = { cause: Cause; jobs: string[] }

const Causes = ({ row, found }: { row: FailedRow; found: Why[] }) => {
  const [all, setAll] = useState(false)
  const drawn = all ? found : found.slice(0, LOGS)
  const hidden = found.length - drawn.length
  return (
    <>
      {drawn.map(({ cause, jobs }) => (
        <section key={`${cause.kind}/${cause.test}/${cause.title}`} className="fail-log">
          <header className="fail-log-head">
            <b>{causeName(cause)}</b>
            {jobs.length > 0 ? <ClipText className="muted">{jobs.join(', ')}</ClipText> : null}
          </header>
          <FailureLog run={row.run} cause={cause} />
          {cause.hint ? (
            <p className="fail-note">
              <Said text={cause.hint} />
            </p>
          ) : null}
        </section>
      ))}
      {hidden > 0 ? (
        <Button onClick={() => setAll(true)}>{`Show ${plural(hidden, 'more cause')}`}</Button>
      ) : null}
    </>
  )
}

const Whys = ({ row }: { row: FailedRow }) => {
  const { data, isLoading, isError, refetch } = useRunLog(row.run)
  if (row.hits.length > 0) return <Causes row={row} found={row.hits} />
  if (isLoading) return <ReadingLog />
  if (isError)
    return (
      <p className="fail-note">
        Its logs could not be read.{' '}
        <Button variant="ghost" onClick={() => void refetch()}>
          Try again
        </Button>
      </p>
    )
  const found = (data?.failures ?? []).map((f): Why => ({ cause: causeOf(f, row.run.repo), jobs: [] }))
  return found.length > 0 ? (
    <Causes row={row} found={found} />
  ) : (
    <p className="fail-note">The logs of this run named no cause.</p>
  )
}

const Facts = ({ row }: { row: FailedRow }) => {
  const { run, jobs } = row
  const facts = [
    ['Branch', run.branch],
    ['Commit', shortSha(run.sha)],
    ['By', run.actor],
    ['Event', run.event],
    ['Took', run.duration_s > 0 ? duration(run.duration_s) : ''],
  ].filter((f): f is [string, string] => Boolean(f[1]))
  return (
    <div className="fail-side">
      <dl className="fail-facts">
        {facts.map(([key, value]) => (
          <div key={key} className="fail-fact">
            <dt>{key}</dt>
            <dd>{value}</dd>
          </div>
        ))}
        {jobs.length > 0 ? (
          <div className="fail-fact">
            <dt>{jobs.length === 1 ? 'Job' : 'Jobs'}</dt>
            <dd>
              {jobs.map((j) => (
                <span key={j.name} className="fail-job">
                  {j.name}
                  {j.step ? <span className="muted">{j.step}</span> : null}
                </span>
              ))}
            </dd>
          </div>
        ) : null}
      </dl>
      <OpenRun run={run} cause={reasonOf(row) ?? undefined} />
    </div>
  )
}

/** One failed run as a line of the shape of a cause, which opens in place to the log lines of each reason and the facts of the run. */
export const FailedRunItem = ({ row, defaultOpen = false }: { row: FailedRow; defaultOpen?: boolean }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const [open, setOpen] = useState(defaultOpen)
  const [opened, setOpened] = useState(defaultOpen)
  const bodyId = useId()
  const { run } = row
  const why = reasonOf(row)
  const said = why ? causeName(why) : row.read ? 'The logs named no cause' : 'Its logs were not read yet'
  const toggle = (): void => {
    setOpened(true)
    setOpen((o) => !o)
  }
  return (
    <li className="ins cause is-run">
      <h3 className="ins-title">
        <Tooltip title={runName(run)} description={said} disabled={open}>
          {(bind) => (
            <button
              type="button"
              {...bind}
              className="ins-toggle"
              aria-expanded={open}
              aria-controls={bodyId}
              onClick={toggle}
            >
              <Icon name="chevron-down" className={open ? 'row-caret' : 'row-caret is-closed'} />
              <Badge tone={failKindTone[row.kind]}>{failKindLabel[row.kind]}</Badge>
              <span className="ins-repo clip">
                <RepoName repo={run.repo} />
              </span>
              <span className="fail-run-text">
                <span className="clip">{runName(run)}</span>
                <span className="fail-run-why muted clip">{said}</span>
              </span>
            </button>
          )}
        </Tooltip>
        <span className="cause-reach" onClick={toggle}>
          <span className="clip muted">{runWorkflowLine(run)}</span>
          <RelativeTime at={row.at} now={now} />
        </span>
      </h3>
      <Collapse open={open} id={bodyId}>
        {opened ? (
          <div className="fail-open">
            <div className="fail-logs">
              <Whys row={row} />
            </div>
            <Facts row={row} />
          </div>
        ) : null}
      </Collapse>
    </li>
  )
}

/** Failed runs as rows of the same shape as the causes: kind, repository, what was built and why it failed, workflow and age. */
export const FailedRuns = ({ rows }: { rows: FailedRow[] }) => (
  <ol className="ins-list is-fleet" aria-label="Failed runs">
    {rows.map((row) => (
      <FailedRunItem key={`${row.run.repo}/${row.run.id}/${row.run.attempt}`} row={row} />
    ))}
  </ol>
)
