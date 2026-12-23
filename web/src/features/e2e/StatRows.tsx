import type { ReactNode } from 'react'
import { href, runHref, type E2ETab, type FlakyBand } from '../../app/route'
import { count, plural, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import {
  Badge,
  ClipLink,
  Icon,
  RelativeTime,
  RepoName,
  RouteLink,
  ShareBar,
  Table,
  Td,
  Th,
  type Tone,
} from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { missingText, ms, notableText, pathInRepo, share, verdict, withCarried } from './derive'
import { listedKey } from './openIn'
import {
  Marked,
  Missing,
  OutcomeIcon,
  ResultBar,
  RowFlag,
  RowGo,
  RowName,
  StatMarks,
  TestName,
  Took,
} from './parts'
import type { Framework, RunRow, SpecStat, SuiteStat, TestStat } from './types'
import { capital, fullReport, sentences, stackName } from './stacks'

const When = ({ at, now }: { at: string; now: number }) => (at ? <RelativeTime at={at} now={now} /> : <>–</>)

/** What the head of the first column says of a list: how many rows it has, `more` that is so about them, and what they are and in which order. */
export type HeadNote = {
  count?: string | undefined
  more?: readonly string[] | undefined
  about?: string | undefined
}

/** The head of the first column, with how many rows the list has; a mark says that the note of the head has more to say about them. */
export const NameHead = ({ note, children }: { note?: HeadNote | undefined; children: string }) => {
  const more = note?.more?.join(', ') ?? ''
  return (
    <Th tip={more ? sentences(note?.about ?? '', `${capital(more)}.`) : note?.about}>
      {children}
      {note?.count ? <span className="e2e-head-count">{note.count}</span> : null}
      {more ? <Icon name="info" size={12} /> : null}
    </Th>
  )
}

/** The mark of the column that orders a ranking, the largest first or, with `up`, the smallest. */
export const Ranked = ({ up = false, children }: { up?: boolean; children: string }) => (
  <>
    {children}
    <Icon name={up ? 'arrow-up' : 'arrow-down'} size={12} />
  </>
)

/** The repository of a fleet row, which leads to its results or to the place given. */
export const RepoCell = ({ repo, to = href({ name: 'e2e', only: repo }) }: { repo: string; to?: string }) => (
  <Td label="Repository" className="e2e-opt-signs">
    <ClipLink to={to} tip={repo} className="ln-quiet">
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
export const RunRows = ({
  runs,
  fleet,
  note,
}: {
  runs: readonly RunRow[]
  fleet: boolean
  note?: HeadNote
}) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Table className="ln-table e2e-table" label="Runs with tests" sticky>
      <thead>
        <tr>
          <NameHead note={note}>Run</NameHead>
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

const Failed = ({ failed, runs }: { failed: number; runs: number }) => {
  if (runs === 0) return '–'
  const text = `${count(failed)} of ${count(runs)}`
  return failed > 0 ? (
    <span className="e2e-share">
      <ShareBar value={(100 * failed) / runs} tone="danger" text={text} />
    </span>
  ) : (
    <span className="muted">{text}</span>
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
  note,
}: {
  suites: readonly SuiteStat[]
  fleet: boolean
  to: (suite: SuiteStat) => string
  note?: HeadNote
}) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Table className="ln-table e2e-table" label="Suites, most failing runs first" sticky>
      <thead>
        <tr>
          <NameHead note={note}>Suite</NameHead>
          <Th num className="e2e-w-num e2e-opt-signs" tip="Opens the newest run.">
            Last run
          </Th>
          <Th num className="e2e-w-slim e2e-opt-signs" tip="Tests in the newest run with a whole report.">
            Tests
          </Th>
          <Th num className="e2e-w-num e2e-opt-project" tip="Half of its runs took this long or less.">
            Usual time
          </Th>
          <Th
            num
            className="e2e-w-tight e2e-opt-attempts"
            tip="Runs where a test passed on a retry, among those whose report can tell."
          >
            Flaky
          </Th>
          <Th
            num
            className="e2e-w-failed"
            tip="Runs where a test failed after its retries, of the runs of the time range that left a report."
          >
            <Ranked>Failing</Ranked>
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
                  sub={s.tests === null ? '' : plural(s.tests, 'test')}
                >
                  {stackName(s.framework)}
                </RowName>
              </span>
            </Td>
            <Td label="Last run" className="col-num mono e2e-opt-signs">
              <NewestRun suite={s} now={now} />
            </Td>
            <Td label="Tests" className="col-num mono e2e-opt-signs">
              {s.tests === null ? (
                <Missing how="Every run of the time range misses a part of its report." />
              ) : (
                count(s.tests)
              )}
            </Td>
            <Td label="Usual time" className="col-num mono e2e-opt-project">
              <Took value={s.p50_ms} />
            </Td>
            <Td label="Flaky" className="col-num mono e2e-opt-attempts">
              <Rate value={s.flaky_rate} framework={s.framework} />
            </Td>
            <Td label="Failing" className="col-num mono">
              <Failed failed={s.failed} runs={s.runs} />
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
  note,
}: {
  specs: readonly SpecStat[]
  fleet: boolean
  unit?: string
  note?: HeadNote
}) => (
  <Table className="ln-table e2e-table" label="Files, slowest first" sticky>
    <thead>
      <tr>
        <NameHead note={note}>{capital(unit)}</NameHead>
        {fleet ? <RepoHead /> : null}
        <Th num className="e2e-w-num e2e-opt-project" tip="Runs where one of its tests passed on a retry.">
          Flaky
        </Th>
        <Th num className="e2e-w-num e2e-opt-attempts" tip="Runs where one of its tests failed.">
          Failed
        </Th>
        <Th
          num
          className="e2e-w-num e2e-opt-attempts"
          tip="Its tests together took this long or less in half of its runs."
        >
          Usual time
        </Th>
        <Th
          num
          className="e2e-w-num"
          tip="Its tests together took this long or longer in the slowest 5% of its runs."
        >
          <Ranked>Slowest 5%</Ranked>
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
                to={href({ name: 'e2e', only: s.repo, tab: 'tests', spec: s.path })}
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
                {pathInRepo(s.path)}
              </RowName>
            </span>
          </Td>
          {fleet ? <RepoCell repo={s.repo} /> : null}
          <Td label="Flaky" className="col-num mono e2e-opt-project">
            <Rate value={s.flaky_rate} framework={s.framework} />
          </Td>
          <Td label="Failed" className="col-num mono e2e-opt-attempts">
            {share(s.failure_rate)}
          </Td>
          <Td label="Usual time" className="col-num mono e2e-opt-attempts">
            <Took value={s.p50_ms} />
          </Td>
          <Td label="Slowest 5%" className="col-num mono">
            <Took value={s.p95_ms} />
          </Td>
        </tr>
      ))}
    </tbody>
  </Table>
)

type Column = { head: string; tip: string; opt?: string; size?: string; cell: (t: TestStat) => ReactNode }

const usual: Column = {
  head: 'Usual time',
  tip: 'Half of its runs took this long or less.',
  cell: (t) => <Took value={t.p50_ms} />,
}
const slowest: Column = {
  head: 'Slowest 5%',
  tip: 'The slowest 5% of its runs took this long or longer.',
  cell: (t) => <Took value={t.p95_ms} />,
}
const ranIn = (t: TestStat): number => t.runs - t.skipped

const failed: Column = {
  head: 'Failed',
  tip: 'Runs where the test failed after its retries, of the runs it was in.',
  cell: (t) => `${count(t.failed)} of ${count(ranIn(t))}`,
}
const failure: Column = {
  ...failed,
  size: 'e2e-w-failed',
  cell: (t) => <Failed failed={t.failed} runs={ranIn(t)} />,
}

const bandTone: Record<FlakyBand, Tone> = { often: 'warn', sometimes: 'neutral', rarely: 'neutral' }

const signsText = (t: TestStat): string =>
  [
    t.flaky ? `${plural(t.flaky, 'run')} where it passed on a retry` : '',
    t.mixed_commits > 0 ? `${plural(t.mixed_commits, 'commit')} that both failed and passed it` : '',
  ]
    .filter(Boolean)
    .join(', ')

const signs: Column = {
  head: 'Flaky',
  tip: 'How many times the test was flaky, of the runs it was in: a run where it passed on a retry, or a commit that both failed and passed it. Amber from 20%, which is often.',
  size: 'e2e-w-signs',
  cell: (t) =>
    t.severity === null ? (
      '–'
    ) : (
      <Badge tone={bandTone[t.severity]} title={`${capital(t.severity)}: ${signsText(t)}`}>
        {`${count((t.flaky ?? 0) + t.mixed_commits)} of ${count(ranIn(t))}`}
      </Badge>
    ),
}

type Ranking = Extract<E2ETab, 'tests' | 'failing' | 'flaky' | 'slowest'>

const byFailure: Column[] = [{ ...usual, opt: 'e2e-opt-project' }, failure]

const columns: Record<Ranking, Column[]> = {
  tests: byFailure,
  failing: byFailure,
  flaky: [{ ...failed, opt: 'e2e-opt-project' }, signs],
  slowest: [{ ...failed, opt: 'e2e-opt-first' }, { ...usual, opt: 'e2e-opt-project' }, slowest],
}

const ranking: Readonly<Record<Ranking, Column>> = {
  tests: failure,
  failing: failure,
  flaky: signs,
  slowest,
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

type TestStatRowsProps = {
  tests: readonly TestStat[]
  tab: Ranking
  fleet: boolean
  to: (test: TestStat) => string
  open?: string | undefined
  note?: HeadNote
}

/** Tests ranked over the time range, with the figures of the question asked; a row opens the history of the test, and `open` is the one on screen. */
export const TestStatRows = ({ tests, tab, fleet, to, open, note }: TestStatRowsProps) => {
  const place = placeOf(tests)
  return (
    <Table className="ln-table e2e-table is-opening" label="Tests over the time range" sticky>
      <thead>
        <tr>
          <NameHead note={note}>Test</NameHead>
          {fleet ? <RepoHead /> : null}
          {place ? <Th className={`${place.size} e2e-opt-project`}>{place.head}</Th> : null}
          {columns[tab].map((c) => (
            <Th
              key={c.head}
              num
              tip={c.tip}
              className={[c.size ?? 'e2e-w-num', c.opt ?? ''].filter(Boolean).join(' ')}
            >
              {c === ranking[tab] ? <Ranked>{c.head}</Ranked> : c.head}
            </Th>
          ))}
        </tr>
      </thead>
      <tbody>
        {tests.map((t) => (
          <tr
            key={`${t.repo}/${t.framework}/${t.id}`}
            className={listedKey(t) === open ? 'is-open' : undefined}
          >
            <Td label="Test">
              <span className="dt-cell">
                <OutcomeIcon outcome={t.last_outcome} />
                <Marked marks={<StatMarks test={t} />}>
                  <TestName
                    test={t}
                    to={to(t)}
                    repo={fleet ? t.repo : undefined}
                    meta={[t.spec, stackName(t.framework), t.project, plural(t.runs, 'run')]
                      .filter(Boolean)
                      .join(' · ')}
                    place={t.project || stackName(t.framework)}
                  />
                </Marked>
              </span>
              <RowGo />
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
