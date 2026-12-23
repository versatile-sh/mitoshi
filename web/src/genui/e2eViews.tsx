import { runHref } from '../app/route'
import { plural, relative, shortSha } from '../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../lib/now'
import { Empty, Icon, Note, RouteLink, Table, Th } from '../ui'
import {
  attemptLabel,
  attemptOutcome,
  carriedText,
  count,
  missingText,
  ms,
  outcomeTone,
  share,
} from '../features/e2e/derive'
import '../features/e2e/e2e.css'
import { OutcomeIcon, outcomeIcon, TermText, TestMarks, Took } from '../features/e2e/parts'
import { readCarried, readPast, readRunRow, readTestRow } from '../features/e2e/read'
import { RunRows } from '../features/e2e/StatRows'
import { pastRun, PastStrip, type StripResult } from '../features/e2e/PastStrip'
import { PastResults } from '../features/e2e/TestHistory'
import { TestRows } from '../features/e2e/TestRows'
import type { E2ETest, Framework } from '../features/e2e/types'
import { E2ELiveView } from './E2ELiveView'
import { Fact } from './Fact'
import type {
  E2EAttemptLine,
  E2EHistoryResult,
  E2ERunResult,
  E2ERunsResult,
  E2EStatLine,
  E2ETestLine,
  E2ETestResult,
} from './guards'
import { stackName } from '../features/e2e/stacks'
import './genui.css'

const testOf = (line: E2ETestLine, framework: Framework): E2ETest =>
  readTestRow({ ...line, title_path: line.title.split(' › ') }, framework)

/** Says how many rows a tool left out, when it did. */
export const Showing = ({ shown, of, noun }: { shown: number; of: number; noun: string }) =>
  of > shown ? (
    <p className="muted genui-caption">
      Showing {shown} of {plural(of, noun)}.
    </p>
  ) : null

export const E2ERunsView = ({ data }: { data: E2ERunsResult }) =>
  data.runs.length === 0 ? (
    <Empty title="No run with test results" />
  ) : (
    <div className="genui-stack genui-e2e">
      <dl className="genui-facts">
        <Fact label="Clean runs" value={share(data.pass_rate)} />
        <Fact label="Flaky runs" value={share(data.flaky_rate)} />
        <Fact label="Usual duration" value={ms(data.p50_ms)} />
      </dl>
      <RunRows
        fleet
        runs={data.runs.map((r) =>
          readRunRow({ ...r, projects: r.projects.split(', ').filter((p) => p !== '') }),
        )}
      />
      <Showing shown={data.runs.length} of={data.total} noun="run" />
    </div>
  )

type OneTool = { data: E2ERunResult; tool: E2ERunResult['runs'][number] }

const ToolTests = ({ data, tool }: OneTool) => {
  const ref = { repo: data.repo, id: data.run_id, attempt: data.run_attempt }
  const link = (test?: string): string =>
    runHref(ref, { tab: 'tests', tests: { tool: tool.framework, ...(test ? { test } : {}) } })
  const going = data.in_progress === true
  const missing = missingText(tool.shards, going)
  const carried = carriedText({ carried: readCarried(tool.carried), totals: tool.totals })
  return (
    <>
      <p className="genui-compare-head">
        <RouteLink className="goes" to={link()}>
          {stackName(tool.framework)} tests of this run
        </RouteLink>
        <span className="mono muted">{ms(tool.duration_ms)}</span>
      </p>
      <dl className="genui-facts">
        <Fact label="Failed" value={count(tool.totals.failed)} />
        <Fact label="Flaky" value={count(tool.totals.flaky)} />
        <Fact label="Passed" value={count(tool.totals.passed)} />
        <Fact label="Not run" value={count(tool.totals.not_run)} />
      </dl>
      {missing ? (
        <Note icon="alert" tone="warn">
          {missing}
        </Note>
      ) : null}
      {carried ? <Note icon="info">{carried}</Note> : null}
      {tool.tests.length > 0 ? (
        <TestRows
          tests={tool.tests.map((t) => testOf(t, tool.framework))}
          to={(t) => link(t.id)}
          tools={[tool]}
        />
      ) : (
        <Empty title="No test to list">Every test {going ? 'so far ' : ''}passed or was skipped.</Empty>
      )}
      <Showing shown={tool.tests.length} of={tool.matched} noun="test" />
    </>
  )
}

export const E2ERunView = ({ data }: { data: E2ERunResult }) =>
  data.runs.length === 0 && !data.live ? (
    <Empty title={data.in_progress ? 'No test result so far' : 'No test results in this run'} />
  ) : (
    <div className="genui-stack genui-e2e">
      {data.live ? <E2ELiveView data={data} live={data.live} /> : null}
      {data.runs.map((tool) => (
        <ToolTests key={tool.framework} data={data} tool={tool} />
      ))}
    </div>
  )

const mediaText = (media: E2EAttemptLine['media']): string =>
  Object.entries(media)
    .filter(([, n]) => n > 0)
    .map(([kind, n]) => (kind === 'other' ? plural(n, 'other file') : plural(n, kind)))
    .join(', ')

const AttemptBlock = ({ attempt: a }: { attempt: E2EAttemptLine }) => {
  const outcome = attemptOutcome[a.status]
  const media = mediaText(a.media)
  return (
    <li className="genui-finding">
      <div className="genui-finding-head">
        <span className={`status-icon tone-${outcomeTone[outcome]}`}>
          <Icon name={outcomeIcon[outcome]} />
        </span>
        <span className="genui-finding-title">
          Attempt {a.retry + 1}, {attemptLabel[a.status].toLowerCase()}
        </span>
        <span className="mono muted">{ms(a.duration_ms)}</span>
      </div>
      {a.error ? (
        <p className="e2e-message mono">
          <TermText>{a.error}</TermText>
        </p>
      ) : null}
      {a.steps ? (
        <pre className="genui-log-text" tabIndex={0} aria-label={`Steps of attempt ${a.retry + 1}`}>
          {a.steps}
        </pre>
      ) : null}
      {media ? <p className="muted genui-caption">Kept: {media}.</p> : null}
    </li>
  )
}

const TestTitle = ({ title, sub }: { title: string; sub: string[] }) => (
  <>
    <span className="genui-finding-title">{title}</span>
    <span className="muted genui-caption genui-e2e-sub">{sub.filter(Boolean).join(' · ')}</span>
  </>
)

export const E2ETestView = ({ data }: { data: E2ETestResult }) => {
  const test = testOf(data.test, data.framework ?? '')
  return (
    <div className="genui-stack genui-e2e">
      <div className="genui-finding-head">
        <OutcomeIcon outcome={test.outcome} />
        <TestTitle
          title={data.test.title}
          sub={[data.framework ? stackName(data.framework) : '', test.spec, test.project]}
        />
        <TestMarks test={test} />
      </div>
      {data.attempts.length === 0 ? (
        <Empty title="No attempt was reported" />
      ) : (
        <ul className="genui-findings">
          {data.attempts.map((a, i) => (
            <AttemptBlock key={i} attempt={a} />
          ))}
        </ul>
      )}
      <Showing shown={data.attempts.length} of={data.attempts_total} noun="attempt" />
    </div>
  )
}

const failedOf = (t: E2EStatLine): string => `${t.failed} of ${plural(t.runs, 'run')}`

export const E2EHistoryView = ({ data }: { data: E2EHistoryResult }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const t = data.test
  const first = data.first_failing ? readPast(data.first_failing) : null
  const results = data.results.map(readPast)
  const toRun = (r: StripResult): string => pastRun(data.repo, r, t.id)
  return (
    <div className="genui-stack genui-e2e">
      <div className="genui-finding-head">
        <TestTitle title={t.title} sub={[t.spec, t.project]} />
      </div>
      <dl className="genui-facts">
        <Fact
          label="Failing since"
          value={first ? `${relative(first.at, now)}, ${shortSha(first.sha)}` : 'Not failing'}
        />
        <Fact label="Failed" value={failedOf(t)} />
        <Fact label="Passed on retry" value={count(t.flaky)} />
        <Fact label="Usual duration" value={ms(t.p50_ms)} />
      </dl>
      {results.length > 0 ? (
        <>
          <PastStrip results={results} to={toRun} median={t.p50_ms} first={first} />
          <PastResults
            results={results}
            to={toRun}
            first={first}
            how="The report of this run did not carry its retries."
          />
        </>
      ) : (
        <Empty title="No stored result" />
      )}
      {data.projects.length > 1 ? (
        <Table label="The same test under each project" bleed={false} density="tight">
          <thead>
            <tr>
              <Th>Project</Th>
              <Th num>Failed</Th>
              <Th num>Usual time</Th>
            </tr>
          </thead>
          <tbody>
            {data.projects.map((p) => (
              <tr key={p.id}>
                <td className="genui-cell-name">{p.project || 'No project name'}</td>
                <td className="col-num mono">{failedOf(p)}</td>
                <td className="col-num mono">
                  <Took value={p.p50_ms} />
                </td>
              </tr>
            ))}
          </tbody>
        </Table>
      ) : null}
    </div>
  )
}
