import { memo, useId, useMemo, useState, type ReactNode } from 'react'
import { roomFor, useFirstRows } from '../../lib/firstRows'
import { duration, plural, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { runName, runWorkflowLine } from '../../lib/runName'
import { Badge, Button, Collapse, Icon, RelativeTime, RepoName, RetryButton, Tooltip } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { Fact } from '../fleet/Fact'
import { Said } from '../fleet/Said'
import { FailureLog, OpenRun, ReadingLog, useRunLog } from './FailureLog'
import {
  failKindLabel,
  failKindTone,
  failuresOf,
  foundIn,
  reasonOf,
  runKey,
  type FailedRow,
  type RowHit,
} from './fleetCauses'
import { causeOf, nextOf } from './logLines'
import { Places } from './Places'

const LOGS = 3

const Causes = ({ row, hits }: { row: FailedRow; hits: readonly RowHit[] }) => {
  const [all, setAll] = useState(false)
  const causes = useMemo(() => foundIn(hits), [hits])
  const drawn = all ? causes : causes.slice(0, LOGS)
  const hidden = causes.length - drawn.length
  return (
    <>
      {drawn.map(({ id, name, cause, places, jobs }) => (
        <section key={id} className="fail-log">
          <header className="fail-log-head">
            <b>{name}</b>
            {jobs.length > 0 ? <ClipText className="muted">{jobs.join(', ')}</ClipText> : null}
          </header>
          {places.length > 0 ? <Places places={places} /> : <FailureLog run={row.run} cause={cause} />}
          {cause.hint ? (
            <p className="open-note">
              <Said text={nextOf(cause)} />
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
  const { data, isLoading, isError, error, refetch } = useRunLog(row.run)
  if (row.hits.length > 0) return <Causes row={row} hits={row.hits} />
  if (isLoading) return <ReadingLog />
  if (isError)
    return (
      <p className="open-note">
        Its logs could not be read. <RetryButton error={error} onRetry={() => void refetch()} />
      </p>
    )
  const hits = (data?.failures ?? []).map((f): RowHit => ({
    cause: causeOf(f, row.run.repo),
    jobs: [],
    lines: f.line ? [f.line] : [],
    flaky: f.flaky === true,
  }))
  return hits.length > 0 ? (
    <Causes row={row} hits={hits} />
  ) : (
    <p className="open-note">The logs of this run named no cause.</p>
  )
}

const Facts = ({ row, children }: { row: FailedRow; children?: ReactNode }) => {
  const { run, jobs } = row
  const facts = [
    ['Branch', run.branch],
    ['Commit', shortSha(run.sha)],
    ['By', run.actor],
    ['Event', run.event],
    ['Took', run.duration_s > 0 ? duration(run.duration_s) : ''],
  ].filter((f): f is [string, string] => Boolean(f[1]))
  return (
    <div className="open-about">
      <dl className="open-facts is-pairs">
        {facts.map(([key, value]) => (
          <Fact key={key} name={key}>
            {value}
          </Fact>
        ))}
        {jobs.length > 0 ? (
          <Fact name={jobs.length === 1 ? 'Job' : 'Jobs'}>
            {jobs.map((j) => (
              <span key={j.name} className="fail-job">
                {j.name}
                {j.step ? <span className="muted">{j.step}</span> : null}
              </span>
            ))}
          </Fact>
        ) : null}
      </dl>
      {children}
    </div>
  )
}

/** The way to a failed run, at the line of its main cause. */
export const OpenFailedRun = ({ row }: { row: FailedRow }) => (
  <OpenRun run={row.run} cause={reasonOf(row)?.cause} />
)

/** Why one run failed: the log lines of each cause and the facts of the run; `children` stand under those. */
export const RunBody = ({ row, children }: { row: FailedRow; children?: ReactNode }) => (
  <div className="open-row is-log">
    <div className="open-main">
      <Whys row={row} />
    </div>
    <Facts row={row}>{children}</Facts>
  </div>
)

/** What to say of why a run failed in one line: its main cause, or that nobody read its logs. */
export const saidOf = (row: FailedRow): string => {
  const why = reasonOf(row)
  return why ? why.name : row.read ? 'The logs named no cause' : 'Its logs were not read yet'
}

/** `one` is for a list of one repository, whose rows do not name it. */
export type FailedRunItemProps = { row: FailedRow; one?: boolean; defaultOpen?: boolean }

/** One failed run as a line of the shape of a cause, which opens in place to the log lines of each reason and the facts of the run. */
export const FailedRunItem = memo(({ row, one = false, defaultOpen = false }: FailedRunItemProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  const [open, setOpen] = useState(defaultOpen)
  const [opened, setOpened] = useState(defaultOpen)
  const bodyId = useId()
  const { run } = row
  const said = saidOf(row)
  const toggle = (): void => {
    setOpened(true)
    setOpen((o) => !o)
  }
  return (
    <li className="ins cause is-run">
      <h3 className="ins-title" data-context={failuresOf(run)}>
        <Tooltip title={runName(run)} description={said} disabled={open} whenCut>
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
              {one ? null : (
                <span className="ins-repo clip">
                  <RepoName repo={run.repo} />
                </span>
              )}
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
          <RunBody row={row}>
            <OpenFailedRun row={row} />
          </RunBody>
        ) : null}
      </Collapse>
    </li>
  )
})
FailedRunItem.displayName = 'FailedRunItem'

/** Failed runs as rows of the same shape as the causes: kind, repository, what was built and why it failed, workflow and age. */
export const FailedRuns = ({ rows, one = false }: { rows: readonly FailedRow[]; one?: boolean }) => {
  const { rows: drawn, waiting } = useFirstRows(rows, runKey)
  return (
    <ol
      className={one ? 'ins-list is-fleet is-one is-runs' : 'ins-list is-fleet is-runs'}
      style={roomFor(waiting)}
      aria-label="Failed runs"
    >
      {drawn.map((row) => (
        <FailedRunItem key={runKey(row)} row={row} one={one} />
      ))}
    </ol>
  )
}
