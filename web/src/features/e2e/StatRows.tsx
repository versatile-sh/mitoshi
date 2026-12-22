import type { ReactNode } from 'react'
import { href, runHref, type E2ETab } from '../../app/route'
import { plural, shortSha } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { ClipLink, RepoName, RelativeTime, ShareBar, Table, Td, Th } from '../../ui'
import { ClipText } from '../fleet/ClipText'
import { count, missingText, ms, notableText, share, verdict, withCarried } from './derive'
import { Missing, OutcomeIcon, ResultBar, RowFlag, RowName, TestName, Took } from './parts'
import type { Framework, RunRow, SpecStat, TestStat } from './types'
import { fullReport, sentences, stackName } from './stacks'

const When = ({ at, now }: { at: string; now: number }) => (at ? <RelativeTime at={at} now={now} /> : <>–</>)

/** The repository of a fleet row, which opens its browser tests. */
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

/** The browser test runs, newest first; a row opens the Tests tab of that run. */
export const RunRows = ({ runs, fleet }: { runs: readonly RunRow[]; fleet: boolean }) => {
  const now = useNow(RELATIVE_TICK_MS)
  return (
    <Table className="ln-table e2e-table" label="Runs with browser tests" sticky>
      <thead>
        <tr>
          <Th>Run</Th>
          <Th className="e2e-w-tight e2e-opt-project">Tool</Th>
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
            <Td label="Tool" className="e2e-opt-project">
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

/** Spec files ranked over the time range; a row opens the tests of that spec in its repository. */
export const SpecStatRows = ({ specs, fleet }: { specs: readonly SpecStat[]; fleet: boolean }) => (
  <Table className="ln-table e2e-table" label="Spec files, slowest first" sticky>
    <thead>
      <tr>
        <Th>Spec</Th>
        {fleet ? <RepoHead /> : null}
        <Th num className="e2e-w-num" tip="The middle time of the file over its runs.">
          Median
        </Th>
        <Th num className="e2e-w-num e2e-opt-attempts" tip="Nineteen of twenty runs were faster.">
          p95
        </Th>
        <Th num className="e2e-w-num e2e-opt-attempts" tip="Runs where a test of the file failed.">
          Failed
        </Th>
        <Th num className="e2e-w-num e2e-opt-project" tip="Runs where a test of the file passed on a retry.">
          Flaky
        </Th>
      </tr>
    </thead>
    <tbody>
      {specs.map((s) => (
        <tr key={`${s.repo}/${s.framework}/${s.path}`}>
          <Td label="Spec">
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
          <Td label="Median" className="col-num mono">
            <Took value={s.p50_ms} />
          </Td>
          <Td label="p95" className="col-num mono e2e-opt-attempts">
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
  opt: 'e2e-opt-attempts',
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
  cell: (t) =>
    t.flaky === null ? (
      <Missing how={sentences('No run could tell.', fullReport(t.framework))} />
    ) : (
      count(t.flaky)
    ),
}
const mixed: Column = {
  head: 'Mixed',
  tip: 'Commits where separate runs both failed and passed the test.',
  size: 'e2e-w-count',
  cell: (t) => String(t.mixed_commits),
}

const columns: Record<Extract<E2ETab, 'tests' | 'flaky' | 'slowest'>, Column[]> = {
  tests: [failure, { ...median, opt: 'e2e-opt-attempts' }],
  flaky: [retried, mixed, { ...failed, opt: 'e2e-opt-attempts' }],
  slowest: [median, p95, { ...failed, opt: 'e2e-opt-project' }],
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
}) => (
  <Table className="ln-table e2e-table" label="Tests over the time range" sticky>
    <thead>
      <tr>
        <Th>Test</Th>
        {fleet ? <RepoHead /> : null}
        <Th className="e2e-w-project e2e-opt-project">Project</Th>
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
                meta={[t.spec, t.project, plural(t.runs, 'run')].filter(Boolean).join(' · ')}
              />
              {t.broken ? (
                <RowFlag icon="x-circle" tone="danger" word="Broken">
                  At least the last two runs on the default branch failed after a pass.
                </RowFlag>
              ) : null}
              {t.quarantined ? (
                <RowFlag icon="shield" tone="neutral" word="Quarantined">
                  An admin set this test aside, so its failures are reported apart.
                </RowFlag>
              ) : null}
            </span>
          </Td>
          {fleet ? <RepoCell repo={t.repo} /> : null}
          <Td label="Project" className="e2e-opt-project">
            <ClipText className="ln-quiet">{t.project || '–'}</ClipText>
          </Td>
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
