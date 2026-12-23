import { useState } from 'react'
import { currentTransport } from '../../api/api'
import { href } from '../../app/route'
import { count, plural, relative, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import {
  Cell,
  ClipLink,
  ErrorState,
  Icon,
  Menu,
  MenuItem,
  Page,
  Popover,
  RelativeTime,
  RouteLink,
  Skeleton,
  Stat,
  StatGrid,
  Table,
  Td,
  Th,
} from '../../ui'
import '../bounded.css'
import { ClipText } from '../fleet/ClipText'
import { quarantineTarget } from '../flaky/quarantine'
import { QuarantineDialog, useAside } from '../flaky/Quarantining'
import { GuidedEmpty, routeAction } from '../onboarding/empty'
import { saveCsv } from './csv'
import { ms, outcomeLabel, placeOf, share, slowestText, titleOf } from './derive'
import { isGone, useE2eHistoryQuery } from './e2eApi'
import './e2e.css'
import './history.css'
import { OpenHead } from './OpenHead'
import { PastPanels } from './PastPanels'
import { LongName, Missing, OutcomeIcon, RowFlag, RowName, StatMarks, Took } from './parts'
import { pastRun, PastStrip, runName, sameResult, STRIP_RESULTS, type StripResult } from './PastStrip'
import { fullReport, sentences, stackName } from './stacks'
import type { E2EHistory, PastResult, TestStat } from './types'

export { PastStrip }

type ToTest = (test: TestStat) => string

const Projects = ({ rows, current, to }: { rows: readonly TestStat[]; current: string; to: ToTest }) => (
  <Table className="ln-table e2e-table" label="The same test under each project" sticky>
    <thead>
      <tr>
        <Th>Project</Th>
        <Th num className="e2e-w-slim">
          Failed
        </Th>
        <Th num className="e2e-w-slim e2e-opt-attempts">
          Flaky
        </Th>
        <Th num className="e2e-w-tight">
          Usual time
        </Th>
      </tr>
    </thead>
    <tbody>
      {rows.map((p) => (
        <tr key={p.id} aria-current={p.id === current ? 'page' : undefined}>
          <Td label="Project">
            <span className="dt-cell">
              <OutcomeIcon outcome={p.last_outcome} />
              {p.id === current ? (
                <ClipText className="e2e-here">{p.project || 'No project name'}</ClipText>
              ) : (
                <ClipLink
                  className="ln-name row-link"
                  to={to(p)}
                  tip={`Open the history under ${p.project || 'no project name'}`}
                >
                  {p.project || 'No project name'}
                </ClipLink>
              )}
            </span>
          </Td>
          <Td label="Failed" className="col-num mono">
            {share(p.failure_rate)}
          </Td>
          <Td label="Flaky" className="col-num mono e2e-opt-attempts">
            {p.flaky_rate === null ? (
              <Missing how={sentences('No report could tell.', fullReport(p.framework))} />
            ) : (
              share(p.flaky_rate)
            )}
          </Td>
          <Td label="Usual time" className="col-num mono">
            <Took value={p.p50_ms} />
          </Td>
        </tr>
      ))}
    </tbody>
  </Table>
)

const neverRan = (r: PastResult): boolean => r.outcome === 'skipped' || r.outcome === 'not_run'

type PastResultsProps = {
  results: readonly PastResult[]
  to: (result: PastResult) => string
  first?: PastResult | null
  how?: string
}

/** The past results of a test, newest first; a row opens `to`, its run. The attempts have a column when a report told them, and `how` says why one of them did not. */
export const PastResults = ({ results, to, first = null, how = '' }: PastResultsProps) => {
  const now = useNow(RELATIVE_TICK_MS)
  const told = results.some((r) => r.retries !== null)
  return (
    <Table className="ln-table e2e-table e2e-past-list" label="Every result of this test" sticky>
      <thead>
        <tr>
          <Th>Run</Th>
          <Th className="e2e-w-commit e2e-opt-project">Commit</Th>
          {told ? (
            <Th num className="e2e-w-tight e2e-opt-attempts">
              Attempts
            </Th>
          ) : null}
          <Th num className="e2e-w-tight">
            Duration
          </Th>
          <Th num className="e2e-w-num">
            When
          </Th>
        </tr>
      </thead>
      <tbody>
        {results.map((r) => (
          <tr key={`${r.run_id}/${r.run_attempt}`}>
            <Td label="Run">
              <span className="dt-cell">
                <OutcomeIcon outcome={r.outcome} />
                <RowName
                  to={to(r)}
                  tip={[
                    `${runName(r)}, ${outcomeLabel[r.outcome].toLowerCase()}${r.branch ? ` on ${r.branch}` : ''}`,
                    shortSha(r.sha),
                  ]
                    .filter(Boolean)
                    .join(', ')}
                  trail={r.branch}
                  sub={[r.branch, shortSha(r.sha)].filter(Boolean).join(' · ')}
                >
                  <span>{runName(r)}</span>
                </RowName>
                {sameResult(r, first) ? (
                  <RowFlag icon="flag" tone="danger">
                    First failure: the oldest result of the failures the test is in now.
                  </RowFlag>
                ) : null}
              </span>
            </Td>
            <Td label="Commit" className="mono ln-quiet e2e-opt-project">
              {shortSha(r.sha) || '–'}
            </Td>
            {told ? (
              <Td label="Attempts" className="col-num mono e2e-opt-attempts">
                {neverRan(r) ? '–' : r.retries === null ? <Missing how={how} /> : r.retries + 1}
              </Td>
            ) : null}
            <Td label="Duration" className="col-num mono">
              {neverRan(r) ? '–' : <Took value={r.duration_ms} />}
            </Td>
            <Td label="When" className="col-num mono">
              {r.at ? <RelativeTime at={r.at} now={now} /> : '–'}
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const mixedText = (n: number): string =>
  n === 0 ? 'no commit both passed and failed' : `${plural(n, 'commit')} both passed and failed`

const HistoryMenu = ({ repo, test: t }: { repo: string; test: TestStat }) => {
  const { aside, reason, off, act } = useAside(repo, t.quarantine)
  const [asking, setAsking] = useState(false)
  return (
    <>
      <Popover
        label="More about this test"
        placement="end"
        caret={false}
        triggerClassName="is-quiet"
        trigger={<Icon name="more" size={16} />}
      >
        {(close) => (
          <div className="e2e-issue">
            <Menu label="More about this test">
              <MenuItem
                icon="flag"
                disabled={off}
                onSelect={() => {
                  close()
                  act(() => setAsking(true))
                }}
              >
                {aside ? 'Lift quarantine' : 'Quarantine this test'}
              </MenuItem>
              <MenuItem
                icon="download"
                onSelect={() => {
                  close()
                  saveCsv({ path: 'e2e/history', params: { repo, test: t.id } })
                }}
              >
                Save the results as CSV
              </MenuItem>
            </Menu>
            {reason ? <p className="e2e-issue-note">{reason}</p> : null}
          </div>
        )}
      </Popover>
      {asking ? (
        <QuarantineDialog target={quarantineTarget(repo, t)} onClose={() => setAsking(false)} />
      ) : null}
    </>
  )
}

const Figures = ({ data }: { data: E2EHistory }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const t = data.test
  const first = data.first_failing
  return (
    <div className="e2e-tiles">
      <StatGrid compact>
        <Stat
          id="e2e-first-failing"
          title="Failing since"
          info="The first failing commit: the oldest result of the failures the test is in now. Look at this commit or the ones just before it. A test is broken when at least the last two runs on the default branch failed after a pass."
          {...(first ? { value: relative(first.at, now) } : { words: 'Not failing' })}
          tone={first ? 'danger' : 'neutral'}
          sub={
            first ? (
              <>
                {t.broken ? 'Broken at' : 'Commit'} <span className="mono">{shortSha(first.sha)}</span> on{' '}
                {first.branch}
              </>
            ) : undefined
          }
          {...(first
            ? { drill: { to: pastRun(data.repo, first, t.id), label: 'Open the run of the first failure' } }
            : {})}
        />
        <Stat
          id="e2e-failure-rate"
          title="Failed"
          info="Runs where the test failed after every retry, over the runs it was in."
          value={share(t.failure_rate)}
          sub={`${count(t.failed)} of ${plural(t.runs, 'run')}`}
        />
        <Stat
          id="e2e-flaky-signs"
          title="Passed on retry"
          info="Runs where the test failed and then passed on a retry. A commit that separate runs both failed and passed is a second sign, counted apart."
          {...(t.flaky === null
            ? { off: sentences('Not available.', fullReport(t.framework)) }
            : { value: count(t.flaky), sub: mixedText(t.mixed_commits) })}
        />
        <Stat
          id="e2e-duration"
          title="Usual duration"
          info="Half of these runs took this long or less, with every attempt added up."
          {...(t.p50_ms === null
            ? { off: 'Not available. No result of this test has a duration.' }
            : { value: ms(t.p50_ms), sub: slowestText(t.p95_ms) })}
        />
      </StatGrid>
    </div>
  )
}

const LastFailure = ({ data }: { data: E2EHistory }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const last = data.results.find((r) => r.outcome === 'failed')
  return (
    <p className="e2e-past">
      {last ? (
        <span>
          Last failed {relative(last.at, now)} in{' '}
          <RouteLink to={pastRun(data.repo, last, data.test.id)} className="e2e-last">
            {runName(last)}
          </RouteLink>
          {last.branch ? ` on ${last.branch}` : ''}
        </span>
      ) : (
        <span>No failure in {plural(data.results.length, 'run')}</span>
      )}
    </p>
  )
}

type HistoryBodyProps = { data: E2EHistory; to: ToTest; over?: boolean }

const HistoryBody = ({ data, to, over = false }: HistoryBodyProps) => {
  const t = data.test
  const toRun = (r: StripResult): string => pastRun(data.repo, r, t.id)
  const compared = data.projects.length > 1
  return (
    <>
      <Figures data={data} />
      <PastPanels
        over={over}
        compared={compared}
        past={
          <>
            <Cell
              id="e2e-over-time"
              size="flow"
              reason="A drawing of one height."
              title="Results over time"
              meta={data.results.length > STRIP_RESULTS ? `the newest ${STRIP_RESULTS} runs` : undefined}
              info="One column for each run, the newest at the end. Its height is the duration and its colour the result. The line across is the usual time, and the flag marks the first of the present failures."
            >
              <PastStrip results={data.results} first={data.first_failing} median={t.p50_ms} to={toRun} />
            </Cell>
            {compared ? (
              <Cell
                id="e2e-projects"
                size="grow"
                body="list"
                title="Projects compared"
                info="The same test under each browser or project. A failure in one project only points at that browser."
              >
                <Projects rows={data.projects} current={t.id} to={to} />
              </Cell>
            ) : null}
          </>
        }
        list={(size) => (
          <Cell
            id="e2e-results"
            {...size}
            body="list"
            title="Results"
            meta={`${data.truncated ? 'the newest ' : ''}${plural(data.results.length, 'run')}`}
          >
            <PastResults
              results={data.results}
              first={data.first_failing}
              to={toRun}
              how={sentences('No report could tell.', fullReport(t.framework))}
            />
          </Cell>
        )}
      />
    </>
  )
}

const noHistory = (): string =>
  currentTransport().mode === 'demo'
    ? 'The sample data holds the history of some tests only. On a server of your own every test has one.'
    : 'No stored run of this repository has it. It may have been renamed, or its runs are older than the store keeps.'

type Asked = { repo: string; test: string }

const useHistory = ({ repo, test }: Asked) => {
  const { data, currentData, isError, error, refetch } = useE2eHistoryQuery({ repo, test })
  const unread = isError && isGone(error) ? 'gone' : isError ? 'failed' : 'waiting'
  return { data, currentData, unread, error, refetch } as const
}

type NoHistoryProps = Pick<ReturnType<typeof useHistory>, 'unread' | 'error' | 'refetch'> & { repo: string }

const NoHistory = ({ unread, error, refetch, repo }: NoHistoryProps) => {
  switch (unread) {
    case 'gone':
      return (
        <GuidedEmpty
          title="No history for this test"
          why={noHistory()}
          action={routeAction({ name: 'e2e', only: repo, tab: 'tests' }, 'Open the tests of this repository')}
        />
      )
    case 'failed':
      return <ErrorState error={error} onRetry={() => void refetch()} />
    default:
      return <Skeleton lines={8} />
  }
}

type PaneProps = Asked & {
  known: TestStat | undefined
  fleet: boolean
  to: ToTest
  onClose?: (() => void) | undefined
}

/** The history of a test beside the list it was opened in; `known` is its row there, which names it until the results are read. */
export const HistoryPane = ({ repo, test, known, fleet, to, onClose }: PaneProps) => {
  const { currentData: past, ...rest } = useHistory({ repo, test })
  const t = past?.test ?? known
  return (
    <div className="e2e-one" key={`${repo}/${test}`}>
      {t ? (
        <OpenHead
          icon={<OutcomeIcon outcome={t.last_outcome} />}
          name={
            <h2 className="e2e-title">
              <LongName>{titleOf(t)}</LongName>
            </h2>
          }
          marks={<StatMarks test={t} />}
          place={[fleet ? nameOf(repo) : '', stackName(t.framework), ...placeOf(t)]
            .filter(Boolean)
            .join(' · ')}
          menu={<HistoryMenu repo={repo} test={t} />}
          context={href({ name: 'e2e', repo, test })}
          closeLabel="Close the test"
          onClose={onClose}
        >
          {past ? <LastFailure data={past} /> : <p className="e2e-past" />}
        </OpenHead>
      ) : null}
      {past ? (
        <div className="e2e-one-body">
          <HistoryBody data={past} to={to} over={onClose !== undefined} />
        </div>
      ) : (
        <div className="e2e-one-body is-waiting">
          <NoHistory {...rest} repo={repo} />
        </div>
      )}
    </div>
  )
}

/** The past of one test: when it began to fail, how often and how long, and the same test under every project. */
export const TestHistory = ({ repo, test }: Asked) => {
  const { data, currentData, ...rest } = useHistory({ repo, test })
  const shown = currentData ?? (data?.repo === repo ? data : undefined)
  if (!shown)
    return (
      <Page title="Test history" width="wide">
        <div className="page-body">
          <Cell title="Results over time" size="grow" body="list">
            <NoHistory {...rest} repo={repo} />
          </Cell>
        </div>
      </Page>
    )
  const t = shown.test
  return (
    <Page title={titleOf(t)} width="wide">
      <div className="page-body fill-host">
        <OpenHead
          icon={<OutcomeIcon outcome={t.last_outcome} />}
          name={
            <span className="e2e-title" aria-hidden>
              <LongName>{titleOf(t)}</LongName>
            </span>
          }
          marks={<StatMarks test={t} />}
          place={[stackName(t.framework), ...placeOf(t)].join(' · ')}
          menu={<HistoryMenu repo={repo} test={t} />}
          context={href({ name: 'e2e', repo, test })}
        >
          <LastFailure data={shown} />
        </OpenHead>
        <HistoryBody data={shown} to={(p) => href({ name: 'e2e', repo: p.repo, test: p.id })} />
      </div>
    </Page>
  )
}
