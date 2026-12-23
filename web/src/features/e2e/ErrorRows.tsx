import { runHref } from '../../app/route'
import { absoluteTime, count, plural, relative, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { RelativeTime, RouteLink, Table, Td, Th, Tooltip } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { causeParts } from './causeText'
import type { ErrorRun, ErrorStat, ErrorTest } from './errorStats'
import { listedKey, openHref } from './openIn'
import { RowGo, RowName, TestName, Took } from './parts'
import { NameHead, Ranked, RepoCell, RepoHead, type HeadNote } from './StatRows'
import { runName } from './PastStrip'
import type { Framework } from './types'
import { stackName } from './stacks'

/** Why an error has no text for this reader. */
export const HIDDEN_TEXT = 'The text of an error needs the export permission on its repository.'

/** The text of an error, or a name made of its id for a reader who may not see the text. */
export const errorTitle = (e: Pick<ErrorStat, 'id' | 'message'>): string =>
  e.message || `Error ${e.id.slice(0, 8)}`

type InRun = { repo: string; run: ErrorRun; tool: Framework | undefined; test?: string }

/** The Tests tab of a run, on one test when it is named. */
export const errorRunHref = ({ repo, run, tool, test }: InRun): string =>
  runHref(
    { repo, id: run.run_id, attempt: run.run_attempt },
    { tab: 'tests', tests: { ...(tool ? { tool } : {}), ...(test ? { test } : {}) } },
  )

const LastRun = ({ at, now, ...run }: InRun & { at: string; now: number }) => (
  <Tooltip
    title={`Open ${runName(run.run)}`}
    description={[run.run.branch, shortSha(run.run.sha), absoluteTime(at).local].filter(Boolean).join(' · ')}
  >
    {(bind) => (
      <RouteLink
        {...bind}
        className="e2e-last"
        to={errorRunHref(run)}
        aria-label={`${relative(at, now)}, open ${runName(run.run)}`}
      >
        {relative(at, now)}
      </RouteLink>
    )}
  </Tooltip>
)

const inItsRepo = (e: ErrorStat): string => openHref({ name: 'e2e', only: e.repo, tab: 'errors' }, e)

type ErrorRowsProps = {
  errors: readonly ErrorStat[]
  fleet: boolean
  to?: (error: ErrorStat) => string
  open?: string | undefined
  note?: HeadNote
}

/** The errors of a time range, the most frequent first: a row opens the tests that had it, beside the list when `to` says where, and its last date opens the newest run with it; `open` is the one on screen. */
export const ErrorRows = ({ errors, fleet, to, open, note }: ErrorRowsProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Table
      className={`ln-table e2e-table e2e-lines${to ? ' is-opening' : ''}`}
      label="Errors, most frequent first"
      sticky
    >
      <thead>
        <tr>
          <NameHead note={note}>Error</NameHead>
          {fleet ? <RepoHead /> : null}
          <Th num className="e2e-w-num e2e-opt-first">
            First seen
          </Th>
          <Th num className="e2e-w-num e2e-opt-attempts" tip="Opens the newest run that had it.">
            Last seen
          </Th>
          <Th
            num
            className="e2e-w-num e2e-opt-signs"
            tip="The time of the attempts that failed with it, added up."
          >
            Time lost
          </Th>
          <Th num className="e2e-w-slim e2e-opt-project" tip="Runs that had it.">
            Runs
          </Th>
          <Th num className="e2e-w-slim e2e-opt-attempts" tip="Different tests that had it.">
            Tests
          </Th>
          <Th num className="e2e-w-tight" tip="Attempts that failed with this error, retries included.">
            <Ranked>Failures</Ranked>
          </Th>
        </tr>
      </thead>
      <tbody>
        {errors.map((e) => {
          const { name, about } = causeParts(errorTitle(e))
          const stacks = e.frameworks.map((f) => stackName(f)).join(' · ')
          return (
            <tr key={listedKey(e)} className={listedKey(e) === open ? 'is-open' : undefined}>
              <Td label="Error">
                <RowName
                  to={(to ?? inItsRepo)(e)}
                  tip={
                    <span className="ln-tip">
                      <span className="e2e-tip-text">{e.message || HIDDEN_TEXT}</span>
                      <span className="ln-tip-meta">{`${stacks} · ${plural(e.tests, 'test')}`}</span>
                    </span>
                  }
                  repo={fleet ? e.repo : undefined}
                  sub={about || stacks}
                >
                  {name}
                </RowName>
                {to ? <RowGo /> : null}
              </Td>
              {fleet ? <RepoCell repo={e.repo} /> : null}
              <Td label="First seen" className="col-num mono e2e-opt-first">
                <RelativeTime at={e.first_at} now={now} />
              </Td>
              <Td label="Last seen" className="col-num mono e2e-opt-attempts">
                <LastRun repo={e.repo} run={e.last_run} tool={e.frameworks[0]} at={e.last_at} now={now} />
              </Td>
              <Td label="Time lost" className="col-num mono e2e-opt-signs">
                <Took value={e.duration_ms} />
              </Td>
              <Td label="Runs" className="col-num mono e2e-opt-project">
                {count(e.runs)}
              </Td>
              <Td label="Tests" className="col-num mono e2e-opt-attempts">
                {count(e.tests)}
              </Td>
              <Td label="Failures" className="col-num mono">
                {count(e.count)}
              </Td>
            </tr>
          )
        })}
      </tbody>
    </Table>
  )
}

/** The tests that had one error, the one with most runs first; a row opens the test in the newest run where it had the error. */
export const ErrorTestRows = ({ repo, tests }: { repo: string; tests: readonly ErrorTest[] }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Table className="ln-table e2e-table" label="Tests with this error" sticky>
      <thead>
        <tr>
          <Th>Test</Th>
          <Th className="e2e-w-project e2e-opt-project">Project</Th>
          <Th num className="e2e-w-num e2e-opt-signs">
            First seen
          </Th>
          <Th num className="e2e-w-num e2e-opt-attempts">
            Last seen
          </Th>
          <Th num className="e2e-w-slim" tip="Runs where the test had this error.">
            <Ranked>Runs</Ranked>
          </Th>
        </tr>
      </thead>
      <tbody>
        {tests.map((t) => (
          <tr key={`${t.framework}/${t.id}`}>
            <Td label="Test">
              <TestName
                test={t.title_path.length ? t : { ...t, title_path: [`Test ${t.id.slice(0, 8)}`] }}
                to={errorRunHref({ repo, run: t.last_run, tool: t.framework, test: t.id })}
                meta={[t.spec, t.project, `opens ${runName(t.last_run)}`].filter(Boolean).join(' · ')}
              />
            </Td>
            <Td label="Project" className="e2e-opt-project">
              <ClipText className="ln-quiet">{t.project || '–'}</ClipText>
            </Td>
            <Td label="First seen" className="col-num mono e2e-opt-signs">
              <RelativeTime at={t.first_at} now={now} />
            </Td>
            <Td label="Last seen" className="col-num mono e2e-opt-attempts">
              <RelativeTime at={t.last_at} now={now} />
            </Td>
            <Td label="Runs" className="col-num mono">
              {count(t.runs)}
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}
