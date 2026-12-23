import { useState } from 'react'
import { href } from '../../app/route'
import { plural, relative, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { isNotFound } from '../../lib/problem'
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
import { ms, outcomeLabel, placeOf, share, titleOf } from './derive'
import { useE2eHistoryQuery } from './e2eApi'
import './e2e.css'
import './history.css'
import { OpenHead } from './OpenHead'
import { Missing, OutcomeIcon, RowFlag, RowName, StatMarks, Took } from './parts'
import { pastRun, PastStrip, runName, sameResult, STRIP_RESULTS, type PastProps } from './PastStrip'
import { fullReport, sentences } from './stacks'
import type { E2EHistory, PastResult, TestStat } from './types'

export { PastStrip }

const Projects = ({ rows, current }: { rows: readonly TestStat[]; current: string }) => (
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
        <Th num className="e2e-w-slim">
          Median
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
                  to={href({ name: 'e2e', repo: p.repo, test: p.id })}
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
          <Td label="Median" className="col-num mono">
            <Took value={p.p50_ms} />
          </Td>
        </tr>
      ))}
    </tbody>
  </Table>
)

const neverRan = (r: PastResult): boolean => r.outcome === 'skipped' || r.outcome === 'not_run'

/** The past results of a test, newest first; a row opens the test in that run and `how` says why a count of attempts is absent. */
export const PastResults = ({ repo, test, results, first, how }: PastProps & { how: string }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Table className="ln-table e2e-table e2e-past-list" label="Every result of this test" sticky>
      <thead>
        <tr>
          <Th>Run</Th>
          <Th className="e2e-w-commit e2e-opt-project">Commit</Th>
          <Th num className="e2e-w-tight e2e-opt-attempts">
            Attempts
          </Th>
          <Th num className="e2e-w-tight">
            Duration
          </Th>
          <Th num className="e2e-w-slim">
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
                  to={pastRun(repo, r, test)}
                  tip={`${runName(r)}, ${outcomeLabel[r.outcome].toLowerCase()}${r.branch ? ` on ${r.branch}` : ''}`}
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
            <Td label="Attempts" className="col-num mono e2e-opt-attempts">
              {neverRan(r) ? '–' : r.retries === null ? <Missing how={how} /> : r.retries + 1}
            </Td>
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
          value={first ? relative(first.at, now) : 'Not failing'}
          tone={first ? 'danger' : 'neutral'}
          sub={
            first ? (
              <>
                {t.broken ? 'Broken at' : 'Commit'} <span className="mono">{shortSha(first.sha)}</span> on{' '}
                {first.branch}
              </>
            ) : (
              'the newest result did not fail'
            )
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
          sub={`${t.failed} of ${plural(t.runs, 'run')}`}
        />
        <Stat
          id="e2e-flaky-signs"
          title="Passed on retry"
          info="Runs where the test failed and then passed on a retry. A commit that separate runs both failed and passed is a second sign, counted apart."
          {...(t.flaky === null
            ? { off: sentences('Not available.', fullReport(t.framework)) }
            : { value: String(t.flaky), sub: mixedText(t.mixed_commits) })}
        />
        <Stat
          id="e2e-duration"
          title="Median duration"
          info="The middle time of the test over these runs, with every attempt added up."
          {...(t.p50_ms === null
            ? { off: 'Not available. No result of this test has a duration.' }
            : { value: ms(t.p50_ms), sub: `${ms(t.p95_ms)} at the 95th percentile` })}
        />
      </StatGrid>
    </div>
  )
}

/** The past of one test: when it began to fail, how often and how long, and the same test under every project. */
export const TestHistory = ({ repo, test }: { repo: string; test: string }) => {
  const { data, currentData, isError, error, refetch } = useE2eHistoryQuery({ repo, test })
  const shown = currentData ?? (data?.repo === repo ? data : undefined)
  if (!shown)
    return (
      <Page title="Test history" width="wide">
        <div className="page-body">
          <Cell title="Results over time" size="grow" body="list">
            {isError && isNotFound(error) ? (
              <GuidedEmpty
                title="No history for this test"
                why="No stored run of this repository has it. It may have been renamed, or its runs are older than the store keeps."
                action={routeAction({ name: 'e2e', repo, tab: 'tests' }, 'Open the tests of this repository')}
              />
            ) : isError ? (
              <ErrorState error={error} onRetry={() => void refetch()} />
            ) : (
              <Skeleton lines={8} />
            )}
          </Cell>
        </div>
      </Page>
    )
  const t = shown.test
  const past = { repo, test: t.id, results: shown.results, first: shown.first_failing }
  const compared = shown.projects.length > 1
  return (
    <Page title={titleOf(t)} width="wide">
      <div className="page-body fill-host">
        <OpenHead
          icon={<OutcomeIcon outcome={t.last_outcome} />}
          name={
            <span className="e2e-title" aria-hidden>
              {titleOf(t)}
            </span>
          }
          marks={<StatMarks test={t} />}
          place={placeOf(t).join(' · ')}
          menu={<HistoryMenu repo={repo} test={t} />}
        />
        <Figures data={shown} />
        <div className={compared ? 'panel-frame e2e-history is-compared' : 'panel-frame e2e-history'}>
          <div>
            <Cell
              id="e2e-over-time"
              size="flow"
              reason="A drawing of one height."
              title="Results over time"
              meta={shown.results.length > STRIP_RESULTS ? `the newest ${STRIP_RESULTS} runs` : undefined}
              info="One column for each run, the newest at the end. Its height is the duration and its colour the result. The line across is the median, and the flag marks the first of the present failures."
            >
              <PastStrip {...past} median={t.p50_ms} />
            </Cell>
            {compared ? (
              <Cell
                id="e2e-projects"
                size="fill"
                body="list"
                scroll
                title="Projects compared"
                info="The same test under each browser or project. A failure in one project only points at that browser."
              >
                <Projects rows={shown.projects} current={t.id} />
              </Cell>
            ) : null}
          </div>
          <Cell
            id="e2e-results"
            size="fill"
            body="list"
            scroll
            title="Results"
            meta={`${shown.truncated ? 'the newest ' : ''}${plural(shown.results.length, 'run')}`}
          >
            <PastResults {...past} how={sentences('No report could tell.', fullReport(t.framework))} />
          </Cell>
        </div>
      </div>
    </Page>
  )
}
