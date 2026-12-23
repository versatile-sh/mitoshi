import { runHref } from '../app/route'
import { plural } from '../lib/format'
import { runIdLabel } from '../lib/runName'
import { Empty, Note, RouteLink } from '../ui'
import { doubtsOf, groupsOf, isLost, quietText } from '../features/e2e/compareDerive'
import { readComparison } from '../features/e2e/compareRead'
import type { RunComparison, ToolComparison } from '../features/e2e/compareTypes'
import { ComparedLists } from '../features/e2e/CompareView'
import '../features/bounded.css'
import '../features/e2e/e2e.css'
import type {
  E2EComparedLine,
  E2EComparedRun,
  E2EComparedTool,
  E2EComparisonResult,
  E2ECount,
} from './comparisonGuard'
import { stackName } from '../features/e2e/stacks'
import './genui.css'

const rowOf = (t: E2EComparedLine) => ({ ...t, title_path: t.title.split(' › ') })

const nested = (tool: E2EComparedTool) => {
  const list = (name: string, count: E2ECount) =>
    count && { ...count, tests: tool.tests.filter((t) => t.list === name).map(rowOf) }
  const lists = (group: string, counts: Record<string, E2ECount>) =>
    Object.fromEntries(Object.entries(counts).map(([name, n]) => [name, list(`${group}.${name}`, n)]))
  return {
    ...tool,
    failed: lists('failed', tool.failed),
    flaky: lists('flaky', tool.flaky),
    added: list('added', tool.added),
    removed: list('removed', tool.removed),
    changed: list('changed', tool.changed),
  }
}

const comparisonOf = (repo: string, run: E2EComparedRun): RunComparison =>
  readComparison({ ...run, repo, runs: run.tools.map(nested), can_read_detail: true })

type OneTool = { c: RunComparison; tool: ToolComparison; matched: number }

const Compared = ({ c, tool, matched }: OneTool) => {
  const one = { ...c, runs: [tool] }
  if (isLost(tool))
    return doubtsOf(one, tool.framework).map((text) => (
      <Note key={text} icon="alert">
        {text}
      </Note>
    ))
  const groups = groupsOf(tool)
  const quiet = quietText(tool, c)
  const rows = groups.reduce((n, g) => n + g.tests.length, 0)
  const ref = { repo: c.repo, id: c.run_id, attempt: c.run_attempt }
  return (
    <>
      <ComparedLists
        c={one}
        tools={[tool]}
        shown={groups.filter((g) => g.tests.length > 0).map((list) => ({ list, kept: null }))}
        place="elsewhere"
        to={(test) => runHref(ref, { tab: 'tests', tests: { tool: tool.framework, view: 'compare', test } })}
        none={
          groups.every((g) => g.id === 'changed') ? (
            <Empty title={quiet.title}>{quiet.text}</Empty>
          ) : (
            <Empty title="No test to list">The list that was asked for is empty.</Empty>
          )
        }
      />
      {matched > rows ? (
        <p className="muted genui-caption">
          Showing {rows} of {plural(matched, 'test')}.
        </p>
      ) : null}
    </>
  )
}

const ComparedRun = ({ repo, run }: { repo: string; run: E2EComparedRun }) => {
  const c = comparisonOf(repo, run)
  const ref = { repo, id: c.run_id, attempt: c.run_attempt }
  return (
    <>
      {c.runs.length === 0 ? (
        <p className="muted genui-caption">
          {c.workflow || 'This run'}:{' '}
          {c.running ? 'still going, no test report yet.' : 'no test report.'}
        </p>
      ) : null}
      {c.runs.map((tool, i) => (
        <div key={tool.framework} className="genui-stack">
          <p className="genui-compare-head">
            <RouteLink
              className="goes"
              to={runHref(ref, { tab: 'tests', tests: { tool: tool.framework, view: 'compare' } })}
            >
              {stackName(tool.framework)} tests of {c.workflow || 'this run'}
            </RouteLink>
            <span className="mono muted">{c.run_number > 0 ? `#${c.run_number}` : runIdLabel(c.run_id)}</span>
          </p>
          <Compared c={c} tool={tool} matched={run.tools[i]?.matched ?? 0} />
        </div>
      ))}
    </>
  )
}

/** What a run or a pull request did to the tests: each tool against its base, with the tests that the call listed. */
export const E2EComparisonView = ({ data }: { data: E2EComparisonResult }) => {
  const waiting = (data.reading ?? 0) + (data.looking ?? 0)
  return (
    <div className="genui-stack genui-e2e">
      {data.runs.map((run) => (
        <ComparedRun key={run.run_id} repo={data.repo} run={run} />
      ))}
      {data.runs.length === 0 && waiting === 0 ? <Empty title="No tests to compare" /> : null}
      {waiting > 0 ? (
        <Note icon="clock">The reports of {plural(waiting, 'more run')} were still being read.</Note>
      ) : null}
    </div>
  )
}
