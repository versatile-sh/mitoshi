import type { ReactNode } from 'react'
import { href, runHref, type E2ETab, type FlakyBand } from '../../app/route'
import { plural, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import {
  Badge,
  ClipLink,
  RelativeTime,
  RepoName,
  RouteLink,
  ShareBar,
  Table,
  Td,
  Th,
  type Tone,
} from '../../ui'
import { quarantineText } from '../flaky/quarantine'
import { ClipText } from '../fleet/ClipText'
import { count, isAside, missingText, ms, notableText, share, verdict, withCarried } from './derive'
import { Missing, OutcomeIcon, ResultBar, RowFlag, RowName, TestName, Took } from './parts'
import type { Framework, RunRow, SpecStat, SuiteStat, TestStat } from './types'
import { capital, fullReport, sentences, stackName } from './stacks'

const When = ({ at, now }: { at: string; now: number }) => (at ? <RelativeTime at={at} now={now} /> : <>–</>)

/** The repository of a fleet row, which opens its results. */
export const RepoCell = ({ repo }: { repo: string }) => (
  <Td label="Repository" className="e2e-opt-signs">
    <ClipLink to={href({ name: 'e2e', repo })} tip={repo} className="ln-quiet">
      <RepoName repo={repo} />
    </ClipLink>
  </Td>
)

const LostShards = ({ shards }: Pick<RunRow, 'shards'>) => {
  const text = missingText(shards)
  return text ? (
    <RowFlag icon="alert" tone="warn">
      {text}
    </RowFlag>
  ) : null
}

/** The head of `RepoCell`. */
export const RepoHead = () => <Th className="e2e-w-repo e2e-opt-signs">Repository</Th>

/** The runs with test results, newest first; a row opens the Tests tab of that run. */
export const RunRows = ({ runs, fleet }: { runs: readonly RunRow[]; fleet: boolean }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Table className="ln-table e2e-table" label="Runs with tests" sticky>
      <thead>
        <tr>
          <Th>Run</Th>
          <Th className="e2e-w-tight e2e-opt-project">Stack</Th>
          {fleet ? <RepoHead /> : null}
          <Th className="e2e-w-result e2e-opt-project">Result</Th>
          <Th num className="e2e-w-tight e2e-opt-attempts">
            Duration
          </Th>
          <Th num className="e2e-w-num">
            Started
          </Th>
        </tr>
      </thead>
      <tbody>
        {runs.map((r) => (
          <tr key={`${r.repo}/${r.run_id}/${r.run_attempt}/${r.framework}`}>
            <Td label="Run">
              <span className="dt-cell">
                <OutcomeIcon outcome={verdict(r.totals)} />
                <RowName
                  to={runHref(
                    { repo: r.repo, id: r.run_id, attempt: r.run_attempt },
                    { tab: 'tests', tests: { tool: r.framework } },
                  )}
                  trail={r.branch}
                  repo={fleet ? r.repo : undefined}
                  sub={[stackName(r.framework), withCarried(notableText(r.totals), r.carried), r.branch]
                    .filter(Boolean)
                    .join(' · ')}
                  tip={
                    <span className="ln-tip">
                      <span>
                        {r.workflow} {r.run_number ? `#${r.run_number}` : ''}
                      </span>
                      <span className="ln-tip-meta">
                        {[stackName(r.framework), r.branch, shortSha(r.sha), ...r.projects]
                          .filter(Boolean)
                          .join(' · ')}
                      </span>
                    </span>
                  }
                >
                  <span>
                    {r.workflow} {r.run_number ? `#${r.run_number}` : ''}
                  </span>
                </RowName>
                <LostShards shards={r.shards} />
              </span>
            </Td>
            <Td label="Stack" className="e2e-opt-project">
              <ClipText className="ln-quiet">{stackName(r.framework)}</ClipText>
            </Td>
            {fleet ? <RepoCell repo={r.repo} /> : null}
            <Td label="Result" className="e2e-opt-project">
              <ResultBar totals={r.totals} carried={r.carried} />
            </Td>
            <Td label="Duration" className="col-num mono e2e-opt-attempts">
              {r.duration_ms === null ? (
                <Missing how={sentences('The report has no start and end.', fullReport(r.framework))} />
              ) : (
                ms(r.duration_ms)
              )}
            </Td>
            <Td label="Started" className="col-num mono">
              <When at={r.at} now={now} />
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

const Rate = ({ value, framework }: { value: number | null; framework: Framework }) =>
  value === null ? (
    <Missing how={sentences('No run could tell.', fullReport(framework))} />
  ) : (
    <>{share(value)}</>
  )

const NewestRun = ({ suite, now }: { suite: SuiteStat; now: number }) => (
  <RouteLink
    className="e2e-last"
    to={runHref(
      { repo: suite.repo, id: suite.last_run_id, attempt: suite.last_run_attempt },
      { tab: 'tests', tests: { tool: suite.framework } },
    )}
    aria-label={`Open the newest run of ${suite.repo} with ${stackName(suite.framework)}`}
  >
    <When at={suite.last_at} now={now} />
  </RouteLink>
)

/** The suites, one row for each stack of each repository, most failing runs first; `to` opens the results of one. */
export const SuiteRows = ({
  suites,
  fleet,
  to,
}: {
  suites: readonly SuiteStat[]
  fleet: boolean
  to: (suite: SuiteStat) => string
}) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Table className="ln-table e2e-table" label="Suites, most failing runs first" sticky>
      <thead>
        <tr>
          <Th>Suite</Th>
          <Th num className="e2e-w-slim e2e-opt-project" tip="Runs of the time range that left a report.">
            Runs
          </Th>
          <Th num className="e2e-w-rate" tip="Runs where a test failed after its retries.">
            Failing
          </Th>
          <Th
            num
            className="e2e-w-tight e2e-opt-attempts"
            tip="Runs where a test passed on a retry, among those whose report can tell."
          >
            Flaky
          </Th>
          <Th num className="e2e-w-num e2e-opt-project" tip="The middle time of a run.">
            Median
          </Th>
          <Th num className="e2e-w-slim e2e-opt-signs" tip="Tests in the newest run with a whole report.">
            Tests
          </Th>
          <Th num className="e2e-w-num e2e-opt-signs" tip="Opens the newest run.">
            Last run
          </Th>
        </tr>
      </thead>
      <tbody>
        {suites.map((s) => (
          <tr key={`${s.repo}/${s.framework}`}>
            <Td label="Suite">
              <span className="dt-cell">
                <OutcomeIcon outcome={s.last_outcome} />
                <RowName
                  to={to(s)}
                  tip={`${s.repo} · ${stackName(s.framework)}`}
                  {...(fleet ? { lead: nameOf(s.repo) } : {})}
                  repo={fleet ? s.repo : undefined}
                  sub={plural(s.runs, 'run')}
                >
                  {stackName(s.framework)}
                </RowName>
              </span>
            </Td>
            <Td label="Runs" className="col-num mono e2e-opt-project">
              {s.runs}
            </Td>
            <Td label="Failing" className="col-num mono">
              <ShareBar value={s.failure_rate * 100} tone="danger" />
            </Td>
            <Td label="Flaky" className="col-num mono e2e-opt-attempts">
              <Rate value={s.flaky_rate} framework={s.framework} />
            </Td>
            <Td label="Median" className="col-num mono e2e-opt-project">
              <Took value={s.p50_ms} />
            </Td>
            <Td label="Tests" className="col-num mono e2e-opt-signs">
              {s.tests === null ? (
                <Missing how="Every run of the time range misses a part of its report." />
              ) : (
                s.tests
              )}
            </Td>
            <Td label="Last run" className="col-num mono e2e-opt-signs">
              <NewestRun suite={s} now={now} />
            </Td>
          </tr>
        ))}
      </tbody>
    </Table>
  )
}

/** Files ranked over the time range, with the word their stacks have for one; a row opens its tests in its repository. */
export const SpecStatRows = ({
  specs,
  fleet,
  unit = 'file',
}: {
  specs: readonly SpecStat[]
  fleet: boolean
  unit?: string
}) => (
  <Table className="ln-table e2e-table" label="Files, slowest first" sticky>
    <thead>
      <tr>
        <Th>{capital(unit)}</Th>
        {fleet ? <RepoHead /> : null}
        <Th num className="e2e-w-num e2e-opt-attempts" tip="The middle time of its tests over its runs.">
          Median
        </Th>
        <Th num className="e2e-w-num" tip="Nineteen of twenty runs were faster.">
          p95
        </Th>
        <Th num className="e2e-w-num e2e-opt-attempts" tip="Runs where one of its tests failed.">
          Failed
        </Th>
        <Th num className="e2e-w-num e2e-opt-project" tip="Runs where one of its tests passed on a retry.">
          Flaky
        </Th>
      </tr>
    </thead>
    <tbody>
      {specs.map((s) => (
        <tr key={`${s.repo}/${s.framework}/${s.path}`}>
          <Td label={capital(unit)}>
            <span className="dt-cell">
              <OutcomeIcon outcome={s.last_outcome} />
              <RowName
                to={href({ name: 'e2e', repo: s.repo, tab: 'tests', spec: s.path })}
                repo={fleet ? s.repo : undefined}
                sub={`${plural(s.tests, 'test')}, ${share(s.failure_rate)} of runs failed`}
                tip={
                  <span className="ln-tip">
                    <span>{s.path}</span>
                    <span className="ln-tip-meta">
                      {[plural(s.tests, 'test'), plural(s.runs, 'run'), ...s.projects].join(' · ')}
                    </span>
                  </span>
                }
              >
                {s.path}
              </RowName>
            </span>
          </Td>
          {fleet ? <RepoCell repo={s.repo} /> : null}
          <Td label="Median" className="col-num mono e2e-opt-attempts">
            <Took value={s.p50_ms} />
          </Td>
          <Td label="p95" className="col-num mono">
            <Took value={s.p95_ms} />
          </Td>
          <Td label="Failed" className="col-num mono e2e-opt-attempts">
            {share(s.failure_rate)}
          </Td>
          <Td label="Flaky" className="col-num mono e2e-opt-project">
            <Rate value={s.flaky_rate} framework={s.framework} />
          </Td>
        </tr>
      ))}
    </tbody>
  </Table>
)

type Column = { head: string; tip: string; opt?: string; size?: string; cell: (t: TestStat) => ReactNode }

const median: Column = {
  head: 'Median',
  tip: 'The middle time of the test over its runs.',
  cell: (t) => <Took value={t.p50_ms} />,
}
const p95: Column = {
  head: 'p95',
  tip: 'Nineteen of twenty runs were faster.',
  cell: (t) => <Took value={t.p95_ms} />,
}
const failure: Column = {
  head: 'Failed',
  tip: 'Runs where the test failed after its retries, over the runs it was in.',
  size: 'e2e-w-rate',
  cell: (t) => <ShareBar value={t.failure_rate * 100} tone="danger" />,
}
const failed: Column = {
  head: 'Failed',
  tip: 'Runs where the test failed after its retries, over the runs it was in.',
  cell: (t) => share(t.failure_rate),
}
const retried: Column = {
  head: 'On retry',
  tip: 'Runs where the test failed and then passed on a retry.',
  size: 'e2e-w-tight',
  cell: (t) =>
    t.flaky === null ? (
      <Missing how={sentences('No run could tell.', fullReport(t.framework))} />
    ) : (
      count(t.flaky)
    ),
}
const bandTone: Record<FlakyBand, Tone> = { often: 'danger', sometimes: 'warn', rarely: 'neutral' }

const band: Column = {
  head: 'How often',
  tip: 'Runs and commits with a sign, over the runs it ran in: Often from 20%, Sometimes from 5%, else Rarely.',
  size: 'e2e-w-count',
  opt: 'e2e-opt-project',
  cell: (t) => (t.severity === null ? '–' : <Badge tone={bandTone[t.severity]}>{capital(t.severity)}</Badge>),
}
const mixed: Column = {
  head: 'Mixed',
  tip: 'Commits where separate runs both failed and passed the test.',
  size: 'e2e-w-slim',
  cell: (t) => String(t.mixed_commits),
}

const columns: Record<Extract<E2ETab, 'tests' | 'flaky' | 'slowest'>, Column[]> = {
  tests: [failure, { ...median, opt: 'e2e-opt-attempts' }],
  flaky: [band, retried, mixed],
  slowest: [{ ...median, opt: 'e2e-opt-attempts' }, p95, { ...failed, opt: 'e2e-opt-first' }],
}

type Place = { head: string; size: string; of: (t: TestStat) => string }

const placeOf = (tests: readonly TestStat[]): Place | null => {
  if (new Set(tests.map((t) => t.framework)).size > 1)
    return {
      head: 'Stack',
      size: 'e2e-w-stack',
      of: (t) => [stackName(t.framework), t.project].filter(Boolean).join(' · '),
    }
  return tests.some((t) => t.project)
    ? { head: 'Project', size: 'e2e-w-project', of: (t) => t.project || '–' }
    : null
}

/** Tests ranked over the time range, with the figures of the question asked; a row opens the history of the test. */
export const TestStatRows = ({
  tests,
  tab,
  fleet,
}: {
  tests: readonly TestStat[]
  tab: 'tests' | 'flaky' | 'slowest'
  fleet: boolean
}) => {
  const place = placeOf(tests)
  return (
    <Table className="ln-table e2e-table" label="Tests over the time range" sticky>
      <thead>
        <tr>
          <Th>Test</Th>
          {fleet ? <RepoHead /> : null}
          {place ? <Th className={`${place.size} e2e-opt-project`}>{place.head}</Th> : null}
          {columns[tab].map((c) => (
            <Th
              key={c.head}
              num
              tip={c.tip}
              className={[c.size ?? 'e2e-w-num', c.opt ?? ''].filter(Boolean).join(' ')}
            >
              {c.head}
            </Th>
          ))}
        </tr>
      </thead>
      <tbody>
        {tests.map((t) => (
          <tr key={`${t.repo}/${t.framework}/${t.id}`}>
            <Td label="Test">
              <span className="dt-cell">
                <OutcomeIcon outcome={t.last_outcome} />
                <TestName
                  test={t}
                  to={href({ name: 'e2e', repo: t.repo, test: t.id })}
                  repo={fleet ? t.repo : undefined}
                  meta={[t.spec, stackName(t.framework), t.project, plural(t.runs, 'run')]
                    .filter(Boolean)
                    .join(' · ')}
                  place={t.project || stackName(t.framework)}
                />
                {t.broken ? (
                  <RowFlag icon="x-circle" tone="danger" word="Broken">
                    At least the last two runs on the default branch failed after a pass.
                  </RowFlag>
                ) : null}
                {t.quarantine ? (
                  <RowFlag
                    icon="shield"
                    tone={isAside(t) ? 'neutral' : 'warn'}
                    word={isAside(t) ? 'Quarantined' : 'Quarantine ended'}
                  >
                    {quarantineText(t.quarantine)}
                  </RowFlag>
                ) : null}
              </span>
            </Td>
            {fleet ? <RepoCell repo={t.repo} /> : null}
            {place ? (
              <Td label={place.head} className="e2e-opt-project">
                <ClipText className="ln-quiet">{place.of(t)}</ClipText>
              </Td>
            ) : null}
            {columns[tab].map((c) => (
              <Td key={c.head} label={c.head} className={`col-num mono ${c.opt ?? ''}`.trim()}>
                {c.cell(t)}
              </Td>
            ))}
          </tr>
        ))}
      </tbody>
    </Table>
  )
}
