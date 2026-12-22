import { href, runHref } from '../../app/route'
import { plural, relative, shortSha } from '../../lib/format'
import { useRoomForLists } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { isNotFound } from '../../lib/problem'
import { runIdLabel } from '../../lib/runName'
import {
  Cell,
  ClipLink,
  ErrorState,
  Icon,
  LinkButton,
  Page,
  RelativeTime,
  RouteLink,
  Skeleton,
  Stat,
  StatGrid,
  Table,
  Td,
  Th,
  Tooltip,
} from '../../ui'
import '../bounded.css'
import { ClipText } from '../fleet/ClipText'
import { GuidedEmpty, routeAction } from '../onboarding/empty'
import { CsvButton } from './csv'
import { quarantineTarget } from '../flaky/quarantine'
import { QuarantineButton } from '../flaky/Quarantining'
import { ms, outcomeLabel, placeOf, share, titleOf } from './derive'
import { useE2eHistoryQuery } from './e2eApi'
import './e2e.css'
import { Missing, OutcomeIcon, outcomeIcon, RowFlag, RowName, Took } from './parts'
import { fullReport, sentences } from './stacks'
import type { E2EHistory, PastResult, TestStat } from './types'

const SHOWN = 60

const runOf = (repo: string, r: PastResult, test: string): string =>
  runHref({ repo, id: r.run_id, attempt: r.run_attempt }, { tab: 'tests', tests: { test } })

/** The workflow and number of a run, or its id when it has no number. */
export const runName = (r: Pick<PastResult, 'workflow' | 'run_number' | 'run_id'>): string =>
  [r.workflow, r.run_number ? `#${r.run_number}` : runIdLabel(r.run_id)].filter(Boolean).join(' ')

const same = (a: PastResult, b: PastResult | null): boolean =>
  b !== null && a.run_id === b.run_id && a.run_attempt === b.run_attempt

type PastProps = {
  repo: string
  test: string
  results: readonly PastResult[]
  first: PastResult | null
}

/** The past results of a test as columns on a time axis: height for the duration, icon and colour for the result, a flag on the `first` of the present failures. */
export const PastStrip = ({ repo, test, results, first, median }: PastProps & { median: number | null }) => {
  const shown = results.slice(0, SHOWN)
  const times = shown.flatMap((r) => r.duration_ms ?? [])
  const top = Math.max(1, ...times)
  return (
    <figure className="e2e-strip">
      <figcaption className="e2e-strip-key">
        <span className="muted">
          {shown.length < results.length
            ? `The newest ${shown.length} results`
            : plural(shown.length, 'result')}
          , the newest on the right. {times.length ? 'The height is the duration.' : 'None has a duration.'}
        </span>
        {times.length ? <span className="mono muted">Highest {ms(top)}</span> : null}
      </figcaption>
      <div className="e2e-strip-scroll" aria-hidden>
        <div
          className="e2e-strip-bars"
          {...(median === null
            ? {}
            : { style: { ['--median' as string]: `${Math.min(100, (100 * median) / top)}%` } })}
        >
          {shown.map((r) => (
            <Tooltip
              key={`${r.run_id}/${r.run_attempt}`}
              title={`${outcomeLabel[r.outcome]}${same(r, first) ? ', first of the present failures' : ''}`}
              description={[
                runName(r),
                `${r.branch} ${shortSha(r.sha)}`.trim(),
                r.duration_ms === null ? 'no duration' : ms(r.duration_ms),
              ].join(' · ')}
            >
              {(bind) => (
                <RouteLink
                  to={runOf(repo, r, test)}
                  tabIndex={-1}
                  className={`e2e-result-bar is-${r.outcome}`}
                  onPointerEnter={bind.onPointerEnter}
                  onPointerLeave={bind.onPointerLeave}
                >
                  <span className="e2e-result-flag">
                    {same(r, first) ? <Icon name="flag" size={12} /> : null}
                  </span>
                  <span className="e2e-result-plot">
                    <span style={{ blockSize: `${Math.max(4, (100 * (r.duration_ms ?? 0)) / top)}%` }} />
                  </span>
                  <Icon name={outcomeIcon[r.outcome]} size={12} />
                </RouteLink>
              )}
            </Tooltip>
          ))}
        </div>
      </div>
      <span className="visually-hidden">
        Of the shown results, {shown.filter((r) => r.outcome === 'failed').length} failed. The table below
        lists each one.
      </span>
    </figure>
  )
}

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

/** The past results of a test, newest first; a row opens the test in that run and `how` says why a count of attempts is absent. */
export const PastResults = ({ repo, test, results, first, how }: PastProps & { how: string }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Table className="ln-table e2e-table" label="Every result of this test" sticky>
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
                  to={runOf(repo, r, test)}
                  tip={`${runName(r)}, ${outcomeLabel[r.outcome].toLowerCase()}${r.branch ? ` on ${r.branch}` : ''}`}
                  trail={r.branch}
                  sub={[r.branch, shortSha(r.sha)].filter(Boolean).join(' · ')}
                >
                  <span>{runName(r)}</span>
                </RowName>
                {same(r, first) ? (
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
              {r.retries === null ? <Missing how={how} /> : r.retries + 1}
            </Td>
            <Td label="Duration" className="col-num mono">
              <Took value={r.duration_ms} />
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
            ? { drill: { to: runOf(data.repo, first, t.id), label: 'Open the run of the first failure' } }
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
            : { value: String(t.flaky), sub: `${plural(t.mixed_commits, 'commit')} with mixed results` })}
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
  const room = useRoomForLists()
  const back = (
    <LinkButton href={href({ name: 'e2e', repo, tab: 'tests' })} icon="arrow-left">
      Tests of this repository
    </LinkButton>
  )
  if (!shown)
    return (
      <Page title="Test history" subtitle={repo} width="wide" actions={back}>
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
  return (
    <Page
      title={titleOf(t)}
      subtitle={[...placeOf(t), repo].join(' · ')}
      width="wide"
      actions={
        <>
          {back}
          <QuarantineButton target={quarantineTarget(repo, t)} held={t.quarantine} />
        </>
      }
    >
      <div className="page-body fill-host">
        <Figures data={shown} />
        <Cell
          id="e2e-over-time"
          size="s"
          title="Results over time"
          info="One column a run: its height is the duration, its icon and colour the result. The dashed line is the median and the flag marks the first of the present failures."
        >
          <PastStrip {...past} median={t.p50_ms} />
        </Cell>
        <div className={`panel-frame${room ? '' : ' is-whole'} e2e-history-lists`}>
          <Cell
            id="e2e-results"
            size={room ? 'fill' : 'grow'}
            body="list"
            scroll
            title="Results"
            meta={
              shown.truncated ? `the newest ${shown.results.length}` : plural(shown.results.length, 'result')
            }
            actions={<CsvButton path="e2e/history" params={{ repo, test }} name="the results of this test" />}
          >
            <PastResults {...past} how={sentences('No report could tell.', fullReport(t.framework))} />
          </Cell>
          <Cell
            id="e2e-projects"
            size={room ? 'fill' : 'grow'}
            body="list"
            scroll
            title="Projects compared"
            meta={plural(shown.projects.length, 'project')}
            info="The same test under each browser or project. A failure in one project only points at that browser."
          >
            <Projects rows={shown.projects} current={t.id} />
          </Cell>
        </div>
      </div>
    </Page>
  )
}
